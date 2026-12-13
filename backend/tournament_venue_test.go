package main

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestTournamentAnnouncementFlagsAreIndependent(t *testing.T) {
	match := map[string]any{"matchCode": "G1-02", "courtId": "c1", "teamAName": "ทีมแรก", "teamBName": "ทีมสอง", "teamAPlayers": []any{"นักกีฬาหนึ่ง"}}
	for _, show := range []bool{true, false} {
		for _, announce := range []bool{true, false} {
			settings := map[string]any{
				"publicViewConfig": map[string]any{"showMatchCode": show, "announceMatchCode": announce},
				"courts":           []any{map[string]any{"id": "c1", "name": "สนามหลัก"}},
			}
			audio := tournamentAnnouncementText(match, settings)
			if strings.Contains(audio, "G1-02") != announce || !strings.Contains(audio, "นักกีฬาหนึ่ง") ||
				!strings.Contains(audio, "สนามหลัก") || tournamentDisplayFlag(settings, "showMatchCode") != show {
				t.Fatalf("show=%v announce=%v: %s", show, announce, audio)
			}
		}
	}
	if !tournamentDisplayFlag(nil, "showMatchCode") || !tournamentDisplayFlag(nil, "announceMatchCode") {
		t.Fatal("legacy settings must preserve the default")
	}
}

func TestTournamentVenueQueueAndRestartPostgres(t *testing.T) {
	dsn := os.Getenv("LIVEMATCH_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set LIVEMATCH_TEST_DATABASE_URL for Venue TV and match restart integration")
	}
	ctx := t.Context()
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a := &app{db: db}
	if err := a.migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if err := a.migrateTournament(ctx); err != nil {
		t.Fatal(err)
	}
	prefix := "venue-test-" + randHex(6)
	admin, tour, official, staff := prefix+"-owner", prefix+"-tour", prefix+"-official", prefix+"-staff"
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`insert into admin_users(id,email,name,password_hash,pos_admin_number) values($1,$1||'@test.invalid','Owner','unused',nextval('pos_admin_number_seq'))`, admin)
	defer db.ExecContext(ctx, `delete from admin_users where id=$1`, admin)
	exec(`insert into admin_features(admin_id,tournament_enabled) values($1,true) on conflict(admin_id) do update set tournament_enabled=true`, admin)
	exec(`insert into tournaments(id,admin_id,name,public_token_hash,settings) values($1,$2,'Tournament',$3,'{"publicViewConfig":{"enabled":true,"showLiveScore":true,"venueAutoRotate":false}}')`, tour, admin, tournamentSecretDigest(prefix))
	exec(`insert into tournament_officials(id,tournament_id,admin_id,code,first_name) values($1,$2,$3,'UMP-1','Director')`, official, tour, admin)
	exec(`insert into tournament_staff(id,admin_id,staff_number,name,role,pin_hash) values($1,$2,$1,'Staff','tournament_admin','unused')`, staff, admin)
	for _, kind := range []authSessionKind{tournamentStaffSessionKind, tournamentDirectorSessionKind} {
		actor := staff
		if kind == tournamentDirectorSessionKind {
			actor = official
		}
		if err := insertAuthSessionWithPersistence(ctx, db, kind, actor, prefix+string(kind), true); err != nil {
			t.Fatal(err)
		}
	}
	matches := []string{prefix + "-m1", prefix + "-m2", prefix + "-m3"}
	for _, id := range matches {
		exec(`insert into tournament_matches(id,tournament_id,admin_id,match_code,stage,status,official_id,started_at,payload)
			values($1,$2,$3,$1,'group','live',$4,now(),jsonb_build_object('tournamentId',$2::text,'umpireId',$4::text,
			'teamAId','a','teamBId','b','teamAName','A','teamBName','B','format','singles','stage','group','status','live','courtId','c1',
			'currentSet',2,'sets','[{"setNumber":1,"scoreA":21,"scoreB":10},{"setNumber":2,"scoreA":4,"scoreB":7}]'::jsonb,
			'timeline','[{"type":"point_A"}]'::jsonb,'shuttlesUsed',4))`, id, tour, admin, official)
	}
	queue := func(action, id string) *httptest.ResponseRecorder {
		body, _ := json.Marshal(map[string]string{"action": action, "matchId": id})
		r := httptest.NewRequest(http.MethodPatch, "/api/tournament/venue-queue?tournamentId="+tour, strings.NewReader(string(body)))
		r.AddCookie(&http.Cookie{Name: authCookieName(tournamentStaffSessionKind), Value: prefix + string(tournamentStaffSessionKind)})
		w := httptest.NewRecorder()
		a.tournamentVenueQueue(w, r)
		return w
	}
	requireStatus := func(w *httptest.ResponseRecorder, want int) {
		t.Helper()
		if w.Code != want {
			t.Fatalf("status=%d want=%d: %s", w.Code, want, w.Body.String())
		}
	}
	checkQueue := func(want []string) {
		t.Helper()
		ids, err := venueQueueIDs(ctx, db, admin, tour)
		if err != nil || !slices.Equal(ids, want) {
			t.Fatalf("queue=%v want=%v, %v", ids, want, err)
		}
		w := httptest.NewRecorder()
		a.handlePublicTournamentRoutes(w, httptest.NewRequest(http.MethodGet, "/api/public-tournament/bootstrap?token="+prefix, nil))
		requireStatus(w, 200)
		var pub struct{ VenueMatchIDs []string }
		if err := json.Unmarshal(w.Body.Bytes(), &pub); err != nil || !slices.Equal(pub.VenueMatchIDs, want) {
			t.Fatalf("public queue=%v want=%v, %v", pub.VenueMatchIDs, want, err)
		}
	}
	for _, id := range append(slices.Clone(matches), matches[1]) {
		requireStatus(queue("add", id), 200)
	}
	checkQueue(matches)
	results := make(chan *httptest.ResponseRecorder, 2)
	go func() { results <- queue("up", matches[2]) }()
	go func() { results <- queue("down", matches[2]) }()
	requireStatus(<-results, 200)
	requireStatus(<-results, 200)
	ordered, err := venueQueueIDs(ctx, db, admin, tour)
	if err != nil || !slices.Equal(ordered, matches) && !slices.Equal(ordered, []string{matches[0], matches[2], matches[1]}) {
		t.Fatalf("concurrent moves lost queue order: %v, %v", ordered, err)
	}
	requireStatus(queue("remove", matches[1]), 200)
	checkQueue([]string{matches[0], matches[2]})

	event := func(body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/api/auth/tournament/director/matches/"+matches[0]+"/event", strings.NewReader(body))
		r.AddCookie(&http.Cookie{Name: authCookieName(tournamentDirectorSessionKind), Value: prefix + string(tournamentDirectorSessionKind)})
		w := httptest.NewRecorder()
		a.tournamentMatchRoutes(w, r, "matches/"+matches[0]+"/event")
		return w
	}
	restartRequest := `{"eventId":"restart","type":"restart_match","expectedVersion":2,"payload":{"reason":"ผิดคู่","confirmation":"เริ่มใหม่"}}`
	requireStatus(event(`{"eventId":"point","type":"point_A","expectedVersion":1}`), 200)
	requireStatus(event(strings.Replace(restartRequest, `"expectedVersion":2`, `"expectedVersion":1`, 1)), 409)
	w := event(restartRequest)
	requireStatus(w, 200)
	var reply struct{ Match map[string]any }
	if err := json.Unmarshal(w.Body.Bytes(), &reply); err != nil {
		t.Fatal(err)
	}
	match := reply.Match
	if match["status"] != "scheduled" || intValueForTournament(match["currentSet"], 0) != 1 || intValueForTournament(match["shuttlesUsed"], -1) != 0 ||
		len(match["timeline"].([]any)) != 0 || stringValue(match["scoreEpoch"], "") == "" ||
		match["courtId"] != "c1" || match["umpireId"] != official {
		t.Fatalf("restart did not clear score or preserve assignment: %#v", match)
	}
	checkQueue([]string{matches[0], matches[2]})
	w = event(`{"eventId":"old-undo","type":"undo","expectedVersion":3}`)
	requireStatus(w, 409)
	if !strings.Contains(w.Body.String(), "score_epoch_conflict") {
		t.Fatalf("old undo was not rejected by the epoch: %s", w.Body.String())
	}
	var previous string
	if err := db.QueryRowContext(ctx, `select details->>'previousScore' from tournament_audit_logs
		where admin_id=$1 and target_id=$2 and action='RESTART_MATCH'`, admin, matches[0]).Scan(&previous); err != nil || previous != "21–10 · 5–7" {
		t.Fatalf("audit previous score=%q, %v", previous, err)
	}
	epoch := stringValue(match["scoreEpoch"], "")
	requireStatus(event(`{"eventId":"pre-start","type":"point_A","expectedVersion":3,"scoreEpoch":"`+epoch+`"}`), 409)
	requireStatus(event(`{"eventId":"start","type":"start_match","expectedVersion":3,"scoreEpoch":"`+epoch+`"}`), 200)
	requireStatus(event(`{"eventId":"finish","type":"end_match","expectedVersion":4,"scoreEpoch":"`+epoch+`","payload":{"status":"walkover","winner":"B","reason":"ถอนตัว"}}`), 200)
	checkQueue([]string{matches[2]})
	requireStatus(event(`{"eventId":"locked","type":"restart_match","expectedVersion":5,"scoreEpoch":"`+epoch+`","payload":{"reason":"ผิดคู่","confirmation":"เริ่มใหม่"}}`), 409)
}
