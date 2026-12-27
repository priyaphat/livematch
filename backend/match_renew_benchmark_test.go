package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"sort"
	"testing"
	"time"
)

func TestMatchRenewReadOnlyBenchmark(t *testing.T) {
	dsn := os.Getenv("LIVEMATCH_READONLY_BENCH_DSN")
	if dsn == "" {
		t.Skip("local read-only benchmark DSN required")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(12)
	ctx := context.Background()
	var readOnly string
	if err = db.QueryRow("show default_transaction_read_only").Scan(&readOnly); err != nil || readOnly != "on" {
		t.Fatal("benchmark requires read-only connection", err)
	}
	var id, adminID string
	err = db.QueryRow(`select s.id,s.admin_id from sessions s join players p on p.session_id=s.id where coalesce(s.session_type,'liveMatch')='liveMatch' and p.active and p.member_id is not null and p.billing_account_id is not null group by s.id,s.admin_id order by count(*) desc,s.id limit 1`).Scan(&id, &adminID)
	if err != nil {
		t.Fatal(err)
	}
	a := &app{db: db}
	state, err := a.loadState(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("sample: players=%d history=%d live=%d", len(state.Players), len(state.History), len(state.Live))
	amounts := sessionPaymentAmounts(state)
	for _, player := range state.Players {
		expected := playerPaymentSummary(state, player)
		got := amounts[player.ID]
		if got.FullTotalSatang != expected.FullTotalSatang || got.TotalSatang != expected.TotalSatang || got.SettledAmountSatang != expected.SettledAmountSatang {
			t.Fatalf("payment amount parity failed for player %d: %+v vs %+v", player.ID, got, expected)
		}
	}
	t.Log("All player amounts match authoritative payment details")

	run := func(name string, f func() ([]byte, error)) {
		times := []float64{}
		size := 0
		for i := 0; i < 8; i++ {
			start := time.Now()
			b, e := f()
			if e != nil {
				t.Fatalf("%s: %v", name, e)
			}
			size = len(b)
			if i > 0 {
				times = append(times, float64(time.Since(start).Microseconds())/1000)
			}
		}
		sort.Float64s(times)
		t.Logf("%s p50=%.1fms p95=%.1fms bytes=%d", name, times[len(times)/2], times[len(times)-1], size)
	}
	full := func(name string, fn func(SessionState) any) {
		run(name, func() ([]byte, error) {
			s, e := a.loadState(ctx, id)
			if e != nil {
				return nil, e
			}
			return json.Marshal(fn(s))
		})
	}
	full("bootstrap", func(s SessionState) any {
		return map[string]any{"version": s.Version, "session": s.Session, "settings": s.Settings, "memberTypes": s.MemberTypes, "shuttleStockAvailability": a.sessionShuttleStockAvailability(ctx, adminID, s.Settings.ShuttleBrands)}
	})
	full("dashboard", func(s SessionState) any {
		return map[string]any{"summary": dashboardPayload(s)["summary"], "history": s.History}
	})
	full("operational", func(s SessionState) any { return sessionOperationalPayload(s) })
	full("queue-share", func(s SessionState) any {
		return map[string]any{"players": s.Players, "queue": s.Queue, "live": s.Live, "settings": s.Settings}
	})
	full("settings", func(s SessionState) any { return s.Settings })
	run("players-page", func() ([]byte, error) {
		w := httptest.NewRecorder()
		a.writeSessionPlayersPage(w, httptest.NewRequest("GET", "/?page=1&pageSize=20", nil), id)
		if w.Code != 200 {
			return nil, fmt.Errorf("status %d", w.Code)
		}
		return w.Body.Bytes(), nil
	})
	run("history-page", func() ([]byte, error) {
		w := httptest.NewRecorder()
		a.writeSessionHistoryPage(w, httptest.NewRequest("GET", "/?page=1&pageSize=20", nil), id)
		if w.Code != 200 {
			return nil, fmt.Errorf("status %d", w.Code)
		}
		return w.Body.Bytes(), nil
	})
	run("billing-sync", func() ([]byte, error) {
		s, e := a.loadState(ctx, id)
		if e != nil {
			return nil, e
		}
		w := httptest.NewRecorder()
		a.writeSessionBillingSync(w, httptest.NewRequest("GET", "/?view=compact", nil), s)
		if w.Code != 200 {
			return nil, fmt.Errorf("status %d", w.Code)
		}
		return w.Body.Bytes(), nil
	})
	run("supervisor", func() ([]byte, error) {
		w := httptest.NewRecorder()
		a.matchSupervisor(w, httptest.NewRequest("GET", "/?page=1&pageSize=20", nil), adminUser{ID: adminID}, true)
		if w.Code != 200 {
			return nil, fmt.Errorf("status %d", w.Code)
		}
		return w.Body.Bytes(), nil
	})
	run("receivables", func() ([]byte, error) {
		w := httptest.NewRecorder()
		a.writePOSReceivables(w, httptest.NewRequest("GET", "/?page=1&pageSize=20&view=summary", nil), adminID)
		if w.Code != 200 {
			return nil, fmt.Errorf("status %d", w.Code)
		}
		var payload struct {
			Total int
			Items []any
		}
		_ = json.Unmarshal(w.Body.Bytes(), &payload)
		t.Logf("receivables total=%d items=%d", payload.Total, len(payload.Items))
		return w.Body.Bytes(), nil
	})
}

// Verify historical pricing against the detailed computation on real local data.
func TestMatchRenewAllAmountsReadOnly(t *testing.T) {
	dsn := os.Getenv("LIVEMATCH_READONLY_BENCH_DSN")
	if dsn == "" {
		t.Skip("local read-only benchmark DSN required")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	var readOnly string
	if err = db.QueryRow("show default_transaction_read_only").Scan(&readOnly); err != nil || readOnly != "on" {
		t.Fatal("parity check requires read-only connection", err)
	}
	rows, err := db.Query("select id from sessions order by id")
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		t.Fatal(err)
	}
	a := &app{db: db}
	count := 0
	for _, id := range ids {
		state, err := a.loadSessionState(ctx, id, false, true)
		if err != nil {
			t.Fatal(err)
		}
		amounts := sessionPaymentAmounts(state)
		for _, player := range state.Players {
			want := playerPaymentSummary(state, player)
			got := amounts[player.ID]
			if got.FullTotalSatang != want.FullTotalSatang || got.TotalSatang != want.TotalSatang || got.SettledAmountSatang != want.SettledAmountSatang {
				t.Fatalf("session %s player %d: full %d / %d, outstanding %d / %d, credit %d / %d", id, player.ID, got.FullTotalSatang, want.FullTotalSatang, got.TotalSatang, want.TotalSatang, got.SettledAmountSatang, want.SettledAmountSatang)
			}
			count++
		}
	}
	t.Logf("Checked %d players in %d real sessions", count, len(ids))
}
