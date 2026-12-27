package main

import (
	"database/sql"
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

func TestTournamentCompactWorkspaceReadOnly(t *testing.T) {
	dsn := os.Getenv("LIVEMATCH_READONLY_BENCH_DSN")
	if dsn == "" {
		t.Skip("local read-only benchmark DSN required")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := t.Context()
	var readOnly, adminID, tournamentID string
	if err := db.QueryRowContext(ctx, "show default_transaction_read_only").Scan(&readOnly); err != nil || readOnly != "on" {
		t.Fatal("requires a read-only database connection", err)
	}
	if err := db.QueryRowContext(ctx, `select admin_id,tournament_id from tournament_entries group by admin_id,tournament_id order by count(*) desc limit 1`).Scan(&adminID, &tournamentID); err != nil {
		t.Fatal(err)
	}
	a := &app{db: db}
	load := func(projection string) []map[string]any {
		t.Helper()
		items, err := a.tournamentPayloadRows(ctx, `select id,`+projection+` from tournament_entries where admin_id=$1 and tournament_id=$2 order by created_at,id`, adminID, tournamentID)
		if err != nil {
			t.Fatal(err)
		}
		return items
	}
	original := load(tournamentEntrySummaryFieldsSQL)
	originalJSON, _ := json.Marshal(original)
	for name, projection := range map[string]string{"dashboard": tournamentEntryDashboardSQL, "settings": tournamentEntrySettingsSQL} {
		compact := load(projection)
		if len(compact) != len(original) {
			t.Fatal("row count changed")
		}
		for index, row := range compact {
			for field, value := range row {
				if field == "gender" {
					continue
				}
				if !reflect.DeepEqual(value, original[index][field]) {
					t.Fatalf("%s: mismatched %s at row %d", name, field, index)
				}
			}
		}
		compactJSON, _ := json.Marshal(compact)
		t.Logf("%s real tournament %d registrations: %d -> %d bytes", name, len(compact), len(originalJSON), len(compactJSON))
	}
}

func TestTournamentMatchProjectionReadOnly(t *testing.T) {
	dsn := os.Getenv("LIVEMATCH_READONLY_BENCH_DSN")
	if dsn == "" {
		t.Skip("local read-only benchmark DSN required")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := t.Context()
	var readOnly string
	if err := db.QueryRowContext(ctx, "show default_transaction_read_only").Scan(&readOnly); err != nil || readOnly != "on" {
		t.Fatal("requires a read-only database connection", err)
	}
	rows, err := db.QueryContext(ctx, `select payload, (payload - 'timeline') || jsonb_build_object('timeline','[]'::jsonb),
		(payload - 'timeline') || jsonb_build_object('timeline',jsonb_path_query_array(payload,'$.timeline[0 to 9]')) from tournament_matches`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var count, fullBytes, compactBytes, summaryBytes int
	for rows.Next() {
		var full, compact, summary []byte
		if err := rows.Scan(&full, &compact, &summary); err != nil {
			t.Fatal(err)
		}
		var original, abbreviated, public map[string]any
		for _, item := range []struct {
			raw    []byte
			target *map[string]any
		}{{full, &original}, {compact, &abbreviated}, {summary, &public}} {
			if err := json.Unmarshal(item.raw, item.target); err != nil {
				t.Fatal(err)
			}
		}
		timeline, _ := original["timeline"].([]any)
		shortTimeline, _ := public["timeline"].([]any)
		expected := min(10, len(timeline))
		if len(shortTimeline) != expected || (expected > 0 && !reflect.DeepEqual(shortTimeline, timeline[:expected])) {
			t.Fatal("recent timeline differs")
		}
		for _, row := range []map[string]any{original, abbreviated, public} {
			delete(row, "timeline")
		}
		if !reflect.DeepEqual(original, abbreviated) || !reflect.DeepEqual(original, public) {
			t.Fatal("match fields changed")
		}
		count++
		fullBytes += len(full)
		compactBytes += len(compact)
		summaryBytes += len(summary)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	t.Logf("real matches %d: full %d, workspace %d, public %d bytes", count, fullBytes, compactBytes, summaryBytes)
}
