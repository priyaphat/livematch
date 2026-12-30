package main

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"maps"
	"mime"
	"net"
	"net/http"
	"net/smtp"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
)

const (
	adminCookieName              = "livematch_admin_session"
	backofficeCookieName         = "livematch_backoffice_session"
	posStaffCookieName           = "livematch_pos_staff_session"
	tournamentStaffCookieName    = "livematch_tournament_staff_session"
	tournamentDirectorCookieName = "livematch_tournament_director_session"
)

var (
	errCoinOrderNotFound           = errors.New("coin order not found")
	errCoinOrderReviewed           = errors.New("coin order reviewed already")
	errSubscriptionPurchaseBlocked = errors.New("subscription purchase is not available")
)

type adminUser struct {
	ID             string          `json:"id"`
	Email          string          `json:"email"`
	Name           string          `json:"name"`
	POSAdminNumber int64           `json:"posAdminNumber"`
	Verified       bool            `json:"verified"`
	Coins          int             `json:"coins"`
	CreatedAt      string          `json:"createdAt"`
	POSActorID     string          `json:"-"`
	POSActorName   string          `json:"-"`
	POSActorType   string          `json:"-"`
	POSRole        string          `json:"-"`
	POSPermissions map[string]bool `json:"-"`
}

type adminSessionItem struct {
	ID                string  `json:"id"`
	Name              string  `json:"name"`
	Type              string  `json:"type"`
	Players           int     `json:"players"`
	PaidPlayers       int     `json:"paidPlayers"`
	UnpaidPlayers     int     `json:"unpaidPlayers"`
	Matches           int     `json:"matches"`
	QueueMatches      int     `json:"queueMatches"`
	LiveMatches       int     `json:"liveMatches"`
	HistoryMatches    int     `json:"historyMatches"`
	Shuttles          int     `json:"shuttles"`
	Revenue           float64 `json:"revenue"`
	UpdatedAt         string  `json:"updatedAt"`
	Deletable         bool    `json:"deletable"`
	DeleteBlocked     string  `json:"deleteBlockedReason,omitempty"`
	BillingMethod     string  `json:"billingMethod,omitempty"`
	ChargedCoin       int     `json:"chargedCoinCost"`
	RefundAvailable   bool    `json:"refundAvailable"`
	RefundDescription string  `json:"refundDescription,omitempty"`
}

type coinLedgerItem struct {
	ID         int    `json:"id"`
	AdminID    string `json:"adminId"`
	AdminEmail string `json:"adminEmail,omitempty"`
	Delta      int    `json:"delta"`
	Balance    int    `json:"balance"`
	Reason     string `json:"reason"`
	Note       string `json:"note"`
	CreatedAt  string `json:"createdAt"`
}

type coinPackage struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	PriceTHB  int    `json:"priceThb"`
	Coins     int    `json:"coins"`
	BonusText string `json:"bonusText"`
	Active    bool   `json:"active"`
	SortOrder int    `json:"sortOrder"`
}

type subscriptionPackage struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	PriceTHB      int    `json:"priceThb"`
	TotalSessions int    `json:"totalSessions"`
	DurationDays  int    `json:"durationDays"`
	BonusText     string `json:"bonusText"`
	Active        bool   `json:"active"`
	SortOrder     int    `json:"sortOrder"`
}

type subscriptionPurchaseEligibility struct {
	CanPurchase    bool   `json:"canPurchase"`
	Reason         string `json:"reason"`
	Renewal        bool   `json:"renewal"`
	EstimatedStart string `json:"estimatedStartDate"`
	CurrentEndDate string `json:"currentEndDate,omitempty"`
	PendingOrderID string `json:"pendingOrderId,omitempty"`
}

type coinPurchaseOrder struct {
	ID                   string `json:"id"`
	AdminID              string `json:"adminId"`
	AdminEmail           string `json:"adminEmail,omitempty"`
	PackageID            string `json:"packageId"`
	PackageName          string `json:"packageName"`
	ProductType          string `json:"productType"`
	PriceTHB             int    `json:"priceThb"`
	Coins                int    `json:"coins"`
	TotalSessions        int    `json:"totalSessions"`
	DurationDays         int    `json:"durationDays"`
	SubscriptionID       string `json:"subscriptionId,omitempty"`
	SlipImage            string `json:"slipImage,omitempty"`
	Status               string `json:"status"`
	Note                 string `json:"note"`
	TransRef             string `json:"transRef"`
	SlipQRPayload        string `json:"slipQrPayload,omitempty"`
	DetectedAmountTHB    *int   `json:"detectedAmountThb,omitempty"`
	DetectedPaidAt       string `json:"detectedPaidAt,omitempty"`
	DetectedReceiver     string `json:"detectedReceiver,omitempty"`
	VerificationStatus   string `json:"verificationStatus"`
	VerificationNote     string `json:"verificationNote"`
	VerificationProvider string `json:"verificationProvider"`
	ProviderStatus       string `json:"providerStatus"`
	ProviderErrorCode    int    `json:"providerErrorCode,omitempty"`
	ProviderCheckedAt    string `json:"providerCheckedAt,omitempty"`
	CreatedAt            string `json:"createdAt"`
	ReviewedAt           string `json:"reviewedAt,omitempty"`
}

type activityLogItem struct {
	ID         int64  `json:"id"`
	ActorType  string `json:"actorType"`
	ActorID    string `json:"actorId"`
	Action     string `json:"action"`
	TargetType string `json:"targetType"`
	TargetID   string `json:"targetId"`
	Details    string `json:"details"`
	CreatedAt  string `json:"createdAt"`
}

func (a *app) handleAuthRoutes(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	action := strings.TrimPrefix(r.URL.Path, "/api/auth/")
	switch {
	case r.Method == http.MethodPost && action == "register":
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "กรุณาติดต่อ Backoffice เพื่อสร้างบัญชีแอดมิน"})
	case r.Method == http.MethodPost && action == "login":
		a.handleAdminLogin(w, r)
	case r.Method == http.MethodPost && action == "pos/login":
		a.handlePOSAdminLogin(w, r)
	case r.Method == http.MethodPost && action == "tournament/login":
		a.handleTournamentLogin(w, r)
	case r.Method == http.MethodPost && action == "tournament/handoff":
		a.handleTournamentHandoff(w, r)
	case r.Method == http.MethodPost && action == "tournament/handoff/redeem":
		a.handleTournamentHandoffRedeem(w, r)
	case r.Method == http.MethodPost && action == "tournament/logout":
		a.handleTournamentLogout(w, r)
	case r.Method == http.MethodGet && action == "tournament/me":
		a.handleTournamentMe(w, r)
	case r.Method == http.MethodPost && action == "tournament/director/login":
		a.handleTournamentDirectorLogin(w, r)
	case r.Method == http.MethodPost && action == "tournament/director/logout":
		a.handleTournamentDirectorLogout(w, r)
	case r.Method == http.MethodGet && action == "tournament/director/bootstrap":
		a.handleTournamentDirectorBootstrap(w, r)
	case r.Method == http.MethodGet && action == "tournament/director/me":
		a.handleTournamentDirectorMe(w, r)
	case action == "tournament/director/assessment":
		a.tournamentAssessment(w, r, false)
	case r.Method == http.MethodGet && action == "tournament/director/events":
		a.tournamentEvents(w, r)
	case strings.HasPrefix(action, "tournament/director/matches/"):
		if a.withTournamentIdempotency(w, r, func(captured http.ResponseWriter, request *http.Request) {
			a.tournamentMatchRoutes(captured, request, strings.TrimPrefix(action, "tournament/director/"))
		}) {
			return
		}
		a.tournamentMatchRoutes(w, r, strings.TrimPrefix(action, "tournament/director/"))
	case r.Method == http.MethodPost && action == "pos/logout":
		a.handlePOSLogout(w, r)
	case r.Method == http.MethodPost && action == "logout":
		a.handleAdminLogout(w, r)
	case r.Method == http.MethodGet && action == "me":
		a.handleAdminMe(w, r)
	case r.Method == http.MethodGet && action == "pos/me":
		a.handlePOSAdminMe(w, r)
	case r.Method == http.MethodGet && action == "verify-email":
		a.handleVerifyEmail(w, r)
	case r.Method == http.MethodPost && action == "forgot-password":
		a.handleForgotPassword(w, r)
	case r.Method == http.MethodPost && action == "reset-password":
		a.handleResetPassword(w, r)
	default:
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
	}
}

func (a *app) handleAdminRegister(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name     string `json:"name"`
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	email := normalizeEmail(body.Email)
	name := strings.TrimSpace(body.Name)
	if name == "" {
		name = email
	}
	if email == "" || len(body.Password) < 8 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "email and password are required"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	r = r.WithContext(ctx)
	hash, err := bcrypt.GenerateFromPassword([]byte(body.Password), bcrypt.DefaultCost)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	adminID := "admin-" + randHex(8)
	token := randHex(24)
	tokenHash := tokenDigest(token)
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(r.Context(), `select pg_advisory_xact_lock(hashtext($1))`, "pos-login-email:"+email); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	var emailInUse bool
	if emailInUse, err = posLoginEmailInUse(r.Context(), tx, email, ""); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if emailInUse {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "อีเมลนี้ถูกใช้เข้าสู่ระบบแล้ว", "code": "email_in_use"})
		return
	}

	if _, err = tx.ExecContext(r.Context(), `
		insert into admin_users (id, email, name, password_hash)
		values ($1, $2, $3, $4)
	`, adminID, email, name, string(hash)); err != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "อีเมลนี้ถูกใช้เข้าสู่ระบบแล้ว", "code": "email_in_use"})
		return
	}
	if _, err = tx.ExecContext(r.Context(), `
		insert into email_verification_tokens (token_hash, admin_id, expires_at)
		values ($1, $2, now() + interval '24 hours')
	`, tokenHash, adminID); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if err = sendAppEmail(ctx, email, "ยืนยันอีเมล LiveMatch", verifyEmailText(r, token), verifyEmailHTML(r, token)); err != nil {
		log.Printf("registration verification email failed: %v", err)
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "ส่งอีเมลยืนยันไม่สำเร็จ กรุณาลองสมัครใหม่ภายหลัง", "code": "verification_email_unavailable"})
		return
	}
	if err = tx.Commit(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"status": "verification_sent"})
}

func (a *app) handleAdminLogin(w http.ResponseWriter, r *http.Request) {
	a.handleAdminLoginForFeature(w, r, "")
}

func (a *app) handlePOSAdminLogin(w http.ResponseWriter, r *http.Request) {
	a.handlePOSLogin(w, r)
}

func (a *app) handleAdminLoginForFeature(w http.ResponseWriter, r *http.Request, requiredFeature string) {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		Remember *bool  `json:"remember,omitempty"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	user, passwordHash, err := a.adminByEmail(r.Context(), normalizeEmail(body.Email))
	if err != nil || bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(body.Password)) != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{
			"error": "อีเมลหรือรหัสผ่านไม่ถูกต้อง กรุณาตรวจสอบแล้วลองใหม่",
			"code":  "invalid_login",
		})
		return
	}
	if !user.Verified {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "email not verified"})
		return
	}
	if requiredFeature == "pos" && !a.features(r.Context(), user.ID).POSEnabled {
		writeJSON(w, http.StatusForbidden, map[string]string{
			"error": "บัญชีนี้ยังไม่ได้รับสิทธิ์ใช้งาน POS กรุณาติดต่อผู้ดูแลระบบ",
			"code":  "pos_not_enabled",
		})
		return
	}
	token := randHex(24)
	remember := true
	if body.Remember != nil {
		remember = *body.Remember
	}
	if err = insertAuthSessionWithPersistence(r.Context(), a.db, adminSessionKind, user.ID, token, remember); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	setSessionCookiePersistence(w, r, adminSessionKind, token, remember)
	a.writeAdminMe(w, r, user)
}

func (a *app) handleAdminLogout(w http.ResponseWriter, r *http.Request) {
	if token, ok := readAdminCookie(r); ok {
		_, _ = a.db.ExecContext(r.Context(), `update admin_sessions set revoked_at=coalesce(revoked_at,now()) where token_hash=$1 or previous_token_hash=$1`, tokenDigest(token))
	}
	clearAdminCookie(w, r)
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (a *app) handleAdminMe(w http.ResponseWriter, r *http.Request) {
	user, ok := a.currentAdmin(r.Context(), r)
	if !ok {
		writeAuthFailure(w, r, adminSessionKind)
		return
	}
	a.writeAdminMe(w, r, user)
}

func (a *app) handlePOSAdminMe(w http.ResponseWriter, r *http.Request) {
	principal, ok := a.currentPOSPrincipal(r.Context(), r)
	if !ok {
		a.writePOSAuthFailure(w, r)
		return
	}
	a.writePOSMe(w, principal)
}

func (a *app) writeAdminMe(w http.ResponseWriter, r *http.Request, user adminUser) {
	if compactMatchView(r) {
		switch r.URL.Path {
		case "/api/admin/default-settings", "/api/admin/match-policy", "/api/admin/announcement-bell":
			a.matchDefaults(w, r, user)
		default:
			a.matchIdentity(w, r, user)
		}
		return
	}
	var sessions []adminSessionItem
	var dashboardStartAt, dashboardEndAt time.Time
	dashboardPeriod := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("period")))
	if dashboardPeriod == "week" || dashboardPeriod == "month" || dashboardPeriod == "custom" {
		var rangeErr error
		dashboardStartAt, dashboardEndAt, dashboardPeriod, rangeErr = bookingDashboardRangeFromQuery(time.Now(), r.URL.Query())
		if rangeErr != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "กรุณาเลือกช่วงวันที่ให้ถูกต้อง"})
			return
		}
		sessions, _ = a.adminSessionsRange(r.Context(), user.ID, dashboardStartAt, dashboardEndAt)
	} else {
		dashboardPeriod = "all"
		sessions, _ = a.adminSessions(r.Context(), user.ID)
	}
	ledger, _ := a.coinLedger(r.Context(), user.ID, 8)
	defaultSettings, _ := a.adminDefaultSettings(r.Context(), user.ID)
	memberTypes, _ := a.memberTypesForAdmin(r.Context(), user.ID, false)
	mergeMemberEntryFees(&defaultSettings, memberTypes)
	liveMatchCost, hasLiveMatchCost, _ := a.liveMatchCost(r.Context())
	liveShareCost, hasLiveShareCost, _ := a.liveShareCost(r.Context())
	benefits, _ := a.adminBenefits(r.Context(), user.ID, false)
	features := a.features(r.Context(), user.ID)
	memberCount, bookingCount, posSaleCount := 0, 0, 0
	_ = a.db.QueryRowContext(r.Context(), `select count(*) from members where admin_id=$1 and deleted_at is null`, user.ID).Scan(&memberCount)
	_ = a.db.QueryRowContext(r.Context(), `select count(*) from bookings where admin_id=$1`, user.ID).Scan(&bookingCount)
	_ = a.db.QueryRowContext(r.Context(), `select count(*) from pos_sales where admin_id=$1`, user.ID).Scan(&posSaleCount)
	var systemName, logoData string
	var allowMatchGuestEntry bool
	_ = a.db.QueryRowContext(r.Context(), `select system_name,case when logo_data ilike 'data:image/%' then '/api/admin/profile-branding/logo/'||id else logo_data end,allow_match_guest_entry from admin_users where id=$1`, user.ID).Scan(&systemName, &logoData, &allowMatchGuestEntry)
	payload := map[string]any{
		"user":                 user,
		"sessions":             sessions,
		"coinLedger":           ledger,
		"defaultSettings":      defaultSettings,
		"memberTypes":          memberTypes,
		"matchPolicy":          map[string]any{"allowMatchGuestEntry": allowMatchGuestEntry},
		"liveMatchSessionCost": nullableCost(liveMatchCost, hasLiveMatchCost),
		"liveShareSessionCost": nullableCost(liveShareCost, hasLiveShareCost),
		"benefits":             benefits,
		"features":             features,
		"memberCount":          memberCount,
		"bookingCount":         bookingCount,
		"posSaleCount":         posSaleCount,
		"branding":             map[string]any{"systemName": systemName, "logoData": logoData},
		"dashboardPeriod":      dashboardPeriod,
	}
	if !dashboardStartAt.IsZero() {
		payload["dashboardStartAt"] = dashboardStartAt.Format(time.RFC3339)
		payload["dashboardEndAt"] = dashboardEndAt.Format(time.RFC3339)
	}
	writeJSON(w, http.StatusOK, payload)
}

func defaultAdminSettings() Settings {
	settings := defaultState("", "", "").Settings
	normalizeSettings(&settings)
	return settings
}

func normalizeAdminDefaultSettings(settings *Settings) {
	normalizeSettings(settings)
	courts := []string{}
	for _, court := range settings.CourtNames {
		if name := strings.TrimSpace(court); name != "" {
			courts = append(courts, name)
		}
	}
	if len(courts) == 0 {
		courts = []string{"สนาม 1", "สนาม 2", "สนาม 3", "สนาม 4"}
	}
	settings.CourtNames = courts
	settings.CourtCount = len(courts)
	levels := []string{}
	for _, level := range settings.Levels {
		if name := strings.TrimSpace(level); name != "" {
			levels = append(levels, name)
		}
	}
	if len(levels) == 0 {
		levels = []string{"เบา", "กลาง", "หนัก"}
	}
	settings.Levels = levels
	if strings.TrimSpace(settings.AnnouncementTemplate) == "" {
		settings.AnnouncementTemplate = defaultAnnouncementTemplate
	}
	announcements := make([]string, 0, min(5, len(settings.DashboardAnnouncements)))
	for _, item := range settings.DashboardAnnouncements {
		if text := strings.TrimSpace(item); text != "" {
			announcements = append(announcements, text)
			if len(announcements) == 5 {
				break
			}
		}
	}
	settings.DashboardAnnouncements = announcements
}

func (a *app) adminDefaultSettings(ctx context.Context, adminID string) (Settings, error) {
	settings := defaultAdminSettings()
	var raw []byte
	err := a.db.QueryRowContext(ctx, `
		select settings from admin_default_settings where admin_id = $1
	`, adminID).Scan(&raw)
	if err == sql.ErrNoRows {
		return settings, nil
	}
	if err != nil {
		return settings, err
	}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &settings)
	}
	normalizeAdminDefaultSettings(&settings)
	if err := a.hydrateLinkedShuttleBrandPrices(ctx, adminID, &settings, false); err != nil {
		return settings, err
	}
	if types, typeErr := a.memberTypesForAdmin(ctx, adminID, false); typeErr == nil {
		mergeMemberEntryFees(&settings, types)
	}
	return settings, nil
}

func (a *app) hydrateLinkedShuttleBrandPrices(ctx context.Context, adminID string, settings *Settings, strict bool) error {
	for index := range settings.ShuttleBrands {
		productID := strings.TrimSpace(settings.ShuttleBrands[index].POSProductID)
		if productID == "" {
			continue
		}
		var priceSatang int64
		var active, available, trackStock bool
		err := a.db.QueryRowContext(ctx, `select price_satang,active,deleted_at is null,track_stock from pos_products where id=$1 and admin_id=$2`, productID, adminID).Scan(&priceSatang, &active, &available, &trackStock)
		if errors.Is(err, sql.ErrNoRows) || err == nil && (!available || !active || !trackStock) {
			if strict {
				return errors.New("สินค้าที่เชื่อมกับลูกแบดต้องเป็นสินค้า POS ที่เปิดขายและเปิดติดตามสต็อก")
			}
			continue
		}
		if err != nil {
			return err
		}
		settings.ShuttleBrands[index].PriceSatang = priceSatang
		settings.ShuttleBrands[index].Price = roundedBaht(priceSatang)
	}
	if len(settings.ShuttleBrands) > 0 {
		settings.ShuttleFee = roundedBaht(settings.ShuttleBrands[0].PriceSatang)
	}
	return nil
}

func (a *app) handleVerifyEmail(w http.ResponseWriter, r *http.Request) {
	token := strings.TrimSpace(r.URL.Query().Get("token"))
	if prefersHTML(r) {
		target := "/verify-email"
		if token != "" {
			target += "?token=" + token
		}
		http.Redirect(w, r, target, http.StatusFound)
		return
	}
	if token == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "token required"})
		return
	}
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	defer tx.Rollback()
	var adminID string
	err = tx.QueryRowContext(r.Context(), `
		select admin_id from email_verification_tokens
		where token_hash = $1 and used_at is null and expires_at > now()
	`, tokenDigest(token)).Scan(&adminID)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid token"})
		return
	}
	if _, err = tx.ExecContext(r.Context(), `update admin_users set verified_at = now() where id = $1`, adminID); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if _, err = tx.ExecContext(r.Context(), `update email_verification_tokens set used_at = now() where token_hash = $1`, tokenDigest(token)); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if err = tx.Commit(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "verified"})
}

func (a *app) handleForgotPassword(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email string `json:"email"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	user, _, err := a.adminByEmail(r.Context(), normalizeEmail(body.Email))
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]string{"status": "reset_sent"})
		return
	}
	token := randHex(24)
	if _, err = a.db.ExecContext(r.Context(), `
		insert into password_reset_tokens (token_hash, admin_id, expires_at)
		values ($1, $2, now() + interval '2 hours')
	`, tokenDigest(token), user.ID); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if err = sendAppEmail(r.Context(), user.Email, "รีเซ็ตรหัสผ่าน LiveMatch", resetPasswordText(r, token), resetPasswordHTML(r, token)); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "send reset email failed"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "reset_sent"})
}

func (a *app) handleResetPassword(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	if strings.TrimSpace(body.Token) == "" || len(body.Password) < 8 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid reset"})
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(body.Password), bcrypt.DefaultCost)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	defer tx.Rollback()
	var adminID string
	if err = tx.QueryRowContext(r.Context(), `
		select admin_id from password_reset_tokens
		where token_hash = $1 and used_at is null and expires_at > now()
	`, tokenDigest(body.Token)).Scan(&adminID); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid token"})
		return
	}
	if _, err = tx.ExecContext(r.Context(), `update admin_users set password_hash = $2 where id = $1`, adminID, string(hash)); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if _, err = tx.ExecContext(r.Context(), `update password_reset_tokens set used_at = now() where token_hash = $1`, tokenDigest(body.Token)); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if _, err = tx.ExecContext(r.Context(), `update admin_sessions set revoked_at=coalesce(revoked_at,now()) where admin_id=$1`, adminID); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if err = tx.Commit(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "password_reset"})
}

func (a *app) handleAdminSupervisorRoutes(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	action := strings.TrimPrefix(r.URL.Path, "/api/admin/")
	if strings.HasPrefix(action, "pos") {
		principal, ok := a.currentPOSPrincipal(r.Context(), r)
		if !ok {
			a.writePOSAuthFailure(w, r)
			return
		}
		a.handleAdminPOS(w, r, principal.User, action)
		return
	}
	user, ok := a.currentAdmin(r.Context(), r)
	if !ok {
		writeAuthFailure(w, r, adminSessionKind)
		return
	}
	switch {
	case r.Method == http.MethodGet && action == "supervisor/summary":
		a.matchSupervisor(w, r, user, true)
	case r.Method == http.MethodGet && action == "supervisor/sessions":
		a.matchSupervisor(w, r, user, false)
	case r.Method == http.MethodGet && action == "match-defaults":
		a.matchDefaults(w, r, user)
	case r.Method == http.MethodGet && action == "match-pricing":
		a.matchPricing(w, r, user)
	case r.Method == http.MethodGet && action == "match-coin-ledger":
		page, size, _ := paginationParams(r, 20, 100)
		items, total, err := a.coinLedgerPage(r.Context(), user.ID, page, size)
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": "โหลดประวัติ Coin ไม่สำเร็จ"})
			return
		}
		writeJSON(w, 200, map[string]any{"coinLedger": items, "coinLedgerPagination": paginationPayload(page, size, total)})
	case r.Method == http.MethodGet && action == "supervisor":
		a.writeAdminMe(w, r, user)
	case r.Method == http.MethodPut && action == "default-settings":
		a.handleAdminDefaultSettings(w, r, user)
	case (r.Method == http.MethodGet || r.Method == http.MethodPut) && action == "profile":
		a.handleOwnAdminProfile(w, r, user)
	case r.Method == http.MethodPut && action == "profile-branding":
		a.handleAdminProfileBranding(w, r, user)
	case r.Method == http.MethodGet && action == "profile-branding/logo/"+user.ID:
		var value string
		if err := a.db.QueryRowContext(r.Context(), `select logo_data from admin_users where id=$1`, user.ID).Scan(&value); err != nil {
			http.NotFound(w, r)
			return
		}
		serveLegacyImageValue(w, r, value)
	case r.Method == http.MethodPut && action == "match-policy":
		var body struct {
			AllowMatchGuestEntry bool `json:"allowMatchGuestEntry"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&body) != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid match policy"})
			return
		}
		if _, err := a.db.ExecContext(r.Context(), `update admin_users set allow_match_guest_entry=$2,updated_at=now() where id=$1`, user.ID, body.AllowMatchGuestEntry); err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		a.insertActivityLog(r.Context(), "admin", user.ID, "update_match_policy", "admin_user", user.ID, map[string]any{"allowMatchGuestEntry": body.AllowMatchGuestEntry})
		a.writeAdminMe(w, r, user)
	case action == "announcement-bell":
		a.handleAdminAnnouncementBell(w, r, user)
	case r.Method == http.MethodPost && action == "announcement-audio":
		a.handleAdminAnnouncementAudio(w, r)
	case r.Method == http.MethodPost && action == "sessions":
		a.handleCreateOwnedSession(w, r, user)
	case strings.HasPrefix(action, "member-types"):
		a.handleAdminMemberTypes(w, r, user, action)
	case r.Method == http.MethodGet && action == "coin-shop":
		a.handleAdminCoinShop(w, r, user)
	case r.Method == http.MethodGet && action == "coin-orders":
		a.handleAdminCoinOrders(w, r, user)
	case r.Method == http.MethodPost && action == "coin-orders":
		a.handleCreateCoinOrder(w, r, user)
	case strings.HasPrefix(action, "members"):
		a.handleAdminMembers(w, r, user, action)
	case strings.HasPrefix(action, "booking"):
		a.handleAdminBooking(w, r, user, action)
	default:
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
	}
}

func (a *app) handleAdminProfileBranding(w http.ResponseWriter, r *http.Request, user adminUser) {
	var body struct {
		Name       string `json:"name"`
		SystemName string `json:"systemName"`
		LogoData   string `json:"logoData"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 3<<20)).Decode(&body) != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "ข้อมูลระบบไม่ถูกต้อง"})
		return
	}
	body.Name = strings.TrimSpace(body.Name)
	body.SystemName = strings.TrimSpace(body.SystemName)
	if body.Name == "" || utf8.RuneCountInString(body.Name) > 100 || utf8.RuneCountInString(body.SystemName) > 100 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "กรุณากรอกชื่อผู้ดูแล และใช้ชื่อไม่เกิน 100 ตัวอักษร"})
		return
	}
	keepLogo := body.LogoData == "/api/admin/profile-branding/logo/"+user.ID
	if !keepLogo && (len(body.LogoData) > 2_800_000 || !validManagedImage(body.LogoData)) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "โลโก้ต้องเป็น PNG/JPEG/WebP ไม่เกิน 2 MB"})
		return
	}
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "บันทึกโลโก้ไม่สำเร็จ"})
		return
	}
	defer tx.Rollback()
	if !keepLogo {
		if err := externalizeImages(r.Context(), tx, user.ID, "admin_branding", &body.LogoData); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "บันทึกโลโก้ไม่สำเร็จ"})
			return
		}
	}
	if _, err := tx.ExecContext(r.Context(), `update admin_users set name=$2,system_name=$3,logo_data=case when $5 then logo_data else $4 end,updated_at=now() where id=$1`, user.ID, body.Name, body.SystemName, body.LogoData, keepLogo); err != nil || tx.Commit() != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "บันทึกโลโก้ไม่สำเร็จ"})
		return
	}
	user.Name = body.Name
	a.insertActivityLog(r.Context(), "admin", user.ID, "update_admin_branding", "admin_user", user.ID, map[string]any{"systemName": body.SystemName, "hasLogo": body.LogoData != ""})
	a.writeAdminMe(w, r, user)
}

func (a *app) handleAdminDefaultSettings(w http.ResponseWriter, r *http.Request, user adminUser) {
	var settings Settings
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&settings); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid default settings"})
		return
	}
	// Audio file references may only be changed by the multipart bell endpoint.
	currentSettings, currentErr := a.adminDefaultSettings(r.Context(), user.ID)
	if currentErr != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": currentErr.Error()})
		return
	}
	settings.AnnouncementBellKey = currentSettings.AnnouncementBellKey
	settings.AnnouncementBellName = currentSettings.AnnouncementBellName
	settings.AnnouncementBellMIME = currentSettings.AnnouncementBellMIME
	if err := validateDashboardAnnouncements(settings.DashboardAnnouncements); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	normalizeAdminDefaultSettings(&settings)
	if err := a.hydrateLinkedShuttleBrandPrices(r.Context(), user.ID, &settings, true); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	memberTypes, typeErr := a.memberTypesForAdmin(r.Context(), user.ID, false)
	if typeErr != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": typeErr.Error()})
		return
	}
	mergeMemberEntryFees(&settings, memberTypes)
	raw, err := json.Marshal(settings)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid default settings"})
		return
	}
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(r.Context(), `
		insert into admin_default_settings (admin_id, settings)
		values ($1, $2)
		on conflict (admin_id) do update set settings = excluded.settings, updated_at = now()
	`, user.ID, raw); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if err = a.insertActivityLogTx(r.Context(), tx, "admin", user.ID, "update_admin_default_settings", "admin_default_settings", user.ID, map[string]any{"courtCount": len(settings.CourtNames), "levelCount": len(settings.Levels), "shuttleBrandCount": len(settings.ShuttleBrands)}); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if err = tx.Commit(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	a.writeAdminMe(w, r, user)
}

func validateDashboardAnnouncements(items []string) error {
	if len(items) > 5 {
		return errors.New("ประกาศเพิ่มได้สูงสุด 5 รายการ")
	}
	for _, item := range items {
		if utf8.RuneCountInString(strings.TrimSpace(item)) > 200 {
			return errors.New("ประกาศแต่ละรายการต้องไม่เกิน 200 ตัวอักษร")
		}
	}
	return nil
}

func (a *app) handleCreateOwnedSession(w http.ResponseWriter, r *http.Request, user adminUser) {
	var body struct {
		Name      string `json:"name"`
		Type      string `json:"type"`
		RequestID string `json:"requestId"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	requestID := strings.TrimSpace(body.RequestID)
	if len(requestID) > 128 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request id"})
		return
	}
	sessionType := strings.TrimSpace(body.Type)
	if sessionType == "" {
		sessionType = "liveMatch"
	}
	sessionType = normalizeSessionType(sessionType)
	name := strings.TrimSpace(body.Name)
	if name == "" {
		name = "แบดวันนี้"
	}
	id := "session-" + randHex(6)
	state := defaultState(id, name, "")
	state.Session.Type = sessionType
	defaultSettings, err := a.adminDefaultSettings(r.Context(), user.ID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	state.Settings.EntryFee = defaultSettings.EntryFee
	state.Settings.ClubEntryFee = defaultSettings.ClubEntryFee
	state.Settings.MemberEntryFees = maps.Clone(defaultSettings.MemberEntryFees)
	_ = a.db.QueryRowContext(r.Context(), `select allow_match_guest_entry from admin_users where id=$1`, user.ID).Scan(&state.Session.AllowMatchGuestEntry)
	state.Settings.CourtFeePerHour = defaultSettings.CourtFeePerHour
	state.Settings.ShuttleFee = defaultSettings.ShuttleFee
	state.Settings.ShuttleBrands = defaultSettings.ShuttleBrands
	state.Settings.CourtNames = append([]string{}, defaultSettings.CourtNames...)
	state.Settings.CourtCount = len(state.Settings.CourtNames)
	if sessionType == "liveMatch" {
		state.Settings.AnnouncementTemplate = defaultSettings.AnnouncementTemplate
		state.Settings.AnnouncementBellKey = defaultSettings.AnnouncementBellKey
		state.Settings.AnnouncementBellName = defaultSettings.AnnouncementBellName
		state.Settings.AnnouncementBellMIME = defaultSettings.AnnouncementBellMIME
		state.Settings.Levels = append([]string{}, defaultSettings.Levels...)
	}
	normalizeSettings(&state.Settings)
	if sessionType == "liveShare" {
		state.Settings.StartMatchWithShuttle = false
	}
	state.Session.Unlocked = true
	stateJSON, _ := json.Marshal(state)
	courtNames, _ := json.Marshal(state.Settings.CourtNames)
	levels, _ := json.Marshal(state.Settings.Levels)
	shuttleBrands, _ := json.Marshal(state.Settings.ShuttleBrands)
	memberEntryFees, _ := json.Marshal(state.Settings.MemberEntryFees)

	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	defer tx.Rollback()
	if requestID != "" {
		if _, err = tx.ExecContext(r.Context(), `select pg_advisory_xact_lock(hashtextextended($1, 0))`, user.ID+":"+requestID); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		var existingSessionID string
		err = tx.QueryRowContext(r.Context(), `select session_id from session_billing where admin_id = $1 and create_request_id = $2`, user.ID, requestID).Scan(&existingSessionID)
		if err == nil {
			_ = tx.Rollback()
			existingState, loadErr := a.loadState(r.Context(), existingSessionID)
			if loadErr != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": loadErr.Error()})
				return
			}
			existingState.Session.Unlocked = true
			writeJSON(w, http.StatusOK, SessionRecord{ID: existingSessionID, Name: existingState.Session.Name, State: existingState})
			return
		}
		if !errors.Is(err, sql.ErrNoRows) {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
	}
	billing, err := consumeSessionBillingTx(r.Context(), tx, user.ID, sessionType)
	if errors.Is(err, errSessionPriceUnset) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "ยังไม่ได้ตั้งราคา coin"})
		return
	}
	if errors.Is(err, errInsufficientCoins) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "coin ไม่พอ"})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if _, err = tx.ExecContext(r.Context(), `
		insert into sessions (id, name, session_type, admin_passcode, state, admin_id, updated_at)
		values ($1, $2, $3, '', $4, $5, now())
	`, id, name, sessionType, stateJSON, user.ID); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if _, err = tx.ExecContext(r.Context(), `
		insert into session_settings (
			session_id, entry_fee, club_entry_fee, member_entry_fees, court_fee_per_hour, shuttle_fee, shuttle_brands, session_fee, court_count, court_names, levels, allow_cross_level, cross_level_range, random_priority, show_payment_on_share, show_total_on_share, show_waiting_on_queue_share, show_wait_time_players, show_wait_time_pairing, show_wait_time_queue, idle_wait_alert_enabled, match_start_animation_enabled, reset_players_after_finish, start_match_with_shuttle, announcement_template, announcement_bell_key, announcement_bell_name, announcement_bell_mime
		) values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,$25,$26,$27,$28)
	`, id, state.Settings.EntryFee, state.Settings.ClubEntryFee, memberEntryFees, state.Settings.CourtFeePerHour, state.Settings.ShuttleFee, shuttleBrands, state.Settings.SessionFee, state.Settings.CourtCount, courtNames, levels, state.Settings.AllowCrossLevel, state.Settings.CrossLevelRange, state.Settings.RandomPriority, state.Settings.ShowPaymentOnShare, state.Settings.ShowTotalOnShare, state.Settings.ShowWaitingOnQueueShare, state.Settings.ShowWaitTimePlayers, state.Settings.ShowWaitTimePairing, state.Settings.ShowWaitTimeQueue, state.Settings.IdleWaitAlertEnabled, state.Settings.MatchStartAnimationEnabled, state.Settings.ResetPlayersAfterFinish, state.Settings.StartMatchWithShuttle, state.Settings.AnnouncementTemplate, state.Settings.AnnouncementBellKey, state.Settings.AnnouncementBellName, state.Settings.AnnouncementBellMIME); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if _, err = tx.ExecContext(r.Context(), `
		insert into session_billing (session_id, admin_id, session_type, billing_method, base_coin_cost, discount_percent, charged_coin_cost, subscription_id, create_request_id)
		values ($1, $2, $3, $4, $5, $6, $7, nullif($8, ''), $9)
	`, id, user.ID, sessionType, billing.Method, billing.BaseCost, billing.DiscountPercent, billing.ChargedCost, billing.SubscriptionID, requestID); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if billing.Method == "coin" && billing.ChargedCost > 0 {
		if _, err = tx.ExecContext(r.Context(), `
			insert into coin_ledger (admin_id, delta, balance, reason, note)
			values ($1, $2, $3, 'create_session', $4)
		`, user.ID, -billing.ChargedCost, billing.NewCoinBalance, sessionType+" "+id); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
	}
	activityAction := "create_session_spend_coin"
	if billing.Method == "subscription" {
		activityAction = "create_session_use_subscription"
	}
	if err = a.insertActivityLogTx(r.Context(), tx, "admin", user.ID, activityAction, "session", id, map[string]any{
		"billingMethod": billing.Method, "baseCost": billing.BaseCost, "discountPercent": billing.DiscountPercent,
		"chargedCost": billing.ChargedCost, "balance": billing.NewCoinBalance, "subscriptionId": billing.SubscriptionID,
		"subscriptionRemaining": billing.Remaining, "name": name, "type": sessionType, "requestId": requestID,
	}); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if err = tx.Commit(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	nextState, err := a.loadState(r.Context(), id)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	nextState.Session.Unlocked = true
	writeJSON(w, http.StatusCreated, SessionRecord{ID: id, Name: name, State: nextState})
}

func (a *app) handleAdminCoinShop(w http.ResponseWriter, r *http.Request, user adminUser) {
	packages, err := a.coinPackages(r.Context(), true)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	subscriptionPackages, err := a.subscriptionPackages(r.Context(), true)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	orders, err := a.coinPurchaseOrders(r.Context(), user.ID, true, 20)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	qrImage, _ := a.systemSetting(r.Context(), "coinPaymentQrImage")
	promptPay := a.promptPaySettings(r.Context())
	promptPayPayloads := promptPayPayloadsForPackages(promptPay, packages)
	subscriptionPromptPayPayloads := promptPayPayloadsForSubscriptionPackages(promptPay, subscriptionPackages)
	eligibility, eligibilityErr := subscriptionPurchaseEligibilityForAdmin(r.Context(), a.db, user.ID)
	if eligibilityErr != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": eligibilityErr.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"packages":                      packages,
		"subscriptionPackages":          subscriptionPackages,
		"subscriptionEligibility":       eligibility,
		"paymentQrImage":                qrImage,
		"promptPayId":                   promptPay.ID,
		"promptPayType":                 promptPay.Type,
		"promptPayReceiverName":         promptPay.ReceiverName,
		"promptPayPayloads":             promptPayPayloads,
		"subscriptionPromptPayPayloads": subscriptionPromptPayPayloads,
		"promptPayAvailable":            len(promptPayPayloads) > 0 || len(subscriptionPromptPayPayloads) > 0,
		"orders":                        orders,
	})
}

func (a *app) handleCreateCoinOrder(w http.ResponseWriter, r *http.Request, user adminUser) {
	var body struct {
		ProductType string `json:"productType"`
		PackageID   string `json:"packageId"`
		SlipImage   string `json:"slipImage"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	body.ProductType = strings.TrimSpace(body.ProductType)
	if body.ProductType == "" {
		body.ProductType = "coin"
	}
	body.PackageID = strings.TrimSpace(body.PackageID)
	body.SlipImage = strings.TrimSpace(body.SlipImage)
	slipReference := body.SlipImage
	if fileID := managedImageID(slipReference); fileID != "" {
		var key, mime string
		if err := a.db.QueryRowContext(r.Context(), `select storage_key,mime_type from media_files
			where id=$1 and owner_scope=$2 and kind='coin_slip' and staged_until>now()`, fileID, user.ID).Scan(&key, &mime); err != nil {
			writeJSON(w, 400, map[string]string{"error": "ไฟล์สลิปหมดอายุ กรุณาแนบใหม่"})
			return
		}
		raw, err := readManagedImage(key)
		if err != nil {
			writeJSON(w, 400, map[string]string{"error": "อ่านไฟล์สลิปไม่สำเร็จ"})
			return
		}
		body.SlipImage = "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(raw)
	}
	if (body.ProductType != "coin" && body.ProductType != "subscription") || body.PackageID == "" || !validImageData(body.SlipImage, false) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "กรุณาเลือกโปรโมชันและอัปโหลดสลิป"})
		return
	}
	if len(body.SlipImage) > 2_500_000 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "รูปสลิปใหญ่เกินไป"})
		return
	}
	order := coinPurchaseOrder{AdminID: user.ID, ProductType: body.ProductType, PackageID: body.PackageID, SlipImage: body.SlipImage}
	var err error
	if body.ProductType == "subscription" {
		var pkg subscriptionPackage
		err = a.db.QueryRowContext(r.Context(), `
			select id, name, price_thb, total_sessions, duration_days, bonus_text, active, sort_order
			from subscription_packages where id = $1 and active
		`, body.PackageID).Scan(&pkg.ID, &pkg.Name, &pkg.PriceTHB, &pkg.TotalSessions, &pkg.DurationDays, &pkg.BonusText, &pkg.Active, &pkg.SortOrder)
		order.PackageName = pkg.Name
		order.PriceTHB = pkg.PriceTHB
		order.TotalSessions = pkg.TotalSessions
		order.DurationDays = pkg.DurationDays
	} else {
		var pkg coinPackage
		err = a.db.QueryRowContext(r.Context(), `
			select id, name, price_thb, coins, bonus_text, active, sort_order
			from coin_packages where id = $1 and active
		`, body.PackageID).Scan(&pkg.ID, &pkg.Name, &pkg.PriceTHB, &pkg.Coins, &pkg.BonusText, &pkg.Active, &pkg.SortOrder)
		order.PackageName = pkg.Name
		order.PriceTHB = pkg.PriceTHB
		order.Coins = pkg.Coins
	}
	if errors.Is(err, sql.ErrNoRows) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "ไม่พบแพ็กเกจนี้"})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if body.ProductType == "subscription" {
		eligibility, eligibilityErr := subscriptionPurchaseEligibilityForAdmin(r.Context(), a.db, user.ID)
		if eligibilityErr != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": eligibilityErr.Error()})
			return
		}
		if !eligibility.CanPurchase {
			writeJSON(w, http.StatusConflict, map[string]string{"error": eligibility.Reason})
			return
		}
	}
	id := "coin-order-" + randHex(8)
	promptPay := a.promptPaySettings(r.Context())
	slipCheck := inspectSlipImage(body.SlipImage, order.PriceTHB, promptPay, time.Now())
	orderStatus := "pending"
	provider := "local"
	providerStatus := "not_checked"
	providerErrorCode := 0
	slipOK := a.slipOKSettings(r.Context())
	slipLogMeta := slipOKLogMeta{AdminID: user.ID, AdminEmail: user.Email, SourceSystem: "coin_shop", ReferenceID: id}
	if !slipOK.Enabled {
		a.recordSlipOKDecision(slipLogMeta, slipOK, order.PriceTHB, "disabled", "ไม่ได้ส่งตรวจ: ปิดใช้งาน OKSlip", map[string]any{"enabled": false})
	} else if !slipOK.ready() || slipOK.MonthlyCap <= 0 {
		a.recordSlipOKDecision(slipLogMeta, slipOK, order.PriceTHB, "config_not_ready", "ไม่ได้ส่งตรวจ: การตั้งค่า OKSlip ไม่ครบหรือวงเงินรายเดือนเป็น 0", map[string]any{"hasBranchId": slipOK.BranchID != "", "hasApiKey": slipOK.APIKey != "", "monthlyCap": slipOK.MonthlyCap})
	} else {
		quota := a.fetchSlipOKQuota(r.Context(), slipOK)
		if quota.Available && !quota.CapReached {
			checked := a.checkSlipOK(r.Context(), slipOK, body.SlipImage, order.PriceTHB, slipLogMeta)
			provider = "slipok"
			providerStatus = checked.Status
			providerErrorCode = checked.ErrorCode
			if checked.TransRef != "" {
				slipCheck.TransRef = checked.TransRef
			}
			if checked.AmountTHB != nil {
				slipCheck.DetectedAmountTHB = checked.AmountTHB
			}
			if checked.PaidAt != "" {
				slipCheck.DetectedPaidAt = checked.PaidAt
			}
			if checked.Receiver != "" {
				slipCheck.DetectedReceiver = checked.Receiver
			}
			slipCheck.VerificationStatus = checked.Status
			slipCheck.VerificationNote = checked.Note
			if checked.Passed {
				orderStatus = "approved"
			}
		} else if quota.CapReached {
			provider = "slipok"
			providerStatus = "cap_reached"
			slipCheck.VerificationStatus = "manual_review"
			slipCheck.VerificationNote = "Auto Slip ถึงขีดจำกัดรายเดือน ใช้การตรวจสอบด้วยผู้ดูแล"
			a.recordSlipOKDecision(slipLogMeta, slipOK, order.PriceTHB, "cap_reached", slipCheck.VerificationNote, map[string]any{"limit": quota.Limit, "used": quota.Used, "remaining": quota.Remaining, "overQuota": quota.OverQuota})
		} else {
			provider = "slipok"
			providerStatus = "quota_error"
			a.recordSlipOKDecision(slipLogMeta, slipOK, order.PriceTHB, "quota_error", "ไม่ได้ส่งตรวจ: ตรวจสอบโควตา OKSlip ไม่สำเร็จ", map[string]any{"error": quota.Error, "limit": quota.Limit})
			providerStatus = "quota_unavailable"
			slipCheck.VerificationStatus = "manual_review"
			slipCheck.VerificationNote = "ตรวจสอบโควตา Auto Slip ไม่สำเร็จ: " + quota.Error
		}
	}
	if slipCheck.TransRef != "" {
		var existingID string
		err = a.db.QueryRowContext(r.Context(), `
			select id from coin_purchase_orders
			where trans_ref = $1
			limit 1
		`, slipCheck.TransRef).Scan(&existingID)
		if err == nil {
			a.insertActivityLog(r.Context(), "admin", user.ID, "duplicate_coin_purchase_slip", "coin_purchase_order", existingID, map[string]any{"transRef": slipCheck.TransRef, "packageId": order.PackageID, "productType": order.ProductType})
			if provider == "slipok" && orderStatus == "pending" {
				slipCheck.VerificationStatus = "duplicate"
				slipCheck.VerificationNote += " | transRef ซ้ำกับรายการ " + existingID
				slipCheck.TransRef = ""
				err = sql.ErrNoRows
			} else {
				writeJSON(w, http.StatusConflict, map[string]string{"error": "สลิปนี้เคยถูกส่งเข้าระบบแล้ว"})
				return
			}
		}
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
	}
	order.ID = id
	order.Status = orderStatus
	order.TransRef = slipCheck.TransRef
	order.SlipQRPayload = slipCheck.QRPayload
	order.DetectedAmountTHB = slipCheck.DetectedAmountTHB
	order.DetectedPaidAt = slipCheck.DetectedPaidAt
	order.DetectedReceiver = slipCheck.DetectedReceiver
	order.VerificationStatus = slipCheck.VerificationStatus
	order.VerificationNote = slipCheck.VerificationNote
	order.VerificationProvider = provider
	order.ProviderStatus = providerStatus
	order.ProviderErrorCode = providerErrorCode
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	defer tx.Rollback()
	if order.ProductType == "subscription" {
		eligibility, eligibilityErr := subscriptionRenewalWindowTx(r.Context(), tx, user.ID, "")
		if eligibilityErr != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": eligibilityErr.Error()})
			return
		}
		if !eligibility.CanPurchase {
			writeJSON(w, http.StatusConflict, map[string]string{"error": eligibility.Reason})
			return
		}
	}
	slipURL := slipReference
	if err = externalizeImages(r.Context(), tx, user.ID, "coin_slip", &slipURL); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "บันทึกไฟล์สลิปไม่สำเร็จ"})
		return
	}
	if _, err = tx.ExecContext(r.Context(), `
		insert into coin_purchase_orders (
			id, admin_id, product_type, package_id, package_name, price_thb, coins, total_sessions, duration_days, slip_image, status,
			trans_ref, slip_qr_payload, detected_amount_thb, detected_paid_at, detected_receiver,
			verification_status, verification_note, verification_provider, provider_status,
			provider_error_code, provider_checked_at, reviewed_at
		)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21,
			case when $19 = 'slipok' then now() else null end,
			case when $11 = 'approved' then now() else null end)
	`, id, user.ID, order.ProductType, order.PackageID, order.PackageName, order.PriceTHB, order.Coins, order.TotalSessions, order.DurationDays,
		slipURL, orderStatus, slipCheck.TransRef, slipCheck.QRPayload, slipCheck.DetectedAmountTHB, slipCheck.DetectedPaidAt,
		slipCheck.DetectedReceiver, slipCheck.VerificationStatus, slipCheck.VerificationNote, provider, providerStatus, providerErrorCode); err != nil {
		if strings.Contains(err.Error(), "idx_coin_purchase_orders_pending_subscription") {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "มีรายการซื้อแพ็กเกจที่รอตรวจสอบอยู่แล้ว"})
			return
		}
		if strings.Contains(err.Error(), "idx_coin_purchase_orders_trans_ref") || strings.Contains(err.Error(), "duplicate key") {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "สลิปนี้เคยถูกส่งเข้าระบบแล้ว"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if orderStatus == "approved" {
		if order.ProductType == "subscription" {
			if _, err = activateSubscriptionOrderTx(r.Context(), tx, &order, "self-service"); err != nil {
				status := http.StatusInternalServerError
				if errors.Is(err, errSubscriptionPurchaseBlocked) {
					status = http.StatusConflict
				}
				writeJSON(w, status, map[string]string{"error": err.Error()})
				return
			}
		} else {
			var current int
			if err = tx.QueryRowContext(r.Context(), `select coins from admin_users where id = $1 for update`, user.ID).Scan(&current); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			next := current + order.Coins
			if _, err = tx.ExecContext(r.Context(), `update admin_users set coins = $2, updated_at = now() where id = $1`, user.ID, next); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			if _, err = tx.ExecContext(r.Context(), `
				insert into coin_ledger (admin_id, delta, balance, reason, note)
				values ($1, $2, $3, 'coin_purchase', $4)
			`, user.ID, order.Coins, next, "Auto Slip auto-approved order "+id); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
		}
	}
	if err = a.insertActivityLogTx(r.Context(), tx, "admin", user.ID, "submit_coin_purchase", "coin_purchase_order", id, map[string]any{
		"productType": order.ProductType, "packageId": order.PackageID, "priceThb": order.PriceTHB, "coins": order.Coins,
		"totalSessions": order.TotalSessions, "durationDays": order.DurationDays, "subscriptionId": order.SubscriptionID,
		"transRef": slipCheck.TransRef, "verificationStatus": slipCheck.VerificationStatus, "verificationNote": slipCheck.VerificationNote,
	}); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if err = tx.Commit(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	order.AdminEmail = user.Email
	order.SlipImage = slipURL
	a.notifyTelegramCoinOrder(r.Context(), order, user)
	a.handleAdminCoinShop(w, r, user)
}

func (a *app) handleBackofficeRoutes(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	backofficeUser, ok := a.authenticateBackofficeSession(r)
	if !ok {
		backofficeUser, ok = a.authenticateBackoffice(r)
		if ok {
			if err := a.issueBackofficeSession(w, r, backofficeUser); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{
					"error": "ไม่สามารถสร้าง Session หลังบ้านได้ กรุณาลองใหม่อีกครั้ง",
					"code":  "backoffice_session_create_failed",
				})
				return
			}
		}
	}
	if !ok {
		if authFailure(r, backofficeSessionKind) != "" {
			writeAuthFailure(w, r, backofficeSessionKind)
			return
		}
		writeJSON(w, http.StatusUnauthorized, map[string]string{
			"error": "ชื่อผู้ใช้หรือรหัสผ่านไม่ถูกต้อง กรุณาตรวจสอบแล้วลองใหม่",
			"code":  "invalid_backoffice_login",
		})
		return
	}
	action := strings.TrimPrefix(r.URL.Path, "/api/backoffice/")
	switch {
	case r.Method == http.MethodPost && action == "logout":
		a.clearBackofficeSession(w, r)
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	case r.Method == http.MethodGet && action == "bootstrap":
		a.handleBackofficeBootstrap(w, r)
	case r.Method == http.MethodGet && action == "summary":
		// Keep the original response contract during rolling deployments. Older
		// frontend bundles can remain in browser/CDN caches after the backend is
		// upgraded and still require the complete summary payload.
		a.handleBackofficeSummary(w, r)
	case r.Method == http.MethodGet && action == "section":
		a.handleBackofficeSection(w, r)
	case r.Method == http.MethodPost && action == "admins":
		a.handleBackofficeAdminAccount(w, r, backofficeUser, "")
	case strings.HasPrefix(action, "admins/") && !strings.Contains(strings.TrimPrefix(action, "admins/"), "/") && (r.Method == http.MethodPatch || r.Method == http.MethodDelete):
		a.handleBackofficeAdminAccount(w, r, backofficeUser, strings.TrimPrefix(action, "admins/"))
	case r.Method == http.MethodGet && action == "admins":
		a.handleBackofficeAdmins(w, r)
	case r.Method == http.MethodGet && action == "admin-options":
		a.handleBackofficeAdminOptions(w, r)
	case r.Method == http.MethodGet && action == "activity-logs":
		a.handleBackofficeActivityLogs(w, r)
	case r.Method == http.MethodGet && action == "coin-orders":
		a.handleBackofficeCoinOrders(w, r)
	case r.Method == http.MethodGet && action == "coin-ledger":
		a.handleBackofficeCoinLedger(w, r)
	case strings.HasPrefix(action, "support-issues"):
		a.handleBackofficeSupportIssues(w, r, backofficeUser)
	case r.Method == http.MethodPut && strings.HasPrefix(action, "admins/") && strings.HasSuffix(action, "/discount"):
		a.handleBackofficeAdminDiscount(w, r, backofficeUser)
	case r.Method == http.MethodPost && strings.HasPrefix(action, "admins/") && strings.HasSuffix(action, "/subscriptions"):
		a.handleBackofficeAdminSubscriptionCreate(w, r, backofficeUser)
	case r.Method == http.MethodPut && strings.Contains(action, "/subscriptions/"):
		a.handleBackofficeAdminSubscriptionUpdate(w, r, backofficeUser)
	case r.Method == http.MethodPost && strings.Contains(action, "/subscriptions/") && strings.HasSuffix(action, "/cancel"):
		a.handleBackofficeAdminSubscriptionCancel(w, r, backofficeUser)
	case r.Method == http.MethodDelete && strings.HasPrefix(action, "admins/") && strings.Contains(action, "/sessions/"):
		a.handleBackofficeSessionDelete(w, r, backofficeUser)
	case r.Method == http.MethodGet && strings.HasPrefix(action, "admins/") && strings.HasSuffix(action, "/slipok-usage"):
		a.handleBackofficeAdminSlipOKUsage(w, r)
	case r.Method == http.MethodGet && strings.HasPrefix(action, "admins/"):
		a.handleBackofficeAdminDetail(w, r)
	case r.Method == http.MethodPatch && strings.HasPrefix(action, "admins/") && strings.HasSuffix(action, "/features"):
		a.handleBackofficeAdminFeatures(w, r, backofficeUser)
	case r.Method == http.MethodPut && action == "settings":
		a.handleBackofficeSettings(w, r, backofficeUser)
	case r.Method == http.MethodPut && action == "coin-shop":
		a.handleBackofficeCoinShop(w, r, backofficeUser)
	case r.Method == http.MethodPost && action == "telegram-webhook":
		a.handleBackofficeTelegramWebhookSetup(w, r, backofficeUser)
	case r.Method == http.MethodGet && action == "slipok-quota":
		a.handleBackofficeSlipOKQuota(w, r)
	case r.Method == http.MethodGet && action == "slipok-logs":
		a.handleBackofficeSlipOKLogs(w, r)
	case r.Method == http.MethodPost && action == "coins":
		a.handleBackofficeCoinAdjust(w, r, backofficeUser)
	case r.Method == http.MethodPost && strings.HasPrefix(action, "coin-orders/") && strings.HasSuffix(action, "/telegram"):
		a.handleBackofficeCoinOrderTelegram(w, r, backofficeUser)
	case r.Method == http.MethodPost && strings.HasPrefix(action, "coin-orders/") && strings.HasSuffix(action, "/approve"):
		a.handleBackofficeCoinOrderReview(w, r, "approved", backofficeUser)
	case r.Method == http.MethodPost && strings.HasPrefix(action, "coin-orders/") && strings.HasSuffix(action, "/reject"):
		a.handleBackofficeCoinOrderReview(w, r, "rejected", backofficeUser)
	default:
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
	}
}

func (a *app) handleBackofficeSessionDelete(w http.ResponseWriter, r *http.Request, actor string) {
	parts := strings.Split(strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/backoffice/"), "/"), "/")
	if len(parts) != 4 || parts[0] != "admins" || parts[2] != "sessions" || parts[1] == "" || parts[3] == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid session target"})
		return
	}
	adminID, sessionID := parts[1], parts[3]
	refund, _ := strconv.ParseBool(r.URL.Query().Get("refund"))
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	defer tx.Rollback()

	var sessionName, sessionType string
	var usageStarted bool
	err = tx.QueryRowContext(r.Context(), `
		select coalesce(name, id), coalesce(session_type, 'liveMatch'), usage_started_at is not null
		from sessions where id = $1 and admin_id = $2 for update
	`, sessionID, adminID).Scan(&sessionName, &sessionType, &usageStarted)
	if errors.Is(err, sql.ErrNoRows) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "session not found"})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if usageStarted {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "Session เริ่มใช้งานแล้ว ไม่สามารถลบได้"})
		return
	}

	var billingMethod, subscriptionID string
	var baseCost, discountPercent, chargedCost int
	billingErr := tx.QueryRowContext(r.Context(), `
		select billing_method, base_coin_cost, discount_percent, charged_coin_cost, coalesce(subscription_id, '')
		from session_billing where session_id = $1 and admin_id = $2 for update
	`, sessionID, adminID).Scan(&billingMethod, &baseCost, &discountPercent, &chargedCost, &subscriptionID)
	if billingErr != nil && !errors.Is(billingErr, sql.ErrNoRows) {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": billingErr.Error()})
		return
	}

	refundedCoins, refundedSessions := 0, 0
	if refund {
		if errors.Is(billingErr, sql.ErrNoRows) {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "Session นี้ไม่มีข้อมูลค่าบริการที่คืนได้"})
			return
		}
		switch billingMethod {
		case "coin":
			if chargedCost <= 0 {
				writeJSON(w, http.StatusConflict, map[string]string{"error": "Session นี้ไม่มี Coin ที่ต้องคืน"})
				return
			}
			var currentCoins int
			if err = tx.QueryRowContext(r.Context(), `select coins from admin_users where id = $1 for update`, adminID).Scan(&currentCoins); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			nextCoins := currentCoins + chargedCost
			if _, err = tx.ExecContext(r.Context(), `update admin_users set coins = $2, updated_at = now() where id = $1`, adminID, nextCoins); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			if _, err = tx.ExecContext(r.Context(), `insert into coin_ledger (admin_id, delta, balance, reason, note) values ($1,$2,$3,'session_refund',$4)`, adminID, chargedCost, nextCoins, "refund "+sessionType+" "+sessionID); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			refundedCoins = chargedCost
		case "subscription":
			if subscriptionID == "" {
				writeJSON(w, http.StatusConflict, map[string]string{"error": "ไม่พบแพ็กเกจเดิมของ Session นี้"})
				return
			}
			var usedSessions int
			if err = tx.QueryRowContext(r.Context(), `select used_sessions from admin_subscriptions where id = $1 and admin_id = $2 for update`, subscriptionID, adminID).Scan(&usedSessions); errors.Is(err, sql.ErrNoRows) || usedSessions <= 0 {
				writeJSON(w, http.StatusConflict, map[string]string{"error": "ไม่สามารถคืนสิทธิ์แพ็กเกจรายการนี้ได้"})
				return
			} else if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			if _, err = tx.ExecContext(r.Context(), `update admin_subscriptions set used_sessions = used_sessions - 1, updated_at = now() where id = $1`, subscriptionID); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			refundedSessions = 1
		default:
			writeJSON(w, http.StatusConflict, map[string]string{"error": "Session นี้ไม่มีค่าบริการที่คืนได้"})
			return
		}
	}

	if err = a.insertActivityLogTx(r.Context(), tx, "backoffice", actor, "delete_admin_session", "session", sessionID, map[string]any{
		"adminId": adminID, "name": sessionName, "type": sessionType, "refund": refund,
		"billingMethod": billingMethod, "baseCost": baseCost, "discountPercent": discountPercent,
		"chargedCoinCost": chargedCost, "subscriptionId": subscriptionID,
		"refundedCoins": refundedCoins, "refundedSessions": refundedSessions,
	}); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if _, err = tx.ExecContext(r.Context(), `delete from sessions where id = $1 and admin_id = $2`, sessionID, adminID); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if err = tx.Commit(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	a.writeBackofficeAdminDetail(w, r, adminID)
}

func (a *app) handleBackofficeCoinOrderTelegram(w http.ResponseWriter, r *http.Request, actor string) {
	orderID := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/backoffice/coin-orders/"), "/telegram"))
	if orderID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing order id"})
		return
	}
	var order coinPurchaseOrder
	var user adminUser
	err := a.db.QueryRowContext(r.Context(), `
		select o.id, o.admin_id, coalesce(u.email, ''), o.product_type, o.package_id, o.package_name,
			o.price_thb, o.coins, o.total_sessions, o.duration_days, coalesce(o.subscription_id, ''),
			o.slip_image, o.status, o.note, o.trans_ref, o.verification_status, o.verification_note
		from coin_purchase_orders o
		left join admin_users u on u.id = o.admin_id
		where o.id = $1
	`, orderID).Scan(
		&order.ID, &order.AdminID, &order.AdminEmail, &order.ProductType, &order.PackageID, &order.PackageName,
		&order.PriceTHB, &order.Coins, &order.TotalSessions, &order.DurationDays, &order.SubscriptionID,
		&order.SlipImage, &order.Status, &order.Note, &order.TransRef, &order.VerificationStatus, &order.VerificationNote,
	)
	if errors.Is(err, sql.ErrNoRows) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "order not found"})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	user.ID = order.AdminID
	user.Email = order.AdminEmail
	if err = a.notifyTelegramCoinOrder(r.Context(), order, user); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	a.insertActivityLog(r.Context(), "backoffice", actor, "resend_coin_order_telegram", "coin_purchase_order", order.ID, map[string]any{"status": order.Status})
	writeJSON(w, http.StatusOK, map[string]any{"status": "sent", "orderId": order.ID})
}

func paginationParams(r *http.Request, defaultSize, maxSize int) (int, int, int) {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	pageSize, _ := strconv.Atoi(r.URL.Query().Get("pageSize"))
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = defaultSize
	}
	if pageSize > maxSize {
		pageSize = maxSize
	}
	return page, pageSize, (page - 1) * pageSize
}

func paginationPayload(page, pageSize, total int) map[string]int {
	totalPages := 0
	if total > 0 {
		totalPages = (total + pageSize - 1) / pageSize
	}
	return map[string]int{
		"page":       page,
		"pageSize":   pageSize,
		"total":      total,
		"totalPages": totalPages,
	}
}

func (a *app) handleAdminCoinOrders(w http.ResponseWriter, r *http.Request, user adminUser) {
	page, pageSize, _ := paginationParams(r, 10, 50)
	orders, total, err := a.coinPurchaseOrdersPage(r.Context(), user.ID, true, page, pageSize)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"orders":     orders,
		"pagination": paginationPayload(page, pageSize, total),
	})
}

func (a *app) handleBackofficeCoinOrders(w http.ResponseWriter, r *http.Request) {
	page, pageSize, _ := paginationParams(r, 10, 50)
	orders, total, err := a.coinPurchaseOrdersPage(r.Context(), "", true, page, pageSize)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"orders":     orders,
		"pagination": paginationPayload(page, pageSize, total),
	})
}

func (a *app) handleBackofficeCoinLedger(w http.ResponseWriter, r *http.Request) {
	page, pageSize, _ := paginationParams(r, 20, 100)
	items, total, err := a.coinLedgerPage(r.Context(), "", page, pageSize)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items":      items,
		"pagination": paginationPayload(page, pageSize, total),
	})
}

func (a *app) handleBackofficeActivityLogs(w http.ResponseWriter, r *http.Request) {
	page, pageSize, _ := paginationParams(r, 20, 100)
	userID := strings.TrimSpace(r.URL.Query().Get("userId"))
	sessionID := strings.TrimSpace(r.URL.Query().Get("sessionId"))
	logs, total, err := a.activityLogsPage(r.Context(), page, pageSize, userID, sessionID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	sessionOptions := []map[string]any{}
	if userID != "" {
		sessionOptions, _ = a.activitySessionOptions(r.Context(), userID)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"logs":           logs,
		"sessionOptions": sessionOptions,
		"pagination":     paginationPayload(page, pageSize, total),
	})
}

func (a *app) activitySessionOptions(ctx context.Context, adminID string) ([]map[string]any, error) {
	items := []map[string]any{}
	rows, err := a.db.QueryContext(ctx, `
		select s.id, coalesce(s.name, s.id)
		from sessions s
		where s.admin_id = $1
		order by s.updated_at desc,s.id desc
		limit 20
	`, adminID)
	if err != nil {
		return items, err
	}
	defer rows.Close()
	for rows.Next() {
		var sessionID, sessionName string
		if err := rows.Scan(&sessionID, &sessionName); err != nil {
			return items, err
		}
		items = append(items, map[string]any{
			"id":    sessionID,
			"label": sessionName,
		})
	}
	return items, rows.Err()
}

func (a *app) handleBackofficeAdminDetail(w http.ResponseWriter, r *http.Request) {
	adminID := strings.TrimSpace(strings.TrimPrefix(r.URL.Path, "/api/backoffice/admins/"))
	a.writeBackofficeAdminDetail(w, r, adminID)
}

func parseSlipOKUsageMonth(value string, now time.Time) (time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return slipOKMonthStart(now), nil
	}
	month, err := time.ParseInLocation("2006-01", value, bangkokLocation)
	if err != nil || month.Format("2006-01") != value {
		return time.Time{}, errors.New("invalid month")
	}
	return month, nil
}

func (a *app) handleBackofficeAdminSlipOKUsage(w http.ResponseWriter, r *http.Request) {
	action := strings.TrimPrefix(r.URL.Path, "/api/backoffice/admins/")
	adminID := strings.TrimSpace(strings.TrimSuffix(action, "/slipok-usage"))
	if adminID == "" || strings.Contains(adminID, "/") {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing admin id"})
		return
	}
	var exists bool
	if err := a.db.QueryRowContext(r.Context(), `select exists(select 1 from admin_users where id=$1)`, adminID).Scan(&exists); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if !exists {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "admin not found"})
		return
	}
	month, err := parseSlipOKUsageMonth(r.URL.Query().Get("month"), time.Now())
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "เดือนต้องอยู่ในรูปแบบ YYYY-MM", "code": "invalid_month"})
		return
	}
	settings := a.bookingSlipOKSettings(r.Context(), adminID)
	used, err := a.slipOKMonthlyUsed(r.Context(), adminID, "booking", month)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	rows, err := a.db.QueryContext(r.Context(), `
		select to_char(month_start,'YYYY-MM'),used
		from slipok_monthly_usage
		where admin_id=$1 and source_system='booking'
		order by month_start desc
	`, adminID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	defer rows.Close()
	history := []map[string]any{}
	totalUsed := 0
	for rows.Next() {
		var itemMonth string
		var itemUsed int
		if err = rows.Scan(&itemMonth, &itemUsed); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		totalUsed += itemUsed
		history = append(history, map[string]any{"month": itemMonth, "used": itemUsed})
	}
	if err = rows.Err(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	result := map[string]any{
		"month": month.Format("2006-01"), "used": used, "totalUsed": totalUsed, "history": history,
		"enabled": settings.Enabled, "configured": settings.BranchID != "" && settings.APIKey != "",
		"limitEnabled": settings.LimitEnabled, "limit": max(0, settings.MonthlyCap),
	}
	if settings.LimitEnabled {
		result["remaining"] = max(0, settings.MonthlyCap-used)
	}
	if r.URL.Query().Get("includeProvider") != "0" {
		result["provider"] = a.fetchSlipOKQuota(r.Context(), settings)
	}
	writeJSON(w, http.StatusOK, result)
}

func (a *app) writeBackofficeAdminDetail(w http.ResponseWriter, r *http.Request, adminID string) {
	if adminID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing admin id"})
		return
	}
	var user adminUser
	err := a.db.QueryRowContext(r.Context(), `
		select id, email, name, verified_at is not null, coins,
			to_char(created_at at time zone 'Asia/Bangkok', 'YYYY-MM-DD HH24:MI')
		from admin_users
		where id = $1
	`, adminID).Scan(&user.ID, &user.Email, &user.Name, &user.Verified, &user.Coins, &user.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "admin not found"})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	sessionPage, sessionPageSize := backofficeDetailPagination(r, "session", 10)
	orderPage, orderPageSize := backofficeDetailPagination(r, "order", 10)
	ledgerPage, ledgerPageSize := backofficeDetailPagination(r, "ledger", 10)
	sessions, sessionTotal, _ := a.adminSessionsPage(r.Context(), adminID, sessionPage, sessionPageSize)
	ledger, ledgerTotal, _ := a.coinLedgerPage(r.Context(), adminID, ledgerPage, ledgerPageSize)
	orders, orderTotal, _ := a.coinPurchaseOrdersPage(r.Context(), adminID, true, orderPage, orderPageSize)
	benefits, _ := a.adminBenefits(r.Context(), adminID, true)
	features := a.features(r.Context(), adminID)
	memberCount, bookingCount, posSaleCount := 0, 0, 0
	_ = a.db.QueryRowContext(r.Context(), `select count(*) from members where admin_id=$1 and deleted_at is null`, adminID).Scan(&memberCount)
	_ = a.db.QueryRowContext(r.Context(), `select count(*) from bookings where admin_id=$1`, adminID).Scan(&bookingCount)
	_ = a.db.QueryRowContext(r.Context(), `select count(*) from pos_sales where admin_id=$1`, adminID).Scan(&posSaleCount)
	writeJSON(w, http.StatusOK, map[string]any{
		"user":              user,
		"sessions":          sessions,
		"coinLedger":        ledger,
		"orders":            orders,
		"benefits":          benefits,
		"features":          features,
		"memberCount":       memberCount,
		"bookingCount":      bookingCount,
		"posSaleCount":      posSaleCount,
		"sessionPagination": map[string]any{"page": sessionPage, "pageSize": sessionPageSize, "total": sessionTotal, "totalPages": (sessionTotal + sessionPageSize - 1) / sessionPageSize},
		"orderPagination":   map[string]any{"page": orderPage, "pageSize": orderPageSize, "total": orderTotal, "totalPages": (orderTotal + orderPageSize - 1) / orderPageSize},
		"ledgerPagination":  map[string]any{"page": ledgerPage, "pageSize": ledgerPageSize, "total": ledgerTotal, "totalPages": (ledgerTotal + ledgerPageSize - 1) / ledgerPageSize},
	})
}

func backofficeDetailPagination(r *http.Request, prefix string, defaultSize int) (int, int) {
	page, _ := strconv.Atoi(r.URL.Query().Get(prefix + "Page"))
	pageSize, _ := strconv.Atoi(r.URL.Query().Get(prefix + "PageSize"))
	if page < 1 {
		page = 1
	}
	if pageSize < 5 || pageSize > 100 {
		pageSize = defaultSize
	}
	return page, pageSize
}

func (a *app) handleBackofficeSummary(w http.ResponseWriter, r *http.Request) {
	users := []map[string]any{}
	rows, err := a.db.QueryContext(r.Context(), `
		select u.id, u.email, u.name, u.pos_admin_number, u.verified_at is not null, u.coins,
			(select count(*) from sessions s where s.admin_id = u.id),
			to_char(u.created_at at time zone 'Asia/Bangkok', 'YYYY-MM-DD HH24:MI')
		from admin_users u
		order by u.created_at desc
	`)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	defer rows.Close()
	for rows.Next() {
		var id, email, name, createdAt string
		var posAdminNumber int64
		var verified bool
		var coins, sessions int
		if err := rows.Scan(&id, &email, &name, &posAdminNumber, &verified, &coins, &sessions, &createdAt); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		benefits, _ := a.adminBenefits(r.Context(), id, false)
		users = append(users, map[string]any{"id": id, "email": email, "name": name, "posAdminNumber": posAdminNumber, "verified": verified, "coins": coins, "sessions": sessions, "createdAt": createdAt, "discountPercent": benefits.DiscountPercent, "subscription": benefits.Subscription})
	}
	ledger, _ := a.coinLedger(r.Context(), "", 30)
	liveMatchCost, hasLiveMatchCost, _ := a.liveMatchCost(r.Context())
	liveShareCost, hasLiveShareCost, _ := a.liveShareCost(r.Context())
	tournamentFreeParticipants, tournamentCoinPerParticipant := a.tournamentPricing(r.Context())
	packages, _ := a.coinPackages(r.Context(), false)
	subscriptionPackages, _ := a.subscriptionPackages(r.Context(), false)
	orders, _ := a.coinPurchaseOrders(r.Context(), "", true, 50)
	logs, _ := a.activityLogs(r.Context(), 80)
	qrImage, _ := a.systemSetting(r.Context(), "coinPaymentQrImage")
	promptPay := a.promptPaySettings(r.Context())
	telegramSettings := a.telegramNotifySettings(r.Context())
	slipOKSettings := a.slipOKSettings(r.Context())
	slipOKQuota := a.fetchSlipOKQuota(r.Context(), slipOKSettings)
	ttsUsage := a.tts.usageSnapshot(r.Context())
	if telegramSettings.WebhookSecret == "" {
		telegramSettings.WebhookSecret = a.ensureTelegramWebhookSecret(r.Context())
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"users":                         users,
		"coinLedger":                    ledger,
		"liveMatchSessionCost":          nullableCost(liveMatchCost, hasLiveMatchCost),
		"liveShareSessionCost":          nullableCost(liveShareCost, hasLiveShareCost),
		"tournamentFreeParticipants":    tournamentFreeParticipants,
		"tournamentCoinPerParticipant":  tournamentCoinPerParticipant,
		"coinPackages":                  packages,
		"subscriptionPackages":          subscriptionPackages,
		"coinPaymentQrImage":            qrImage,
		"promptPayId":                   promptPay.ID,
		"promptPayType":                 promptPay.Type,
		"promptPayReceiverName":         promptPay.ReceiverName,
		"promptPayPayloads":             promptPayPayloadsForPackages(promptPay, packages),
		"subscriptionPromptPayPayloads": promptPayPayloadsForSubscriptionPackages(promptPay, subscriptionPackages),
		"telegramBotToken":              telegramSettings.BotToken,
		"telegramChatId":                telegramSettings.ChatID,
		"telegramWebhookSecret":         telegramSettings.WebhookSecret,
		"telegramWebhookUrl":            telegramWebhookURL(telegramSettings),
		"telegramNotifyEnabled":         telegramSettings.enabled(),
		"slipOKEnabled":                 slipOKSettings.Enabled,
		"slipOKBranchId":                slipOKSettings.BranchID,
		"slipOKApiKeyMasked":            maskSecret(slipOKSettings.APIKey),
		"slipOKMonthlyCap":              slipOKSettings.MonthlyCap,
		"slipOKQuota":                   slipOKQuota,
		"ttsUsage":                      ttsUsage,
		"coinPurchaseOrders":            orders,
		"activityLogs":                  logs,
	})
}

func (a *app) handleBackofficeBootstrap(w http.ResponseWriter, r *http.Request) {
	liveMatchCost, hasLiveMatchCost, err := a.liveMatchCost(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	liveShareCost, hasLiveShareCost, err := a.liveShareCost(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	tournamentFreeParticipants, tournamentCoinPerParticipant := a.tournamentPricing(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{
		"liveMatchSessionCost":         liveMatchCost,
		"liveShareSessionCost":         liveShareCost,
		"hasLiveMatchCost":             hasLiveMatchCost,
		"hasLiveShareCost":             hasLiveShareCost,
		"tournamentFreeParticipants":   tournamentFreeParticipants,
		"tournamentCoinPerParticipant": tournamentCoinPerParticipant,
		"ttsUsage":                     a.tts.usageSnapshot(r.Context()),
	})
}

func (a *app) handleBackofficeSection(w http.ResponseWriter, r *http.Request) {
	switch strings.TrimSpace(r.URL.Query().Get("name")) {
	case "integrations":
		telegramSettings := a.telegramNotifySettings(r.Context())
		if telegramSettings.WebhookSecret == "" {
			telegramSettings.WebhookSecret = a.ensureTelegramWebhookSecret(r.Context())
		}
		slipSettings := a.slipOKSettings(r.Context())
		writeJSON(w, http.StatusOK, map[string]any{
			"telegramBotToken":      telegramSettings.BotToken,
			"telegramChatId":        telegramSettings.ChatID,
			"telegramWebhookSecret": telegramSettings.WebhookSecret,
			"telegramWebhookUrl":    telegramWebhookURL(telegramSettings),
			"telegramNotifyEnabled": telegramSettings.enabled(),
			"slipOKEnabled":         slipSettings.Enabled,
			"slipOKBranchId":        slipSettings.BranchID,
			"slipOKApiKeyMasked":    maskSecret(slipSettings.APIKey),
			"slipOKMonthlyCap":      slipSettings.MonthlyCap,
			"slipOKQuota":           a.fetchSlipOKQuota(r.Context(), slipSettings),
		})
	case "promotions":
		packages, err := a.coinPackages(r.Context(), false)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		subscriptionPackages, err := a.subscriptionPackages(r.Context(), false)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		qrImage, _ := a.systemSetting(r.Context(), "coinPaymentQrImage")
		promptPay := a.promptPaySettings(r.Context())
		writeJSON(w, http.StatusOK, map[string]any{
			"coinPackages":                  packages,
			"subscriptionPackages":          subscriptionPackages,
			"coinPaymentQrImage":            qrImage,
			"promptPayId":                   promptPay.ID,
			"promptPayType":                 promptPay.Type,
			"promptPayReceiverName":         promptPay.ReceiverName,
			"promptPayPayloads":             promptPayPayloadsForPackages(promptPay, packages),
			"subscriptionPromptPayPayloads": promptPayPayloadsForSubscriptionPackages(promptPay, subscriptionPackages),
		})
	default:
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unknown backoffice section"})
	}
}

func (a *app) handleBackofficeAdmins(w http.ResponseWriter, r *http.Request) {
	page, pageSize, offset := paginationParams(r, 20, 100)
	search := strings.TrimSpace(r.URL.Query().Get("search"))
	pattern := "%" + search + "%"
	var total int
	if err := a.db.QueryRowContext(r.Context(), `
		select count(*) from admin_users u
		where $1 = '' or u.email ilike $2 or u.name ilike $2 or cast(u.pos_admin_number as text) ilike $2
	`, search, pattern).Scan(&total); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	monthStart := slipOKMonthStart(time.Now())
	rows, err := a.db.QueryContext(r.Context(), `
		select u.id,u.email,u.name,u.pos_admin_number,u.verified_at is not null,u.disabled_at is not null,u.profile_phone,u.coins,
			coalesce(sc.sessions,0),to_char(u.created_at at time zone 'Asia/Bangkok','YYYY-MM-DD HH24:MI'),
			coalesce(d.discount_percent,0),
			coalesce(bs.slipok_limit_enabled,false),coalesce(bs.slipok_monthly_cap,0),coalesce(su.used,0),
			coalesce(sub.id,''),coalesce(to_char(sub.start_date,'YYYY-MM-DD'),''),coalesce(to_char(sub.end_date,'YYYY-MM-DD'),''),
			coalesce(sub.total_sessions,0),coalesce(sub.used_sessions,0)
		from admin_users u
		left join (select admin_id,count(*)::int sessions from sessions group by admin_id) sc on sc.admin_id=u.id
		left join admin_discounts d on d.admin_id=u.id
		left join booking_settings bs on bs.admin_id=u.id
		left join slipok_monthly_usage su on su.admin_id=u.id and su.source_system='booking' and su.month_start=$3
		left join lateral (
			select s.id,s.start_date,s.end_date,s.total_sessions,s.used_sessions
			from admin_subscriptions s where s.admin_id=u.id and s.cancelled_at is null
			order by case when current_date between s.start_date and s.end_date and s.used_sessions<s.total_sessions then 0
			              when s.start_date>current_date then 1 else 2 end,s.start_date desc limit 1
		) sub on true
		where $1='' or u.email ilike $2 or u.name ilike $2 or cast(u.pos_admin_number as text) ilike $2
		order by u.created_at desc limit $4 offset $5
	`, search, pattern, monthStart, pageSize, offset)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	defer rows.Close()
	users := []map[string]any{}
	for rows.Next() {
		var id, email, name, createdAt, subID, subStart, subEnd string
		var posAdminNumber int64
		var verified, disabled, limitEnabled bool
		var phone string
		var coins, sessions, discount, limit, used, subTotal, subUsed int
		if err := rows.Scan(&id, &email, &name, &posAdminNumber, &verified, &disabled, &phone, &coins, &sessions, &createdAt, &discount, &limitEnabled, &limit, &used, &subID, &subStart, &subEnd, &subTotal, &subUsed); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		var subscription any
		if subID != "" {
			item := adminSubscription{ID: subID, StartDate: subStart, EndDate: subEnd, TotalSessions: subTotal, UsedSessions: subUsed, Remaining: max(0, subTotal-subUsed)}
			item.Status = subscriptionStatus(item, todayBangkok())
			subscription = item
		}
		remaining := any(nil)
		if limitEnabled {
			remaining = max(0, limit-used)
		}
		users = append(users, map[string]any{
			"id": id, "email": email, "name": name, "posAdminNumber": posAdminNumber, "verified": verified, "disabled": disabled, "phone": phone,
			"coins": coins, "sessions": sessions, "createdAt": createdAt, "discountPercent": discount, "subscription": subscription,
			"slipOKUsage": map[string]any{"month": monthStart.Format("2006-01"), "used": used, "limitEnabled": limitEnabled, "limit": limit, "remaining": remaining},
		})
	}
	if err := rows.Err(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": users, "pagination": paginationPayload(page, pageSize, total)})
}

func (a *app) handleBackofficeAdminOptions(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit < 1 || limit > 50 {
		limit = 20
	}
	search := strings.TrimSpace(r.URL.Query().Get("search"))
	rows, err := a.db.QueryContext(r.Context(), `
		select id,email,name from admin_users
		where $1='' or email ilike $2 or name ilike $2 or cast(pos_admin_number as text) ilike $2
		order by created_at desc limit $3
	`, search, "%"+search+"%", limit)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	defer rows.Close()
	items := []map[string]string{}
	for rows.Next() {
		var id, email, name string
		if err := rows.Scan(&id, &email, &name); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		items = append(items, map[string]string{"id": id, "email": email, "name": name})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (a *app) handleBackofficeSettings(w http.ResponseWriter, r *http.Request, actor string) {
	var body struct {
		LiveMatchSessionCost         *int `json:"liveMatchSessionCost"`
		LiveShareSessionCost         *int `json:"liveShareSessionCost"`
		TournamentFreeParticipants   *int `json:"tournamentFreeParticipants"`
		TournamentCoinPerParticipant *int `json:"tournamentCoinPerParticipant"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	if body.LiveMatchSessionCost == nil || *body.LiveMatchSessionCost < 0 || body.LiveShareSessionCost == nil || *body.LiveShareSessionCost < 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid coin price"})
		return
	}
	currentFree, currentPer := a.tournamentPricing(r.Context())
	if body.TournamentFreeParticipants == nil {
		body.TournamentFreeParticipants = &currentFree
	}
	if body.TournamentCoinPerParticipant == nil {
		body.TournamentCoinPerParticipant = &currentPer
	}
	if *body.TournamentFreeParticipants < 0 || *body.TournamentCoinPerParticipant < 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid tournament price"})
		return
	}
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(r.Context(), `
		insert into system_settings (key, value)
		values ('liveMatchSessionCoinCost', $1)
		on conflict (key) do update set value = excluded.value, updated_at = now()
	`, strconv.Itoa(*body.LiveMatchSessionCost)); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if _, err := tx.ExecContext(r.Context(), `insert into system_settings(key,value) values ('tournamentFreeParticipants',$1),('tournamentCoinPerParticipant',$2) on conflict(key) do update set value=excluded.value,updated_at=now()`, strconv.Itoa(*body.TournamentFreeParticipants), strconv.Itoa(*body.TournamentCoinPerParticipant)); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if _, err := tx.ExecContext(r.Context(), `
		insert into system_settings (key, value)
		values ('liveShareSessionCoinCost', $1)
		on conflict (key) do update set value = excluded.value, updated_at = now()
	`, strconv.Itoa(*body.LiveShareSessionCost)); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if err := a.insertActivityLogTx(r.Context(), tx, "backoffice", actor, "update_session_coin_cost", "system_settings", "sessionCoinCost", map[string]any{"liveMatchCost": *body.LiveMatchSessionCost, "liveShareCost": *body.LiveShareSessionCost, "tournamentFreeParticipants": *body.TournamentFreeParticipants, "tournamentCoinPerParticipant": *body.TournamentCoinPerParticipant}); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if err := tx.Commit(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "liveMatchSessionCost": *body.LiveMatchSessionCost, "liveShareSessionCost": *body.LiveShareSessionCost, "tournamentFreeParticipants": *body.TournamentFreeParticipants, "tournamentCoinPerParticipant": *body.TournamentCoinPerParticipant})
}

func (a *app) handleBackofficeCoinShop(w http.ResponseWriter, r *http.Request, actor string) {
	var body struct {
		Packages              []coinPackage         `json:"packages"`
		SubscriptionPackages  []subscriptionPackage `json:"subscriptionPackages"`
		PaymentQrImage        string                `json:"paymentQrImage"`
		PromptPayID           string                `json:"promptPayId"`
		PromptPayType         string                `json:"promptPayType"`
		PromptPayReceiverName string                `json:"promptPayReceiverName"`
		TelegramBotToken      string                `json:"telegramBotToken"`
		TelegramChatID        string                `json:"telegramChatId"`
		TelegramWebhookSecret string                `json:"telegramWebhookSecret"`
		SlipOKEnabled         bool                  `json:"slipOKEnabled"`
		SlipOKBranchID        string                `json:"slipOKBranchId"`
		SlipOKAPIKey          string                `json:"slipOKApiKey"`
		SlipOKMonthlyCap      int                   `json:"slipOKMonthlyCap"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	if len(body.Packages) > 12 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "too many packages"})
		return
	}
	if len(body.SubscriptionPackages) > 12 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "too many subscription packages"})
		return
	}
	if body.SlipOKMonthlyCap < 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Auto Slip monthly cap ต้องไม่น้อยกว่า 0"})
		return
	}
	currentSlipOK := a.slipOKSettings(r.Context())
	slipOKAPIKey := strings.TrimSpace(body.SlipOKAPIKey)
	if slipOKAPIKey == "" {
		slipOKAPIKey = currentSlipOK.APIKey
	}
	promptPayID := strings.TrimSpace(body.PromptPayID)
	promptPayType := strings.TrimSpace(body.PromptPayType)
	if promptPayType == "" {
		promptPayType = "mobile"
	}
	if promptPayID != "" {
		if _, _, err := normalizePromptPayTarget(promptPaySettings{ID: promptPayID, Type: promptPayType}); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "PromptPay setting ไม่ถูกต้อง"})
			return
		}
	}
	telegramWebhookSecret := strings.TrimSpace(body.TelegramWebhookSecret)
	if telegramWebhookSecret == "" {
		telegramWebhookSecret = a.ensureTelegramWebhookSecret(r.Context())
	}
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	defer tx.Rollback()
	if token := strings.TrimSpace(body.TelegramBotToken); token != "" {
		if err = reserveTelegramBot(r.Context(), tx, "", token); err != nil {
			writeJSON(w, 409, map[string]string{"error": err.Error()})
			return
		}
	}
	body.PaymentQrImage = strings.TrimSpace(body.PaymentQrImage)
	if !validManagedImage(body.PaymentQrImage) || externalizeImages(r.Context(), tx, "coin-shop", "coin_qr", &body.PaymentQrImage) != nil {
		writeJSON(w, 400, map[string]string{"error": "รูป QR ชำระเงินไม่ถูกต้อง"})
		return
	}
	if _, err = tx.ExecContext(r.Context(), `
		insert into system_settings (key, value)
		values ('coinPaymentQrImage', $1)
		on conflict (key) do update set value = excluded.value, updated_at = now()
	`, strings.TrimSpace(body.PaymentQrImage)); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	for key, value := range map[string]string{
		"promptPayId":           promptPayID,
		"promptPayType":         promptPayType,
		"promptPayReceiverName": strings.TrimSpace(body.PromptPayReceiverName),
		"telegramBotToken":      strings.TrimSpace(body.TelegramBotToken),
		"telegramChatId":        strings.TrimSpace(body.TelegramChatID),
		"telegramWebhookSecret": telegramWebhookSecret,
		"slipOKEnabled":         strconv.FormatBool(body.SlipOKEnabled),
		"slipOKBranchId":        normalizeSlipOKBranchID(body.SlipOKBranchID),
		"slipOKApiKey":          slipOKAPIKey,
		"slipOKMonthlyCap":      strconv.Itoa(body.SlipOKMonthlyCap),
	} {
		if _, err = tx.ExecContext(r.Context(), `
			insert into system_settings (key, value)
			values ($1, $2)
			on conflict (key) do update set value = excluded.value, updated_at = now()
		`, key, value); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
	}
	if _, err = tx.ExecContext(r.Context(), `update coin_packages set active = false, updated_at = now()`); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	for index, pkg := range body.Packages {
		pkg.ID = strings.TrimSpace(pkg.ID)
		pkg.Name = strings.TrimSpace(pkg.Name)
		pkg.BonusText = strings.TrimSpace(pkg.BonusText)
		if pkg.ID == "" {
			pkg.ID = "coin-package-" + randHex(6)
		}
		if pkg.Name == "" || pkg.PriceTHB <= 0 || pkg.Coins <= 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid coin package"})
			return
		}
		sortOrder := pkg.SortOrder
		if sortOrder == 0 {
			sortOrder = index + 1
		}
		if _, err = tx.ExecContext(r.Context(), `
			insert into coin_packages (id, name, price_thb, coins, bonus_text, active, sort_order)
			values ($1, $2, $3, $4, $5, $6, $7)
			on conflict (id) do update set
				name = excluded.name,
				price_thb = excluded.price_thb,
				coins = excluded.coins,
				bonus_text = excluded.bonus_text,
				active = excluded.active,
				sort_order = excluded.sort_order,
				updated_at = now()
		`, pkg.ID, pkg.Name, pkg.PriceTHB, pkg.Coins, pkg.BonusText, pkg.Active, sortOrder); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
	}
	if body.SubscriptionPackages != nil {
		if _, err = tx.ExecContext(r.Context(), `update subscription_packages set active = false, updated_at = now()`); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		for index, pkg := range body.SubscriptionPackages {
			pkg.ID = strings.TrimSpace(pkg.ID)
			pkg.Name = strings.TrimSpace(pkg.Name)
			pkg.BonusText = strings.TrimSpace(pkg.BonusText)
			if pkg.ID == "" {
				pkg.ID = "subscription-package-" + randHex(6)
			}
			if pkg.Name == "" || pkg.PriceTHB <= 0 || pkg.TotalSessions <= 0 || pkg.DurationDays <= 0 || pkg.DurationDays > 3660 {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid subscription package"})
				return
			}
			sortOrder := pkg.SortOrder
			if sortOrder == 0 {
				sortOrder = index + 1
			}
			if _, err = tx.ExecContext(r.Context(), `
				insert into subscription_packages (id, name, price_thb, total_sessions, duration_days, bonus_text, active, sort_order)
				values ($1, $2, $3, $4, $5, $6, $7, $8)
				on conflict (id) do update set
					name = excluded.name, price_thb = excluded.price_thb, total_sessions = excluded.total_sessions,
					duration_days = excluded.duration_days, bonus_text = excluded.bonus_text,
					active = excluded.active, sort_order = excluded.sort_order, updated_at = now()
			`, pkg.ID, pkg.Name, pkg.PriceTHB, pkg.TotalSessions, pkg.DurationDays, pkg.BonusText, pkg.Active, sortOrder); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
		}
	}
	if err = a.insertActivityLogTx(r.Context(), tx, "backoffice", actor, "update_coin_shop", "coin_shop", "coin_packages", map[string]any{"packageCount": len(body.Packages), "subscriptionPackageCount": len(body.SubscriptionPackages), "hasQr": strings.TrimSpace(body.PaymentQrImage) != "", "hasPromptPay": promptPayID != "", "promptPayType": promptPayType, "telegramNotifyEnabled": strings.TrimSpace(body.TelegramBotToken) != "" && strings.TrimSpace(body.TelegramChatID) != ""}); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if err = tx.Commit(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (a *app) handleBackofficeSlipOKQuota(w http.ResponseWriter, r *http.Request) {
	settings := a.slipOKSettings(r.Context())
	quota := a.fetchSlipOKQuota(r.Context(), settings)
	if !quota.Available {
		writeJSON(w, http.StatusBadGateway, quota)
		return
	}
	writeJSON(w, http.StatusOK, quota)
}

func (a *app) handleBackofficeSlipOKLogs(w http.ResponseWriter, r *http.Request) {
	page, pageSize, _ := paginationParams(r, 20, 100)
	adminID := strings.TrimSpace(r.URL.Query().Get("userId"))
	sourceSystem := strings.TrimSpace(r.URL.Query().Get("system"))
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	search := strings.TrimSpace(r.URL.Query().Get("search"))
	filter := `where ($1='' or admin_id=$1) and ($2='' or source_system=$2) and ($3='' or result_status=$3)
		and ($4='' or admin_email ilike '%%'||$4||'%%' or reference_id ilike '%%'||$4||'%%' or result_note ilike '%%'||$4||'%%'
			or response_payload ilike '%%'||$4||'%%' or trans_ref ilike '%%'||$4||'%%' or provider_code::text=$4 or http_status::text=$4)`
	var total int
	if err := a.db.QueryRowContext(r.Context(), `select count(*) from slipok_logs `+filter, adminID, sourceSystem, status, search).Scan(&total); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	rows, err := a.db.QueryContext(r.Context(), `select id,admin_id,admin_email,source_system,reference_id,request_method,request_url,expected_amount_thb,request_payload,
		http_status,provider_code,result_status,result_note,response_payload,trans_ref,detected_amount_thb,detected_paid_at,detected_receiver,duration_ms,
		to_char(created_at at time zone 'Asia/Bangkok','DD/MM/YYYY HH24:MI:SS') from slipok_logs `+filter+` order by created_at desc,id desc limit $5 offset $6`,
		adminID, sourceSystem, status, search, pageSize, (page-1)*pageSize)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id, duration int64
		var expectedAmount, httpStatus, providerCode int
		var rowAdminID, email, system, referenceID, method, requestURL, requestPayload, resultStatus, resultNote, responsePayload, transRef, detectedPaidAt, detectedReceiver, createdAt string
		var detectedAmount sql.NullInt64
		if err = rows.Scan(&id, &rowAdminID, &email, &system, &referenceID, &method, &requestURL, &expectedAmount, &requestPayload, &httpStatus, &providerCode, &resultStatus, &resultNote, &responsePayload, &transRef, &detectedAmount, &detectedPaidAt, &detectedReceiver, &duration, &createdAt); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		var detected any
		if detectedAmount.Valid {
			detected = detectedAmount.Int64
		}
		items = append(items, map[string]any{"id": id, "adminId": rowAdminID, "adminEmail": email, "sourceSystem": system, "referenceId": referenceID, "requestMethod": method, "requestUrl": requestURL, "expectedAmountThb": expectedAmount, "requestPayload": requestPayload, "httpStatus": httpStatus, "providerCode": providerCode, "resultStatus": resultStatus, "resultNote": resultNote, "responsePayload": responsePayload, "transRef": transRef, "detectedAmountThb": detected, "detectedPaidAt": detectedPaidAt, "detectedReceiver": detectedReceiver, "durationMs": duration, "createdAt": createdAt})
	}
	if err = rows.Err(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "pagination": paginationPayload(page, pageSize, total)})
}

func (a *app) handleBackofficeCoinAdjust(w http.ResponseWriter, r *http.Request, actor string) {
	var body struct {
		AdminID string `json:"adminId"`
		Delta   int    `json:"delta"`
		Note    string `json:"note"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	if strings.TrimSpace(body.AdminID) == "" || body.Delta == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid coin adjustment"})
		return
	}
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	defer tx.Rollback()
	var current int
	if err = tx.QueryRowContext(r.Context(), `select coins from admin_users where id = $1 for update`, body.AdminID).Scan(&current); err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "admin not found"})
		return
	}
	next := current + body.Delta
	if next < 0 {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "coin balance cannot be negative"})
		return
	}
	if _, err = tx.ExecContext(r.Context(), `update admin_users set coins = $2 where id = $1`, body.AdminID, next); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if _, err = tx.ExecContext(r.Context(), `
		insert into coin_ledger (admin_id, delta, balance, reason, note)
		values ($1, $2, $3, 'manual_adjustment', $4)
	`, body.AdminID, body.Delta, next, strings.TrimSpace(body.Note)); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if err = a.insertActivityLogTx(r.Context(), tx, "backoffice", actor, "manual_coin_adjustment", "admin_user", body.AdminID, map[string]any{"delta": body.Delta, "balance": next, "note": strings.TrimSpace(body.Note)}); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if err = tx.Commit(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "adminId": body.AdminID, "balance": next})
}

func (a *app) handleBackofficeCoinOrderReview(w http.ResponseWriter, r *http.Request, status string, actor string) {
	action := strings.TrimPrefix(r.URL.Path, "/api/backoffice/coin-orders/")
	action = strings.TrimSuffix(action, "/approve")
	action = strings.TrimSuffix(action, "/reject")
	orderID := strings.TrimSpace(action)
	var body struct {
		Note string `json:"note"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	if orderID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing order id"})
		return
	}
	if err := a.reviewCoinOrder(r.Context(), orderID, status, "backoffice", actor, strings.TrimSpace(body.Note)); errors.Is(err, errCoinOrderNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "order not found"})
		return
	} else if errors.Is(err, errCoinOrderReviewed) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "order reviewed already"})
		return
	} else if errors.Is(err, errSubscriptionPurchaseBlocked) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	} else if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (a *app) reviewCoinOrder(ctx context.Context, orderID, status, actorType, actorID, note string) error {
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var order coinPurchaseOrder
	if err = tx.QueryRowContext(ctx, `
		select id, admin_id, product_type, package_id, package_name, price_thb, coins,
			total_sessions, duration_days, coalesce(subscription_id, ''), status
		from coin_purchase_orders
		where id = $1
		for update
	`, orderID).Scan(&order.ID, &order.AdminID, &order.ProductType, &order.PackageID, &order.PackageName, &order.PriceTHB,
		&order.Coins, &order.TotalSessions, &order.DurationDays, &order.SubscriptionID, &order.Status); errors.Is(err, sql.ErrNoRows) {
		return errCoinOrderNotFound
	} else if err != nil {
		return err
	}
	if order.Status != "pending" {
		return errCoinOrderReviewed
	}
	note = strings.TrimSpace(note)
	if status == "approved" {
		if order.ProductType == "subscription" {
			if _, err = activateSubscriptionOrderTx(ctx, tx, &order, actorType+":"+actorID); err != nil {
				return err
			}
		} else {
			var current int
			if err = tx.QueryRowContext(ctx, `select coins from admin_users where id = $1 for update`, order.AdminID).Scan(&current); err != nil {
				return err
			}
			next := current + order.Coins
			if _, err = tx.ExecContext(ctx, `update admin_users set coins = $2 where id = $1`, order.AdminID, next); err != nil {
				return err
			}
			if _, err = tx.ExecContext(ctx, `
				insert into coin_ledger (admin_id, delta, balance, reason, note)
				values ($1, $2, $3, 'coin_purchase', $4)
			`, order.AdminID, order.Coins, next, "order "+order.ID); err != nil {
				return err
			}
		}
	}
	if _, err = tx.ExecContext(ctx, `
		update coin_purchase_orders
		set status = $2, note = $3, updated_at = now(), reviewed_at = now()
		where id = $1
	`, order.ID, status, note); err != nil {
		return err
	}
	actionName := "reject_coin_purchase"
	if status == "approved" {
		actionName = "approve_coin_purchase"
	}
	if err = a.insertActivityLogTx(ctx, tx, actorType, actorID, actionName, "coin_purchase_order", order.ID, map[string]any{
		"adminId": order.AdminID, "productType": order.ProductType, "priceThb": order.PriceTHB, "coins": order.Coins,
		"totalSessions": order.TotalSessions, "durationDays": order.DurationDays, "subscriptionId": order.SubscriptionID, "note": note,
	}); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	return nil
}

func (a *app) currentAdmin(ctx context.Context, r *http.Request) (adminUser, bool) {
	token, ok := readAdminCookie(r)
	if !ok {
		return adminUser{}, false
	}
	var user adminUser
	err := a.db.QueryRowContext(ctx, `
		select u.id, u.email, u.name, u.pos_admin_number, u.verified_at is not null, u.coins,
			to_char(u.created_at at time zone 'Asia/Bangkok', 'YYYY-MM-DD HH24:MI')
		from admin_sessions s
		join admin_users u on u.id = s.admin_id
		where (s.token_hash=$1 or (s.previous_token_hash=$1 and s.previous_valid_until>now()))
			and u.disabled_at is null and s.revoked_at is null and s.idle_expires_at>now() and s.absolute_expires_at>now()
	`, tokenDigest(token)).Scan(&user.ID, &user.Email, &user.Name, &user.POSAdminNumber, &user.Verified, &user.Coins, &user.CreatedAt)
	return user, err == nil
}

func (a *app) adminByEmail(ctx context.Context, email string) (adminUser, string, error) {
	var user adminUser
	var passwordHash string
	err := a.db.QueryRowContext(ctx, `
		select id, email, name, pos_admin_number, password_hash, verified_at is not null, coins,
			to_char(created_at at time zone 'Asia/Bangkok', 'YYYY-MM-DD HH24:MI')
		from admin_users
		where email = $1 and disabled_at is null
	`, email).Scan(&user.ID, &user.Email, &user.Name, &user.POSAdminNumber, &passwordHash, &user.Verified, &user.Coins, &user.CreatedAt)
	return user, passwordHash, err
}

func (a *app) adminSessions(ctx context.Context, adminID string) ([]adminSessionItem, error) {
	items, _, err := a.adminSessionsQuery(ctx, adminID, 0, 0, nil, nil)
	return items, err
}

func (a *app) adminSessionsRange(ctx context.Context, adminID string, start, end time.Time) ([]adminSessionItem, error) {
	items, _, err := a.adminSessionsQuery(ctx, adminID, 0, 0, &start, &end)
	return items, err
}

func (a *app) adminSessionsPage(ctx context.Context, adminID string, page, pageSize int) ([]adminSessionItem, int, error) {
	var total int
	if err := a.db.QueryRowContext(ctx, `select count(*) from sessions where admin_id = $1`, adminID).Scan(&total); err != nil {
		return []adminSessionItem{}, 0, err
	}
	items, _, err := a.adminSessionsQuery(ctx, adminID, pageSize, (page-1)*pageSize, nil, nil)
	return items, total, err
}

func (a *app) adminSessionsQuery(ctx context.Context, adminID string, limit, offset int, start, end *time.Time) ([]adminSessionItem, int, error) {
	items := []adminSessionItem{}
	filterSQL := ""
	paginationSQL := ""
	args := []any{adminID}
	if start != nil && end != nil {
		filterSQL = " and s.created_at >= $2 and s.created_at < $3"
		args = append(args, *start, *end)
	}
	if limit > 0 {
		limitIndex := len(args) + 1
		paginationSQL = fmt.Sprintf("limit $%d offset $%d", limitIndex, limitIndex+1)
		args = append(args, limit, offset)
	}
	rows, err := a.db.QueryContext(ctx, `
		select s.id, coalesce(s.name, s.id), coalesce(s.session_type, 'liveMatch'),
			coalesce(pstat.players,0),coalesce(pstat.paid_players,0),coalesce(pstat.unpaid_players,0),
            coalesce(mstat.matches,0),coalesce(mstat.queue_matches,0),coalesce(mstat.live_matches,0),coalesce(mstat.history_matches,0),
            case when coalesce(s.session_type,'liveMatch')='liveShare' then
                coalesce((select sum(h.quantity) from live_share_hours h where h.session_id=s.id and h.kind='shuttle'),0)
            else coalesce(mstat.shuttles,0) end as shuttles,
            0 as revenue,
			to_char(s.updated_at at time zone 'Asia/Bangkok', 'YYYY-MM-DD HH24:MI') as updated_at,
			s.usage_started_at is null as deletable,
			coalesce(sb.billing_method, ''), coalesce(sb.charged_coin_cost, 0), coalesce(sb.subscription_id, ''),
			case when sb.billing_method = 'coin' then sb.charged_coin_cost > 0
				when sb.billing_method = 'subscription' then sb.subscription_id is not null and exists (
					select 1 from admin_subscriptions sub
					where sub.id = sb.subscription_id and sub.admin_id = s.admin_id and sub.used_sessions > 0
				) else false end as refund_available
		from sessions s
		left join session_billing sb on sb.session_id = s.id
        left join lateral (select count(*) filter(where p.active) players,
            count(*) filter(where p.active and p.paid) paid_players,
            count(*) filter(where p.active and not p.paid) unpaid_players
            from players p where p.session_id=s.id) pstat on true
        left join lateral (select count(*) filter(where m.phase in ('live','history') and m.status<>'cancelled') matches,
            count(*) filter(where m.phase='queue') queue_matches,
            count(*) filter(where m.phase='live') live_matches,
            count(*) filter(where m.phase='history' and m.status<>'cancelled') history_matches,
            coalesce(sum(m.shuttles) filter(where m.status<>'cancelled'),0) shuttles
            from matches m where m.session_id=s.id) mstat on true
		where s.admin_id = $1`+filterSQL+`
		order by s.updated_at desc
		`+paginationSQL, args...)
	if err != nil {
		return items, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var item adminSessionItem
		var subscriptionID string
		if err := rows.Scan(&item.ID, &item.Name, &item.Type, &item.Players, &item.PaidPlayers, &item.UnpaidPlayers, &item.Matches, &item.QueueMatches, &item.LiveMatches, &item.HistoryMatches, &item.Shuttles, &item.Revenue, &item.UpdatedAt, &item.Deletable, &item.BillingMethod, &item.ChargedCoin, &subscriptionID, &item.RefundAvailable); err != nil {
			return items, 0, err
		}
		if !item.Deletable {
			item.DeleteBlocked = "Session เริ่มใช้งานแล้ว ไม่สามารถลบได้"
		}
		if item.RefundAvailable && item.BillingMethod == "coin" {
			item.RefundDescription = fmt.Sprintf("คืน %d Coin", item.ChargedCoin)
		} else if item.RefundAvailable && item.BillingMethod == "subscription" {
			item.RefundDescription = "คืน 1 สิทธิ์ Session"
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return items, 0, err
	}
	rows.Close()
	if err := a.matchSessionRevenues(ctx, adminID, items); err != nil {
		return items, 0, err
	}
	return items, len(items), nil
}

func (a *app) coinLedger(ctx context.Context, adminID string, limit int) ([]coinLedgerItem, error) {
	items := []coinLedgerItem{}
	where := ""
	args := []any{limit}
	if adminID != "" {
		where = "where l.admin_id = $2"
		args = append(args, adminID)
	}
	rows, err := a.db.QueryContext(ctx, fmt.Sprintf(`
		select l.id, l.admin_id, coalesce(u.email, ''), l.delta, l.balance, l.reason, l.note,
			to_char(l.created_at at time zone 'Asia/Bangkok', 'YYYY-MM-DD HH24:MI')
		from coin_ledger l
		left join admin_users u on u.id = l.admin_id
		%s
		order by l.id desc
		limit $1
	`, where), args...)
	if err != nil {
		return items, err
	}
	defer rows.Close()
	for rows.Next() {
		var item coinLedgerItem
		if err := rows.Scan(&item.ID, &item.AdminID, &item.AdminEmail, &item.Delta, &item.Balance, &item.Reason, &item.Note, &item.CreatedAt); err != nil {
			return items, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (a *app) coinLedgerPage(ctx context.Context, adminID string, page, pageSize int) ([]coinLedgerItem, int, error) {
	items := []coinLedgerItem{}
	where := ""
	filterArgs := []any{}
	if adminID != "" {
		where = "where l.admin_id = $1"
		filterArgs = append(filterArgs, adminID)
	}
	var total int
	if err := a.db.QueryRowContext(ctx, `select count(*) from coin_ledger l `+where, filterArgs...).Scan(&total); err != nil {
		return items, 0, err
	}
	args := append([]any{}, filterArgs...)
	limitPlaceholder := len(args) + 1
	offsetPlaceholder := len(args) + 2
	args = append(args, pageSize, (page-1)*pageSize)
	rows, err := a.db.QueryContext(ctx, fmt.Sprintf(`
		select l.id, l.admin_id, coalesce(u.email, ''), l.delta, l.balance, l.reason, l.note,
			to_char(l.created_at at time zone 'Asia/Bangkok', 'YYYY-MM-DD HH24:MI')
		from coin_ledger l
		left join admin_users u on u.id = l.admin_id
		%s
		order by l.id desc
		limit $%d offset $%d
	`, where, limitPlaceholder, offsetPlaceholder), args...)
	if err != nil {
		return items, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var item coinLedgerItem
		if err := rows.Scan(&item.ID, &item.AdminID, &item.AdminEmail, &item.Delta, &item.Balance, &item.Reason, &item.Note, &item.CreatedAt); err != nil {
			return items, 0, err
		}
		items = append(items, item)
	}
	return items, total, rows.Err()
}

func (a *app) coinPackages(ctx context.Context, activeOnly bool) ([]coinPackage, error) {
	items := []coinPackage{}
	where := ""
	if activeOnly {
		where = "where active"
	}
	rows, err := a.db.QueryContext(ctx, fmt.Sprintf(`
		select id, name, price_thb, coins, bonus_text, active, sort_order
		from coin_packages
		%s
		order by sort_order, price_thb, created_at
	`, where))
	if err != nil {
		return items, err
	}
	defer rows.Close()
	for rows.Next() {
		var item coinPackage
		if err := rows.Scan(&item.ID, &item.Name, &item.PriceTHB, &item.Coins, &item.BonusText, &item.Active, &item.SortOrder); err != nil {
			return items, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (a *app) subscriptionPackages(ctx context.Context, activeOnly bool) ([]subscriptionPackage, error) {
	items := []subscriptionPackage{}
	where := ""
	if activeOnly {
		where = "where active"
	}
	rows, err := a.db.QueryContext(ctx, fmt.Sprintf(`
		select id, name, price_thb, total_sessions, duration_days, bonus_text, active, sort_order
		from subscription_packages
		%s
		order by sort_order, price_thb, created_at
	`, where))
	if err != nil {
		return items, err
	}
	defer rows.Close()
	for rows.Next() {
		var item subscriptionPackage
		if err := rows.Scan(&item.ID, &item.Name, &item.PriceTHB, &item.TotalSessions, &item.DurationDays, &item.BonusText, &item.Active, &item.SortOrder); err != nil {
			return items, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (a *app) coinPurchaseOrders(ctx context.Context, adminID string, includeSlip bool, limit int) ([]coinPurchaseOrder, error) {
	items, _, err := a.coinPurchaseOrdersPage(ctx, adminID, includeSlip, 1, limit)
	return items, err
}

func (a *app) coinPurchaseOrdersPage(ctx context.Context, adminID string, includeSlip bool, page, pageSize int) ([]coinPurchaseOrder, int, error) {
	items := []coinPurchaseOrder{}
	where := ""
	filterArgs := []any{}
	if adminID != "" {
		where = "where o.admin_id = $1"
		filterArgs = append(filterArgs, adminID)
	}
	var total int
	if err := a.db.QueryRowContext(ctx, `
		select count(*)
		from coin_purchase_orders o
		`+where, filterArgs...).Scan(&total); err != nil {
		return items, 0, err
	}
	slipSelect := "''"
	if includeSlip {
		slipSelect = "o.slip_image"
	}
	args := append([]any{}, filterArgs...)
	limitPlaceholder := len(args) + 1
	offsetPlaceholder := len(args) + 2
	args = append(args, pageSize, (page-1)*pageSize)
	rows, err := a.db.QueryContext(ctx, fmt.Sprintf(`
		select o.id, o.admin_id, coalesce(u.email, ''), o.package_id, o.package_name, o.product_type,
			o.price_thb, o.coins, o.total_sessions, o.duration_days, coalesce(o.subscription_id, ''), %s,
			o.status, o.note, o.trans_ref, o.slip_qr_payload, o.detected_amount_thb,
			o.detected_paid_at, o.detected_receiver, o.verification_status, o.verification_note,
			o.verification_provider, o.provider_status, o.provider_error_code,
			coalesce(to_char(o.provider_checked_at at time zone 'Asia/Bangkok', 'YYYY-MM-DD HH24:MI'), ''),
			to_char(o.created_at at time zone 'Asia/Bangkok', 'YYYY-MM-DD HH24:MI'),
			coalesce(to_char(o.reviewed_at at time zone 'Asia/Bangkok', 'YYYY-MM-DD HH24:MI'), '')
		from coin_purchase_orders o
		left join admin_users u on u.id = o.admin_id
		%s
		order by o.created_at desc
		limit $%d offset $%d
	`, slipSelect, where, limitPlaceholder, offsetPlaceholder), args...)
	if err != nil {
		return items, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var item coinPurchaseOrder
		var detectedAmount sql.NullInt64
		if err := rows.Scan(&item.ID, &item.AdminID, &item.AdminEmail, &item.PackageID, &item.PackageName, &item.ProductType,
			&item.PriceTHB, &item.Coins, &item.TotalSessions, &item.DurationDays, &item.SubscriptionID, &item.SlipImage,
			&item.Status, &item.Note, &item.TransRef, &item.SlipQRPayload, &detectedAmount, &item.DetectedPaidAt,
			&item.DetectedReceiver, &item.VerificationStatus, &item.VerificationNote, &item.VerificationProvider,
			&item.ProviderStatus, &item.ProviderErrorCode, &item.ProviderCheckedAt, &item.CreatedAt, &item.ReviewedAt); err != nil {
			return items, 0, err
		}
		if detectedAmount.Valid {
			amount := int(detectedAmount.Int64)
			item.DetectedAmountTHB = &amount
		}
		items = append(items, item)
	}
	return items, total, rows.Err()
}

func (a *app) systemSetting(ctx context.Context, key string) (string, error) {
	var value string
	err := a.db.QueryRowContext(ctx, `select value from system_settings where key = $1`, key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return value, err
}

func (a *app) insertActivityLogTx(ctx context.Context, tx *sql.Tx, actorType, actorID, action, targetType, targetID string, details map[string]any) error {
	details = sanitizeActivityDetails(details)
	if requestID, ok := ctx.Value(requestIDContextKey).(string); ok && requestID != "" {
		details["requestId"] = requestID
	}
	if requestIP, ok := ctx.Value(requestIPContextKey).(string); ok && requestIP != "" {
		details["ip"] = requestIP
	}
	rawDetails, err := json.Marshal(details)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `
		insert into activity_logs (actor_type, actor_id, action, target_type, target_id, details)
		values ($1, $2, $3, $4, $5, $6)
	`, actorType, actorID, action, targetType, targetID, string(rawDetails))
	return err
}

func (a *app) insertActivityLog(ctx context.Context, actorType, actorID, action, targetType, targetID string, details map[string]any) {
	details = sanitizeActivityDetails(details)
	if requestID, ok := ctx.Value(requestIDContextKey).(string); ok && requestID != "" {
		details["requestId"] = requestID
	}
	if requestIP, ok := ctx.Value(requestIPContextKey).(string); ok && requestIP != "" {
		details["ip"] = requestIP
	}
	rawDetails, err := json.Marshal(details)
	if err != nil {
		log.Printf("activity log marshal failed action=%s request_id=%v error=%v", action, ctx.Value(requestIDContextKey), err)
		return
	}
	if _, err = a.db.ExecContext(ctx, `
		insert into activity_logs (actor_type, actor_id, action, target_type, target_id, details)
		values ($1, $2, $3, $4, $5, $6)
	`, actorType, actorID, action, targetType, targetID, string(rawDetails)); err != nil {
		log.Printf("activity log insert failed action=%s request_id=%v error=%v", action, ctx.Value(requestIDContextKey), err)
	}
}

func sanitizeActivityDetails(details map[string]any) map[string]any {
	result := map[string]any{}
	for key, value := range details {
		normalized := strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(key, "_", ""), "-", ""))
		switch normalized {
		case "password", "passwordhash", "pin", "pinhash", "token", "tokenhash", "secret", "promptpayid", "paymentqrimage", "logodata", "imagedata", "navbaricondata":
			result[key] = "[redacted]"
			continue
		}
		switch nested := value.(type) {
		case map[string]any:
			result[key] = sanitizeActivityDetails(nested)
		case []map[string]any:
			items := make([]map[string]any, len(nested))
			for index := range nested {
				items[index] = sanitizeActivityDetails(nested[index])
			}
			result[key] = items
		case []any:
			items := make([]any, len(nested))
			for index, item := range nested {
				if itemMap, ok := item.(map[string]any); ok {
					items[index] = sanitizeActivityDetails(itemMap)
				} else {
					items[index] = item
				}
			}
			result[key] = items
		default:
			result[key] = value
		}
	}
	return result
}

func (a *app) activityLogs(ctx context.Context, limit int) ([]activityLogItem, error) {
	items, _, err := a.activityLogsPage(ctx, 1, limit, "", "")
	return items, err
}

func (a *app) activityLogsPage(ctx context.Context, page, pageSize int, userID, sessionID string) ([]activityLogItem, int, error) {
	items := []activityLogItem{}
	conditions := []string{}
	args := []any{}
	if userID != "" {
		args = append(args, userID)
		placeholder := fmt.Sprintf("$%d", len(args))
		conditions = append(conditions, fmt.Sprintf("((actor_type = 'admin' and actor_id = %s) or (target_type = 'admin_user' and target_id = %s))", placeholder, placeholder))
	}
	if sessionID != "" {
		args = append(args, sessionID)
		placeholder := fmt.Sprintf("$%d", len(args))
		conditions = append(conditions, fmt.Sprintf("((target_type = 'session' and target_id = %s) or (details::jsonb ->> 'sessionId') = %s)", placeholder, placeholder))
	}
	where := ""
	if len(conditions) > 0 {
		where = "where " + strings.Join(conditions, " and ")
	}
	var total int
	if err := a.db.QueryRowContext(ctx, "select count(*) from activity_logs "+where, args...).Scan(&total); err != nil {
		return items, 0, err
	}
	limitPlaceholder := len(args) + 1
	offsetPlaceholder := len(args) + 2
	args = append(args, pageSize, (page-1)*pageSize)
	rows, err := a.db.QueryContext(ctx, fmt.Sprintf(`
		select id, actor_type, actor_id, action, target_type, target_id, details,
			to_char(created_at at time zone 'Asia/Bangkok', 'YYYY-MM-DD HH24:MI')
		from activity_logs
		%s
		order by id desc
		limit $%d offset $%d
	`, where, limitPlaceholder, offsetPlaceholder), args...)
	if err != nil {
		return items, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var item activityLogItem
		if err := rows.Scan(&item.ID, &item.ActorType, &item.ActorID, &item.Action, &item.TargetType, &item.TargetID, &item.Details, &item.CreatedAt); err != nil {
			return items, 0, err
		}
		items = append(items, item)
	}
	return items, total, rows.Err()
}

func (a *app) liveMatchCost(ctx context.Context) (int, bool, error) {
	return a.systemIntSetting(ctx, "liveMatchSessionCoinCost")
}

func (a *app) liveShareCost(ctx context.Context) (int, bool, error) {
	return a.systemIntSetting(ctx, "liveShareSessionCoinCost")
}

func (a *app) sessionCoinCost(ctx context.Context, sessionType string) (int, bool, error) {
	if normalizeSessionType(sessionType) == "liveShare" {
		return a.liveShareCost(ctx)
	}
	return a.liveMatchCost(ctx)
}

func (a *app) systemIntSetting(ctx context.Context, key string) (int, bool, error) {
	var raw string
	err := a.db.QueryRowContext(ctx, `select value from system_settings where key = $1`, key).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	cost, err := strconv.Atoi(raw)
	return cost, err == nil, err
}

func (a *app) sessionOwnedBy(ctx context.Context, sessionID, adminID string) (bool, error) {
	var owner sql.NullString
	err := a.db.QueryRowContext(ctx, `select admin_id from sessions where id = $1`, sessionID).Scan(&owner)
	if err != nil {
		return false, err
	}
	return owner.Valid && owner.String == adminID, nil
}

func (a *app) authenticateBackoffice(r *http.Request) (string, bool) {
	username, password, ok := r.BasicAuth()
	if !ok {
		return "", false
	}
	username = strings.TrimSpace(username)
	var passwordHash string
	var active bool
	err := a.db.QueryRowContext(r.Context(), `
		select password_hash, active
		from backoffice_users
		where username = $1
	`, username).Scan(&passwordHash, &active)
	if err != nil || !active || bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(password)) != nil {
		return "", false
	}
	return username, true
}

func (a *app) authenticateBackofficeSession(r *http.Request) (string, bool) {
	token, ok := readSessionCookie(r, backofficeSessionKind)
	if !ok {
		return "", false
	}
	var username string
	err := a.db.QueryRowContext(r.Context(), `
		select s.username
		from backoffice_sessions s
		join backoffice_users u on u.username=s.username
		where (s.token_hash=$1 or (s.previous_token_hash=$1 and s.previous_valid_until>now()))
			and s.revoked_at is null and s.idle_expires_at>now() and s.absolute_expires_at>now() and u.active
	`, tokenDigest(token)).Scan(&username)
	return username, err == nil
}

func (a *app) issueBackofficeSession(w http.ResponseWriter, r *http.Request, username string) error {
	token := randHex(24)
	if err := insertAuthSession(r.Context(), a.db, backofficeSessionKind, username, token); err != nil {
		return err
	}
	_, _ = a.db.ExecContext(r.Context(), `delete from backoffice_sessions where absolute_expires_at<=now()-interval '1 day' or revoked_at<=now()-interval '1 day'`)
	setSessionCookie(w, r, backofficeSessionKind, token)
	return nil
}

func (a *app) clearBackofficeSession(w http.ResponseWriter, r *http.Request) {
	if token, ok := readSessionCookie(r, backofficeSessionKind); ok {
		_, _ = a.db.ExecContext(r.Context(), `update backoffice_sessions set revoked_at=coalesce(revoked_at,now()) where token_hash=$1 or previous_token_hash=$1`, tokenDigest(token))
	}
	clearSessionCookies(w, r, backofficeSessionKind)
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func tokenDigest(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func nullableCost(cost int, ok bool) any {
	if !ok {
		return nil
	}
	return cost
}

func readAdminCookie(r *http.Request) (string, bool) {
	return readSessionCookie(r, adminSessionKind)
}

func setAdminCookie(w http.ResponseWriter, r *http.Request, token string) {
	setSessionCookie(w, r, adminSessionKind, token)
}

func clearAdminCookie(w http.ResponseWriter, r *http.Request) {
	clearSessionCookies(w, r, adminSessionKind)
}

func sendAppEmail(ctx context.Context, to, subject, textBody, htmlBody string) error {
	host := os.Getenv("SMTP_HOST")
	port := os.Getenv("SMTP_PORT")
	from := os.Getenv("SMTP_FROM")
	fromName := strings.TrimSpace(os.Getenv("SMTP_FROM_NAME"))
	username := os.Getenv("SMTP_USERNAME")
	password := os.Getenv("SMTP_PASSWORD")
	if host == "" || port == "" || from == "" {
		return errors.New("smtp is not configured")
	}
	addr := net.JoinHostPort(host, port)
	var auth smtp.Auth
	if username != "" || password != "" {
		auth = smtp.PlainAuth("", username, password, host)
	}
	boundary := "livematch-" + randHex(8)
	message := strings.Join([]string{
		"From: " + formatEmailFrom(fromName, from),
		"To: " + to,
		"Subject: " + mime.QEncoding.Encode("utf-8", subject),
		"MIME-Version: 1.0",
		"Content-Type: multipart/alternative; boundary=\"" + boundary + "\"",
		"",
		"--" + boundary,
		"Content-Type: text/plain; charset=UTF-8",
		"Content-Transfer-Encoding: 8bit",
		"",
		textBody,
		"",
		"--" + boundary,
		"Content-Type: text/html; charset=UTF-8",
		"Content-Transfer-Encoding: 8bit",
		"",
		htmlBody,
		"",
		"--" + boundary + "--",
	}, "\r\n")
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return sendSMTPMessage(ctx, addr, host, port == "465", auth, from, to, []byte(message))
}

func sendSMTPMessage(ctx context.Context, addr, host string, implicitTLS bool, auth smtp.Auth, from, to string, message []byte) error {
	dialer := &net.Dialer{}
	var conn net.Conn
	var err error
	if implicitTLS {
		conn, err = (&tls.Dialer{NetDialer: dialer, Config: &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}}).DialContext(ctx, "tcp", addr)
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return fmt.Errorf("SMTP connect: %w", err)
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	if deadline, ok := ctx.Deadline(); ok {
		if err = conn.SetDeadline(deadline); err != nil {
			return err
		}
	}
	client, err := smtp.NewClient(conn, host)
	if err != nil {
		return fmt.Errorf("SMTP greeting: %w", err)
	}
	if !implicitTLS {
		if ok, _ := client.Extension("STARTTLS"); ok {
			if err = client.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}); err != nil {
				return fmt.Errorf("SMTP STARTTLS: %w", err)
			}
		}
	}
	if auth != nil {
		if err = client.Auth(auth); err != nil {
			return fmt.Errorf("SMTP auth: %w", err)
		}
	}
	if err = client.Mail(from); err != nil {
		return fmt.Errorf("SMTP sender: %w", err)
	}
	if err = client.Rcpt(to); err != nil {
		return fmt.Errorf("SMTP recipient: %w", err)
	}
	writer, err := client.Data()
	if err != nil {
		return fmt.Errorf("SMTP data: %w", err)
	}
	if _, err = writer.Write(message); err != nil {
		return fmt.Errorf("SMTP write: %w", err)
	}
	// DATA's final 250 acknowledges delivery. A stalled QUIT must not undo registration.
	if err = writer.Close(); err != nil {
		return fmt.Errorf("SMTP delivery: %w", err)
	}
	return nil
}

func formatEmailFrom(name, address string) string {
	if strings.TrimSpace(name) == "" {
		return address
	}
	return mime.QEncoding.Encode("utf-8", name) + " <" + address + ">"
}

func prefersHTML(r *http.Request) bool {
	accept := r.Header.Get("Accept")
	return strings.Contains(accept, "text/html") && !strings.Contains(accept, "application/json")
}

func verifyEmailText(r *http.Request, token string) string {
	link := appBaseURL(r) + "/verify-email?token=" + token
	return "ยืนยันอีเมล LiveMatch\n\nกดลิงก์นี้เพื่อยืนยันอีเมล:\n" + link + "\n\nลิงก์นี้ใช้ได้ 24 ชั่วโมง"
}

func resetPasswordText(r *http.Request, token string) string {
	link := appBaseURL(r) + "/reset-password?token=" + token
	return "รีเซ็ตรหัสผ่าน LiveMatch\n\nกดลิงก์นี้เพื่อตั้งรหัสผ่านใหม่:\n" + link + "\n\nลิงก์นี้ใช้ได้ 2 ชั่วโมง"
}

func verifyEmailHTML(r *http.Request, token string) string {
	link := appBaseURL(r) + "/verify-email?token=" + token
	return emailHTML(
		"ยืนยันอีเมลของคุณ",
		"ยินดีต้อนรับสู่ LiveMatch",
		"กดปุ่มด้านล่างเพื่อยืนยันอีเมลและเปิดใช้งานบัญชี admin ของคุณ",
		"ยืนยันอีเมล",
		link,
		"ลิงก์นี้ใช้ได้ 24 ชั่วโมง หากคุณไม่ได้สมัคร LiveMatch สามารถละเว้นอีเมลนี้ได้",
	)
}

func resetPasswordHTML(r *http.Request, token string) string {
	link := appBaseURL(r) + "/reset-password?token=" + token
	return emailHTML(
		"ตั้งรหัสผ่านใหม่",
		"รีเซ็ตรหัสผ่าน LiveMatch",
		"เราได้รับคำขอรีเซ็ตรหัสผ่าน กดปุ่มด้านล่างเพื่อตั้งรหัสผ่านใหม่",
		"ตั้งรหัสผ่านใหม่",
		link,
		"ลิงก์นี้ใช้ได้ 2 ชั่วโมง หากคุณไม่ได้ขอรีเซ็ตรหัสผ่าน สามารถละเว้นอีเมลนี้ได้",
	)
}

func emailHTML(preheader, title, message, buttonText, link, footer string) string {
	return `<!doctype html>
<html>
  <head>
    <meta charset="UTF-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1.0" />
    <title>` + htmlEscape(title) + `</title>
  </head>
  <body style="margin:0;background:#f7f4ea;font-family:Arial,'Noto Sans Thai',sans-serif;color:#1c1917;">
    <div style="display:none;max-height:0;overflow:hidden;opacity:0;">` + htmlEscape(preheader) + `</div>
    <table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="background:#f7f4ea;padding:28px 12px;">
      <tr>
        <td align="center">
          <table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="max-width:560px;background:#fffdf7;border:1px solid #e7dfcf;border-radius:12px;overflow:hidden;">
            <tr>
              <td style="background:#138f79;padding:22px 24px;color:#ffffff;">
                <div style="font-size:14px;font-weight:700;letter-spacing:.08em;text-transform:uppercase;">LiveMatch</div>
                <div style="margin-top:6px;font-size:24px;font-weight:900;line-height:1.25;">` + htmlEscape(title) + `</div>
              </td>
            </tr>
            <tr>
              <td style="padding:26px 24px;">
                <p style="margin:0 0 18px;font-size:16px;line-height:1.7;color:#44403c;">` + htmlEscape(message) + `</p>
                <table role="presentation" cellpadding="0" cellspacing="0" style="margin:22px 0;">
                  <tr>
                    <td style="border-radius:8px;background:#138f79;">
                      <a href="` + htmlEscape(link) + `" style="display:inline-block;padding:13px 20px;color:#ffffff;text-decoration:none;font-size:16px;font-weight:800;border-radius:8px;">` + htmlEscape(buttonText) + `</a>
                    </td>
                  </tr>
                </table>
                <p style="margin:0 0 10px;font-size:13px;font-weight:700;color:#78716c;">ถ้าปุ่มกดไม่ได้ ให้เปิดลิงก์นี้:</p>
                <p style="margin:0;word-break:break-all;font-size:13px;line-height:1.6;color:#0f766e;">
                  <a href="` + htmlEscape(link) + `" style="color:#0f766e;">` + htmlEscape(link) + `</a>
                </p>
              </td>
            </tr>
            <tr>
              <td style="border-top:1px solid #eee6d7;padding:18px 24px;background:#fbfaf4;">
                <p style="margin:0;font-size:12px;line-height:1.6;color:#78716c;">` + htmlEscape(footer) + `</p>
              </td>
            </tr>
          </table>
        </td>
      </tr>
    </table>
  </body>
</html>`
}

func htmlEscape(value string) string {
	replacer := strings.NewReplacer(
		"&", "&amp;",
		"<", "&lt;",
		">", "&gt;",
		`"`, "&quot;",
		"'", "&#39;",
	)
	return replacer.Replace(value)
}

func appBaseURL(r *http.Request) string {
	if value := strings.TrimRight(os.Getenv("APP_BASE_URL"), "/"); value != "" {
		return value
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}
