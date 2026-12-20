package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

type authSessionKind string

const (
	adminSessionKind              authSessionKind = "admin"
	backofficeSessionKind         authSessionKind = "backoffice"
	publicSessionKind             authSessionKind = "public"
	posStaffSessionKind           authSessionKind = "pos_staff"
	tournamentStaffSessionKind    authSessionKind = "tournament_staff"
	tournamentDirectorSessionKind authSessionKind = "tournament_director"
	sessionRotateAfter                            = 30 * time.Minute
	sessionPreviousGrace                          = 5 * time.Minute
)

type authSessionConfig struct {
	table, ownerColumn, legacyCookie, productionCookie string
	idle, absolute                                     time.Duration
	sameSite                                           http.SameSite
}

type authFailureMap map[authSessionKind]string

const authFailureContextKey requestContextKey = "auth_failure"

func sessionConfig(kind authSessionKind) authSessionConfig {
	switch kind {
	case backofficeSessionKind:
		return authSessionConfig{"backoffice_sessions", "username", backofficeCookieName, "__Host-livematch_backoffice_session", 30 * time.Minute, 12 * time.Hour, http.SameSiteStrictMode}
	case publicSessionKind:
		return authSessionConfig{"public_user_sessions", "public_user_id", publicCookieName, "__Host-livematch_public_session", 3 * 24 * time.Hour, 7 * 24 * time.Hour, http.SameSiteLaxMode}
	case posStaffSessionKind:
		return authSessionConfig{"pos_staff_sessions", "staff_id", posStaffCookieName, "__Host-livematch_pos_staff_session", 2 * time.Hour, 24 * time.Hour, http.SameSiteStrictMode}
	case tournamentStaffSessionKind:
		return authSessionConfig{"tournament_staff_sessions", "staff_id", tournamentStaffCookieName, "__Host-livematch_tournament_staff_session", 2 * time.Hour, 24 * time.Hour, http.SameSiteStrictMode}
	case tournamentDirectorSessionKind:
		return authSessionConfig{"tournament_director_sessions", "official_id", tournamentDirectorCookieName, "__Host-livematch_tournament_director_session", 8 * time.Hour, 24 * time.Hour, http.SameSiteStrictMode}
	default:
		return authSessionConfig{"admin_sessions", "admin_id", adminCookieName, "__Host-livematch_admin_session", 2 * time.Hour, 24 * time.Hour, http.SameSiteStrictMode}
	}
}

func productionCookies() bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv("APP_ENV")), "production")
}

func authCookieName(kind authSessionKind) string {
	cfg := sessionConfig(kind)
	if productionCookies() {
		return cfg.productionCookie
	}
	return cfg.legacyCookie
}

func readSessionCookie(r *http.Request, kind authSessionKind) (string, bool) {
	cfg := sessionConfig(kind)
	for _, name := range []string{authCookieName(kind), cfg.legacyCookie} {
		cookie, err := r.Cookie(name)
		if err == nil && strings.TrimSpace(cookie.Value) != "" {
			return cookie.Value, true
		}
	}
	return "", false
}

func setSessionCookie(w http.ResponseWriter, r *http.Request, kind authSessionKind, token string) {
	setSessionCookiePersistence(w, r, kind, token, true)
}

func setSessionCookiePersistence(w http.ResponseWriter, r *http.Request, kind authSessionKind, token string, persistent bool) {
	cfg := sessionConfig(kind)
	secure := r.TLS != nil || strings.EqualFold(os.Getenv("COOKIE_SECURE"), "true")
	maxAge := 0
	if persistent {
		maxAge = int(cfg.absolute.Seconds())
	}
	http.SetCookie(w, &http.Cookie{Name: authCookieName(kind), Value: token, Path: "/", HttpOnly: true, Secure: secure, SameSite: cfg.sameSite, MaxAge: maxAge})
}

func clearSessionCookies(w http.ResponseWriter, r *http.Request, kind authSessionKind) {
	cfg := sessionConfig(kind)
	secure := r.TLS != nil || strings.EqualFold(os.Getenv("COOKIE_SECURE"), "true")
	names := map[string]bool{cfg.legacyCookie: true, cfg.productionCookie: true, authCookieName(kind): true}
	for name := range names {
		http.SetCookie(w, &http.Cookie{Name: name, Value: "", Path: "/", HttpOnly: true, Secure: secure, SameSite: cfg.sameSite, MaxAge: -1})
	}
}

func clearLegacySessionCookie(w http.ResponseWriter, r *http.Request, kind authSessionKind) {
	cfg := sessionConfig(kind)
	if cfg.legacyCookie == authCookieName(kind) {
		return
	}
	secure := r.TLS != nil || strings.EqualFold(os.Getenv("COOKIE_SECURE"), "true")
	http.SetCookie(w, &http.Cookie{Name: cfg.legacyCookie, Value: "", Path: "/", HttpOnly: true, Secure: secure, SameSite: cfg.sameSite, MaxAge: -1})
}

func insertAuthSession(ctx context.Context, q interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, kind authSessionKind, ownerID, token string) error {
	return insertAuthSessionWithPersistence(ctx, q, kind, ownerID, token, true)
}

func insertAuthSessionWithPersistence(ctx context.Context, q interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, kind authSessionKind, ownerID, token string, persistent bool) error {
	cfg := sessionConfig(kind)
	now := time.Now().UTC()
	idleExpiry := now.Add(cfg.idle)
	absoluteExpiry := now.Add(cfg.absolute)
	_, err := q.ExecContext(ctx, fmt.Sprintf(`insert into %s (session_id,token_hash,%s,created_at,last_seen_at,idle_expires_at,absolute_expires_at,rotate_after,expires_at,persistent) values ($1,$2,$3,$4,$4,$5,$6,$7,$5,$8)`, cfg.table, cfg.ownerColumn), "auth-"+randHex(12), tokenDigest(token), ownerID, now, idleExpiry, absoluteExpiry, now.Add(sessionRotateAfter), persistent)
	return err
}

type rotateResult struct {
	newToken   string
	failure    string
	ownerID    string
	session    string
	persistent bool
}

func (a *app) rotateAuthSession(ctx context.Context, kind authSessionKind, rawToken string) rotateResult {
	cfg := sessionConfig(kind)
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return rotateResult{}
	}
	defer tx.Rollback()
	hash := tokenDigest(rawToken)
	query := fmt.Sprintf(`select session_id,%s,token_hash,previous_token_hash,previous_valid_until,idle_expires_at,absolute_expires_at,rotate_after,revoked_at,persistent from %s where token_hash=$1 or previous_token_hash=$1 for update`, cfg.ownerColumn, cfg.table)
	var sessionID, ownerID, currentHash, previousHash string
	var previousUntil, idleExpiry, absoluteExpiry, rotateAfter, revokedAt sql.NullTime
	var persistent bool
	if err = tx.QueryRowContext(ctx, query, hash).Scan(&sessionID, &ownerID, &currentHash, &previousHash, &previousUntil, &idleExpiry, &absoluteExpiry, &rotateAfter, &revokedAt, &persistent); err != nil {
		return rotateResult{}
	}
	now := time.Now().UTC()
	result := rotateResult{ownerID: ownerID, session: sessionID, persistent: persistent}
	if revokedAt.Valid {
		result.failure = "session_revoked"
		return result
	}
	if kind == backofficeSessionKind {
		var active bool
		if err = tx.QueryRowContext(ctx, `select active from backoffice_users where username=$1`, ownerID).Scan(&active); err != nil || !active {
			result.failure = "session_revoked"
			_, _ = tx.ExecContext(ctx, `update backoffice_sessions set revoked_at=coalesce(revoked_at,now()) where username=$1`, ownerID)
			_ = tx.Commit()
			return result
		}
	}
	if kind == posStaffSessionKind {
		var enabled bool
		if err = tx.QueryRowContext(ctx, `select ps.active and coalesce(af.pos_enabled,false) from pos_staff ps left join admin_features af on af.admin_id=ps.admin_id where ps.id=$1`, ownerID).Scan(&enabled); err != nil || !enabled {
			result.failure = "pos_not_enabled"
			_, _ = tx.ExecContext(ctx, `update pos_staff_sessions set revoked_at=coalesce(revoked_at,now()) where staff_id=$1`, ownerID)
			_ = tx.Commit()
			return result
		}
	}
	if kind == tournamentStaffSessionKind {
		var enabled bool
		if err = tx.QueryRowContext(ctx, `select ts.active and coalesce(af.tournament_enabled,false) from tournament_staff ts left join admin_features af on af.admin_id=ts.admin_id where ts.id=$1`, ownerID).Scan(&enabled); err != nil || !enabled {
			result.failure = "tournament_not_enabled"
			_, _ = tx.ExecContext(ctx, `update tournament_staff_sessions set revoked_at=coalesce(revoked_at,now()) where staff_id=$1`, ownerID)
			_ = tx.Commit()
			return result
		}
	}
	if kind == tournamentDirectorSessionKind {
		var enabled bool
		if err = tx.QueryRowContext(ctx, `select o.active and coalesce(af.tournament_enabled,false) from tournament_officials o left join admin_features af on af.admin_id=o.admin_id where o.id=$1`, ownerID).Scan(&enabled); err != nil || !enabled {
			result.failure = "tournament_not_enabled"
			_, _ = tx.ExecContext(ctx, `update tournament_director_sessions set revoked_at=coalesce(revoked_at,now()) where official_id=$1`, ownerID)
			_ = tx.Commit()
			return result
		}
	}
	if absoluteExpiry.Valid && !absoluteExpiry.Time.After(now) {
		result.failure = "session_absolute_expired"
		_, _ = tx.ExecContext(ctx, fmt.Sprintf(`update %s set revoked_at=coalesce(revoked_at,now()) where session_id=$1`, cfg.table), sessionID)
		_ = tx.Commit()
		return result
	}
	if idleExpiry.Valid && !idleExpiry.Time.After(now) {
		result.failure = "session_idle_expired"
		_, _ = tx.ExecContext(ctx, fmt.Sprintf(`update %s set revoked_at=coalesce(revoked_at,now()) where session_id=$1`, cfg.table), sessionID)
		_ = tx.Commit()
		return result
	}
	usingPrevious := hash == previousHash && hash != currentHash
	if usingPrevious && kind != adminSessionKind && (!previousUntil.Valid || !previousUntil.Time.After(now)) {
		// A delayed request from another browser tab can legitimately carry the
		// previous cookie. Never revoke the current session based on that request.
		result.failure = "session_token_stale"
		return result
	}
	newIdle := now.Add(cfg.idle)
	if absoluteExpiry.Valid && newIdle.After(absoluteExpiry.Time) {
		newIdle = absoluteExpiry.Time
	}
	// Admin pages are commonly kept open on several courts/tabs for the whole
	// event. Rotating their shared cookie can strand a tab on the previous token
	// when a Set-Cookie response is missed, causing a later match mutation to fail
	// with session_token_stale. Keep the strong random admin token stable while
	// preserving the existing idle and absolute expiry checks above.
	if kind != adminSessionKind && !usingPrevious && (!rotateAfter.Valid || !rotateAfter.Time.After(now)) {
		result.newToken = randHex(24)
		newRotate := now.Add(sessionRotateAfter)
		if absoluteExpiry.Valid && newRotate.After(absoluteExpiry.Time) {
			newRotate = absoluteExpiry.Time
		}
		_, err = tx.ExecContext(ctx, fmt.Sprintf(`update %s set token_hash=$2,previous_token_hash=$3,previous_valid_until=$4,last_seen_at=$5,idle_expires_at=$6,expires_at=$6,rotate_after=$7 where session_id=$1`, cfg.table), sessionID, tokenDigest(result.newToken), currentHash, now.Add(sessionPreviousGrace), now, newIdle, newRotate)
	} else {
		_, err = tx.ExecContext(ctx, fmt.Sprintf(`update %s set last_seen_at=$2,idle_expires_at=$3,expires_at=$3 where session_id=$1`, cfg.table), sessionID, now, newIdle)
	}
	if err != nil || tx.Commit() != nil {
		return rotateResult{}
	}
	return result
}

func (a *app) refreshRequestSessions(w http.ResponseWriter, r *http.Request) *http.Request {
	failures := authFailureMap{}
	for _, kind := range []authSessionKind{adminSessionKind, backofficeSessionKind, publicSessionKind, posStaffSessionKind, tournamentStaffSessionKind, tournamentDirectorSessionKind} {
		token, ok := readSessionCookie(r, kind)
		if !ok {
			continue
		}
		result := a.rotateAuthSession(r.Context(), kind, token)
		if result.failure != "" {
			failures[kind] = result.failure
			if result.failure != "session_token_stale" {
				clearSessionCookies(w, r, kind)
			}
			continue
		}
		if result.newToken != "" {
			setSessionCookiePersistence(w, r, kind, result.newToken, result.persistent)
			r.Header.Set("Cookie", replaceRequestCookie(r, kind, authCookieName(kind), result.newToken))
		} else if productionCookies() && result.session != "" {
			// Seamlessly migrate a valid legacy production cookie to the __Host- name.
			setSessionCookiePersistence(w, r, kind, token, result.persistent)
			r.Header.Set("Cookie", replaceRequestCookie(r, kind, authCookieName(kind), token))
		}
		if productionCookies() && result.session != "" {
			clearLegacySessionCookie(w, r, kind)
		}
	}
	return r.WithContext(context.WithValue(r.Context(), authFailureContextKey, failures))
}

func replaceRequestCookie(r *http.Request, kind authSessionKind, name, value string) string {
	parts := []string{}
	cfg := sessionConfig(kind)
	for _, cookie := range r.Cookies() {
		if cookie.Name != name && cookie.Name != cfg.legacyCookie && cookie.Name != cfg.productionCookie {
			parts = append(parts, cookie.Name+"="+cookie.Value)
		}
	}
	parts = append(parts, name+"="+value)
	return strings.Join(parts, "; ")
}

func authFailure(r *http.Request, kind authSessionKind) string {
	if failures, ok := r.Context().Value(authFailureContextKey).(authFailureMap); ok {
		return failures[kind]
	}
	return ""
}

func writeAuthFailure(w http.ResponseWriter, r *http.Request, kind authSessionKind) {
	code := authFailure(r, kind)
	if code == "" {
		code = "not_logged_in"
	}
	if _, hasCookie := readSessionCookie(r, kind); hasCookie && kind == adminSessionKind {
		log.Printf("auth session failure request_id=%v kind=%s method=%s path=%s code=%s", r.Context().Value(requestIDContextKey), kind, r.Method, normalizeMonitoringPath(r.URL.Path), code)
	}
	writeJSON(w, http.StatusUnauthorized, map[string]string{"error": code, "code": code})
}
