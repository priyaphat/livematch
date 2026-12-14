package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestUmpirePracticeScoresAndResetsWithoutDatabase(t *testing.T) {
	for _, format := range []string{"singles", "doubles"} {
		t.Run(format, func(t *testing.T) {
			a := &app{}
			post := func(path string, body any, want int) map[string]any {
				t.Helper()
				raw, _ := json.Marshal(body)
				r := httptest.NewRequest(http.MethodPost, "/api/public-tournament/umpire-practice"+path, bytes.NewReader(raw))
				r.RemoteAddr = "192.0.2.1:1234"
				w := httptest.NewRecorder()
				a.handlePublicTournamentRoutes(w, r)
				if w.Code != want {
					t.Fatalf("%s: status %d want %d, response %s", path, w.Code, want, w.Body)
				}
				result := map[string]any{}
				_ = json.Unmarshal(w.Body.Bytes(), &result)
				return result
			}
			post("/match-real/event", map[string]any{}, 404)
			result := post("", map[string]any{"format": format, "bestOfSets": 2}, 201)
			match := result["match"].(map[string]any)
			id := match["id"].(string)
			path := "/" + id + "/event"
			athletes := match["teamAPlayers"].([]any)
			if (format == "singles" && len(athletes) != 1) || (format == "doubles" && len(athletes) != 2) {
				t.Fatalf("invalid practice roster: %v", athletes)
			}
			count := 0
			makeEvent := func(kind string, payload map[string]any) tournamentScoreRequest {
				count++
				return tournamentScoreRequest{EventID: fmt.Sprint(count), Type: kind, Payload: payload,
					ExpectedVersion: int64(match["version"].(float64)), ScoreEpoch: match["scoreEpoch"].(string)}
			}
			event := func(kind string, payload map[string]any, want int) map[string]any {
				response := post(path, makeEvent(kind, payload), want)
				if want == 200 {
					match = response["match"].(map[string]any)
				}
				return response
			}
			assertScore := func(a, b int) {
				t.Helper()
				set := match["sets"].([]any)[int(match["currentSet"].(float64))-1].(map[string]any)
				if int(set["scoreA"].(float64)) != a || int(set["scoreB"].(float64)) != b {
					t.Fatalf("score=%v want %d–%d", set, a, b)
				}
			}
			assertScore(0, 0)
			event("point_A", nil, 409)
			kickoff := map[string]any{"serverTeam": "B", "serverPlayerIndex": 1, "receiverPlayerIndex": 1}
			event("start_match", kickoff, 200)
			expectedIndex := 0
			if format == "doubles" {
				expectedIndex = 1
			}
			if match["servingTeam"] != "B" || int(match["servingPlayerIndex"].(float64)) != expectedIndex ||
				int(match["courtPositions"].(map[string]any)["A"].([]any)[0].(float64)) != expectedIndex {
				t.Fatalf("incorrect initial service setup: %v", match)
			}
			if format == "singles" {
				event("toggle_server_player", nil, 409)
			}
			point := makeEvent("point_A", nil)
			match = post(path, point, 200)["match"].(map[string]any)
			assertScore(1, 0)
			replayed := post(path, point, 200)
			if replayed["replayed"] != true || replayed["match"].(map[string]any)["version"] != match["version"] {
				t.Fatal("duplicate point changed the match")
			}
			event("undo", map[string]any{"targetTimelineId": point.EventID}, 200)
			assertScore(0, 0)
			event("change_ends", nil, 200)
			event("interval", map[string]any{"reason": "พักฝึก"}, 200)
			event("card", map[string]any{"team": "A", "cardType": "yellow", "reason": "ฝึกออกใบเตือน"}, 200)
			if len(match["timeline"].([]any)) < 3 {
				t.Fatal("tools were not recorded in the practice timeline")
			}
			event("end_set", nil, 409)
			for i := 0; i < 21; i++ {
				event("point_A", nil, 200)
			}
			event("end_set", nil, 200)
			for i := 0; i < 21; i++ {
				event("point_B", nil, 200)
			}
			event("end_set", nil, 409)
			if format == "singles" {
				event("end_set", map[string]any{"tieDecision": "draw"}, 200)
				if match["winner"] != "draw" || match["locked"] != true {
					t.Fatal("tied practice match did not close")
				}
				event("restart_match", map[string]any{"confirmation": "เริ่มใหม่", "reason": "ทดสอบ"}, 409)
				return
			}
			event("end_set", map[string]any{"tieDecision": "deciding_set"}, 200)
			assertScore(0, 0)
			if match["currentSet"] != float64(3) {
				t.Fatal("no deciding set opened")
			}
			stalePoint := makeEvent("point_A", nil)
			event("restart_match", map[string]any{"reason": "ฝึกรีเซ็ต"}, 400)
			event("restart_match", map[string]any{"confirmation": "เริ่มใหม่", "reason": "ฝึกรีเซ็ต"}, 200)
			assertScore(0, 0)
			if match["status"] != "scheduled" || match["currentSet"] != float64(1) || len(match["timeline"].([]any)) != 0 {
				t.Fatal("restart did not clear practice score")
			}
			if post(path, stalePoint, 409)["code"] != "score_epoch_conflict" {
				t.Fatal("point from previous practice run was not rejected")
			}
			event("start_match", kickoff, 200)
			for range 2 {
				for range 21 {
					event("point_A", nil, 200)
				}
				event("end_set", nil, 200)
			}
			event("end_match", map[string]any{"winner": "A"}, 200)
			if match["winner"] != "A" || match["locked"] != true {
				t.Fatal("practice result was not confirmed")
			}
		})
	}
}

func TestUmpirePracticeStoreCapacityAndExpiry(t *testing.T) {
	a := &app{}
	now := time.Now()
	for range umpirePracticeLimit {
		a.createUmpirePractice(httptest.NewRecorder(), "singles", 3, now)
	}
	w := httptest.NewRecorder()
	a.createUmpirePractice(w, "singles", 3, now)
	if w.Code != 503 {
		t.Fatalf("capacity returned %d", w.Code)
	}
	for id := range a.umpirePractice.sessions {
		status, _ := a.umpirePractice.apply(id, tournamentScoreRequest{}, now.Add(umpirePracticeLifetime))
		if status != 404 {
			t.Fatalf("expired practice returned %d", status)
		}
		break
	}
	w = httptest.NewRecorder()
	a.createUmpirePractice(w, "doubles", 2, now.Add(umpirePracticeLifetime))
	if w.Code != 201 || len(a.umpirePractice.sessions) != 1 {
		t.Fatalf("expired practice capacity not reclaimed, status %d", w.Code)
	}
}
