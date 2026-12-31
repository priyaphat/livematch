package main

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
)

//go:embed telegram_stock.sql
var telegramSchema string

type telegramAccount struct{ token, fingerprint, chat string }

func (c telegramAccount) ready() bool { return c.token != "" && c.chat != "" }

type bookingEvents struct {
	Pending       bool `json:"pending"`
	AutoApproved  bool `json:"autoApproved"`
	AutoRejected  bool `json:"autoRejected"`
	AdminApproved bool `json:"adminApproved"`
	AdminRejected bool `json:"adminRejected"`
}

type bookingEvent int

const (
	pendingReview bookingEvent = iota
	autoApproved
	autoRejected
	adminApproved
	adminRejected
)

func (s telegramLink) allowsBooking(event bookingEvent) bool {
	if !s.BookingOn {
		return false
	}
	switch event {
	case pendingReview:
		return s.BookingEvents.Pending
	case autoApproved:
		return s.BookingEvents.AutoApproved
	case autoRejected:
		return s.BookingEvents.AutoRejected
	case adminApproved:
		return s.BookingEvents.AdminApproved
	case adminRejected:
		return s.BookingEvents.AdminRejected
	}
	return false
}

type telegramLink struct {
	BookingEvents      bookingEvents `json:"bookingEvents"`
	Source             string        `json:"source"`
	Revision           int64         `json:"revision"`
	POSOn              bool          `json:"posOn"`
	BookingOn          bool          `json:"bookingOn"`
	Primary            bool          `json:"primary"`
	Secondary          bool          `json:"secondary"`
	SecondaryAvailable bool          `json:"secondaryAvailable"`
	PrimaryName        string        `json:"primaryName"`
	SecondaryName      string        `json:"secondaryName"`
	POSChat            string        `json:"posChat"`
	BookingChat        string        `json:"bookingChat"`
	POSConfigured      bool          `json:"posConfigured"`
	BookingConfigured  bool          `json:"bookingConfigured"`
	pos, booking       telegramAccount
}
type telegramInput struct {
	BookingEvents *bookingEvents `json:"bookingEvents,omitempty"`
	Source        string         `json:"source"`
	Revision      int64          `json:"revision"`
	Enabled       bool           `json:"enabled"`
	Primary       bool           `json:"primary"`
	Secondary     bool           `json:"secondary"`
	BotToken      string         `json:"botToken"`
	ChatID        string         `json:"chatId"`
}

func (s telegramLink) target(system string) telegramAccount {
	if s.Source != "" {
		system = s.Source
	}
	if system == "pos" {
		return s.pos
	}
	return s.booking
}

type telegramReader interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func readTelegramLink(ctx context.Context, db telegramReader, id string) (telegramLink, error) {
	var s telegramLink
	err := db.QueryRowContext(ctx, `select coalesce(t.source,''),coalesce(t.revision,0),coalesce(t.pos_enabled,false),coalesce(t.booking_enabled,true),
 coalesce(t.watch_primary,true),coalesce(t.watch_secondary,false),coalesce(t.pos_token,''),coalesce(t.pos_fingerprint,''),coalesce(t.pos_chat,''),
 coalesce(b.telegram_bot_token,''),coalesce(b.telegram_bot_fingerprint,''),coalesce(b.telegram_chat_id,''),
 coalesce(p.secondary_stock_enabled,false),coalesce(p.primary_stock_name,'สต็อกหลัก'),coalesce(p.secondary_stock_name,'สต็อกรอง'),
 coalesce(t.booking_pending,true),coalesce(t.booking_auto_approved,true),coalesce(t.booking_auto_rejected,true),
 coalesce(t.booking_admin_approved,false),coalesce(t.booking_admin_rejected,false)
 from admin_users a left join telegram_preferences t on t.admin_id=a.id left join booking_settings b on b.admin_id=a.id
 left join pos_settings p on p.admin_id=a.id where a.id=$1`, id).Scan(&s.Source, &s.Revision, &s.POSOn, &s.BookingOn, &s.Primary, &s.Secondary,
		&s.pos.token, &s.pos.fingerprint, &s.pos.chat, &s.booking.token, &s.booking.fingerprint, &s.booking.chat, &s.SecondaryAvailable, &s.PrimaryName, &s.SecondaryName,
		&s.BookingEvents.Pending, &s.BookingEvents.AutoApproved, &s.BookingEvents.AutoRejected, &s.BookingEvents.AdminApproved, &s.BookingEvents.AdminRejected)
	s.POSChat, s.BookingChat = s.pos.chat, s.booking.chat
	s.POSConfigured, s.BookingConfigured = s.pos.ready(), s.booking.ready()
	return s, err
}

var errTelegramSave = errors.New("บันทึกการตั้งค่า Telegram ไม่สำเร็จ")

func reserveTelegramBot(ctx context.Context, tx *sql.Tx, id, token string) error {
	fingerprint := tokenDigest(token)
	if _, err := tx.ExecContext(ctx, `select pg_advisory_xact_lock(hashtextextended($1,0))`, fingerprint); err != nil {
		return errTelegramSave
	}
	var taken bool
	if err := tx.QueryRowContext(ctx, `select exists(select 1 from booking_settings where admin_id<>$1 and telegram_bot_fingerprint=$2)
 or exists(select 1 from telegram_preferences where admin_id<>$1 and pos_fingerprint=$2)
 or ($1<>'' and exists(select 1 from system_settings where key='telegramBotToken' and value=$3))`, id, fingerprint, token).Scan(&taken); err != nil {
		return errTelegramSave
	}
	if taken {
		return errors.New("บอตนี้ถูกใช้งานกับบัญชีอื่นหรือ Backoffice แล้ว")
	}
	return nil
}

// Serialize changes to both forms. Only the system being edited can update its own credentials.
func (a *app) saveTelegramLink(ctx context.Context, tx *sql.Tx, id, system string, in telegramInput) error {
	// Booking updates already take this row lock. Use the same order from the POS side.
	if _, err := tx.ExecContext(ctx, "select 1 from booking_settings where admin_id=$1 for update", id); err != nil {
		return errTelegramSave
	}
	if _, err := tx.ExecContext(ctx, `insert into telegram_preferences(admin_id) values($1) on conflict do nothing`, id); err != nil {
		return errTelegramSave
	}
	if _, err := tx.ExecContext(ctx, `select 1 from telegram_preferences where admin_id=$1 for update`, id); err != nil {
		return errTelegramSave
	}
	old, err := readTelegramLink(ctx, tx, id)
	if err != nil {
		return errTelegramSave
	}
	if old.Revision != in.Revision {
		return errors.New("การตั้งค่า Telegram เปลี่ยนไปแล้ว กรุณาโหลดหน้าใหม่")
	}
	if in.Source != "" && in.Source != "booking" && in.Source != "pos" {
		return errTelegramSave
	}
	s := old
	s.Source = in.Source
	own := &s.booking
	if system == "pos" {
		own = &s.pos
		s.POSOn, s.Primary, s.Secondary = in.Enabled, in.Primary, in.Secondary && s.SecondaryAvailable
		if s.POSOn && !s.Primary && !s.Secondary {
			return errors.New("เลือกคลังที่ต้องการรับแจ้งเตือนอย่างน้อยหนึ่งคลัง")
		}
	} else {
		s.BookingOn = in.Enabled
		if in.BookingEvents != nil {
			s.BookingEvents = *in.BookingEvents
		}
	}
	if s.Source == "" || s.Source == system {
		token := strings.TrimSpace(in.BotToken)
		if token != "" {
			if !validTelegramBotToken(token) {
				return errors.New("รูปแบบ Bot Token ไม่ถูกต้อง")
			}
			if err = reserveTelegramBot(ctx, tx, id, token); err != nil {
				return err
			}
			own.token, err = encryptSecret(token)
			if err != nil {
				return errors.New("เซิร์ฟเวอร์ยังไม่ได้ตั้งค่าการเข้ารหัส Telegram")
			}
			own.fingerprint = tokenDigest(token)
		}
		own.chat = strings.TrimSpace(in.ChatID)
		if len(own.chat) > 128 || strings.ContainsAny(own.chat, " \r\n\t") {
			return errors.New("Chat ID ไม่ถูกต้อง")
		}
	}
	if system == "booking" && s.Source != "pos" && in.Enabled && !s.booking.ready() && old.Source != "pos" {
		return errors.New("กรุณาตั้งค่า Bot Token และ Chat ID ให้ครบ")
	}
	if s.Source != "" && !s.target(system).ready() {
		return errors.New("กรุณาตั้งค่า Bot Token และ Chat ID ของระบบต้นทางก่อน")
	}
	if old.Source != s.Source && s.Source != "" {
		var allowed bool
		if err = tx.QueryRowContext(ctx, `select booking_enabled and pos_enabled from admin_features where admin_id=$1`, id).Scan(&allowed); err != nil || !allowed {
			return errors.New("ต้องเปิดสิทธิ์ทั้งระบบจองสนามและ POS เพื่อใช้งานร่วมกัน")
		}
	}
	// Turning sharing off must never keep forwarding to the borrowed destination.
	if old.Source == "booking" && s.Source != "booking" && !s.pos.ready() {
		s.POSOn = false
	}
	if old.Source == "pos" && s.Source != "pos" && !s.booking.ready() {
		s.BookingOn = false
	}
	if s.POSOn && !s.target("pos").ready() {
		return errors.New("กรุณาตั้งค่า Bot Token และ Chat ID ให้ครบ")
	}
	if _, err = tx.ExecContext(ctx, `update telegram_preferences set source=$2,pos_token=$3,pos_fingerprint=$4,pos_chat=$5,
 booking_enabled=$6,pos_enabled=$7,watch_primary=$8,watch_secondary=$9,revision=revision+1,
 booking_pending=$10,booking_auto_approved=$11,booking_auto_rejected=$12,booking_admin_approved=$13,booking_admin_rejected=$14 where admin_id=$1`,
		id, s.Source, s.pos.token, s.pos.fingerprint, s.pos.chat, s.BookingOn, s.POSOn, s.Primary, s.Secondary,
		s.BookingEvents.Pending, s.BookingEvents.AutoApproved, s.BookingEvents.AutoRejected, s.BookingEvents.AdminApproved, s.BookingEvents.AdminRejected); err != nil {
		return errTelegramSave
	}
	if s.booking != old.booking {
		if _, err = tx.ExecContext(ctx, `update booking_settings set telegram_bot_token=$2,telegram_bot_fingerprint=$3,telegram_chat_id=$4 where admin_id=$1`, id, s.booking.token, s.booking.fingerprint, s.booking.chat); err != nil {
			return errTelegramSave
		}
	}
	if !s.POSOn || old.target("pos") != s.target("pos") {
		if _, err = tx.ExecContext(ctx, "delete from pos_telegram_outbox where admin_id=$1", id); err != nil {
			return errTelegramSave
		}
	}
	if s.POSOn {
		primary := s.Primary && (!old.POSOn || !old.Primary)
		secondary := s.Secondary && s.SecondaryAvailable && (!old.POSOn || !old.Secondary)
		if primary || secondary {
			location := "both"
			if !secondary {
				location = "primary"
			} else if !primary {
				location = "secondary"
			}
			// Freeze the summary now, so a sale after activation cannot appear in both the summary and its own alert.
			summary, e := stockSummary(ctx, tx, id, s, primary, secondary)
			if e != nil {
				return errTelegramSave
			}
			if _, err = tx.ExecContext(ctx, "insert into pos_telegram_outbox(admin_id,location,summary_text) values($1,$2,$3)", id, location, summary); err != nil {
				return errTelegramSave
			}
		}
	}
	before, after := old.target("booking"), s.target("booking")
	if before.token != after.token || old.BookingOn != s.BookingOn || before.ready() != after.ready() {
		hook, hash := "", ""
		if s.BookingOn && after.ready() {
			// A POS owner may link a bot before the first visit to the booking dashboard.
			publicToken := randHex(24)
			if _, err = tx.ExecContext(ctx, "insert into booking_settings(admin_id,public_token_hash,public_token) values($1,$2,$3) on conflict (admin_id) do nothing", id, tokenDigest(publicToken), publicToken); err != nil {
				return errTelegramSave
			}
			token, e := decryptSecret(after.token)
			if e != nil {
				return errTelegramSave
			}
			secret := randHex(20)
			hook, hash = randHex(12), tokenDigest(secret)
			timed, cancel := context.WithTimeout(ctx, 8*time.Second)
			defer cancel()
			if a.setAdminTelegramWebhook(timed, token, hook, secret) != nil {
				return errors.New("ตั้งค่า Telegram webhook ไม่สำเร็จ กรุณาตรวจสอบบอต")
			}
		}
		if _, err = tx.ExecContext(ctx, `update booking_settings set telegram_webhook_id=$2,telegram_secret_hash=$3 where admin_id=$1`, id, hook, hash); err != nil {
			return errTelegramSave
		}
	}
	return nil
}

func (a *app) posTelegramSettings(w http.ResponseWriter, r *http.Request, user adminUser) {
	ctx := r.Context()
	if r.Method == http.MethodPut {
		var input telegramInput
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&input) != nil {
			writeJSON(w, 400, map[string]string{"error": "ข้อมูลไม่ถูกต้อง"})
			return
		}
		tx, err := a.db.BeginTx(ctx, nil)
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": errTelegramSave.Error()})
			return
		}
		defer tx.Rollback()
		if err = a.saveTelegramLink(ctx, tx, user.ID, "pos", input); err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		if tx.Commit() != nil {
			writeJSON(w, 500, map[string]string{"error": errTelegramSave.Error()})
			return
		}
		a.insertActivityLog(ctx, "admin", user.ID, "update_pos_telegram", "telegram_preferences", user.ID, map[string]any{"source": input.Source, "enabled": input.Enabled})
	} else if r.Method != http.MethodGet {
		w.WriteHeader(405)
		return
	}
	s, err := readTelegramLink(ctx, a.db, user.ID)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "โหลดการตั้งค่า Telegram ไม่สำเร็จ"})
		return
	}
	writeJSON(w, 200, s)
}
