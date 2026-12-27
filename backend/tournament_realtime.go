package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

type tournamentRealtimeEvent struct {
	ID           int64
	AdminID      string
	TournamentID string
	MatchID      string
	Type         string
	Payload      json.RawMessage
}

type tournamentRealtimeSubscription struct {
	adminID, tournamentID, directorID string
	summaryOnly                       bool
	registrationOnly                  bool
	public                            bool
	publicQueueOnly                   bool
	compactPublic                     bool
	showUmpire                        bool
	channel                           chan tournamentRealtimeEvent
}

type tournamentRealtimeHub struct {
	db          *sql.DB
	mu          sync.RWMutex
	subscribers map[*tournamentRealtimeSubscription]struct{}
	lastID      int64
}

func newTournamentRealtimeHub(db *sql.DB) *tournamentRealtimeHub {
	h := &tournamentRealtimeHub{db: db, subscribers: map[*tournamentRealtimeSubscription]struct{}{}}
	_ = db.QueryRow(`select coalesce(max(id),0) from tournament_realtime_events`).Scan(&h.lastID)
	return h
}

func (h *tournamentRealtimeHub) run(ctx context.Context) {
	timer := time.NewTimer(250 * time.Millisecond)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			h.poll(ctx)
			h.mu.RLock()
			active := len(h.subscribers) > 0
			h.mu.RUnlock()
			interval := 250 * time.Millisecond
			if !active {
				interval = time.Second
			}
			timer.Reset(interval)
		}
	}
}

func (h *tournamentRealtimeHub) poll(ctx context.Context) {
	rows, err := h.db.QueryContext(ctx, `select id,admin_id,tournament_id,match_id,event_type,payload from tournament_realtime_events where id>$1 order by id limit 500`, h.lastID)
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var event tournamentRealtimeEvent
		if rows.Scan(&event.ID, &event.AdminID, &event.TournamentID, &event.MatchID, &event.Type, &event.Payload) != nil {
			continue
		}
		if event.ID > h.lastID {
			h.lastID = event.ID
		}
		h.broadcast(event)
	}
}

func (h *tournamentRealtimeHub) broadcast(event tournamentRealtimeEvent) {
	h.mu.RLock()
	slow := []*tournamentRealtimeSubscription{}
	var decoded map[string]any
	for sub := range h.subscribers {
		if sub.adminID != event.AdminID || (sub.tournamentID != "" && sub.tournamentID != event.TournamentID) {
			continue
		}
		if sub.summaryOnly && event.Type != "summary_update" {
			continue
		}
		if sub.registrationOnly && !tournamentRegistrationEventType(event.Type) {
			continue
		}
		if sub.directorID != "" && event.Type != "draw_published" && event.Type != "tournament_update" {
			if decoded == nil {
				decoded = map[string]any{}
				_ = json.Unmarshal(event.Payload, &decoded)
			}
			if !tournamentDirectorEventMatches(decoded, sub.directorID) {
				continue
			}
		}
		select {
		case sub.channel <- event:
		default:
			slow = append(slow, sub)
		}
	}
	h.mu.RUnlock()
	if len(slow) == 0 {
		return
	}
	// Disconnect slow clients instead of allowing stale scoreboards. EventSource
	// reconnects with Last-Event-ID and the durable catch-up query fills the gap.
	h.mu.Lock()
	for _, sub := range slow {
		if _, exists := h.subscribers[sub]; exists {
			delete(h.subscribers, sub)
			close(sub.channel)
		}
	}
	h.mu.Unlock()
}

func tournamentDirectorEventMatches(payload map[string]any, directorID string) bool {
	match, _ := payload["match"].(map[string]any)
	return stringValue(match["umpireId"], "") == directorID ||
		stringValue(payload["previousUmpireId"], "") == directorID
}

func tournamentRegistrationEventType(eventType string) bool {
	switch eventType {
	case "entry_update", "payment_update", "official_update", "tournament_update", "summary_update", "assessment_update":
		return true
	default:
		return false
	}
}

func (h *tournamentRealtimeHub) subscribe(sub *tournamentRealtimeSubscription) func() {
	h.mu.Lock()
	h.subscribers[sub] = struct{}{}
	h.mu.Unlock()
	return func() {
		h.mu.Lock()
		if _, exists := h.subscribers[sub]; exists {
			delete(h.subscribers, sub)
			close(sub.channel)
		}
		h.mu.Unlock()
	}
}

func insertTournamentRealtimeEventTx(ctx context.Context, tx *sql.Tx, adminID, tournamentID, matchID, eventType string, payload any) error {
	if eventType == "entry_update" || eventType == "payment_update" {
		if envelope, ok := payload.(map[string]any); ok {
			payload = tournamentRegistrationEventPayload(envelope)
		}
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `insert into tournament_realtime_events(admin_id,tournament_id,match_id,event_type,payload) values($1,$2,$3,$4,$5)`, adminID, tournamentID, matchID, eventType, string(raw))
	return err
}

func (a *app) emitTournamentRealtimeEvent(ctx context.Context, adminID, tournamentID, matchID, eventType string, payload any) {
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return
	}
	defer tx.Rollback()
	if insertTournamentRealtimeEventTx(ctx, tx, adminID, tournamentID, matchID, eventType, payload) == nil {
		_ = tx.Commit()
	}
}

func tournamentLastEventID(r *http.Request) int64 {
	raw := strings.TrimSpace(r.Header.Get("Last-Event-ID"))
	if raw == "" {
		raw = strings.TrimSpace(r.URL.Query().Get("cursor"))
	}
	id, _ := strconv.ParseInt(raw, 10, 64)
	return max(0, id)
}

func writeTournamentSSEEvent(w http.ResponseWriter, flusher http.Flusher, event tournamentRealtimeEvent) {
	fmt.Fprintf(w, "id: %d\nevent: %s\ndata: %s\n\n", event.ID, event.Type, event.Payload)
	flusher.Flush()
}

func tournamentEventForSubscription(event tournamentRealtimeEvent, sub *tournamentRealtimeSubscription) tournamentRealtimeEvent {
	if sub.directorID != "" && event.Type == "match_update" {
		var payload map[string]any
		_ = json.Unmarshal(event.Payload, &payload)
		match, _ := payload["match"].(map[string]any)
		if stringValue(match["umpireId"], "") != sub.directorID {
			event.Type, event.Payload = "resync_required", json.RawMessage(`{}`)
			return event
		}
	}
	if (event.Type == "draw_published" || event.Type == "tournament_update") && (sub.public || sub.directorID != "") {
		event.Payload = json.RawMessage(`{}`)
		return event
	}
	if event.Type == "entry_update" || event.Type == "payment_update" {
		if sub.public {
			event.Type = "roster_update"
			event.Payload = json.RawMessage(`{}`)
			return event
		}
		var envelope map[string]any
		if json.Unmarshal(event.Payload, &envelope) == nil {
			event.Payload, _ = json.Marshal(tournamentRegistrationEventPayload(envelope))
		}
		return event
	}
	if !sub.public || event.Type != "match_update" {
		return event
	}
	payload := map[string]any{}
	_ = json.Unmarshal(event.Payload, &payload)
	match, _ := payload["match"].(map[string]any)
	delete(match, "umpireId")
	delete(match, "version")
	delete(match, "scoreEpoch")
	delete(payload, "previousUmpireId")
	if sub.compactPublic {
		if timeline, ok := match["timeline"].([]any); ok && len(timeline) > 10 {
			match["timeline"] = timeline[:10]
		}
	}
	if !sub.showUmpire {
		delete(match, "umpireName")
		if timeline, ok := match["timeline"].([]any); ok {
			for _, raw := range timeline {
				if item, ok := raw.(map[string]any); ok {
					item["actor"] = "กรรมการ"
				}
			}
		}
	}
	payload["match"] = match
	event.Payload, _ = json.Marshal(payload)
	return event
}

func writePublicTournamentManifest(w http.ResponseWriter, token, appKind string) {
	labels := map[string][2]string{
		"detail":  {"LiveMatch Tournament Detail", "LM Detail"},
		"center":  {"LiveMatch Match Center", "LM Center"},
		"live":    {"LiveMatch Live Score", "LM Score"},
		"bracket": {"LiveMatch Bracket", "LM Bracket"},
		"venue":   {"LiveMatch Venue TV", "LM Venue"},
		"players": {"LiveMatch Players", "LM Players"},
		"rules":   {"LiveMatch Rules", "LM Rules"},
	}
	label, valid := labels[appKind]
	if !valid {
		appKind, label = "detail", labels["detail"]
	}
	manifest := map[string]any{
		"id":   "/pwa/public/" + tournamentSecretDigest(token)[:16] + "/" + appKind,
		"name": label[0], "short_name": label[1], "display": "standalone",
		"orientation": map[bool]string{true: "landscape", false: "any"}[appKind == "venue"],
		"theme_color": "#142642", "background_color": "#0B121C", "scope": "/",
		"start_url": "/?mode=public&tournament=" + token + "&tab=" + appKind + "&kiosk=1&pwa=1",
		"icons": []any{
			map[string]any{"src": "/pwa-192x192.png", "sizes": "192x192", "type": "image/png"},
			map[string]any{"src": "/pwa-512x512.png", "sizes": "512x512", "type": "image/png"},
			map[string]any{"src": "/pwa-maskable-512x512.png", "sizes": "512x512", "type": "image/png", "purpose": "maskable"},
		},
	}
	raw, _ := json.Marshal(manifest)
	w.Header().Set("Content-Type", "application/manifest+json")
	w.Header().Set("Cache-Control", "private, max-age=300")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}

func (a *app) serveTournamentRealtime(w http.ResponseWriter, r *http.Request, sub *tournamentRealtimeSubscription) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeJSON(w, 501, map[string]string{"error": "stream unsupported"})
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	// Subscribe before reading the durable cursor. Events that arrive while the
	// catch-up query is running remain buffered; IDs deduplicate the overlap.
	unsub := a.tournamentHub.subscribe(sub)
	defer unsub()
	fmt.Fprint(w, "retry: 3000\nevent: connected\ndata: {}\n\n")
	flusher.Flush()

	cursor := tournamentLastEventID(r)
	explicitCursor := r.Header.Get("Last-Event-ID") != "" || r.URL.Query().Has("cursor")
	if explicitCursor {
		rows, err := a.db.QueryContext(r.Context(), `select id,admin_id,tournament_id,match_id,event_type,payload
			from tournament_realtime_events where admin_id=$1 and ($2='' or tournament_id=$2) and id>$3
			and (not $4 or event_type='summary_update')
			and (not $5 or event_type in ('entry_update','payment_update','official_update','tournament_update','summary_update','assessment_update'))
			order by id limit 1001`, sub.adminID, sub.tournamentID, cursor, sub.summaryOnly, sub.registrationOnly)
		if err != nil {
			return
		}
		events := make([]tournamentRealtimeEvent, 0)
		for rows.Next() {
			var event tournamentRealtimeEvent
			if err = rows.Scan(&event.ID, &event.AdminID, &event.TournamentID, &event.MatchID, &event.Type, &event.Payload); err != nil {
				rows.Close()
				return
			}
			events = append(events, event)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return
		}
		if len(events) > 1000 {
			// A bounded replay avoids sending thousands of stale scoreboards.
			// Clients explicitly reload the authoritative scoped snapshot.
			if err = a.db.QueryRowContext(r.Context(), `select coalesce(max(id),0) from tournament_realtime_events where admin_id=$1 and ($2='' or tournament_id=$2)`, sub.adminID, sub.tournamentID).Scan(&cursor); err != nil {
				return
			}
			writeTournamentSSEEvent(w, flusher, tournamentRealtimeEvent{ID: cursor, Type: "resync_required", Payload: json.RawMessage(`{}`)})
		} else {
			for _, event := range events {
				cursor = event.ID
				if sub.directorID != "" && event.Type != "draw_published" && event.Type != "tournament_update" {
					var payload map[string]any
					_ = json.Unmarshal(event.Payload, &payload)
					if !tournamentDirectorEventMatches(payload, sub.directorID) {
						continue
					}
				}
				if !sub.public || tournamentPublicRealtimeEvent(event.Type, sub.publicQueueOnly) {
					writeTournamentSSEEvent(w, flusher, tournamentEventForSubscription(event, sub))
				}
			}
		}
	}

	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-heartbeat.C:
			if !a.features(r.Context(), sub.adminID).TournamentEnabled {
				return
			}
			fmt.Fprint(w, ": heartbeat\n\n")
			flusher.Flush()
		case event, ok := <-sub.channel:
			if !ok {
				return
			}
			if event.ID <= cursor {
				continue
			}
			cursor = event.ID
			if !sub.public || tournamentPublicRealtimeEvent(event.Type, sub.publicQueueOnly) {
				writeTournamentSSEEvent(w, flusher, tournamentEventForSubscription(event, sub))
			}
		}
	}
}

func tournamentPublicRealtimeEvent(kind string, queueOnly bool) bool {
	switch kind {
	case "match_update":
		return !queueOnly
	case "draw_published", "venue_queue_update", "tournament_update", "entry_update", "payment_update":
		return true
	default:
		return false
	}
}
