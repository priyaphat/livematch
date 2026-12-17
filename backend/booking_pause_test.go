package main

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestBookingPausePostgres(t *testing.T) {
	dsn := os.Getenv("LIVEMATCH_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set LIVEMATCH_TEST_DATABASE_URL for booking pause integration")
	}
	ctx := t.Context()
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a := &app{db: db}
	if err = a.migrate(ctx); err != nil {
		t.Fatal(err)
	}
	id := "booking-pause-" + randHex(6)
	user := id + "-user"
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`insert into admin_users(id,email,name,password_hash) values($1,$1||'@test.invalid','Owner','unused')`, id)
	defer db.ExecContext(ctx, `delete from admin_users where id=$1`, id)
	exec(`insert into public_users(id,google_sub,email,google_name) values($1,$1,$1||'@test.invalid','Booker')`, user)
	defer db.ExecContext(ctx, `delete from public_users where id=$1`, user)
	exec(`insert into members(id,admin_id,public_user_id,name,phone,profile_token_hash) values($1,$2,$3,'Booker','0812345678',$1)`, id+"-member", id, user)
	if err = insertAuthSessionWithPersistence(ctx, db, publicSessionKind, user, user, true); err != nil {
		t.Fatal(err)
	}
	if _, err = a.ensureBookingSettings(ctx, id); err != nil {
		t.Fatal(err)
	}
	save := func(extra string) {
		t.Helper()
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodPut, "/api/admin/booking/settings",
			strings.NewReader(`{"openTime":"16:00","closeTime":"22:00","intervalMinutes":60,"blockDurationMinutes":60`+extra+`}`))
		a.saveBookingSettings(w, r, adminUser{ID: id})
		if w.Code != 200 {
			t.Fatalf("save settings: %d %s", w.Code, w.Body.String())
		}
	}
	availability := func(etag string, paused bool) string {
		t.Helper()
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/api/public-booking/sample/availability?date="+time.Now().In(bangkokLocation).Format("2006-01-02"), nil)
		r.Header.Set("If-None-Match", etag)
		a.writeBookingOverview(w, r, id, false)
		var body struct{ BookingPaused, BookingAcceptanceOpen bool }
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || w.Code != 200 || body.BookingPaused != paused || body.BookingAcceptanceOpen == paused {
			t.Fatalf("booking availability after pause=%v: %d %s (%v)", paused, w.Code, w.Body.String(), err)
		}
		if current := w.Header().Get("ETag"); current != "" && current != etag {
			return current
		}
		t.Fatal("availability ETag did not change")
		return ""
	}
	openETag := availability("", false)
	save(`,"bookingPaused":true`)
	pausedETag := availability(openETag, true)
	save("") // Older clients omit the new property.
	settings, err := a.ensureBookingSettings(ctx, id)
	if err != nil || !settings.BookingPaused {
		t.Fatalf("older settings request cleared pause: %+v, %v", settings, err)
	}
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, "/api/public-booking/example/hold", strings.NewReader(`{"courtId":"any-court"}`))
	r.AddCookie(&http.Cookie{Name: authCookieName(publicSessionKind), Value: user})
	a.createPublicHold(w, r, id, "")
	if w.Code != 403 || !strings.Contains(w.Body.String(), `"code":"booking_paused"`) {
		t.Fatalf("direct hold bypasses pause: %d %s", w.Code, w.Body.String())
	}
	save(`,"bookingPaused":false`)
	availability(pausedETag, false)
}
