package main

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"io"
	"net/http"
	"strings"
	"time"
)

const tournamentIdempotencyBodyLimit = 12 << 20

type tournamentBufferedResponse struct {
	header http.Header
	body   bytes.Buffer
	status int
}

func newTournamentBufferedResponse() *tournamentBufferedResponse {
	return &tournamentBufferedResponse{header: make(http.Header), status: http.StatusOK}
}

func (w *tournamentBufferedResponse) Header() http.Header { return w.header }

func (w *tournamentBufferedResponse) WriteHeader(status int) {
	if w.status != http.StatusOK || w.body.Len() > 0 {
		return
	}
	w.status = status
}

func (w *tournamentBufferedResponse) Write(value []byte) (int, error) {
	return w.body.Write(value)
}

func copyTournamentResponse(w http.ResponseWriter, header http.Header, status int, body []byte) {
	for key, values := range header {
		for _, value := range values {
			w.Header().Add(key, value)
		}
	}
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

// withTournamentIdempotency captures authenticated mutation responses and
// replays them when the same actor retries the same request key. It deliberately
// excludes GET/HEAD and requests without a key, preserving legacy clients.
func (a *app) withTournamentIdempotency(w http.ResponseWriter, r *http.Request, next func(http.ResponseWriter, *http.Request)) bool {
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		return false
	}
	key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if key == "" || len(key) > 200 {
		return false
	}
	var p tournamentPrincipal
	var ok bool
	if strings.HasPrefix(r.URL.Path, "/api/auth/tournament/director/") {
		p, ok = a.currentTournamentDirectorPrincipal(r.Context(), r)
	} else {
		p, ok = a.currentTournamentPrincipal(r.Context(), r)
	}
	if !ok {
		return false
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, tournamentIdempotencyBodyLimit+1))
	if err != nil || len(body) > tournamentIdempotencyBodyLimit {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "request body ใหญ่เกินไป", "code": "request_too_large"})
		return true
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	hashBytes := sha256.Sum256(append([]byte(r.Method+"\n"+r.URL.RequestURI()+"\n"), body...))
	requestHash := hex.EncodeToString(hashBytes[:])
	scope := r.Method + " " + r.URL.Path

	var existingHash, status, contentType string
	var statusCode sql.NullInt64
	var responseBody []byte
	err = a.db.QueryRowContext(r.Context(), `select request_hash,status,status_code,content_type,response_body
		from tournament_idempotency where admin_id=$1 and actor_id=$2 and scope=$3 and idempotency_key=$4`,
		p.AdminID, p.ActorID, scope, key).Scan(&existingHash, &status, &statusCode, &contentType, &responseBody)
	if err == nil {
		if existingHash != requestHash {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "Idempotency-Key ถูกใช้กับข้อมูลคนละชุด", "code": "idempotency_key_reused"})
			return true
		}
		if status == "completed" && statusCode.Valid {
			w.Header().Set("Content-Type", contentType)
			w.Header().Set("Idempotency-Replayed", "true")
			w.WriteHeader(int(statusCode.Int64))
			_, _ = w.Write(responseBody)
			return true
		}
		writeJSON(w, http.StatusConflict, map[string]string{"error": "คำขอนี้กำลังประมวลผล", "code": "idempotency_in_progress"})
		return true
	}
	if err != sql.ErrNoRows {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "ตรวจสอบคำขอซ้ำไม่สำเร็จ"})
		return true
	}
	result, err := a.db.ExecContext(r.Context(), `insert into tournament_idempotency(admin_id,actor_id,scope,idempotency_key,request_hash)
		values($1,$2,$3,$4,$5) on conflict do nothing`, p.AdminID, p.ActorID, scope, key, requestHash)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "บันทึกคำขอไม่สำเร็จ"})
		return true
	}
	if rows, _ := result.RowsAffected(); rows == 0 {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "คำขอนี้กำลังประมวลผล", "code": "idempotency_in_progress"})
		return true
	}

	buffered := newTournamentBufferedResponse()
	next(buffered, r)
	contentType = buffered.Header().Get("Content-Type")
	if contentType == "" {
		contentType = "application/json"
	}
	_, _ = a.db.ExecContext(r.Context(), `update tournament_idempotency set status='completed',status_code=$5,content_type=$6,response_body=$7,updated_at=now()
		where admin_id=$1 and actor_id=$2 and scope=$3 and idempotency_key=$4`,
		p.AdminID, p.ActorID, scope, key, buffered.status, contentType, buffered.body.Bytes())
	copyTournamentResponse(w, buffered.Header(), buffered.status, buffered.body.Bytes())
	return true
}

func (a *app) cleanupTournamentIdempotency() {
	_, _ = a.db.Exec(`delete from tournament_idempotency where updated_at < $1`, time.Now().Add(-24*time.Hour))
}
