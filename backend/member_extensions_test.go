package main

import (
	"database/sql"
	"encoding/json"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestMemberRankRules(t *testing.T) {
	c := rankConfig{Tiers: []int{0, 10, 20, 30}, Visit: rankRule{On: true, Points: 1}, Sources: []string{"pos", "booking", "game"}}
	d := map[string]*rankDay{"a": {games: 5, pos: 2, visits: 1, bills: []int64{6000, 6000}, bookings: []float64{.75}}}
	for mode, want := range map[string]float64{"once": 1, "source": 3, "each": 8} {
		c.VisitMode = mode
		if got, _ := c.score(d); got != want {
			t.Fatal(mode, got)
		}
	}
	c.VisitMode = "each"
	c.Visit.Limited = true
	c.Visit.Limit = 2
	c.Booking = rankRule{On: true, Points: 20}
	if v, tier := c.score(d); v != 17 || tier != "silver" {
		t.Fatal(v, tier)
	}
	c.Visit.On = false
	c.Booking.On = false
	c.Pay = rankRule{On: true, Points: 10}
	c.Baht = 100
	d["b"] = &rankDay{bills: []int64{8000}}
	for mode, want := range map[string]float64{"day": 10, "bill": 0, "ratio": 20, "carry": 20} {
		c.PayMode = mode
		if got, _ := c.score(d); got != want {
			t.Fatal(mode, got)
		}
	}
	c.PayMode = "ratio"
	delete(d, "b")
	if v, _ := c.score(d); v != 12 {
		t.Fatal(v)
	}
	monday := time.Date(2026, 12, 28, 3, 0, 0, 0, memberSalesLocation)
	if rankMonday(monday) != monday || !rankMonday(monday.Add(-time.Second)).Equal(monday.AddDate(0, 0, -7)) {
		t.Fatal("wrong week")
	}
}
func TestMemberEntry(t *testing.T) {
	for _, tc := range []struct {
		raw        string
		paid, want int64
		ok         bool
	}{
		{`{"items":[{"key":"entry","amountSatang":5000},{"key":"shuttle","amountSatang":5000}]}`, 8000, 4000, true},
		{`{"items":[{"key":"entry","amountSatang":5000},{"key":"settled-credit","amountSatang":-5000}]}`, 3000, 0, true},
		{"{}", 1000, 0, false},
	} {
		got, ok := memberEntryComponent(memberSalesPayment{Snapshot: []byte(tc.raw), Amount: tc.paid})
		if got.AmountSatang != tc.want || ok != tc.ok {
			t.Fatal(got, ok)
		}
	}
}
func TestMemberExtensionsPostgres(t *testing.T) {
	dsn := os.Getenv("LIVEMATCH_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("test db required")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a := &app{db: db}
	ctx := t.Context()
	id := "rank-" + randHex(8)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, e := db.Exec(q, args...); e != nil {
			t.Fatal(e)
		}
	}
	exec(memberExtensionsSchema)
	exec("insert into admin_users(id,email,name,password_hash,verified_at) values($1,$2,'QA','unused',now())", id, id+"@example.invalid")
	defer db.Exec("delete from admin_users where id=$1", id)
	defer db.Exec("delete from activity_logs where actor_id=$1", id)
	if err = a.ensureSystemMemberTypes(ctx, id); err != nil {
		t.Fatal(err)
	}
	exec(`insert into members(id,admin_id,name,phone,profile_token_hash,created_at)
 select $1::text||i,$1,'Match QA',i::text,$1||i,now() - interval '2 months' from generate_series(1,2001) i`, id)
	var club string
	if e := db.QueryRow("select id from member_types where admin_id=$1 and code='club'", id).Scan(&club); e != nil {
		t.Fatal(e)
	}
	for _, n := range []int{2000, 2001} {
		body, _ := json.Marshal(map[string]any{"search": "Match QA", "target": club, "total": n})
		w := httptest.NewRecorder()
		a.changeFilteredTypes(w, httptest.NewRequest("PUT", "/", strings.NewReader(string(body))), id)
		if n == 2000 && w.Code != 409 || n == 2001 && w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	var count int
	if e := db.QueryRow("select count(*) from members where admin_id=$1 and member_type_id=$2", id, club).Scan(&count); e != nil || count != 2001 {
		t.Fatal(count, e)
	}
	for _, method := range []string{"PUT", "GET"} {
		w := httptest.NewRecorder()
		a.privateMember(w, httptest.NewRequest(method, "/", strings.NewReader(`{"first":"sample","national":"0000000000000"}`)), id, id+"1")
		if w.Code != 200 || !strings.Contains(w.Body.String(), "sample") {
			t.Fatal(method, w.Code)
		}
	}
	w := httptest.NewRecorder()
	a.privateMember(w, httptest.NewRequest("GET", "/", nil), "other", id+"1")
	if w.Code != 404 {
		t.Fatal(w.Code)
	}
	exec("insert into billing_accounts(id,admin_id,member_id,kind,display_name) values($1,$1,$2,'member','Test')", id, id+"1")
	exec("insert into billing_payments(id,admin_id,billing_account_id,method,amount_thb,amount_satang,created_at) values($1,$1,$1,'cash',120,12000,'2026-12-21 12:00+07')", id)
	exec("insert into sessions(id,admin_id,name,admin_passcode,state) values($1,$1,'QA','','{}')", id)
	defer db.Exec("delete from sessions where id=$1", id)
	exec("insert into session_settings(session_id) values($1)", id)
	exec("insert into players(session_id,id,name,member_id) values($1,1,'Gold',$2),($1,2,'Bronze',$3)", id, id+"3", id+"2")
	exec("insert into matches(session_id,id,phase,level,a1,a2,b1,b2,status,finished_on) values($1,1,'history','light',1,0,2,0,'finished','2026-12-21T02:00:00Z'),($1,2,'history','light',1,0,2,0,'cancelled','2026-12-22T01:00:00Z')", id)
	exec(`insert into player_payment_events(session_id,player_id,paid,member_id,amount_satang,created_at,sales_snapshot)
 values($1,1,true,$2,6000,'2026-12-21 12:00+07','{"items":[{"key":"entry","amountSatang":5000},{"key":"shuttle","amountSatang":1000},{"key":"settled-credit","amountSatang":-6000}]}')`, id, id+"3")
	w = httptest.NewRecorder()
	a.writeMemberSalesReport(w, httptest.NewRequest("GET", "/?start=2026-12-21&end=2026-12-21&categories=entry&order=desc&limit=all", nil), id)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"totalSatang":5000`) {
		t.Fatal(w.Body.String())
	}
	exec("insert into booking_courts(id,admin_id,name) values($1,$1,'QA')", id)
	exec(`insert into bookings(id,admin_id,court_id,member_id,booked_by,booker_name,start_at,end_at,interval_minutes,unit_price_thb,total_price_thb,status,payment_status,booking_batch_id,decision_at)
 select $1||i,$1,$1,$2,'member','QA','2027-01-01'::timestamptz+i*interval '1 hour','2027-01-01'::timestamptz+(i+1)*interval '1 hour',60,200,200,'confirmed','paid',$1,'2026-12-23 12:00+07' from generate_series(1,2)i`, id, id+"4")
	exec("insert into member_booking_refunds(id,admin_id,booking_group_id,member_id,amount_satang,refunded_at) values($1,$1,$1,$2,10000,'2026-12-24 12:00+07')", id, id+"4")
	defer db.Exec("delete from member_booking_refunds where admin_id=$1", id)
	exec("insert into tournament_people(id,admin_id,first_name,phone) values($1,$1,'QA','5')", id)
	exec("update members set created_at=now() where id=$1", id+"6")
	if n, e := a.purgeUnused(ctx, id); e != nil || n != 1995 {
		t.Fatal(n, e)
	}
	c := rankConfig{Booking: rankRule{On: true, Points: 20}, Game: rankRule{On: true, Points: 5}, Enabled: true, Start: "2026-12-01", PayMode: "ratio", VisitMode: "once", Baht: 100, Pay: rankRule{On: true, Points: 10}, Tiers: []int{0, 10, 20, 30}}
	raw, _ := json.Marshal(c)
	exec("insert into member_rank_settings(admin_id,config) values($1,$2)", id, raw)
	now := time.Date(2026, 12, 28, 3, 0, 0, 0, memberSalesLocation)
	if err = a.evaluateRanks(ctx, id, now); err != nil {
		t.Fatal(err)
	}
	var tier string
	var v float64
	if e := db.QueryRow("select points,tier from member_ranks where admin_id=$1 and member_id=$2", id, id+"1").Scan(&v, &tier); e != nil || tier != "silver" || v != 12 {
		t.Fatal(v, tier, e)
	}
	for member, want := range map[string]float64{"3": 11, "4": 45, "2": 5} {
		if e := db.QueryRow("select points from member_ranks where admin_id=$1 and member_id=$2", id, id+member).Scan(&v); e != nil || v != want {
			t.Fatal(member, v, e)
		}
	}
	state, e := a.loadSessionState(ctx, id, false, false)
	if e != nil || len(state.Players) != 2 || state.Players[0].Rank != "silver" || state.Players[1].Rank != "bronze" {
		t.Fatal("queue ranks", e, state.Players)
	}
	if e := a.evaluateRanks(ctx, id, now); e != sql.ErrNoRows {
		t.Fatal("evaluated twice", e)
	}

	vip := func(owner string, flag bool, code int) {
		t.Helper()
		w := httptest.NewRecorder()
		body, _ := json.Marshal(map[string]any{"id": id + "3", "vip": flag})
		a.rankVIP(w, httptest.NewRequest("PUT", "/", strings.NewReader(string(body))), owner)
		if w.Code != code {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	check := func(rank string, enabled bool) {
		t.Helper()
		state, e := a.loadSessionState(ctx, id, false, false)
		if e != nil || state.Players[0].Rank != rank || state.Players[0].RankEnabled != enabled {
			t.Fatal("unexpected frame", rank, e, state.Players)
		}
	}
	vip("another", true, 404)
	vip(id, true, 200)
	vip(id, true, 200)
	check("vip", true)
	w = httptest.NewRecorder()
	a.rankVIP(w, httptest.NewRequest("GET", "/?q=Match", nil), id)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"vip":true`) {
		t.Fatal(w.Body.String())
	}
	exec("update member_rank_settings set config=jsonb_set(config,'{enabled}','false') where admin_id=$1", id)
	check("", false)
	exec("update member_rank_settings set config=jsonb_set(config,'{enabled}','true') where admin_id=$1", id)
	check("vip", true)
	exec("insert into player_payment_events(session_id,player_id,paid,member_id,amount_satang,created_at) values($1,1,true,$2,10000,$3)", id, id+"3", now.Add(time.Hour))
	var total int
	if e := a.runRankEvaluation(ctx, id, now.Add(48*time.Hour), true, &total); e != nil || total != 6 {
		t.Fatal(total, e)
	}
	check("vip", true)
	vip(id, false, 200)
	check("gold", true)
	if e := a.evaluateRanks(ctx, id, now.Add(48*time.Hour)); e != sql.ErrNoRows {
		t.Fatal("stale cycle", e)
	}
	if e := a.evaluateRanks(ctx, id, now.AddDate(0, 0, 7)); e != nil {
		t.Fatal(e)
	}

	// Hold the weekly lock while a second connection attempts a manual run.
	lock, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Rollback()
	if _, err = lock.Exec("select 1 from member_rank_settings where admin_id=$1 for update", id); err != nil {
		t.Fatal(err)
	}
	w = httptest.NewRecorder()
	a.manualRankEvaluation(w, httptest.NewRequest("POST", "/", nil), id)
	if w.Code != 409 {
		t.Fatalf("concurrent evaluation returned %d", w.Code)
	}
	lock.Rollback()
	check("gold", true)
	// Force a score overflow after the old rows were deleted. They must roll back.
	exec("update member_rank_settings set config=jsonb_set(config,'{pay,points}','1000000') where admin_id=$1", id)
	exec("insert into player_payment_events(session_id,player_id,paid,member_id,amount_satang,created_at) values($1,1,true,$2,2000000000000,$3)", id, id+"3", now.Add(time.Hour))
	if err = a.runRankEvaluation(ctx, id, now.AddDate(0, 0, 8), true, &total); err == nil {
		t.Fatal("expected numeric overflow")
	}
	check("gold", true)
	wake, stop := a.queueSignals.listen(id, "rank")
	defer stop()
	vip(id, true, 200)
	select {
	case <-wake:
	default:
		t.Fatal("missing rank notification")
	}
	exec("insert into players(session_id,id,name) values($1,3,'Guest')", id)
	state, e = a.loadSessionState(ctx, id, false, false)
	if e != nil || len(state.Players) != 3 || !state.Players[2].RankEnabled || state.Players[2].Rank != "" {
		t.Fatal("guest", e)
	}

	summary := func(owner, query string) (int, map[string]int) {
		t.Helper()
		w := httptest.NewRecorder()
		a.rankOverview(w, httptest.NewRequest("GET", "/?"+query, nil), owner)
		var result struct {
			Total  int
			Counts map[string]int
			Items  []struct{ ID, Tier, Frame string }
		}
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil {
			t.Fatal(w.Body.String())
		}
		if query == "frame=vip" && (len(result.Items) != 1 || result.Items[0].ID != id+"3" || result.Items[0].Tier != "gold" || result.Items[0].Frame != "vip") {
			t.Fatal(result)
		}
		return result.Total, result.Counts
	}
	if n, counts := summary(id, "frame=vip"); n != 1 || counts["vip"] != 1 || counts["gold"] != 0 {
		t.Fatal(n, counts)
	}
	if n, _ := summary("other", ""); n != 0 {
		t.Fatal("cross tenant")
	}
	if n, counts := summary(id, "q=Match"); n != 6 || counts["bronze"] != 3 {
		t.Fatal(n, counts)
	}
	exec("update member_rank_settings set config=jsonb_set(config,'{enabled}','false') where admin_id=$1", id)
	if n, counts := summary(id, "frame=none"); n != 6 || counts["none"] != 6 {
		t.Fatal(n, counts)
	}
}
