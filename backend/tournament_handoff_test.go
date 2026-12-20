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

func TestTournamentHandoffIntegration(t *testing.T) {
	dsn := os.Getenv("LIVEMATCH_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("PostgreSQL integration database not configured")
	}
	t.Setenv("APP_BASE_URL", "https://match.example.invalid")
	t.Setenv("TOURNAMENT_BASE_URL", "https://tournament.example.invalid")
	t.Setenv("APP_ALLOWED_ORIGINS", "http://localhost:5173,http://127.0.0.1:5173,https://alternate.example.invalid")
	t.Setenv("TOURNAMENT_PORT", "5181")
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a := &app{db: db}
	if err = a.migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err = a.migrateTournament(t.Context()); err != nil {
		t.Fatal(err)
	}
	owner := "handoff-" + randHex(8)
	if _, err = db.Exec(`insert into admin_users(id,email,name,password_hash,verified_at) values($1,$2,'Handoff QA','unused',now())`, owner, owner+"@example.invalid"); err != nil {
		t.Fatal(err)
	}
	defer db.Exec(`delete from admin_users where id=$1`, owner)
	if _, err = db.Exec(`insert into admin_features(admin_id,tournament_enabled) values($1,true) on conflict(admin_id) do update set tournament_enabled=true`, owner); err != nil {
		t.Fatal(err)
	}
	source := randHex(24)
	if err = insertAuthSession(t.Context(), db, adminSessionKind, owner, source); err != nil {
		t.Fatal(err)
	}
	issue := func() string {
		r := httptest.NewRequest("POST", "/api/auth/tournament/handoff", nil)
		r.Header.Set("Origin", "https://match.example.invalid")
		r.AddCookie(&http.Cookie{Name: authCookieName(adminSessionKind), Value: source})
		w := httptest.NewRecorder()
		a.handleTournamentHandoff(w, r)
		if w.Code != 200 {
			t.Fatalf("issue: %d %s", w.Code, w.Body.String())
		}
		var response struct{ Code string }
		if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
			t.Fatal(err)
		}
		return response.Code
	}
	redeem := func(code, origin string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/api/auth/tournament/handoff/redeem", strings.NewReader(`{"code":"`+code+`"}`))
		r.Header.Set("Origin", origin)
		r.Header.Set("Content-Type", "application/json")
		// A browser may already have a Tournament cookie on its target origin.
		// The Match-origin exchange must still succeed with a fresh, valid code.
		r.AddCookie(&http.Cookie{Name: authCookieName(adminSessionKind), Value: source})
		w := httptest.NewRecorder()
		a.withCORS(http.HandlerFunc(a.handleAuthRoutes)).ServeHTTP(w, r)
		return w
	}
	code := issue()
	if w := redeem(code, "https://other.example.invalid"); w.Code != 403 {
		t.Fatalf("wrong origin: %d", w.Code)
	}
	if w := redeem(code, "https://alternate.example.invalid"); w.Code != 401 {
		t.Fatalf("code redeemed by another allowed origin: %d", w.Code)
	}
	w := redeem(code, "https://match.example.invalid")
	if w.Code != 200 {
		t.Fatalf("redeem: %d %s", w.Code, w.Body.String())
	}
	r := httptest.NewRequest("GET", "/api/auth/tournament/me", nil)
	for _, cookie := range w.Result().Cookies() {
		if cookie.Name == authCookieName(adminSessionKind) && cookie.Value != "" {
			if !cookie.HttpOnly {
				t.Fatal("session cookie must be HttpOnly")
			}
			r.AddCookie(cookie)
		}
	}
	if principal, ok := a.currentTournamentPrincipal(t.Context(), r); !ok || principal.AdminID != owner || principal.Role != "owner" {
		t.Fatal("handoff did not authenticate the same owner")
	}
	if w := redeem(code, "https://match.example.invalid"); w.Code != 401 {
		t.Fatalf("replay: %d", w.Code)
	}
	code = issue()
	formRequest := httptest.NewRequest("POST", "/api/auth/tournament/handoff/redeem", strings.NewReader("code="+code))
	formRequest.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	formRequest.Header.Set("Origin", "https://match.example.invalid")
	formResponse := httptest.NewRecorder()
	a.withCORS(http.HandlerFunc(a.handleAuthRoutes)).ServeHTTP(formResponse, formRequest)
	if formResponse.Code != http.StatusSeeOther || formResponse.Header().Get("Location") != "/" {
		t.Fatalf("form redirect: %d %s", formResponse.Code, formResponse.Body.String())
	}
	code = issue()
	if _, err = db.Exec(`update tournament_login_handoffs set expires_at=now()-interval '1 second' where token_hash=$1`, tokenDigest(code)); err != nil {
		t.Fatal(err)
	}
	if w := redeem(code, "https://match.example.invalid"); w.Code != 401 {
		t.Fatalf("expired: %d", w.Code)
	}
	code = issue()
	if _, err = db.Exec(`update admin_features set tournament_enabled=false where admin_id=$1`, owner); err != nil {
		t.Fatal(err)
	}
	if w := redeem(code, "https://match.example.invalid"); w.Code != 401 {
		t.Fatalf("disabled feature: %d", w.Code)
	}
}

func TestTournamentHandoffDestination(t *testing.T) {
	t.Setenv("APP_BASE_URL", "https://match.example.invalid")
	t.Setenv("APP_ALLOWED_ORIGINS", "http://localhost:5173,http://127.0.0.1:5173,https://alternate.example.invalid")
	t.Setenv("TOURNAMENT_BASE_URL", "https://tournament.example.invalid")
	t.Setenv("TOURNAMENT_PORT", "5181")
	for origin, want := range map[string]string{
		"http://localhost:5173":             "http://localhost:5181",
		"http://127.0.0.1:5173":             "http://127.0.0.1:5181",
		"https://match.example.invalid":     "https://tournament.example.invalid",
		"https://alternate.example.invalid": "https://tournament.example.invalid",
	} {
		got, err := tournamentHandoffDestination(origin)
		if err != nil || got != want {
			t.Errorf("%s: got %q, want %q, err=%v", origin, got, want, err)
		}
	}
	if _, err := tournamentHandoffDestination("https://untrusted.example.invalid"); err == nil {
		t.Fatal("untrusted origin accepted")
	}
}
