package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

func tournamentHandoffOriginAllowed(origin string) bool {
	if origin == "" {
		return false
	}
	for _, candidate := range strings.Split(os.Getenv("APP_BASE_URL")+","+os.Getenv("APP_ALLOWED_ORIGINS"), ",") {
		if strings.TrimRight(strings.TrimSpace(candidate), "/") == origin {
			return true
		}
	}
	return false
}

func tournamentHandoffDestination(origin string) (string, error) {
	source, err := url.Parse(origin)
	if err != nil || !tournamentHandoffOriginAllowed(origin) {
		return "", errors.New("invalid Match origin")
	}
	destination := strings.TrimSpace(os.Getenv("TOURNAMENT_BASE_URL"))
	// Local Compose may share a .env with deployment settings. Never send
	// a loopback Match session to the remote Tournament deployment.
	ip := net.ParseIP(source.Hostname())
	if strings.EqualFold(source.Hostname(), "localhost") || (ip != nil && ip.IsLoopback()) {
		port := strings.TrimSpace(os.Getenv("TOURNAMENT_PORT"))
		if port == "" {
			port = "5181"
		}
		if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
			return "", errors.New("invalid Tournament port")
		}
		destination = "http://" + net.JoinHostPort(source.Hostname(), port)
	}
	target, err := url.Parse(destination)
	if err != nil || target.Host == "" || target.User != nil || (target.Scheme != "http" && target.Scheme != "https") {
		return "", errors.New("invalid Tournament URL")
	}
	return target.Scheme + "://" + target.Host, nil
}

// The code is issued by a CSRF-protected POST and bound to the Match origin.
func tournamentHandoffFromMatch(r *http.Request) bool {
	contentType := r.Header.Get("Content-Type")
	return r.Method == http.MethodPost && r.URL.Path == "/api/auth/tournament/handoff/redeem" &&
		tournamentHandoffOriginAllowed(r.Header.Get("Origin")) &&
		(strings.HasPrefix(contentType, "application/json") || strings.HasPrefix(contentType, "application/x-www-form-urlencoded"))
}

func (a *app) handleTournamentHandoff(w http.ResponseWriter, r *http.Request) {
	user, ok := a.currentAdmin(r.Context(), r)
	if !ok || !user.Verified {
		writeAuthFailure(w, r, adminSessionKind)
		return
	}
	if !a.features(r.Context(), user.ID).TournamentEnabled {
		writeJSON(w, 403, map[string]string{"error": "บัญชีนี้ยังไม่ได้รับสิทธิ์ใช้งานระบบจัดแข่ง"})
		return
	}
	origin := r.Header.Get("Origin")
	destination, err := tournamentHandoffDestination(origin)
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": "ไม่สามารถระบุ URL ระบบจัดแข่งสำหรับ Match นี้ กรุณาตรวจการตั้งค่า URL"})
		return
	}
	if !a.requireRequestRate(w, r, "tournament-handoff:"+user.ID, 30, time.Minute) {
		return
	}
	sourceToken, _ := readAdminCookie(r)
	code := randHex(32)
	ctx := r.Context()
	_, _ = a.db.ExecContext(ctx, `delete from tournament_login_handoffs where expires_at<=now()`)
	result, err := a.db.ExecContext(ctx, `insert into tournament_login_handoffs(token_hash,source_session_id,expires_at,source_origin)
		select $1,session_id,now()+interval '60 seconds',$4 from admin_sessions
		where admin_id=$2 and (token_hash=$3 or (previous_token_hash=$3 and previous_valid_until>now()))
		and revoked_at is null and idle_expires_at>now() and absolute_expires_at>now()`, tokenDigest(code), user.ID, tokenDigest(sourceToken), origin)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "สร้างรหัสเข้าสู่ระบบจัดแข่งไม่สำเร็จ"})
		return
	}
	if count, _ := result.RowsAffected(); count != 1 {
		writeAuthFailure(w, r, adminSessionKind)
		return
	}
	writeJSON(w, 200, map[string]string{"code": code, "destination": destination})
}

func (a *app) handleTournamentHandoffRedeem(w http.ResponseWriter, r *http.Request) {
	if !tournamentHandoffFromMatch(r) {
		writeJSON(w, 403, map[string]string{"error": "กรุณาเปิดระบบจัดแข่งจาก Match"})
		return
	}
	var body struct {
		Code string `json:"code"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	formSubmission := strings.HasPrefix(r.Header.Get("Content-Type"), "application/x-www-form-urlencoded")
	var decodeErr error
	if formSubmission {
		decodeErr = r.ParseForm()
		body.Code = r.PostForm.Get("code")
	} else {
		decodeErr = json.NewDecoder(r.Body).Decode(&body)
	}
	if decodeErr != nil || len(body.Code) != 64 {
		writeJSON(w, 400, map[string]string{"error": "รหัสเข้าสู่ระบบจัดแข่งไม่ถูกต้อง"})
		return
	}
	if !a.requireRequestRate(w, r, "tournament-handoff-redeem", 60, time.Minute) {
		return
	}
	ctx := r.Context()
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "เข้าสู่ระบบจัดแข่งไม่สำเร็จ"})
		return
	}
	defer tx.Rollback()
	var adminID string
	var persistent bool
	var expires time.Time
	err = tx.QueryRowContext(ctx, `delete from tournament_login_handoffs h using admin_sessions s,admin_users u,admin_features f
		where h.token_hash=$1 and h.source_origin=$2 and h.expires_at>now() and h.source_session_id=s.session_id
		and s.revoked_at is null and s.idle_expires_at>now() and s.absolute_expires_at>now()
		and u.id=s.admin_id and u.verified_at is not null and f.admin_id=u.id and f.tournament_enabled
		returning s.admin_id,s.persistent,s.absolute_expires_at`, tokenDigest(body.Code), r.Header.Get("Origin")).Scan(&adminID, &persistent, &expires)
	if errors.Is(err, sql.ErrNoRows) {
		writeJSON(w, 401, map[string]string{"error": "รหัสเข้าสู่ระบบหมดอายุ กรุณาเปิดระบบจัดแข่งจาก Match อีกครั้ง"})
		return
	}
	if err == nil {
		token := randHex(24)
		err = insertAuthSessionWithPersistence(ctx, tx, adminSessionKind, adminID, token, persistent)
		if err == nil {
			_, err = tx.ExecContext(ctx, `update admin_sessions set absolute_expires_at=least(absolute_expires_at,$2),idle_expires_at=least(idle_expires_at,$2),expires_at=least(expires_at,$2) where token_hash=$1`, tokenDigest(token), expires)
		}
		if err == nil {
			err = tx.Commit()
		}
		if err == nil {
			clearSessionCookies(w, r, tournamentStaffSessionKind)
			clearSessionCookies(w, r, tournamentDirectorSessionKind)
			setSessionCookiePersistence(w, r, adminSessionKind, token, persistent)
			if formSubmission {
				w.Header().Set("Cache-Control", "no-store")
				http.Redirect(w, r, "/", http.StatusSeeOther)
				return
			}
			writeJSON(w, 200, map[string]string{"status": "ok"})
			return
		}
	}
	writeJSON(w, 500, map[string]string{"error": "เข้าสู่ระบบจัดแข่งไม่สำเร็จ"})
}
