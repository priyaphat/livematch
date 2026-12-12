package main

import (
	"database/sql"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestTournamentRegistrationEventsExcludeImagesAndPrivateDetails(t *testing.T) {
	image := "data:image/webp;base64," + strings.Repeat("a", 1<<20)
	entity := map[string]any{
		"id": "entry-1", "tournamentId": "trn-1", "documentStatus": "approved",
		"paymentStatus": "pending_verify", "amountDue": 100,
		"teamLogoUrl": image, "photoUrl": image, "partnerPhotoUrl": image,
		"members":    []any{map[string]any{"photoUrl": image, "phone": "0860000000"}},
		"healthInfo": "private", "slipImageUrl": "/private/slip",
	}
	data, err := json.Marshal(tournamentRegistrationEventPayload(map[string]any{"entity": entity}))
	if err != nil || len(data) > 300 || !strings.Contains(string(data), `"paymentStatus":"pending_verify"`) {
		t.Fatalf("unexpected realtime summary (%d bytes): %v", len(data), err)
	}
	if strings.Contains(string(data), "data:") || strings.Contains(string(data), "private") {
		t.Fatal("event contains private information")
	}
}

func TestTournamentRegistrationSummaryPostgres(t *testing.T) {
	dsn := os.Getenv("LIVEMATCH_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set LIVEMATCH_TEST_DATABASE_URL for the PostgreSQL projection test")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	tx, err := db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(t.Context(), `
		create temp table tournament_entries(
			id text, admin_id text, tournament_id text, division_id text, team_name text, registration_code text,
			format text, source text, document_status text, payment_status text, waiting_list bool default false, group_name text, seed int,
			waiting_position int, checked_in bool default false, checked_in_at timestamptz, withdrawn_at timestamptz, amount_paid_satang int default 0,
			amount_due_satang int default 10000, payload jsonb, created_at timestamptz default now());
		create temp table tournament_files(id text,admin_id text,tournament_id text,kind text,staged bool);
		insert into tournament_files values ('slip','owner','event','payment_slip',false);
		insert into tournament_entries(id,admin_id,tournament_id,division_id,team_name,registration_code,format,source,document_status,payment_status,payload) values
			('rejected','owner','event','division','Team A','code-A','singles','online','approved','unpaid','{"slipStatus":"rejected","slipFileId":"slip"}'),
			('awaiting_slip','owner','event','division','Team B','code-B','singles','public','approved','unpaid','{"checkedIn":"old value"}'),
			('pending_verify','owner','event','division','Team C','code-C','singles','staff','approved','pending_verify','{"slipStatus":"pending","slipFileId":"slip"}'),
			('paid','owner','event','division','Team D','code-D','singles','staff','approved','paid','{}'),
			('partial','owner','event','division','Team E','code-E','singles','online','approved','partial','{}'),
			('outside','other','event','division','Team F','code-F','singles','online','approved','paid','{}');
		update tournament_entries set checked_in=true,payload=payload||jsonb_build_object(
			'teamLogoUrl','data:image/png;base64,'||repeat('x',2000000),'members',jsonb_build_array(
				jsonb_build_object('firstName','Test','photoUrl','data:image/png;base64,'||repeat('x',2000000))))
		where id='pending_verify';
	`)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := tx.QueryContext(t.Context(), `select id,`+tournamentPaymentBucketSQL+`,`+tournamentEntrySummarySQL+
		`,octet_length(payload::text) from tournament_entries where admin_id='owner' and tournament_id='event'`+tournamentPaymentsScopeSQL)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	count := 0
	for rows.Next() {
		var id, bucket string
		var summary []byte
		var before int
		if err := rows.Scan(&id, &bucket, &summary, &before); err != nil {
			t.Fatal(err)
		}
		if id != bucket || len(summary) > 2048 || strings.Contains(string(summary), "base64") {
			t.Fatalf("unexpected row %s in bucket %s (%d bytes)", id, bucket, len(summary))
		}
		if id == "pending_verify" {
			if !strings.Contains(string(summary), `"checkedIn": true`) || !strings.Contains(string(summary), `"hasSlip": true`) {
				t.Fatalf("missing authoritative flags: %s", summary)
			}
			t.Logf("synthetic payment registration: %d bytes before, %d bytes after projection", before, len(summary))
		}
		count++
	}
	if err := rows.Err(); err != nil || count != 5 {
		t.Fatalf("expected five scoped rows, got %d (%v)", count, err)
	}
}
