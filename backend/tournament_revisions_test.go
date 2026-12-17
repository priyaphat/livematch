package main

import (
	"database/sql"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestTournamentDrawReplacementRules(t *testing.T) {
	for _, tc := range []struct {
		label, status string
		started       bool
		payload       map[string]any
		want          bool
	}{
		{"automatic bye", "walkover", false, map[string]any{"isBye": true}, false},
		{"manual walkover", "walkover", false, nil, true},
		{"calling", "calling", false, nil, false},
		{"interval", "interval", false, nil, true},
		{"undone start", "scheduled", true, nil, true},
		{"manual score", "scheduled", false, map[string]any{"sets": []any{map[string]any{"scoreA": 1}}}, true},
	} {
		t.Run(tc.label, func(t *testing.T) {
			if got := tournamentMatchHasStarted(tc.status, tc.started, tc.payload); got != tc.want {
				t.Fatalf("started = %t; want %t", got, tc.want)
			}
		})
	}

	matches := []any{
		map[string]any{"id": "old-A", "nextMatchId": "old-B", "nextLoserMatchId": "old-C"},
		map[string]any{"id": "old-B", "resetMatchId": "old-C"},
		map[string]any{"id": "old-C"},
	}
	renewTournamentDrawMatchIDs(matches)
	a, b, c := matches[0].(map[string]any), matches[1].(map[string]any), matches[2].(map[string]any)
	if a["id"] == "old-A" || a["nextMatchId"] != b["id"] || a["nextLoserMatchId"] != c["id"] || b["resetMatchId"] != c["id"] {
		t.Fatalf("replacement did not rewire the bracket: %#v", matches)
	}
}

func TestTournamentNameNormalizationPreservesMemberSlots(t *testing.T) {
	capped := limitTournamentTeamName("  " + strings.Repeat("ก🏸", 16) + " ")
	if utf8.RuneCountInString(capped) != 30 || !utf8.ValidString(capped) {
		t.Fatalf("invalid capped name %q", capped)
	}
	entry := map[string]any{"format": "doubles", "members": []any{
		map[string]any{"firstName": "ก่อน", "lastName": "หนึ่ง"},
		map[string]any{"firstName": "อีกคน", "lastName": "สอง"},
	}}
	patch := map[string]any{"firstName": "หลัง"}
	reconcileTournamentRosterPatch(entry, patch)
	entry["members"] = patch["members"]
	if roster := tournamentEntryRosterNames(entry); len(roster) != 2 || roster[0] != "หลัง หนึ่ง" || roster[1] != "อีกคน สอง" {
		t.Fatalf("unexpected roster: %v", roster)
	}
}

func TestTournamentDoublesUndoAfterRoundTrip(t *testing.T) {
	match := map[string]any{
		"format": "doubles", "status": "live", "currentSet": 1, "servingTeam": "A", "endsSwapped": false,
		"teamAPlayers": []any{"A1", "A2"}, "teamBPlayers": []any{"B1", "B2"},
		"sets": []any{map[string]any{"setNumber": 1, "scoreA": 0, "scoreB": 0}},
	}
	applyTournamentScoreEvent(match, "point_A", nil, "umpire")
	applyTournamentScoreEvent(match, "point_B", nil, "umpire")
	applyTournamentScoreEvent(match, "change_ends", nil, "umpire")
	raw, _ := json.Marshal(match)
	if err := json.Unmarshal(raw, &match); err != nil {
		t.Fatal(err)
	}
	applyTournamentScoreEvent(match, "undo", nil, "second device")
	score := match["sets"].([]any)[0].(map[string]any)
	timeline := match["timeline"].([]any)
	if intValueForTournament(score["scoreA"], -1) != 1 || intValueForTournament(score["scoreB"], -1) != 0 ||
		match["servingTeam"] != "A" || match["endsSwapped"] != true ||
		timeline[0].(map[string]any)["type"] != "undo" || timeline[1].(map[string]any)["type"] != "change_ends" {
		t.Fatalf("undo did not restore rally state and retain side swap: %#v", match)
	}
	match["currentSet"] = 2
	if _, snapshot := tournamentUndoTarget(match); snapshot != nil {
		t.Fatal("undo must not cross sets")
	}
	match["currentSet"], match["locked"] = 1, true
	if _, snapshot := tournamentUndoTarget(match); snapshot != nil {
		t.Fatal("undo must not change locked results")
	}
}

func TestTournamentDrawScopeAndMatchRosterPostgres(t *testing.T) {
	dsn := os.Getenv("LIVEMATCH_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set LIVEMATCH_TEST_DATABASE_URL for draw and roster SQL checks")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := t.Context()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(ctx, `
		create temp table tournaments (id text,admin_id text,archived_at timestamptz);
		create temp table tournament_entries (id text,admin_id text,tournament_id text,team_name text,format text,payload jsonb);
		create temp table tournament_matches (id text,admin_id text,tournament_id text,division_id text,match_code text,stage text,
			status text,started_at timestamptz,payload jsonb,locked boolean default false,version bigint default 1,updated_at timestamptz default now());
		create temp table tournament_realtime_events(admin_id text,tournament_id text,match_id text,event_type text,payload jsonb);
		insert into tournaments values('tour','admin',null);
		insert into tournament_entries values('entry','admin','tour','ทีมใหม่','singles','{"firstName":"ชื่อใหม่","lastName":"คนเดิม"}');
		insert into tournament_matches(id,admin_id,tournament_id,division_id,match_code,stage,status,payload) values
			('bye','admin','tour','div','BYE','QF','walkover','{"isBye":true,"format":"singles"}'),
			('future','admin','tour','div','SF-01','SF','calling','{"teamAId":"entry","teamAName":"ชื่อเดิม","format":"singles","sets":[{"scoreA":0,"scoreB":0}]}'),
			('result','admin','tour','div','G-01','group','finished','{"teamBId":"entry","teamBName":"ชื่อเดิม","format":"singles"}'),
			('other','admin','tour','div','D-01','SF','live','{"format":"doubles"}'),
			('foreign','other','tour','div','F-01','SF','live','{"teamAId":"entry","format":"singles"}');
	`)
	if err != nil {
		t.Fatal(err)
	}
	if err = lockTournamentDrawScope(ctx, tx, "admin", "tour"); err != nil {
		t.Fatal(err)
	}
	if code, err := startedTournamentDrawMatch(ctx, tx, "admin", "tour", "div", "singles", true); err != nil || code != "" {
		t.Fatalf("standalone BYE and calling matches must permit replacement: %s, %v", code, err)
	}
	if code, err := startedTournamentDrawMatch(ctx, tx, "admin", "tour", "div", "singles", false); err != nil || code != "G-01" {
		t.Fatalf("replacing the whole draw must protect the completed group: %s, %v", code, err)
	}
	if err = syncTournamentEntryMatchNames(ctx, tx, "admin", "tour", "entry"); err != nil {
		t.Fatal(err)
	}
	var name, oldName, eventName string
	if err := tx.QueryRowContext(ctx, `select
		(select payload->>'teamAName' from tournament_matches where id='future'),
		(select payload->>'teamBName' from tournament_matches where id='result'),
		(select payload->'match'->'teamAPlayers'->>0 from tournament_realtime_events where match_id='future')`).Scan(&name, &oldName, &eventName); err != nil {
		t.Fatal(err)
	}
	if name != "ทีมใหม่" || oldName != "ชื่อเดิม" || eventName != "ชื่อใหม่ คนเดิม" {
		t.Fatalf("incorrect roster fan-out: %q, %q, %q", name, oldName, eventName)
	}
}
