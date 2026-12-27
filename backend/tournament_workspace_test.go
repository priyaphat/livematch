package main

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestTournamentLegacyEntryImageChecksScopePostgres(t *testing.T) {
	dsn := os.Getenv("LIVEMATCH_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set LIVEMATCH_TEST_DATABASE_URL for the PostgreSQL image test")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err := db.ExecContext(t.Context(), `create temp table admin_users(id text,disabled_at timestamptz);
		create temp table admin_features(admin_id text,member_enabled boolean,booking_enabled boolean,pos_enabled boolean,tournament_enabled boolean);
		insert into admin_users values('owner',null);
		insert into admin_features values('owner',false,false,false,true)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(t.Context(), `create temp table tournament_entries
		(id text, admin_id text, tournament_id text, payload jsonb, team_name text default 'Team',
		division_id text default 'BG', format text default 'doubles', document_status text default 'approved',
		payment_status text default 'unpaid', waiting_list boolean default false, version bigint default 1,
		withdrawn_at timestamptz)`); err != nil {
		t.Fatal(err)
	}
	const png = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAIAAAACCAYAAABytg0kAAAAEUlEQVR4nGJigAI4AxAAAP//AEgABdCvTH4AAAAASUVORK5CYII="
	if _, err := db.ExecContext(t.Context(), `insert into tournament_entries (id,admin_id,tournament_id,payload) values ('entry','owner','event',
		jsonb_build_object('pdpaConsent',true,'teamLogoUrl',$1::text,'photoUrl',$1::text,'partnerPhotoUrl',$1::text,
		'members',jsonb_build_array(jsonb_build_object('firstName','Main','phone','private'),jsonb_build_object('firstName','Partner'))))`, png); err != nil {
		t.Fatal(err)
	}
	a := &app{db: db}
	if _, err := db.ExecContext(t.Context(), `create temp table tournaments
		(id text, admin_id text, public_token_hash text, public_token text default '',
		settings jsonb default '{"publicViewConfig":{"enabled":true}}', archived_at timestamptz)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(t.Context(), `insert into tournaments (id,admin_id,public_token_hash)
		values ('event','owner',$1),('different-event','owner',$2)`,
		tournamentSecretDigest("public token"), tournamentSecretDigest("different-token")); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		admin, tournament, slot string
		status                  int
	}{
		{"owner", "event", "logo", http.StatusOK},
		{"owner", "event", "photo", http.StatusOK},
		{"owner", "event", "partner-photo", http.StatusOK},
		{"another-owner", "event", "photo", http.StatusNotFound},
		{"owner", "another-event", "photo", http.StatusNotFound},
	} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/api/tournament/players/entry/"+tc.slot+"?tournamentId="+tc.tournament, nil)
		a.writeTournamentEntryImage(w, r, tc.admin, tc.tournament, "entry", tc.slot, false)
		if w.Code != tc.status || (tc.status == http.StatusOK && w.Header().Get("Content-Type") != "image/png") {
			t.Fatalf("%+v: got %d (%s)", tc, w.Code, w.Header().Get("Content-Type"))
		}
	}
	teams, rosterErr := a.publicTournamentTeams(t.Context(), "owner", "event", "public token", nil)
	if rosterErr != nil {
		t.Fatal(rosterErr)
	}
	body, _ := json.Marshal(teams)
	if len(teams) != 1 || strings.Contains(string(body), "data:image") || strings.Contains(string(body), "private") {
		t.Fatalf("unexpected public roster: %s", body)
	}
	for _, slot := range []string{"logo", "photo", "partner-photo"} {
		path := "/api/public-tournament/entry-image/entry/" + slot + "?token=public+token"
		if !strings.Contains(string(body), path) {
			t.Fatalf("public roster has no image URL for %s: %s", slot, body)
		}
		w := httptest.NewRecorder()
		a.handlePublicTournamentRoutes(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusOK || w.Header().Get("Cache-Control") != "private, no-cache" || w.Header().Get("ETag") == "" {
			t.Fatalf("%s returned %d, headers %v", slot, w.Code, w.Header())
		}
		conditional := httptest.NewRequest(http.MethodGet, path, nil)
		conditional.Header.Set("If-None-Match", w.Header().Get("ETag"))
		revalidated := httptest.NewRecorder()
		a.handlePublicTournamentRoutes(revalidated, conditional)
		if revalidated.Code != http.StatusNotModified || revalidated.Body.Len() != 0 {
			t.Fatalf("%s revalidation returned %d", slot, revalidated.Code)
		}
	}
	for _, token := range []string{"", "incorrect", "different-token"} {
		w := httptest.NewRecorder()
		a.handlePublicTournamentRoutes(w, httptest.NewRequest(http.MethodGet, "/api/public-tournament/entry-image/entry/photo?token="+token, nil))
		if w.Code != http.StatusNotFound {
			t.Fatalf("unexpected status for token %q: %d", token, w.Code)
		}
	}
	for _, update := range []string{
		`payload=payload||'{"pdpaConsent":false}'::jsonb`,
		`payload=payload||'{"pdpaConsent":true}'::jsonb,document_status='rejected'`,
	} {
		if _, err := db.ExecContext(t.Context(), `update tournament_entries set `+update); err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		a.writeTournamentEntryImage(w, httptest.NewRequest(http.MethodGet, "/", nil), "owner", "event", "entry", "photo", true)
		hidden, rosterErr := a.publicTournamentTeams(t.Context(), "owner", "event", "token", nil)
		if w.Code != http.StatusNotFound || rosterErr != nil || len(hidden) != 0 {
			t.Fatalf("public image or row exposed after %s", update)
		}
	}
	if _, err := db.ExecContext(t.Context(), `update tournament_entries set document_status='approved',waiting_list=true,withdrawn_at=now()`); err != nil {
		t.Fatal(err)
	}
	teams, rosterErr = a.publicTournamentTeams(t.Context(), "owner", "event", "token", nil)
	body, _ = json.Marshal(teams)
	if len(teams) != 0 {
		t.Fatalf("withdrawn names are still in the public roster: %s", body)
	}
	w := httptest.NewRecorder()
	a.handlePublicTournamentRoutes(w, httptest.NewRequest(http.MethodGet, "/api/public-tournament/entry-image/entry/photo?token=public+token", nil))
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("withdrawn portrait returned %d", w.Code)
	}
	const mediaID = "mf-123456789012345678901234567890123456"
	if _, err := db.ExecContext(t.Context(), `update tournament_entries
		set payload=payload||jsonb_build_object('teamLogoUrl',$1::text)`, mediaURLPrefix+mediaID); err != nil {
		t.Fatal(err)
	}
	for token, want := range map[string]bool{"public+token": true, "different-token": false} {
		r := httptest.NewRequest(http.MethodGet, mediaURLPrefix+mediaID+"?token="+token, nil)
		if got := a.canReadManagedImage(r, "owner", "tournament_portrait", false, mediaID); got != want {
			t.Fatalf("managed image with token %q: got %t, want %t", token, got, want)
		}
	}
	if summary, err := a.publicTournamentPrivateStatusSummary(t.Context(), "owner", "event"); err != nil || summary["withdrawn"] != 1 {
		t.Fatalf("unpaid withdrawal missing from summary: %v", summary)
	}
}

func TestTournamentPublicRosterEventDoesNotExposeEntryData(t *testing.T) {
	for _, kind := range []string{"entry_update", "payment_update"} {
		event := tournamentRealtimeEvent{ID: 42, Type: kind, Payload: json.RawMessage(`{"entity":{"id":"entry","phone":"secret"}}`)}
		if !tournamentPublicRealtimeEvent(kind, true) {
			t.Fatalf("%s does not refresh a public roster with live scoring disabled", kind)
		}
		got := tournamentEventForSubscription(event, &tournamentRealtimeSubscription{public: true})
		if got.ID != event.ID || got.Type != "roster_update" || string(got.Payload) != "{}" {
			t.Fatalf("unexpected public registration event: %+v", got)
		}
	}
}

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

func TestTournamentRegistrationEventKeepsImageReferences(t *testing.T) {
	entity := map[string]any{
		"teamLogoUrl":     "/api/tournament/players/entry-1/logo?tournamentId=t",
		"photoUrl":        "/api/media/mf-example",
		"partnerPhotoUrl": "data:image/png;base64,ignored",
	}
	payload := tournamentRegistrationEventPayload(map[string]any{"entity": entity})
	got := payload["entity"].(map[string]any)
	if got["teamLogoUrl"] != entity["teamLogoUrl"] || got["photoUrl"] != entity["photoUrl"] || got["partnerPhotoUrl"] != nil {
		t.Fatalf("incorrect image references in registration event: %v", got)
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
			amount_due_satang int default 10000, payload jsonb, created_at timestamptz default now(), version bigint default 1);
		create temp table tournament_files(id text,admin_id text,tournament_id text,kind text,staged bool);
		insert into tournament_files values ('slip','owner','event','payment_slip',false);
		insert into tournament_entries(id,admin_id,tournament_id,division_id,team_name,registration_code,format,source,document_status,payment_status,payload) values
			('rejected','owner','event','division','Team A','code-A','singles','online','approved','unpaid','{"slipStatus":"rejected","slipFileId":"slip"}'),
			('awaiting_slip','owner','event','division','Team B','code-B','singles','public','approved','unpaid','{"checkedIn":"old value"}'),
			('pending_verify','owner','event','division','Team C','code-C','singles','staff','approved','pending_verify','{"slipStatus":"pending","slipFileId":"slip"}'),
			('paid','owner','event','division','Team D','code-D','singles','staff','approved','paid','{}'),
			('partial','owner','event','division','Team E','code-E','singles','online','approved','partial','{}'),
			('withdrawn','owner','event','division','Team G','code-G','singles','online','approved','unpaid','{}'),
			('outside','other','event','division','Team F','code-F','singles','online','approved','paid','{}');
		update tournament_entries set withdrawn_at=now() where id='withdrawn';
		update tournament_entries set checked_in=true,payload=payload||jsonb_build_object(
			'teamLogoUrl','data:image/png;base64,'||repeat('x',2000000),
			'partnerPhotoUrl','data:image/png;base64,'||repeat('x',2000000),'members',jsonb_build_array(
				jsonb_build_object('firstName','Test','photoUrl','data:image/png;base64,'||repeat('x',2000000))))
		where id='pending_verify';
		update tournament_entries set payload=jsonb_build_object(
			'teamLogoUrl','/api/tournament/files/tfile-example','photoUrl','/api/media/mf-example') where id='paid';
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
			for _, path := range []string{"/logo?", "/photo?", "/partner-photo?"} {
				if !strings.Contains(string(summary), "/api/tournament/players/pending_verify"+path) {
					t.Fatalf("missing image endpoint %s in %s", path, summary)
				}
			}
			t.Logf("synthetic payment registration: %d bytes before, %d bytes after projection", before, len(summary))
		}
		if id == "paid" && (!strings.Contains(string(summary), "/api/media/mf-example") || !strings.Contains(string(summary), "/api/tournament/files/tfile-example")) {
			t.Fatalf("stored image links were lost: %s", summary)
		}
		count++
	}
	if err := rows.Err(); err != nil || count != 5 {
		t.Fatalf("expected five scoped rows, got %d (%v)", count, err)
	}
	rows.Close()
	var withdrawn int
	if err := tx.QueryRowContext(t.Context(), `select count(*) from tournament_entries
		where admin_id='owner' and tournament_id='event' and (`+tournamentPlayerRegistrationBucketSQL+`)='withdrawn'`).Scan(&withdrawn); err != nil || withdrawn != 1 {
		t.Fatalf("expected one withdrawn entry regardless of assessment status, got %d (%v)", withdrawn, err)
	}
}
