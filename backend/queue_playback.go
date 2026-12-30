package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"sync"
	"time"
)

// Wake waiting requests without holding a database connection open. A blank
// sequence is the display feed. A numbered signal is only a readiness hint.
type queueSignalKey struct{ session, sequence string }
type queueSignals struct {
	mu          sync.Mutex
	subscribers map[queueSignalKey]map[chan struct{}]bool
}

func (s *queueSignals) listen(session, sequence string) (<-chan struct{}, func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.subscribers == nil {
		s.subscribers = make(map[queueSignalKey]map[chan struct{}]bool)
	}
	key := queueSignalKey{session, sequence}
	if s.subscribers[key] == nil {
		s.subscribers[key] = make(map[chan struct{}]bool)
	}
	ch := make(chan struct{}, 1)
	s.subscribers[key][ch] = true
	return ch, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.subscribers[key], ch)
		if len(s.subscribers[key]) == 0 {
			delete(s.subscribers, key)
		}
	}
}
func (s *queueSignals) notify(session, sequence string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for ch := range s.subscribers[queueSignalKey{session, sequence}] {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

type queuePlayback struct {
	Sequence int64           `json:"sequence"`
	MatchID  int             `json:"matchId"`
	Court    string          `json:"court"`
	Slots    json.RawMessage `json:"slots,omitempty"`
	Phase    string          `json:"phase"`
}

func (a *app) readQueuePlayback(ctx context.Context, id string) (queuePlayback, error) {
	var p queuePlayback
	err := a.db.QueryRowContext(ctx, `
		select sequence,match_id,court,slots,phase from session_queue_calls
		where session_id=$1 and phase <> 'queued' and changed_at > now()-interval '3 minutes'
		order by sequence desc limit 1
	`, id).Scan(&p.Sequence, &p.MatchID, &p.Court, &p.Slots, &p.Phase)
	if errors.Is(err, sql.ErrNoRows) {
		return p, nil
	}
	return p, err
}

func (a *app) watchQueuePlayback(w http.ResponseWriter, r *http.Request, id string) {
	w.Header().Set("Cache-Control", "no-store")
	wake, unsubscribe := a.queueSignals.listen(id, "")
	defer unsubscribe()
	rankWake, unsubscribeRank := a.queueSignals.listen(id, "rank")
	defer unsubscribeRank()
	rankChanged := false
	latest, err := a.loadQueueAnnouncement(r.Context(), id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	p, err := a.readQueuePlayback(r.Context(), id)
	if err == nil && r.URL.Query().Get("watch") == strconv.FormatInt(p.Sequence, 10)+"-"+p.Phase+"-"+strconv.FormatInt(latest.Sequence, 10) {
		select {
		case <-r.Context().Done():
			return
		case <-rankWake:
			rankChanged = true
		case <-wake:
		case <-time.After(5 * time.Second):
		}
		latest, err = a.loadQueueAnnouncement(r.Context(), id)
		if err == nil {
			p, err = a.readQueuePlayback(r.Context(), id)
		}
	}
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "queue unavailable"})
		return
	}
	writeJSON(w, 200, map[string]any{"queueAnnouncement": latest, "queuePlayback": p, "rankChanged": rankChanged})
}

// Only a session owner can move the head of the queue. Expire abandoned
// browser tabs so a crashed admin cannot permanently lock the next call.
func (a *app) controlQueuePlayback(w http.ResponseWriter, r *http.Request, id string) {
	var body struct {
		Sequence int64  `json:"sequence"`
		Action   string `json:"action"`
		Wait     bool   `json:"wait"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&body) != nil || body.Sequence <= 0 {
		writeJSON(w, 400, map[string]string{"error": "invalid call"})
		return
	}
	ctx := r.Context()
	update := func(from, to string) (bool, error) {
		res, err := a.db.ExecContext(ctx, `
			update session_queue_calls set phase=$4,changed_at=now()
			where session_id=$1 and sequence=$2 and phase=$3
		`, id, body.Sequence, from, to)
		if err != nil {
			return false, err
		}
		n, err := res.RowsAffected()
		if n == 1 {
			a.queueSignals.notify(id, "")
		}
		return n == 1, err
	}
	if body.Action == "finish" {
		if _, err := update("playing", "done"); err != nil {
			writeJSON(w, 500, map[string]string{"error": "finish failed"})
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
		return
	}
	if body.Action != "play" {
		writeJSON(w, 400, map[string]string{"error": "invalid action"})
		return
	}
	ready, stop := a.queueSignals.listen(id, strconv.FormatInt(body.Sequence, 10))
	defer stop()
	res, err := a.db.ExecContext(ctx, `
		update session_queue_calls c set phase='preparing',changed_at=now()
		where session_id=$1 and sequence=$2 and phase='queued' and not exists (
			select 1 from session_queue_calls prior
			where prior.session_id=c.session_id and prior.sequence<c.sequence
			and prior.phase<>'done' and prior.changed_at>now()-case prior.phase
				when 'queued' then interval '3 minutes'
				when 'preparing' then interval '4 seconds'
				else interval '3 minutes' end
		)
	`, id, body.Sequence)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "prepare failed"})
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeJSON(w, 200, map[string]bool{"busy": true})
		return
	}
	a.queueSignals.notify(id, "")
	if body.Wait {
		select {
		case <-ready:
		case <-time.After(2 * time.Second):
		case <-ctx.Done():
			return
		}
	}
	if ok, err := update("preparing", "playing"); err != nil || !ok {
		writeJSON(w, 409, map[string]string{"error": "call unavailable"})
		return
	}
	writeJSON(w, 200, map[string]bool{"playing": true})
}
