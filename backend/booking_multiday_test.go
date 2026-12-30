package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestPublicBookingMultiDayConflictPostgres(t *testing.T) {
	dsn := os.Getenv("LIVEMATCH_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set LIVEMATCH_TEST_DATABASE_URL for booking integration")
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
	adminID := "booking-multiday-" + randHex(6)
	courtID := adminID + "-court"
	firstUser, secondUser := adminID+"-first", adminID+"-second"
	firstMember, secondMember := firstUser+"-member", secondUser+"-member"
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`insert into admin_users(id,email,name,password_hash) values($1,$1||'@test.invalid','Owner','unused')`, adminID)
	defer db.Exec(`delete from admin_users where id=$1`, adminID)
	for _, player := range []struct{ user, member, phone string }{
		{firstUser, firstMember, "0812345678"},
		{secondUser, secondMember, "0812345679"},
	} {
		user, member := player.user, player.member
		exec(`insert into public_users(id,google_sub,email,google_name) values($1,$1,$1||'@test.invalid','Booker')`, user)
		defer db.Exec(`delete from public_users where id=$1`, user)
		exec(`insert into members(id,admin_id,public_user_id,name,phone,profile_token_hash) values($1,$2,$3,'Booker',$4,$1)`, member, adminID, user, player.phone)
		if err = insertAuthSessionWithPersistence(ctx, db, publicSessionKind, user, user, true); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = a.ensureBookingSettings(ctx, adminID); err != nil {
		t.Fatal(err)
	}
	exec(`update booking_settings set open_time='16:00',close_time='22:00',interval_minutes=60,allow_overnight=true,use_same_price=true where admin_id=$1`, adminID)
	exec(`insert into booking_courts(id,admin_id,name,price_per_interval,sort_order,active) values($1,$2,'Court 1',100,1,true)`, courtID, adminID)
	dayOne := time.Now().In(bangkokLocation).AddDate(0, 0, 1).Format("2006-01-02")
	dayTwo := time.Now().In(bangkokLocation).AddDate(0, 0, 2).Format("2006-01-02")
	item := func(day, start, end string) map[string]string {
		return map[string]string{"courtId": courtID, "startAt": day + "T" + start, "endAt": day + "T" + end}
	}
	hold := func(user string, items ...map[string]string) *httptest.ResponseRecorder {
		t.Helper()
		body, err := json.Marshal(map[string]any{"items": items, "expectedTotal": len(items) * 100})
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(http.MethodPost, "/api/public-booking/example/hold", bytes.NewReader(body))
		r.AddCookie(&http.Cookie{Name: authCookieName(publicSessionKind), Value: user})
		w := httptest.NewRecorder()
		a.createPublicHold(w, r, adminID, "")
		return w
	}
	firstSelection := item(dayOne, "16:00", "17:00")
	contestedSelection := item(dayTwo, "16:00", "17:00")
	// The second user checks out after the first user selected both dates.
	winner := hold(secondUser, contestedSelection)
	if winner.Code != http.StatusCreated {
		t.Fatalf("winning hold: %d %s", winner.Code, winner.Body.String())
	}
	loser := hold(firstUser, firstSelection, contestedSelection)
	if loser.Code != http.StatusConflict || !strings.Contains(loser.Body.String(), "ถูกจองหรือล็อก") {
		t.Fatalf("conflicting multi-day hold: %d %s", loser.Code, loser.Body.String())
	}
	var bookings, occupancies, firstBookings int
	err = db.QueryRow(`select count(*),count(*) filter (where member_id=$2) from bookings where admin_id=$1`, adminID, firstMember).Scan(&bookings, &firstBookings)
	if err != nil || bookings != 1 || firstBookings != 0 {
		t.Fatalf("failed batch must roll back every booking: total=%d first=%d err=%v", bookings, firstBookings, err)
	}
	err = db.QueryRow(`select count(*) from booking_occupancies where admin_id=$1 and active`, adminID).Scan(&occupancies)
	if err != nil || occupancies != 1 {
		t.Fatalf("failed batch must roll back every occupancy: count=%d err=%v", occupancies, err)
	}
	// The first user's previously free slot can still be booked, together with an
	// alternative time on the second day.
	retry := hold(firstUser, firstSelection, item(dayTwo, "17:00", "18:00"))
	if retry.Code != http.StatusCreated {
		t.Fatalf("retry across two days: %d %s", retry.Code, retry.Body.String())
	}
	err = db.QueryRow(`select count(*) from booking_occupancies where admin_id=$1 and active`, adminID).Scan(&occupancies)
	if err != nil || occupancies != 3 {
		t.Fatalf("successful retry occupancies=%d err=%v", occupancies, err)
	}
}
