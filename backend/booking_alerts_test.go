package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestBookingVenueNameAndAlerts(t *testing.T) {
	dsn := os.Getenv("LIVEMATCH_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires test PostgreSQL")
	}
	t.Setenv("APP_ENCRYPTION_KEY", "fixture-key")
	t.Setenv("BOOKING_SLIP_STORAGE_DIR", t.TempDir())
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
	exec := func(q string, args ...any) {
		t.Helper()
		if _, e := db.ExecContext(ctx, q, args...); e != nil {
			t.Fatal(e)
		}
	}
	type alert struct{ method, text, keyboard, chat string }
	sent := make(chan alert, 32)
	bot := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
		if method == "sendPhoto" {
			file, _, e := r.FormFile("photo")
			if e != nil {
				t.Error(e)
				return
			}
			file.Close()
		}
		sent <- alert{method, r.FormValue("caption") + r.FormValue("text"), r.FormValue("reply_markup"), r.FormValue("chat_id")}
		if method == "sendMessage" && r.FormValue("chat_id") == "102" {
			// Simulate a slow, unavailable bot after the administrator has reviewed the slip.
			time.Sleep(150 * time.Millisecond)
			w.WriteHeader(503)
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	}))
	defer bot.Close()
	old := telegramAPIBaseURL
	telegramAPIBaseURL = bot.URL
	defer func() { telegramAPIBaseURL = old }()
	next := func() alert {
		t.Helper()
		select {
		case x := <-sent:
			return x
		case <-time.After(3 * time.Second):
			t.Fatal("missing notification")
			return alert{}
		}
	}
	uid := "venue-claim-" + randHex(6)
	ip := "[2001:db8::" + randHex(2) + "]:4321"
	defer db.Exec("delete from request_rate_limits where rate_key=$1", "member-claim:"+clientIP(&http.Request{RemoteAddr: ip}))
	for _, user := range []string{uid, uid + "-other"} {
		exec(`insert into public_users(id,google_sub,email,google_name) values($1,$1,$1||'@test.invalid','Google Name')`, user)
		defer db.Exec("delete from public_users where id=$1", user)
		defer db.Exec("delete from activity_logs where actor_id=$1", user)
		if err = insertAuthSessionWithPersistence(ctx, db, publicSessionKind, user, user, true); err != nil {
			t.Fatal(err)
		}
	}
	req := func(method, path, user string, body []byte) *http.Request {
		r := httptest.NewRequest(method, path, bytes.NewReader(body))
		r.RemoteAddr = ip
		r.AddCookie(&http.Cookie{Name: authCookieName(publicSessionKind), Value: user})
		return r
	}
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/fail") {
			writeJSON(w, 200, map[string]any{"success": false, "message": "test failure"})
			return
		}
		writeJSON(w, 200, map[string]any{"success": true, "data": map[string]any{"success": true, "amount": 200, "transRef": uid}})
	}))
	defer provider.Close()
	prev := slipOKAPIBaseURL
	slipOKAPIBaseURL = provider.URL
	defer func() { slipOKAPIBaseURL = prev }()
	for i, want := range []string{"ปุ้ย", "ปุ้ย BPPS", "Google Name", "ชื่อใหม่", "สนามผ่าน", "สนามปฏิเสธ"} {
		id := fmt.Sprintf("%s-%d", uid, i)
		chat := fmt.Sprint(101 + i)
		exec(`insert into admin_users(id,email,name,password_hash) values($1,$1||'@test.invalid','Owner','unused')`, id)
		defer db.Exec("delete from admin_users where id=$1", id)
		defer db.Exec("delete from activity_logs where actor_id=$1", id)
		exec(`insert into admin_features(admin_id,booking_enabled) values($1,true)`, id)
		settings, e := a.ensureBookingSettings(ctx, id)
		if e != nil {
			t.Fatal(e)
		}
		encrypted, e := encryptSecret("100:fixture")
		if e != nil {
			t.Fatal(e)
		}
		exec(`update booking_settings set open_time='16:00',close_time='22:00',interval_minutes=60,allow_overnight=true,use_same_price=true,
 telegram_bot_token=$2,telegram_chat_id=$3,telegram_webhook_id=$1,telegram_secret_hash=$4 where admin_id=$1`, id, encrypted, chat, tokenDigest(id))
		exec(`insert into telegram_preferences(admin_id,booking_admin_approved,booking_admin_rejected) values($1,$2,$2)`, id, i != 3)
		if i >= 4 {
			branch := "pass"
			if i == 5 {
				branch = "fail"
			}
			exec(`update booking_settings set slipok_enabled=true,slipok_branch_id=$2,slipok_api_key=$3,slipok_limit_enabled=false where admin_id=$1`, id, branch, encrypted)
			defer db.Exec("delete from slipok_logs where admin_id=$1", id)
		}
		if i != 3 {
			existing := want
			if i == 2 {
				existing = "  "
			}
			phone := []string{"0812345678", "+66812345678", "66812345678"}[i%3]
			exec(`insert into members(id,admin_id,name,phone,profile_token_hash) values($1,$1,$2,$3,$1)`, id, existing, phone)
		}
		claim := func(user, phone, name string, code int) {
			t.Helper()
			body, _ := json.Marshal(map[string]string{"tenant": settings.PublicToken, "phone": phone, "name": name})
			w := httptest.NewRecorder()
			a.handlePublicAuth(w, req("POST", "/api/public-auth/claim", user, body))
			if w.Code != code || strings.Contains(w.Body.String(), want) {
				t.Fatalf("claim %d: %s", w.Code, w.Body)
			}
		}
		name := "Google Name"
		if i == 2 {
			name = ""
		}
		if i == 3 {
			name = want
		}
		claim(uid, "+66 81-234-5678", name, 200)
		if i == 0 {
			claim(uid, "0812345678", "overwrite", 200)
			claim(uid+"-other", "(081) 234-5678", "not owner", 409)
		}
		me := httptest.NewRecorder()
		a.handlePublicAuth(me, req("GET", "/api/public-auth/me?tenant="+settings.PublicToken, uid, nil))
		var profile struct{ Member struct{ Name string } }
		if json.Unmarshal(me.Body.Bytes(), &profile) != nil || profile.Member.Name != want {
			t.Fatalf("me %d: expected venue member %q", me.Code, want)
		}
		exec(`insert into booking_courts(id,admin_id,name,price_per_interval,sort_order,active) values($1,$1,'Court 1',100,1,true)`, id)
		day := time.Now().In(bangkokLocation).AddDate(0, 0, 2).Format("2006-01-02")
		items := []map[string]string{}
		for _, hour := range []int{16, 18} {
			items = append(items, map[string]string{"courtId": id, "startAt": fmt.Sprintf("%sT%d:00", day, hour), "endAt": fmt.Sprintf("%sT%d:00", day, hour+1)})
		}
		body, _ := json.Marshal(map[string]any{"items": items, "expectedTotal": 200})
		hold := httptest.NewRecorder()
		a.createPublicHold(hold, req("POST", "/hold", uid, body), id, "")
		var result struct{ BatchID string }
		if hold.Code != 201 || json.Unmarshal(hold.Body.Bytes(), &result) != nil || result.BatchID == "" {
			t.Fatalf("hold %d: %s", hold.Code, hold.Body)
		}
		exec("update members set name='Edited later' where admin_id=$1", id)
		var form bytes.Buffer
		writer := multipart.NewWriter(&form)
		part, e := writer.CreateFormFile("slip", "receipt.png")
		if e != nil {
			t.Fatal(e)
		}
		part.Write(testPNG(t))
		writer.Close()
		upload := req("POST", "/slip", uid, form.Bytes())
		upload.Header.Set("Content-Type", writer.FormDataContentType())
		w := httptest.NewRecorder()
		a.uploadBookingSlip(w, upload, id, result.BatchID)
		if (i != 5 && w.Code != 200) || (i == 5 && (w.Code != http.StatusLocked || !strings.Contains(w.Body.String(), "booking_blacklisted"))) {
			t.Fatalf("slip %d: %s", w.Code, w.Body)
		}
		pending := next()
		if pending.method != "sendPhoto" || pending.chat != chat || !strings.Contains(pending.text, want) || !strings.Contains(pending.text, "2 ช่วง") || !strings.Contains(pending.text, "200 บาท") {
			t.Fatalf("batch photo %+v", pending)
		}
		if i >= 4 {
			status, title := "confirmed", "Auto Slip"
			if i == 5 {
				status, title = "rejected", "ปฏิเสธการจองอัตโนมัติ"
			}
			var count int
			if e = db.QueryRow("select count(*) from bookings where admin_id=$1 and status=$2 and decision_source='auto_slip'", id, status).Scan(&count); e != nil || count != 2 || pending.keyboard != "" || !strings.Contains(pending.text, title) {
				t.Fatalf("wrong auto decision %d %v %+v", count, e, pending)
			}
			select {
			case x := <-sent:
				t.Fatalf("unexpected result %+v", x)
			case <-time.After(80 * time.Millisecond):
			}
			t.Logf("venue %d: 1 auto result photo, %d slots %s", i+1, count, status)
			continue
		}
		var keyboard struct {
			Rows [][]struct {
				Data string `json:"callback_data"`
			} `json:"inline_keyboard"`
		}
		if json.Unmarshal([]byte(pending.keyboard), &keyboard) != nil || len(keyboard.Rows) != 1 || len(keyboard.Rows[0]) != 2 {
			t.Fatal("missing review buttons")
		}
		callback := keyboard.Rows[0][0].Data
		bookingID := strings.TrimPrefix(callback, "booking:approve:")
		action, status, title := "approve", "confirmed", "อนุมัติการจองแล้ว"
		if i%2 == 1 {
			action, status, title = "reject", "rejected", "ปฏิเสธการจองแล้ว"
		}
		web := func() {
			w := httptest.NewRecorder()
			a.reviewBookingHTTP(w, httptest.NewRequest("POST", "/review", strings.NewReader(`{"action":"`+action+`","note":"test"}`)), id, bookingID, "admin", id)
			if w.Code != 200 {
				t.Errorf("review %d: %s", w.Code, w.Body)
			}
		}
		if i == 2 {
			done := make(chan struct{})
			go func() { defer close(done); web() }()
			raw := fmt.Sprintf(`{"callback_query":{"id":"test","data":"%s","from":{"id":1},"message":{"message_id":1,"chat":{"id":%s}}}}`, callback, chat)
			r := httptest.NewRequest("POST", "/api/booking-telegram/webhook/"+id, strings.NewReader(raw))
			r.Header.Set("X-Telegram-Bot-Api-Secret-Token", id)
			resp := httptest.NewRecorder()
			a.handleBookingTelegramWebhook(resp, r)
			<-done
			if resp.Code != 200 {
				t.Fatal(resp.Code)
			}
		} else {
			web()
		}
		web()
		expected := 1
		if i == 2 {
			expected = 3
		}
		if i == 3 {
			expected = 0
		}
		methods := map[string]int{}
		for range expected {
			got := next()
			methods[got.method]++
			if got.method == "sendMessage" && (got.chat != chat || !strings.Contains(got.text, want) || !strings.Contains(got.text, title)) {
				t.Fatalf("wrong result %+v", got)
			}
		}
		if i != 3 && methods["sendMessage"] != 1 || i == 2 && (methods["answerCallbackQuery"] != 1 || methods["editMessageReplyMarkup"] != 1) {
			t.Fatal(methods)
		}
		var count int
		if e = db.QueryRow("select count(*) from bookings where admin_id=$1 and status=$2 and booker_name=$3", id, status, want).Scan(&count); e != nil || count != 2 {
			t.Fatalf("snapshot/status: %d %v", count, e)
		}
		select {
		case x := <-sent:
			t.Fatalf("unexpected alert %+v", x)
		case <-time.After(80 * time.Millisecond):
		}
		if i == 0 {
			exec(`insert into members(id,admin_id,name,phone,profile_token_hash) values($1,$2,'duplicate','+66812345678',$1)`, id+"dup", id)
			claim(uid, "0812345678", "ambiguous", 409)
		}
		t.Logf("venue %d: 1 photo, %d group result(s), %d slots %s", i+1, methods["sendMessage"], count, status)
	}
}
