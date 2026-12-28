package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestQueueSignalIsolation(t *testing.T) {
	var s queueSignals
	ch, cancel := s.listen("session-a", "12")
	s.notify("session-a", "11")
	s.notify("session-b", "12")
	s.notify("session-a", "")
	select {
	case <-ch:
		t.Fatal("wrong call released the listener")
	default:
	}
	s.notify("session-a", "12")
	select {
	case <-ch:
	default:
		t.Fatal("no signal")
	}
	cancel()
	if len(s.subscribers) != 0 {
		t.Fatal("retained listener")
	}
}

func TestThumbnailVariant(t *testing.T) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 800, 400))); err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest("GET", "/photo?thumb=1", nil)
	serve := func(r *http.Request) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		w.Header().Set("Cache-Control", "private, max-age=300")
		if !serveThumbnail(w, r, bytes.NewReader(buf.Bytes()), `"photo-test"`) {
			t.Fatal("no thumbnail")
		}
		return w
	}
	w := serve(request)
	cfg, err := jpeg.DecodeConfig(w.Body)
	if err != nil || cfg.Width != 192 || cfg.Height != 96 || w.Header().Get("ETag") == `"photo-test"` || !strings.Contains(w.Header().Get("Cache-Control"), "private") {
		t.Fatalf("bad preview %+v %v", cfg, err)
	}
	request.Header.Set("If-None-Match", w.Header().Get("ETag"))
	if serve(request).Code != http.StatusNotModified {
		t.Fatal("lost thumbnail validation")
	}
	bad := bytes.NewReader([]byte("damaged"))
	if serveThumbnail(w, request, bad, `"bad"`) || bad.Len() != 7 {
		t.Fatal("original fallback unavailable")
	}
	if serveThumbnail(w, httptest.NewRequest("GET", "/photo", nil), bytes.NewReader(buf.Bytes()), `"photo-test"`) {
		t.Fatal("full image was replaced")
	}
}

func TestQueuePlaybackPostgres(t *testing.T) {
	dsn := os.Getenv("LIVEMATCH_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set LIVEMATCH_TEST_DATABASE_URL for queue integration")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a := &app{db: db}
	ctx := t.Context()
	if err = a.migrate(ctx); err != nil {
		t.Fatal(err)
	}
	id := "queue-test-" + randHex(6)
	if _, err = db.ExecContext(ctx, "insert into sessions(id,name,admin_passcode,state) values($1,'qa','0000','{}')", id); err != nil {
		t.Fatal(err)
	}
	defer db.Exec("delete from sessions where id=$1", id)
	for i := 1; i <= 3; i++ {
		call, err := a.recordQueueAnnouncement(ctx, id, i, fmt.Sprint(i), []int{1, 2, 3, 4}, true)
		if err != nil || call.Sequence != int64(i) || !call.Synced {
			t.Fatalf("save %v %v", call, err)
		}
	}
	act := func(n int, op string, wait bool) map[string]bool {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/", strings.NewReader(fmt.Sprintf(`{"sequence":%d,"action":"%s","wait":%t}`, n, op, wait)))
		a.controlQueuePlayback(w, r, id)
		var result map[string]bool
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil {
			t.Fatalf("%d %s", w.Code, w.Body.String())
		}
		return result
	}
	if !act(2, "play", false)["busy"] {
		t.Fatal("skipped first call")
	}
	for i := 1; i <= 3; i++ {
		if i == 1 {
			go func() {
				for n := 0; n < 100; n++ {
					time.Sleep(10 * time.Millisecond)
					p, e := a.readQueuePlayback(ctx, id)
					if e != nil {
						return
					}
					if p.Phase == "preparing" {
						a.queueSignals.notify(id, "1")
						return
					}
				}
			}()
		}
		start := time.Now()
		if !act(i, "play", i == 1)["playing"] || time.Since(start) > 1500*time.Millisecond {
			t.Fatal("readiness did not release playback")
		}
		if act(i, "play", false)["playing"] {
			t.Fatal("repeated call")
		}
		p, e := a.readQueuePlayback(ctx, id)
		if e != nil || p.Sequence != int64(i) || p.Phase != "playing" || p.MatchID != i {
			t.Fatalf("wrong call %+v %v", p, e)
		}
		if !act(i, "finish", false)["ok"] {
			t.Fatal("finish")
		}
	}
}
