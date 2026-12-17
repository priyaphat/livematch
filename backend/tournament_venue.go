package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
)

func venueQueueIDs(ctx context.Context, store tournamentDrawRows, adminID, tournamentID string) ([]string, error) {
	rows, err := store.QueryContext(ctx, `select q.match_id from tournament_venue_queue q join tournament_matches m
		on m.id=q.match_id and m.admin_id=q.admin_id and m.tournament_id=q.tournament_id
		where q.admin_id=$1 and q.tournament_id=$2
		and m.status not in ('finished','walkover','retired','disqualified','not_required','cancelled')
		order by q.position,q.match_id`, adminID, tournamentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func moveVenueQueueMatch(ids []string, id, action string) {
	index := slices.Index(ids, id)
	if index < 0 {
		return
	}
	destination := index - 1
	if action == "down" {
		destination = index + 1
	}
	if destination >= 0 && destination < len(ids) {
		ids[index], ids[destination] = ids[destination], ids[index]
	}
}

func (a *app) tournamentVenueQueue(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodPatch {
		w.Header().Set("Allow", "GET, PATCH")
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "วิธีเรียก API ไม่ถูกต้อง"})
		return
	}
	permission := ""
	if r.Method != http.MethodGet {
		permission = "assignUmpire"
	}
	p, ok := a.requireTournamentPrincipal(w, r, permission)
	if !ok {
		return
	}
	if p.Role == "director" {
		writeJSON(w, 403, map[string]string{"error": "ไม่มีสิทธิ์จัดคิว Venue TV"})
		return
	}
	tournamentID := strings.TrimSpace(r.URL.Query().Get("tournamentId"))
	ctx := r.Context()
	fail := func() {
		writeJSON(w, 500, map[string]string{"error": "จัดการคิว Venue TV ไม่สำเร็จ"})
	}
	if r.Method == http.MethodGet {
		ids, err := venueQueueIDs(ctx, a.db, p.AdminID, tournamentID)
		if err != nil {
			fail()
			return
		}
		writeJSON(w, 200, map[string]any{"matchIds": ids})
		return
	}
	var body struct{ MatchID, Action string }
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&body) != nil ||
		body.MatchID == "" || !slices.Contains([]string{"add", "remove", "up", "down"}, body.Action) {
		writeJSON(w, 400, map[string]string{"error": "คำขอจัดลำดับคิวไม่ถูกต้อง"})
		return
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		fail()
		return
	}
	defer tx.Rollback()
	if err = lockTournamentDrawScope(ctx, tx, p.AdminID, tournamentID); err != nil {
		writeJSON(w, 404, map[string]string{"error": "ไม่พบรายการแข่งขัน"})
		return
	}
	if body.Action == "add" {
		var raw []byte
		var status, official string
		err = tx.QueryRowContext(ctx, `select status,coalesce(official_id,payload->>'umpireId',''),payload from tournament_matches
			where id=$1 and admin_id=$2 and tournament_id=$3 for update`, body.MatchID, p.AdminID, tournamentID).Scan(&status, &official, &raw)
		if errors.Is(err, sql.ErrNoRows) {
			writeJSON(w, 404, map[string]string{"error": "ไม่พบแมตช์ในรายการแข่งขันนี้"})
			return
		}
		match := map[string]any{}
		if err != nil || json.Unmarshal(raw, &match) != nil {
			fail()
			return
		}
		if official == "" || !tournamentMatchParticipantsResolved(match) ||
			slices.Contains([]string{"finished", "walkover", "retired", "disqualified", "not_required", "cancelled"}, status) {
			writeJSON(w, 409, map[string]string{"error": "ต้องมีทีมครบและมอบหมายกรรมการก่อนส่งคู่ที่ยังไม่จบขึ้นจอ"})
			return
		}
	}
	if body.Action == "add" {
		_, err = tx.ExecContext(ctx, `insert into tournament_venue_queue(admin_id,tournament_id,match_id,position)
			select $1,$2,$3,coalesce(max(position),0)+1 from tournament_venue_queue where admin_id=$1 and tournament_id=$2
			on conflict(tournament_id,match_id) do nothing`, p.AdminID, tournamentID, body.MatchID)
	} else {
		ids, readErr := venueQueueIDs(ctx, tx, p.AdminID, tournamentID)
		if readErr != nil {
			fail()
			return
		}
		if !slices.Contains(ids, body.MatchID) {
			writeJSON(w, 404, map[string]string{"error": "ไม่พบแมตช์ในคิวของรายการแข่งขันนี้"})
			return
		}
		if body.Action == "remove" {
			_, err = tx.ExecContext(ctx, `delete from tournament_venue_queue where admin_id=$1 and tournament_id=$2 and match_id=$3`, p.AdminID, tournamentID, body.MatchID)
		} else {
			moveVenueQueueMatch(ids, body.MatchID, body.Action)
			_, err = tx.ExecContext(ctx, `update tournament_venue_queue set position=ordered.position
				from unnest($3::text[]) with ordinality as ordered(match_id,position)
				where admin_id=$1 and tournament_id=$2 and tournament_venue_queue.match_id=ordered.match_id`, p.AdminID, tournamentID, ids)
		}
	}
	if err != nil {
		fail()
		return
	}
	ids, err := venueQueueIDs(ctx, tx, p.AdminID, tournamentID)
	reply := map[string]any{"matchIds": ids}
	if err != nil || insertTournamentRealtimeEventTx(ctx, tx, p.AdminID, tournamentID, "", "venue_queue_update", reply) != nil || tx.Commit() != nil {
		fail()
		return
	}
	writeJSON(w, 200, reply)
}

func removeFinishedVenueMatch(ctx context.Context, tx *sql.Tx, adminID, tournamentID, matchID, status string) error {
	if !slices.Contains([]string{"finished", "walkover", "retired", "disqualified", "not_required", "cancelled"}, status) {
		return nil
	}
	result, err := tx.ExecContext(ctx, `delete from tournament_venue_queue where admin_id=$1 and tournament_id=$2 and match_id=$3`, adminID, tournamentID, matchID)
	if err != nil {
		return err
	}
	removed, err := result.RowsAffected()
	if err != nil || removed == 0 {
		return err
	}
	ids, err := venueQueueIDs(ctx, tx, adminID, tournamentID)
	if err != nil {
		return err
	}
	return insertTournamentRealtimeEventTx(ctx, tx, adminID, tournamentID, "", "venue_queue_update", map[string]any{"matchIds": ids})
}

func tournamentDisplayFlag(settings map[string]any, key string) bool {
	public, _ := settings["publicViewConfig"].(map[string]any)
	value, present := public[key].(bool)
	return !present || value
}

func tournamentAnnouncementText(match, settings map[string]any) string {
	title := "ประกาศเรียกนักกีฬา คู่แข่งขัน"
	if code := stringValue(match["matchCode"], ""); code != "" && tournamentDisplayFlag(settings, "announceMatchCode") {
		title += " " + code
	}
	team := func(side string) string {
		label := "ทีม " + stringValue(match["team"+side+"Name"], side)
		names, _ := match["team"+side+"Players"].([]any)
		players := []string{}
		for _, raw := range names {
			if name := stringValue(raw, ""); name != "" {
				players = append(players, name)
			}
		}
		if len(players) > 0 {
			label += " นักกีฬา " + strings.Join(players, " และ ")
		}
		return label
	}
	destination := "กรุณาเตรียมความพร้อมบริเวณจุดเรียกตัวนักกีฬา"
	courts, _ := settings["courts"].([]any)
	for _, raw := range courts {
		court, _ := raw.(map[string]any)
		if id := stringValue(court["id"], ""); id != "" && id == stringValue(match["courtId"], "") {
			if name := stringValue(court["name"], ""); name != "" {
				destination = "กรุณาเตรียมความพร้อมที่ " + name
			}
			break
		}
	}
	return strings.Join([]string{title, team("A"), "พบกับ", team("B"), destination}, "\n")
}

func (a *app) tournamentMatchAnnouncement(w http.ResponseWriter, r *http.Request, p tournamentPrincipal) {
	var body struct {
		MatchID string `json:"matchId"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&body) != nil || body.MatchID == "" {
		writeJSON(w, 400, map[string]string{"error": "กรุณาระบุแมตช์ที่จะประกาศ"})
		return
	}
	var matchRaw, settingsRaw []byte
	err := a.db.QueryRowContext(r.Context(), `select m.payload||jsonb_build_object('matchCode',m.match_code),t.settings
		from tournament_matches m join tournaments t on t.id=m.tournament_id and t.admin_id=m.admin_id
		where m.id=$1 and m.admin_id=$2 and t.archived_at is null`, body.MatchID, p.AdminID).Scan(&matchRaw, &settingsRaw)
	if errors.Is(err, sql.ErrNoRows) {
		writeJSON(w, 404, map[string]string{"error": "ไม่พบแมตช์ที่จะประกาศ"})
		return
	}
	match, settings := map[string]any{}, map[string]any{}
	if err != nil || json.Unmarshal(matchRaw, &match) != nil || json.Unmarshal(settingsRaw, &settings) != nil {
		writeJSON(w, 500, map[string]string{"error": "เตรียมข้อมูลเสียงประกาศไม่สำเร็จ"})
		return
	}
	if (p.Role == "director" && stringValue(match["umpireId"], "") != p.ActorID) || !tournamentMatchParticipantsResolved(match) {
		writeJSON(w, 409, map[string]string{"error": "แมตช์นี้ยังไม่พร้อมประกาศ"})
		return
	}
	a.writeAnnouncementAudio(w, r, tournamentAnnouncementText(match, settings), googleTTSMaxTextCharacters)
}
