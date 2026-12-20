package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

const matchMutationBaselineKey requestContextKey = "match_mutation_baseline"

type matchMutationBaseline struct {
	fields  map[string]json.RawMessage
	history map[int]json.RawMessage
	players map[int]json.RawMessage
}

func snapshotMatchMutation(state SessionState) matchMutationBaseline {
	result := matchMutationBaseline{fields: map[string]json.RawMessage{}, history: map[int]json.RawMessage{}, players: map[int]json.RawMessage{}}
	for key, value := range sessionOperationalPayload(state) {
		result.fields[key], _ = json.Marshal(value)
	}
	for _, match := range state.History {
		result.history[match.ID], _ = json.Marshal(match)
	}
	for _, player := range state.Players {
		result.players[player.ID], _ = json.Marshal(player)
	}
	return result
}

func matchMutationResponse(r *http.Request, state SessionState) map[string]any {
	baseline, ok := r.Context().Value(matchMutationBaselineKey).(matchMutationBaseline)
	payload := sessionOperationalPayload(state)
	if !ok {
		payload["history"] = state.History
		return payload
	}
	for key, value := range payload {
		if key == "version" || key == "session" {
			continue
		}
		encoded, err := json.Marshal(value)
		if err == nil && bytes.Equal(encoded, baseline.fields[key]) {
			delete(payload, key)
		}
	}
	delete(payload, "players")
	changedPlayers := []Player{}
	currentPlayers := map[int]bool{}
	for _, player := range state.Players {
		currentPlayers[player.ID] = true
		encoded, err := json.Marshal(player)
		if err != nil || !bytes.Equal(encoded, baseline.players[player.ID]) {
			changedPlayers = append(changedPlayers, player)
		}
	}
	removedPlayers := []int{}
	for id := range baseline.players {
		if !currentPlayers[id] {
			removedPlayers = append(removedPlayers, id)
		}
	}
	if len(changedPlayers) > 0 {
		payload["playerPatch"] = changedPlayers
	}
	if len(removedPlayers) > 0 {
		payload["playerDeletedIDs"] = removedPlayers
	}
	changed := []Match{}
	current := map[int]bool{}
	for _, match := range state.History {
		current[match.ID] = true
		encoded, err := json.Marshal(match)
		if err != nil || !bytes.Equal(encoded, baseline.history[match.ID]) {
			changed = append(changed, match)
		}
	}
	removed := []int{}
	for id := range baseline.history {
		if !current[id] {
			removed = append(removed, id)
		}
	}
	if len(changed) > 0 {
		payload["historyPatch"] = changed
	}
	if len(removed) > 0 {
		payload["historyDeletedIDs"] = removed
	}
	return payload
}

func compactMatchView(r *http.Request) bool {
	return r.Header.Get("X-LiveMatch-View") == "compact"
}

func (a *app) matchIdentity(w http.ResponseWriter, r *http.Request, user adminUser) {
	var systemName, logoData string
	if err := a.db.QueryRowContext(r.Context(), `select system_name,case when logo_data ilike 'data:image/%' then '/api/admin/profile-branding/logo/'||id else logo_data end from admin_users where id=$1`, user.ID).Scan(&systemName, &logoData); err != nil {
		writeJSON(w, 500, map[string]string{"error": "โหลดข้อมูลบัญชีไม่สำเร็จ"})
		return
	}
	writeJSON(w, 200, map[string]any{"user": user, "features": a.features(r.Context(), user.ID), "branding": map[string]string{"systemName": systemName, "logoData": logoData}, "compact": true})
}

func (a *app) matchDefaults(w http.ResponseWriter, r *http.Request, user adminUser) {
	settings, err := a.adminDefaultSettings(r.Context(), user.ID)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "โหลดการตั้งค่าไม่สำเร็จ"})
		return
	}
	types, err := a.memberTypesForAdmin(r.Context(), user.ID, false)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "โหลดประเภทสมาชิกไม่สำเร็จ"})
		return
	}
	mergeMemberEntryFees(&settings, types)
	var allowGuest bool
	if err = a.db.QueryRowContext(r.Context(), `select allow_match_guest_entry from admin_users where id=$1`, user.ID).Scan(&allowGuest); err != nil {
		writeJSON(w, 500, map[string]string{"error": "โหลดการตั้งค่าไม่สำเร็จ"})
		return
	}
	writeJSON(w, 200, map[string]any{"defaultSettings": settings, "memberTypes": types, "matchPolicy": map[string]bool{"allowMatchGuestEntry": allowGuest}})
}

func (a *app) matchPricing(w http.ResponseWriter, r *http.Request, user adminUser) {
	match, hasMatch, err := a.liveMatchCost(r.Context())
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "โหลดราคาไม่สำเร็จ"})
		return
	}
	share, hasShare, err := a.liveShareCost(r.Context())
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "โหลดราคาไม่สำเร็จ"})
		return
	}
	benefits, err := a.adminBenefits(r.Context(), user.ID, false)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "โหลดสิทธิ์ไม่สำเร็จ"})
		return
	}
	writeJSON(w, 200, map[string]any{"user": user, "liveMatchSessionCost": nullableCost(match, hasMatch), "liveShareSessionCost": nullableCost(share, hasShare), "benefits": benefits})
}

func (a *app) matchSupervisor(w http.ResponseWriter, r *http.Request, user adminUser, summary bool) {
	period := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("period")))
	var start, end *time.Time
	if period == "week" || period == "month" || period == "custom" {
		from, to, normalized, err := bookingDashboardRangeFromQuery(time.Now(), r.URL.Query())
		if err != nil {
			writeJSON(w, 400, map[string]string{"error": "กรุณาเลือกช่วงวันที่ให้ถูกต้อง"})
			return
		}
		start, end, period = &from, &to, normalized
	} else {
		period = "all"
	}
	page, size, offset := paginationParams(r, 6, 50)
	ctx := r.Context()
	filter := "admin_id=$1"
	args := []any{user.ID}
	if start != nil {
		filter += " and created_at >= $2 and created_at < $3"
		args = append(args, *start, *end)
	}
	var total int
	if err := a.db.QueryRowContext(ctx, `select count(*) from sessions where `+filter, args...).Scan(&total); err != nil {
		writeJSON(w, 500, map[string]string{"error": "โหลดรายการไม่สำเร็จ"})
		return
	}
	payload := map[string]any{"dashboardPeriod": period, "dashboardStartAt": "", "dashboardEndAt": ""}
	if start != nil {
		payload["dashboardStartAt"] = start.Format(time.RFC3339)
		payload["dashboardEndAt"] = end.Format(time.RFC3339)
	}
	if !summary {
		items, _, err := a.adminSessionsQuery(ctx, user.ID, size, offset, start, end)
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": "โหลดรายการไม่สำเร็จ"})
			return
		}
		payload["sessions"], payload["sessionPagination"] = items, paginationPayload(page, size, total)
		writeJSON(w, 200, payload)
		return
	}
	items, _, err := a.adminSessionsQuery(ctx, user.ID, 0, 0, start, end)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "โหลดสรุปไม่สำเร็จ"})
		return
	}
	var totals adminSessionItem
	for _, item := range items {
		totals.Players += item.Players
		totals.PaidPlayers += item.PaidPlayers
		totals.UnpaidPlayers += item.UnpaidPlayers
		totals.Matches += item.Matches
		totals.QueueMatches += item.QueueMatches
		totals.LiveMatches += item.LiveMatches
		totals.HistoryMatches += item.HistoryMatches
		totals.Shuttles += item.Shuttles
		totals.Revenue += item.Revenue
	}
	var memberCount, bookingCount, posSaleCount int
	if err = a.db.QueryRowContext(ctx, `select (select count(*) from members where admin_id=$1 and deleted_at is null),(select count(*) from bookings where admin_id=$1),(select count(*) from pos_sales where admin_id=$1)`, user.ID).Scan(&memberCount, &bookingCount, &posSaleCount); err != nil {
		writeJSON(w, 500, map[string]string{"error": "โหลดสรุปไม่สำเร็จ"})
		return
	}
	payload["dashboardTotals"], payload["sessionTotal"] = totals, total
	payload["memberCount"], payload["bookingCount"], payload["posSaleCount"] = memberCount, bookingCount, posSaleCount
	writeJSON(w, 200, payload)
}
