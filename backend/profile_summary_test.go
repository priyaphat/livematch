package main

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func profileFixture(t *testing.T) (*app, string, string) {
	dsn := os.Getenv("LIVEMATCH_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires QA PostgreSQL")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	a := &app{db: db}
	if err = a.migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err = a.migrateMediaSchema(t.Context()); err != nil {
		t.Fatal(err)
	}
	id := "profile-" + randHex(6)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`insert into admin_users(id,email,name,password_hash) values($1,$1||'@test.invalid','Test','unused')`, id)
	exec(`insert into public_users(id,google_sub,email,google_name) values($1,$1,$1||'@test.invalid','Player')`, id)
	t.Cleanup(func() {
		db.Exec("delete from admin_users where id=$1", id)
		db.Exec("delete from public_users where id=$1", id)
	})
	exec(`insert into admin_features(admin_id,booking_enabled,member_enabled) values($1,true,true) on conflict(admin_id) do update set booking_enabled=true`, id)
	exec(`insert into booking_settings(admin_id,public_token_hash,public_token) values($1,$1,$1)`, id)
	exec(`insert into members(id,admin_id,public_user_id,name,phone,profile_token_hash) values($1,$1,$1,'พิม','0812345678',$2)`, id, tokenDigest(id))
	exec(`insert into member_rank_settings(admin_id,config) values($1,'{"enabled":true,"tiers":[0,50,100,200]}')`, id)
	exec(`insert into member_ranks(admin_id,member_id,tier,points) values($1,$1,'silver',73.25)`, id)
	exec(`insert into booking_courts(id,admin_id,name,price_per_interval) values($1,$1,'สนาม 2',120)`, id)
	exec(`insert into bookings(id,admin_id,court_id,member_id,start_at,end_at,interval_minutes,unit_price_thb,total_price_thb,status,payment_status,hold_expires_at,booking_batch_id)
select $1||n,$1,$1,$1,now()+interval '1 day'*n,now()+interval '1 day'*n+interval '1 hour',60,120,120,case when n<=3 then 'hold' else 'confirmed' end,case when n<=3 then 'unpaid' else 'paid' end,now()+interval '30 minutes',case when n<=2 then $1||'batch' else null end from generate_series(1,13) n`, id)
	if err = insertAuthSessionWithPersistence(t.Context(), db, publicSessionKind, id, id, true); err != nil {
		t.Fatal(err)
	}
	return a, id, authCookieName(publicSessionKind)
}
func TestProfileSummaryPostgres(t *testing.T) {
	a, id, cookie := profileFixture(t)
	read := func(user string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "/api/profile/"+id, nil)
		r.AddCookie(&http.Cookie{Name: cookie, Value: user})
		w := httptest.NewRecorder()
		a.handleProfile(w, r)
		return w
	}
	w := read(id)
	var out struct {
		SlipHolds, Bookings []bookingRecord
		Rank                struct {
			Points float64
			Frame  string
		}
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil || len(out.SlipHolds) != 3 || len(out.Bookings) != 10 || out.Bookings[9].Status != "confirmed" || out.Rank.Points != 73.25 || out.Rank.Frame != "silver" {
		t.Fatalf("summary %d %+v", w.Code, out.Rank)
	}
	_, other, _ := profileFixture(t)

	if read(other).Code == 200 || a.profileRank(t.Context(), other, id) != nil {
		t.Fatal("cross-account data")
	}
	if h, e := a.profileHolds(t.Context(), other, id); e != nil || len(h) != 0 {
		t.Fatal("cross-venue holds")
	}
	a.db.Exec("update members set rank_vip=true where id=$1", id)
	if a.profileRank(t.Context(), id, id).(map[string]any)["frame"] != "vip" {
		t.Fatal("vip")
	}
	a.db.Exec("update member_rank_settings set config=jsonb_set(config,'{enabled}','false') where admin_id=$1", id)
	if a.profileRank(t.Context(), id, id) != nil {
		t.Fatal("disabled")
	}
}
