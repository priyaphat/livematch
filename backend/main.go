package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"golang.org/x/crypto/bcrypt"
	"golang.org/x/sync/singleflight"
)

type app struct {
	db                    *sql.DB
	tts                   *ttsService
	monitoring            *apiMonitoring
	tournamentHub         *tournamentRealtimeHub
	publicTournamentReads singleflight.Group
	umpirePractice        umpirePracticeStore
	queueSignals          queueSignals
}

const defaultAnnouncementTemplate = "บุฟเฟ่ต์สนามที่ {court}\n{pause}\nคุณ{a} คุณ{b} คุณ{c} คุณ{d}"
const defaultShuttleBrandID = "default"
const defaultShuttleBrandName = "ลูกแบดทั่วไป"
const apiContractVersion = "2026-09-05"

var errSessionVersionConflict = errors.New("session version conflict")

type HealthResponse struct {
	Status          string    `json:"status"`
	Service         string    `json:"service"`
	ContractVersion string    `json:"contractVersion"`
	Timestamp       time.Time `json:"timestamp"`
}

type SessionRecord struct {
	ID            string       `json:"id"`
	Name          string       `json:"name"`
	AdminPasscode string       `json:"adminPasscode"`
	State         SessionState `json:"state"`
}

type SessionState struct {
	Version           int64             `json:"version"`
	Tab               string            `json:"tab"`
	Theme             string            `json:"theme"`
	Session           SessionInfo       `json:"session"`
	Settings          Settings          `json:"settings"`
	MemberTypes       []MemberType      `json:"memberTypes"`
	Players           []Player          `json:"players"`
	Couples           []Couple          `json:"couples"`
	ReturnedShuttles  []ReturnedShuttle `json:"returnedShuttles"`
	Pending           []Match           `json:"pending"`
	Queue             []Match           `json:"queue"`
	Live              []Match           `json:"live"`
	History           []Match           `json:"history"`
	LiveShare         LiveShareHours    `json:"liveShare"`
	QueueAnnouncement QueueAnnouncement `json:"queueAnnouncement"`
	NextIDs           NextIDs           `json:"nextIds"`
	UpdatedAt         time.Time         `json:"updatedAt"`
}

type QueueAnnouncement struct {
	Synced      bool   `json:"synced,omitempty"`
	Sequence    int64  `json:"sequence"`
	MatchID     int    `json:"matchId"`
	Court       string `json:"court"`
	AnnouncedAt string `json:"announcedAt,omitempty"`
}

type SessionInfo struct {
	ID                   string `json:"id"`
	Name                 string `json:"name"`
	Type                 string `json:"type"`
	AdminPasscode        string `json:"adminPasscode"`
	Unlocked             bool   `json:"unlocked"`
	CreatedAt            string `json:"createdAt"`
	ExpiresAt            string `json:"expiresAt"`
	Expired              bool   `json:"expired"`
	ReadOnly             bool   `json:"readOnly"`
	ReadOnlyReason       string `json:"readOnlyReason"`
	AllowMatchGuestEntry bool   `json:"allowMatchGuestEntry"`
}

type Settings struct {
	EntryFee                   int            `json:"entryFee"`
	ClubEntryFee               int            `json:"clubEntryFee"`
	MemberEntryFees            map[string]int `json:"memberEntryFees"`
	CourtFeePerHour            int            `json:"courtFeePerHour"`
	ShuttleFee                 int            `json:"shuttleFee"`
	ShuttleBrands              []ShuttleBrand `json:"shuttleBrands"`
	SessionFee                 int            `json:"sessionFee"`
	CourtCount                 int            `json:"courtCount"`
	CourtNames                 []string       `json:"courtNames"`
	Levels                     []string       `json:"levels"`
	AllowCrossLevel            bool           `json:"allowCrossLevel"`
	CrossLevelRange            int            `json:"crossLevelRange"`
	RandomPriority             string         `json:"randomPriority"`
	ShowPaymentOnShare         bool           `json:"showPaymentOnShare"`
	ShowTotalOnShare           bool           `json:"showTotalOnShare"`
	ShowWaitingOnQueueShare    bool           `json:"showWaitingOnQueueShare"`
	ShowWaitTimePlayers        bool           `json:"showWaitTimePlayers"`
	ShowWaitTimePairing        bool           `json:"showWaitTimePairing"`
	ShowWaitTimeQueue          bool           `json:"showWaitTimeQueue"`
	IdleWaitAlertEnabled       bool           `json:"idleWaitAlertEnabled"`
	MatchStartAnimationEnabled bool           `json:"matchStartAnimationEnabled"`
	ResetPlayersAfterFinish    bool           `json:"resetPlayersAfterFinish"`
	StartMatchWithShuttle      bool           `json:"startMatchWithShuttle"`
	AnnouncementTemplate       string         `json:"announcementTemplate"`
	AnnouncementBellKey        string         `json:"announcementBellKey,omitempty"`
	AnnouncementBellName       string         `json:"announcementBellName,omitempty"`
	AnnouncementBellMIME       string         `json:"announcementBellMime,omitempty"`
	DashboardAnnouncements     []string       `json:"dashboardAnnouncements,omitempty"`
}

type Player struct {
	ID                      int    `json:"id"`
	Name                    string `json:"name"`
	Games                   int    `json:"games"`
	Wins                    int    `json:"wins"`
	Draws                   int    `json:"draws"`
	Losses                  int    `json:"losses"`
	Shuttles                int    `json:"shuttles"`
	Paid                    bool   `json:"paid"`
	Active                  bool   `json:"active"`
	Level                   string `json:"level"`
	Coupon                  bool   `json:"coupon"`
	Libero                  bool   `json:"libero"`
	ClubMember              bool   `json:"clubMember"`
	MemberTypeID            string `json:"memberTypeId,omitempty"`
	MemberTypeName          string `json:"memberTypeName,omitempty"`
	MemberID                string `json:"memberId,omitempty"`
	Rank                    string `json:"rank,omitempty"`
	RankEnabled             bool   `json:"rankEnabled,omitempty"`
	AvatarURL               string `json:"avatarUrl,omitempty"`
	BillingAccountID        string `json:"billingAccountId,omitempty"`
	WaitStartedAt           string `json:"waitStartedAt"`
	SettledAmountSatang     int64  `json:"settledAmountSatang"`
	OutstandingAmountSatang int64  `json:"outstandingAmountSatang"`
	Withdrawn               bool   `json:"withdrawn,omitempty"`
	WithdrawnAt             string `json:"withdrawnAt,omitempty"`
	WithdrawnBy             string `json:"withdrawnBy,omitempty"`
	WithdrawalNote          string `json:"withdrawalNote,omitempty"`
}

type MemberType struct {
	ID         string `json:"id"`
	Code       string `json:"code,omitempty"`
	Name       string `json:"name"`
	System     bool   `json:"system"`
	Active     bool   `json:"active"`
	InUse      bool   `json:"inUse,omitempty"`
	HasHistory bool   `json:"hasHistory,omitempty"`
}

type PlayerPaymentItem struct {
	Key              string                `json:"key"`
	Label            string                `json:"label"`
	Description      string                `json:"description,omitempty"`
	Quantity         int                   `json:"quantity"`
	UnitAmount       int                   `json:"-"`
	Amount           int                   `json:"-"`
	UnitAmountTHB    float64               `json:"unitAmountThb"`
	AmountTHB        float64               `json:"amountThb"`
	UnitAmountSatang int64                 `json:"unitAmountSatang"`
	AmountSatang     int64                 `json:"amountSatang"`
	Details          []PlayerPaymentDetail `json:"details,omitempty"`
}

type PlayerPaymentDetail struct {
	Key              string  `json:"key"`
	Label            string  `json:"label"`
	Quantity         int     `json:"quantity"`
	UnitAmountTHB    float64 `json:"unitAmountThb"`
	UnitAmountSatang int64   `json:"unitAmountSatang"`
}

type PlayerMatchHistoryItem struct {
	MatchID   int    `json:"matchId"`
	Court     string `json:"court"`
	Level     string `json:"level"`
	Result    string `json:"result"`
	Team      string `json:"team"`
	Opponent  string `json:"opponent"`
	StartedAt string `json:"startedAt"`
	EndedAt   string `json:"endedAt"`
	Shuttles  int    `json:"shuttles"`
	Note      string `json:"note,omitempty"`
}

type PlayerPaymentSummary struct {
	PlayerID            int                      `json:"playerId"`
	PlayerName          string                   `json:"playerName"`
	SessionType         string                   `json:"sessionType"`
	Paid                bool                     `json:"paid"`
	Items               []PlayerPaymentItem      `json:"items"`
	MatchHistory        []PlayerMatchHistoryItem `json:"matchHistory,omitempty"`
	Total               int                      `json:"-"`
	TotalTHB            float64                  `json:"totalThb"`
	TotalSatang         int64                    `json:"totalSatang"`
	FullTotalTHB        float64                  `json:"fullTotalThb"`
	FullTotalSatang     int64                    `json:"fullTotalSatang"`
	SettledAmountTHB    float64                  `json:"settledAmountThb"`
	SettledAmountSatang int64                    `json:"settledAmountSatang"`
	Calculated          time.Time                `json:"calculatedAt"`
}

type ShuttleBrand struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Price        int    `json:"price"`
	PriceSatang  int64  `json:"priceSatang"`
	Active       bool   `json:"active"`
	POSProductID string `json:"posProductId,omitempty"`
}

type ShuttleStockAvailability struct {
	BrandID           string `json:"brandId"`
	Linked            bool   `json:"linked"`
	ProductID         string `json:"productId,omitempty"`
	ProductName       string `json:"productName,omitempty"`
	ProductSKU        string `json:"productSku,omitempty"`
	StockLocation     string `json:"stockLocation,omitempty"`
	AvailableQuantity int    `json:"availableQuantity"`
	Selectable        bool   `json:"selectable"`
	Code              string `json:"code,omitempty"`
}

type ShuttleSeqItem struct {
	BrandID         string `json:"brandId"`
	Number          int    `json:"number"`
	UnitPriceSatang int64  `json:"unitPriceSatang,omitempty"`
	PriceSource     string `json:"priceSource,omitempty"`
	POSProductID    string `json:"posProductId,omitempty"`
	ProductName     string `json:"productName,omitempty"`
	ProductSKU      string `json:"productSku,omitempty"`
}

type ReturnedShuttle struct {
	BrandID string `json:"brandId"`
	Number  int    `json:"number"`
}

type MatchScore struct {
	A int `json:"a"`
	B int `json:"b"`
}

type Couple struct {
	ID int `json:"id"`
	A  int `json:"a"`
	B  int `json:"b"`
}

type Match struct {
	ID                     int              `json:"id"`
	Court                  string           `json:"court"`
	Level                  string           `json:"level"`
	A1                     int              `json:"a1"`
	A2                     int              `json:"a2"`
	B1                     int              `json:"b1"`
	B2                     int              `json:"b2"`
	Shuttles               int              `json:"shuttles"`
	Winner                 string           `json:"winner"`
	Scores                 []MatchScore     `json:"scores"`
	ShuttleSeq             string           `json:"shuttleSequence"`
	ShuttleSeqItems        []ShuttleSeqItem `json:"shuttleSequenceItems"`
	ShuttleReturned        bool             `json:"shuttleReturned"`
	ReturnedShuttleBrandID string           `json:"returnedShuttleBrandId"`
	ReturnedShuttleNumber  int              `json:"returnedShuttleNumber"`
	Status                 string           `json:"status"`
	StartedAt              string           `json:"startedAt"`
	FinishedOn             string           `json:"finishedOn,omitempty"`
	EndedAt                string           `json:"endedAt"`
	Note                   string           `json:"note"`
	ShuttlePricingMode     string           `json:"shuttlePricingMode"`
	ShuttlePriceSnapshot   []ShuttleBrand   `json:"shuttlePriceSnapshot,omitempty"`
	LegacyShuttleFee       int              `json:"legacyShuttleFee,omitempty"`
	PairingPattern         string           `json:"pairingPattern"`
}

const (
	shuttlePricingLegacy         = "legacy_per_player"
	shuttlePricingSplit          = "split_per_match"
	pairingPatternPairPair       = "pair_pair"
	pairingPatternPairTwoSingles = "pair_two_singles"
	pairingPatternFourSingles    = "four_singles"
	pairingPatternOneOne         = "one_one"
	pairingPatternManualFour     = "manual_four"
	pairingPatternLegacyUnknown  = "legacy_unknown"
)

type LiveShareHours struct {
	CourtHours   map[string][]int `json:"courtHours"`
	PlayerHours  map[string][]int `json:"playerHours"`
	ShuttleHours map[string]int   `json:"shuttleHours"`
}

type NextIDs struct {
	Player  int `json:"player"`
	Couple  int `json:"couple"`
	Match   int `json:"match"`
	Pending int `json:"pending"`
}

var errPlayerNotFound = errors.New("player not found")

type requestContextKey string

const (
	requestIDContextKey requestContextKey = "request_id"
	requestIPContextKey requestContextKey = "request_ip"
)

func validateProductionConfig() error {
	if !strings.EqualFold(strings.TrimSpace(os.Getenv("APP_ENV")), "production") {
		return nil
	}
	missing := []string{}
	for _, key := range []string{"APP_ALLOWED_ORIGINS", "APP_ENCRYPTION_KEY", "GOOGLE_CLIENT_ID", "GOOGLE_CLIENT_SECRET", "TOURNAMENT_BASE_URL"} {
		if strings.TrimSpace(os.Getenv(key)) == "" {
			missing = append(missing, key)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("production configuration missing: %s", strings.Join(missing, ", "))
	}
	baseURL := strings.TrimRight(strings.TrimSpace(os.Getenv("APP_BASE_URL")), "/")
	if !strings.HasPrefix(strings.ToLower(baseURL), "https://") {
		return errors.New("APP_BASE_URL must use HTTPS when APP_ENV=production")
	}
	tournamentURL := strings.TrimRight(strings.TrimSpace(os.Getenv("TOURNAMENT_BASE_URL")), "/")
	if !strings.HasPrefix(strings.ToLower(tournamentURL), "https://") {
		return errors.New("TOURNAMENT_BASE_URL must use HTTPS when APP_ENV=production")
	}
	if len(configuredGoogleRedirectURLs()) == 0 {
		return errors.New("production configuration missing: GOOGLE_REDIRECT_URLS or GOOGLE_REDIRECT_URL")
	}
	if !strings.EqualFold(os.Getenv("COOKIE_SECURE"), "true") {
		return errors.New("COOKIE_SECURE must be true when APP_BASE_URL uses HTTPS")
	}
	if len(strings.TrimSpace(os.Getenv("APP_ENCRYPTION_KEY"))) < 32 {
		return errors.New("APP_ENCRYPTION_KEY must contain at least 32 characters")
	}
	password := strings.TrimSpace(os.Getenv("SUPERADMIN_PASSWORD"))
	if len(password) < 12 || strings.EqualFold(password, "change-this-password") || strings.EqualFold(password, "livematch") {
		return errors.New("set a strong SUPERADMIN_PASSWORD of at least 12 characters before deploying to production")
	}
	for _, redirect := range configuredGoogleRedirectURLs() {
		if !strings.HasPrefix(strings.ToLower(redirect), "https://") {
			return errors.New("all Google redirect URLs must use HTTPS in production")
		}
	}
	return nil
}

func main() {
	if err := validateProductionConfig(); err != nil {
		log.Fatal(err)
	}
	db, err := openDB()
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	a := &app{db: db, monitoring: newAPIMonitoring()}
	if len(os.Args) > 1 {
		var job func(context.Context, []string) error
		switch os.Args[1] {
		case "media-migrate":
			job = a.runMediaMigration
		case "media-cleanup":
			job = a.runMediaCleanup
		case "media-audit":
			job = a.runMediaAudit
		}
		if job != nil {
			// Mutating media jobs must use the same persistent roots as uploads.
			// Dry-run remains strictly read-only, including when diagnosing mounts.
			for _, arg := range os.Args[2:] {
				if arg == "--apply" || arg == "--apply=true" || arg == "--finalize" || arg == "--finalize=true" {
					if err := checkMediaStorage(); err != nil {
						log.Fatal(err)
					}
					break
				}
			}
			if err := job(context.Background(), os.Args[2:]); err != nil {
				log.Fatal(err)
			}
			return
		}
	}
	if err := a.migrate(context.Background()); err != nil {
		log.Fatal(err)
	}
	if err := a.migrateTournament(context.Background()); err != nil {
		log.Fatal(err)
	}
	if err := a.migrateMediaSchema(context.Background()); err != nil {
		log.Fatal(err)
	}
	a.tournamentHub = newTournamentRealtimeHub(db)
	go a.tournamentHub.run(context.Background())
	if err := checkMediaStorage(); err != nil {
		log.Fatal(err)
	}
	if err := a.backfillPOSMediaRecovery(context.Background()); err != nil {
		log.Printf("POS image recovery backfill: %v", err)
	}
	if len(os.Args) > 1 && os.Args[1] == "migrate-booking-slips" {
		migrated, failed, migrationErr := a.migrateBookingSlipFiles(context.Background())
		if migrationErr != nil {
			log.Fatal(migrationErr)
		}
		log.Printf("booking slip migration complete: migrated=%d failed=%d", migrated, failed)
		return
	}
	go a.runExpiredBookingHoldCleanup(context.Background())
	go a.runBookingSlipOKRetry(context.Background())
	go a.runRateLimitCleanup(context.Background())
	if os.Getenv("LIVEMATCH_SKIP_TELEGRAM_REFRESH") != "true" {
		go a.refreshAdminTelegramWebhooks(context.Background())
	}
	go a.runMemberJobs(context.Background())
	go a.runStockTelegram(context.Background())
	a.tts = newTTSService(db)

	mux := http.NewServeMux()
	mux.HandleFunc("/health", a.handleHealth)
	mux.HandleFunc("/api/auth/", a.handleAuthRoutes)
	mux.HandleFunc("/api/admin/", a.handleAdminSupervisorRoutes)
	mux.HandleFunc("/api/backoffice/", a.handleBackofficeRoutes)
	mux.HandleFunc("/api/support-issues", a.handleSupportIssues)
	mux.HandleFunc("/api/telegram/webhook/", a.handleTelegramWebhook)
	mux.HandleFunc("/api/booking-telegram/webhook/", a.handleBookingTelegramWebhook)
	mux.HandleFunc("/api/public-auth/", a.handlePublicAuth)
	mux.HandleFunc("/api/public-booking/", a.handlePublicBooking)
	mux.HandleFunc("/api/tournament/", a.handleTournamentRoutes)
	mux.HandleFunc("/api/public-tournament/", a.handlePublicTournamentRoutes)
	mux.HandleFunc("/api/profile/", a.handleProfile)
	mux.HandleFunc("/api/member-avatar/", a.serveMemberAvatar)
	mux.HandleFunc("/api/media/", a.serveManagedImage)
	mux.HandleFunc("/api/media/stage", a.stageManagedImage)
	mux.HandleFunc("/api/supervisor/summary", a.handleSupervisorSummary)
	mux.HandleFunc("/api/supervisor/session-detail", a.handleSupervisorSessionDetail)
	mux.HandleFunc("/api/sessions/unlock", a.handleUnlockByPasscode)
	mux.HandleFunc("/api/sessions", a.handleSessions)
	mux.HandleFunc("/api/sessions/", a.handleSessionRoutes)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	log.Printf("LiveMatch backend listening on :%s", port)
	if err := http.ListenAndServe(":"+port, a.withCORS(mux)); err != nil {
		log.Fatal(err)
	}
}

func openDB() (*sql.DB, error) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://livematch:livematch@localhost:5432/livematch?sslmode=disable"
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(8)
	db.SetMaxIdleConns(4)
	db.SetConnMaxLifetime(30 * time.Minute)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return db, db.PingContext(ctx)
}

func (a *app) migrate(ctx context.Context) error {
	_, err := a.db.ExecContext(ctx, `
		create table if not exists sessions (
			id text primary key,
			name text not null,
			session_type text not null default 'liveMatch',
			admin_passcode text not null,
			state jsonb not null,
			created_at timestamptz not null default now(),
			updated_at timestamptz not null default now()
		);
		alter table sessions add column if not exists name text;
		alter table sessions add column if not exists session_type text not null default 'liveMatch';
		alter table sessions add column if not exists admin_passcode text;
		alter table sessions add column if not exists state jsonb;
		alter table sessions add column if not exists admin_id text;
		alter table sessions add column if not exists created_at timestamptz not null default now();
		alter table sessions add column if not exists updated_at timestamptz not null default now();
		alter table sessions add column if not exists usage_started_at timestamptz;
		alter table sessions add column if not exists version bigint not null default 0;
		alter table sessions alter column name drop not null;
		alter table sessions alter column admin_passcode drop not null;
		alter table sessions alter column state drop not null;
		do $$
		begin
			if exists (
				select 1 from information_schema.columns
				where table_name = 'sessions' and column_name = 'venue_name'
			) then
				alter table sessions alter column venue_name drop not null;
			end if;
		end $$;
		create table if not exists session_settings (
			session_id text primary key references sessions(id) on delete cascade,
			entry_fee integer not null default 120,
			club_entry_fee integer not null default 120,
			member_entry_fees jsonb not null default '{}'::jsonb,
			court_fee_per_hour integer not null default 150,
			shuttle_fee integer not null default 85,
			shuttle_brands jsonb not null default '[]'::jsonb,
			session_fee integer not null default 0,
			court_count integer not null default 4,
			court_names jsonb not null default '["สนาม 1","สนาม 2","สนาม 3","สนาม 4"]'::jsonb,
			levels jsonb not null default '["light","middle","heavy"]'::jsonb,
			allow_cross_level boolean not null default true,
			cross_level_range integer not null default 1,
			random_priority text not null default 'level',
			show_payment_on_share boolean not null default true,
			show_total_on_share boolean not null default true,
			show_waiting_on_queue_share boolean not null default false,
			show_wait_time_players boolean not null default true,
			show_wait_time_pairing boolean not null default true,
			show_wait_time_queue boolean not null default true,
			idle_wait_alert_enabled boolean not null default true,
			match_start_animation_enabled boolean not null default true,
			reset_players_after_finish boolean not null default true,
			start_match_with_shuttle boolean not null default true,
			announcement_template text not null default 'บุฟเฟ่ต์สนามที่ {court}
{pause}
คุณ{a} คุณ{b} คุณ{c} คุณ{d}',
			announcement_bell_key text not null default '',
			announcement_bell_name text not null default '',
			announcement_bell_mime text not null default ''
		);
		alter table session_settings add column if not exists random_priority text not null default 'level';
		alter table session_settings add column if not exists club_entry_fee integer not null default 120;
		alter table session_settings add column if not exists member_entry_fees jsonb not null default '{}'::jsonb;
		alter table session_settings add column if not exists court_fee_per_hour integer not null default 150;
		alter table session_settings add column if not exists shuttle_brands jsonb not null default '[]'::jsonb;
		alter table session_settings add column if not exists show_payment_on_share boolean not null default true;
		alter table session_settings add column if not exists show_total_on_share boolean not null default true;
		alter table session_settings add column if not exists show_waiting_on_queue_share boolean not null default false;
		alter table session_settings add column if not exists show_wait_time_players boolean not null default true;
		alter table session_settings add column if not exists show_wait_time_pairing boolean not null default true;
		alter table session_settings add column if not exists show_wait_time_queue boolean not null default true;
		alter table session_settings add column if not exists idle_wait_alert_enabled boolean not null default true;
		alter table session_settings add column if not exists match_start_animation_enabled boolean not null default true;
		alter table session_settings add column if not exists reset_players_after_finish boolean not null default true;
		alter table session_settings add column if not exists start_match_with_shuttle boolean not null default true;
		alter table session_settings add column if not exists session_fee integer not null default 0;
		alter table session_settings add column if not exists announcement_template text not null default 'บุฟเฟ่ต์สนามที่ {court}
{pause}
คุณ{a} คุณ{b} คุณ{c} คุณ{d}';
		alter table session_settings add column if not exists announcement_bell_key text not null default '';
		alter table session_settings add column if not exists announcement_bell_name text not null default '';
		alter table session_settings add column if not exists announcement_bell_mime text not null default '';
		create table if not exists players (
			session_id text not null references sessions(id) on delete cascade,
			id integer not null,
			name text not null,
			games integer not null default 0,
			wins integer not null default 0,
			draws integer not null default 0,
			losses integer not null default 0,
			shuttles integer not null default 0,
			paid boolean not null default false,
			active boolean not null default true,
			level text not null default 'middle',
			coupon boolean not null default false,
			club_member boolean not null default false,
			primary key (session_id, id)
		);
		alter table players add column if not exists wins integer not null default 0;
		alter table players add column if not exists draws integer not null default 0;
		alter table players add column if not exists losses integer not null default 0;
		alter table players alter column coupon set default false;
		alter table players add column if not exists club_member boolean not null default false;
		alter table players add column if not exists libero boolean not null default false;
		alter table players add column if not exists member_id text;
		alter table players add column if not exists member_type_id text;
		alter table players add column if not exists wait_started_at timestamptz default now();
		alter table players add column if not exists settled_amount_satang bigint not null default 0;
		alter table players add column if not exists withdrawn_at timestamptz;
		alter table players add column if not exists withdrawn_by text not null default '';
		alter table players add column if not exists withdrawal_note text not null default '';
		create table if not exists couples (
			session_id text not null references sessions(id) on delete cascade,
			id integer not null,
			player_a integer not null,
			player_b integer not null,
			primary key (session_id, id)
		);
		create table if not exists matches (
			session_id text not null references sessions(id) on delete cascade,
			id integer not null,
			phase text not null check (phase in ('pending', 'queue', 'live', 'history')),
			court text not null default '-',
			level text not null,
			a1 integer not null,
			a2 integer not null,
			b1 integer not null,
			b2 integer not null,
			shuttles integer not null default 0,
			winner text not null default '',
			shuttle_sequence text not null default '',
			shuttle_sequence_items jsonb not null default '[]'::jsonb,
			shuttle_returned boolean not null default false,
			returned_shuttle_brand_id text not null default '',
			returned_shuttle_number integer not null default 0,
			status text not null default '',
			started_at text not null default '',
			ended_at text not null default '',
			note text not null default '',
			shuttle_pricing_mode text not null default 'legacy_per_player',
			shuttle_price_snapshot jsonb not null default '[]'::jsonb,
			legacy_shuttle_fee integer not null default 0,
			pairing_pattern text not null default 'legacy_unknown',
			primary key (session_id, id)
		);
		create table if not exists session_queue_announcements (
			session_id text primary key references sessions(id) on delete cascade,
			sequence bigint not null default 0,
			match_id integer not null,
			court text not null,
			announced_at timestamptz not null default now()
		);
		alter table session_queue_announcements add column if not exists synced boolean not null default false;
		create table if not exists session_queue_calls (
			session_id text not null references sessions(id) on delete cascade,
			sequence bigint not null,
			match_id integer not null,
			court text not null,
			slots jsonb not null,
			phase text not null default 'queued',
			changed_at timestamptz not null default now(),
			primary key(session_id,sequence)
		);
		alter table matches drop constraint if exists matches_phase_check;
		alter table matches add constraint matches_phase_check check (phase in ('pending', 'queue', 'live', 'history'));
		alter table matches add column if not exists winner text not null default '';
		alter table matches add column if not exists scores jsonb not null default '[]'::jsonb;
		alter table matches add column if not exists shuttle_sequence text not null default '';
		alter table matches add column if not exists shuttle_sequence_items jsonb not null default '[]'::jsonb;
		alter table matches add column if not exists shuttle_returned boolean not null default false;
		alter table matches add column if not exists returned_shuttle_brand_id text not null default '';
		alter table matches add column if not exists returned_shuttle_number integer not null default 0;
		alter table matches add column if not exists shuttle_pricing_mode text not null default 'legacy_per_player';
		alter table matches add column if not exists shuttle_price_snapshot jsonb not null default '[]'::jsonb;
		alter table matches add column if not exists legacy_shuttle_fee integer not null default 0;
		alter table matches add column if not exists pairing_pattern text not null default 'legacy_unknown';
		update matches set shuttle_price_snapshot='[]'::jsonb where jsonb_typeof(shuttle_price_snapshot) is distinct from 'array';
		update matches set shuttle_sequence_items='[]'::jsonb where jsonb_typeof(shuttle_sequence_items) is distinct from 'array';
		alter table matches drop constraint if exists matches_shuttle_pricing_mode_check;
		alter table matches add constraint matches_shuttle_pricing_mode_check check (shuttle_pricing_mode in ('legacy_per_player','split_per_match'));
		update matches set pairing_pattern='legacy_unknown' where pairing_pattern not in ('pair_pair','pair_two_singles','four_singles','one_one','manual_four','legacy_unknown');
		alter table matches drop constraint if exists matches_pairing_pattern_check;
		alter table matches add constraint matches_pairing_pattern_check check (pairing_pattern in ('pair_pair','pair_two_singles','four_singles','one_one','manual_four','legacy_unknown'));
		update matches m
		set shuttle_price_snapshot = case
		      when jsonb_array_length(s.shuttle_brands) = 0 then jsonb_build_array(jsonb_build_object('id', 'default', 'name', 'ลูกแบดทั่วไป', 'price', s.shuttle_fee, 'active', true))
		      else s.shuttle_brands
		    end,
		    legacy_shuttle_fee = s.shuttle_fee
		from session_settings s
		where m.session_id = s.session_id
		  and m.shuttle_pricing_mode = 'legacy_per_player'
		  and m.shuttle_price_snapshot = '[]'::jsonb;
		create table if not exists returned_shuttles (
			session_id text not null references sessions(id) on delete cascade,
			brand_id text not null default 'default',
			shuttle_number integer not null check (shuttle_number > 0),
			primary key (session_id, brand_id, shuttle_number)
		);
		alter table returned_shuttles add column if not exists brand_id text not null default 'default';
		alter table returned_shuttles drop constraint if exists returned_shuttles_pkey;
		alter table returned_shuttles add primary key (session_id, brand_id, shuttle_number);
		create table if not exists live_share_hours (
			session_id text not null references sessions(id) on delete cascade,
			kind text not null check (kind in ('court', 'player', 'shuttle')),
			target text not null,
			hour integer not null,
			quantity integer not null default 1,
			primary key (session_id, kind, target, hour)
		);
		create table if not exists tts_monthly_usage (
			period text primary key,
			characters bigint not null default 0 check (characters >= 0),
			updated_at timestamptz not null default now()
		);
		alter table live_share_hours add column if not exists quantity integer not null default 1;
		alter table live_share_hours drop constraint if exists live_share_hours_kind_check;
		alter table live_share_hours add constraint live_share_hours_kind_check check (kind in ('court', 'player', 'shuttle'));
		create index if not exists idx_players_session on players(session_id);
		create index if not exists idx_couples_session on couples(session_id);
		create index if not exists idx_matches_session_phase on matches(session_id, phase);
		create index if not exists idx_live_share_hours_session on live_share_hours(session_id);
		create table if not exists admin_users (
			id text primary key,
			email text not null unique,
			name text not null,
			password_hash text not null,
			verified_at timestamptz,
			coins integer not null default 0,
			created_at timestamptz not null default now(),
			updated_at timestamptz not null default now()
		);
		alter table admin_users add column if not exists allow_match_guest_entry boolean not null default true;
		alter table admin_users alter column allow_match_guest_entry set default true;
		create table if not exists app_migrations (
			migration_key text primary key,
			applied_at timestamptz not null default now()
		);
		with applied as (
			insert into app_migrations(migration_key)
			values ('match_guest_entry_default_true_v1')
			on conflict do nothing
			returning migration_key
		)
		update admin_users set allow_match_guest_entry=true
		where exists(select 1 from applied);
		alter table admin_users add column if not exists system_name text not null default '';
		alter table admin_users add column if not exists logo_data text not null default '';
        alter table admin_users add column if not exists disabled_at timestamptz;
        alter table admin_users add column if not exists profile_phone text not null default '';
        alter table admin_users add column if not exists profile_image text not null default '';
		create sequence if not exists pos_admin_number_seq start with 1001;
		alter table admin_users add column if not exists pos_admin_number bigint;
		alter table admin_users alter column pos_admin_number set default nextval('pos_admin_number_seq');
		update admin_users set pos_admin_number=nextval('pos_admin_number_seq') where pos_admin_number is null;
		alter table admin_users alter column pos_admin_number set not null;
		create unique index if not exists idx_admin_users_pos_admin_number on admin_users(pos_admin_number);
		create index if not exists idx_admin_users_created on admin_users(created_at desc,id);
		create index if not exists idx_admin_users_email_lower on admin_users(lower(email));
		select setval('pos_admin_number_seq',greatest(coalesce((select max(pos_admin_number) from admin_users),1000),1000),true);
		create table if not exists admin_default_settings (
			admin_id text primary key references admin_users(id) on delete cascade,
			settings jsonb not null,
			created_at timestamptz not null default now(),
			updated_at timestamptz not null default now()
		);
		create table if not exists backoffice_users (
			username text primary key,
			name text not null,
			password_hash text not null,
			active boolean not null default true,
			created_at timestamptz not null default now(),
			updated_at timestamptz not null default now()
		);
		create table if not exists admin_sessions (
			token_hash text primary key,
			admin_id text not null references admin_users(id) on delete cascade,
			created_at timestamptz not null default now(),
			expires_at timestamptz not null
		);
		create table if not exists backoffice_sessions (
			token_hash text primary key,
			username text not null references backoffice_users(username) on delete cascade,
			created_at timestamptz not null default now(),
			expires_at timestamptz not null
		);
		create table if not exists email_verification_tokens (
			token_hash text primary key,
			admin_id text not null references admin_users(id) on delete cascade,
			created_at timestamptz not null default now(),
			expires_at timestamptz not null,
			used_at timestamptz
		);
		create table if not exists password_reset_tokens (
			token_hash text primary key,
			admin_id text not null references admin_users(id) on delete cascade,
			created_at timestamptz not null default now(),
			expires_at timestamptz not null,
			used_at timestamptz
		);
		create table if not exists system_settings (
			key text primary key,
			value text not null,
			updated_at timestamptz not null default now()
		);
		create table if not exists coin_ledger (
			id bigserial primary key,
			admin_id text not null references admin_users(id) on delete cascade,
			delta integer not null,
			balance integer not null,
			reason text not null,
			note text not null default '',
			created_at timestamptz not null default now()
		);
		create table if not exists admin_discounts (
			admin_id text primary key references admin_users(id) on delete cascade,
			discount_percent integer not null default 0 check (discount_percent between 0 and 100),
			updated_by text not null default '',
			created_at timestamptz not null default now(),
			updated_at timestamptz not null default now()
		);
		create table if not exists admin_subscriptions (
			id text primary key,
			admin_id text not null references admin_users(id) on delete cascade,
			start_date date not null,
			end_date date not null,
			total_sessions integer not null check (total_sessions > 0),
			used_sessions integer not null default 0 check (used_sessions >= 0 and used_sessions <= total_sessions),
			paid_amount_thb integer not null default 0 check (paid_amount_thb >= 0),
			note text not null default '',
			created_by text not null default '',
			cancelled_at timestamptz,
			cancelled_by text not null default '',
			created_at timestamptz not null default now(),
			updated_at timestamptz not null default now(),
			check (end_date >= start_date)
		);
		create table if not exists session_billing (
			session_id text primary key references sessions(id) on delete cascade,
			admin_id text not null references admin_users(id) on delete cascade,
			session_type text not null,
			billing_method text not null check (billing_method in ('coin', 'subscription')),
			base_coin_cost integer not null default 0 check (base_coin_cost >= 0),
			discount_percent integer not null default 0 check (discount_percent between 0 and 100),
			charged_coin_cost integer not null default 0 check (charged_coin_cost >= 0),
			subscription_id text references admin_subscriptions(id) on delete set null,
			created_at timestamptz not null default now()
		);
		alter table session_billing add column if not exists create_request_id text not null default '';
		create unique index if not exists idx_session_billing_create_request on session_billing(admin_id, create_request_id) where create_request_id <> '';
		create table if not exists coin_packages (
			id text primary key,
			name text not null,
			price_thb integer not null,
			coins integer not null,
			bonus_text text not null default '',
			active boolean not null default true,
			sort_order integer not null default 0,
			created_at timestamptz not null default now(),
			updated_at timestamptz not null default now()
		);
		create table if not exists subscription_packages (
			id text primary key,
			name text not null,
			price_thb integer not null check (price_thb > 0),
			total_sessions integer not null check (total_sessions > 0),
			duration_days integer not null check (duration_days > 0),
			bonus_text text not null default '',
			active boolean not null default true,
			sort_order integer not null default 0,
			created_at timestamptz not null default now(),
			updated_at timestamptz not null default now()
		);
		create table if not exists coin_purchase_orders (
			id text primary key,
			admin_id text not null references admin_users(id) on delete cascade,
			package_id text not null,
			price_thb integer not null,
			coins integer not null,
			slip_image text not null,
			status text not null default 'pending',
			note text not null default '',
			created_at timestamptz not null default now(),
			updated_at timestamptz not null default now(),
			reviewed_at timestamptz
		);
		alter table coin_purchase_orders add column if not exists product_type text not null default 'coin';
		alter table coin_purchase_orders add column if not exists package_name text not null default '';
		alter table coin_purchase_orders add column if not exists total_sessions integer not null default 0;
		alter table coin_purchase_orders add column if not exists duration_days integer not null default 0;
		alter table coin_purchase_orders add column if not exists subscription_id text references admin_subscriptions(id) on delete set null;
		alter table coin_purchase_orders add column if not exists trans_ref text not null default '';
		alter table coin_purchase_orders add column if not exists slip_qr_payload text not null default '';
		alter table coin_purchase_orders add column if not exists detected_amount_thb integer;
		alter table coin_purchase_orders add column if not exists detected_paid_at text not null default '';
		alter table coin_purchase_orders add column if not exists detected_receiver text not null default '';
		alter table coin_purchase_orders add column if not exists verification_status text not null default 'manual_review';
		alter table coin_purchase_orders add column if not exists verification_note text not null default '';
		alter table coin_purchase_orders add column if not exists verification_provider text not null default 'local';
		alter table coin_purchase_orders add column if not exists provider_status text not null default 'not_checked';
		alter table coin_purchase_orders add column if not exists provider_error_code integer not null default 0;
		alter table coin_purchase_orders add column if not exists provider_checked_at timestamptz;
		alter table coin_purchase_orders drop constraint if exists coin_purchase_orders_status_check;
		alter table coin_purchase_orders add constraint coin_purchase_orders_status_check check (status in ('pending', 'approved', 'rejected'));
		alter table coin_purchase_orders drop constraint if exists coin_purchase_orders_verification_status_check;
		alter table coin_purchase_orders add constraint coin_purchase_orders_verification_status_check check (verification_status in ('passed', 'warning', 'manual_review', 'duplicate'));
		alter table coin_purchase_orders drop constraint if exists coin_purchase_orders_product_type_check;
		alter table coin_purchase_orders add constraint coin_purchase_orders_product_type_check check (product_type in ('coin', 'subscription'));
		create table if not exists activity_logs (
			id bigserial primary key,
			actor_type text not null,
			actor_id text not null,
			action text not null,
			target_type text not null default '',
			target_id text not null default '',
			details text not null default '{}',
			created_at timestamptz not null default now()
		);
		create table if not exists slipok_logs (
			id bigserial primary key,
			admin_id text not null default '',
			admin_email text not null default '',
			source_system text not null default '',
			reference_id text not null default '',
			request_method text not null default 'POST',
			request_url text not null default '',
			expected_amount_thb integer not null default 0,
			request_payload text not null default '{}',
			http_status integer not null default 0,
			provider_code integer not null default 0,
			result_status text not null default 'manual_review',
			result_note text not null default '',
			response_payload text not null default '',
			trans_ref text not null default '',
			detected_amount_thb integer,
			detected_paid_at text not null default '',
			detected_receiver text not null default '',
			duration_ms bigint not null default 0,
			created_at timestamptz not null default now()
		);
		create extension if not exists btree_gist;
		create table if not exists admin_features (
			admin_id text primary key references admin_users(id) on delete cascade,
			member_enabled boolean not null default false,
			booking_enabled boolean not null default false,
			pos_enabled boolean not null default false,
			tournament_enabled boolean not null default false,
			updated_by text not null default '',
			updated_at timestamptz not null default now()
		);
		alter table admin_features add column if not exists pos_enabled boolean not null default false;
		alter table admin_features add column if not exists tournament_enabled boolean not null default false;
		create table if not exists public_users (
			id text primary key,
			google_sub text not null unique,
			email text not null unique,
			google_name text not null default '',
			created_at timestamptz not null default now(),
			updated_at timestamptz not null default now()
		);
		create table if not exists public_user_sessions (
			token_hash text primary key,
			public_user_id text not null references public_users(id) on delete cascade,
			expires_at timestamptz not null,
			created_at timestamptz not null default now()
		);
		alter table admin_sessions add column if not exists session_id text not null default '';
		alter table admin_sessions add column if not exists previous_token_hash text not null default '';
		alter table admin_sessions add column if not exists previous_valid_until timestamptz;
		alter table admin_sessions add column if not exists last_seen_at timestamptz not null default now();
		alter table admin_sessions add column if not exists idle_expires_at timestamptz;
		alter table admin_sessions add column if not exists absolute_expires_at timestamptz;
		alter table admin_sessions add column if not exists rotate_after timestamptz;
		alter table admin_sessions add column if not exists revoked_at timestamptz;
		alter table admin_sessions add column if not exists reuse_detected_at timestamptz;
		alter table admin_sessions add column if not exists persistent boolean not null default true;
		update admin_sessions set session_id='auth-'||substr(md5(token_hash||created_at::text),1,24) where session_id='';
		update admin_sessions set idle_expires_at=least(expires_at,now()+interval '2 hours'),absolute_expires_at=least(expires_at,now()+interval '24 hours'),rotate_after=least(now()+interval '30 minutes',expires_at) where idle_expires_at is null or absolute_expires_at is null or rotate_after is null;
		create unique index if not exists idx_admin_sessions_session_id on admin_sessions(session_id);
		create unique index if not exists idx_admin_sessions_previous_token on admin_sessions(previous_token_hash) where previous_token_hash<>'';
		alter table backoffice_sessions add column if not exists session_id text not null default '';
		alter table backoffice_sessions add column if not exists previous_token_hash text not null default '';
		alter table backoffice_sessions add column if not exists previous_valid_until timestamptz;
		alter table backoffice_sessions add column if not exists last_seen_at timestamptz not null default now();
		alter table backoffice_sessions add column if not exists idle_expires_at timestamptz;
		alter table backoffice_sessions add column if not exists absolute_expires_at timestamptz;
		alter table backoffice_sessions add column if not exists rotate_after timestamptz;
		alter table backoffice_sessions add column if not exists revoked_at timestamptz;
		alter table backoffice_sessions add column if not exists reuse_detected_at timestamptz;
		alter table backoffice_sessions add column if not exists persistent boolean not null default true;
		update backoffice_sessions set session_id='auth-'||substr(md5(token_hash||created_at::text),1,24) where session_id='';
		update backoffice_sessions set idle_expires_at=least(expires_at,now()+interval '30 minutes'),absolute_expires_at=least(expires_at,now()+interval '12 hours'),rotate_after=least(now()+interval '30 minutes',expires_at) where idle_expires_at is null or absolute_expires_at is null or rotate_after is null;
		create unique index if not exists idx_backoffice_sessions_session_id on backoffice_sessions(session_id);
		create unique index if not exists idx_backoffice_sessions_previous_token on backoffice_sessions(previous_token_hash) where previous_token_hash<>'';
		alter table public_user_sessions add column if not exists session_id text not null default '';
		alter table public_user_sessions add column if not exists previous_token_hash text not null default '';
		alter table public_user_sessions add column if not exists persistent boolean not null default true;
		alter table public_user_sessions add column if not exists previous_valid_until timestamptz;
		alter table public_user_sessions add column if not exists last_seen_at timestamptz not null default now();
		alter table public_user_sessions add column if not exists idle_expires_at timestamptz;
		alter table public_user_sessions add column if not exists absolute_expires_at timestamptz;
		alter table public_user_sessions add column if not exists rotate_after timestamptz;
		alter table public_user_sessions add column if not exists revoked_at timestamptz;
		alter table public_user_sessions add column if not exists reuse_detected_at timestamptz;
		update public_user_sessions set session_id='auth-'||substr(md5(token_hash||created_at::text),1,24) where session_id='';
		update public_user_sessions set idle_expires_at=least(expires_at,now()+interval '3 days'),absolute_expires_at=least(expires_at,now()+interval '7 days'),rotate_after=least(now()+interval '30 minutes',expires_at) where idle_expires_at is null or absolute_expires_at is null or rotate_after is null;
		create unique index if not exists idx_public_sessions_session_id on public_user_sessions(session_id);
		create unique index if not exists idx_public_sessions_previous_token on public_user_sessions(previous_token_hash) where previous_token_hash<>'';
		create table if not exists oauth_login_states (
			state_hash text primary key,
			nonce text not null,
			admin_id text not null references admin_users(id) on delete cascade,
			return_path text not null default '',
			expires_at timestamptz not null,
			created_at timestamptz not null default now()
		);
		alter table oauth_login_states add column if not exists redirect_uri text not null default '';
		alter table oauth_login_states add column if not exists return_origin text not null default '';
		create table if not exists members (
			id text primary key,
			admin_id text not null references admin_users(id) on delete cascade,
			public_user_id text references public_users(id) on delete set null,
			name text not null,
			phone text not null,
			contact_email text not null default '',
			member_type text not null default 'general' check (member_type in ('general','club')),
			active boolean not null default true,
			profile_token_hash text not null unique,
			profile_token text not null default '',
			deleted_at timestamptz,
			created_at timestamptz not null default now(),
			updated_at timestamptz not null default now(),
			unique (admin_id, phone),
			unique (admin_id, public_user_id)
		);
		create table if not exists member_types (
			id text primary key,
			admin_id text not null references admin_users(id) on delete cascade,
			code text not null default '',
			name text not null,
			system boolean not null default false,
			active boolean not null default true,
			deleted_at timestamptz,
			created_at timestamptz not null default now(),
			updated_at timestamptz not null default now()
		);
		create unique index if not exists idx_member_types_admin_code on member_types(admin_id,code) where code<>'' and deleted_at is null;
		create unique index if not exists idx_member_types_admin_name on member_types(admin_id,lower(name)) where deleted_at is null;
		insert into member_types (id,admin_id,code,name,system,active)
		select 'member-type-'||md5(id||':general'),id,'general','สมาชิกทั่วไป',true,true from admin_users
		on conflict do nothing;
		insert into member_types (id,admin_id,code,name,system,active)
		select 'member-type-'||md5(id||':club'),id,'club','สมาชิกชมรม',true,true from admin_users
		on conflict do nothing;
		alter table members add column if not exists profile_token text not null default '';
		alter table members add column if not exists avatar_data bytea;
		alter table members add column if not exists avatar_mime text not null default '';
		alter table members add column if not exists avatar_version bigint not null default 0;
		alter table members add column if not exists member_type_id text;
		update members m set member_type_id=mt.id from member_types mt
		where m.member_type_id is null and mt.admin_id=m.admin_id and mt.code=case when m.member_type='club' then 'club' else 'general' end and mt.deleted_at is null;
		alter table members drop constraint if exists members_member_type_id_fkey;
		alter table members add constraint members_member_type_id_fkey foreign key (member_type_id) references member_types(id) on delete restrict;
		update players p set member_type_id=mt.id from sessions s,member_types mt
		where p.session_id=s.id and p.member_type_id is null and mt.admin_id=s.admin_id and mt.code=case when p.club_member then 'club' else 'general' end and mt.deleted_at is null;
		alter table players drop constraint if exists players_member_type_id_fkey;
		alter table players add constraint players_member_type_id_fkey foreign key (member_type_id) references member_types(id) on delete restrict;
		update session_settings ss set member_entry_fees=jsonb_build_object(
			(select mt.id from member_types mt join sessions s on s.admin_id=mt.admin_id where s.id=ss.session_id and mt.code='general' and mt.deleted_at is null limit 1),ss.entry_fee,
			(select mt.id from member_types mt join sessions s on s.admin_id=mt.admin_id where s.id=ss.session_id and mt.code='club' and mt.deleted_at is null limit 1),ss.club_entry_fee
		) where member_entry_fees='{}'::jsonb
		and exists(select 1 from sessions s join member_types mt on mt.admin_id=s.admin_id and mt.code='general' and mt.deleted_at is null where s.id=ss.session_id)
		and exists(select 1 from sessions s join member_types mt on mt.admin_id=s.admin_id and mt.code='club' and mt.deleted_at is null where s.id=ss.session_id);
		alter table members drop constraint if exists members_admin_id_phone_key;
		create unique index if not exists idx_members_admin_phone_active on members(admin_id, phone) where deleted_at is null;
		alter table players drop constraint if exists players_member_id_fkey;
		alter table players add constraint players_member_id_fkey foreign key (member_id) references members(id) on delete set null;
		create table if not exists player_payment_events (
			id bigserial primary key,
			session_id text not null references sessions(id) on delete cascade,
			player_id integer not null,
			member_id text references members(id) on delete set null,
			paid boolean not null,
			amount_thb integer not null default 0,
			amount_satang bigint not null default 0,
			payment_method text not null default 'cash',
			actor_id text not null default '',
			created_at timestamptz not null default now()
		);
		alter table player_payment_events add column if not exists amount_satang bigint not null default 0;
		alter table player_payment_events add column if not exists payment_method text not null default 'cash';
		alter table player_payment_events add column if not exists sales_snapshot jsonb not null default '{}'::jsonb;
		update player_payment_events set amount_satang = amount_thb::bigint * 100 where amount_satang = 0 and amount_thb <> 0;
		create table if not exists booking_settings (
			admin_id text primary key references admin_users(id) on delete cascade,
			public_token_hash text not null unique,
			public_token text not null default '',
			open_time time not null default '16:00',
			close_time time not null default '22:00',
			interval_minutes integer not null default 60 check (interval_minutes > 0 and interval_minutes % 10 = 0),
			allow_overnight boolean not null default false,
			use_same_price boolean not null default true,
			promptpay_type text not null default 'mobile',
			promptpay_id text not null default '',
			promptpay_receiver_name text not null default '',
			logo_data text not null default '',
			telegram_bot_token text not null default '',
			telegram_bot_fingerprint text not null default '',
			telegram_chat_id text not null default '',
			telegram_webhook_id text not null default '',
			telegram_secret_hash text not null default '',
			created_at timestamptz not null default now(),
			updated_at timestamptz not null default now()
		);
		alter table booking_settings add column if not exists public_token text not null default '';
		alter table booking_settings add column if not exists bank_account_number text not null default '';
		alter table booking_settings add column if not exists payment_qr_mode text not null default 'generated';
		alter table booking_settings add column if not exists payment_qr_image text not null default '';
		alter table booking_settings add column if not exists telegram_bot_fingerprint text not null default '';
		alter table booking_settings add column if not exists booking_paused boolean not null default false;
		alter table booking_settings add column if not exists booking_acceptance_enabled boolean not null default false;
		alter table booking_settings add column if not exists booking_acceptance_open_time time;
		alter table booking_settings add column if not exists booking_acceptance_close_time time;
		alter table booking_settings add column if not exists allow_past_booking boolean not null default false;
		alter table booking_settings add column if not exists single_slot_purchase_enabled boolean not null default false;
		alter table booking_settings add column if not exists popup_enabled boolean not null default false;
		alter table booking_settings add column if not exists show_booker_name boolean not null default true;
		alter table booking_settings add column if not exists popup_image text not null default '';
		alter table booking_settings add column if not exists popup_revision text not null default '';
		alter table booking_settings add column if not exists slipok_enabled boolean not null default false;
		alter table booking_settings add column if not exists slipok_branch_id text not null default '';
		alter table booking_settings add column if not exists slipok_api_key text not null default '';
		alter table booking_settings add column if not exists slipok_monthly_cap integer not null default 0;
		alter table booking_settings add column if not exists block_account_enabled boolean not null default true;
		alter table booking_settings add column if not exists block_ip_enabled boolean not null default false;
		alter table booking_settings alter column block_ip_enabled set default false;
		alter table booking_settings add column if not exists block_duration_minutes integer not null default 10;
		do $$
		begin
			if not exists (
				select 1 from information_schema.columns
				where table_schema=current_schema()
				  and table_name='booking_settings'
				  and column_name='slipok_limit_enabled'
			) then
				alter table booking_settings add column slipok_limit_enabled boolean not null default false;
				update booking_settings set slipok_limit_enabled=true where slipok_monthly_cap>0;
			end if;
		end $$;
		create unique index if not exists idx_booking_settings_telegram_bot on booking_settings(telegram_bot_fingerprint) where telegram_bot_fingerprint <> '';
		create table if not exists booking_courts (
			id text primary key,
			admin_id text not null references admin_users(id) on delete cascade,
			name text not null,
			price_per_interval integer not null default 100 check (price_per_interval >= 0),
			sort_order integer not null default 0,
			active boolean not null default true,
			deleted_at timestamptz,
			created_at timestamptz not null default now(),
			updated_at timestamptz not null default now()
		);
		alter table booking_courts add column if not exists separate_price_per_interval integer;
		alter table booking_courts add column if not exists slot_prices jsonb not null default '{}'::jsonb;
        create table if not exists bookings (
			id text primary key,
			admin_id text not null references admin_users(id) on delete cascade,
			court_id text not null references booking_courts(id),
			member_id text references members(id) on delete set null,
			booked_by text not null default 'member' check (booked_by in ('member','admin')),
			booker_name text not null default '',
			start_at timestamptz not null,
			end_at timestamptz not null,
			interval_minutes integer not null,
			unit_price_thb integer not null,
			total_price_thb integer not null,
			status text not null check (status in ('hold','pending_review','confirmed','rejected','cancelled','expired')),
			payment_status text not null default 'unpaid' check (payment_status in ('unpaid','pending','paid','rejected')),
			hold_expires_at timestamptz,
			note text not null default '',
			created_at timestamptz not null default now(),
			updated_at timestamptz not null default now(),
			check (end_at > start_at)
		);
		alter table bookings add column if not exists booking_batch_id text;
		alter table bookings add column if not exists slot_price_snapshot jsonb;
		alter table bookings add column if not exists decision_source text not null default '';
		alter table bookings add column if not exists decision_at timestamptz;
		alter table bookings add column if not exists decision_by text not null default '';
		create index if not exists idx_bookings_batch on bookings(admin_id, booking_batch_id) where booking_batch_id is not null;
		create table if not exists booking_occupancies (
			id bigserial primary key,
			admin_id text not null references admin_users(id) on delete cascade,
			court_id text not null references booking_courts(id),
			booking_id text references bookings(id) on delete cascade,
			kind text not null check (kind in ('booking','closure')),
			occupied_range tstzrange not null,
			active boolean not null default true,
			note text not null default '',
			created_at timestamptz not null default now()
		);
		alter table booking_occupancies drop constraint if exists booking_occupancies_no_overlap;
		alter table booking_occupancies add constraint booking_occupancies_no_overlap exclude using gist (court_id with =, occupied_range with &&) where (active);
		create table if not exists booking_payments (
			id text primary key,
			booking_id text not null references bookings(id) on delete cascade,
			member_id text references members(id) on delete set null,
			amount_thb integer not null,
			slip_data text not null default '',
			status text not null check (status in ('pending','approved','rejected','manual_paid')),
			note text not null default '',
			reviewed_by text not null default '',
			created_at timestamptz not null default now(),
			reviewed_at timestamptz
		);
		alter table booking_payments add column if not exists admin_id text references admin_users(id) on delete cascade;
		update booking_payments p set admin_id=b.admin_id from bookings b where p.booking_id=b.id and p.admin_id is null;
		alter table booking_payments add column if not exists trans_ref text not null default '';
		alter table booking_payments add column if not exists slip_qr_payload text not null default '';
		alter table booking_payments add column if not exists detected_amount_thb integer;
		alter table booking_payments add column if not exists detected_paid_at text not null default '';
		alter table booking_payments add column if not exists detected_receiver text not null default '';
		alter table booking_payments add column if not exists verification_provider text not null default 'manual';
		alter table booking_payments add column if not exists verification_status text not null default 'manual_review';
		alter table booking_payments add column if not exists verification_note text not null default '';
		alter table booking_payments add column if not exists provider_error_code integer not null default 0;
		alter table booking_payments add column if not exists checked_at timestamptz;
		alter table booking_payments add column if not exists provider_retry_at timestamptz;
		alter table booking_payments add column if not exists provider_retry_count integer not null default 0;
		alter table booking_payments add column if not exists provider_retry_claimed_at timestamptz;
		create index if not exists idx_booking_payments_provider_retry on booking_payments(provider_retry_at,id) where status='pending' and verification_status='pending_retry';
		update bookings b set decision_source='auto_slip',decision_at=coalesce(p.checked_at,p.created_at),decision_by='Auto Slip'
		from booking_payments p where p.booking_id=b.id and b.decision_source='' and p.verification_provider='slipok' and p.status in ('approved','rejected');
		update bookings b set decision_source=case when p.reviewed_by ~ '^[0-9]+$' then 'telegram' else 'web' end,decision_at=p.reviewed_at,decision_by=p.reviewed_by
		from booking_payments p where p.booking_id=b.id and b.decision_source='' and p.reviewed_at is not null;
		update bookings set decision_source='web',decision_at=created_at,decision_by='Admin' where decision_source='' and booked_by='admin' and status='confirmed';
		alter table booking_payments add column if not exists slip_file_key text not null default '';
		alter table booking_payments add column if not exists slip_mime_type text not null default '';
		alter table booking_payments add column if not exists slip_size_bytes bigint not null default 0;
		alter table booking_payments add column if not exists slip_sha256 text not null default '';
		create table if not exists member_booking_refunds (
			id text primary key,
			admin_id text not null references admin_users(id) on delete cascade,
			booking_group_id text not null,
			member_id text not null references members(id) on delete restrict,
			amount_satang bigint not null check (amount_satang>0),
			refunded_at timestamptz not null,
			note text not null default '',
			created_at timestamptz not null default now()
		);
		create index if not exists idx_member_booking_refunds on member_booking_refunds(admin_id,refunded_at);
		create table if not exists booking_slip_refs (
			admin_id text not null references admin_users(id) on delete cascade,
			trans_ref text not null,
			payment_id text not null references booking_payments(id) on delete cascade,
			member_id text references members(id) on delete set null,
			created_at timestamptz not null default now(),
			primary key (admin_id,trans_ref)
		);
		create table if not exists booking_security_incidents (
			id bigserial primary key,
			admin_id text not null references admin_users(id) on delete cascade,
			public_user_id text references public_users(id) on delete set null,
			member_id text references members(id) on delete set null,
			booking_id text references bookings(id) on delete set null,
			payment_id text references booking_payments(id) on delete set null,
			incident_type text not null check (incident_type in ('duplicate','verification_failed')),
			trans_ref text not null default '',
			reason text not null default '',
			duplicate_payment_id text references booking_payments(id) on delete set null,
			created_at timestamptz not null default now()
		);
		create index if not exists idx_booking_incidents_admin on booking_security_incidents(admin_id,created_at desc);
		create table if not exists booking_blocks (
			id bigserial primary key,
			admin_id text not null references admin_users(id) on delete cascade,
			incident_id bigint references booking_security_incidents(id) on delete set null,
			public_user_id text references public_users(id) on delete cascade,
			target_type text not null check (target_type in ('account','ip')),
			ip_hash text not null default '',
			ip_encrypted text not null default '',
			ip_masked text not null default '',
			reason text not null default '',
			created_by text not null default 'system',
			starts_at timestamptz not null default now(),
			expires_at timestamptz not null,
			revoked_at timestamptz,
			created_at timestamptz not null default now(),
			updated_at timestamptz not null default now(),
			check ((target_type='account' and public_user_id is not null) or (target_type='ip' and ip_hash<>''))
		);
		create index if not exists idx_booking_blocks_account on booking_blocks(admin_id,public_user_id,expires_at) where revoked_at is null and target_type='account';
		create index if not exists idx_booking_blocks_ip on booking_blocks(admin_id,ip_hash,expires_at) where revoked_at is null and target_type='ip';
		with applied as (
			insert into app_migrations(migration_key)
			values ('booking_automatic_ip_block_account_only_v1')
			on conflict do nothing
			returning migration_key
		), disabled as (
			update booking_settings set block_ip_enabled=false,updated_at=now()
			where exists(select 1 from applied)
			returning admin_id
		)
		update booking_blocks set revoked_at=coalesce(revoked_at,now()),updated_at=now()
		where target_type='ip' and revoked_at is null and exists(select 1 from applied);
		alter table booking_security_incidents add column if not exists client_ip_hash text not null default '';
		alter table booking_security_incidents add column if not exists client_ip_encrypted text not null default '';
		alter table booking_security_incidents add column if not exists client_ip_masked text not null default '';
		create index if not exists idx_members_admin on members(admin_id, active, created_at desc);
		create index if not exists idx_booking_courts_admin on booking_courts(admin_id, active, sort_order);
		create index if not exists idx_bookings_admin_time on bookings(admin_id, start_at, end_at);
		create index if not exists idx_bookings_admin_status_created on bookings(admin_id,status,created_at desc,id);
		create index if not exists idx_bookings_member_outstanding on bookings(admin_id,member_id,created_at desc)
			where member_id is not null and (status in ('hold','pending_review') or (status='confirmed' and payment_status<>'paid'));
		create index if not exists idx_matches_session_phase_id on matches(session_id,phase,id desc);
		create index if not exists idx_players_session_active_id on players(session_id,active,id);
		create index if not exists idx_payment_events_session_created on player_payment_events(session_id,created_at desc,id desc);
		create index if not exists idx_booking_payments_booking on booking_payments(booking_id, created_at desc);
		create index if not exists idx_player_payment_member on player_payment_events(member_id, created_at desc);
		create table if not exists billing_accounts (
			id text primary key,
			admin_id text not null references admin_users(id) on delete cascade,
			kind text not null check (kind in ('member','guest')),
			member_id text references members(id) on delete set null,
			display_name text not null,
			phone text not null default '',
			active boolean not null default true,
			created_at timestamptz not null default now(),
			updated_at timestamptz not null default now()
		);
		create unique index if not exists idx_billing_accounts_member on billing_accounts(admin_id, member_id) where member_id is not null;
		create index if not exists idx_billing_accounts_admin on billing_accounts(admin_id, active, display_name);
		alter table players add column if not exists billing_account_id text references billing_accounts(id) on delete set null;
		create index if not exists idx_players_billing_account on players(billing_account_id) where billing_account_id is not null;
        create index if not exists idx_players_open_member on players(member_id,session_id) where active and not paid and member_id is not null;
        create index if not exists idx_players_open_account on players(billing_account_id,session_id) where active and not paid and billing_account_id is not null;
		create table if not exists pos_settings (
			admin_id text primary key references admin_users(id) on delete cascade,
			promptpay_type text not null default 'mobile',
			promptpay_id text not null default '',
			promptpay_receiver_name text not null default '',
			receipt_header text not null default '',
			receipt_footer text not null default '',
			logo_data text not null default '',
			default_low_stock integer not null default 5 check (default_low_stock >= 0),
			created_at timestamptz not null default now(),
			updated_at timestamptz not null default now()
		);
		alter table pos_settings add column if not exists theme text not null default 'light';
		alter table pos_settings add column if not exists language text not null default 'th';
		alter table pos_settings add column if not exists tax_rate_percent integer not null default 0;
		alter table pos_settings add column if not exists prices_include_tax boolean not null default true;
		alter table pos_settings add column if not exists inherit_booking_promptpay boolean not null default true;
		alter table pos_settings add column if not exists payment_qr_image text not null default '';
		alter table pos_settings add column if not exists store_tax_id text not null default '';
		alter table pos_settings add column if not exists store_phone text not null default '';
		alter table pos_settings add column if not exists store_email text not null default '';
		alter table pos_settings add column if not exists store_address text not null default '';
		alter table pos_settings add column if not exists navbar_title text not null default '';
		alter table pos_settings add column if not exists navbar_icon_data text not null default '';
		alter table pos_settings add column if not exists customer_display_title text not null default 'พร้อมเสิร์ฟความอร่อย';
		alter table pos_settings add column if not exists customer_display_highlight text not null default 'เครื่องดื่ม & เบเกอรี่สดใหม่';
		alter table pos_settings add column if not exists customer_display_subtitle text not null default E'เชิญสั่งรายการเครื่องดื่ม กาแฟสด และเบเกอรี่ได้ที่เคาน์เตอร์\nหน้าจอจะแสดงรายการสินค้าและยอดเงินชำระแบบเรียลไทม์';
		alter table pos_settings add column if not exists customer_display_card_text text not null default 'คัดสรรวัตถุดิบคุณภาพเพื่อรสชาติที่ดีที่สุด';
		alter table pos_settings add column if not exists customer_display_cta_text text not null default 'สั่งรายการได้ที่พนักงานแคชเชียร์';
		alter table pos_settings add column if not exists secondary_stock_enabled boolean not null default false;
		alter table pos_settings add column if not exists primary_stock_name text not null default 'สต็อกหลัก';
		alter table pos_settings add column if not exists secondary_stock_name text not null default 'สต็อกที่ 2';
		alter table pos_settings add column if not exists sale_stock_location text not null default 'primary';
		do $$ begin alter table pos_settings add constraint pos_settings_sale_stock_location_check check (sale_stock_location in ('primary','secondary')); exception when duplicate_object then null; end $$;
		create table if not exists pos_staff (
			id text primary key,
			admin_id text not null references admin_users(id) on delete cascade,
			staff_number text not null unique,
			name text not null,
			email text not null default '',
			role text not null check (role in ('manager','cashier')),
			pin_hash text not null,
			active boolean not null default true,
			created_at timestamptz not null default now(),
			updated_at timestamptz not null default now()
		);
		create index if not exists idx_pos_staff_admin on pos_staff(admin_id,active,created_at);
		drop index if exists idx_pos_staff_admin_email;
		create unique index if not exists idx_pos_staff_email on pos_staff(lower(email)) where email<>'';
		alter table pos_staff add column if not exists last_login_at timestamptz;
		alter table pos_staff add column if not exists failed_login_count integer not null default 0;
		alter table pos_staff add column if not exists last_failed_login_at timestamptz;
		create table if not exists pos_role_permissions (
			admin_id text not null references admin_users(id) on delete cascade,
			role text not null check (role in ('manager','cashier')),
			permissions jsonb not null default '{}',
			updated_by text not null default '',
			updated_at timestamptz not null default now(),
			primary key (admin_id,role)
		);
		create table if not exists pos_staff_sessions (
			session_id text not null unique,
			token_hash text primary key,
			staff_id text not null references pos_staff(id) on delete cascade,
			previous_token_hash text not null default '',
			previous_valid_until timestamptz,
			last_seen_at timestamptz not null default now(),
			idle_expires_at timestamptz not null,
			absolute_expires_at timestamptz not null,
			rotate_after timestamptz not null,
			expires_at timestamptz not null,
			revoked_at timestamptz,
			reuse_detected_at timestamptz,
			persistent boolean not null default true,
			created_at timestamptz not null default now()
		);
		create unique index if not exists idx_pos_staff_sessions_previous_token on pos_staff_sessions(previous_token_hash) where previous_token_hash<>'';
		create table if not exists pos_categories (
			id text primary key,
			admin_id text not null references admin_users(id) on delete cascade,
			name text not null,
			created_at timestamptz not null default now()
		);
		alter table pos_categories add column if not exists active boolean not null default true;
		alter table pos_categories add column if not exists icon text not null default 'Package';
		alter table pos_categories add column if not exists color text not null default '#EF4444';
		create unique index if not exists idx_pos_categories_name on pos_categories(admin_id, lower(name));
		create table if not exists pos_units (
			id text primary key,
			admin_id text not null references admin_users(id) on delete cascade,
			name text not null,
			active boolean not null default true,
			created_at timestamptz not null default now(),
			updated_at timestamptz not null default now()
		);
		create unique index if not exists idx_pos_units_name on pos_units(admin_id, lower(name));
		create table if not exists pos_products (
			id text primary key,
			admin_id text not null references admin_users(id) on delete cascade,
			sku text not null default '',
			category text not null default '',
			name text not null,
			price_thb integer not null check (price_thb >= 0),
			cost_thb integer not null default 0 check (cost_thb >= 0),
			stock_quantity integer not null default 0 check (stock_quantity >= 0),
			low_stock_threshold integer not null default 5 check (low_stock_threshold >= 0),
			active boolean not null default true,
			deleted_at timestamptz,
			created_at timestamptz not null default now(),
			updated_at timestamptz not null default now()
		);
		alter table pos_products add column if not exists deleted_at timestamptz;
		drop index if exists idx_pos_products_sku;
		create unique index if not exists idx_pos_products_sku on pos_products(admin_id, lower(sku)) where sku <> '' and deleted_at is null;
		create index if not exists idx_pos_products_admin on pos_products(admin_id, active, category, name);
		alter table pos_products add column if not exists unit text not null default 'ชิ้น';
		alter table pos_products add column if not exists image_data text not null default '';
		alter table pos_products add column if not exists barcode text not null default '';
		alter table pos_products add column if not exists description text not null default '';
		alter table pos_products add column if not exists is_popular boolean not null default false;
		alter table pos_products add column if not exists cost_satang bigint not null default 0 check (cost_satang >= 0);
		alter table pos_products add column if not exists price_satang bigint not null default 0 check (price_satang >= 0);
		alter table pos_products add column if not exists units_per_pack integer not null default 0 check (units_per_pack between 0 and 1000000);
		alter table pos_products add column if not exists secondary_stock_quantity integer not null default 0 check (secondary_stock_quantity >= 0);
		alter table pos_products add column if not exists track_stock boolean not null default true;
		update pos_products set low_stock_threshold=0,units_per_pack=0 where not track_stock and (low_stock_threshold<>0 or units_per_pack<>0);
		update pos_products set cost_satang=cost_thb::bigint*100 where cost_satang=0 and cost_thb<>0;
		update pos_products set price_satang=price_thb::bigint*100 where price_satang=0 and price_thb<>0;
		drop index if exists idx_pos_products_barcode;
		create unique index if not exists idx_pos_products_barcode on pos_products(admin_id,lower(barcode)) where barcode<>'' and deleted_at is null;
		delete from pos_categories generated
		using pos_categories canonical
		where generated.admin_id=canonical.admin_id
		  and generated.id='category-'||substr(md5(generated.admin_id||':'||lower(generated.name)),1,16)
		  and generated.name=canonical.id
		  and generated.id<>canonical.id;
		insert into pos_categories (id,admin_id,name)
		select 'category-'||substr(md5(p.admin_id||':'||lower(p.category)),1,16),p.admin_id,p.category
		from pos_products p
		where p.category<>'' and p.deleted_at is null
		  and not exists (
			select 1 from pos_categories c
			where c.admin_id=p.admin_id
			  and (c.id=p.category or lower(c.name)=lower(p.category))
		  )
		on conflict do nothing;
		insert into pos_units (id,admin_id,name)
		select 'unit-'||substr(md5(admin_id||':'||lower(unit)),1,16),admin_id,unit
		from pos_products where unit<>'' and deleted_at is null
		on conflict do nothing;
		create table if not exists billing_payments (
			id text primary key,
			admin_id text not null references admin_users(id) on delete cascade,
			billing_account_id text references billing_accounts(id) on delete set null,
			amount_thb integer not null check (amount_thb >= 0),
			method text not null check (method in ('cash','promptpay')),
			status text not null default 'paid' check (status in ('paid','void')),
			received_by text not null default '',
			created_at timestamptz not null default now(),
			voided_at timestamptz,
			voided_by text not null default ''
		);
		create index if not exists idx_billing_payments_admin on billing_payments(admin_id, created_at desc);
        create index if not exists idx_billing_payments_admin_page on billing_payments(admin_id,created_at desc,id desc);
		alter table billing_payments add column if not exists amount_satang bigint not null default 0 check (amount_satang >= 0);
		alter table billing_payments add column if not exists cash_received_satang bigint not null default 0 check (cash_received_satang >= 0);
		alter table billing_payments add column if not exists change_satang bigint not null default 0 check (change_satang >= 0);
		alter table billing_payments add column if not exists reference_number text not null default '';
		alter table billing_payments add column if not exists receiver_name text not null default '';
		alter table billing_payments add column if not exists received_by_type text not null default 'admin';
		alter table billing_payments add column if not exists received_by_name text not null default '';
		alter table billing_payments add column if not exists origin_system text not null default 'match';
        alter table billing_payments add column if not exists settlement_request_id text not null default '';
        alter table billing_payments add column if not exists settlement_request_hash text not null default '';
        alter table billing_payments add column if not exists settlement_response jsonb;
        create unique index if not exists idx_billing_payment_settlement_request on billing_payments(admin_id,settlement_request_id) where settlement_request_id<>'';
		do $$ begin
			alter table billing_payments add constraint billing_payments_origin_system_check check (origin_system in ('match','pos'));
		exception when duplicate_object then null; end $$;
		update billing_payments set amount_satang=amount_thb::bigint*100 where amount_satang=0 and amount_thb<>0;
		create table if not exists pos_sales (
			id text primary key,
			admin_id text not null references admin_users(id) on delete cascade,
			billing_account_id text references billing_accounts(id) on delete set null,
			buyer_name text not null default '',
			status text not null check (status in ('open','paid','void')),
			total_thb integer not null check (total_thb >= 0),
			cost_thb integer not null default 0 check (cost_thb >= 0),
			payment_id text references billing_payments(id) on delete set null,
			note text not null default '',
			created_by text not null default '',
			created_at timestamptz not null default now(),
			updated_at timestamptz not null default now(),
			voided_at timestamptz
		);
		create index if not exists idx_pos_sales_admin on pos_sales(admin_id, status, created_at desc);
		create index if not exists idx_pos_sales_account on pos_sales(billing_account_id, status, created_at desc);
		alter table pos_sales add column if not exists cost_satang bigint not null default 0 check (cost_satang >= 0);
		alter table pos_sales add column if not exists created_by_type text not null default 'admin';
		alter table pos_sales add column if not exists created_by_name text not null default '';
		alter table pos_sales add column if not exists request_id text not null default '';
		alter table pos_sales add column if not exists subtotal_satang bigint not null default 0 check (subtotal_satang >= 0);
		alter table pos_sales add column if not exists discount_type text not null default 'amount' check (discount_type in ('amount','percent'));
		alter table pos_sales add column if not exists discount_rate_bps integer not null default 0 check (discount_rate_bps between 0 and 10000);
		alter table pos_sales add column if not exists discount_satang bigint not null default 0 check (discount_satang >= 0);
		alter table pos_sales add column if not exists net_before_vat_satang bigint not null default 0 check (net_before_vat_satang >= 0);
		alter table pos_sales add column if not exists vat_rate_bps integer not null default 0 check (vat_rate_bps between 0 and 10000);
		alter table pos_sales add column if not exists vat_satang bigint not null default 0 check (vat_satang >= 0);
		alter table pos_sales add column if not exists prices_include_tax boolean not null default true;
		alter table pos_sales add column if not exists total_satang bigint not null default 0 check (total_satang >= 0);
		alter table pos_sales add column if not exists stock_location text not null default 'primary';
		alter table pos_sales add column if not exists split_mode text not null default 'none';
		alter table pos_sales add column if not exists split_count integer not null default 1 check (split_count > 0);
		do $$ begin alter table pos_sales add constraint pos_sales_split_mode_check check (split_mode in ('none','equal')); exception when duplicate_object then null; end $$;
		do $$ begin alter table pos_sales add constraint pos_sales_stock_location_check check (stock_location in ('primary','secondary')); exception when duplicate_object then null; end $$;
		update pos_sales set cost_satang=cost_thb::bigint*100 where cost_satang=0 and cost_thb<>0;
		update pos_sales set subtotal_satang=total_thb::bigint*100,net_before_vat_satang=total_thb::bigint*100,total_satang=total_thb::bigint*100 where total_satang=0 and total_thb<>0;
		create unique index if not exists idx_pos_sales_request on pos_sales(admin_id,request_id) where request_id<>'';
		create table if not exists pos_sale_splits (
			id text primary key,
			sale_id text not null references pos_sales(id) on delete cascade,
			billing_account_id text not null references billing_accounts(id) on delete restrict,
			position integer not null check (position >= 0),
			share_satang bigint not null check (share_satang >= 0),
			status text not null default 'open' check (status in ('open','paid','void')),
			payment_id text references billing_payments(id) on delete set null,
			created_at timestamptz not null default now(),
			updated_at timestamptz not null default now(),
			unique (sale_id,billing_account_id),
			unique (sale_id,position)
		);
		create index if not exists idx_pos_sale_splits_account on pos_sale_splits(billing_account_id,status,created_at desc);
		create table if not exists pos_sale_items (
			id bigserial primary key,
			sale_id text not null references pos_sales(id) on delete cascade,
			product_id text references pos_products(id) on delete set null,
			product_name text not null,
			sku text not null default '',
			quantity integer not null check (quantity > 0),
			unit_price_thb integer not null check (unit_price_thb >= 0),
			unit_cost_thb integer not null default 0 check (unit_cost_thb >= 0),
			line_total_thb integer not null check (line_total_thb >= 0)
		);
		alter table pos_sale_items add column if not exists unit_cost_satang bigint not null default 0 check (unit_cost_satang >= 0);
		alter table pos_sale_items add column if not exists unit_price_satang bigint not null default 0 check (unit_price_satang >= 0);
		alter table pos_sale_items add column if not exists line_total_satang bigint not null default 0 check (line_total_satang >= 0);
		alter table pos_sale_items add column if not exists note text not null default '';
		alter table pos_sale_items add column if not exists stock_tracked boolean not null default true;
		update pos_sale_items set unit_cost_satang=unit_cost_thb::bigint*100 where unit_cost_satang=0 and unit_cost_thb<>0;
		update pos_sale_items set unit_price_satang=unit_price_thb::bigint*100,line_total_satang=line_total_thb::bigint*100 where line_total_satang=0 and line_total_thb<>0;
		create table if not exists pos_suppliers (
			id text primary key,
			admin_id text not null references admin_users(id) on delete cascade,
			code text not null,
			name text not null,
			contact_person text not null default '',
			phone text not null default '',
			email text not null default '',
			address text not null default '',
			active boolean not null default true,
			created_at timestamptz not null default now(),
			updated_at timestamptz not null default now()
		);
		create unique index if not exists idx_pos_suppliers_code on pos_suppliers(admin_id,lower(code));
		create index if not exists idx_pos_suppliers_admin on pos_suppliers(admin_id,active,lower(name));
		create table if not exists pos_stock_batches (
			id text primary key,
			admin_id text not null references admin_users(id) on delete cascade,
			name text not null,
			mode text not null check (mode in ('in','out','adjust')),
			note text not null default '',
			total_cost_thb integer not null default 0 check (total_cost_thb >= 0),
			actor_id text not null default '',
			created_at timestamptz not null default now()
		);
		create index if not exists idx_pos_stock_batches_admin on pos_stock_batches(admin_id, created_at desc);
		alter table pos_stock_batches add column if not exists supplier_id text references pos_suppliers(id) on delete set null;
		alter table pos_stock_batches add column if not exists supplier_name text not null default '';
		alter table pos_stock_batches add column if not exists external_reference_no text not null default '';
		alter table pos_stock_batches add column if not exists discount_type text not null default 'amount';
		alter table pos_stock_batches add column if not exists discount_rate_bps integer not null default 0 check (discount_rate_bps >= 0 and discount_rate_bps <= 10000);
		alter table pos_stock_batches add column if not exists gross_total_satang bigint not null default 0 check (gross_total_satang >= 0);
		alter table pos_stock_batches add column if not exists discount_satang bigint not null default 0 check (discount_satang >= 0);
		alter table pos_stock_batches add column if not exists net_total_satang bigint not null default 0 check (net_total_satang >= 0);
		alter table pos_stock_batches add column if not exists total_cost_satang bigint not null default 0 check (total_cost_satang >= 0);
		alter table pos_stock_batches add column if not exists actor_type text not null default 'admin';
		alter table pos_stock_batches add column if not exists actor_name text not null default '';
		alter table pos_stock_batches add column if not exists stock_location text not null default 'primary';
		alter table pos_stock_batches add column if not exists source_stock_location text;
		alter table pos_stock_batches add column if not exists destination_stock_location text;
		alter table pos_stock_batches add column if not exists status text not null default 'active';
		alter table pos_stock_batches add column if not exists cancelled_at timestamptz;
		alter table pos_stock_batches add column if not exists cancelled_by_id text not null default '';
		alter table pos_stock_batches add column if not exists cancelled_by_type text not null default '';
		alter table pos_stock_batches add column if not exists cancelled_by_name text not null default '';
		alter table pos_stock_batches add column if not exists cancel_reason text not null default '';
		alter table pos_stock_batches drop constraint if exists pos_stock_batches_mode_check;
		alter table pos_stock_batches add constraint pos_stock_batches_mode_check check (mode in ('in','out','adjust','transfer'));
		alter table pos_stock_batches drop constraint if exists pos_stock_batches_status_check;
		alter table pos_stock_batches add constraint pos_stock_batches_status_check check (status in ('active','cancelled'));
		do $$ begin alter table pos_stock_batches add constraint pos_stock_batches_stock_location_check check (stock_location in ('primary','secondary')); exception when duplicate_object then null; end $$;
		do $$ begin alter table pos_stock_batches add constraint pos_stock_batches_source_location_check check (source_stock_location is null or source_stock_location in ('primary','secondary')); exception when duplicate_object then null; end $$;
		do $$ begin alter table pos_stock_batches add constraint pos_stock_batches_destination_location_check check (destination_stock_location is null or destination_stock_location in ('primary','secondary')); exception when duplicate_object then null; end $$;
		update pos_stock_batches set total_cost_satang=total_cost_thb::bigint*100 where total_cost_satang=0 and total_cost_thb<>0;
		create table if not exists pos_stock_movements (
			id bigserial primary key,
			admin_id text not null references admin_users(id) on delete cascade,
			product_id text not null references pos_products(id) on delete cascade,
			sale_id text references pos_sales(id) on delete set null,
			delta integer not null,
			balance integer not null check (balance >= 0),
			reason text not null check (reason in ('sale','void','restock','adjustment')),
			note text not null default '',
			actor_id text not null default '',
			created_at timestamptz not null default now()
		);
		alter table pos_stock_movements add column if not exists batch_id text references pos_stock_batches(id) on delete set null;
		alter table pos_stock_movements add column if not exists unit_cost_thb integer not null default 0 check (unit_cost_thb >= 0);
		alter table pos_stock_movements add column if not exists total_cost_thb integer not null default 0 check (total_cost_thb >= 0);
		alter table pos_stock_movements add column if not exists previous_cost_thb integer not null default 0 check (previous_cost_thb >= 0);
		alter table pos_stock_movements add column if not exists resulting_cost_thb integer not null default 0 check (resulting_cost_thb >= 0);
		alter table pos_stock_movements add column if not exists unit_cost_satang bigint not null default 0 check (unit_cost_satang >= 0);
		alter table pos_stock_movements add column if not exists gross_total_satang bigint not null default 0 check (gross_total_satang >= 0);
		alter table pos_stock_movements add column if not exists allocated_discount_satang bigint not null default 0 check (allocated_discount_satang >= 0);
		alter table pos_stock_movements add column if not exists net_total_satang bigint not null default 0 check (net_total_satang >= 0);
		alter table pos_stock_movements add column if not exists previous_cost_satang bigint not null default 0 check (previous_cost_satang >= 0);
		alter table pos_stock_movements add column if not exists resulting_cost_satang bigint not null default 0 check (resulting_cost_satang >= 0);
		alter table pos_stock_movements add column if not exists actor_type text not null default 'admin';
		alter table pos_stock_movements add column if not exists actor_name text not null default '';
		alter table pos_stock_movements add column if not exists stock_location text not null default 'primary';
		alter table pos_stock_movements add column if not exists reversal_of_movement_id bigint references pos_stock_movements(id) on delete restrict;
		alter table pos_stock_movements drop constraint if exists pos_stock_movements_reason_check;
		alter table pos_stock_movements add constraint pos_stock_movements_reason_check check (reason in ('sale','void','restock','adjustment','transfer_out','transfer_in','match_use','match_return','restock_cancel','stock_out_cancel'));
		do $$ begin alter table pos_stock_movements add constraint pos_stock_movements_stock_location_check check (stock_location in ('primary','secondary')); exception when duplicate_object then null; end $$;
		update pos_stock_movements set unit_cost_satang=unit_cost_thb::bigint*100 where unit_cost_satang=0 and unit_cost_thb<>0;
		update pos_stock_movements set gross_total_satang=total_cost_thb::bigint*100 where gross_total_satang=0 and total_cost_thb<>0;
		update pos_stock_movements set net_total_satang=total_cost_thb::bigint*100 where net_total_satang=0 and total_cost_thb<>0;
		update pos_stock_movements set previous_cost_satang=previous_cost_thb::bigint*100 where previous_cost_satang=0 and previous_cost_thb<>0;
		update pos_stock_movements set resulting_cost_satang=resulting_cost_thb::bigint*100 where resulting_cost_satang=0 and resulting_cost_thb<>0;
		create index if not exists idx_pos_stock_product on pos_stock_movements(product_id, created_at desc);
		create index if not exists idx_pos_stock_movements_admin_created on pos_stock_movements(admin_id, created_at desc, id desc);
		create index if not exists idx_pos_stock_movements_admin_location_created on pos_stock_movements(admin_id, stock_location, created_at desc, id desc);
		create index if not exists idx_pos_stock_batch on pos_stock_movements(batch_id, id) where batch_id is not null;
		create unique index if not exists idx_pos_stock_movement_reversal_once on pos_stock_movements(reversal_of_movement_id) where reversal_of_movement_id is not null;
		create table if not exists match_shuttle_stock_usage (
			id bigserial primary key,
			admin_id text not null references admin_users(id) on delete cascade,
			session_id text not null references sessions(id) on delete cascade,
			match_id integer not null,
			brand_id text not null,
			shuttle_number integer not null,
			product_id text not null references pos_products(id) on delete restrict,
			stock_location text not null default 'primary' check (stock_location in ('primary','secondary')),
			unit_price_satang bigint not null default 0 check (unit_price_satang >= 0),
			price_source text not null default '',
			product_name text not null default '',
			product_sku text not null default '',
			active boolean not null default true,
			created_at timestamptz not null default now(),
			returned_at timestamptz,
			unique (session_id,match_id,brand_id,shuttle_number)
		);
		alter table match_shuttle_stock_usage add column if not exists unit_price_satang bigint not null default 0 check (unit_price_satang >= 0);
		alter table match_shuttle_stock_usage add column if not exists unit_cost_satang bigint check (unit_cost_satang >= 0);
		alter table match_shuttle_stock_usage add column if not exists price_source text not null default '';
		alter table match_shuttle_stock_usage add column if not exists product_name text not null default '';
		alter table match_shuttle_stock_usage add column if not exists product_sku text not null default '';
		create index if not exists idx_match_shuttle_stock_usage_session on match_shuttle_stock_usage(session_id,active);
		create table if not exists billing_payment_allocations (
			id bigserial primary key,
			payment_id text not null references billing_payments(id) on delete cascade,
			source_type text not null check (source_type in ('match','pos')),
			source_id text not null,
			amount_thb integer not null check (amount_thb >= 0),
			created_at timestamptz not null default now(),
			unique (payment_id, source_type, source_id)
		);
		create index if not exists idx_billing_alloc_source on billing_payment_allocations(source_type, source_id);
		alter table billing_payment_allocations add column if not exists amount_satang bigint not null default 0 check (amount_satang >= 0);
		alter table billing_payment_allocations add column if not exists label text not null default '';
		alter table billing_payment_allocations add column if not exists snapshot jsonb not null default '{}'::jsonb;
		update billing_payment_allocations set amount_satang=amount_thb::bigint*100 where amount_satang=0 and amount_thb<>0;
		update billing_payments bp set origin_system='pos' where bp.received_by_type='pos_staff' or (exists(select 1 from billing_payment_allocations a where a.payment_id=bp.id and a.source_type='pos') and not exists(select 1 from billing_payment_allocations a where a.payment_id=bp.id and a.source_type='match'));
		alter table player_payment_events add column if not exists billing_payment_id text references billing_payments(id) on delete set null;
		update players p set settled_amount_satang=coalesce((
			select e.amount_satang from player_payment_events e
			where e.session_id=p.session_id and e.player_id=p.id and e.paid
			order by e.created_at desc,e.id desc limit 1
		),0) where p.paid and p.settled_amount_satang=0;
		create index if not exists idx_sessions_admin on sessions(admin_id);
		create index if not exists idx_admin_sessions_admin on admin_sessions(admin_id);
		create index if not exists idx_coin_ledger_admin on coin_ledger(admin_id);
		create index if not exists idx_admin_subscriptions_admin_dates on admin_subscriptions(admin_id, start_date, end_date);
		create index if not exists idx_session_billing_admin on session_billing(admin_id, created_at desc);
		update sessions s set usage_started_at = coalesce(s.usage_started_at, s.updated_at)
		where s.usage_started_at is null and (
			exists (select 1 from matches m where m.session_id = s.id and m.phase in ('live', 'history'))
			or exists (select 1 from live_share_hours h where h.session_id = s.id)
		);
		create index if not exists idx_coin_purchase_orders_admin on coin_purchase_orders(admin_id);
		create index if not exists idx_coin_purchase_orders_status on coin_purchase_orders(status);
		create unique index if not exists idx_coin_purchase_orders_trans_ref on coin_purchase_orders(trans_ref) where trans_ref <> '';
		create unique index if not exists idx_coin_purchase_orders_subscription on coin_purchase_orders(subscription_id) where subscription_id is not null;
		create unique index if not exists idx_coin_purchase_orders_pending_subscription on coin_purchase_orders(admin_id) where product_type = 'subscription' and status = 'pending';
		create index if not exists idx_activity_logs_created on activity_logs(created_at desc);
		create index if not exists idx_slipok_logs_created on slipok_logs(created_at desc, id desc);
		create index if not exists idx_slipok_logs_admin_created on slipok_logs(admin_id, created_at desc, id desc);
		create index if not exists idx_slipok_logs_usage on slipok_logs(admin_id,source_system,created_at) where request_method='POST';
		create table if not exists slipok_monthly_usage (
			admin_id text not null references admin_users(id) on delete cascade,
			source_system text not null,
			month_start date not null,
			used integer not null default 0 check (used >= 0),
			updated_at timestamptz not null default now(),
			primary key (admin_id,source_system,month_start)
		);
		insert into slipok_monthly_usage(admin_id,source_system,month_start,used)
		select log.admin_id,log.source_system,date_trunc('month',log.created_at at time zone 'Asia/Bangkok')::date,count(*)::int
		from slipok_logs log join admin_users admin on admin.id=log.admin_id
		where log.admin_id<>'' and log.request_method='POST'
		group by log.admin_id,log.source_system,date_trunc('month',log.created_at at time zone 'Asia/Bangkok')::date
		on conflict (admin_id,source_system,month_start) do update set used=greatest(slipok_monthly_usage.used,excluded.used);
		create table if not exists support_issues (
			id text primary key,
			title text not null,
			details text not null,
			contact text not null,
			images jsonb not null default '[]'::jsonb,
			status text not null default 'new' check (status in ('new', 'in_progress', 'resolved')),
			supervisor_reply text not null default '',
			created_at timestamptz not null default now(),
			updated_at timestamptz not null default now()
		);
		create index if not exists idx_support_issues_status_created on support_issues(status, created_at desc);
		create table if not exists request_rate_limits (
			rate_key text primary key,
			window_start timestamptz not null,
			reset_at timestamptz not null,
			request_count integer not null check (request_count > 0)
		);
		create index if not exists idx_request_rate_limits_reset on request_rate_limits(reset_at);
	`)
	if err != nil {
		return err
	}
	if _, err = a.db.ExecContext(ctx, memberExtensionsSchema); err != nil {
		return err
	}
	if _, err = a.db.ExecContext(ctx, telegramSchema); err != nil {
		return err
	}
	if err := a.seedBackofficeSuperadmin(ctx); err != nil {
		return err
	}
	if _, err := a.db.ExecContext(ctx, `
		insert into system_settings (key, value)
		values ('liveMatchSessionCoinCost', '49')
		on conflict (key) do nothing
	`); err != nil {
		return err
	}
	if _, err := a.db.ExecContext(ctx, `
		insert into system_settings (key, value)
		values ('liveShareSessionCoinCost', '49')
		on conflict (key) do nothing
	`); err != nil {
		return err
	}
	if err := a.backfillJSONStates(ctx); err != nil {
		return err
	}
	if err := a.backfillBookingSlipAliases(ctx); err != nil {
		return err
	}
	return a.backfillMatchShuttlePriceSnapshots(ctx)
}

func (a *app) seedBackofficeSuperadmin(ctx context.Context) error {
	username := os.Getenv("SUPERADMIN_USERNAME")
	if username == "" {
		username = "superadmin"
	}
	password := os.Getenv("SUPERADMIN_PASSWORD")
	passwordConfigured := password != ""
	if password == "" {
		password = "12345678"
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	query := `
		insert into backoffice_users (username, name, password_hash, active)
		values ($1, 'Superadmin', $2, true)
		on conflict (username) do nothing`
	if passwordConfigured {
		tx, err := a.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		var previousHash string
		readErr := tx.QueryRowContext(ctx, `select password_hash from backoffice_users where username=$1 for update`, username).Scan(&previousHash)
		if readErr != nil && !errors.Is(readErr, sql.ErrNoRows) {
			return readErr
		}
		changed := readErr == nil && bcrypt.CompareHashAndPassword([]byte(previousHash), []byte(password)) != nil
		// An explicitly configured environment password is authoritative. This
		// keeps restored databases and changed deployment secrets in sync.
		query = `
			insert into backoffice_users (username, name, password_hash, active)
			values ($1, 'Superadmin', $2, true)
			on conflict (username) do update set
				password_hash=excluded.password_hash,
				active=true,
				updated_at=now()`
		if _, err = tx.ExecContext(ctx, query, username, string(hash)); err != nil {
			return err
		}
		if changed {
			if _, err = tx.ExecContext(ctx, `update backoffice_sessions set revoked_at=coalesce(revoked_at,now()) where username=$1`, username); err != nil {
				return err
			}
		}
		return tx.Commit()
	}
	_, err = a.db.ExecContext(ctx, query, username, string(hash))
	return err
}

func (a *app) backfillJSONStates(ctx context.Context) error {
	rows, err := a.db.QueryContext(ctx, `
		select id, state
		from sessions
		where state is not null
		and not exists (
			select 1 from session_settings where session_settings.session_id = sessions.id
		)
	`)
	if err != nil {
		return err
	}
	defer rows.Close()

	var states []SessionState
	for rows.Next() {
		var id string
		var raw []byte
		if err := rows.Scan(&id, &raw); err != nil {
			return err
		}
		var state SessionState
		if err := json.Unmarshal(raw, &state); err != nil {
			continue
		}
		if state.Session.ID == "" {
			state.Session.ID = id
		}
		state.Settings.ResetPlayersAfterFinish = true
		states = append(states, state)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, state := range states {
		if err := a.saveState(ctx, state); err != nil {
			return err
		}
	}
	return nil
}

func (a *app) backfillMatchShuttlePriceSnapshots(ctx context.Context) error {
	rows, err := a.db.QueryContext(ctx, `select m.session_id,m.id,m.shuttle_pricing_mode,m.shuttle_sequence_items,m.shuttle_price_snapshot,m.legacy_shuttle_fee,s.shuttle_fee,s.shuttle_brands from matches m join session_settings s on s.session_id=m.session_id`)
	if err != nil {
		return err
	}
	type update struct {
		sessionID string
		matchID   int
		items     []ShuttleSeqItem
	}
	updates := []update{}
	for rows.Next() {
		var sessionID, pricingMode string
		var matchID, legacyFee, shuttleFee int
		var itemsRaw, snapshotRaw, brandsRaw []byte
		if err = rows.Scan(&sessionID, &matchID, &pricingMode, &itemsRaw, &snapshotRaw, &legacyFee, &shuttleFee, &brandsRaw); err != nil {
			rows.Close()
			return err
		}
		var items []ShuttleSeqItem
		var brands, snapshots []ShuttleBrand
		_ = json.Unmarshal(itemsRaw, &items)
		_ = json.Unmarshal(brandsRaw, &brands)
		_ = json.Unmarshal(snapshotRaw, &snapshots)
		state := SessionState{Settings: Settings{ShuttleFee: shuttleFee, ShuttleBrands: brands}}
		match := Match{ID: matchID, ShuttlePricingMode: pricingMode, ShuttlePriceSnapshot: snapshots, LegacyShuttleFee: legacyFee}
		changed := false
		for index := range items {
			if items[index].PriceSource != "" {
				continue
			}
			items[index].UnitPriceSatang = shuttleItemPriceSatang(state, match, items[index])
			items[index].PriceSource = "legacy"
			changed = true
		}
		if changed {
			updates = append(updates, update{sessionID: sessionID, matchID: matchID, items: items})
		}
	}
	if err = rows.Close(); err != nil {
		return err
	}
	for _, item := range updates {
		raw, marshalErr := json.Marshal(item.items)
		if marshalErr != nil {
			return marshalErr
		}
		if _, err = a.db.ExecContext(ctx, `update matches set shuttle_sequence_items=$3 where session_id=$1 and id=$2`, item.sessionID, item.matchID, raw); err != nil {
			return err
		}
	}
	return nil
}

func (a *app) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, HealthResponse{
		Status:          "ok",
		Service:         "livematch-backend",
		ContractVersion: apiContractVersion,
		Timestamp:       time.Now().UTC(),
	})
}

func (a *app) handleSessions(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	writeJSON(w, http.StatusGone, map[string]string{"error": "use admin session creation"})
	return

	var body struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if strings.TrimSpace(body.Name) == "" {
		body.Name = "แบดวันนี้"
	}

	id := "session-" + randHex(6)
	passcode := "LM-" + time.Now().Format("150405")
	state := defaultState(id, body.Name, passcode)
	if err := a.saveState(r.Context(), state); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusCreated, SessionRecord{ID: id, Name: body.Name, AdminPasscode: passcode, State: state})
}

func (a *app) handleUnlockByPasscode(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	writeJSON(w, http.StatusGone, map[string]string{"error": "passcode login removed"})
	return

	var body struct {
		Passcode string `json:"passcode"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	passcode := strings.TrimSpace(body.Passcode)
	if passcode == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "passcode required"})
		return
	}

	var id string
	err := a.db.QueryRowContext(r.Context(), `
		select id
		from sessions
		where admin_passcode = $1
		order by updated_at desc
		limit 1
	`, passcode).Scan(&id)
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, sql.ErrNoRows) {
			status = http.StatusUnauthorized
		}
		writeJSON(w, status, map[string]string{"error": "invalid passcode"})
		return
	}

	state, err := a.loadState(r.Context(), id)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	state.Session.Unlocked = true
	writeJSON(w, http.StatusOK, state)
}

func (a *app) handleSupervisorSummary(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	writeJSON(w, http.StatusGone, map[string]string{"error": "supervisor removed; use backoffice"})
	return
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	if body.Username != "superadmin" || body.Password != "12345678" {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid supervisor login"})
		return
	}

	type supervisorWinner struct {
		SessionID   string `json:"sessionId"`
		SessionName string `json:"sessionName"`
		ID          int    `json:"id"`
		Name        string `json:"name"`
		Wins        int    `json:"wins"`
		Draws       int    `json:"draws"`
		Losses      int    `json:"losses"`
	}
	type supervisorSession struct {
		ID             string `json:"id"`
		Name           string `json:"name"`
		Players        int    `json:"players"`
		PaidPlayers    int    `json:"paidPlayers"`
		UnpaidPlayers  int    `json:"unpaidPlayers"`
		Matches        int    `json:"matches"`
		QueueMatches   int    `json:"queueMatches"`
		LiveMatches    int    `json:"liveMatches"`
		HistoryMatches int    `json:"historyMatches"`
		Shuttles       int    `json:"shuttles"`
		Revenue        int    `json:"revenue"`
		UpdatedAt      string `json:"updatedAt"`
	}
	summary := struct {
		TotalSessions  int                 `json:"totalSessions"`
		TotalPlayers   int                 `json:"totalPlayers"`
		TotalMatches   int                 `json:"totalMatches"`
		QueueMatches   int                 `json:"queueMatches"`
		LiveMatches    int                 `json:"liveMatches"`
		HistoryMatches int                 `json:"historyMatches"`
		TotalShuttles  int                 `json:"totalShuttles"`
		TotalWins      int                 `json:"totalWins"`
		AverageGames   float64             `json:"averageGames"`
		TotalRevenue   int                 `json:"totalRevenue"`
		PaidRevenue    int                 `json:"paidRevenue"`
		UnpaidRevenue  int                 `json:"unpaidRevenue"`
		TopWinners     []supervisorWinner  `json:"topWinners"`
		Sessions       []supervisorSession `json:"sessions"`
	}{TopWinners: []supervisorWinner{}, Sessions: []supervisorSession{}}

	_ = a.db.QueryRowContext(r.Context(), `select count(*) from sessions`).Scan(&summary.TotalSessions)
	_ = a.db.QueryRowContext(r.Context(), `select count(*) from players where active`).Scan(&summary.TotalPlayers)
	_ = a.db.QueryRowContext(r.Context(), `select count(*) from matches where phase in ('live', 'history') and status <> 'cancelled'`).Scan(&summary.TotalMatches)
	_ = a.db.QueryRowContext(r.Context(), `select count(*) from matches where phase = 'queue'`).Scan(&summary.QueueMatches)
	_ = a.db.QueryRowContext(r.Context(), `select count(*) from matches where phase = 'live'`).Scan(&summary.LiveMatches)
	_ = a.db.QueryRowContext(r.Context(), `select count(*) from matches where phase = 'history' and status <> 'cancelled'`).Scan(&summary.HistoryMatches)
	_ = a.db.QueryRowContext(r.Context(), `select coalesce(sum(shuttles), 0) from matches where status <> 'cancelled' or not shuttle_returned`).Scan(&summary.TotalShuttles)
	_ = a.db.QueryRowContext(r.Context(), `select coalesce(sum(wins), 0) from players where active`).Scan(&summary.TotalWins)
	_ = a.db.QueryRowContext(r.Context(), `select coalesce(avg(games), 0) from players where active`).Scan(&summary.AverageGames)
	_ = a.db.QueryRowContext(r.Context(), `
		select coalesce(sum(coalesce((ss.member_entry_fees->>p.member_type_id)::int,case when p.club_member then ss.club_entry_fee else ss.entry_fee end) + p.shuttles * ss.shuttle_fee + ceiling(ss.session_fee::numeric / nullif((select count(*) from players ap where ap.session_id = p.session_id and ap.active), 0))::int), 0)
		from players p
		join session_settings ss on ss.session_id = p.session_id
		where p.active
	`).Scan(&summary.TotalRevenue)
	_ = a.db.QueryRowContext(r.Context(), `
		select coalesce(sum(coalesce((ss.member_entry_fees->>p.member_type_id)::int,case when p.club_member then ss.club_entry_fee else ss.entry_fee end) + p.shuttles * ss.shuttle_fee + ceiling(ss.session_fee::numeric / nullif((select count(*) from players ap where ap.session_id = p.session_id and ap.active), 0))::int), 0)
		from players p
		join session_settings ss on ss.session_id = p.session_id
		where p.active and p.paid
	`).Scan(&summary.PaidRevenue)
	summary.UnpaidRevenue = summary.TotalRevenue - summary.PaidRevenue

	rows, err := a.db.QueryContext(r.Context(), `
		select p.session_id, coalesce(s.name, p.session_id), p.id, p.name, p.wins, p.draws, p.losses
		from players p
		join sessions s on s.id = p.session_id
		where p.active
		order by (p.wins + p.draws * 0.5) desc, p.wins desc, p.losses asc, p.games desc, p.id asc
		limit 5
	`)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	defer rows.Close()
	for rows.Next() {
		var item supervisorWinner
		if err := rows.Scan(&item.SessionID, &item.SessionName, &item.ID, &item.Name, &item.Wins, &item.Draws, &item.Losses); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		summary.TopWinners = append(summary.TopWinners, item)
	}

	rows, err = a.db.QueryContext(r.Context(), `
		select s.id, coalesce(s.name, s.id),
			(select count(*) from players p where p.session_id = s.id and p.active) as players,
			(select count(*) from players p where p.session_id = s.id and p.active and p.paid) as paid_players,
			(select count(*) from players p where p.session_id = s.id and p.active and not p.paid) as unpaid_players,
			(select count(*) from matches m where m.session_id = s.id and m.phase in ('live', 'history') and m.status <> 'cancelled') as matches,
			(select count(*) from matches m where m.session_id = s.id and m.phase = 'queue') as queue_matches,
			(select count(*) from matches m where m.session_id = s.id and m.phase = 'live') as live_matches,
			(select count(*) from matches m where m.session_id = s.id and m.phase = 'history' and m.status <> 'cancelled') as history_matches,
			(select coalesce(sum(m.shuttles), 0) from matches m where m.session_id = s.id and (m.status <> 'cancelled' or not m.shuttle_returned)) as shuttles,
			(
				select coalesce(sum(coalesce((ss.member_entry_fees->>p.member_type_id)::int,case when p.club_member then ss.club_entry_fee else ss.entry_fee end) + p.shuttles * ss.shuttle_fee + ceiling(ss.session_fee::numeric / nullif((select count(*) from players ap where ap.session_id = p.session_id and ap.active), 0))::int), 0)
				from players p
				join session_settings ss on ss.session_id = p.session_id
				where p.session_id = s.id and p.active
			) as revenue,
			to_char(s.updated_at at time zone 'Asia/Bangkok', 'YYYY-MM-DD HH24:MI') as updated_at
		from sessions s
		order by s.updated_at desc
		limit 12
	`)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	defer rows.Close()
	for rows.Next() {
		var item supervisorSession
		if err := rows.Scan(&item.ID, &item.Name, &item.Players, &item.PaidPlayers, &item.UnpaidPlayers, &item.Matches, &item.QueueMatches, &item.LiveMatches, &item.HistoryMatches, &item.Shuttles, &item.Revenue, &item.UpdatedAt); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		summary.Sessions = append(summary.Sessions, item)
	}

	writeJSON(w, http.StatusOK, summary)
}

func (a *app) handleSupervisorSessionDetail(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	writeJSON(w, http.StatusGone, map[string]string{"error": "supervisor removed; use backoffice"})
	return
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var body struct {
		Username  string `json:"username"`
		Password  string `json:"password"`
		SessionID string `json:"sessionId"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	if body.Username != "superadmin" || body.Password != "12345678" {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid supervisor login"})
		return
	}
	if strings.TrimSpace(body.SessionID) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "session id required"})
		return
	}

	type paymentPlayer struct {
		ID       int     `json:"id"`
		Name     string  `json:"name"`
		Games    int     `json:"games"`
		Wins     int     `json:"wins"`
		Draws    int     `json:"draws"`
		Losses   int     `json:"losses"`
		Shuttles int     `json:"shuttles"`
		Paid     bool    `json:"paid"`
		Active   bool    `json:"active"`
		Cost     float64 `json:"cost"`
	}
	type historyMatch struct {
		ID         int    `json:"id"`
		Court      string `json:"court"`
		Level      string `json:"level"`
		A1         int    `json:"a1"`
		A2         int    `json:"a2"`
		B1         int    `json:"b1"`
		B2         int    `json:"b2"`
		A1Name     string `json:"a1Name"`
		A2Name     string `json:"a2Name"`
		B1Name     string `json:"b1Name"`
		B2Name     string `json:"b2Name"`
		Shuttles   int    `json:"shuttles"`
		Winner     string `json:"winner"`
		StartedAt  string `json:"startedAt"`
		EndedAt    string `json:"endedAt"`
		Note       string `json:"note"`
		ShuttleSeq string `json:"shuttleSequence"`
		Returned   bool   `json:"shuttleReturned"`
	}
	detail := struct {
		SessionID     string          `json:"sessionId"`
		SessionName   string          `json:"sessionName"`
		EntryFee      int             `json:"entryFee"`
		ShuttleFee    int             `json:"shuttleFee"`
		SessionFee    int             `json:"sessionFee"`
		Players       []paymentPlayer `json:"players"`
		History       []historyMatch  `json:"history"`
		TotalRevenue  float64         `json:"totalRevenue"`
		PaidRevenue   float64         `json:"paidRevenue"`
		UnpaidRevenue float64         `json:"unpaidRevenue"`
	}{Players: []paymentPlayer{}, History: []historyMatch{}}

	if err := a.db.QueryRowContext(r.Context(), `
		select s.id, coalesce(s.name, s.id), ss.entry_fee, ss.shuttle_fee, ss.session_fee
		from sessions s
		join session_settings ss on ss.session_id = s.id
		where s.id = $1
	`, body.SessionID).Scan(&detail.SessionID, &detail.SessionName, &detail.EntryFee, &detail.ShuttleFee, &detail.SessionFee); err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, sql.ErrNoRows) {
			status = http.StatusNotFound
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}

	state, err := a.loadState(r.Context(), detail.SessionID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	rows, err := a.db.QueryContext(r.Context(), `
		select id, name, games, wins, draws, losses, shuttles, paid, active
		from players
		where session_id = $1
		order by active desc, paid asc, id asc
	`, detail.SessionID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	defer rows.Close()
	for rows.Next() {
		var player paymentPlayer
		if err := rows.Scan(&player.ID, &player.Name, &player.Games, &player.Wins, &player.Draws, &player.Losses, &player.Shuttles, &player.Paid, &player.Active); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		for _, statePlayer := range state.Players {
			if statePlayer.ID == player.ID {
				player.Cost = playerPaymentSummary(state, statePlayer).TotalTHB
				break
			}
		}
		detail.Players = append(detail.Players, player)
		detail.TotalRevenue += player.Cost
		if player.Paid {
			detail.PaidRevenue += player.Cost
		}
	}
	if err := rows.Err(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	detail.UnpaidRevenue = detail.TotalRevenue - detail.PaidRevenue

	rows, err = a.db.QueryContext(r.Context(), `
		select m.id, m.court, m.level, m.a1, m.a2, m.b1, m.b2,
			coalesce(a1.name, '-'), coalesce(a2.name, '-'), coalesce(b1.name, '-'), coalesce(b2.name, '-'),
			m.shuttles, m.winner, m.started_at, m.ended_at, m.note, m.shuttle_sequence, m.shuttle_returned
		from matches m
		left join players a1 on a1.session_id = m.session_id and a1.id = m.a1
		left join players a2 on a2.session_id = m.session_id and a2.id = m.a2
		left join players b1 on b1.session_id = m.session_id and b1.id = m.b1
		left join players b2 on b2.session_id = m.session_id and b2.id = m.b2
		where m.session_id = $1 and m.phase = 'history'
		order by m.id asc
	`, detail.SessionID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	defer rows.Close()
	for rows.Next() {
		var match historyMatch
		if err := rows.Scan(&match.ID, &match.Court, &match.Level, &match.A1, &match.A2, &match.B1, &match.B2, &match.A1Name, &match.A2Name, &match.B1Name, &match.B2Name, &match.Shuttles, &match.Winner, &match.StartedAt, &match.EndedAt, &match.Note, &match.ShuttleSeq, &match.Returned); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		detail.History = append(detail.History, match)
	}
	if err := rows.Err(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, detail)
}

func (a *app) handleSessionRoutes(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/sessions/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	id := parts[0]
	action := ""
	if len(parts) > 1 {
		action = parts[1]
	}
	var routeUser adminUser
	if action == "queue-ready" && r.Method == http.MethodPost {
		// Shared displays may acknowledge image readiness only. They cannot publish calls.
		if seq, err := strconv.ParseInt(r.URL.Query().Get("sequence"), 10, 64); err == nil && seq > 0 {
			a.queueSignals.notify(id, strconv.FormatInt(seq, 10))
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
		return
	}
	publicSessionRead := action == "state" || (r.Method == http.MethodGet && action == "queue-announcement")
	if !publicSessionRead {
		user, ok := a.currentAdmin(r.Context(), r)
		if !ok {
			writeAuthFailure(w, r, adminSessionKind)
			return
		}
		owned, err := a.sessionOwnedBy(r.Context(), id, user.ID)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if !owned {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "session owner required"})
			return
		}
		routeUser = user
		if action == "queue-playback" && r.Method == http.MethodPost {
			a.controlQueuePlayback(w, r, id)
			return
		}
		if compactMatchView(r) && r.Method == http.MethodGet && action == "payment-events" {
			if len(parts) == 3 {
				a.writeMatchPaymentDetails(w, r, user.ID, id, parts[2])
				return
			}
			a.writeSessionPaymentEvents(w, r, SessionState{Session: SessionInfo{ID: id}})
			return
		}
		if compactMatchView(r) && r.Method == http.MethodGet && action == "operational" {
			if expected, parseErr := strconv.ParseInt(r.URL.Query().Get("version"), 10, 64); parseErr == nil {
				var current int64
				var created time.Time
				if err := a.db.QueryRowContext(r.Context(), `select version,created_at from sessions where id=$1 and admin_id=$2`, id, user.ID).Scan(&current, &created); err == nil && expected == current && time.Since(created) < 24*time.Hour {
					writeJSON(w, http.StatusOK, map[string]any{"version": current, "unchanged": true})
					return
				}
			}
		}
		if r.Method == http.MethodGet && action == "players" && len(parts) == 2 && r.URL.Query().Get("view") != "operational" {
			a.writeSessionPlayersPage(w, r, id)
			return
		}
		if r.Method == http.MethodGet && action == "history" && len(parts) == 2 {
			a.writeSessionHistoryPage(w, r, id)
			return
		}
	}
	if r.Method == http.MethodGet && action == "queue-announcement" {
		if r.URL.Query().Has("watch") {
			a.watchQueuePlayback(w, r, id)
			return
		}
		announcement, err := a.loadQueueAnnouncement(r.Context(), id)
		if err != nil {
			status := http.StatusInternalServerError
			if errors.Is(err, sql.ErrNoRows) {
				status = http.StatusNotFound
			}
			writeJSON(w, status, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"queueAnnouncement": announcement})
		return
	}

	state, err := a.loadMatchRouteState(r.Context(), id, action, r.Method, compactMatchView(r))
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, sql.ErrNoRows) {
			status = http.StatusNotFound
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	if !publicSessionRead {
		user := routeUser
		if r.Method == http.MethodGet && (action == "dashboard" || action == "bootstrap") && r.URL.Query().Get("open") == "1" {
			a.insertActivityLog(r.Context(), "admin", user.ID, "open_session", "session", id, map[string]any{"name": state.Session.Name, "expired": state.Session.Expired, "readOnly": state.Session.ReadOnly, "readOnlyReason": state.Session.ReadOnlyReason})
		}
		if isSessionWrite(r.Method) && action != "unlock" && state.Session.ReadOnly {
			a.insertActivityLog(r.Context(), "admin", user.ID, "blocked_readonly_session_action", "session", id, map[string]any{"name": state.Session.Name, "method": r.Method, "action": action, "path": r.URL.Path, "reason": state.Session.ReadOnlyReason})
			writeJSON(w, http.StatusConflict, map[string]string{"error": readOnlySessionMessage(state)})
			return
		}
		if isSessionWrite(r.Method) && action != "unlock" {
			expectedRaw := strings.TrimSpace(r.Header.Get("X-Session-Version"))
			if expectedRaw != "" {
				expected, parseErr := strconv.ParseInt(expectedRaw, 10, 64)
				if parseErr != nil || expected != state.Version {
					writeJSON(w, http.StatusConflict, map[string]any{"error": "ข้อมูล Session ถูกแก้ไขจากแท็บอื่น กรุณารีเฟรชก่อนทำรายการอีกครั้ง", "code": "SESSION_VERSION_CONFLICT", "version": state.Version})
					return
				}
			}
			if compactMatchView(r) {
				r = r.WithContext(context.WithValue(r.Context(), matchMutationBaselineKey, snapshotMatchMutation(state)))
			}
		}
	}

	switch {
	case r.Method == http.MethodPost && action == "announcement-audio":
		a.handleAnnouncementAudio(w, r)
	case r.Method == http.MethodGet && action == "announcement-bell":
		a.serveAnnouncementBell(w, r, state.Settings)
	case r.Method == http.MethodPost && action == "unlock":
		writeJSON(w, http.StatusGone, map[string]string{"error": "passcode login removed"})
	case r.Method == http.MethodGet && action == "state":
		if compactMatchView(r) {
			switch r.URL.Query().Get("view") {
			case "queue":
				writeJSON(w, http.StatusOK, map[string]any{"version": state.Version, "session": state.Session, "settings": state.Settings, "players": state.Players, "queue": state.Queue, "pending": state.Pending, "live": state.Live, "queueAnnouncement": state.QueueAnnouncement})
				return
			case "players":
				costs := map[int]int64{}
				if state.Settings.ShowTotalOnShare {
					amounts := sessionPaymentAmounts(state)
					for _, player := range state.Players {
						if player.Active {
							costs[player.ID] = amounts[player.ID].FullTotalSatang
						}
					}
				}
				writeJSON(w, http.StatusOK, map[string]any{"version": state.Version, "session": state.Session, "settings": state.Settings, "players": state.Players, "sharedPlayerCosts": costs})
				return
			}
		}
		writeJSON(w, http.StatusOK, state)
	case r.Method == http.MethodGet && action == "bootstrap":
		writeJSON(w, http.StatusOK, map[string]any{"version": state.Version, "session": state.Session, "settings": state.Settings, "memberTypes": state.MemberTypes, "shuttleStockAvailability": a.sessionShuttleStockAvailability(r.Context(), routeUser.ID, state.Settings.ShuttleBrands)})
	case r.Method == http.MethodGet && action == "dashboard":
		payload := dashboardPayload(state)
		if compactMatchView(r) && r.URL.Query().Get("view") == "summary" {
			writeJSON(w, http.StatusOK, map[string]any{"version": state.Version, "summary": payload["summary"], "history": state.History})
			return
		}
		writeJSON(w, http.StatusOK, payload)
	case r.Method == http.MethodGet && action == "operational":
		if version, err := strconv.ParseInt(r.URL.Query().Get("version"), 10, 64); err == nil && version == state.Version {
			writeJSON(w, http.StatusOK, map[string]any{"version": state.Version, "unchanged": true, "session": state.Session, "shuttleStockAvailability": a.sessionShuttleStockAvailability(r.Context(), routeUser.ID, state.Settings.ShuttleBrands)})
			return
		}
		payload := sessionOperationalPayload(state)
		payload["shuttleStockAvailability"] = a.sessionShuttleStockAvailability(r.Context(), routeUser.ID, state.Settings.ShuttleBrands)
		writeJSON(w, http.StatusOK, payload)
	case r.Method == http.MethodGet && action == "payment-events":
		if len(parts) == 3 {
			a.writeMatchPaymentDetails(w, r, routeUser.ID, id, parts[2])
			return
		}
		a.writeSessionPaymentEvents(w, r, state)
	case r.Method == http.MethodGet && action == "billing-sync":
		a.writeSessionBillingSync(w, r, state)
	case r.Method == http.MethodGet && action == "players" && len(parts) == 2 && r.URL.Query().Get("view") == "operational":
		projection := sessionOperationalPayload(state)
		writeJSON(w, http.StatusOK, map[string]any{"version": state.Version, "players": state.Players, "playerCosts": projection["playerCosts"], "historyPlayers": projection["historyPlayers"]})
	case r.Method == http.MethodGet && action == "players" && len(parts) >= 4 && parts[3] == "payment-summary":
		playerID, err := strconv.Atoi(parts[2])
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid player"})
			return
		}
		for _, player := range state.Players {
			if player.ID == playerID && player.Active {
				a.writeCombinedPlayerPaymentSummary(w, r, state, player)
				return
			}
		}
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "player not found"})
	case r.Method == http.MethodPost && action == "players" && len(parts) >= 4 && parts[3] == "withdraw":
		playerID, err := strconv.Atoi(parts[2])
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid player"})
			return
		}
		var body struct {
			Note string `json:"note"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		for index := range state.Players {
			player := &state.Players[index]
			if player.ID != playerID || !player.Active {
				continue
			}
			if completedMatchCountForPlayer(state, playerID) > 0 {
				writeJSON(w, http.StatusConflict, map[string]string{"error": "ผู้เล่นมีเกมที่จบแล้ว ไม่สามารถถอนตัวโดยไม่คิดเงิน", "code": "PLAYER_HAS_COMPLETED_MATCH"})
				return
			}
			if matchListContainsPlayer(state.Pending, playerID) || matchListContainsPlayer(state.Queue, playerID) || matchListContainsPlayer(state.Live, playerID) {
				writeJSON(w, http.StatusConflict, map[string]string{"error": "ผู้เล่นยังอยู่ในรายการจับคู่ คิว หรือกำลังแข่งขัน", "code": "PLAYER_BUSY"})
				return
			}
			if player.Paid || player.SettledAmountSatang > 0 {
				writeJSON(w, http.StatusConflict, map[string]string{"error": "ผู้เล่นมีประวัติชำระเงินแล้ว ไม่สามารถถอนตัวโดยไม่คิดเงิน", "code": "PLAYER_HAS_PAYMENT"})
				return
			}
			if cancelledMatchHasUnreturnedShuttle(state, playerID) {
				writeJSON(w, http.StatusConflict, map[string]string{"error": "เกมที่ยกเลิกยังมีลูกแบดที่ไม่ได้คืน กรุณาจัดการลูกแบดก่อน", "code": "PLAYER_HAS_UNRETURNED_SHUTTLE"})
				return
			}
			player.Active = false
			player.Coupon = false
			player.Withdrawn = true
			player.WithdrawnAt = time.Now().UTC().Format(time.RFC3339)
			player.WithdrawnBy = firstNonEmpty(routeUser.Name, routeUser.Email, routeUser.ID)
			player.WithdrawalNote = strings.TrimSpace(body.Note)
			state.Couples = slices.DeleteFunc(state.Couples, func(c Couple) bool { return c.A == playerID || c.B == playerID })
			a.respondSavedWithActivity(w, r, state, "withdraw_player", "player", strconv.Itoa(playerID), map[string]any{"note": player.WithdrawalNote})
			return
		}
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "player not found"})
	case r.Method == http.MethodPost && action == "players" && len(parts) >= 4 && parts[3] == "restore-withdrawn":
		playerID, err := strconv.Atoi(parts[2])
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid player"})
			return
		}
		for index := range state.Players {
			player := &state.Players[index]
			if player.ID != playerID || !player.Withdrawn {
				continue
			}
			player.Active = true
			player.Coupon = false
			player.Withdrawn = false
			player.WithdrawnAt = ""
			player.WithdrawnBy = ""
			player.WithdrawalNote = ""
			player.WaitStartedAt = time.Now().UTC().Format(time.RFC3339)
			a.respondSavedWithActivity(w, r, state, "restore_withdrawn_player", "player", strconv.Itoa(playerID), map[string]any{})
			return
		}
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "withdrawn player not found"})
	case r.Method == http.MethodPost && action == "players" && len(parts) >= 4 && parts[3] == "resume":
		playerID, err := strconv.Atoi(parts[2])
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid player"})
			return
		}
		for index := range state.Players {
			player := &state.Players[index]
			if player.ID != playerID || !player.Active {
				continue
			}
			if !player.Paid {
				writeJSON(w, http.StatusConflict, map[string]string{"error": "ผู้เล่นกลับมาเล่นแล้วหรือยังไม่ได้ชำระเงิน", "code": "player_not_paid"})
				return
			}
			if matchListContainsPlayer(state.Pending, playerID) || matchListContainsPlayer(state.Queue, playerID) || matchListContainsPlayer(state.Live, playerID) {
				writeJSON(w, http.StatusConflict, map[string]string{"error": "ผู้เล่นอยู่ในรายการจับคู่ คิว หรือกำลังแข่งขัน", "code": "player_busy"})
				return
			}
			if player.SettledAmountSatang == 0 {
				player.SettledAmountSatang = playerPaymentSummary(state, *player).FullTotalSatang
			}
			player.Paid = false
			player.Coupon = false
			player.WaitStartedAt = time.Now().UTC().Format(time.RFC3339)
			state.Couples = slices.DeleteFunc(state.Couples, func(c Couple) bool { return c.A == playerID || c.B == playerID })
			a.respondSavedWithActivity(w, r, state, "resume_player", "player", strconv.Itoa(playerID), map[string]any{"settledAmountSatang": player.SettledAmountSatang})
			return
		}
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "player not found"})
	case r.Method == http.MethodPost && action == "players" && len(parts) >= 4 && parts[3] == "settle":
		playerID, err := strconv.Atoi(parts[2])
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid player"})
			return
		}
		for _, player := range state.Players {
			if player.ID == playerID && player.Active && !player.Paid {
				a.settlePlayerCombinedBill(w, r, state, player)
				return
			}
		}
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "player not found"})
	case r.Method == http.MethodGet && action == "players":
		items := state.Players
		search := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("search")))
		if search != "" {
			items = slices.DeleteFunc(slices.Clone(items), func(player Player) bool {
				return !strings.Contains(strings.ToLower(player.Name), search) && !strings.Contains(strconv.Itoa(player.ID), search)
			})
		}
		if r.URL.Query().Get("all") == "1" || r.URL.Query().Get("all") == "true" {
			writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": len(items), "page": 1, "pageSize": len(items)})
			return
		}
		paged, page, pageSize := paginate(items, r)
		writeJSON(w, http.StatusOK, map[string]any{"items": paged, "total": len(items), "page": page, "pageSize": pageSize})
	case r.Method == http.MethodPost && action == "players":
		var body struct {
			Name         string `json:"name"`
			Level        string `json:"level"`
			Coupon       *bool  `json:"coupon"`
			ClubMember   bool   `json:"clubMember"`
			MemberID     string `json:"memberId"`
			MemberTypeID string `json:"memberTypeId"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.Name) == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid player"})
			return
		}
		if body.Level == "" {
			body.Level = firstLevel(state)
		}
		coupon := false
		if body.Coupon != nil {
			coupon = *body.Coupon
		}
		if body.MemberID == "" && !state.Session.AllowMatchGuestEntry {
			writeJSON(w, http.StatusForbidden, map[string]string{"code": "match_guest_entry_disabled", "error": "ปิดการเพิ่มขาจร กรุณาเลือกสมาชิกจากระบบ"})
			return
		}
		if body.MemberID != "" {
			for _, existing := range state.Players {
				if existing.Active && existing.MemberID == body.MemberID {
					writeJSON(w, http.StatusConflict, map[string]string{"error": "สมาชิกคนนี้อยู่ใน Match แล้ว"})
					return
				}
			}
			var memberName, memberTypeCode, memberTypeID, memberTypeName string
			user, _ := a.currentAdmin(r.Context(), r)
			if err := a.db.QueryRowContext(r.Context(), `select m.name,coalesce(mt.code,m.member_type),coalesce(m.member_type_id,''),coalesce(mt.name,'') from members m left join member_types mt on mt.id=m.member_type_id where m.id=$1 and m.admin_id=$2 and m.active and m.deleted_at is null`, body.MemberID, user.ID).Scan(&memberName, &memberTypeCode, &memberTypeID, &memberTypeName); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "member not found"})
				return
			}
			body.Name = memberName
			body.ClubMember = memberTypeCode == "club"
			body.MemberTypeID = memberTypeID
			state.NextIDs.Player++
			player := Player{ID: state.NextIDs.Player, Name: body.Name, Active: true, Level: body.Level, Coupon: coupon, ClubMember: body.ClubMember, MemberID: body.MemberID, MemberTypeID: memberTypeID, MemberTypeName: memberTypeName, WaitStartedAt: time.Now().UTC().Format(time.RFC3339)}
			state.Players = append(state.Players, player)
			a.respondSavedWithActivity(w, r, state, "add_player", "player", strconv.Itoa(player.ID), map[string]any{"name": player.Name, "level": player.Level, "coupon": player.Coupon, "memberTypeId": player.MemberTypeID})
			return
		}
		user, _ := a.currentAdmin(r.Context(), r)
		typeID := strings.TrimSpace(body.MemberTypeID)
		if typeID == "" {
			for _, item := range state.MemberTypes {
				if item.Code == "general" {
					typeID = item.ID
					break
				}
			}
		}
		typeItem, typeErr := a.memberTypeForWrite(r.Context(), user.ID, typeID)
		if typeErr != nil {
			writeJSON(w, 400, map[string]string{"error": typeErr.Error()})
			return
		}
		body.ClubMember = typeItem.Code == "club"
		state.NextIDs.Player++
		player := Player{ID: state.NextIDs.Player, Name: body.Name, Active: true, Level: body.Level, Coupon: coupon, ClubMember: body.ClubMember, MemberID: body.MemberID, MemberTypeID: typeItem.ID, MemberTypeName: typeItem.Name, WaitStartedAt: time.Now().UTC().Format(time.RFC3339)}
		state.Players = append(state.Players, player)
		a.respondSavedWithActivity(w, r, state, "add_player", "player", strconv.Itoa(player.ID), map[string]any{"name": player.Name, "level": player.Level, "coupon": player.Coupon, "clubMember": player.ClubMember})
	case r.Method == http.MethodPatch && action == "players" && len(parts) >= 3:
		playerID, _ := strconv.Atoi(parts[2])
		var body struct {
			Name         *string `json:"name"`
			Paid         *bool   `json:"paid"`
			Level        *string `json:"level"`
			Coupon       *bool   `json:"coupon"`
			Libero       *bool   `json:"libero"`
			Active       *bool   `json:"active"`
			ClubMember   *bool   `json:"clubMember"`
			MemberID     *string `json:"memberId"`
			MemberTypeID *string `json:"memberTypeId"`
			Method       string  `json:"method"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		logDetails := map[string]any{}
		actionName := "update_player"
		for i := range state.Players {
			if state.Players[i].ID == playerID {
				if body.Name != nil {
					name := strings.TrimSpace(*body.Name)
					if name == "" {
						writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid player name"})
						return
					}
					logDetails["fromName"] = state.Players[i].Name
					logDetails["toName"] = name
					actionName = "rename_player"
					state.Players[i].Name = name
				}
				if body.Paid != nil {
					if !*body.Paid {
						var centrallySettled bool
						_ = a.db.QueryRowContext(r.Context(), `select exists(select 1 from player_payment_events where session_id=$1 and player_id=$2 and paid and billing_payment_id is not null)`, state.Session.ID, playerID).Scan(&centrallySettled)
						if centrallySettled {
							writeJSON(w, http.StatusConflict, map[string]string{"error": "รายการนี้ชำระผ่านบัญชีกลางแล้ว ไม่สามารถยกเลิกการชำระได้", "code": "billing_payment_immutable"})
							return
						}
					}
					method := strings.ToLower(strings.TrimSpace(body.Method))
					if method != "cash" && method != "promptpay" {
						method = "cash"
					}
					logDetails["paid"] = *body.Paid
					logDetails["paymentMethod"] = method
					actionName = "toggle_player_paid"
					if *body.Paid {
						outstanding := playerPaymentSummary(state, state.Players[i]).TotalSatang
						state.Players[i].SettledAmountSatang += outstanding
						logDetails["paymentAmountSatang"] = outstanding
					} else {
						state.Players[i].SettledAmountSatang = 0
					}
					state.Players[i].Paid = *body.Paid
					if *body.Paid {
						state.Players[i].Coupon = false
						state.Couples = slices.DeleteFunc(state.Couples, func(c Couple) bool {
							return c.A == playerID || c.B == playerID
						})
					}
				}
				if body.Level != nil {
					logDetails["level"] = *body.Level
					state.Players[i].Level = *body.Level
				}
				if body.Coupon != nil {
					logDetails["coupon"] = *body.Coupon
					state.Players[i].Coupon = *body.Coupon
				}
				if body.Libero != nil {
					logDetails["libero"] = *body.Libero
					state.Players[i].Libero = *body.Libero
				}
				if body.Active != nil {
					logDetails["active"] = *body.Active
					state.Players[i].Active = *body.Active
				}
				if body.ClubMember != nil {
					logDetails["clubMember"] = *body.ClubMember
					state.Players[i].ClubMember = *body.ClubMember
				}
				if body.MemberID != nil {
					memberID := strings.TrimSpace(*body.MemberID)
					if memberID != "" {
						user, _ := a.currentAdmin(r.Context(), r)
						var memberName, memberTypeCode, memberTypeID, memberTypeName string
						if err := a.db.QueryRowContext(r.Context(), `select m.name,coalesce(mt.code,m.member_type),coalesce(m.member_type_id,''),coalesce(mt.name,'') from members m left join member_types mt on mt.id=m.member_type_id where m.id=$1 and m.admin_id=$2 and m.active and m.deleted_at is null`, memberID, user.ID).Scan(&memberName, &memberTypeCode, &memberTypeID, &memberTypeName); err != nil {
							writeJSON(w, http.StatusBadRequest, map[string]string{"error": "member not found"})
							return
						}
						state.Players[i].Name = memberName
						state.Players[i].ClubMember = memberTypeCode == "club"
						state.Players[i].MemberTypeID = memberTypeID
						state.Players[i].MemberTypeName = memberTypeName
					}
					state.Players[i].MemberID = memberID
					logDetails["memberId"] = memberID
				}
				if body.MemberTypeID != nil && state.Players[i].MemberID == "" {
					user, _ := a.currentAdmin(r.Context(), r)
					typeItem, typeErr := a.memberTypeForWrite(r.Context(), user.ID, *body.MemberTypeID)
					if typeErr != nil {
						writeJSON(w, 400, map[string]string{"error": typeErr.Error()})
						return
					}
					state.Players[i].MemberTypeID = typeItem.ID
					state.Players[i].MemberTypeName = typeItem.Name
					state.Players[i].ClubMember = typeItem.Code == "club"
				}
				if body.Level != nil || body.Coupon != nil {
					syncCoupledPlayerStatus(&state, state.Players[i].ID)
				}
			}
		}
		a.respondSavedWithActivity(w, r, state, actionName, "player", strconv.Itoa(playerID), logDetails)
	case r.Method == http.MethodDelete && action == "players" && len(parts) >= 3:
		playerID, _ := strconv.Atoi(parts[2])
		if err := deletePlayer(&state, playerID); err != nil {
			status := http.StatusConflict
			if errors.Is(err, errPlayerNotFound) {
				status = http.StatusNotFound
			}
			writeJSON(w, status, map[string]string{"error": err.Error()})
			return
		}
		a.respondSavedWithActivity(w, r, state, "delete_player", "player", strconv.Itoa(playerID), map[string]any{})
	case r.Method == http.MethodGet && action == "settings":
		writeJSON(w, http.StatusOK, map[string]any{"version": state.Version, "settings": state.Settings})
	case r.Method == http.MethodGet && action == "live-share-hours":
		writeJSON(w, http.StatusOK, map[string]any{"version": state.Version, "liveShare": state.LiveShare})
	case r.Method == http.MethodGet && action == "queue":
		payload := queuePayload(state)
		payload["version"] = state.Version
		if compactMatchView(r) {
			payload["couples"] = state.Couples
		}
		payload["shuttleStockAvailability"] = a.sessionShuttleStockAvailability(r.Context(), routeUser.ID, state.Settings.ShuttleBrands)
		writeJSON(w, http.StatusOK, payload)
	case r.Method == http.MethodGet && action == "live":
		writeJSON(w, http.StatusOK, map[string]any{
			"version":                  state.Version,
			"live":                     state.Live,
			"players":                  state.Players,
			"shuttleStockAvailability": a.sessionShuttleStockAvailability(r.Context(), routeUser.ID, state.Settings.ShuttleBrands),
		})
	case r.Method == http.MethodGet && action == "history":
		items := state.History
		paged, page, pageSize := paginate(items, r)
		writeJSON(w, http.StatusOK, map[string]any{"history": paged, "players": state.Players, "total": len(items), "page": page, "pageSize": pageSize})
	case r.Method == http.MethodPut && action == "settings":
		var body struct {
			Settings
			SessionName                     *string `json:"sessionName"`
			IdleWaitAlertEnabledValue       *bool   `json:"idleWaitAlertEnabled"`
			MatchStartAnimationEnabledValue *bool   `json:"matchStartAnimationEnabled"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid settings"})
			return
		}
		settings := body.Settings
		if body.IdleWaitAlertEnabledValue == nil {
			settings.IdleWaitAlertEnabled = state.Settings.IdleWaitAlertEnabled
		} else {
			settings.IdleWaitAlertEnabled = *body.IdleWaitAlertEnabledValue
		}
		if body.MatchStartAnimationEnabledValue == nil {
			settings.MatchStartAnimationEnabled = state.Settings.MatchStartAnimationEnabled
		} else {
			settings.MatchStartAnimationEnabled = *body.MatchStartAnimationEnabledValue
		}
		// Bell files are server-owned. Session settings may not point at arbitrary files.
		settings.AnnouncementBellKey = state.Settings.AnnouncementBellKey
		settings.AnnouncementBellName = state.Settings.AnnouncementBellName
		settings.AnnouncementBellMIME = state.Settings.AnnouncementBellMIME
		normalizeSettings(&settings)
		if err := a.hydrateLinkedShuttleBrandPrices(r.Context(), routeUser.ID, &settings, true); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		mergeMemberEntryFees(&settings, state.MemberTypes)
		if isLiveShare(state) {
			settings.StartMatchWithShuttle = false
		}
		if body.SessionName != nil {
			name := strings.TrimSpace(*body.SessionName)
			if name == "" {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid session name"})
				return
			}
			state.Session.Name = name
		}
		state.Settings = settings
		a.respondSavedWithActivity(w, r, state, "update_session_settings", "session", state.Session.ID, map[string]any{"name": state.Session.Name, "entryFee": settings.EntryFee, "shuttleFee": settings.ShuttleFee, "courtCount": settings.CourtCount, "allowCrossLevel": settings.AllowCrossLevel})
	case r.Method == http.MethodPut && action == "live-share-hours":
		if !isLiveShare(state) {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "liveShare only"})
			return
		}
		var body LiveShareHours
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid liveShare hours"})
			return
		}
		state.LiveShare = sanitizeLiveShareHours(body, state)
		a.respondSavedWithActivity(w, r, state, "update_live_share_hours", "session", state.Session.ID, map[string]any{"courtHours": liveShareCourtHours(state), "playerHours": liveSharePlayerHours(state)})
	case r.Method == http.MethodPost && action == "couples":
		var body struct {
			A int `json:"a"`
			B int `json:"b"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		playerA, playerB := playerByID(state.Players, body.A), playerByID(state.Players, body.B)
		if body.A == 0 || body.B == 0 || body.A == body.B || playerA == nil || playerB == nil || playerA.Paid || playerB.Paid {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid couple"})
			return
		}
		state.Couples = removeCouplesForPlayers(state.Couples, body.A, body.B)
		state.NextIDs.Couple++
		state.Couples = append(state.Couples, Couple{ID: state.NextIDs.Couple, A: body.A, B: body.B})
		syncNewCouple(&state, body.A, body.B)
		a.respondSavedWithActivity(w, r, state, "add_couple", "couple", strconv.Itoa(state.NextIDs.Couple), map[string]any{"a": body.A, "b": body.B})
	case r.Method == http.MethodGet && action == "couples":
		if r.URL.Query().Get("all") == "1" || r.URL.Query().Get("all") == "true" {
			writeJSON(w, http.StatusOK, map[string]any{"items": state.Couples, "total": len(state.Couples), "page": 1, "pageSize": len(state.Couples)})
			return
		}
		paged, page, pageSize := paginate(state.Couples, r)
		writeJSON(w, http.StatusOK, map[string]any{"items": paged, "total": len(state.Couples), "page": page, "pageSize": pageSize})
	case r.Method == http.MethodDelete && action == "couples" && len(parts) >= 3:
		coupleID, _ := strconv.Atoi(parts[2])
		state.Couples = slices.DeleteFunc(state.Couples, func(c Couple) bool { return c.ID == coupleID })
		a.respondSavedWithActivity(w, r, state, "delete_couple", "couple", strconv.Itoa(coupleID), map[string]any{})
	case r.Method == http.MethodPost && action == "random":
		if err := randomMatch(&state); err != nil {
			writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
			return
		}
		a.respondSavedWithActivity(w, r, state, "random_matches", "session", state.Session.ID, map[string]any{"pending": len(state.Pending)})
	case r.Method == http.MethodPost && action == "pending" && len(parts) == 2:
		var body Match
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "ข้อมูลทีมไม่ถูกต้อง"})
			return
		}
		created, err := createManualPendingMatch(&state, body)
		if err != nil {
			writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
			return
		}
		a.respondSavedWithActivity(w, r, state, "create_manual_match", "match", strconv.Itoa(created.ID), map[string]any{
			"a1": created.A1, "a2": created.A2, "b1": created.B1, "b2": created.B2, "level": created.Level,
		})
	case r.Method == http.MethodPost && action == "pending" && len(parts) >= 4 && parts[3] == "confirm":
		matchID, _ := strconv.Atoi(parts[2])
		if !confirmPendingMatch(&state, matchID) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "match not found"})
			return
		}
		a.respondSavedWithActivity(w, r, state, "confirm_pending_match", "match", strconv.Itoa(matchID), map[string]any{})
	case r.Method == http.MethodDelete && action == "pending" && len(parts) >= 3:
		matchID, _ := strconv.Atoi(parts[2])
		if !cancelPendingMatch(&state, matchID) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "match not found"})
			return
		}
		a.respondSavedWithActivity(w, r, state, "cancel_pending_match", "match", strconv.Itoa(matchID), map[string]any{})
	case r.Method == http.MethodGet && action == "coupons":
		busy := map[int]bool{}
		for _, match := range append(append([]Match{}, state.Pending...), state.Queue...) {
			for _, id := range matchPlayers(match) {
				player := playerByID(state.Players, id)
				if player == nil || !player.Libero {
					busy[id] = true
				}
			}
		}
		for _, match := range state.Live {
			for _, id := range matchPlayers(match) {
				player := playerByID(state.Players, id)
				if player == nil || !player.Libero {
					busy[id] = true
				}
			}
		}
		includeNotReady := r.URL.Query().Get("includeNotReady") == "1" || r.URL.Query().Get("includeNotReady") == "true"
		groups := buildPairingGroups(state, busy, !includeNotReady)
		items := []map[string]any{}
		for _, group := range groups {
			names := []string{}
			for _, id := range group.ids {
				for _, player := range state.Players {
					if player.ID == id {
						names = append(names, player.Name)
					}
				}
			}
			pendingCount, queueCount, liveCourts := pairingScheduleForPlayers(state, group.ids)
			items = append(items, map[string]any{
				"ids":          group.ids,
				"name":         strings.Join(names, " + "),
				"level":        group.level,
				"games":        group.games,
				"coupon":       group.coupon,
				"libero":       group.libero,
				"pendingCount": pendingCount,
				"queueCount":   queueCount,
				"liveCourts":   liveCourts,
			})
		}
		search := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("search")))
		if search != "" {
			items = slices.DeleteFunc(slices.Clone(items), func(item map[string]any) bool {
				return !strings.Contains(strings.ToLower(fmt.Sprint(item["name"])), search) && !strings.Contains(fmt.Sprint(item["ids"]), search)
			})
		}
		if r.URL.Query().Get("all") == "1" || r.URL.Query().Get("all") == "true" {
			writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": len(items), "page": 1, "pageSize": len(items)})
			return
		}
		paged, page, pageSize := paginate(items, r)
		writeJSON(w, http.StatusOK, map[string]any{"items": paged, "total": len(items), "page": page, "pageSize": pageSize})
	case r.Method == http.MethodPost && action == "queue" && len(parts) >= 4 && parts[3] == "announce":
		matchID, _ := strconv.Atoi(parts[2])
		var body struct {
			Court  string `json:"court"`
			Synced bool   `json:"synced"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		body.Court = strings.TrimSpace(body.Court)
		if body.Court == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "court is required"})
			return
		}
		var slots []int
		for _, match := range state.Queue {
			if match.ID == matchID {
				slots = []int{match.A1, match.A2, match.B1, match.B2}
				break
			}
		}
		if slots == nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "match not found"})
			return
		}
		announcement, err := a.recordQueueAnnouncement(r.Context(), state.Session.ID, matchID, body.Court, slots, body.Synced)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if user, ok := a.currentAdmin(r.Context(), r); ok {
			a.insertActivityLog(r.Context(), "admin", user.ID, "announce_queued_match", "match", strconv.Itoa(matchID), map[string]any{"sessionId": state.Session.ID, "court": body.Court})
		}
		writeJSON(w, http.StatusOK, map[string]any{"queueAnnouncement": announcement})
	case r.Method == http.MethodPost && action == "queue" && len(parts) >= 4 && parts[3] == "start":
		matchID, _ := strconv.Atoi(parts[2])
		var body struct {
			Court   string `json:"court"`
			BrandID string `json:"brandId"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body.Court == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "court is required"})
			return
		}
		if conflicts := queuedMatchLiveConflicts(state, matchID); len(conflicts) > 0 {
			playerIDs := make([]int, 0, len(conflicts))
			playerNames := make([]string, 0, len(conflicts))
			details := make([]string, 0, len(conflicts))
			for _, conflict := range conflicts {
				playerIDs = append(playerIDs, conflict.PlayerID)
				playerNames = append(playerNames, conflict.PlayerName)
				details = append(details, fmt.Sprintf("%sกำลังเล่น%s", conflict.PlayerName, conflict.Court))
			}
			writeJSON(w, http.StatusConflict, map[string]any{
				"code":        "PLAYER_STILL_LIVE",
				"error":       "ยังเริ่มเกมไม่ได้: " + strings.Join(details, ", "),
				"playerIds":   playerIDs,
				"playerNames": playerNames,
			})
			return
		}
		brandID := selectableShuttleBrandID(state, body.BrandID)
		if brandID == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "shuttle brand is required"})
			return
		}
		if !startMatch(&state, matchID, body.Court, brandID) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "match not found"})
			return
		}
		a.respondSavedWithActivity(w, r, state, "start_match", "match", strconv.Itoa(matchID), map[string]any{"court": body.Court, "brandId": brandID})
	case r.Method == http.MethodDelete && action == "queue" && len(parts) >= 3:
		matchID, _ := strconv.Atoi(parts[2])
		if !cancelQueuedMatch(&state, matchID) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "match not found"})
			return
		}
		a.respondSavedWithActivity(w, r, state, "cancel_queued_match", "match", strconv.Itoa(matchID), map[string]any{})
	case r.Method == http.MethodPatch && action == "live" && len(parts) >= 4 && parts[3] == "shuttles":
		matchID, _ := strconv.Atoi(parts[2])
		var body struct {
			Delta   int    `json:"delta"`
			BrandID string `json:"brandId"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		brandID := selectableShuttleBrandID(state, body.BrandID)
		adjustShuttles(&state, matchID, body.Delta, brandID)
		a.respondSavedWithActivity(w, r, state, "adjust_match_shuttles", "match", strconv.Itoa(matchID), map[string]any{"delta": body.Delta, "brandId": brandID})
	case r.Method == http.MethodPost && action == "live" && len(parts) >= 5 && parts[3] == "shuttles" && parts[4] == "return":
		matchID, _ := strconv.Atoi(parts[2])
		number, ok := returnLatestShuttle(&state, matchID)
		if !ok {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "match must have more than one shuttle"})
			return
		}
		a.respondSavedWithActivity(w, r, state, "return_match_shuttle", "match", strconv.Itoa(matchID), map[string]any{"shuttleNumber": number})
	case r.Method == http.MethodPost && action == "live" && len(parts) >= 4 && (parts[3] == "finish" || parts[3] == "cancel"):
		matchID, _ := strconv.Atoi(parts[2])
		var body struct {
			Note            string       `json:"note"`
			Winner          string       `json:"winner"`
			Scores          []MatchScore `json:"scores"`
			ShuttleReturned bool         `json:"shuttleReturned"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		found, resultErr := closeLiveWithScores(&state, matchID, parts[3] == "cancel", body.Note, body.Winner, body.Scores, body.ShuttleReturned)
		if resultErr != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": resultErr.Error()})
			return
		}
		if !found {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "match not found"})
			return
		}
		actionName := "finish_match"
		if parts[3] == "cancel" {
			actionName = "cancel_live_match"
		}
		a.respondSavedWithActivity(w, r, state, actionName, "match", strconv.Itoa(matchID), map[string]any{"winner": body.Winner, "scores": body.Scores, "note": body.Note, "shuttleReturned": body.ShuttleReturned})
	case r.Method == http.MethodPatch && action == "history" && len(parts) >= 3:
		matchID, _ := strconv.Atoi(parts[2])
		var body struct {
			Winner string        `json:"winner"`
			Scores *[]MatchScore `json:"scores"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		found, resultErr := updateHistoryResult(&state, matchID, body.Winner, body.Scores)
		if resultErr != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": resultErr.Error()})
			return
		}
		if !found {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "match not found"})
			return
		}
		a.respondSavedWithActivity(w, r, state, "update_history_result", "match", strconv.Itoa(matchID), map[string]any{"winner": body.Winner, "scores": body.Scores})
	default:
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
	}
}

func (a *app) writeSessionPlayersPage(w http.ResponseWriter, r *http.Request, sessionID string) {
	page, pageSize, offset := paginationParams(r, 20, 100)
	search := strings.TrimSpace(r.URL.Query().Get("search"))
	pattern := "%" + search + "%"
	var total int
	if err := a.db.QueryRowContext(r.Context(), `select count(*) from players where session_id=$1 and ($2='' or name ilike $3 or cast(id as text) ilike $3)`, sessionID, search, pattern).Scan(&total); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	rows, err := a.db.QueryContext(r.Context(), `select p.id,p.name,p.games,p.wins,p.draws,p.losses,p.shuttles,p.paid,p.active,p.level,p.coupon,p.libero,p.club_member,coalesce(p.member_id,ba.member_id,''),coalesce(mem.avatar_version,0),coalesce(p.member_type_id,''),coalesce(mt.name,''),coalesce(p.billing_account_id,''),p.wait_started_at,p.settled_amount_satang,p.withdrawn_at,p.withdrawn_by,p.withdrawal_note from players p left join member_types mt on mt.id=p.member_type_id left join billing_accounts ba on ba.id=p.billing_account_id left join members mem on mem.id=coalesce(p.member_id,ba.member_id) and mem.deleted_at is null where p.session_id=$1 and ($2='' or p.name ilike $3 or cast(p.id as text) ilike $3) order by p.id limit $4 offset $5`, sessionID, search, pattern, pageSize, offset)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	defer rows.Close()
	items := []Player{}
	for rows.Next() {
		var item Player
		var avatarVersion int64
		var wait, withdrawnAt sql.NullTime
		if err = rows.Scan(&item.ID, &item.Name, &item.Games, &item.Wins, &item.Draws, &item.Losses, &item.Shuttles, &item.Paid, &item.Active, &item.Level, &item.Coupon, &item.Libero, &item.ClubMember, &item.MemberID, &avatarVersion, &item.MemberTypeID, &item.MemberTypeName, &item.BillingAccountID, &wait, &item.SettledAmountSatang, &withdrawnAt, &item.WithdrawnBy, &item.WithdrawalNote); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		item.AvatarURL = memberAvatarURL(item.MemberID, avatarVersion)
		if wait.Valid {
			item.WaitStartedAt = wait.Time.UTC().Format(time.RFC3339)
		}
		if withdrawnAt.Valid {
			item.Withdrawn = true
			item.WithdrawnAt = withdrawnAt.Time.UTC().Format(time.RFC3339)
		}
		items = append(items, item)
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "pagination": paginationPayload(page, pageSize, total), "total": total, "page": page, "pageSize": pageSize})
}

func (a *app) writeSessionHistoryPage(w http.ResponseWriter, r *http.Request, sessionID string) {
	page, pageSize, offset := paginationParams(r, 20, 100)
	search := strings.TrimSpace(r.URL.Query().Get("search"))
	pattern := "%" + search + "%"
	filter := `m.session_id=$1 and m.phase='history' and ($2='' or m.court ilike $3 or m.level ilike $3 or m.note ilike $3 or exists(select 1 from players fp where fp.session_id=m.session_id and fp.id in (m.a1,m.a2,m.b1,m.b2) and fp.name ilike $3))`
	var total int
	if err := a.db.QueryRowContext(r.Context(), `select count(*) from matches m where `+filter, sessionID, search, pattern).Scan(&total); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	rows, err := a.db.QueryContext(r.Context(), `select m.id,m.court,m.level,m.a1,m.a2,m.b1,m.b2,m.shuttles,m.winner,m.scores,m.shuttle_sequence,m.shuttle_sequence_items,m.shuttle_returned,m.returned_shuttle_brand_id,m.returned_shuttle_number,m.status,m.started_at,m.ended_at,m.note,m.shuttle_pricing_mode,m.shuttle_price_snapshot,m.legacy_shuttle_fee,m.pairing_pattern from matches m where `+filter+` order by m.id desc limit $4 offset $5`, sessionID, search, pattern, pageSize, offset)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	history := []Match{}
	for rows.Next() {
		var item Match
		var scoresRaw, seqItemsRaw, priceRaw []byte
		if err = rows.Scan(&item.ID, &item.Court, &item.Level, &item.A1, &item.A2, &item.B1, &item.B2, &item.Shuttles, &item.Winner, &scoresRaw, &item.ShuttleSeq, &seqItemsRaw, &item.ShuttleReturned, &item.ReturnedShuttleBrandID, &item.ReturnedShuttleNumber, &item.Status, &item.StartedAt, &item.EndedAt, &item.Note, &item.ShuttlePricingMode, &priceRaw, &item.LegacyShuttleFee, &item.PairingPattern); err != nil {
			rows.Close()
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		_ = json.Unmarshal(scoresRaw, &item.Scores)
		_ = json.Unmarshal(seqItemsRaw, &item.ShuttleSeqItems)
		_ = json.Unmarshal(priceRaw, &item.ShuttlePriceSnapshot)
		item.PairingPattern = normalizedPairingPattern(item.PairingPattern)
		history = append(history, item)
	}
	rows.Close()
	playerRows, err := a.db.QueryContext(r.Context(), `with selected as (select m.a1,m.a2,m.b1,m.b2 from matches m where `+filter+` order by m.id desc limit $4 offset $5) select distinct p.id,p.name,p.games,p.wins,p.draws,p.losses,p.shuttles,p.paid,p.active,p.level,p.coupon,p.libero,p.club_member,coalesce(p.member_id,ba.member_id,''),coalesce(mem.avatar_version,0),coalesce(p.member_type_id,''),coalesce(mt.name,''),coalesce(p.billing_account_id,''),p.wait_started_at,p.settled_amount_satang,p.withdrawn_at,p.withdrawn_by,p.withdrawal_note from selected s join players p on p.session_id=$1 and p.id in(s.a1,s.a2,s.b1,s.b2) left join member_types mt on mt.id=p.member_type_id left join billing_accounts ba on ba.id=p.billing_account_id left join members mem on mem.id=coalesce(p.member_id,ba.member_id) and mem.deleted_at is null order by p.id`, sessionID, search, pattern, pageSize, offset)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	defer playerRows.Close()
	players := []Player{}
	for playerRows.Next() {
		var item Player
		var avatarVersion int64
		var wait, withdrawnAt sql.NullTime
		if err = playerRows.Scan(&item.ID, &item.Name, &item.Games, &item.Wins, &item.Draws, &item.Losses, &item.Shuttles, &item.Paid, &item.Active, &item.Level, &item.Coupon, &item.Libero, &item.ClubMember, &item.MemberID, &avatarVersion, &item.MemberTypeID, &item.MemberTypeName, &item.BillingAccountID, &wait, &item.SettledAmountSatang, &withdrawnAt, &item.WithdrawnBy, &item.WithdrawalNote); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		item.AvatarURL = memberAvatarURL(item.MemberID, avatarVersion)
		if withdrawnAt.Valid {
			item.Withdrawn = true
			item.WithdrawnAt = withdrawnAt.Time.UTC().Format(time.RFC3339)
		}
		players = append(players, item)
	}
	writeJSON(w, http.StatusOK, map[string]any{"history": history, "players": players, "pagination": paginationPayload(page, pageSize, total), "total": total, "page": page, "pageSize": pageSize})
}

func (a *app) respondSaved(w http.ResponseWriter, r *http.Request, state SessionState) {
	if err := a.saveStateResolved(r.Context(), &state); err != nil {
		a.writeStateSaveError(w, err)
		return
	}
	refreshPlayerOutstandingAmounts(&state)
	writeJSON(w, http.StatusOK, state)
}

func (a *app) respondSavedWithActivity(w http.ResponseWriter, r *http.Request, state SessionState, action, targetType, targetID string, details map[string]any) {
	if err := a.saveStateResolved(r.Context(), &state); err != nil {
		a.writeStateSaveError(w, err)
		return
	}
	refreshPlayerOutstandingAmounts(&state)
	if user, ok := a.currentAdmin(r.Context(), r); ok {
		if details == nil {
			details = map[string]any{}
		}
		details["sessionId"] = state.Session.ID
		details["sessionName"] = state.Session.Name
		a.insertActivityLog(r.Context(), "admin", user.ID, action, targetType, targetID, details)
		if action == "toggle_player_paid" {
			paymentMethod, _ := details["paymentMethod"].(string)
			if paymentMethod != "promptpay" {
				paymentMethod = "cash"
			}
			playerID, _ := strconv.Atoi(targetID)
			for _, player := range state.Players {
				if player.ID != playerID {
					continue
				}
				summary := playerPaymentSummary(state, player)
				amountSatang, _ := details["paymentAmountSatang"].(int64)
				if amountSatang == 0 && !player.Paid {
					amountSatang = summary.FullTotalSatang
				}
				amount := int((amountSatang + 99) / 100)
				if isLiveShare(state) {
					amount = int((amountSatang + 99) / 100)
				}
				var memberID any
				if player.MemberID != "" {
					memberID = player.MemberID
				}
				snapshot, _ := json.Marshal(map[string]any{"shuttleReport": memberSalesShuttleSnapshot(state, player.ID), "items": summary.Items})
				_, _ = a.db.ExecContext(r.Context(), `insert into player_payment_events (session_id,player_id,member_id,paid,amount_thb,amount_satang,payment_method,actor_id,sales_snapshot) values ($1,$2,$3,$4,$5,$6,$7,$8,$9)`, state.Session.ID, player.ID, memberID, player.Paid, amount, amountSatang, paymentMethod, user.ID, snapshot)
				break
			}
		}
	}
	if compactMatchView(r) {
		writeJSON(w, http.StatusOK, matchMutationResponse(r, state))
		return
	}
	writeJSON(w, http.StatusOK, state)
}

func sessionOperationalPayload(state SessionState) map[string]any {
	amounts := sessionPaymentAmounts(state)
	costs := map[int]int64{}
	for _, player := range state.Players {
		if player.Active {
			costs[player.ID] = amounts[player.ID].FullTotalSatang
		}
	}
	historyPlayers := map[int]bool{}
	historyCourts, historyLevels := map[string]bool{}, map[string]bool{}
	for _, match := range state.History {
		for _, id := range matchPlayers(match) {
			historyPlayers[id] = true
		}
		if match.Court != "" && match.Court != "-" {
			historyCourts[match.Court] = true
		}
		if match.Level != "" {
			historyLevels[match.Level] = true
		}
	}
	return map[string]any{
		"version": state.Version, "session": state.Session, "settings": state.Settings,
		"players": state.Players, "memberTypes": state.MemberTypes, "couples": state.Couples,
		"returnedShuttles": state.ReturnedShuttles, "pending": state.Pending, "queue": state.Queue,
		"live": state.Live, "liveShare": state.LiveShare, "queueAnnouncement": state.QueueAnnouncement,
		"nextIds": state.NextIDs, "updatedAt": state.UpdatedAt,
		"playerCosts": costs, "historyPlayers": historyPlayers, "historyCourts": historyCourts, "historyLevels": historyLevels,
	}
}

func (a *app) writeStateSaveError(w http.ResponseWriter, err error) {
	if errors.Is(err, errSessionVersionConflict) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "ข้อมูล Session ถูกแก้ไขจากแท็บอื่น กรุณารีเฟรชก่อนทำรายการอีกครั้ง", "code": "SESSION_VERSION_CONFLICT"})
		return
	}
	var stockErr *shuttleStockError
	if errors.As(err, &stockErr) {
		writeJSON(w, http.StatusConflict, map[string]any{
			"error": stockErr.Error(), "code": stockErr.Code, "productId": stockErr.ProductID,
			"productName": stockErr.ProductName, "availableQuantity": stockErr.AvailableQuantity,
		})
		return
	}
	writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
}

type matchShuttleStockKey struct {
	MatchID int
	BrandID string
	Number  int
}

type matchShuttleStockUsage struct {
	ID              int64
	ProductID       string
	Location        string
	UnitPriceSatang int64
	PriceSource     string
	ProductName     string
	ProductSKU      string
}

type shuttleStockError struct {
	Code              string
	ProductID         string
	ProductName       string
	AvailableQuantity int
}

func (e *shuttleStockError) Error() string {
	name := strings.TrimSpace(e.ProductName)
	if name == "" {
		name = strings.TrimSpace(e.ProductID)
	}
	switch e.Code {
	case "POS_SHUTTLE_PRODUCT_INACTIVE":
		return fmt.Sprintf("สินค้า POS %s ที่เชื่อมกับลูกแบดถูกปิดใช้งาน", name)
	case "POS_SHUTTLE_TRACKING_DISABLED":
		return fmt.Sprintf("สินค้า POS %s ที่เชื่อมกับลูกแบดไม่ได้เปิดติดตามสต็อก", name)
	case "POS_SHUTTLE_PRODUCT_NOT_FOUND":
		return fmt.Sprintf("ไม่พบสินค้า POS %s ที่เชื่อมกับลูกแบด", name)
	default:
		return fmt.Sprintf("สต็อกลูกแบดใน POS ไม่เพียงพอสำหรับ %s (คงเหลือ %d)", name, e.AvailableQuantity)
	}
}

type desiredMatchShuttle struct {
	ProductID string
	Live      bool
	Item      *ShuttleSeqItem
	Match     *Match
}

func copyShuttlePriceSnapshot(target *ShuttleSeqItem, source ShuttleSeqItem) {
	target.UnitPriceSatang = source.UnitPriceSatang
	target.PriceSource = source.PriceSource
	target.POSProductID = source.POSProductID
	target.ProductName = source.ProductName
	target.ProductSKU = source.ProductSKU
}

func (a *app) sessionShuttleStockAvailability(ctx context.Context, adminID string, brands []ShuttleBrand) []ShuttleStockAvailability {
	location := "primary"
	_ = a.db.QueryRowContext(ctx, `select case when secondary_stock_enabled then sale_stock_location else 'primary' end from pos_settings where admin_id=$1`, adminID).Scan(&location)
	if !validStockLocation(location) {
		location = "primary"
	}
	items := make([]ShuttleStockAvailability, 0, len(brands))
	for _, brand := range brands {
		item := ShuttleStockAvailability{BrandID: normalizedBrandID(brand.ID), ProductID: strings.TrimSpace(brand.POSProductID), StockLocation: location, Selectable: true}
		item.Linked = item.ProductID != ""
		if !item.Linked {
			items = append(items, item)
			continue
		}
		var primaryStock, secondaryStock int
		var active, available, trackStock bool
		err := a.db.QueryRowContext(ctx, `select name,sku,stock_quantity,secondary_stock_quantity,active,deleted_at is null,track_stock from pos_products where id=$1 and admin_id=$2`, item.ProductID, adminID).Scan(&item.ProductName, &item.ProductSKU, &primaryStock, &secondaryStock, &active, &available, &trackStock)
		if errors.Is(err, sql.ErrNoRows) || !available {
			item.Selectable, item.Code = false, "POS_SHUTTLE_PRODUCT_NOT_FOUND"
		} else if err != nil {
			item.Selectable, item.Code = false, "POS_SHUTTLE_AVAILABILITY_UNAVAILABLE"
		} else if !active {
			item.Selectable, item.Code = false, "POS_SHUTTLE_PRODUCT_INACTIVE"
		} else if !trackStock {
			item.Selectable, item.Code = false, "POS_SHUTTLE_TRACKING_DISABLED"
		} else {
			item.AvailableQuantity = primaryStock
			if location == "secondary" {
				item.AvailableQuantity = secondaryStock
			}
			if item.AvailableQuantity < 1 {
				item.Selectable, item.Code = false, "POS_SHUTTLE_OUT_OF_STOCK"
			}
		}
		items = append(items, item)
	}
	return items
}

func (a *app) syncMatchShuttleStockTx(ctx context.Context, tx *sql.Tx, adminID string, state *SessionState) error {
	if adminID == "" {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `select pg_advisory_xact_lock(hashtextextended($1,0))`, "match-shuttle-stock:"+state.Session.ID); err != nil {
		return err
	}
	brandProducts := map[string]string{}
	for _, brand := range state.Settings.ShuttleBrands {
		if strings.TrimSpace(brand.POSProductID) != "" {
			brandProducts[normalizedBrandID(brand.ID)] = strings.TrimSpace(brand.POSProductID)
		}
	}

	// Price fields are server-owned. Recover committed snapshots before applying
	// the incoming state so an older browser tab cannot erase or rewrite them.
	committedSnapshots := map[matchShuttleStockKey]ShuttleSeqItem{}
	committedRows, err := tx.QueryContext(ctx, `select id,shuttle_sequence_items from matches where session_id=$1`, state.Session.ID)
	if err != nil {
		return err
	}
	for committedRows.Next() {
		var matchID int
		var raw []byte
		if err = committedRows.Scan(&matchID, &raw); err != nil {
			committedRows.Close()
			return err
		}
		var items []ShuttleSeqItem
		_ = json.Unmarshal(raw, &items)
		for _, item := range items {
			if item.Number > 0 && item.PriceSource != "" {
				key := matchShuttleStockKey{MatchID: matchID, BrandID: normalizedBrandID(item.BrandID), Number: item.Number}
				committedSnapshots[key] = item
			}
		}
	}
	committedRows.Close()

	desired := map[matchShuttleStockKey]desiredMatchShuttle{}
	collect := func(matches []Match, live bool) {
		for matchIndex := range matches {
			match := &matches[matchIndex]
			if isCancelledMatch(*match) && match.ShuttleReturned {
				continue
			}
			match.ShuttleSeqItems = normalizedShuttleSeqItems(*match, *state)
			for itemIndex := range match.ShuttleSeqItems {
				item := &match.ShuttleSeqItems[itemIndex]
				key := matchShuttleStockKey{MatchID: match.ID, BrandID: normalizedBrandID(item.BrandID), Number: item.Number}
				if committed, ok := committedSnapshots[key]; ok {
					copyShuttlePriceSnapshot(item, committed)
				}
				desired[key] = desiredMatchShuttle{ProductID: brandProducts[key.BrandID], Live: live, Item: item, Match: match}
			}
		}
	}
	collect(state.Live, true)
	collect(state.History, false)

	existing := map[matchShuttleStockKey]matchShuttleStockUsage{}
	rows, err := tx.QueryContext(ctx, `select id,match_id,brand_id,shuttle_number,product_id,stock_location,unit_price_satang,price_source,product_name,product_sku from match_shuttle_stock_usage where session_id=$1 and active for update`, state.Session.ID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var usage matchShuttleStockUsage
		var key matchShuttleStockKey
		if err = rows.Scan(&usage.ID, &key.MatchID, &key.BrandID, &key.Number, &usage.ProductID, &usage.Location, &usage.UnitPriceSatang, &usage.PriceSource, &usage.ProductName, &usage.ProductSKU); err != nil {
			rows.Close()
			return err
		}
		existing[key] = usage
	}
	rows.Close()
	location := "primary"
	_ = tx.QueryRowContext(ctx, `select case when secondary_stock_enabled then sale_stock_location else 'primary' end from pos_settings where admin_id=$1`, adminID).Scan(&location)
	if !validStockLocation(location) {
		location = "primary"
	}
	for key, wanted := range desired {
		if usage, already := existing[key]; already {
			if usage.PriceSource != "" {
				copyShuttlePriceSnapshot(wanted.Item, ShuttleSeqItem{UnitPriceSatang: usage.UnitPriceSatang, PriceSource: usage.PriceSource, POSProductID: usage.ProductID, ProductName: usage.ProductName, ProductSKU: usage.ProductSKU})
			}
			delete(existing, key)
			continue
		}
		if !wanted.Live {
			if wanted.Item.PriceSource == "" {
				wanted.Item.UnitPriceSatang = shuttleItemPriceSatang(*state, *wanted.Match, *wanted.Item)
				wanted.Item.PriceSource = "legacy"
			}
			continue
		}
		if wanted.ProductID == "" {
			if wanted.Item.PriceSource == "" {
				wanted.Item.UnitPriceSatang = shuttleBrandPriceSatang(*state, key.BrandID)
				wanted.Item.PriceSource = "match"
			}
			continue
		}
		var productName, productSKU string
		var unitPrice, unitCost int64
		var primaryStock, secondaryStock int
		var active, available, trackStock bool
		err = tx.QueryRowContext(ctx, `select name,sku,price_satang,cost_satang,stock_quantity,secondary_stock_quantity,active,deleted_at is null,track_stock from pos_products where id=$1 and admin_id=$2 for update`, wanted.ProductID, adminID).Scan(&productName, &productSKU, &unitPrice, &unitCost, &primaryStock, &secondaryStock, &active, &available, &trackStock)
		if errors.Is(err, sql.ErrNoRows) {
			return &shuttleStockError{Code: "POS_SHUTTLE_PRODUCT_NOT_FOUND", ProductID: wanted.ProductID}
		}
		if err != nil {
			return err
		}
		if !available {
			return &shuttleStockError{Code: "POS_SHUTTLE_PRODUCT_NOT_FOUND", ProductID: wanted.ProductID, ProductName: productName}
		}
		if !active {
			return &shuttleStockError{Code: "POS_SHUTTLE_PRODUCT_INACTIVE", ProductID: wanted.ProductID, ProductName: productName}
		}
		if !trackStock {
			return &shuttleStockError{Code: "POS_SHUTTLE_TRACKING_DISABLED", ProductID: wanted.ProductID, ProductName: productName}
		}
		stockAvailable := primaryStock
		if location == "secondary" {
			stockAvailable = secondaryStock
		}
		if stockAvailable < 1 {
			return &shuttleStockError{Code: "POS_SHUTTLE_OUT_OF_STOCK", ProductID: wanted.ProductID, ProductName: productName, AvailableQuantity: stockAvailable}
		}
		balance := stockAvailable - 1
		stockColumn := "stock_quantity"
		if location == "secondary" {
			stockColumn = "secondary_stock_quantity"
		}
		if _, err = tx.ExecContext(ctx, `update pos_products set `+stockColumn+`=`+stockColumn+`-1,updated_at=now() where id=$1 and admin_id=$2`, wanted.ProductID, adminID); err != nil {
			return err
		}
		copyShuttlePriceSnapshot(wanted.Item, ShuttleSeqItem{UnitPriceSatang: unitPrice, PriceSource: "pos", POSProductID: wanted.ProductID, ProductName: productName, ProductSKU: productSKU})
		note := fmt.Sprintf("Match %s เกม %d · %s #%d", state.Session.ID, key.MatchID, key.BrandID, key.Number)
		if _, err = tx.ExecContext(ctx, `insert into pos_stock_movements (admin_id,product_id,delta,balance,reason,note,actor_id,actor_type,actor_name,unit_cost_satang,gross_total_satang,net_total_satang,previous_cost_satang,resulting_cost_satang,stock_location) values ($1,$2,-1,$3,'match_use',$4,$5,'system','LiveMatch',$6,$6,$6,$6,$6,$7)`, adminID, wanted.ProductID, balance, note, state.Session.ID, unitCost, location); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `insert into match_shuttle_stock_usage (admin_id,session_id,match_id,brand_id,shuttle_number,product_id,stock_location,unit_price_satang,price_source,product_name,product_sku,unit_cost_satang) values ($1,$2,$3,$4,$5,$6,$7,$8,'pos',$9,$10,$11) on conflict (session_id,match_id,brand_id,shuttle_number) do update set product_id=excluded.product_id,stock_location=excluded.stock_location,unit_price_satang=excluded.unit_price_satang,unit_cost_satang=excluded.unit_cost_satang,price_source=excluded.price_source,product_name=excluded.product_name,product_sku=excluded.product_sku,active=true,returned_at=null`, adminID, state.Session.ID, key.MatchID, key.BrandID, key.Number, wanted.ProductID, location, unitPrice, productName, productSKU, unitCost); err != nil {
			return err
		}
	}
	for key, usage := range existing {
		var balance int
		var unitCost int64
		if usage.Location == "secondary" {
			err = tx.QueryRowContext(ctx, `update pos_products set secondary_stock_quantity=secondary_stock_quantity+1,updated_at=now() where id=$1 and admin_id=$2 returning secondary_stock_quantity,cost_satang`, usage.ProductID, adminID).Scan(&balance, &unitCost)
		} else {
			err = tx.QueryRowContext(ctx, `update pos_products set stock_quantity=stock_quantity+1,updated_at=now() where id=$1 and admin_id=$2 returning stock_quantity,cost_satang`, usage.ProductID, adminID).Scan(&balance, &unitCost)
		}
		if err != nil {
			return err
		}
		note := fmt.Sprintf("คืนจาก Match %s เกม %d · %s #%d", state.Session.ID, key.MatchID, key.BrandID, key.Number)
		if _, err = tx.ExecContext(ctx, `insert into pos_stock_movements (admin_id,product_id,delta,balance,reason,note,actor_id,actor_type,actor_name,unit_cost_satang,gross_total_satang,net_total_satang,previous_cost_satang,resulting_cost_satang,stock_location) values ($1,$2,1,$3,'match_return',$4,$5,'system','LiveMatch',$6,$6,$6,$6,$6,$7)`, adminID, usage.ProductID, balance, note, state.Session.ID, unitCost, usage.Location); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `update match_shuttle_stock_usage set active=false,returned_at=now() where id=$1`, usage.ID); err != nil {
			return err
		}
	}
	return nil
}

func (a *app) saveState(ctx context.Context, state SessionState) error {
	// saveState is reserved for trusted internal/legacy callers that do not carry
	// an HTTP X-Session-Version. Refresh the version before saving and retry one
	// concurrent idempotent write. Request handlers use saveStateResolved and
	// retain strict optimistic-concurrency behaviour.
	var currentVersion int64
	if err := a.db.QueryRowContext(ctx, `select version from sessions where id=$1`, state.Session.ID).Scan(&currentVersion); err == nil {
		state.Version = currentVersion
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if err := a.saveStateResolved(ctx, &state); !errors.Is(err, errSessionVersionConflict) {
		return err
	}
	if err := a.db.QueryRowContext(ctx, `select version from sessions where id=$1`, state.Session.ID).Scan(&state.Version); err != nil {
		return err
	}
	return a.saveStateResolved(ctx, &state)
}

func (a *app) saveStateResolved(ctx context.Context, state *SessionState) error {
	normalizeLiveShareState(state)
	state.UpdatedAt = time.Now().UTC()
	usageStarted := sessionUsageStarted(*state)
	courtNames, err := json.Marshal(state.Settings.CourtNames)
	if err != nil {
		return err
	}
	levels, err := json.Marshal(state.Settings.Levels)
	if err != nil {
		return err
	}
	shuttleBrands, err := json.Marshal(state.Settings.ShuttleBrands)
	if err != nil {
		return err
	}
	memberEntryFees, err := json.Marshal(state.Settings.MemberEntryFees)
	if err != nil {
		return err
	}

	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var currentVersion int64
	versionErr := tx.QueryRowContext(ctx, `select version from sessions where id=$1 for update`, state.Session.ID).Scan(&currentVersion)
	if versionErr != nil && !errors.Is(versionErr, sql.ErrNoRows) {
		return versionErr
	}
	if versionErr == nil && currentVersion != state.Version {
		return errSessionVersionConflict
	}
	nextVersion := int64(1)
	if versionErr == nil {
		nextVersion = currentVersion + 1
	}

	if _, err = tx.ExecContext(ctx, `
		insert into sessions (id, name, session_type, admin_passcode, updated_at, usage_started_at, version)
		values ($1, $2, $3, $4, now(), case when $5 then now() else null end, $6)
		on conflict (id) do update set
			name = excluded.name,
			session_type = excluded.session_type,
			admin_passcode = excluded.admin_passcode,
			updated_at = now(),
			usage_started_at = case when $5 then coalesce(sessions.usage_started_at, now()) else sessions.usage_started_at end,
			version = excluded.version
	`, state.Session.ID, state.Session.Name, sessionType(*state), state.Session.AdminPasscode, usageStarted, nextVersion); err != nil {
		return err
	}
	state.Version = nextVersion

	if _, err = tx.ExecContext(ctx, `
		insert into session_settings (
			session_id, entry_fee, club_entry_fee, member_entry_fees, court_fee_per_hour, shuttle_fee, shuttle_brands, session_fee, court_count, court_names, levels, allow_cross_level, cross_level_range, random_priority, show_payment_on_share, show_total_on_share, show_waiting_on_queue_share, show_wait_time_players, show_wait_time_pairing, show_wait_time_queue, idle_wait_alert_enabled, match_start_animation_enabled, reset_players_after_finish, start_match_with_shuttle, announcement_template, announcement_bell_key, announcement_bell_name, announcement_bell_mime
		)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23, $24, $25, $26, $27, $28)
		on conflict (session_id) do update set
			entry_fee = excluded.entry_fee,
			club_entry_fee = excluded.club_entry_fee,
			member_entry_fees = excluded.member_entry_fees,
			court_fee_per_hour = excluded.court_fee_per_hour,
			shuttle_fee = excluded.shuttle_fee,
			shuttle_brands = excluded.shuttle_brands,
			session_fee = excluded.session_fee,
			court_count = excluded.court_count,
			court_names = excluded.court_names,
			levels = excluded.levels,
			allow_cross_level = excluded.allow_cross_level,
			cross_level_range = excluded.cross_level_range,
			random_priority = excluded.random_priority,
			show_payment_on_share = excluded.show_payment_on_share,
			show_total_on_share = excluded.show_total_on_share,
			show_waiting_on_queue_share = excluded.show_waiting_on_queue_share,
			show_wait_time_players = excluded.show_wait_time_players,
			show_wait_time_pairing = excluded.show_wait_time_pairing,
			show_wait_time_queue = excluded.show_wait_time_queue,
			idle_wait_alert_enabled = excluded.idle_wait_alert_enabled,
			match_start_animation_enabled = excluded.match_start_animation_enabled,
			reset_players_after_finish = excluded.reset_players_after_finish,
			start_match_with_shuttle = excluded.start_match_with_shuttle,
			announcement_template = excluded.announcement_template,
			announcement_bell_key = excluded.announcement_bell_key,
			announcement_bell_name = excluded.announcement_bell_name,
			announcement_bell_mime = excluded.announcement_bell_mime
	`, state.Session.ID, state.Settings.EntryFee, state.Settings.ClubEntryFee, memberEntryFees, state.Settings.CourtFeePerHour, state.Settings.ShuttleFee, shuttleBrands, state.Settings.SessionFee, state.Settings.CourtCount, courtNames, levels, state.Settings.AllowCrossLevel, state.Settings.CrossLevelRange, state.Settings.RandomPriority, state.Settings.ShowPaymentOnShare, state.Settings.ShowTotalOnShare, state.Settings.ShowWaitingOnQueueShare, state.Settings.ShowWaitTimePlayers, state.Settings.ShowWaitTimePairing, state.Settings.ShowWaitTimeQueue, state.Settings.IdleWaitAlertEnabled, state.Settings.MatchStartAnimationEnabled, state.Settings.ResetPlayersAfterFinish, state.Settings.StartMatchWithShuttle, state.Settings.AnnouncementTemplate, state.Settings.AnnouncementBellKey, state.Settings.AnnouncementBellName, state.Settings.AnnouncementBellMIME); err != nil {
		return err
	}

	// A registered member gets a stable billing account as soon as they enter a
	// session, so POS can see the dynamically calculated Match balance without
	// waiting for either payment screen to be opened first.
	var sessionAdminID sql.NullString
	if err = tx.QueryRowContext(ctx, `select admin_id from sessions where id=$1`, state.Session.ID).Scan(&sessionAdminID); err != nil {
		return err
	}
	if sessionAdminID.Valid && sessionAdminID.String != "" {
		for index := range state.Players {
			if state.Players[index].MemberID == "" {
				continue
			}
			// A session player is a historical snapshot and may outlive the central
			// member record. Reuse the account created when the member joined before
			// consulting the active-member directory; otherwise soft-deleting one
			// member would make every later match mutation in the session fail.
			var accountID string
			accountErr := tx.QueryRowContext(ctx, `
				select id from billing_accounts
				where admin_id=$1 and member_id=$2
				order by updated_at desc, id
				limit 1
			`, sessionAdminID.String, state.Players[index].MemberID).Scan(&accountID)
			if errors.Is(accountErr, sql.ErrNoRows) {
				accountID, accountErr = ensureBillingAccountTx(ctx, tx, sessionAdminID.String, "member", state.Players[index].MemberID, "", "")
			}
			if errors.Is(accountErr, sql.ErrNoRows) {
				// Legacy sessions can contain a member link whose directory record was
				// removed before billing accounts existed. Keep the player snapshot and
				// allow operational Match data to be saved without inventing an account.
				continue
			}
			if accountErr != nil {
				return accountErr
			}
			state.Players[index].BillingAccountID = accountID
		}
		if err = a.syncMatchShuttleStockTx(ctx, tx, sessionAdminID.String, state); err != nil {
			return err
		}
	}

	// POS may link a session-local guest to a billing account while another admin tab still
	// holds an older session payload. Preserve that server-owned identity across state saves.
	accountRows, accountErr := tx.QueryContext(ctx, `select id,coalesce(billing_account_id,'') from players where session_id=$1`, state.Session.ID)
	if accountErr != nil {
		return accountErr
	}
	existingAccounts := map[int]string{}
	for accountRows.Next() {
		var playerID int
		var accountID string
		if err = accountRows.Scan(&playerID, &accountID); err != nil {
			accountRows.Close()
			return err
		}
		existingAccounts[playerID] = accountID
	}
	accountRows.Close()
	for index := range state.Players {
		if state.Players[index].BillingAccountID == "" {
			state.Players[index].BillingAccountID = existingAccounts[state.Players[index].ID]
		}
	}

	pairingRows, pairingErr := tx.QueryContext(ctx, `select id,pairing_pattern from matches where session_id=$1`, state.Session.ID)
	if pairingErr != nil {
		return pairingErr
	}
	existingPairingPatterns := map[int]string{}
	for pairingRows.Next() {
		var matchID int
		var pattern string
		if err = pairingRows.Scan(&matchID, &pattern); err != nil {
			pairingRows.Close()
			return err
		}
		existingPairingPatterns[matchID] = normalizedPairingPattern(pattern)
	}
	if err = pairingRows.Close(); err != nil {
		return err
	}
	preservePairingPatterns := func(matches []Match) {
		for index := range matches {
			if matches[index].PairingPattern == "" {
				matches[index].PairingPattern = existingPairingPatterns[matches[index].ID]
			}
			matches[index].PairingPattern = normalizedPairingPattern(matches[index].PairingPattern)
		}
	}
	preservePairingPatterns(state.Pending)
	preservePairingPatterns(state.Queue)
	preservePairingPatterns(state.Live)
	preservePairingPatterns(state.History)

	for _, table := range []string{"players", "couples", "matches", "live_share_hours", "returned_shuttles"} {
		if _, err = tx.ExecContext(ctx, "delete from "+table+" where session_id = $1", state.Session.ID); err != nil {
			return err
		}
	}

	for _, player := range state.Players {
		if _, err = tx.ExecContext(ctx, `
			insert into players (session_id, id, name, games, wins, draws, losses, shuttles, paid, active, level, coupon, libero, club_member, member_id, member_type_id, billing_account_id, wait_started_at, settled_amount_satang, withdrawn_at, withdrawn_by, withdrawal_note)
			values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, nullif($15, ''), nullif($16, ''), nullif($17, ''), nullif($18, '')::timestamptz, $19, nullif($20, '')::timestamptz, $21, $22)
		`, state.Session.ID, player.ID, player.Name, player.Games, player.Wins, player.Draws, player.Losses, player.Shuttles, player.Paid, player.Active, player.Level, player.Coupon, player.Libero, player.ClubMember, player.MemberID, player.MemberTypeID, player.BillingAccountID, player.WaitStartedAt, player.SettledAmountSatang, player.WithdrawnAt, player.WithdrawnBy, player.WithdrawalNote); err != nil {
			return err
		}
	}

	for _, couple := range state.Couples {
		if _, err = tx.ExecContext(ctx, `
			insert into couples (session_id, id, player_a, player_b)
			values ($1, $2, $3, $4)
		`, state.Session.ID, couple.ID, couple.A, couple.B); err != nil {
			return err
		}
	}
	for _, number := range state.ReturnedShuttles {
		if _, err = tx.ExecContext(ctx, `
			insert into returned_shuttles (session_id, brand_id, shuttle_number)
			values ($1, $2, $3)
		`, state.Session.ID, normalizedBrandID(number.BrandID), number.Number); err != nil {
			return err
		}
	}

	insertMatch := func(phase string, match Match) error {
		seqItems, err := json.Marshal(normalizedShuttleSeqItems(match, *state))
		if err != nil {
			return err
		}
		priceSnapshot, err := json.Marshal(match.ShuttlePriceSnapshot)
		if err != nil {
			return err
		}
		scores, err := json.Marshal(match.Scores)
		if err != nil {
			return err
		}
		pricingMode := match.ShuttlePricingMode
		if pricingMode == "" {
			pricingMode = shuttlePricingLegacy
		}
		pairingPattern := normalizedPairingPattern(match.PairingPattern)
		_, err = tx.ExecContext(ctx, `
			insert into matches (
				session_id, id, phase, court, level, a1, a2, b1, b2, shuttles, winner, scores, shuttle_sequence, shuttle_sequence_items, shuttle_returned, returned_shuttle_brand_id, returned_shuttle_number, status, started_at, ended_at, note, shuttle_pricing_mode, shuttle_price_snapshot, legacy_shuttle_fee, pairing_pattern,finished_on
			)
			values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23, $24, $25,$26)
		`, state.Session.ID, match.ID, phase, match.Court, match.Level, match.A1, match.A2, match.B1, match.B2, match.Shuttles, match.Winner, scores, match.ShuttleSeq, seqItems, match.ShuttleReturned, match.ReturnedShuttleBrandID, match.ReturnedShuttleNumber, match.Status, match.StartedAt, match.EndedAt, match.Note, pricingMode, priceSnapshot, match.LegacyShuttleFee, pairingPattern, match.FinishedOn)
		return err
	}
	for _, match := range state.Pending {
		if err = insertMatch("pending", match); err != nil {
			return err
		}
	}
	for _, match := range state.Queue {
		if err = insertMatch("queue", match); err != nil {
			return err
		}
	}
	for _, match := range state.Live {
		if err = insertMatch("live", match); err != nil {
			return err
		}
	}
	for _, match := range state.History {
		if err = insertMatch("history", match); err != nil {
			return err
		}
	}
	for target, hours := range state.LiveShare.CourtHours {
		for _, hour := range normalizedHourSet(hours) {
			if _, err = tx.ExecContext(ctx, `
				insert into live_share_hours (session_id, kind, target, hour, quantity)
				values ($1, 'court', $2, $3, 1)
			`, state.Session.ID, target, hour); err != nil {
				return err
			}
		}
	}
	for target, hours := range state.LiveShare.PlayerHours {
		for _, hour := range normalizedHourSet(hours) {
			if _, err = tx.ExecContext(ctx, `
				insert into live_share_hours (session_id, kind, target, hour, quantity)
				values ($1, 'player', $2, $3, 1)
			`, state.Session.ID, target, hour); err != nil {
				return err
			}
		}
	}
	for hour, quantity := range state.LiveShare.ShuttleHours {
		if quantity <= 0 {
			continue
		}
		if _, err = tx.ExecContext(ctx, `
			insert into live_share_hours (session_id, kind, target, hour, quantity)
			values ($1, 'shuttle', 'shuttle', $2, $3)
		`, state.Session.ID, hour, quantity); err != nil {
			return err
		}
	}

	return tx.Commit()
}

func sessionUsageStarted(state SessionState) bool {
	if len(state.Live) > 0 || len(state.History) > 0 {
		return true
	}
	if !isLiveShare(state) {
		return false
	}
	return liveShareCourtHours(state) > 0 || liveSharePlayerHours(state) > 0 || liveShareShuttleCount(state) > 0
}

// Compact billing sync needs only pricing, usage and player identities.
func (a *app) loadMatchRouteState(ctx context.Context, id, action, method string, compact bool) (SessionState, error) {
	if method == http.MethodGet && compact && action == "billing-sync" {
		return a.loadSessionState(ctx, id, false, true)
	}
	return a.loadState(ctx, id)
}

func (a *app) loadState(ctx context.Context, id string) (SessionState, error) {
	return a.loadStateWithPaymentTotals(ctx, id, true)
}

func (a *app) loadStateWithPaymentTotals(ctx context.Context, id string, includePaymentTotals bool) (SessionState, error) {
	return a.loadSessionState(ctx, id, includePaymentTotals, false)
}

// Billing needs player identities, pricing settings and played matches/hours.
// Queue, couples, returned-shuttle inventory and UI announcements are unrelated.
func (a *app) loadSessionState(ctx context.Context, id string, includePaymentTotals, billingOnly bool) (SessionState, error) {
	var name, sessionTypeValue, passcode, adminID string
	var stateVersion int64
	var createdAt, updatedAt time.Time
	if err := a.db.QueryRowContext(ctx, `
		select name, coalesce(session_type, 'liveMatch'), admin_passcode, created_at, updated_at, coalesce(admin_id,''),version from sessions where id = $1
	`, id).Scan(&name, &sessionTypeValue, &passcode, &createdAt, &updatedAt, &adminID, &stateVersion); err != nil {
		return SessionState{}, err
	}

	state := defaultState(id, name, passcode)
	state.Version = stateVersion
	if !billingOnly {
		state.QueueAnnouncement, _ = a.loadQueueAnnouncement(ctx, id)
	}
	state.Session.Type = normalizeSessionType(sessionTypeValue)
	state.Session.Unlocked = true
	state.UpdatedAt = updatedAt
	if adminID != "" {
		if !billingOnly {
			_ = a.db.QueryRowContext(ctx, `select allow_match_guest_entry from admin_users where id=$1`, adminID).Scan(&state.Session.AllowMatchGuestEntry)
		}
		state.MemberTypes, _ = a.memberTypesForAdmin(ctx, adminID, false)
	}
	applySessionValidity(&state, createdAt)

	var courtNamesRaw, levelsRaw, shuttleBrandsRaw, memberEntryFeesRaw []byte
	err := a.db.QueryRowContext(ctx, `
		select entry_fee, club_entry_fee, member_entry_fees, court_fee_per_hour, shuttle_fee, shuttle_brands, session_fee, court_count, court_names, levels, allow_cross_level, cross_level_range, random_priority, show_payment_on_share, show_total_on_share, show_waiting_on_queue_share, show_wait_time_players, show_wait_time_pairing, show_wait_time_queue, idle_wait_alert_enabled, match_start_animation_enabled, reset_players_after_finish, start_match_with_shuttle, announcement_template, announcement_bell_key, announcement_bell_name, announcement_bell_mime
		from session_settings
		where session_id = $1
	`, id).Scan(
		&state.Settings.EntryFee,
		&state.Settings.ClubEntryFee,
		&memberEntryFeesRaw,
		&state.Settings.CourtFeePerHour,
		&state.Settings.ShuttleFee,
		&shuttleBrandsRaw,
		&state.Settings.SessionFee,
		&state.Settings.CourtCount,
		&courtNamesRaw,
		&levelsRaw,
		&state.Settings.AllowCrossLevel,
		&state.Settings.CrossLevelRange,
		&state.Settings.RandomPriority,
		&state.Settings.ShowPaymentOnShare,
		&state.Settings.ShowTotalOnShare,
		&state.Settings.ShowWaitingOnQueueShare,
		&state.Settings.ShowWaitTimePlayers,
		&state.Settings.ShowWaitTimePairing,
		&state.Settings.ShowWaitTimeQueue,
		&state.Settings.IdleWaitAlertEnabled,
		&state.Settings.MatchStartAnimationEnabled,
		&state.Settings.ResetPlayersAfterFinish,
		&state.Settings.StartMatchWithShuttle,
		&state.Settings.AnnouncementTemplate,
		&state.Settings.AnnouncementBellKey,
		&state.Settings.AnnouncementBellName,
		&state.Settings.AnnouncementBellMIME,
	)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return SessionState{}, err
	}
	if len(courtNamesRaw) > 0 {
		_ = json.Unmarshal(courtNamesRaw, &state.Settings.CourtNames)
	}
	if len(levelsRaw) > 0 {
		_ = json.Unmarshal(levelsRaw, &state.Settings.Levels)
	}
	if len(shuttleBrandsRaw) > 0 {
		_ = json.Unmarshal(shuttleBrandsRaw, &state.Settings.ShuttleBrands)
	}
	if len(memberEntryFeesRaw) > 0 {
		_ = json.Unmarshal(memberEntryFeesRaw, &state.Settings.MemberEntryFees)
	}
	normalizeSettings(&state.Settings)
	if adminID != "" {
		if err := a.hydrateLinkedShuttleBrandPrices(ctx, adminID, &state.Settings, false); err != nil {
			return SessionState{}, err
		}
	}
	mergeMemberEntryFees(&state.Settings, state.MemberTypes)
	normalizeLiveShareState(&state)

	rows, err := a.db.QueryContext(ctx, `
		select p.id, p.name, p.games, p.wins, p.draws, p.losses, p.shuttles, p.paid, p.active, p.level, p.coupon, p.libero, p.club_member, coalesce(p.member_id, ba.member_id, ''), coalesce(mem.avatar_version,0), coalesce(p.member_type_id,''), coalesce(mt.name,''), coalesce(p.billing_account_id, ''), p.wait_started_at, p.settled_amount_satang, p.withdrawn_at, p.withdrawn_by, p.withdrawal_note,case when rs.config->>'enabled'='true' and mem.id is not null then `+displayRankSQL+` else '' end,coalesce(rs.config->>'enabled'='true',false)
		from players p
		left join member_types mt on mt.id=p.member_type_id
		left join billing_accounts ba on ba.id=p.billing_account_id
		left join members mem on mem.id=coalesce(p.member_id,ba.member_id) and mem.deleted_at is null
        left join member_rank_settings rs on rs.admin_id=$2 and (mem.admin_id=$2 or mem.id is null)
        left join member_ranks mr on mr.member_id=mem.id and mr.admin_id=rs.admin_id
		where p.session_id = $1
		order by p.id
	`, id, adminID)
	if err != nil {
		return SessionState{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var player Player
		var avatarVersion int64
		var waitStartedAt, withdrawnAt sql.NullTime
		if err := rows.Scan(&player.ID, &player.Name, &player.Games, &player.Wins, &player.Draws, &player.Losses, &player.Shuttles, &player.Paid, &player.Active, &player.Level, &player.Coupon, &player.Libero, &player.ClubMember, &player.MemberID, &avatarVersion, &player.MemberTypeID, &player.MemberTypeName, &player.BillingAccountID, &waitStartedAt, &player.SettledAmountSatang, &withdrawnAt, &player.WithdrawnBy, &player.WithdrawalNote, &player.Rank, &player.RankEnabled); err != nil {
			return SessionState{}, err
		}
		player.AvatarURL = memberAvatarURL(player.MemberID, avatarVersion)
		if waitStartedAt.Valid {
			player.WaitStartedAt = waitStartedAt.Time.UTC().Format(time.RFC3339)
		}
		if withdrawnAt.Valid {
			player.Withdrawn = true
			player.WithdrawnAt = withdrawnAt.Time.UTC().Format(time.RFC3339)
		}
		state.Players = append(state.Players, player)
		if player.ID > state.NextIDs.Player {
			state.NextIDs.Player = player.ID
		}
	}
	if err := rows.Err(); err != nil {
		return SessionState{}, err
	}

	if !billingOnly {
		rows, err = a.db.QueryContext(ctx, `
		select id, player_a, player_b
		from couples
		where session_id = $1
		order by id
	`, id)
		if err != nil {
			return SessionState{}, err
		}
		defer rows.Close()
		for rows.Next() {
			var couple Couple
			if err := rows.Scan(&couple.ID, &couple.A, &couple.B); err != nil {
				return SessionState{}, err
			}
			state.Couples = append(state.Couples, couple)
			if couple.ID > state.NextIDs.Couple {
				state.NextIDs.Couple = couple.ID
			}
		}
		if err := rows.Err(); err != nil {
			return SessionState{}, err
		}

	}

	rows, err = a.db.QueryContext(ctx, `
		select id, phase, court, level, a1, a2, b1, b2, shuttles, winner, scores, shuttle_sequence, shuttle_sequence_items, shuttle_returned, returned_shuttle_brand_id, returned_shuttle_number, status, started_at, ended_at, note, shuttle_pricing_mode, shuttle_price_snapshot, legacy_shuttle_fee, pairing_pattern,finished_on
		from matches
		where session_id = $1 and (not $2 or phase in ('live','history'))
		order by id
	`, id, billingOnly)
	if err != nil {
		return SessionState{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var phase string
		var match Match
		var scoresRaw, seqItemsRaw, priceSnapshotRaw []byte
		if err := rows.Scan(&match.ID, &phase, &match.Court, &match.Level, &match.A1, &match.A2, &match.B1, &match.B2, &match.Shuttles, &match.Winner, &scoresRaw, &match.ShuttleSeq, &seqItemsRaw, &match.ShuttleReturned, &match.ReturnedShuttleBrandID, &match.ReturnedShuttleNumber, &match.Status, &match.StartedAt, &match.EndedAt, &match.Note, &match.ShuttlePricingMode, &priceSnapshotRaw, &match.LegacyShuttleFee, &match.PairingPattern, &match.FinishedOn); err != nil {
			return SessionState{}, err
		}
		if len(seqItemsRaw) > 0 {
			_ = json.Unmarshal(seqItemsRaw, &match.ShuttleSeqItems)
		}
		if len(scoresRaw) > 0 {
			_ = json.Unmarshal(scoresRaw, &match.Scores)
		}
		if len(priceSnapshotRaw) > 0 {
			_ = json.Unmarshal(priceSnapshotRaw, &match.ShuttlePriceSnapshot)
		}
		match.ShuttleSeqItems = normalizedShuttleSeqItems(match, state)
		match.PairingPattern = normalizedPairingPattern(match.PairingPattern)
		switch phase {
		case "pending":
			state.Pending = append(state.Pending, match)
		case "queue":
			state.Queue = append(state.Queue, match)
		case "live":
			state.Live = append(state.Live, match)
		case "history":
			state.History = append(state.History, match)
		}
		if match.ID < 0 && -match.ID > state.NextIDs.Pending {
			state.NextIDs.Pending = -match.ID
		}
		if match.ID > state.NextIDs.Match {
			state.NextIDs.Match = match.ID
		}
	}
	if err := rows.Err(); err != nil {
		return SessionState{}, err
	}
	slices.Reverse(state.History)

	if !billingOnly {
		rows, err = a.db.QueryContext(ctx, `
		select brand_id, shuttle_number
		from returned_shuttles
		where session_id = $1
		order by brand_id, shuttle_number
	`, id)
		if err != nil {
			return SessionState{}, err
		}
		defer rows.Close()
		for rows.Next() {
			var item ReturnedShuttle
			if err := rows.Scan(&item.BrandID, &item.Number); err != nil {
				return SessionState{}, err
			}
			item.BrandID = normalizedBrandID(item.BrandID)
			state.ReturnedShuttles = append(state.ReturnedShuttles, item)
		}
		if err := rows.Err(); err != nil {
			return SessionState{}, err
		}

	}

	if !billingOnly || isLiveShare(state) {
		rows, err = a.db.QueryContext(ctx, `
		select kind, target, hour, quantity
		from live_share_hours
		where session_id = $1
		order by kind, target, hour
	`, id)
		if err != nil {
			return SessionState{}, err
		}
		defer rows.Close()
		for rows.Next() {
			var kind, target string
			var hour, quantity int
			if err := rows.Scan(&kind, &target, &hour, &quantity); err != nil {
				return SessionState{}, err
			}
			switch kind {
			case "court":
				state.LiveShare.CourtHours[target] = append(state.LiveShare.CourtHours[target], hour)
			case "player":
				state.LiveShare.PlayerHours[target] = append(state.LiveShare.PlayerHours[target], hour)
			case "shuttle":
				if quantity > 0 {
					state.LiveShare.ShuttleHours[strconv.Itoa(hour)] = quantity
				}
			}
		}
		if err := rows.Err(); err != nil {
			return SessionState{}, err
		}

	}

	if !billingOnly {
		normalizePlayerWaitState(&state)
	}
	if includePaymentTotals {
		refreshPlayerOutstandingAmounts(&state)
	}
	applySessionReadOnly(&state, createdAt)
	return state, nil
}

func normalizePlayerWaitState(state *SessionState) {
	livePlayers := map[int]bool{}
	for _, match := range state.Live {
		for _, playerID := range matchPlayers(match) {
			livePlayers[playerID] = true
		}
	}
	startedAt := time.Now().UTC().Format(time.RFC3339)
	for i := range state.Players {
		if !livePlayers[state.Players[i].ID] && state.Players[i].WaitStartedAt == "" {
			state.Players[i].WaitStartedAt = startedAt
		}
	}
}

func defaultState(id, name, passcode string) SessionState {
	state := SessionState{
		Tab:   "home",
		Theme: "light",
		Session: SessionInfo{
			ID:            id,
			Name:          name,
			Type:          "liveMatch",
			AdminPasscode: passcode,
			Unlocked:      false,
		},
		Settings: Settings{
			EntryFee:                   120,
			ClubEntryFee:               120,
			MemberEntryFees:            map[string]int{},
			CourtFeePerHour:            150,
			ShuttleFee:                 85,
			ShuttleBrands:              []ShuttleBrand{{ID: defaultShuttleBrandID, Name: defaultShuttleBrandName, Price: 85, Active: true}},
			SessionFee:                 0,
			CourtCount:                 4,
			CourtNames:                 []string{"สนาม 1", "สนาม 2", "สนาม 3", "สนาม 4"},
			Levels:                     []string{"เบา", "กลาง", "หนัก"},
			AllowCrossLevel:            true,
			CrossLevelRange:            1,
			RandomPriority:             "level",
			ShowPaymentOnShare:         true,
			ShowTotalOnShare:           true,
			ShowWaitingOnQueueShare:    false,
			ShowWaitTimePlayers:        true,
			ShowWaitTimePairing:        true,
			ShowWaitTimeQueue:          true,
			IdleWaitAlertEnabled:       true,
			MatchStartAnimationEnabled: true,
			ResetPlayersAfterFinish:    true,
			StartMatchWithShuttle:      true,
			AnnouncementTemplate:       defaultAnnouncementTemplate,
		},
		Players: []Player{},
		Couples: []Couple{},
		Pending: []Match{},
		Queue:   []Match{},
		Live:    []Match{},
		History: []Match{},
		LiveShare: LiveShareHours{
			CourtHours:   map[string][]int{},
			PlayerHours:  map[string][]int{},
			ShuttleHours: map[string]int{},
		},
		NextIDs: NextIDs{Player: 0, Couple: 0, Match: 0, Pending: 0},
	}
	applySessionValidity(&state, time.Now().UTC())
	return state
}

func randomMatch(state *SessionState) error {
	busy := map[int]bool{}
	for _, match := range append(append([]Match{}, state.Pending...), state.Queue...) {
		for _, id := range matchPlayers(match) {
			player := playerByID(state.Players, id)
			if player == nil || !player.Libero {
				busy[id] = true
			}
		}
	}
	for _, match := range state.Live {
		for _, id := range matchPlayers(match) {
			player := playerByID(state.Players, id)
			if player == nil || !player.Libero {
				busy[id] = true
			}
		}
	}

	levelIndex := map[string]int{}
	for i, level := range state.Settings.Levels {
		levelIndex[level] = i
	}

	created := 0
	for {
		groups := buildAvailableGroups(*state, busy)
		selected, level := pickRandomMatch(groups, state.Settings, levelIndex)
		if len(selected) < 4 {
			break
		}

		teams := arrangeTeamsByTeammateHistory(selected, state.Couples, state.History)
		state.NextIDs.Pending++
		state.Pending = append(state.Pending, Match{
			ID:                 -state.NextIDs.Pending,
			Court:              "-",
			Level:              level,
			A1:                 teams[0],
			A2:                 teams[1],
			B1:                 teams[2],
			B2:                 teams[3],
			ShuttlePricingMode: shuttlePricingSplit,
			PairingPattern:     pairingPatternForMatch(Match{A1: teams[0], A2: teams[1], B1: teams[2], B2: teams[3]}, state.Couples),
		})
		for _, id := range selected {
			busy[id] = true
		}
		created++
	}
	if created == 0 {
		return errors.New("ผู้เล่นว่างที่พร้อมสุ่มไม่พอสำหรับจัดคู่")
	}
	return nil
}

func createManualPendingMatch(state *SessionState, requested Match) (Match, error) {
	ids := []int{requested.A1, requested.A2, requested.B1, requested.B2}
	if requested.A1 <= 0 || requested.B1 <= 0 {
		return Match{}, errors.New("กรุณาเลือกผู้เล่น A1 และ B1")
	}
	if (requested.A2 > 0) != (requested.B2 > 0) {
		return Match{}, errors.New("จัดทีมได้เฉพาะ 1 ต่อ 1 หรือ 2 ต่อ 2 เท่านั้น")
	}
	selected := map[int]bool{}
	for _, id := range ids {
		if id <= 0 {
			continue
		}
		if selected[id] {
			return Match{}, errors.New("ผู้เล่นในทีมต้องไม่ซ้ำกัน")
		}
		selected[id] = true
	}

	busy := map[int]bool{}
	for _, match := range append(append([]Match{}, state.Pending...), state.Queue...) {
		for _, id := range matchPlayers(match) {
			player := playerByID(state.Players, id)
			if player == nil || !player.Libero {
				busy[id] = true
			}
		}
	}
	for _, match := range state.Live {
		for _, id := range matchPlayers(match) {
			player := playerByID(state.Players, id)
			if player == nil || !player.Libero {
				busy[id] = true
			}
		}
	}
	for _, id := range ids {
		if id <= 0 {
			continue
		}
		player := playerByID(state.Players, id)
		if player == nil || !player.Active || player.Paid || busy[id] {
			return Match{}, errors.New("มีผู้เล่นที่ไม่ว่างหรือไม่สามารถจัดทีมได้")
		}
	}

	teamByPlayer := map[int]int{
		requested.A1: 0,
		requested.A2: 0,
		requested.B1: 1,
		requested.B2: 1,
	}
	for _, couple := range state.Couples {
		teamA, hasA := teamByPlayer[couple.A]
		teamB, hasB := teamByPlayer[couple.B]
		if hasA != hasB {
			return Match{}, errors.New("คู่ที่กำหนดไว้ต้องถูกเลือกมาด้วยกัน")
		}
		if hasA && teamA != teamB {
			return Match{}, errors.New("คู่ที่กำหนดไว้ต้องอยู่ทีมเดียวกัน")
		}
	}

	level := strings.TrimSpace(requested.Level)
	if level == "" && len(state.Settings.Levels) > 0 {
		level = state.Settings.Levels[0]
	}
	if level == "" || !slices.Contains(state.Settings.Levels, level) {
		return Match{}, errors.New("กรุณาเลือกระดับมือที่ถูกต้อง")
	}

	state.NextIDs.Pending++
	created := Match{
		ID:                 -state.NextIDs.Pending,
		Court:              "-",
		Level:              level,
		A1:                 requested.A1,
		A2:                 requested.A2,
		B1:                 requested.B1,
		B2:                 requested.B2,
		ShuttlePricingMode: shuttlePricingSplit,
		PairingPattern:     manualPairingPatternForMatch(requested),
	}
	state.Pending = append(state.Pending, created)
	return created, nil
}

func manualPairingPatternForMatch(match Match) string {
	players := matchPlayers(match)
	if len(players) == 2 && match.A1 > 0 && match.A2 == 0 && match.B1 > 0 && match.B2 == 0 {
		return pairingPatternOneOne
	}
	if len(players) == 4 && match.A1 > 0 && match.A2 > 0 && match.B1 > 0 && match.B2 > 0 {
		return pairingPatternManualFour
	}
	return pairingPatternLegacyUnknown
}

func normalizedPairingPattern(pattern string) string {
	switch pattern {
	case pairingPatternPairPair, pairingPatternPairTwoSingles, pairingPatternFourSingles, pairingPatternOneOne, pairingPatternManualFour, pairingPatternLegacyUnknown:
		return pattern
	default:
		return pairingPatternLegacyUnknown
	}
}

func pairingPatternForMatch(match Match, couples []Couple) string {
	players := matchPlayers(match)
	if len(players) == 2 && match.A1 > 0 && match.A2 == 0 && match.B1 > 0 && match.B2 == 0 {
		return pairingPatternOneOne
	}
	if len(players) != 4 {
		return pairingPatternLegacyUnknown
	}
	teamByPlayer := map[int]int{
		match.A1: 0,
		match.A2: 0,
		match.B1: 1,
		match.B2: 1,
	}
	pairCount := 0
	for _, couple := range couples {
		teamA, hasA := teamByPlayer[couple.A]
		teamB, hasB := teamByPlayer[couple.B]
		if !hasA || !hasB {
			continue
		}
		if teamA != teamB {
			return pairingPatternLegacyUnknown
		}
		pairCount++
	}
	switch pairCount {
	case 0:
		return pairingPatternFourSingles
	case 1:
		return pairingPatternPairTwoSingles
	case 2:
		return pairingPatternPairPair
	default:
		return pairingPatternLegacyUnknown
	}
}

type group struct {
	ids    []int
	level  string
	games  int
	coupon bool
	libero bool
}

func buildAvailableGroups(state SessionState, busy map[int]bool) []group {
	return buildPairingGroups(state, busy, true)
}

func buildPairingGroups(state SessionState, busy map[int]bool, requireCoupon bool) []group {
	playersByID := map[int]Player{}
	for _, p := range state.Players {
		playersByID[p.ID] = p
	}
	used := map[int]bool{}
	var groups []group
	for _, p := range state.Players {
		if used[p.ID] || !p.Active || p.Paid || (requireCoupon && !p.Coupon) || busy[p.ID] {
			continue
		}
		if c, ok := coupleForPlayer(state.Couples, p.ID); ok {
			mateID := c.A
			if mateID == p.ID {
				mateID = c.B
			}
			mate, exists := playersByID[mateID]
			if exists && mate.Active && !mate.Paid && (!requireCoupon || mate.Coupon) && !busy[mateID] {
				groups = append(groups, group{
					ids: []int{p.ID, mateID}, level: p.Level, games: p.Games + mate.Games,
					coupon: p.Coupon && mate.Coupon, libero: p.Libero || mate.Libero,
				})
				used[p.ID], used[mateID] = true, true
				continue
			}
			// A configured couple is one pairing unit. If the mate is unavailable,
			// neither player may fall through as a single candidate.
			continue
		}
		groups = append(groups, group{ids: []int{p.ID}, level: p.Level, games: p.Games, coupon: p.Coupon, libero: p.Libero})
		used[p.ID] = true
	}
	slices.SortFunc(groups, func(a, b group) int {
		if a.games != b.games {
			return a.games - b.games
		}
		return len(b.ids) - len(a.ids)
	})
	return groups
}

func pairingScheduleForPlayers(state SessionState, playerIDs []int) (int, int, []string) {
	wanted := map[int]bool{}
	for _, id := range playerIDs {
		wanted[id] = true
	}
	containsWanted := func(match Match) bool {
		for _, id := range matchPlayers(match) {
			if wanted[id] {
				return true
			}
		}
		return false
	}
	pendingCount := 0
	for _, match := range state.Pending {
		if containsWanted(match) {
			pendingCount++
		}
	}
	queueCount := 0
	for _, match := range state.Queue {
		if containsWanted(match) {
			queueCount++
		}
	}
	liveCourts := []string{}
	for _, match := range state.Live {
		if !containsWanted(match) {
			continue
		}
		court := strings.TrimSpace(match.Court)
		if court == "" || court == "-" {
			court = "กำลังแข่ง"
		}
		if !slices.Contains(liveCourts, court) {
			liveCourts = append(liveCourts, court)
		}
	}
	return pendingCount, queueCount, liveCourts
}

func pickFour(groups []group) []int {
	selected, ok := pickFourFrom(groups, 0, nil)
	if !ok {
		return selected
	}
	return selected
}

func pickFourFrom(groups []group, index int, selected []int) ([]int, bool) {
	if len(selected) == 4 {
		return selected, true
	}
	if len(selected) > 4 || index >= len(groups) {
		return selected, false
	}
	if len(selected)+len(groups[index].ids) <= 4 {
		with := append(append([]int{}, selected...), groups[index].ids...)
		if result, ok := pickFourFrom(groups, index+1, with); ok {
			return result, true
		}
	}
	return pickFourFrom(groups, index+1, selected)
}

func pickRandomMatch(groups []group, settings Settings, levelIndex map[string]int) ([]int, string) {
	if settings.RandomPriority == "games" {
		return pickRandomMatchByGames(groups, settings, levelIndex)
	}
	return pickRandomMatchByLevel(groups, settings, levelIndex)
}

func pickRandomMatchByLevel(groups []group, settings Settings, levelIndex map[string]int) ([]int, string) {
	for _, base := range settings.Levels {
		pool := []group{}
		for _, g := range groups {
			if g.level == base {
				pool = append(pool, g)
			}
		}
		selected := pickFour(pool)
		if len(selected) == 4 {
			return selected, base
		}
	}
	if settings.AllowCrossLevel {
		for _, base := range settings.Levels {
			for _, poolLevels := range adjacentLevelWindows(base, levelIndex) {
				pool := []group{}
				for _, g := range groups {
					if slices.Contains(poolLevels, g.level) {
						pool = append(pool, g)
					}
				}
				selected := pickFour(pool)
				if len(selected) == 4 {
					return selected, base
				}
			}
		}
	}
	return nil, ""
}

func pickRandomMatchByGames(groups []group, settings Settings, levelIndex map[string]int) ([]int, string) {
	if selected, level := bestMatchForLevels(groups, settings.Levels); len(selected) == 4 {
		return selected, level
	}
	if settings.AllowCrossLevel {
		var best []int
		bestLevel := ""
		bestGames := int(^uint(0) >> 1)
		for _, base := range settings.Levels {
			for _, poolLevels := range adjacentLevelWindows(base, levelIndex) {
				pool := []group{}
				for _, g := range groups {
					if slices.Contains(poolLevels, g.level) {
						pool = append(pool, g)
					}
				}
				if selected := pickFour(pool); len(selected) == 4 {
					games := selectedGroupGames(pool, selected)
					if games < bestGames {
						best = selected
						bestLevel = base
						bestGames = games
					}
				}
			}
		}
		if len(best) == 4 {
			return best, bestLevel
		}
	}
	return nil, ""
}

func bestMatchForLevels(groups []group, levels []string) ([]int, string) {
	var best []int
	bestLevel := ""
	bestGames := int(^uint(0) >> 1)
	for _, level := range levels {
		pool := []group{}
		for _, g := range groups {
			if g.level == level {
				pool = append(pool, g)
			}
		}
		selected := pickFour(pool)
		if len(selected) != 4 {
			continue
		}
		games := selectedGroupGames(pool, selected)
		if games < bestGames {
			best = selected
			bestLevel = level
			bestGames = games
		}
	}
	return best, bestLevel
}

func selectedGroupGames(groups []group, selected []int) int {
	selectedSet := map[int]bool{}
	for _, id := range selected {
		selectedSet[id] = true
	}
	total := 0
	for _, g := range groups {
		for _, id := range g.ids {
			if selectedSet[id] {
				total += g.games
				break
			}
		}
	}
	return total
}

func adjacentLevelWindows(base string, levelIndex map[string]int) [][]string {
	basePos, ok := levelIndex[base]
	if !ok {
		return nil
	}
	windows := [][]string{}
	if basePos > 0 {
		windows = append(windows, []string{base, levelByIndex(levelIndex, basePos-1)})
	}
	if levelByIndex(levelIndex, basePos+1) != "" {
		windows = append(windows, []string{base, levelByIndex(levelIndex, basePos+1)})
	}
	return windows
}

func levelByIndex(levelIndex map[string]int, index int) string {
	for level, candidate := range levelIndex {
		if candidate == index {
			return level
		}
	}
	return ""
}

type teammatePair struct {
	a int
	b int
}

type teammateScore struct {
	total          int
	mostWithOne    int
	recencyPenalty int
}

func teammatePairFor(a, b int) teammatePair {
	if a > b {
		a, b = b, a
	}
	return teammatePair{a: a, b: b}
}

func arrangeTeamsByTeammateHistory(ids []int, couples []Couple, history []Match) []int {
	if len(ids) != 4 {
		return ids
	}
	candidates := [][]int{
		{ids[0], ids[1], ids[2], ids[3]},
		{ids[0], ids[2], ids[1], ids[3]},
		{ids[0], ids[3], ids[1], ids[2]},
	}
	counts := map[teammatePair]int{}
	recency := map[teammatePair]int{}
	for index, match := range history {
		weight := len(history) - index
		for _, pair := range []teammatePair{
			teammatePairFor(match.A1, match.A2),
			teammatePairFor(match.B1, match.B2),
		} {
			if pair.a <= 0 || pair.b <= 0 || pair.a == pair.b {
				continue
			}
			counts[pair]++
			if _, exists := recency[pair]; !exists {
				recency[pair] = weight
			}
		}
	}

	var best []int
	bestScore := teammateScore{total: int(^uint(0) >> 1), mostWithOne: int(^uint(0) >> 1), recencyPenalty: int(^uint(0) >> 1)}
	for _, candidate := range candidates {
		if !candidateKeepsCouplesTogether(candidate, couples) {
			continue
		}
		first := teammatePairFor(candidate[0], candidate[1])
		second := teammatePairFor(candidate[2], candidate[3])
		firstCount, secondCount := counts[first], counts[second]
		score := teammateScore{
			total:          firstCount + secondCount,
			mostWithOne:    max(firstCount, secondCount),
			recencyPenalty: recency[first] + recency[second],
		}
		if score.total < bestScore.total ||
			(score.total == bestScore.total && score.mostWithOne < bestScore.mostWithOne) ||
			(score.total == bestScore.total && score.mostWithOne == bestScore.mostWithOne && score.recencyPenalty < bestScore.recencyPenalty) {
			best = candidate
			bestScore = score
		}
	}
	if len(best) == 4 {
		return best
	}
	return ids
}

func candidateKeepsCouplesTogether(candidate []int, couples []Couple) bool {
	teamByPlayer := map[int]int{
		candidate[0]: 0,
		candidate[1]: 0,
		candidate[2]: 1,
		candidate[3]: 1,
	}
	for _, couple := range couples {
		teamA, hasA := teamByPlayer[couple.A]
		teamB, hasB := teamByPlayer[couple.B]
		if hasA && hasB && teamA != teamB {
			return false
		}
	}
	return true
}

func startMatch(state *SessionState, matchID int, court string, brandIDs ...string) bool {
	brandID := ""
	if len(brandIDs) > 0 {
		brandID = brandIDs[0]
	}
	brandID = selectableShuttleBrandID(*state, brandID)
	if brandID == "" {
		brandID = defaultShuttleBrandID
	}
	for i, match := range state.Queue {
		if match.ID == matchID {
			state.Queue = append(state.Queue[:i], state.Queue[i+1:]...)
			match.Court = court
			match.Shuttles = 0
			match.ShuttleSeq = ""
			match.ShuttleSeqItems = []ShuttleSeqItem{}
			if state.Settings.StartMatchWithShuttle {
				match.Shuttles = 1
				number := nextShuttleNumber(state, brandID)
				match.ShuttleSeqItems = append(match.ShuttleSeqItems, ShuttleSeqItem{BrandID: normalizedBrandID(brandID), Number: number})
				match.ShuttleSeq = appendShuttleNumber(match.ShuttleSeq, number)
			}
			match.Status = "กำลังเล่น"
			match.StartedAt = nowHHMM()
			setPlayerWaitStartedAt(state, matchPlayers(match), "")
			state.Live = append(state.Live, match)
			return true
		}
	}
	return false
}

type livePlayerConflict struct {
	PlayerID   int
	PlayerName string
	Court      string
}

func queuedMatchLiveConflicts(state SessionState, matchID int) []livePlayerConflict {
	queuedPlayerIDs := []int{}
	for _, match := range state.Queue {
		if match.ID == matchID {
			queuedPlayerIDs = matchPlayers(match)
			break
		}
	}
	if len(queuedPlayerIDs) == 0 {
		return nil
	}
	wanted := map[int]bool{}
	for _, id := range queuedPlayerIDs {
		wanted[id] = true
	}
	seen := map[int]bool{}
	conflicts := []livePlayerConflict{}
	for _, match := range state.Live {
		for _, id := range matchPlayers(match) {
			if !wanted[id] || seen[id] {
				continue
			}
			seen[id] = true
			name := "ผู้เล่น #" + strconv.Itoa(id)
			if player := playerByID(state.Players, id); player != nil {
				name = player.Name
			}
			court := strings.TrimSpace(match.Court)
			if court != "" && court != "-" {
				court = "สนาม " + strings.TrimPrefix(court, "สนาม ")
			}
			conflicts = append(conflicts, livePlayerConflict{PlayerID: id, PlayerName: name, Court: court})
		}
	}
	return conflicts
}

func confirmPendingMatch(state *SessionState, matchID int) bool {
	for i, match := range state.Pending {
		if match.ID == matchID {
			state.Pending = append(state.Pending[:i], state.Pending[i+1:]...)
			state.NextIDs.Match++
			match.ID = state.NextIDs.Match
			match.Court = "-"
			state.Queue = append(state.Queue, match)
			return true
		}
	}
	return false
}

func cancelPendingMatch(state *SessionState, matchID int) bool {
	for i, match := range state.Pending {
		if match.ID == matchID {
			state.Pending = append(state.Pending[:i], state.Pending[i+1:]...)
			return true
		}
	}
	return false
}

func deletePlayer(state *SessionState, playerID int) error {
	for i := range state.Players {
		if state.Players[i].ID != playerID {
			continue
		}
		reasons := playerDeleteBlockReasons(*state, playerID)
		if len(reasons) > 0 {
			return fmt.Errorf("cannot delete player: %s", strings.Join(reasons, ", "))
		}
		state.Players = append(state.Players[:i], state.Players[i+1:]...)
		return nil
	}
	return errPlayerNotFound
}

func completedMatchCountForPlayer(state SessionState, playerID int) int {
	count := 0
	for _, match := range state.History {
		if !isCancelledMatch(match) && slices.Contains(matchPlayers(match), playerID) {
			count++
		}
	}
	return count
}

func cancelledMatchHasUnreturnedShuttle(state SessionState, playerID int) bool {
	for _, match := range state.History {
		if isCancelledMatch(match) && match.Shuttles > 0 && !match.ShuttleReturned && slices.Contains(matchPlayers(match), playerID) {
			return true
		}
	}
	return false
}

func playerReferenced(state SessionState, playerID int) bool {
	return len(playerDeleteBlockReasons(state, playerID)) > 0
}

func playerDeleteBlockReasons(state SessionState, playerID int) []string {
	reasons := []string{}
	for _, couple := range state.Couples {
		if couple.A == playerID || couple.B == playerID {
			reasons = append(reasons, "couple")
			break
		}
	}
	if matchListContainsPlayer(state.Pending, playerID) {
		reasons = append(reasons, "pending")
	}
	if matchListContainsPlayer(state.Queue, playerID) {
		reasons = append(reasons, "queue")
	}
	if matchListContainsPlayer(state.Live, playerID) {
		reasons = append(reasons, "live")
	}
	if matchListContainsPlayer(state.History, playerID) {
		reasons = append(reasons, "history")
	}
	return reasons
}

func matchListContainsPlayer(matches []Match, playerID int) bool {
	for _, match := range matches {
		if slices.Contains(matchPlayers(match), playerID) {
			return true
		}
	}
	return false
}

func cancelQueuedMatch(state *SessionState, matchID int) bool {
	for i, match := range state.Queue {
		if match.ID == matchID {
			state.Queue = append(state.Queue[:i], state.Queue[i+1:]...)
			return true
		}
	}
	return false
}

func adjustShuttles(state *SessionState, matchID, delta int, brandIDs ...string) {
	brandID := ""
	if len(brandIDs) > 0 {
		brandID = brandIDs[0]
	}
	for i := range state.Live {
		if state.Live[i].ID == matchID {
			if delta <= 0 {
				return
			}
			brandID = selectableShuttleBrandID(*state, brandID)
			if brandID == "" {
				return
			}
			for range delta {
				nextNumber := nextShuttleNumber(state, brandID)
				state.Live[i].Shuttles++
				state.Live[i].ShuttleSeqItems = append(state.Live[i].ShuttleSeqItems, ShuttleSeqItem{BrandID: normalizedBrandID(brandID), Number: nextNumber})
				state.Live[i].ShuttleSeq = appendShuttleNumber(state.Live[i].ShuttleSeq, nextNumber)
			}
			return
		}
	}
}

func returnLatestShuttle(state *SessionState, matchID int) (int, bool) {
	for i := range state.Live {
		match := &state.Live[i]
		items := normalizedShuttleSeqItems(*match, *state)
		if match.ID != matchID || match.Shuttles <= 1 || len(items) <= 1 {
			continue
		}
		returned := items[len(items)-1]
		items = items[:len(items)-1]
		parts := make([]string, 0, len(items))
		for _, item := range items {
			parts = append(parts, strconv.Itoa(item.Number))
		}
		match.Shuttles--
		match.ShuttleSeqItems = items
		match.ShuttleSeq = strings.Join(parts, ",")
		match.ReturnedShuttleBrandID = normalizedBrandID(returned.BrandID)
		match.ReturnedShuttleNumber = returned.Number
		if !returnedShuttleContains(state.ReturnedShuttles, ReturnedShuttle{BrandID: returned.BrandID, Number: returned.Number}) {
			state.ReturnedShuttles = append(state.ReturnedShuttles, ReturnedShuttle{BrandID: normalizedBrandID(returned.BrandID), Number: returned.Number})
			sortReturnedShuttles(state.ReturnedShuttles)
		}
		return returned.Number, true
	}
	return 0, false
}

func normalizedMatchResult(scores []MatchScore, manualWinner string) ([]MatchScore, string, error) {
	if len(scores) == 0 {
		if manualWinner != "A" && manualWinner != "B" && manualWinner != "draw" {
			manualWinner = ""
		}
		return []MatchScore{}, manualWinner, nil
	}
	if len(scores) != 2 && len(scores) != 3 {
		return nil, "", errors.New("คะแนนต้องมี 2 หรือ 3 เซต")
	}
	aWins, bWins := 0, 0
	normalized := make([]MatchScore, len(scores))
	for i, score := range scores {
		if score.A < 0 || score.A > 99 || score.B < 0 || score.B > 99 {
			return nil, "", fmt.Errorf("คะแนนเซตที่ %d ต้องอยู่ระหว่าง 0–99", i+1)
		}
		if score.A == score.B {
			return nil, "", fmt.Errorf("คะแนนเซตที่ %d ห้ามเท่ากัน", i+1)
		}
		normalized[i] = score
		if score.A > score.B {
			aWins++
		} else {
			bWins++
		}
	}
	winner := "draw"
	if aWins > bWins {
		winner = "A"
	} else if bWins > aWins {
		winner = "B"
	}
	return normalized, winner, nil
}

func closeLive(state *SessionState, matchID int, cancelled bool, note string, winner string, shuttleReturned bool) bool {
	found, _ := closeLiveWithScores(state, matchID, cancelled, note, winner, nil, shuttleReturned)
	return found
}

func closeLiveWithScores(state *SessionState, matchID int, cancelled bool, note string, winner string, scores []MatchScore, shuttleReturned bool) (bool, error) {
	for i, match := range state.Live {
		if match.ID != matchID {
			continue
		}
		normalizedScores := []MatchScore{}
		normalizedWinner := ""
		if !cancelled {
			var err error
			normalizedScores, normalizedWinner, err = normalizedMatchResult(scores, winner)
			if err != nil {
				return false, err
			}
		}
		state.Live = append(state.Live[:i], state.Live[i+1:]...)
		match.EndedAt = nowHHMM()
		match.FinishedOn = time.Now().UTC().Format(time.RFC3339)
		setPlayerWaitStartedAt(state, matchPlayers(match), time.Now().UTC().Format(time.RFC3339))
		if note != "" {
			match.Note = note
		} else if cancelled {
			match.Note = "ยกเลิกการแข่งขัน"
		} else {
			match.Note = "จบการแข่งขัน"
		}
		if !cancelled {
			match.Scores = normalizedScores
			winner = normalizedWinner
			match.Winner = normalizedWinner
			match.Status = "finished"
		} else {
			match.Winner = ""
			match.Status = "cancelled"
			match.ShuttleReturned = shuttleReturned && match.Shuttles > 0 && match.ShuttleSeq != ""
			if match.ShuttleReturned {
				items := normalizedShuttleSeqItems(match, *state)
				if len(items) > 0 {
					last := items[len(items)-1]
					match.ReturnedShuttleBrandID = normalizedBrandID(last.BrandID)
					match.ReturnedShuttleNumber = last.Number
					if !returnedShuttleContains(state.ReturnedShuttles, ReturnedShuttle{BrandID: last.BrandID, Number: last.Number}) {
						state.ReturnedShuttles = append(state.ReturnedShuttles, ReturnedShuttle{BrandID: normalizedBrandID(last.BrandID), Number: last.Number})
						sortReturnedShuttles(state.ReturnedShuttles)
					}
				}
			}
		}
		for j := range state.Players {
			if slices.Contains(matchPlayers(match), state.Players[j].ID) && (!cancelled || !match.ShuttleReturned) {
				state.Players[j].Shuttles += match.Shuttles
				if cancelled {
					continue
				}
				state.Players[j].Games++
				if state.Settings.ResetPlayersAfterFinish {
					hasFutureMatch := matchListContainsPlayer(state.Pending, state.Players[j].ID) || matchListContainsPlayer(state.Queue, state.Players[j].ID)
					if !state.Players[j].Libero || !hasFutureMatch {
						state.Players[j].Coupon = false
					}
				}
				if winner == "A" && (state.Players[j].ID == match.A1 || state.Players[j].ID == match.A2) {
					state.Players[j].Wins++
				} else if winner == "B" && (state.Players[j].ID == match.B1 || state.Players[j].ID == match.B2) {
					state.Players[j].Wins++
				} else if winner == "draw" {
					state.Players[j].Draws++
				} else if winner != "" && winner != "draw" {
					state.Players[j].Losses++
				}
			}
		}
		state.History = append([]Match{match}, state.History...)
		return true, nil
	}
	return false, nil
}

func setPlayerWaitStartedAt(state *SessionState, playerIDs []int, value string) {
	for i := range state.Players {
		if slices.Contains(playerIDs, state.Players[i].ID) {
			state.Players[i].WaitStartedAt = value
		}
	}
}

func updateHistoryWinner(state *SessionState, matchID int, winner string) bool {
	found, _ := updateHistoryResult(state, matchID, winner, nil)
	return found
}

func updateHistoryResult(state *SessionState, matchID int, winner string, scores *[]MatchScore) (bool, error) {
	for i := range state.History {
		if state.History[i].ID != matchID {
			continue
		}
		if isCancelledMatch(state.History[i]) {
			return true, nil
		}
		candidateScores := state.History[i].Scores
		if scores != nil {
			candidateScores = *scores
		}
		normalizedScores, normalizedWinner, err := normalizedMatchResult(candidateScores, winner)
		if err != nil {
			return false, err
		}
		applyResultStats(state, state.History[i], state.History[i].Winner, -1)
		state.History[i].Scores = normalizedScores
		state.History[i].Winner = normalizedWinner
		applyResultStats(state, state.History[i], normalizedWinner, 1)
		return true, nil
	}
	return false, nil
}

func applyResultStats(state *SessionState, match Match, winner string, delta int) {
	if winner != "A" && winner != "B" && winner != "draw" {
		return
	}
	for i := range state.Players {
		playerID := state.Players[i].ID
		if !slices.Contains(matchPlayers(match), playerID) {
			continue
		}
		switch {
		case winner == "draw":
			state.Players[i].Draws = clampStat(state.Players[i].Draws + delta)
		case winner == "A" && (playerID == match.A1 || playerID == match.A2):
			state.Players[i].Wins = clampStat(state.Players[i].Wins + delta)
		case winner == "B" && (playerID == match.B1 || playerID == match.B2):
			state.Players[i].Wins = clampStat(state.Players[i].Wins + delta)
		default:
			state.Players[i].Losses = clampStat(state.Players[i].Losses + delta)
		}
	}
}

func clampStat(value int) int {
	if value < 0 {
		return 0
	}
	return value
}

func isCancelledMatch(match Match) bool {
	return match.Status == "cancelled"
}

func realRecordedMatchCount(state SessionState) int {
	total := len(state.Live)
	for _, match := range state.History {
		if !isCancelledMatch(match) {
			total++
		}
	}
	return total
}

func pairingPatternSummary(state SessionState) map[string]int {
	result := map[string]int{
		pairingPatternPairPair:       0,
		pairingPatternPairTwoSingles: 0,
		pairingPatternFourSingles:    0,
		pairingPatternOneOne:         0,
		pairingPatternManualFour:     0,
		pairingPatternLegacyUnknown:  0,
	}
	for _, match := range state.Live {
		result[normalizedPairingPattern(match.PairingPattern)]++
	}
	for _, match := range state.History {
		if isCancelledMatch(match) {
			continue
		}
		result[normalizedPairingPattern(match.PairingPattern)]++
	}
	return result
}

func dashboardPayload(state SessionState) map[string]any {
	total, paid := revenueExactPair(state)
	percent := 0
	if total > 0 {
		percent = int(paid * 100 / total)
	}
	return map[string]any{
		"version":  state.Version,
		"players":  state.Players,
		"queue":    state.Queue,
		"live":     state.Live,
		"history":  state.History,
		"settings": state.Settings,
		"summary": map[string]any{
			"activePlayers":         activePlayerCount(state),
			"recordedMatches":       realRecordedMatchCount(state),
			"cancelledMatches":      cancelledMatchCount(state),
			"totalShuttles":         totalSessionShuttles(state),
			"totalPlays":            totalPlays(state),
			"averageGames":          averageGames(state),
			"minGames":              minGames(state),
			"maxGames":              maxGames(state),
			"totalRevenue":          total,
			"paidRevenue":           paid,
			"unpaidRevenue":         total - paid,
			"paymentPercent":        percent,
			"liveShareCourtHours":   liveShareCourtHours(state),
			"liveSharePlayerHours":  liveSharePlayerHours(state),
			"liveShareCourtCost":    liveShareCourtCost(state),
			"liveShareShuttleCount": liveShareShuttleCount(state),
			"liveShareShuttleCost":  liveShareShuttleCost(state),
			"liveShareSessionCost":  liveShareSessionCost(state),
			"queueMatches":          len(state.Queue),
			"liveMatches":           len(state.Live),
			"realHistoryMatches":    len(state.History) - cancelledMatchCount(state),
			"historyMatches":        len(state.History),
			"availableCourtCount":   len(state.Settings.CourtNames),
			"pairingPatterns":       pairingPatternSummary(state),
		},
	}
}

func queuePayload(state SessionState) map[string]any {
	return map[string]any{
		"pending":             state.Pending,
		"queue":               state.Queue,
		"live":                state.Live,
		"players":             state.Players,
		"settings":            state.Settings,
		"queueAnnouncement":   state.QueueAnnouncement,
		"availableCourtNames": availableCourtNames(state),
	}
}

func (a *app) loadQueueAnnouncement(ctx context.Context, sessionID string) (QueueAnnouncement, error) {
	var announcement QueueAnnouncement
	var announcedAt sql.NullTime
	err := a.db.QueryRowContext(ctx, `
		select coalesce(a.sequence,0),coalesce(a.match_id,0),coalesce(a.court,''),a.announced_at,coalesce(a.synced,false)
		from sessions s
		left join session_queue_announcements a on a.session_id=s.id
		where s.id=$1
	`, sessionID).Scan(&announcement.Sequence, &announcement.MatchID, &announcement.Court, &announcedAt, &announcement.Synced)
	if announcedAt.Valid {
		announcement.AnnouncedAt = announcedAt.Time.UTC().Format(time.RFC3339Nano)
	}
	return announcement, err
}

func (a *app) recordQueueAnnouncement(ctx context.Context, sessionID string, matchID int, court string, slots []int, synced bool) (QueueAnnouncement, error) {
	var announcement QueueAnnouncement
	var announcedAt time.Time
	raw, _ := json.Marshal(slots)
	err := a.db.QueryRowContext(ctx, `
		with latest as (insert into session_queue_announcements (session_id,sequence,match_id,court,announced_at,synced)
		values ($1,1,$2,$3,now(),$4)
		on conflict (session_id) do update set
			sequence=session_queue_announcements.sequence+1,
			synced=excluded.synced,
			match_id=excluded.match_id,
			court=excluded.court,
			announced_at=excluded.announced_at
		returning session_id,sequence,match_id,court,announced_at,synced),
		pruned as (delete from session_queue_calls where session_id=$1 and changed_at<now()-interval '1 day'),
		saved as (insert into session_queue_calls (session_id,sequence,match_id,court,slots)
			select session_id,sequence,match_id,court,$5::jsonb from latest where synced)
		select sequence,match_id,court,announced_at,synced from latest
	`, sessionID, matchID, court, synced, raw).Scan(&announcement.Sequence, &announcement.MatchID, &announcement.Court, &announcedAt, &announcement.Synced)
	if err == nil {
		a.queueSignals.notify(sessionID, "")
		announcement.AnnouncedAt = announcedAt.UTC().Format(time.RFC3339Nano)
	}
	return announcement, err
}

func activePlayerCount(state SessionState) int {
	count := 0
	for _, player := range state.Players {
		if player.Active {
			count++
		}
	}
	return count
}

func totalRealShuttles(state SessionState) int {
	total := 0
	for _, match := range state.Live {
		total += match.Shuttles
	}
	for _, match := range state.History {
		if !isCancelledMatch(match) || !match.ShuttleReturned {
			total += match.Shuttles
		}
	}
	return total
}

func totalSessionShuttles(state SessionState) int {
	if isLiveShare(state) {
		return liveShareShuttleCount(state)
	}
	return totalRealShuttles(state)
}

func totalPlays(state SessionState) int {
	total := 0
	for _, player := range state.Players {
		if player.Active {
			total += player.Games
		}
	}
	return total
}

func averageGames(state SessionState) float64 {
	count := activePlayerCount(state)
	if count == 0 {
		return 0
	}
	return float64(totalPlays(state)) / float64(count)
}

func minGames(state SessionState) int {
	minimum := 0
	found := false
	for _, player := range state.Players {
		if !player.Active {
			continue
		}
		if !found || player.Games < minimum {
			minimum = player.Games
			found = true
		}
	}
	return minimum
}

func maxGames(state SessionState) int {
	maximum := 0
	for _, player := range state.Players {
		if player.Active && player.Games > maximum {
			maximum = player.Games
		}
	}
	return maximum
}

func totalRevenue(state SessionState) int {
	if isLiveShare(state) {
		return liveShareTotalCost(state)
	}
	total := 0
	share := sessionFeeShare(state)
	for _, player := range state.Players {
		if player.Active {
			total += playerEntryFee(state, player) + playerShuttleCost(state, player.ID) + share
		}
	}
	return total
}

func revenueExactPair(state SessionState) (float64, float64) {
	amounts := sessionPaymentAmounts(state)
	var total, paid int64
	for _, player := range state.Players {
		if !player.Active {
			continue
		}
		summary := amounts[player.ID]
		total += summary.FullTotalSatang
		paid += min(summary.SettledAmountSatang, summary.FullTotalSatang)
	}
	if isLiveShare(state) {
		total = int64(liveShareTotalCost(state)) * 100
	}
	return thbFromSatang(total), thbFromSatang(paid)
}

func totalRevenueExact(state SessionState) float64 { total, _ := revenueExactPair(state); return total }

func paidRevenue(state SessionState) int { return int(paidRevenueExact(state)) }

func paidRevenueExact(state SessionState) float64 { _, paid := revenueExactPair(state); return paid }

func (a *app) sessionRevenueExact(ctx context.Context, sessionID string) (float64, float64, error) {
	state, err := a.loadStateWithPaymentTotals(ctx, sessionID, false)
	if err != nil {
		return 0, 0, err
	}
	total, paid := revenueExactPair(state)
	return total, paid, nil
}

func (a *app) revenueTotalsExact(ctx context.Context, adminID string) (float64, float64) {
	query := `select id from sessions`
	args := []any{}
	if adminID != "" {
		query += ` where admin_id=$1`
		args = append(args, adminID)
	}
	rows, err := a.db.QueryContext(ctx, query, args...)
	if err != nil {
		return 0, 0
	}
	ids := []string{}
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	var total, paid float64
	for _, id := range ids {
		sessionTotal, sessionPaid, loadErr := a.sessionRevenueExact(ctx, id)
		if loadErr == nil {
			total += sessionTotal
			paid += sessionPaid
		}
	}
	return total, paid
}

func playerEntryFee(state SessionState, player Player) int {
	if player.MemberTypeID != "" {
		if fee, exists := state.Settings.MemberEntryFees[player.MemberTypeID]; exists {
			return max(0, fee)
		}
	}
	if player.ClubMember {
		return state.Settings.ClubEntryFee
	}
	return state.Settings.EntryFee
}

func shuttleBrandPrice(state SessionState, brandID string) int {
	return roundedBaht(shuttleBrandPriceSatang(state, brandID))
}

func shuttleBrandPriceSatang(state SessionState, brandID string) int64 {
	brandID = normalizedBrandID(brandID)
	for _, brand := range state.Settings.ShuttleBrands {
		if normalizedBrandID(brand.ID) == brandID {
			if brand.PriceSatang != 0 || brand.Price == 0 {
				return max(int64(0), brand.PriceSatang)
			}
			return int64(max(0, brand.Price)) * 100
		}
	}
	return int64(max(0, state.Settings.ShuttleFee)) * 100
}

func shuttleBrandPriceFromSnapshotSatang(match Match, brandID string) int64 {
	brandID = normalizedBrandID(brandID)
	for _, brand := range match.ShuttlePriceSnapshot {
		if normalizedBrandID(brand.ID) == brandID {
			if brand.PriceSatang != 0 || brand.Price == 0 {
				return max(int64(0), brand.PriceSatang)
			}
			return int64(max(0, brand.Price)) * 100
		}
	}
	return int64(max(0, match.LegacyShuttleFee)) * 100
}

func shuttleBrandPriceFromSnapshot(match Match, brandID string) int {
	return roundedBaht(shuttleBrandPriceFromSnapshotSatang(match, brandID))
}

func shuttleItemPriceSatang(state SessionState, match Match, item ShuttleSeqItem) int64 {
	if item.PriceSource != "" {
		return max(int64(0), item.UnitPriceSatang)
	}
	if match.ShuttlePricingMode != shuttlePricingSplit {
		if price := shuttleBrandPriceFromSnapshotSatang(match, item.BrandID); price > 0 {
			return price
		}
	}
	return shuttleBrandPriceSatang(state, item.BrandID)
}

func matchShuttleTotalSatang(state SessionState, match Match) int64 {
	if isCancelledMatch(match) && match.ShuttleReturned {
		return 0
	}
	items := normalizedShuttleSeqItems(match, state)
	var total int64
	for _, item := range items {
		total += shuttleItemPriceSatang(state, match, item)
	}
	if len(items) == 0 && match.Shuttles > 0 {
		price := state.Settings.ShuttleFee
		if match.ShuttlePricingMode != shuttlePricingSplit && match.LegacyShuttleFee > 0 {
			price = match.LegacyShuttleFee
		}
		total = int64(match.Shuttles*price) * 100
	}
	return total
}

func playerMatchShuttleCostSatang(state SessionState, match Match, playerID int) int64 {
	players := matchPlayers(match)
	position := slices.Index(players, playerID)
	if position < 0 {
		return 0
	}
	return matchShuttleShareSatang(match, matchShuttleTotalSatang(state, match), position, len(players))
}

func matchShuttleShareSatang(match Match, total int64, position, count int) int64 {
	if match.ShuttlePricingMode != shuttlePricingSplit || count == 0 {
		return total
	}
	share := total / int64(count)
	if int64(position) < total%int64(count) {
		share++
	}
	return share
}

func playerShuttleCostSatang(state SessionState, playerID int) int64 {
	var total int64
	for _, match := range append(append([]Match{}, state.Live...), state.History...) {
		total += playerMatchShuttleCostSatang(state, match, playerID)
	}
	return total
}

func playerShuttleCost(state SessionState, playerID int) int {
	return int((playerShuttleCostSatang(state, playerID) + 99) / 100)
}

func thbFromSatang(amount int64) float64 { return float64(amount) / 100 }

func paymentItem(key, label, description string, quantity int, unitSatang, amountSatang int64) PlayerPaymentItem {
	return PlayerPaymentItem{
		Key: key, Label: label, Description: description, Quantity: quantity,
		UnitAmount: int((unitSatang + 99) / 100), Amount: int((amountSatang + 99) / 100),
		UnitAmountTHB: thbFromSatang(unitSatang), AmountTHB: thbFromSatang(amountSatang),
		UnitAmountSatang: unitSatang, AmountSatang: amountSatang,
	}
}

func addPaymentItem(summary *PlayerPaymentSummary, item PlayerPaymentItem) {
	summary.Items = append(summary.Items, item)
	summary.TotalSatang += item.AmountSatang
	summary.TotalTHB = thbFromSatang(summary.TotalSatang)
	summary.Total = int((summary.TotalSatang + 99) / 100)
}

func shuttleBrandNameForPayment(state SessionState, brandID string) string {
	brandID = normalizedBrandID(brandID)
	for _, brand := range state.Settings.ShuttleBrands {
		if normalizedBrandID(brand.ID) == brandID && strings.TrimSpace(brand.Name) != "" {
			return strings.TrimSpace(brand.Name)
		}
	}
	return defaultShuttleBrandName
}

func playerDisplayName(state SessionState, playerID int) string {
	if playerID <= 0 {
		return "-"
	}
	for _, player := range state.Players {
		if player.ID == playerID {
			return player.Name
		}
	}
	return fmt.Sprintf("#%d", playerID)
}

func playerMatchHistory(state SessionState, playerID int) []PlayerMatchHistoryItem {
	items := make([]PlayerMatchHistoryItem, 0)
	for index := len(state.History) - 1; index >= 0; index-- {
		match := state.History[index]
		if !slices.Contains(matchPlayers(match), playerID) {
			continue
		}
		onTeamA := playerID == match.A1 || playerID == match.A2
		teamIDs, opponentIDs := []int{match.A1, match.A2}, []int{match.B1, match.B2}
		if !onTeamA {
			teamIDs, opponentIDs = opponentIDs, teamIDs
		}
		names := func(ids []int) string {
			result := make([]string, 0, len(ids))
			for _, id := range ids {
				if id > 0 {
					result = append(result, playerDisplayName(state, id))
				}
			}
			return strings.Join(result, " + ")
		}
		result := "ไม่ระบุผล"
		switch {
		case isCancelledMatch(match):
			result = "ยกเลิก"
		case match.Winner == "draw":
			result = "เสมอ"
		case (onTeamA && match.Winner == "A") || (!onTeamA && match.Winner == "B"):
			result = "ชนะ"
		case match.Winner == "A" || match.Winner == "B":
			result = "แพ้"
		}
		items = append(items, PlayerMatchHistoryItem{
			MatchID: match.ID, Court: match.Court, Level: match.Level, Result: result,
			Team: names(teamIDs), Opponent: names(opponentIDs), StartedAt: match.StartedAt,
			EndedAt: match.EndedAt, Shuttles: match.Shuttles, Note: match.Note,
		})
	}
	return items
}

func playerPaymentSummary(state SessionState, player Player) (summary PlayerPaymentSummary) {
	summary = PlayerPaymentSummary{
		PlayerID: player.ID, PlayerName: player.Name, SessionType: state.Session.Type,
		Paid: player.Paid, Items: []PlayerPaymentItem{}, Calculated: time.Now().UTC(),
	}
	defer func() {
		finalizePaymentSummary(&summary)
		applySettledCredit(&summary, player)
	}()
	if isLiveShare(state) {
		activeHours := liveShareActiveHours(state)
		playerHours := normalizedHourSet(state.LiveShare.PlayerHours[strconv.Itoa(player.ID)])
		for _, hour := range playerHours {
			playerCount := liveSharePlayerCountForHour(state, hour)
			if playerCount == 0 || len(activeHours) == 0 {
				continue
			}
			courtCost := liveShareCourtCountForHour(state, hour) * state.Settings.CourtFeePerHour
			shuttleCost := state.LiveShare.ShuttleHours[strconv.Itoa(hour)] * state.Settings.ShuttleFee
			numerator := (courtCost+shuttleCost)*len(activeHours) + liveShareSessionCost(state)
			denominator := len(activeHours) * playerCount
			amount := (numerator + denominator - 1) / denominator
			description := fmt.Sprintf("ค่าสนาม %d บาท · ค่าลูกแบด %d บาท · ค่าบริการ Session %d บาท · หาร %d คน", courtCost, shuttleCost, liveShareSessionCost(state), playerCount)
			summary.Items = append(summary.Items, PlayerPaymentItem{
				Key: fmt.Sprintf("hour-%d", hour), Label: fmt.Sprintf("ค่าใช้จ่ายช่วง %02d:00 น.", hour),
				Description: description, Quantity: 1, UnitAmount: amount, Amount: amount,
			})
			summary.Total += amount
		}
		return summary
	}

	entryFee := playerEntryFee(state, player)
	summary.MatchHistory = playerMatchHistory(state, player.ID)
	summary.Items = append(summary.Items, PlayerPaymentItem{
		Key: "entry", Label: "ค่าเข้าสนาม", Quantity: 1, UnitAmount: entryFee, Amount: entryFee,
	})
	summary.Total += entryFee

	type shuttleLine struct {
		brandID     string
		label       string
		priceSatang int64
		count       int
	}
	lines := []shuttleLine{}
	lineIndex := map[string]int{}
	hasSplitPricing := false
	addShuttles := func(brandID, label string, priceSatang int64, count int) {
		if count <= 0 {
			return
		}
		brandID = normalizedBrandID(brandID)
		key := brandID + ":" + strconv.FormatInt(priceSatang, 10) + ":" + label
		if index, ok := lineIndex[key]; ok {
			lines[index].count += count
			return
		}
		lineIndex[key] = len(lines)
		lines = append(lines, shuttleLine{brandID: brandID, label: label, priceSatang: priceSatang, count: count})
	}
	for _, match := range append(append([]Match{}, state.Live...), state.History...) {
		if !slices.Contains(matchPlayers(match), player.ID) || (isCancelledMatch(match) && match.ShuttleReturned) {
			continue
		}
		if match.ShuttlePricingMode == shuttlePricingSplit {
			hasSplitPricing = true
		}
		items := normalizedShuttleSeqItems(match, state)
		if len(items) == 0 {
			priceSatang := int64(max(0, state.Settings.ShuttleFee)) * 100
			if match.ShuttlePricingMode != shuttlePricingSplit && match.LegacyShuttleFee > 0 {
				priceSatang = int64(match.LegacyShuttleFee) * 100
			}
			addShuttles(defaultShuttleBrandID, shuttleBrandNameForPayment(state, defaultShuttleBrandID), priceSatang, match.Shuttles)
			continue
		}
		for _, item := range items {
			label := shuttleBrandNameForPayment(state, item.BrandID)
			if strings.TrimSpace(item.ProductName) != "" {
				label = strings.TrimSpace(item.ProductName)
			}
			addShuttles(item.BrandID, label, shuttleItemPriceSatang(state, match, item), 1)
		}
	}
	allocatedShuttleSatang := playerShuttleCostSatang(state, player.ID)
	if hasSplitPricing && len(lines) > 0 {
		details := make([]PlayerPaymentDetail, 0, len(lines))
		for _, line := range lines {
			details = append(details, PlayerPaymentDetail{
				Key: "shuttle-detail-" + line.brandID + "-" + strconv.FormatInt(line.priceSatang, 10), Label: line.label,
				Quantity: line.count, UnitAmountTHB: thbFromSatang(line.priceSatang), UnitAmountSatang: line.priceSatang,
			})
		}
		amount := int((allocatedShuttleSatang + 99) / 100)
		summary.Items = append(summary.Items, PlayerPaymentItem{
			Key: "shuttle-split", Label: "ค่าลูกแบด (หารตามจำนวนผู้เล่นจริง)",
			Quantity: 1, UnitAmount: amount, Amount: amount, UnitAmountSatang: allocatedShuttleSatang,
			AmountSatang: allocatedShuttleSatang, Details: details,
		})
		summary.Total += amount
	}
	for _, line := range lines {
		if hasSplitPricing {
			continue
		}
		unitAmountSatang := line.priceSatang
		amountSatang := int64(line.count) * unitAmountSatang
		unitAmount := roundedBaht(unitAmountSatang)
		amount := roundedBaht(amountSatang)
		label := "ค่าลูกแบด " + line.label
		quantity := line.count
		summary.Items = append(summary.Items, PlayerPaymentItem{
			Key: "shuttle-" + line.brandID, Label: label,
			Quantity: quantity, UnitAmount: unitAmount, Amount: amount, UnitAmountSatang: unitAmountSatang, AmountSatang: amountSatang,
		})
		summary.Total += amount
	}
	if sessionShare := sessionFeeShare(state); sessionShare > 0 {
		activeCount := 0
		for _, item := range state.Players {
			if item.Active {
				activeCount++
			}
		}
		summary.Items = append(summary.Items, PlayerPaymentItem{
			Key: "session", Label: "ค่าบริการ Session", Description: fmt.Sprintf("เฉลี่ย %d คน", activeCount),
			Quantity: 1, UnitAmount: sessionShare, Amount: sessionShare,
		})
		summary.Total += sessionShare
	}
	return summary
}

func applySettledCredit(summary *PlayerPaymentSummary, player Player) {
	summary.FullTotalSatang = summary.TotalSatang
	summary.FullTotalTHB = summary.TotalTHB
	settled := player.SettledAmountSatang
	if settled == 0 && player.Paid {
		// Compatibility for states created before settled_amount_satang existed.
		settled = summary.FullTotalSatang
	}
	if settled < 0 {
		settled = 0
	}
	summary.SettledAmountSatang = settled
	summary.SettledAmountTHB = thbFromSatang(settled)
	credit := min(settled, summary.FullTotalSatang)
	if credit > 0 {
		summary.Items = append(summary.Items, PlayerPaymentItem{
			Key: "settled-credit", Label: "ยอด Match ที่ชำระแล้ว", Description: "ไม่นำยอดเดิมกลับมาเรียกเก็บซ้ำ",
			Quantity: 1, UnitAmountSatang: -credit, AmountSatang: -credit,
			UnitAmountTHB: -thbFromSatang(credit), AmountTHB: -thbFromSatang(credit),
		})
	}
	summary.TotalSatang = max(summary.FullTotalSatang-credit, 0)
	summary.TotalTHB = thbFromSatang(summary.TotalSatang)
	summary.Total = int((summary.TotalSatang + 99) / 100)
}

// Amount-only projections avoid constructing item descriptions, MatchHistory,
// and repeating the same shuttle split once for every participant. The pricing
// and settled-credit helpers are shared with the full payment summary.
func sessionPaymentAmounts(state SessionState) map[int]PlayerPaymentSummary {
	result := make(map[int]PlayerPaymentSummary, len(state.Players))
	if isLiveShare(state) {
		for _, player := range state.Players {
			result[player.ID] = playerPaymentSummary(state, player)
		}
		return result
	}
	shuttles := make(map[int]int64)
	for _, matches := range [][]Match{state.Live, state.History} {
		for _, match := range matches {
			players := matchPlayers(match)
			total := matchShuttleTotalSatang(state, match)
			for position, id := range players {
				shuttles[id] += matchShuttleShareSatang(match, total, position, len(players))
			}
		}
	}
	fee := sessionFeeShare(state)
	for _, player := range state.Players {
		full := int64(playerEntryFee(state, player)+fee)*100 + shuttles[player.ID]
		summary := PlayerPaymentSummary{TotalSatang: full, TotalTHB: thbFromSatang(full)}
		applySettledCredit(&summary, player)
		result[player.ID] = summary
	}
	return result
}

func refreshPlayerOutstandingAmounts(state *SessionState) {
	amounts := sessionPaymentAmounts(*state)
	for index := range state.Players {
		state.Players[index].OutstandingAmountSatang = amounts[state.Players[index].ID].TotalSatang
	}
}

func finalizePaymentSummary(summary *PlayerPaymentSummary) {
	summary.TotalSatang = 0
	for index := range summary.Items {
		item := &summary.Items[index]
		if item.UnitAmountSatang == 0 && item.UnitAmount != 0 {
			item.UnitAmountSatang = int64(item.UnitAmount) * 100
		}
		if item.AmountSatang == 0 && item.Amount != 0 {
			item.AmountSatang = int64(item.Amount) * 100
		}
		item.UnitAmountTHB = thbFromSatang(item.UnitAmountSatang)
		item.AmountTHB = thbFromSatang(item.AmountSatang)
		summary.TotalSatang += item.AmountSatang
	}
	summary.TotalTHB = thbFromSatang(summary.TotalSatang)
	summary.Total = int((summary.TotalSatang + 99) / 100)
}

func liveShareCourtHours(state SessionState) int {
	total := 0
	for _, hours := range state.LiveShare.CourtHours {
		total += len(normalizedHourSet(hours))
	}
	return total
}

func liveSharePlayerHours(state SessionState) int {
	total := 0
	for _, player := range state.Players {
		if !player.Active {
			continue
		}
		total += liveShareHoursForPlayer(state, player.ID)
	}
	return total
}

func liveShareActiveHours(state SessionState) []int {
	seen := map[int]bool{}
	for _, hours := range state.LiveShare.CourtHours {
		for _, hour := range normalizedHourSet(hours) {
			seen[hour] = true
		}
	}
	for _, hours := range state.LiveShare.PlayerHours {
		for _, hour := range normalizedHourSet(hours) {
			seen[hour] = true
		}
	}
	for hourText, quantity := range state.LiveShare.ShuttleHours {
		hour, err := strconv.Atoi(hourText)
		if err == nil && hour > 0 && quantity > 0 {
			seen[hour] = true
		}
	}
	out := []int{}
	for hour := range seen {
		out = append(out, hour)
	}
	slices.Sort(out)
	return out
}

func liveShareCourtCountForHour(state SessionState, hour int) int {
	total := 0
	for _, hours := range state.LiveShare.CourtHours {
		if slices.Contains(normalizedHourSet(hours), hour) {
			total++
		}
	}
	return total
}

func liveSharePlayerCountForHour(state SessionState, hour int) int {
	total := 0
	for _, player := range state.Players {
		if !player.Active {
			continue
		}
		if slices.Contains(normalizedHourSet(state.LiveShare.PlayerHours[strconv.Itoa(player.ID)]), hour) {
			total++
		}
	}
	return total
}

func liveShareHoursForPlayer(state SessionState, playerID int) int {
	return len(normalizedHourSet(state.LiveShare.PlayerHours[strconv.Itoa(playerID)]))
}

func liveShareCourtCost(state SessionState) int {
	return liveShareCourtHours(state) * state.Settings.CourtFeePerHour
}

func liveShareShuttleCost(state SessionState) int {
	return liveShareShuttleCount(state) * state.Settings.ShuttleFee
}

func liveShareShuttleCount(state SessionState) int {
	total := 0
	for _, quantity := range state.LiveShare.ShuttleHours {
		if quantity > 0 {
			total += quantity
		}
	}
	return total
}

func liveShareSessionCost(state SessionState) int {
	if state.Settings.SessionFee < 0 {
		return 0
	}
	return state.Settings.SessionFee
}

func liveShareTotalCost(state SessionState) int {
	return liveShareCourtCost(state) + liveShareShuttleCost(state) + liveShareSessionCost(state)
}

func liveSharePlayerCost(state SessionState, player Player) int {
	activeHours := liveShareActiveHours(state)
	if len(activeHours) == 0 {
		return 0
	}
	sessionCost := liveShareSessionCost(state)
	total := 0
	playerHours := normalizedHourSet(state.LiveShare.PlayerHours[strconv.Itoa(player.ID)])
	for _, hour := range playerHours {
		playerCount := liveSharePlayerCountForHour(state, hour)
		if playerCount == 0 {
			continue
		}
		hourCourtCost := liveShareCourtCountForHour(state, hour) * state.Settings.CourtFeePerHour
		hourShuttleCost := state.LiveShare.ShuttleHours[strconv.Itoa(hour)] * state.Settings.ShuttleFee
		// Session cost is not timestamped, so spread it across occupied hours before splitting that hour.
		numerator := (hourCourtCost+hourShuttleCost)*len(activeHours) + sessionCost
		denominator := len(activeHours) * playerCount
		total += (numerator + denominator - 1) / denominator
	}
	return total
}

func sanitizeLiveShareHours(input LiveShareHours, state SessionState) LiveShareHours {
	out := LiveShareHours{CourtHours: map[string][]int{}, PlayerHours: map[string][]int{}, ShuttleHours: map[string]int{}}
	courts := map[string]bool{}
	for _, court := range state.Settings.CourtNames {
		courts[court] = true
	}
	for court, hours := range input.CourtHours {
		if courts[court] {
			out.CourtHours[court] = normalizedHourSet(hours)
		}
	}
	players := map[string]bool{}
	for _, player := range state.Players {
		if player.Active {
			players[strconv.Itoa(player.ID)] = true
		}
	}
	for playerID, hours := range input.PlayerHours {
		if players[playerID] {
			out.PlayerHours[playerID] = normalizedHourSet(hours)
		}
	}
	for hourText, quantity := range input.ShuttleHours {
		hour, err := strconv.Atoi(hourText)
		if err != nil || hour < 1 || quantity <= 0 {
			continue
		}
		out.ShuttleHours[strconv.Itoa(hour)] = quantity
	}
	return out
}

func sessionFeeShare(state SessionState) int {
	count := activePlayerCount(state)
	if count == 0 || state.Settings.SessionFee <= 0 {
		return 0
	}
	return (state.Settings.SessionFee + count - 1) / count
}

func paymentPercent(state SessionState) int {
	total := totalRevenueExact(state)
	if total == 0 {
		return 0
	}
	return int(paidRevenueExact(state) * 100 / total)
}

func cancelledMatchCount(state SessionState) int {
	count := 0
	for _, match := range state.History {
		if isCancelledMatch(match) {
			count++
		}
	}
	return count
}

func availableCourtNames(state SessionState) []string {
	used := map[string]bool{}
	for _, match := range state.Live {
		if match.Court != "" {
			used[match.Court] = true
		}
	}
	available := []string{}
	for _, court := range state.Settings.CourtNames {
		if !used[court] {
			available = append(available, court)
		}
	}
	return available
}

func appendShuttleNumber(sequence string, number int) string {
	if sequence == "" {
		return strconv.Itoa(number)
	}
	return sequence + "," + strconv.Itoa(number)
}

func nextShuttleNumber(state *SessionState, brandID string) int {
	brandID = normalizedBrandID(brandID)
	sortReturnedShuttles(state.ReturnedShuttles)
	for index, item := range state.ReturnedShuttles {
		if normalizedBrandID(item.BrandID) == brandID {
			state.ReturnedShuttles = append(state.ReturnedShuttles[:index], state.ReturnedShuttles[index+1:]...)
			return item.Number
		}
	}
	maxNumber := 0
	legacyCount := 0
	allocationCount := map[int]int{}
	returnCount := map[int]int{}
	for _, match := range append(append([]Match{}, state.Live...), state.History...) {
		items := normalizedShuttleSeqItems(match, *state)
		if len(items) == 0 {
			legacyCount += match.Shuttles
			continue
		}
		for _, item := range items {
			if normalizedBrandID(item.BrandID) != brandID {
				continue
			}
			if item.Number > maxNumber {
				maxNumber = item.Number
			}
			allocationCount[item.Number]++
			if match.Status == "cancelled" && match.ShuttleReturned && normalizedBrandID(match.ReturnedShuttleBrandID) == brandID {
				returnCount[item.Number]++
			}
		}
	}
	for number := 1; number <= maxNumber; number++ {
		if allocationCount[number] > 0 && allocationCount[number] == returnCount[number] {
			return number
		}
	}
	if legacyCount > maxNumber {
		return legacyCount + 1
	}
	return maxNumber + 1
}

func normalizedBrandID(brandID string) string {
	if strings.TrimSpace(brandID) == "" {
		return defaultShuttleBrandID
	}
	return strings.TrimSpace(brandID)
}

func defaultShuttleBrand(settings Settings) ShuttleBrand {
	price := settings.ShuttleFee
	if price <= 0 {
		price = 85
	}
	return ShuttleBrand{ID: defaultShuttleBrandID, Name: defaultShuttleBrandName, Price: price, PriceSatang: int64(price) * 100, Active: true}
}

func activeShuttleBrands(settings Settings) []ShuttleBrand {
	brands := []ShuttleBrand{}
	for _, brand := range settings.ShuttleBrands {
		if brand.Active {
			brands = append(brands, brand)
		}
	}
	return brands
}

func selectableShuttleBrandID(state SessionState, brandID string) string {
	rawBrandID := strings.TrimSpace(brandID)
	brandID = normalizedBrandID(brandID)
	active := activeShuttleBrands(state.Settings)
	if len(active) == 0 {
		return defaultShuttleBrandID
	}
	if len(active) == 1 && rawBrandID == "" {
		return normalizedBrandID(active[0].ID)
	}
	if rawBrandID == "" && len(active) > 1 {
		return ""
	}
	for _, brand := range active {
		if normalizedBrandID(brand.ID) == brandID {
			return brandID
		}
	}
	if len(active) == 1 {
		return normalizedBrandID(active[0].ID)
	}
	return ""
}

func normalizedShuttleSeqItems(match Match, state SessionState) []ShuttleSeqItem {
	items := []ShuttleSeqItem{}
	for _, item := range match.ShuttleSeqItems {
		if item.Number > 0 {
			item.BrandID = normalizedBrandID(item.BrandID)
			items = append(items, item)
		}
	}
	if len(items) > 0 {
		return items
	}
	for _, number := range shuttleSequenceNumbers(match.ShuttleSeq) {
		items = append(items, ShuttleSeqItem{BrandID: defaultShuttleBrandID, Number: number})
	}
	return items
}

func returnedShuttleContains(items []ReturnedShuttle, target ReturnedShuttle) bool {
	for _, item := range items {
		if normalizedBrandID(item.BrandID) == normalizedBrandID(target.BrandID) && item.Number == target.Number {
			return true
		}
	}
	return false
}

func sortReturnedShuttles(items []ReturnedShuttle) {
	slices.SortFunc(items, func(a, b ReturnedShuttle) int {
		if normalizedBrandID(a.BrandID) < normalizedBrandID(b.BrandID) {
			return -1
		}
		if normalizedBrandID(a.BrandID) > normalizedBrandID(b.BrandID) {
			return 1
		}
		return a.Number - b.Number
	})
}

func shuttleSequenceNumbers(sequence string) []int {
	numbers := []int{}
	for _, part := range strings.Split(sequence, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		bounds := strings.Split(part, "-")
		start, startErr := strconv.Atoi(strings.TrimSpace(bounds[0]))
		end := start
		endErr := startErr
		if len(bounds) > 1 {
			end, endErr = strconv.Atoi(strings.TrimSpace(bounds[len(bounds)-1]))
		}
		if startErr != nil || endErr != nil {
			continue
		}
		if start > end {
			start, end = end, start
		}
		for number := start; number <= end; number++ {
			numbers = append(numbers, number)
		}
	}
	return numbers
}

func maxShuttleSequenceNumber(sequence string) int {
	maxNumber := 0
	for _, part := range strings.Split(sequence, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		bounds := strings.Split(part, "-")
		number, err := strconv.Atoi(strings.TrimSpace(bounds[len(bounds)-1]))
		if err == nil && number > maxNumber {
			maxNumber = number
		}
	}
	return maxNumber
}

func matchPlayers(match Match) []int {
	players := make([]int, 0, 4)
	seen := map[int]bool{}
	for _, id := range []int{match.A1, match.A2, match.B1, match.B2} {
		if id > 0 && !seen[id] {
			players = append(players, id)
			seen[id] = true
		}
	}
	return players
}

func coupleForPlayer(couples []Couple, id int) (Couple, bool) {
	for _, c := range couples {
		if c.A == id || c.B == id {
			return c, true
		}
	}
	return Couple{}, false
}

func removeCouplesForPlayers(couples []Couple, a, b int) []Couple {
	return slices.DeleteFunc(couples, func(c Couple) bool {
		return c.A == a || c.A == b || c.B == a || c.B == b
	})
}

func syncNewCouple(state *SessionState, a, b int) {
	source := playerByID(state.Players, a)
	if source == nil {
		return
	}
	for i := range state.Players {
		if state.Players[i].ID == b {
			state.Players[i].Level = source.Level
			state.Players[i].Coupon = source.Coupon
			return
		}
	}
}

func syncCoupledPlayerStatus(state *SessionState, id int) {
	couple, ok := coupleForPlayer(state.Couples, id)
	if !ok {
		return
	}
	source := playerByID(state.Players, id)
	if source == nil {
		return
	}
	mateID := couple.A
	if mateID == id {
		mateID = couple.B
	}
	for i := range state.Players {
		if state.Players[i].ID == mateID {
			state.Players[i].Level = source.Level
			state.Players[i].Coupon = source.Coupon
			return
		}
	}
}

func playerByID(players []Player, id int) *Player {
	for i := range players {
		if players[i].ID == id {
			return &players[i]
		}
	}
	return nil
}

func normalizeSettings(settings *Settings) {
	if settings.EntryFee < 0 {
		settings.EntryFee = 0
	}
	if settings.ClubEntryFee < 0 {
		settings.ClubEntryFee = 0
	}
	if settings.ClubEntryFee == 0 {
		settings.ClubEntryFee = settings.EntryFee
	}
	if settings.MemberEntryFees == nil {
		settings.MemberEntryFees = map[string]int{}
	}
	for id, fee := range settings.MemberEntryFees {
		if fee < 0 {
			settings.MemberEntryFees[id] = 0
		}
	}
	if settings.CourtFeePerHour < 0 {
		settings.CourtFeePerHour = 0
	}
	if settings.CourtFeePerHour == 0 {
		settings.CourtFeePerHour = 150
	}
	if settings.ShuttleFee < 0 {
		settings.ShuttleFee = 0
	}
	brands := []ShuttleBrand{}
	seenBrands := map[string]bool{}
	for _, brand := range settings.ShuttleBrands {
		brand.ID = normalizedBrandID(brand.ID)
		brand.Name = strings.TrimSpace(brand.Name)
		if brand.Name == "" || seenBrands[brand.ID] {
			continue
		}
		if brand.Price < 0 {
			brand.Price = 0
		}
		if brand.PriceSatang < 0 {
			brand.PriceSatang = 0
		}
		if brand.PriceSatang == 0 && brand.Price > 0 {
			brand.PriceSatang = int64(brand.Price) * 100
		}
		brand.Price = roundedBaht(brand.PriceSatang)
		seenBrands[brand.ID] = true
		brands = append(brands, brand)
	}
	if len(brands) == 0 {
		brands = []ShuttleBrand{defaultShuttleBrand(*settings)}
	}
	if len(activeShuttleBrands(Settings{ShuttleBrands: brands})) == 0 {
		brands[0].Active = true
	}
	settings.ShuttleBrands = brands
	settings.ShuttleFee = roundedBaht(settings.ShuttleBrands[0].PriceSatang)
	if settings.SessionFee < 0 {
		settings.SessionFee = 0
	}
	if len(settings.CourtNames) == 0 {
		settings.CourtNames = []string{"สนาม 1"}
	}
	settings.CourtCount = len(settings.CourtNames)
	if len(settings.Levels) == 0 {
		settings.Levels = []string{"เบา", "กลาง", "หนัก"}
	}
	settings.CrossLevelRange = 1
	if settings.RandomPriority != "games" {
		settings.RandomPriority = "level"
	}
	if strings.TrimSpace(settings.AnnouncementTemplate) == "" {
		settings.AnnouncementTemplate = defaultAnnouncementTemplate
	}
}

func mergeMemberEntryFees(settings *Settings, memberTypes []MemberType) {
	if settings.MemberEntryFees == nil {
		settings.MemberEntryFees = map[string]int{}
	}
	for _, memberType := range memberTypes {
		if _, exists := settings.MemberEntryFees[memberType.ID]; !exists {
			fee := 0
			if memberType.Code == "general" {
				fee = settings.EntryFee
			} else if memberType.Code == "club" {
				fee = settings.ClubEntryFee
			}
			settings.MemberEntryFees[memberType.ID] = fee
		}
		if memberType.Code == "general" {
			settings.EntryFee = settings.MemberEntryFees[memberType.ID]
		} else if memberType.Code == "club" {
			settings.ClubEntryFee = settings.MemberEntryFees[memberType.ID]
		}
	}
}

func normalizeSessionType(value string) string {
	if value == "liveShare" {
		return "liveShare"
	}
	return "liveMatch"
}

func sessionType(state SessionState) string {
	return normalizeSessionType(state.Session.Type)
}

func isLiveShare(state SessionState) bool {
	return sessionType(state) == "liveShare"
}

func normalizeLiveShareState(state *SessionState) {
	state.Session.Type = sessionType(*state)
	if state.LiveShare.CourtHours == nil {
		state.LiveShare.CourtHours = map[string][]int{}
	}
	if state.LiveShare.PlayerHours == nil {
		state.LiveShare.PlayerHours = map[string][]int{}
	}
	if state.LiveShare.ShuttleHours == nil {
		state.LiveShare.ShuttleHours = map[string]int{}
	}
	if isLiveShare(*state) {
		state.Settings.StartMatchWithShuttle = false
	}
}

func normalizedHourSet(hours []int) []int {
	seen := map[int]bool{}
	out := []int{}
	for _, hour := range hours {
		if hour < 1 || seen[hour] {
			continue
		}
		seen[hour] = true
		out = append(out, hour)
	}
	slices.Sort(out)
	return out
}

func applySessionValidity(state *SessionState, createdAt time.Time) {
	if createdAt.IsZero() {
		createdAt = time.Now().UTC()
	}
	expiresAt := createdAt.Add(72 * time.Hour)
	state.Session.CreatedAt = formatBangkokTime(createdAt)
	state.Session.ExpiresAt = formatBangkokTime(expiresAt)
	applySessionReadOnly(state, createdAt)
}

func applySessionReadOnly(state *SessionState, createdAt time.Time) {
	if createdAt.IsZero() {
		createdAt = time.Now().UTC()
	}
	now := time.Now().UTC()
	readOnly := false
	reason := ""
	if now.After(createdAt.Add(72 * time.Hour)) {
		readOnly = true
		reason = "three_days"
	} else if now.After(createdAt.Add(24*time.Hour)) && activePlayersAllPaid(*state) {
		readOnly = true
		reason = "paid_complete_24h"
	}
	state.Session.ReadOnly = readOnly
	state.Session.ReadOnlyReason = reason
	state.Session.Expired = readOnly
}

func activePlayersAllPaid(state SessionState) bool {
	active := 0
	for _, player := range state.Players {
		if !player.Active {
			continue
		}
		active++
		if !player.Paid {
			return false
		}
	}
	return active > 0
}

func readOnlySessionMessage(state SessionState) string {
	if state.Session.ReadOnlyReason == "paid_complete_24h" {
		return "session นี้ชำระครบและเกิน 1 วันแล้ว เปิดดูย้อนหลังได้ แต่ต้องสร้าง session ใหม่เพื่อจัดต่อ"
	}
	return "session นี้ครบ 3 วันแล้ว เปิดดูย้อนหลังได้ แต่ต้องสร้าง session ใหม่เพื่อจัดต่อ"
}

func formatBangkokTime(value time.Time) string {
	location, err := time.LoadLocation("Asia/Bangkok")
	if err != nil {
		return value.UTC().Add(7 * time.Hour).Format("2006-01-02 15:04")
	}
	return value.In(location).Format("2006-01-02 15:04")
}

func isSessionWrite(method string) bool {
	return method == http.MethodPost || method == http.MethodPut || method == http.MethodPatch || method == http.MethodDelete
}

func firstLevel(state SessionState) string {
	if len(state.Settings.Levels) == 0 {
		return "middle"
	}
	return state.Settings.Levels[0]
}

func paginate[T any](items []T, r *http.Request) ([]T, int, int) {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	pageSize, _ := strconv.Atoi(r.URL.Query().Get("pageSize"))
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}
	start := (page - 1) * pageSize
	if start >= len(items) {
		return []T{}, page, pageSize
	}
	end := start + pageSize
	if end > len(items) {
		end = len(items)
	}
	return items[start:end], page, pageSize
}

func firstCourt(state SessionState) string {
	if len(state.Settings.CourtNames) == 0 {
		return "สนาม 1"
	}
	return state.Settings.CourtNames[0]
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func nowHHMM() string {
	location, err := time.LoadLocation("Asia/Bangkok")
	if err != nil {
		return time.Now().UTC().Add(7 * time.Hour).Format("15:04")
	}
	return time.Now().In(location).Format("15:04")
}

func randHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	return hex.EncodeToString(b)
}

func (a *app) withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		startedAt := time.Now()
		monitoredWriter := &monitoringResponseWriter{ResponseWriter: w}
		w = monitoredWriter
		requestID := randHex(12)
		requestIP := clientIP(r)
		ctx := context.WithValue(r.Context(), requestIDContextKey, requestID)
		ctx = context.WithValue(ctx, requestIPContextKey, requestIP)
		r = r.WithContext(ctx)
		defer a.observeAPIRequest(r, monitoredWriter, startedAt)
		w.Header().Set("X-Request-ID", requestID)
		origin := r.Header.Get("Origin")
		allowed := origin == ""
		for _, candidate := range strings.Split(os.Getenv("APP_ALLOWED_ORIGINS")+","+os.Getenv("APP_BASE_URL")+","+os.Getenv("POS_BASE_URL")+","+os.Getenv("TOURNAMENT_BASE_URL"), ",") {
			if strings.TrimSpace(candidate) != "" && strings.EqualFold(strings.TrimRight(origin, "/"), strings.TrimRight(strings.TrimSpace(candidate), "/")) {
				allowed = true
				break
			}
		}
		if !allowed {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "origin not allowed"})
			return
		}
		if origin != "" {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Add("Vary", "Origin")
		}
		w.Header().Set("Access-Control-Allow-Credentials", "true")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-CSRF-Token, X-Backoffice-Username, X-Backoffice-Password, X-LiveMatch-View, X-Session-Version")
		w.Header().Set("Access-Control-Allow-Methods", "GET,POST,PUT,PATCH,DELETE,OPTIONS")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src 'self' https://accounts.google.com https://oauth2.googleapis.com")
		if strings.HasPrefix(strings.ToLower(os.Getenv("APP_BASE_URL")), "https://") {
			w.Header().Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		csrfCookie, csrfErr := r.Cookie("livematch_csrf")
		csrfToken := ""
		if csrfErr == nil {
			csrfToken = csrfCookie.Value
		}
		if csrfToken == "" {
			csrfToken = randHex(24)
			secure := r.TLS != nil || strings.EqualFold(os.Getenv("COOKIE_SECURE"), "true")
			http.SetCookie(w, &http.Cookie{Name: "livematch_csrf", Value: csrfToken, Path: "/", Secure: secure, SameSite: http.SameSiteStrictMode, MaxAge: int((7 * 24 * time.Hour).Seconds())})
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		unsafe := r.Method == http.MethodPost || r.Method == http.MethodPut || r.Method == http.MethodPatch || r.Method == http.MethodDelete
		_, hasAdminSession := readSessionCookie(r, adminSessionKind)
		_, hasBackofficeSession := readSessionCookie(r, backofficeSessionKind)
		_, hasPublicSession := readSessionCookie(r, publicSessionKind)
		_, hasPOSStaffSession := readSessionCookie(r, posStaffSessionKind)
		_, hasTournamentStaffSession := readSessionCookie(r, tournamentStaffSessionKind)
		_, hasTournamentDirectorSession := readSessionCookie(r, tournamentDirectorSessionKind)
		if unsafe && !tournamentHandoffFromMatch(r) && (hasAdminSession || hasBackofficeSession || hasPublicSession || hasPOSStaffSession || hasTournamentStaffSession || hasTournamentDirectorSession) && r.Header.Get("X-CSRF-Token") != csrfToken {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "invalid csrf token"})
			return
		}
		r = a.refreshRequestSessions(w, r)
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	if w.Header().Get("Cache-Control") == "" {
		w.Header().Set("Cache-Control", "no-store")
	}
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("write json: %v", err)
	}
}
