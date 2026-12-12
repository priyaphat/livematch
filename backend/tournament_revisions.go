package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
)

func tournamentMatchHasStarted(status string, started bool, match map[string]any) bool {
	if started || strings.TrimSpace(stringValue(match["actualStart"], "")) != "" {
		return true
	}
	for _, value := range []string{status, stringValue(match["status"], "")} {
		switch value {
		case "live", "interval", "suspended", "awaiting_confirmation", "finished", "retired", "disqualified":
			return true
		case "walkover":
			if !strings.EqualFold(stringValue(match["isBye"], ""), "true") && match["isBye"] != true {
				return true
			}
		}
	}
	sets, _ := match["sets"].([]any)
	for _, raw := range sets {
		set, _ := raw.(map[string]any)
		if intValueForTournament(set["scoreA"], 0) > 0 || intValueForTournament(set["scoreB"], 0) > 0 {
			return true
		}
	}
	return false
}

func lockTournamentDrawScope(ctx context.Context, tx *sql.Tx, adminID, tournamentID string) error {
	var id string
	return tx.QueryRowContext(ctx, `select id from tournaments where id=$1 and admin_id=$2 and archived_at is null for update`, tournamentID, adminID).Scan(&id)
}

// Lock each match before checking it so a concurrent score cannot land between
// the safety check and deletion of the old revision.
func startedTournamentDrawMatch(ctx context.Context, tx *sql.Tx, adminID, tournamentID, divisionID, format string, knockoutOnly bool) (string, error) {
	rows, err := tx.QueryContext(ctx, `select match_code,status,started_at is not null,payload from tournament_matches
		where admin_id=$1 and tournament_id=$2 and coalesce(division_id,'')=$3
		and ($4='' or coalesce(payload->>'format','doubles')=$4) and (not $5 or stage<>'group')
		order by id for update`, adminID, tournamentID, divisionID, format, knockoutOnly)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	for rows.Next() {
		var code, status string
		var started bool
		var raw []byte
		if err = rows.Scan(&code, &status, &started, &raw); err != nil {
			return "", err
		}
		var match map[string]any
		if err = json.Unmarshal(raw, &match); err != nil {
			return "", err
		}
		if tournamentMatchHasStarted(status, started, match) {
			return code, nil
		}
	}
	return "", rows.Err()
}

func renewTournamentDrawMatchIDs(matches []any) {
	ids := make(map[string]string, len(matches))
	for _, raw := range matches {
		if match, ok := raw.(map[string]any); ok {
			next := "match-" + randHex(12)
			if previous := stringValue(match["id"], ""); previous != "" {
				ids[previous] = next
			}
			match["id"] = next
		}
	}
	for _, raw := range matches {
		match, _ := raw.(map[string]any)
		for _, key := range []string{"nextMatchId", "nextLoserMatchId", "resetMatchId"} {
			if id := ids[stringValue(match[key], "")]; id != "" {
				match[key] = id
			}
		}
	}
}

func readPublishedTournamentDraw(ctx context.Context, tx *sql.Tx, adminID, tournamentID, divisionID, format string, knockoutOnly bool) ([]any, error) {
	rows, err := tx.QueryContext(ctx, `select id,status,locked,payload,version from tournament_matches
		where admin_id=$1 and tournament_id=$2 and division_id=$3 and ($4='' or coalesce(payload->>'format','doubles')=$4)
		and (not $5 or stage<>'group') order by match_code,id`, adminID, tournamentID, divisionID, format, knockoutOnly)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []any{}
	for rows.Next() {
		var id, status string
		var locked bool
		var raw []byte
		var version int64
		if err = rows.Scan(&id, &status, &locked, &raw, &version); err != nil {
			return nil, err
		}
		item := map[string]any{}
		if err = json.Unmarshal(raw, &item); err != nil {
			return nil, err
		}
		item["id"], item["status"], item["locked"], item["version"] = id, status, locked, version
		item["participantsResolved"] = tournamentMatchParticipantsResolved(item)
		items = append(items, item)
	}
	return items, rows.Err()
}

func limitTournamentTeamName(name string) string {
	letters := []rune(strings.TrimSpace(name))
	if len(letters) > 30 {
		letters = letters[:30]
	}
	return string(letters)
}

func tournamentUndoTarget(match map[string]any) (int, map[string]any) {
	status := stringValue(match["status"], "")
	if match["locked"] == true || status == "finished" || status == "walkover" || status == "retired" || status == "disqualified" || status == "not_required" {
		return -1, nil
	}
	setNumber := intValueForTournament(match["currentSet"], 1)
	timeline, _ := match["timeline"].([]any)
	for i, raw := range timeline {
		item, _ := raw.(map[string]any)
		if intValueForTournament(item["setNumber"], 1) != setNumber {
			continue
		}
		switch stringValue(item["type"], "") {
		case "start_match", "end_set", "end_match":
			return -1, nil
		case "point_A", "point_B", "point", "serve_change":
			snapshot, _ := item["undoSnapshot"].(map[string]any)
			if snapshot == nil {
				snapshot, _ = item["courtStateBefore"].(map[string]any)
			}
			if snapshot == nil || intValueForTournament(snapshot["scoreA"], -1) < 0 || intValueForTournament(snapshot["scoreB"], -1) < 0 ||
				(snapshot["servingTeam"] != "A" && snapshot["servingTeam"] != "B") ||
				(stringValue(match["format"], "doubles") != "singles" && snapshot["courtPositions"] == nil) {
				return -1, nil
			}
			return i, snapshot
		}
	}
	return -1, nil
}

func tournamentEntryRosterNames(entry map[string]any) []string {
	name := func(first, last string) string { return strings.TrimSpace(first + " " + last) }
	names := []string{
		name(stringValue(entry["firstName"], ""), stringValue(entry["lastName"], "")),
	}
	if stringValue(entry["format"], "doubles") == "doubles" {
		partner := name(stringValue(entry["partnerFirstName"], ""), stringValue(entry["partnerLastName"], ""))
		names = append(names, stringValue(partner, stringValue(entry["partnerName"], "")))
	}
	members, _ := entry["members"].([]any)
	for i, raw := range members {
		if i >= len(names) {
			break
		}
		member, _ := raw.(map[string]any)
		if full := name(stringValue(member["firstName"], ""), stringValue(member["lastName"], "")); full != "" {
			names[i] = full
		}
	}
	return names
}

// Keep the flat fields used by legacy clients aligned with the member slots.
func reconcileTournamentRosterPatch(current, patch map[string]any) {
	members, supplied := patch["members"].([]any)
	if !supplied {
		_, primaryFirst := patch["firstName"]
		_, primaryLast := patch["lastName"]
		_, partnerFirst := patch["partnerFirstName"]
		_, partnerLast := patch["partnerLastName"]
		if !primaryFirst && !primaryLast && !partnerFirst && !partnerLast {
			return
		}
		members, _ = current["members"].([]any)
	}
	next := make([]any, 0, len(members))
	for index, raw := range members {
		member, _ := raw.(map[string]any)
		if member == nil {
			next = append(next, raw)
			continue
		}
		copy := make(map[string]any, len(member))
		for key, value := range member {
			copy[key] = value
		}
		for _, key := range []string{"firstName", "lastName"} {
			flat := key
			if index == 1 {
				flat = "partner" + strings.ToUpper(key[:1]) + key[1:]
			}
			if supplied {
				if value := stringValue(copy[key], ""); value != "" {
					patch[flat] = value
				}
			} else if value, exists := patch[flat]; exists {
				copy[key] = value
			}
		}
		next = append(next, copy)
	}
	if len(next) > 0 || supplied {
		patch["members"] = next
	}
}

func syncTournamentEntryMatchNames(ctx context.Context, tx *sql.Tx, adminID, tournamentID, entryID string) error {
	var raw []byte
	var teamName, format string
	if err := tx.QueryRowContext(ctx, `select team_name,format,payload from tournament_entries where admin_id=$1 and tournament_id=$2 and id=$3`, adminID, tournamentID, entryID).Scan(&teamName, &format, &raw); err != nil {
		return err
	}
	entry := map[string]any{}
	if err := json.Unmarshal(raw, &entry); err != nil {
		return err
	}
	entry["format"] = format
	names, _ := json.Marshal(tournamentEntryRosterNames(entry))
	rows, err := tx.QueryContext(ctx, `update tournament_matches set
		payload=payload
			|| case when payload->>'teamAId'=$3 then jsonb_build_object('teamAName',$4::text,'teamAPlayers',$5::jsonb) else '{}'::jsonb end
			|| case when payload->>'teamBId'=$3 then jsonb_build_object('teamBName',$4::text,'teamBPlayers',$5::jsonb) else '{}'::jsonb end,
		version=version+1,updated_at=now()
		where admin_id=$1 and tournament_id=$2 and (payload->>'teamAId'=$3 or payload->>'teamBId'=$3)
			and status not in ('finished','walkover','retired','disqualified','not_required')
			and coalesce(payload->>'status','') not in ('finished','walkover','retired','disqualified','not_required')
		returning id,payload,version`, adminID, tournamentID, entryID, teamName, string(names))
	if err != nil {
		return err
	}
	defer rows.Close()
	updated := []map[string]any{}
	for rows.Next() {
		var id string
		var version int64
		if err = rows.Scan(&id, &raw, &version); err != nil {
			return err
		}
		item := map[string]any{}
		if err = json.Unmarshal(raw, &item); err != nil {
			return err
		}
		item["id"], item["version"] = id, version
		updated = append(updated, item)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	rows.Close()
	for _, item := range updated {
		if err = insertTournamentRealtimeEventTx(ctx, tx, adminID, tournamentID, stringValue(item["id"], ""), "match_update", map[string]any{"match": item}); err != nil {
			return err
		}
	}
	return nil
}
