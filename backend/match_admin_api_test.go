package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"testing"
)

func TestCompactMatchMutationReturnsChangedPlayerOnly(t *testing.T) {
	state := defaultState("session-1", "Test", "")
	state.Players = []Player{{ID: 1, Name: "Original", Active: true}, {ID: 2, Name: "Second", Active: true}}
	state.History = []Match{{ID: 1, A1: 1, B1: 2, Status: "finished"}}
	baseline := snapshotMatchMutation(state)
	state.Players[0].Name = "Updated"
	state.Version++
	r := httptest.NewRequest("PATCH", "/api/sessions/session-1/players/1", nil)
	r = r.WithContext(context.WithValue(r.Context(), matchMutationBaselineKey, baseline))
	patch := matchMutationResponse(r, state)
	players, ok := patch["playerPatch"].([]Player)
	if !ok || len(players) != 1 || players[0].Name != "Updated" {
		t.Fatalf("player patch=%#v", patch)
	}
	for _, key := range []string{"players", "history", "settings", "queue", "live"} {
		if _, ok = patch[key]; ok {
			t.Fatalf("unchanged %s returned", key)
		}
	}
}

func TestCompactMatchSupervisorPostgres(t *testing.T) {
	dsn := os.Getenv("LIVEMATCH_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("PostgreSQL integration database not configured")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a := &app{db: db}
	owner := "match-compact-" + randHex(8)
	other := owner + "-other"
	for _, id := range []string{owner, other} {
		if _, err = db.Exec(`insert into admin_users(id,email,name,password_hash,verified_at) values($1,$2,'Fixture','unused',now())`, id, id+"@example.invalid"); err != nil {
			t.Fatal(err)
		}
	}
	defer func() {
		_, _ = db.Exec(`delete from sessions where admin_id in ($1,$2)`, owner, other)
		_, _ = db.Exec(`delete from admin_users where id in ($1,$2)`, owner, other)
	}()
	for index, id := range []string{owner, owner, other} {
		session := owner + "-" + string(rune('a'+index))
		if _, err = db.Exec(`insert into sessions(id,name,admin_id,admin_passcode,state) values($1,$1,$2,'','{}'::jsonb)`, session, id); err != nil {
			t.Fatal(err)
		}
		if _, err = db.Exec(`insert into session_settings(session_id,entry_fee,club_entry_fee) values($1,120,150)`, session); err != nil {
			t.Fatal(err)
		}
		if _, err = db.Exec(`insert into players(session_id,id,name,paid,active) values($1,1,'Player',false,true)`, session); err != nil {
			t.Fatal(err)
		}
	}
	user := adminUser{ID: owner}
	rec := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/api/auth/me", nil)
	r.Header.Set("X-LiveMatch-View", "compact")
	a.writeAdminMe(rec, r, user)
	var auth map[string]json.RawMessage
	if err = json.Unmarshal(rec.Body.Bytes(), &auth); err != nil || rec.Code != 200 {
		t.Fatal("invalid auth response")
	}
	if _, ok := auth["sessions"]; ok {
		t.Fatal("auth returned sessions")
	}
	page := httptest.NewRecorder()
	a.matchSupervisor(page, httptest.NewRequest("GET", "/api/admin/supervisor/sessions?page=1&pageSize=1", nil), user, false)
	var data struct {
		Sessions          []adminSessionItem `json:"sessions"`
		SessionPagination map[string]int     `json:"sessionPagination"`
	}
	if err = json.Unmarshal(page.Body.Bytes(), &data); err != nil || page.Code != 200 || len(data.Sessions) != 1 || data.SessionPagination["total"] != 2 {
		t.Fatalf("invalid page: %s", page.Body.String())
	}
	summary := httptest.NewRecorder()
	a.matchSupervisor(summary, httptest.NewRequest("GET", "/api/admin/supervisor/summary", nil), user, true)
	var result struct {
		DashboardTotals adminSessionItem `json:"dashboardTotals"`
		SessionTotal    int              `json:"sessionTotal"`
	}
	if err = json.Unmarshal(summary.Body.Bytes(), &result); err != nil || summary.Code != 200 || result.SessionTotal != 2 || result.DashboardTotals.Revenue != 240 {
		t.Fatalf("invalid aggregate: %s", summary.Body.String())
	}
	// A payment made from POS must invalidate a Match snapshot already open in another tab.
	sessionID := owner + "-a"
	memberID := owner + "-member"
	if _, err = db.Exec(`insert into members(id,admin_id,name,phone,active,profile_token_hash,profile_token) values($1,$2,'Player',$3,true,$4,$1)`, memberID, owner, "08"+randHex(4), tokenDigest(memberID)); err != nil {
		t.Fatal(err)
	}
	tx, err := db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	account, err := ensureBillingAccountTx(t.Context(), tx, owner, "member", memberID, "", "")
	if err != nil {
		_ = tx.Rollback()
		t.Fatal(err)
	}
	if _, err = tx.Exec(`update players set member_id=$2,billing_account_id=$3 where session_id=$1 and id=1`, sessionID, memberID, account); err != nil {
		_ = tx.Rollback()
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	oldState, err := a.loadState(t.Context(), sessionID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.settleBillingAccount(t.Context(), user, account, "promptpay", 12000, 0, "", false, "pos"); err != nil {
		t.Fatal(err)
	}
	oldState.Players[0].Name = "Stale edit"
	if err = a.saveStateResolved(t.Context(), &oldState); !errors.Is(err, errSessionVersionConflict) {
		t.Fatalf("stale state was not rejected: %v", err)
	}
	if _, err = a.settleBillingAccount(t.Context(), user, account, "promptpay", 12000, 0, "", false, "pos"); err == nil {
		t.Fatal("duplicate payment was accepted")
	}
	var paid bool
	var settled int64
	if err = db.QueryRow(`select paid,settled_amount_satang from players where session_id=$1 and id=1`, sessionID).Scan(&paid, &settled); err != nil || !paid || settled != 12000 {
		t.Fatalf("payment state changed: paid=%v amount=%d err=%v", paid, settled, err)
	}
}
