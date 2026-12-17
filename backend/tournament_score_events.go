package main

import "strings"

type tournamentScoreRequest struct {
	EventID, Type   string
	Payload         map[string]any
	ExpectedVersion int64  `json:"expectedVersion"`
	ScoreEpoch      string `json:"scoreEpoch"`
}

type tournamentScoreError struct {
	status int
	body   map[string]any
}

func validateTournamentRestart(event tournamentScoreRequest, version int64, status string, locked bool) *tournamentScoreError {
	if stringValue(event.Payload["reason"], "") == "" || stringValue(event.Payload["confirmation"], "") != "เริ่มใหม่" ||
		event.ExpectedVersion != version || event.ExpectedVersion <= 0 {
		return &tournamentScoreError{400, map[string]any{"error": "กรุณาระบุเหตุผล พิมพ์คำยืนยัน และตรวจสอบคะแนนล่าสุดก่อนเริ่มใหม่"}}
	}
	if !canRestartTournamentMatch(status, locked) {
		return &tournamentScoreError{409, map[string]any{"error": "เริ่มใหม่ได้เฉพาะแมตช์ที่เริ่มแข่งแล้วและยังไม่ล็อกผล", "code": "restart_not_allowed"}}
	}
	return nil
}

func validateTournamentScoreEvent(state map[string]any, b tournamentScoreRequest, matchStatus string, matchLocked bool, matchID string, version int64) *tournamentScoreError {
	currentEpoch := stringValue(state["scoreEpoch"], "")
	waitingToStart := matchStatus == "scheduled" || matchStatus == "calling"
	if b.Type == "start_match" && !waitingToStart {
		return &tournamentScoreError{409, map[string]any{"error": "คู่นี้เริ่มการแข่งขันแล้ว", "code": "match_already_started"}}
	}
	if currentEpoch != "" && waitingToStart && b.Type != "start_match" {
		return &tournamentScoreError{409, map[string]any{"error": "กรุณาเริ่มการแข่งขันและตั้งผู้เสิร์ฟก่อนบันทึกคะแนน", "code": "match_not_started"}}
	}
	allowedEvents := map[string]bool{
		"start_match": true, "point_A": true, "point_B": true, "point": true, "undo": true,
		"end_set": true, "end_match": true, "interval": true, "timeout_A": true, "timeout_B": true,
		"medical_timeout": true, "card": true, "suspend": true, "resume": true, "change_ends": true,
		"correction_serve": true, "toggle_server": true, "toggle_server_player": true,
		"shuttle_add": true, "shuttle_remove": true,
	}
	if !allowedEvents[b.Type] {
		return &tournamentScoreError{400, map[string]any{"error": "ประเภทเหตุการณ์คะแนนไม่ถูกต้อง", "code": "invalid_score_event"}}
	}
	if matchLocked || state["locked"] == true {
		return &tournamentScoreError{409, map[string]any{"error": "ผลการแข่งขันถูกล็อกแล้ว", "code": "match_locked"}}
	}
	if b.Type == "undo" {
		index, snapshot := tournamentUndoTarget(state)
		if snapshot == nil {
			state["id"], state["version"] = matchID, version
			return &tournamentScoreError{409, map[string]any{"error": "ไม่มีข้อมูลแต้มก่อนหน้าในเซตนี้ที่ย้อนกลับได้", "code": "undo_unavailable", "match": state}}
		}
		if targetID := stringValue(b.Payload["targetTimelineId"], ""); targetID != "" {
			timeline, _ := state["timeline"].([]any)
			target, _ := timeline[index].(map[string]any)
			if stringValue(target["id"], "") != targetID {
				state["id"], state["version"] = matchID, version
				return &tournamentScoreError{409, map[string]any{"error": "แต้มล่าสุดเปลี่ยนแล้ว กรุณาตรวจสอบคะแนนก่อนย้อนอีกครั้ง", "code": "version_conflict", "match": state}}
			}
		}
	}
	if (b.Type == "toggle_server" || b.Type == "toggle_server_player" || b.Type == "correction_serve") && tournamentDoublesSetStarted(state) {
		return &tournamentScoreError{409, map[string]any{
			"error": "เซตเริ่มแข่งขันแล้ว ไม่สามารถเปลี่ยนฝ่ายเสิร์ฟหรือตำแหน่งผู้เสิร์ฟ/ผู้รับได้ กรุณา Undo กลับเป็น 0–0 ก่อน",
			"code":  "set_already_started",
		}}
	}
	if b.Type == "correction_serve" && strings.TrimSpace(stringValue(b.Payload["reason"], "")) == "" {
		return &tournamentScoreError{400, map[string]any{"error": "Correction ต้องระบุเหตุผล", "code": "correction_reason_required"}}
	}
	if b.Type == "toggle_server_player" {
		team := strings.ToUpper(stringValue(b.Payload["team"], stringValue(state["servingTeam"], "A")))
		if team != "B" {
			team = "A"
		}
		if tournamentTeamPlayerCount(state, team) < 2 {
			return &tournamentScoreError{409, map[string]any{"error": "ประเภทเดี่ยวมีผู้เล่น 1 คน ไม่สามารถสลับคนเสิร์ฟในทีมได้", "code": "singles_server_swap_not_allowed"}}
		}
	}
	if b.Type == "end_set" {
		sets, _ := state["sets"].([]any)
		if len(sets) == 0 {
			return &tournamentScoreError{409, map[string]any{"error": "ยังไม่มีคะแนนในเซต", "code": "set_not_finished"}}
		}
		current := max(1, min(len(sets), intValueForTournament(state["currentSet"], len(sets))))
		set, _ := sets[current-1].(map[string]any)
		if tournamentSetWinner(intValueForTournament(set["scoreA"], 0), intValueForTournament(set["scoreB"], 0), state) == "" {
			return &tournamentScoreError{409, map[string]any{"error": "คะแนนยังไม่ครบตามกติกา ไม่สามารถจบเซตได้", "code": "set_not_finished"}}
		}
		bestOf := 3
		if rules, ok := state["scoringRules"].(map[string]any); ok {
			bestOf = intValueForTournament(rules["bestOfSets"], bestOf)
		}
		if bestOf == 2 && current == 2 {
			winsA, winsB := 0, 0
			for index, rawSet := range sets {
				if index > current-1 {
					break
				}
				item, _ := rawSet.(map[string]any)
				winner := strings.ToUpper(stringValue(item["winner"], ""))
				if index == current-1 {
					winner = tournamentSetWinner(intValueForTournament(item["scoreA"], 0), intValueForTournament(item["scoreB"], 0), state)
				}
				if winner == "A" {
					winsA++
				}
				if winner == "B" {
					winsB++
				}
			}
			if winsA == winsB {
				decision := strings.ToLower(strings.TrimSpace(stringValue(b.Payload["tieDecision"], "")))
				if decision != "deciding_set" && decision != "draw" {
					return &tournamentScoreError{409, map[string]any{"error": "ผลสองเซตเสมอ กรุณาเลือกแข่งเซตตัดสินหรือจบผลเสมอ", "code": "tie_decision_required"}}
				}
			}
		}
	}
	if b.Type == "end_match" {
		status := stringValue(b.Payload["status"], "finished")
		if status == "finished" {
			winner := tournamentMatchWinnerFromSets(state)
			if winner == "" {
				return &tournamentScoreError{409, map[string]any{"error": "ยังไม่มีทีมชนะครบตามจำนวนเซต", "code": "match_not_finished"}}
			}
			requested := strings.ToLower(stringValue(b.Payload["winner"], winner))
			if requested == "a" || requested == "b" {
				requested = strings.ToUpper(requested)
			}
			if requested != winner {
				return &tournamentScoreError{409, map[string]any{"error": "ผู้ชนะไม่ตรงกับผลคะแนนที่บันทึก", "code": "winner_mismatch"}}
			}
			b.Payload["winner"] = winner
		} else if strings.TrimSpace(stringValue(b.Payload["reason"], stringValue(b.Payload["note"], ""))) == "" {
			return &tournamentScoreError{400, map[string]any{"error": "การจบแมตช์แบบพิเศษต้องระบุเหตุผล", "code": "end_reason_required"}}
		}
	}
	return nil
}

func recordTournamentScoreEvent(state map[string]any, b tournamentScoreRequest, actor string) {
	applyTournamentScoreEvent(state, b.Type, b.Payload, actor)
	switch b.Type {
	case "point", "point_A", "point_B", "toggle_server", "toggle_server_player", "correction_serve":
		if timeline, ok := state["timeline"].([]any); ok && len(timeline) > 0 {
			if item, ok := timeline[0].(map[string]any); ok {
				item["id"] = b.EventID
			}
		}
	}
}
