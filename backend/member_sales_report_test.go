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

func TestMemberSalesPOSShare(t *testing.T) {
	products, shuttles, split, ok := memberSalesPOSComponents([]byte(`{"splitCount":4,"items":[{"productId":"shuttle","quantity":1,"amountSatang":8000},{"productId":"drink","quantity":3,"amountSatang":6000}]}`), 3500, map[string]bool{"shuttle": true})
	if !ok || !split || products.Quantity != "3/4" || products.AmountSatang != 1500 || shuttles.Quantity != "1/4" || shuttles.AmountSatang != 2000 {
		t.Fatalf("unexpected shares products=%+v shuttles=%+v", products, shuttles)
	}
	products.add(products.Quantity, products.AmountSatang, -1)
	if products.Quantity != "0" || products.AmountSatang != 0 {
		t.Fatalf("refund: %+v", products)
	}
}

func TestMemberSalesMatchShare(t *testing.T) {
	state := defaultState("test", "test", "")
	state.Settings.ShuttleFee = 80
	state.History = []Match{{ID: 1, A1: 1, A2: 2, B1: 3, B2: 4, ShuttlePricingMode: shuttlePricingSplit, Shuttles: 1}, {ID: 2, A1: 1, B1: 2, ShuttlePricingMode: shuttlePricingSplit, Shuttles: 1}}
	result := memberSalesShuttleSnapshot(state, 1)
	if result.Quantity != "3/4" || result.AmountSatang != 6000 {
		t.Fatalf("unexpected shuttle share: %+v", result)
	}
	state.History = append(state.History, Match{ID: 3, A1: 1, B1: 2, Shuttles: 1})
	result = memberSalesShuttleSnapshot(state, 1)
	if result.Regular.Quantity != "1" || result.Regular.AmountSatang != 8000 || result.Split.Quantity != "3/4" || result.Split.AmountSatang != 6000 {
		t.Fatalf("unexpected split breakdown: %+v %+v", result.Regular, result.Split)
	}
}

func TestMemberSalesLiveShare(t *testing.T) {
	state := defaultState("test", "test", "")
	state.Session.Type = "liveShare"
	state.Settings.ShuttleFee = 80
	state.Players = []Player{{ID: 1, Active: true}, {ID: 2, Active: true}, {ID: 3, Active: true}, {ID: 4, Active: true}}
	state.LiveShare.PlayerHours = map[string][]int{"1": {18, 19}, "2": {18, 19}, "3": {18}, "4": {18}}
	state.LiveShare.ShuttleHours = map[string]int{"18": 1, "19": 1}
	result := memberSalesShuttleSnapshot(state, 1)
	if result.Quantity != "3/4" || result.AmountSatang != 6000 {
		t.Fatalf("unexpected LiveShare share: %+v", result)
	}
}

func TestMemberSalesShuttleReceiptBreakdown(t *testing.T) {
	state := defaultState("test", "test", "")
	state.Settings.ShuttleFee = 80
	state.History = []Match{{ID: 1, A1: 1, A2: 2, B1: 3, B2: 4, ShuttlePricingMode: shuttlePricingSplit, Shuttles: 1}, {ID: 2, A1: 1, B1: 2, Shuttles: 1}}
	stored := memberSalesShuttleSnapshot(state, 1)
	raw, err := json.Marshal(map[string]any{"shuttleReport": stored})
	if err != nil {
		t.Fatal(err)
	}
	a := &app{}
	result, ok := a.matchReportComponent(t.Context(), memberSalesPayment{Snapshot: raw}, nil)
	if !ok || result.Regular.AmountSatang != 8000 || result.Split.AmountSatang != 2000 {
		t.Fatalf("new receipt: %+v", result)
	}
	legacy, ok := a.matchReportComponent(t.Context(), memberSalesPayment{Snapshot: []byte(`{"shuttleReport":{"quantity":"2","amountSatang":16000},"items":[{"key":"shuttle-default","quantity":2,"amountSatang":16000}]}`)}, nil)
	if !ok || legacy.Regular.Quantity != "2" || legacy.Split.AmountSatang != 0 {
		t.Fatalf("legacy receipt: %+v", legacy)
	}
	unknown, ok := a.matchReportComponent(t.Context(), memberSalesPayment{Snapshot: []byte(`{"shuttleReport":{"quantity":"3/4","amountSatang":6000}}`)}, nil)
	if ok || unknown.Unknown.AmountSatang != 6000 || unknown.Regular.AmountSatang != 0 || unknown.Split.AmountSatang != 0 {
		t.Fatalf("unclassified receipt: %+v", unknown)
	}
}

func TestMemberSalesDateRange(t *testing.T) {
	r := httptest.NewRequest("GET", "/?start=2026-09-01&end=2026-09-01&categories=products,shuttles&order=asc&limit=5", nil)
	f, err := parseMemberSalesFilter(r)
	if err != nil || !f.Ascending || f.Limit != 5 || !f.includes("shuttles") || f.includes("booking") {
		t.Fatalf("filter: %+v %v", f, err)
	}
	if !f.contains(time.Date(2026, 8, 31, 17, 0, 0, 0, time.UTC)) || f.contains(time.Date(2026, 9, 1, 17, 0, 0, 0, time.UTC)) {
		t.Fatal("Bangkok date boundary not respected")
	}
}

func TestMemberSalesReportIntegration(t *testing.T) {
	dsn := os.Getenv("LIVEMATCH_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set LIVEMATCH_TEST_DATABASE_URL to run PostgreSQL integration")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a := &app{db: db}
	id := "member-report-" + randHex(8)
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`insert into admin_users(id,email,name,password_hash,verified_at) values($1,$2,'Report Test','unused',now())`, id, id+"@example.invalid")
	defer func() {
		_, _ = db.Exec(`delete from member_booking_refunds where admin_id=$1`, id)
		_, _ = db.Exec(`delete from admin_users where id=$1`, id)
	}()
	for i, member := range []string{"-a", "-b", "-zero"} {
		exec(`insert into members(id,admin_id,name,phone,profile_token_hash) values($1,$2,$3,$4,$1)`, id+member, id, "Member"+member, strings.Repeat("0", i+1))
		exec(`insert into billing_accounts(id,admin_id,kind,member_id,display_name) values($1,$2,'member',$3,$4)`, id+member+"-account", id, id+member, "Member"+member)
	}
	exec(`insert into admin_default_settings(admin_id,settings) values($1,'{"shuttleBrands":[{"posProductId":"bird"}]}'::jsonb)`, id)
	exec(`insert into sessions(id,name,admin_id,admin_passcode,state) values($1,'Legacy report session',$2,'','{}'::jsonb)`, id+"-session", id)
	exec(`insert into session_settings(session_id,shuttle_brands) values($1,'null'::jsonb)`, id+"-session")
	for _, sale := range []struct {
		key, member, snapshot string
		amount                int64
		paid, voided          string
	}{
		{"one", "-a", `{"splitCount":4,"items":[{"productId":"bird","quantity":1,"amountSatang":8000},{"productId":"water","quantity":4,"amountSatang":12000}]}`, 5000, "2026-09-01T12:00:00+07:00", ""},
		{"two", "-b", `{"items":[{"productId":"water","quantity":2,"amountSatang":4000}]}`, 4000, "2026-09-01T15:00:00+07:00", ""},
		{"refund", "-a", `{"items":[{"productId":"water","quantity":1,"amountSatang":1000}]}`, 1000, "2026-08-30T12:00:00+07:00", "2026-09-01T13:00:00+07:00"},
	} {
		status := "paid"
		if sale.voided != "" {
			status = "void"
		}
		exec(`insert into billing_payments(id,admin_id,billing_account_id,amount_thb,amount_satang,method,status,created_at,voided_at) values($1,$2,$3,$4,$5,'cash',$6,$7::timestamptz,nullif($8,'')::timestamptz)`, id+sale.key, id, id+sale.member+"-account", sale.amount/100, sale.amount, status, sale.paid, sale.voided)
		exec(`insert into billing_payment_allocations(payment_id,source_type,source_id,amount_thb,amount_satang,snapshot) values($1,'pos',$2,$3,$4,$5::jsonb)`, id+sale.key, id+sale.key+"-sale", sale.amount/100, sale.amount, sale.snapshot)
	}
	exec(`insert into booking_courts(id,admin_id,name) values($1,$2,'Court')`, id+"-court", id)
	exec(`insert into bookings(id,admin_id,court_id,member_id,booked_by,booker_name,start_at,end_at,interval_minutes,unit_price_thb,total_price_thb,status,payment_status) values($1,$2,$3,$4,'member','Member','2026-09-04T12:00:00+07:00','2026-09-04T13:00:00+07:00',60,100,100,'confirmed','paid')`, id+"-book", id, id+"-court", id+"-a")
	exec(`insert into booking_payments(id,admin_id,booking_id,member_id,amount_thb,status,reviewed_at) values($1,$2,$3,$4,100,'manual_paid','2026-09-01T12:00:00+07:00')`, id+"-bp", id, id+"-book", id+"-a")
	exec(`insert into bookings(id,admin_id,court_id,member_id,booked_by,booker_name,start_at,end_at,interval_minutes,unit_price_thb,total_price_thb,status,payment_status) values($1,$2,$3,$4,'member','Member','2026-09-04T13:00:00+07:00','2026-09-04T14:00:00+07:00',60,200,200,'cancelled','paid')`, id+"-cancelled", id, id+"-court", id+"-a")
	exec(`insert into booking_payments(id,admin_id,booking_id,member_id,amount_thb,status,reviewed_at) values($1,$2,$3,$4,200,'manual_paid','2026-09-01T12:00:00+07:00')`, id+"-cancelled-pay", id, id+"-cancelled", id+"-a")
	for _, status := range []int{201, 200} {
		refund := httptest.NewRequest("POST", "/", strings.NewReader(`{"requestId":"refund-one","amountSatang":2000,"refundedAt":"2026-09-01T13:00","note":"test refund"}`))
		response := httptest.NewRecorder()
		a.recordMemberBookingRefund(response, refund, id, id+"-book")
		if response.Code != status {
			t.Fatalf("refund response: %d %s", response.Code, response.Body.String())
		}
	}
	r := httptest.NewRequest("GET", "/?start=2026-09-01&end=2026-09-01&categories=products,shuttles,booking&order=desc&limit=all", nil)
	w := httptest.NewRecorder()
	a.writeMemberSalesReport(w, r, id)
	if w.Code != 200 {
		t.Fatalf("report %d: %s", w.Code, w.Body.String())
	}
	var result struct {
		Items      []memberSalesRow
		Total      int
		Incomplete bool
	}
	if err = json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Total != 2 || len(result.Items) != 2 || result.Items[0].MemberID != id+"-a" || result.Items[0].TotalSatang != 12000 || result.Items[0].Shuttles.Quantity != "1/4" || result.Items[0].Booking.AmountSatang != 8000 {
		t.Fatalf("report: %s", w.Body.String())
	}
	if result.Items[0].ProductsRegular.AmountSatang != -1000 || result.Items[0].ProductsSplit.AmountSatang != 3000 || result.Items[0].ShuttlesSplit.AmountSatang != 2000 || result.Items[0].ShuttlesRegular.AmountSatang != 0 {
		t.Fatalf("split breakdown: %s", w.Body.String())
	}
	splitOnly := httptest.NewRecorder()
	a.writeMemberSalesReport(splitOnly, httptest.NewRequest("GET", "/?start=2026-09-01&end=2026-09-01&categories=productsSplit,shuttlesSplit&order=desc&limit=all", nil), id)
	if splitOnly.Code != 200 || !strings.Contains(splitOnly.Body.String(), `"totalSatang":5000`) || strings.Contains(splitOnly.Body.String(), id+"-b") {
		t.Fatalf("split filter: %s", splitOnly.Body.String())
	}
	ascending := httptest.NewRecorder()
	a.writeMemberSalesReport(ascending, httptest.NewRequest("GET", "/?start=2026-09-01&end=2026-09-01&categories=products,shuttles,booking&order=asc&limit=1", nil), id)
	if ascending.Code != 200 || !strings.Contains(ascending.Body.String(), id+"-b") || strings.Contains(ascending.Body.String(), id+"-a") {
		t.Fatalf("ascending limit: %s", ascending.Body.String())
	}
	other := httptest.NewRecorder()
	a.writeMemberSalesReport(other, r, id+"-other")
	if other.Code != 200 || !strings.Contains(other.Body.String(), `"total":0`) {
		t.Fatalf("tenant: %s", other.Body.String())
	}
}
