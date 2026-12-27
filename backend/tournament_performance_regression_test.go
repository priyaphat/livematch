package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestTournamentPerformanceRegressionPostgres(t *testing.T) {
	dsn := os.Getenv("LIVEMATCH_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires QA PostgreSQL")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := t.Context()
	a := &app{db: db}
	if err = a.migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if err = a.migrateTournament(ctx); err != nil {
		t.Fatal(err)
	}
	prefix := "perf-test-" + randHex(6)
	admin, tid, staff := prefix+"-admin", prefix+"-tour", prefix+"-staff"
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`insert into admin_users(id,email,name,password_hash) values($1,$1||'@test.invalid','QA','unused')`, admin)
	defer db.ExecContext(ctx, `delete from admin_users where id=$1`, admin)
	exec(`insert into admin_features(admin_id,tournament_enabled) values($1,true) on conflict(admin_id) do update set tournament_enabled=true`, admin)
	exec(`insert into tournaments(id,admin_id,name,public_token_hash,settings) values($1,$2,'QA',$3,'{"publicViewConfig":{"enabled":true,"showLiveScore":true}}')`, tid, admin, tournamentSecretDigest(prefix))
	exec(`insert into tournament_staff(id,admin_id,staff_number,name,role,pin_hash) values($1,$2,$1,'QA','tournament_admin','unused')`, staff, admin)
	if err = insertAuthSessionWithPersistence(ctx, db, tournamentStaffSessionKind, staff, prefix, true); err != nil {
		t.Fatal(err)
	}
	division := prefix + "-division"
	exec(`insert into tournament_divisions(id,tournament_id,admin_id,code,name_th,format) values($1,$2,$3,'QA','QA','doubles')`, division, tid, admin)
	m1, m2 := prefix+"-m1", prefix+"-m2"
	for _, id := range []string{m1, m2} {
		exec(`insert into tournament_matches(id,admin_id,tournament_id,division_id,match_code,stage,status,payload)
			values($1,$2,$3,$4,$1,'group','scheduled',jsonb_build_object('id',$1::text,'tournamentId',$3::text,'divisionId',$4::text,'format','doubles','status','scheduled','scheduledTime','10:00','scheduledDate','2026-12-26','teamAId','a','teamBId','b',
			'timeline',(select jsonb_agg(jsonb_build_object('type','point_A','number',i)) from generate_series(1,40) i)))`, id, admin, tid, division)
	}
	patch := func(id, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPatch, "/api/tournament/matches/"+id, strings.NewReader(body))
		r.AddCookie(&http.Cookie{Name: authCookieName(tournamentStaffSessionKind), Value: prefix})
		w := httptest.NewRecorder()
		a.tournamentMatchRoutes(w, r, "matches/"+id)
		return w
	}
	// Two staff assign the same court simultaneously. Only one may succeed.
	c := make(chan *httptest.ResponseRecorder, 2)
	go func() { c <- patch(m1, `{"courtId":"court-1"}`) }()
	go func() { c <- patch(m2, `{"courtId":"court-1"}`) }()
	first, second := <-c, <-c
	if !((first.Code == 200 && second.Code == 409) || (second.Code == 200 && first.Code == 409)) {
		t.Fatalf("concurrent assignment: %d %d (%s %s)", first.Code, second.Code, first.Body.String(), second.Body.String())
	}
	var unassigned string
	if err = db.QueryRowContext(ctx, `select id from tournament_matches where tournament_id=$1 and court_id is null`, tid).Scan(&unassigned); err != nil {
		t.Fatal(err)
	}
	w := patch(unassigned, `{"courtId":"court-1","scheduledDate":"2026-12-27"}`)
	if w.Code != 200 {
		t.Fatalf("different dates must be allowed: %d %s", w.Code, w.Body.String())
	}
	var n int
	if err = db.QueryRowContext(ctx, `select count(*) from tournament_matches where tournament_id=$1 and court_id='court-1'`, tid).Scan(&n); err != nil || n != 2 {
		t.Fatalf("assignments=%d %v", n, err)
	}
	get := func(path string) map[string]any {
		t.Helper()
		r := httptest.NewRequest(http.MethodGet, path, nil)
		w := httptest.NewRecorder()
		a.handlePublicTournamentRoutes(w, r)
		if w.Code != 200 {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body.String())
		}
		var result map[string]any
		if err = json.Unmarshal(w.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	form := get("/api/public-tournament/state?view=form&token=" + prefix)
	if _, exists := form["matches"]; exists {
		t.Fatal("form loaded matches")
	}
	summary := get("/api/public-tournament/bootstrap?view=summary&token=" + prefix)
	full := get("/api/public-tournament/bootstrap?token=" + prefix)
	for i, raw := range summary["matches"].([]any) {
		match := raw.(map[string]any)
		original := full["matches"].([]any)[i].(map[string]any)
		if len(match["timeline"].([]any)) != 10 || len(original["timeline"].([]any)) != 40 || match["id"] != original["id"] {
			t.Fatal("wrong summary timeline or full history")
		}
	}
	// The full export remains available through the authenticated scoped endpoint.
	r := httptest.NewRequest(http.MethodGet, "/api/tournament/workspace?tournamentId="+tid+"&view=home&compact=true", nil)
	r.AddCookie(&http.Cookie{Name: authCookieName(tournamentStaffSessionKind), Value: prefix})
	workspace := httptest.NewRecorder()
	a.tournamentWorkspace(workspace, r)
	if workspace.Code != 200 {
		t.Fatalf("compact workspace %d", workspace.Code)
	}
	var compact struct{ Matches []struct{ Timeline []any } }
	if err = json.Unmarshal(workspace.Body.Bytes(), &compact); err != nil || len(compact.Matches) != 2 {
		t.Fatalf("compact workspace: %v", err)
	}
	for _, match := range compact.Matches {
		if len(match.Timeline) != 0 {
			t.Fatal("compact workspace returned full timeline")
		}
	}
	r = httptest.NewRequest(http.MethodGet, "/api/tournament/workspace?tournamentId="+tid+"&view=tournament&scoreSheets=true&divisionId="+division+"&format=doubles", nil)
	r.AddCookie(&http.Cookie{Name: authCookieName(tournamentStaffSessionKind), Value: prefix})
	export := httptest.NewRecorder()
	a.tournamentWorkspace(export, r)
	var sheets []struct{ Timeline []any }
	if export.Code != 200 || json.Unmarshal(export.Body.Bytes(), &sheets) != nil || len(sheets) != 2 {
		t.Fatalf("score sheets %d: %s", export.Code, export.Body.String())
	}
	for _, sheet := range sheets {
		if len(sheet.Timeline) != 40 {
			t.Fatal("score sheet lost timeline")
		}
	}
	// Public routes must respect feature disablement even with a valid token.
	exec(`update admin_features set tournament_enabled=false where admin_id=$1`, admin)
	disabled := httptest.NewRecorder()
	a.handlePublicTournamentRoutes(disabled, httptest.NewRequest(http.MethodGet, "/api/public-tournament/bootstrap?token="+prefix, nil))
	if disabled.Code != 403 {
		t.Fatalf("disabled feature returned %d", disabled.Code)
	}
}

func TestTournamentReassignmentAndPublicEventProjection(t *testing.T) {
	payload, _ := json.Marshal(map[string]any{"previousUmpireId": "old", "match": map[string]any{"id": "match", "umpireId": "new", "version": 2, "timeline": make([]any, 20)}})
	event := tournamentRealtimeEvent{ID: 5, Type: "match_update", Payload: payload}
	var decoded map[string]any
	_ = json.Unmarshal(payload, &decoded)
	if !tournamentDirectorEventMatches(decoded, "old") || !tournamentDirectorEventMatches(decoded, "new") || tournamentDirectorEventMatches(decoded, "other") {
		t.Fatal("director filtering")
	}
	old := tournamentEventForSubscription(event, &tournamentRealtimeSubscription{directorID: "old"})
	if old.Type != "resync_required" || string(old.Payload) != "{}" {
		t.Fatal("old director receives private reassigned match")
	}
	pub := tournamentEventForSubscription(event, &tournamentRealtimeSubscription{public: true, compactPublic: true})
	var out map[string]any
	_ = json.Unmarshal(pub.Payload, &out)
	if _, ok := out["previousUmpireId"]; ok {
		t.Fatal("public previous umpire exposed")
	}
	if len(out["match"].(map[string]any)["timeline"].([]any)) != 10 {
		t.Fatal("public event should include ten recent entries")
	}
}

func TestTournamentRealtimeSubscriptionReplayBoundary(t *testing.T) {
	// Subscription is active before replay; a queued duplicate is identified by
	// the increasing cursor, and a later event remains available.
	hub := &tournamentRealtimeHub{subscribers: map[*tournamentRealtimeSubscription]struct{}{}}
	sub := &tournamentRealtimeSubscription{adminID: "owner", tournamentID: "t", channel: make(chan tournamentRealtimeEvent, 2)}
	cancel := hub.subscribe(sub)
	defer cancel()
	hub.broadcast(tournamentRealtimeEvent{ID: 1, AdminID: "owner", TournamentID: "t", Type: "match_update"})
	hub.broadcast(tournamentRealtimeEvent{ID: 2, AdminID: "owner", TournamentID: "t", Type: "match_update"})
	ctx, stop := context.WithTimeout(t.Context(), time.Second)
	defer stop()
	select {
	case first := <-sub.channel:
		if first.ID != 1 {
			t.Fatal(first)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	select {
	case next := <-sub.channel:
		if next.ID != 2 {
			t.Fatal(next)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
}
