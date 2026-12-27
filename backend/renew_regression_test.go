package main

import (
	"database/sql"
	"encoding/json"
	"os"
	"testing"
	"time"
)

func TestReopenUnpaidTournamentEntryPostgres(t *testing.T) {
	dsn := os.Getenv("LIVEMATCH_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set LIVEMATCH_TEST_DATABASE_URL for integration test")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := t.Context()
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	owner, tournament, entry := "qa-reopen-"+randHex(4), "qa-tour-"+randHex(4), "qa-entry-"+randHex(4)
	exec("insert into admin_users(id,email,name,password_hash) values($1,$1||'@test.invalid','QA','unused')", owner)
	defer db.Exec("delete from admin_users where id=$1", owner)
	exec("insert into tournaments(id,admin_id,name,public_token_hash) values($1,$2,'QA',$1)", tournament, owner)
	exec(`insert into tournament_entries(id,tournament_id,admin_id,registration_code,verification_code_hash,team_name,format,document_status,payment_status,payload)
		values($1,$2,$3,$1,'qa','QA','doubles','approved','unpaid','{"documentStatus":"approved"}')`, entry, tournament, owner)
	exec("insert into tournament_assessment_scores(tournament_id,admin_id,entry_id,slot,evaluator_id,level_id) values($1,$2,$3,1,'a','low')", tournament, owner, entry)
	a := &app{db: db}
	p := tournamentPrincipal{AdminID: owner, ActorID: owner, Name: "QA", Role: "owner"}
	if _, failure := a.reviewTournamentEntryApproval(ctx, p, entry, "pending", "", "QA"); failure != nil {
		t.Fatal(failure)
	}
	var status string
	var scores int
	if err := db.QueryRowContext(ctx, "select document_status,(select count(*) from tournament_assessment_scores where entry_id=$1) from tournament_entries where id=$1", entry).Scan(&status, &scores); err != nil || status != "pending" || scores != 1 {
		t.Fatalf("status=%s scores=%d err=%v", status, scores, err)
	}
	exec("update tournament_entries set document_status='approved',payment_status='paid',payload='{\"documentStatus\":\"approved\"}' where id=$1", entry)
	if _, failure := a.reviewTournamentEntryApproval(ctx, p, entry, "pending", "", "QA"); failure == nil || failure.Status != 409 {
		t.Fatalf("paid entry reopen failure=%v", failure)
	}
}

func TestCompleteAssessmentAverageRequiresActiveEvaluators(t *testing.T) {
	config := assessmentConfig{
		Levels:     []assessmentOption{{ID: "low"}, {ID: "high"}},
		Evaluators: []assessmentOption{{ID: "a"}, {ID: "b"}, {ID: "old", Inactive: true}},
	}
	if got := completeAssessmentAverage(config, map[string]string{"a": "low", "old": "high"}); got != "" {
		t.Fatalf("incomplete average: %q", got)
	}
	if got := completeAssessmentAverage(config, map[string]string{"a": "low", "b": "high", "old": "low"}); got != "high" {
		t.Fatalf("complete average: %q", got)
	}
}

func TestBookingRangePriceAcrossMidnight(t *testing.T) {
	start := time.Date(2026, 12, 25, 23, 30, 0, 0, bangkokLocation)
	court := bookingCourt{Price: 100, SlotPrices: json.RawMessage(`{"5:1410":120,"6:0":180}`)}
	settings := bookingSettingsRecord{IntervalMinutes: 30}
	total, unit := bookingRangePrice(court, settings, start, start.Add(time.Hour))
	if total != 300 || unit != 120 {
		t.Fatalf("separate total/unit: %d/%d", total, unit)
	}
	settings.UseSamePrice = true
	total, unit = bookingRangePrice(court, settings, start, start.Add(time.Hour))
	if total != 200 || unit != 100 {
		t.Fatalf("shared total/unit: %d/%d", total, unit)
	}
}
