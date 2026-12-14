package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	umpirePracticeLifetime  = 30 * time.Minute
	umpirePracticeLimit     = 64
	umpirePracticeMaxEvents = 1024
	umpirePracticeMaxState  = 256 << 10
)

type umpirePracticeSession struct {
	match     json.RawMessage
	version   int64
	expiresAt time.Time
	events    map[string]struct{}
}

type umpirePracticeStore struct {
	sync.Mutex
	sessions map[string]*umpirePracticeSession
}

func (a *app) handleUmpirePractice(w http.ResponseWriter, r *http.Request, path string) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<10))
	if path == "umpire-practice" {
		if !requireBookingRate(w, r, "umpire-practice-create", 30, time.Minute) {
			return
		}
		var input struct {
			Format     string
			BestOfSets int
		}
		if decoder.Decode(&input) != nil || (input.Format != "singles" && input.Format != "doubles") ||
			(input.BestOfSets != 0 && input.BestOfSets != 2 && input.BestOfSets != 3) {
			writeJSON(w, 400, map[string]string{"error": "กรุณาเลือกรูปแบบและจำนวนเซตสำหรับฝึก"})
			return
		}
		if input.BestOfSets == 0 {
			input.BestOfSets = 3
		}
		a.createUmpirePractice(w, input.Format, input.BestOfSets, time.Now())
		return
	}

	parts := strings.Split(path, "/")
	if len(parts) != 3 || !strings.HasPrefix(parts[1], "practice-") || len(parts[1]) != len("practice-")+48 || parts[2] != "event" {
		http.NotFound(w, r)
		return
	}
	if !requireBookingRate(w, r, "umpire-practice-event", 480, time.Minute) {
		return
	}
	var event tournamentScoreRequest
	if decoder.Decode(&event) != nil || event.EventID == "" || len(event.EventID) > 80 {
		writeJSON(w, 400, map[string]string{"error": "เหตุการณ์ฝึกไม่ถูกต้อง"})
		return
	}
	if event.Payload == nil {
		event.Payload = map[string]any{}
	}
	a.applyUmpirePracticeEvent(w, parts[1], event, time.Now())
}

func (a *app) createUmpirePractice(w http.ResponseWriter, format string, bestOfSets int, now time.Time) {
	id := "practice-" + randHex(24)
	playersA, playersB := []string{"นักกีฬาฝึก A1"}, []string{"นักกีฬาฝึก B1"}
	if format == "doubles" {
		playersA, playersB = append(playersA, "นักกีฬาฝึก A2"), append(playersB, "นักกีฬาฝึก B2")
	}
	rules := map[string]any{
		"bestOfSets": bestOfSets, "pointsPerSet": 21, "settingEnabled": true, "winByTwo": true,
		"maxCapPoint": 30, "changeEndsInDecidingSetAt": 11, "intervalAt": 11, "timeoutPerMatch": 1, "goldenPoint": false,
	}
	match := map[string]any{
		"id": id, "version": 1, "tournamentId": "practice", "matchCode": "DEMO-01",
		"divisionId": format, "format": format, "stage": "group", "courtId": "สนามฝึก 1",
		"scheduledTime": "", "estimatedStart": "", "participantsResolved": true, "callCount": 0,
		"teamAId": "practice-a", "teamAName": "ทีมฝึก A", "teamAClub": "", "teamAPlayers": playersA,
		"teamBId": "practice-b", "teamBName": "ทีมฝึก B", "teamBClub": "", "teamBPlayers": playersB,
		"scoringRules": rules,
	}
	resetTournamentScoreState(match, randHex(16))
	raw, _ := json.Marshal(match)
	store := &a.umpirePractice
	store.Lock()
	if store.sessions == nil {
		store.sessions = make(map[string]*umpirePracticeSession)
	}
	for key, session := range store.sessions {
		if !now.Before(session.expiresAt) {
			delete(store.sessions, key)
		}
	}
	full := len(store.sessions) >= umpirePracticeLimit
	if !full {
		store.sessions[id] = &umpirePracticeSession{
			match: raw, version: 1, expiresAt: now.Add(umpirePracticeLifetime), events: make(map[string]struct{}),
		}
	}
	store.Unlock()
	if full {
		writeJSON(w, 503, map[string]string{"error": "โหมดฝึกมีผู้ใช้งานเต็ม กรุณาลองใหม่ภายหลัง"})
		return
	}
	writeJSON(w, 201, map[string]any{"match": json.RawMessage(raw), "scoringRules": rules})
}

func (a *app) applyUmpirePracticeEvent(w http.ResponseWriter, id string, event tournamentScoreRequest, now time.Time) {
	status, body := a.umpirePractice.apply(id, event, now)
	writeJSON(w, status, body)
}

func (store *umpirePracticeStore) apply(id string, event tournamentScoreRequest, now time.Time) (int, map[string]any) {
	store.Lock()
	defer store.Unlock()
	session := store.sessions[id]
	if session == nil || !now.Before(session.expiresAt) {
		delete(store.sessions, id)
		return 404, map[string]any{"code": "practice_expired", "error": "แมตช์ฝึกหมดอายุแล้ว กรุณาเปิดแมตช์ฝึกใหม่"}
	}
	if _, replayed := session.events[event.EventID]; replayed {
		session.expiresAt = now.Add(umpirePracticeLifetime)
		return 200, map[string]any{"match": session.match, "replayed": true}
	}
	var match map[string]any
	if err := json.Unmarshal(session.match, &match); err != nil {
		return 500, map[string]any{"error": "อ่านข้อมูลแมตช์ฝึกไม่สำเร็จ"}
	}
	if event.ScoreEpoch != stringValue(match["scoreEpoch"], "") {
		return 409, map[string]any{"code": "score_epoch_conflict", "error": "แมตช์ฝึกถูกเริ่มใหม่แล้ว", "match": session.match}
	}
	if event.ExpectedVersion != session.version {
		return 409, map[string]any{"code": "version_conflict", "error": "คะแนนแมตช์ฝึกเปลี่ยนแล้ว", "match": session.match}
	}
	if len(session.events) >= umpirePracticeMaxEvents {
		return 409, map[string]any{"code": "practice_limit", "error": "แมตช์ฝึกถึงขีดจำกัดแล้ว กรุณาเปิดแมตช์ฝึกใหม่"}
	}
	status, locked := stringValue(match["status"], ""), match["locked"] == true
	if event.Type == "restart_match" {
		if problem := validateTournamentRestart(event, session.version, status, locked); problem != nil {
			return problem.status, problem.body
		}
		resetTournamentScoreState(match, randHex(16))
	} else {
		if problem := validateTournamentScoreEvent(match, event, status, locked, id, session.version); problem != nil {
			return problem.status, problem.body
		}
		recordTournamentScoreEvent(match, event, "กรรมการฝึก")
	}
	match["version"] = session.version + 1
	raw, err := json.Marshal(match)
	if err != nil || len(raw) > umpirePracticeMaxState {
		return 409, map[string]any{"code": "practice_limit", "error": "แมตช์ฝึกถึงขีดจำกัดแล้ว กรุณาเปิดแมตช์ฝึกใหม่"}
	}
	session.version++
	session.match = raw
	session.events[event.EventID] = struct{}{}
	session.expiresAt = now.Add(umpirePracticeLifetime)
	return 200, map[string]any{"match": session.match}
}
