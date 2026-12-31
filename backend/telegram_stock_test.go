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

func TestBookingTelegramFilters(t *testing.T) {
	for mask := 0; mask < 32; mask++ {
		for _, on := range []bool{false, true} {
			s := telegramLink{BookingOn: on, BookingEvents: bookingEvents{Pending: mask&1 != 0, AutoApproved: mask&2 != 0, AutoRejected: mask&4 != 0, AdminApproved: mask&8 != 0, AdminRejected: mask&16 != 0}}
			for bit, event := range []bookingEvent{pendingReview, autoApproved, autoRejected, adminApproved, adminRejected} {
				if s.allowsBooking(event) != (on && mask&(1<<bit) != 0) {
					t.Fatalf("mask=%d master=%t event=%d", mask, on, event)
				}
			}
		}
	}
}

func TestStockTelegramIntegration(t *testing.T) {
	dsn := os.Getenv("LIVEMATCH_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires test PostgreSQL")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a := &app{db: db}
	ctx := t.Context()
	t.Setenv("APP_BASE_URL", "https://booking.example.invalid")
	t.Setenv("APP_ENCRYPTION_KEY", "qa-fixture-key")
	if err = a.migrate(ctx); err != nil {
		t.Fatal(err)
	}
	type message struct{ path, chat, text, secret, keyboard string }
	calls := make(chan message, 32)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/sendPhoto") {
			f, _, e := r.FormFile("photo")
			if e != nil {
				t.Error(e)
				w.WriteHeader(400)
				return
			}
			f.Close()
		}
		calls <- message{r.URL.Path, r.FormValue("chat_id"), r.FormValue("text") + r.FormValue("caption"), r.FormValue("secret_token"), r.FormValue("reply_markup")}
		w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()
	previous := telegramAPIBaseURL
	telegramAPIBaseURL = srv.URL
	defer func() { telegramAPIBaseURL = previous }()
	id := "test-tg-" + randHex(8)
	owner := adminUser{ID: id, POSRole: "owner", POSActorID: id, POSPermissions: allPOSPermissions()}
	exec := func(query string, args ...any) {
		t.Helper()
		if _, e := db.Exec(query, args...); e != nil {
			t.Fatal(e)
		}
	}
	exec("insert into admin_users(id,email,name,password_hash,verified_at) values($1,$2,'QA','unused',now())", id, id+"@example.invalid")
	defer db.Exec("delete from admin_users where id=$1", id)
	defer db.Exec("delete from activity_logs where actor_id=$1", id)
	exec("insert into admin_features(admin_id,pos_enabled,booking_enabled) values($1,true,true)", id)
	exec("insert into pos_settings(admin_id,secondary_stock_enabled,primary_stock_name,secondary_stock_name) values($1,true,'Main','Reserve')", id)
	if _, err = a.ensureBookingSettings(ctx, id); err != nil {
		t.Fatal(err)
	}
	exec(`insert into pos_products(id,admin_id,name,price_thb,stock_quantity,secondary_stock_quantity,low_stock_threshold,track_stock,unit,image_data)
 values($1,$2,'Water',10,6,2,5,true,'bottle','data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+A9bQAAAAASUVORK5CYII='),
 ($3,$2,'Juice',10,0,10,5,true,'box',''),($4,$2,'Service',10,0,0,5,false,'','')`, id+"a", id, id+"b", id+"c")
	read := func() telegramLink {
		t.Helper()
		s, e := readTelegramLink(ctx, db, id)
		if e != nil {
			t.Fatal(e)
		}
		return s
	}
	request := func(actor adminUser, method string, in telegramInput, code int) string {
		t.Helper()
		raw, _ := json.Marshal(in)
		w := httptest.NewRecorder()
		a.handleAdminPOS(w, httptest.NewRequest(method, "/api/admin/pos/telegram", bytes.NewReader(raw)), actor, "pos/telegram")
		if w.Code != code || strings.Contains(w.Body.String(), "fixture-token") || strings.Contains(w.Body.String(), "pos_token") {
			t.Fatalf("unexpected response %d %s", w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	setPOS := func(in telegramInput) { t.Helper(); in.Revision = read().Revision; request(owner, "PUT", in, 200) }
	saveBooking := func(in telegramInput, code int) {
		t.Helper()
		body, _ := json.Marshal(map[string]any{"openTime": "08:00", "closeTime": "21:00", "intervalMinutes": 60, "useSamePrice": true, "telegramUpdate": in, "blockDurationMinutes": 60})
		w := httptest.NewRecorder()
		a.saveBookingSettings(w, httptest.NewRequest("PUT", "/api/admin/booking/settings", bytes.NewReader(body)), owner)
		if w.Code != code || strings.Contains(w.Body.String(), "fixture-token") {
			t.Fatalf("unexpected booking response %d", w.Code)
		}
	}
	setBooking := func(in telegramInput) { t.Helper(); in.Revision = read().Revision; saveBooking(in, 200) }
	drain := func() {
		t.Helper()
		for range 30 {
			more, e := a.processStockTelegram(ctx)
			if e != nil {
				t.Fatal(e)
			}
			if !more {
				return
			}
		}
		t.Fatal("outbox not drained")
	}
	expect := func(method, chat string, contains ...string) message {
		t.Helper()
		select {
		case c := <-calls:
			if !strings.HasSuffix(c.path, method) || c.chat != chat {
				t.Fatalf("unexpected call %+v", c)
			}
			for _, part := range contains {
				if !strings.Contains(c.text, part) {
					t.Fatalf("missing %s in %s", part, c.text)
				}
			}
			return c
		case <-time.After(2 * time.Second):
			t.Fatalf("missing %s", method)
			return message{}
		}
	}
	silent := func() {
		t.Helper()
		drain()
		if len(calls) != 0 {
			t.Fatalf("unexpected call %+v", <-calls)
		}
	}
	qty := func(n int) {
		t.Helper()
		exec("update pos_products set stock_quantity=$2 where id=$1", id+"a", n)
		drain()
	}
	defaults := bookingEvents{Pending: true, AutoApproved: true, AutoRejected: true}
	if read().BookingEvents != defaults {
		t.Fatal("new tenant defaults")
	}
	request(adminUser{ID: id, POSRole: "cashier"}, "GET", telegramInput{}, 403)
	setBooking(telegramInput{BotToken: "123:booking-fixture-token", ChatID: "111", Enabled: true})
	expect("setWebhook", "")
	in := telegramInput{Enabled: true, BotToken: "456:pos-fixture-token", ChatID: "222", Primary: true}
	setPOS(in)
	drain()
	m := expect("sendMessage", "222", "Main", "Juice", "หมด")
	if strings.Contains(m.text, "Service") || strings.Contains(m.text, "Reserve") {
		t.Fatal(m)
	}
	in.BotToken = ""
	request(owner, "GET", in, 200)
	request(owner, "PUT", in, 400) // stale version
	in.Secondary = true
	setPOS(in)
	drain()
	m = expect("sendMessage", "222", "Reserve", "Water", "2 bottle")
	if strings.Contains(m.text, "Main") {
		t.Fatal(m)
	}
	setPOS(in)
	silent()
	qty(5)
	expect("sendPhoto", "222", "ใกล้หมด", "Water", "Main", "5 bottle")
	qty(4)
	qty(1)
	silent()
	qty(0)
	expect("sendPhoto", "222", "สินค้าหมด")
	qty(10)
	qty(0)
	expect("sendPhoto", "222", "สินค้าหมด")
	silent()
	qty(8)
	tx, _ := db.Begin()
	if _, err = tx.Exec("update pos_products set stock_quantity=2 where id=$1", id+"a"); err != nil {
		t.Fatal(err)
	}
	tx.Rollback()
	silent()
	exec("update pos_products set stock_quantity=4,secondary_stock_quantity=4 where id=$1", id+"a")
	drain()
	expect("sendPhoto", "222", "Main", "4 bottle")
	exec("update pos_products set secondary_stock_quantity=0 where id=$1", id+"a")
	drain()
	expect("sendPhoto", "222", "Reserve", "สินค้าหมด")
	in.Source = "booking"
	setPOS(in)
	qty(8)
	qty(3)
	expect("123:booking-fixture-token/sendPhoto", "111", "Water")
	setBooking(telegramInput{Source: "booking", Enabled: false, ChatID: "333"})
	qty(0)
	expect("sendPhoto", "333", "สินค้าหมด")
	var count int
	if e := db.QueryRow("select count(*) from booking_telegram_delivery where admin_id=$1", id).Scan(&count); e != nil || count != 0 {
		t.Fatal("booking should be muted")
	}
	if read().BookingEvents != defaults {
		t.Fatal("legacy client changed defaults")
	}
	all := defaults
	all.AdminApproved = true
	all.AdminRejected = true
	setBooking(telegramInput{Source: "pos", Enabled: true, BookingEvents: &all})
	hook := expect("456:pos-fixture-token/setWebhook", "")
	var chat string
	checkBooking := func(want string) {
		t.Helper()
		if e := db.QueryRow("select telegram_chat_id from booking_telegram_delivery where admin_id=$1", id).Scan(&chat); e != nil || chat != want {
			t.Fatalf("chat %q, want %q: %v", chat, want, e)
		}
	}
	checkBooking("222")
	in.Source = "pos"
	in.ChatID = "444"
	in.Enabled = false
	setPOS(in)
	checkBooking("444")
	saveBooking(telegramInput{Source: "pos", Enabled: true, Revision: read().Revision - 1, BookingEvents: &bookingEvents{}}, 400)
	if read().BookingEvents != all {
		t.Fatal("POS changed booking choices")
	}
	member := id + "-member"
	exec("insert into members(id,admin_id,name,phone,active,profile_token_hash,profile_token) values($1,$2,'QA member',$3,true,$4,$1)", member, id, "08"+randHex(4), tokenDigest(member))

	// Verify the actual booking review handlers against the shared bot, including a rejected old group.
	exec("insert into booking_courts(id,admin_id,name,price_per_interval,sort_order,active) values($1,$2,'QA Court',150,1,true)", id+"court", id)
	var hookID string
	if e := db.QueryRow("select telegram_webhook_id from booking_settings where admin_id=$1", id).Scan(&hookID); e != nil {
		t.Fatal(e)
	}
	day := time.Now().In(bangkokLocation).AddDate(0, 0, 2)
	for i, action := range []string{"approve", "reject", "approve", "reject", "retry", "fallback", "autoReject"} {
		if i == 2 {
			setBooking(telegramInput{Source: "pos", Enabled: false, BookingEvents: &bookingEvents{}})
			if read().BookingOn {
				t.Fatal("master still enabled")
			}
			setBooking(telegramInput{Source: "pos", Enabled: true})
			hook = expect("456:pos-fixture-token/setWebhook", "")
			if e := db.QueryRow("select telegram_webhook_id from booking_settings where admin_id=$1", id).Scan(&hookID); e != nil {
				t.Fatal(e)
			}
			setBooking(telegramInput{Source: "pos", Enabled: true})
			if read().BookingEvents != (bookingEvents{}) {
				t.Fatal("explicitly muted events lost")
			}
		}
		if i == 4 {
			setBooking(telegramInput{Source: "pos", Enabled: true, BookingEvents: &defaults})
		}
		start := time.Date(day.Year(), day.Month(), day.Day(), 12+i, 0, 0, 0, bangkokLocation)
		booking, e := a.createBookingTx(ctx, id, id+"court", member, "member", "QA booking", start, start.Add(time.Hour), "hold")
		if e != nil {
			t.Fatal(e)
		}
		exec("insert into booking_payments(id,admin_id,booking_id,member_id,amount_thb,status) values($1,$2,$3,$4,150,'pending')", booking.ID, id, booking.ID, member)
		exec("update bookings set status='pending_review',payment_status='pending' where id=$1", booking.ID)

		if i == 4 || i == 5 {
			exec("update booking_payments set verification_status='pending_retry' where id=$1", booking.ID)
			a.notifyAdminBooking(ctx, id, booking.ID)
			silent()
			job := bookingSlipOKRetryJob{BookingID: booking.ID, PaymentID: booking.ID, AdminID: id}
			result := slipOKResult{Status: "manual_review"}
			want := "รอตรวจสอบ"
			if i == 4 {
				result.Status = "passed"
				result.Passed = true
				want = "Auto Slip"
			}
			for range 2 {
				if err := a.finishBookingSlipOKRetry(ctx, job, result); err != nil {
					t.Fatal(err)
				}
			}
			got := expect("sendMessage", "444", want)
			if (got.keyboard != "") != (i == 5) {
				t.Fatal("wrong retry keyboard")
			}
			silent()
			continue
		}
		if i == 6 {
			exec("update bookings set status='rejected',decision_source='auto_slip' where id=$1", booking.ID)
			a.notifyAdminBooking(ctx, id, booking.ID)
			if expect("sendMessage", "444", "ปฏิเสธการจองอัตโนมัติ").keyboard != "" {
				t.Fatal("unexpected review actions")
			}
			continue
		}
		a.notifyAdminBooking(ctx, id, booking.ID)
		if i < 2 {
			expect("456:pos-fixture-token/sendMessage", "444", "QA booking")
		} else {
			silent()
		}
		callback := func(group int, want int, status string) {
			t.Helper()
			raw, _ := json.Marshal(map[string]any{"callback_query": map[string]any{"id": "qa", "data": "booking:" + action + ":" + booking.ID, "from": map[string]int{"id": 123}, "message": map[string]any{"message_id": 1, "chat": map[string]int{"id": group}}}})
			req := httptest.NewRequest("POST", "/api/booking-telegram/webhook/"+hookID, bytes.NewReader(raw))
			req.Header.Set("X-Telegram-Bot-Api-Secret-Token", hook.secret)
			w := httptest.NewRecorder()
			a.handleBookingTelegramWebhook(w, req)
			if w.Code != want || want == 200 && !strings.Contains(w.Body.String(), `"status":"`+status+`"`) {
				t.Fatalf("callback %d %s", w.Code, w.Body.String())
			}
		}
		callback(222, 403, "")
		callback(444, 200, "ok")
		expect("456:pos-fixture-token/answerCallbackQuery", "")
		expect("editMessageReplyMarkup", "444")
		if i < 2 {
			expect("sendMessage", "444")
		}
		callback(444, 200, "already_done")
		expect("answerCallbackQuery", "")
		expect("editMessageReplyMarkup", "444")
		a.notifyAdminBooking(ctx, id, booking.ID)
		silent()
		var status string
		want := []string{"confirmed", "rejected"}[i%2]
		if e = db.QueryRow("select status from bookings where id=$1", booking.ID).Scan(&status); e != nil || status != want {
			t.Fatalf("%s: %s, %v", action, status, e)
		}
	}
	qty(10)
	qty(2)
	silent()
	in.Source = ""
	setPOS(in)
	expect("123:booking-fixture-token/setWebhook", "")
	checkBooking("333")
	if s := read(); s.POSChat != "444" || s.BookingChat != "333" || s.Source != "" {
		t.Fatal("lost separate credentials")
	}
	in.Enabled = true
	setPOS(in)
	drain()
	expect("sendMessage", "444", "Reserve", "Main")
	exec("update pos_products set stock_quantity=8 where id=$1", id+"b")
	exec("update pos_products set stock_quantity=4 where id=$1", id+"b")
	drain()
	expect("sendMessage", "444", "Juice", "4 box")
	// Two empty products in one sale produce a single text-only message.
	exec("update pos_products set stock_quantity=0 where admin_id=$1 and track_stock", id)
	drain()
	expect("sendMessage", "444", "Main", "🔴 Water · หมด", "🔴 Juice · หมด", "รวม 2 รายการ")
	silent()
	// Separate movements waiting in the same poll, across both locations.
	exec("update pos_products set stock_quantity=9,secondary_stock_quantity=9 where admin_id=$1 and track_stock", id)
	silent()
	exec("update pos_products set stock_quantity=3 where id=$1", id+"a")
	exec("update pos_products set secondary_stock_quantity=0 where id=$1", id+"b")
	telegramAPIBaseURL = "http://127.0.0.1:1"
	drain()
	if e := db.QueryRow("select count(*) from pos_telegram_outbox where admin_id=$1 and attempts=1", id).Scan(&count); e != nil || count != 2 {
		t.Fatalf("expected both rows queued for retry, count %d", count)
	}
	telegramAPIBaseURL = srv.URL
	exec("update pos_telegram_outbox set due_at=now() where admin_id=$1", id)
	drain()
	expect("sendMessage", "444", "Main", "Reserve", "🟠 Water · เหลือ 3 bottle", "🔴 Juice · หมด", "รวม 2 รายการ")
	silent()
	qty(8)
	telegramAPIBaseURL = "http://127.0.0.1:1"
	qty(2)
	if e := db.QueryRow("select count(*) from pos_telegram_outbox where admin_id=$1 and attempts=1", id).Scan(&count); e != nil || count != 1 {
		t.Fatalf("expected retry, count %d", count)
	}
	telegramAPIBaseURL = srv.URL
	exec("update pos_telegram_outbox set due_at=now() where admin_id=$1", id)
	drain()
	expect("sendPhoto", "444", "2 bottle")
	silent()
	// Exercise the business handlers, including stock reservation before payment.
	qty(6)
	exec("update pos_products set price_satang=1000 where id=$1", id+"a")
	post := func(input any) *http.Request {
		data, _ := json.Marshal(input)
		return httptest.NewRequest("POST", "/", bytes.NewReader(data))
	}
	held := httptest.NewRecorder()
	a.createPOSSale(held, post(map[string]any{"requestId": id + "hold", "action": "hold", "buyerType": "member", "buyerId": member, "expectedTotalSatang": 1000, "items": []map[string]any{{"productId": id + "a", "quantity": 1}}}), owner)
	if held.Code != 201 {
		t.Fatal(held.Body.String())
	}
	var sale struct{ SaleID string }
	if err = json.Unmarshal(held.Body.Bytes(), &sale); err != nil {
		t.Fatal(err)
	}
	drain()
	expect("sendPhoto", "444", "5 bottle")
	silent()
	var account string
	if err = db.QueryRow("select billing_account_id from pos_sales where id=$1", sale.SaleID).Scan(&account); err != nil {
		t.Fatal(err)
	}
	payment, err := a.settleBillingAccountWithDiscount(ctx, owner, account, "cash", 1000, 1000, "", true, "pos", "amount", 0, 0, settlementExpectation{Sources: []billingLine{{SourceType: "pos", SourceID: sale.SaleID, AmountSatang: 1000}}, RequestID: id + "-payment", RequestHash: id})
	if err != nil {
		t.Fatal(err)
	}
	silent()
	refund := httptest.NewRecorder()
	a.voidPOSPayment(refund, post(map[string]string{"note": "QA refund"}), owner, payment.PaymentID)
	if refund.Code >= 300 {
		t.Fatal(refund.Body.String())
	}
	silent()
	transfer := httptest.NewRecorder()
	a.adjustPOSStockBatch(transfer, post(posStockBatchRequest{Name: "transfer QA", Mode: "transfer", SourceStockLocation: "primary", DestinationStockLocation: "secondary", Items: []posStockBatchItemInput{{ProductID: id + "a", Quantity: 2}}}), owner)
	if transfer.Code >= 300 {
		t.Fatal(transfer.Body.String())
	}
	drain()
	expect("sendPhoto", "444", "Main", "4 bottle")
	silent()
	adjustment := httptest.NewRecorder()
	a.adjustPOSStock(adjustment, post(map[string]int{"delta": -4}), owner, id+"a")
	if adjustment.Code >= 300 {
		t.Fatal(adjustment.Body.String())
	}
	drain()
	expect("sendPhoto", "444", "สินค้าหมด")
	silent()
	// Cross-account and Backoffice reuse must fail before any webhook call.
	tx, err = db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	for _, other := range []string{"", "another-store"} {
		if reserveTelegramBot(ctx, tx, other, "456:pos-fixture-token") == nil {
			t.Fatal("accepted bot from another account")
		}
	}
}
