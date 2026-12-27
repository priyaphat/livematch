package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/mail"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

type adminAccountInput struct {
	Name            string  `json:"name"`
	Email           string  `json:"email"`
	Phone           string  `json:"phone"`
	Image           *string `json:"image"`
	Password        string  `json:"password"`
	CurrentPassword string  `json:"currentPassword"`
	Confirmation    string  `json:"confirmation"`
}

func revokeAdminAccountSessions(ctx context.Context, tx *sql.Tx, id string) error {
	for _, query := range []string{
		"update admin_sessions set revoked_at=coalesce(revoked_at,now()) where admin_id=$1",
		"update pos_staff_sessions set revoked_at=coalesce(revoked_at,now()) where staff_id in (select id from pos_staff where admin_id=$1)",
		"update tournament_staff_sessions set revoked_at=coalesce(revoked_at,now()) where staff_id in (select id from tournament_staff where admin_id=$1)",
		"update tournament_director_sessions set revoked_at=coalesce(revoked_at,now()) where official_id in (select id from tournament_officials where admin_id=$1)",
		"delete from password_reset_tokens where admin_id=$1",
		"delete from email_verification_tokens where admin_id=$1",
	} {
		if _, err := tx.ExecContext(ctx, query, id); err != nil {
			return err
		}
	}
	return nil
}

func (a *app) handleOwnAdminProfile(w http.ResponseWriter, r *http.Request, user adminUser) {
	if r.Method == http.MethodGet {
		var name, email, phone, image string
		if err := a.db.QueryRowContext(r.Context(), "select name,email,profile_phone,profile_image from admin_users where id=$1 and disabled_at is null", user.ID).Scan(&name, &email, &phone, &image); err != nil {
			writeJSON(w, 404, map[string]string{"error": "ไม่พบบัญชี"})
			return
		}
		writeJSON(w, 200, map[string]string{"name": name, "email": email, "phone": phone, "image": image})
		return
	}
	a.mutateAdminAccount(w, r, user.ID, user.ID, true)
}

func (a *app) handleBackofficeAdminAccount(w http.ResponseWriter, r *http.Request, actor, id string) {
	a.mutateAdminAccount(w, r, actor, id, false)
}

func (a *app) mutateAdminAccount(w http.ResponseWriter, r *http.Request, actor, id string, self bool) {
	fail := func(status int, message string) { writeJSON(w, status, map[string]string{"error": message}) }
	var b adminAccountInput
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 3<<20)).Decode(&b) != nil {
		fail(400, "ข้อมูลไม่ถูกต้อง")
		return
	}
	ctx := r.Context()
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		fail(500, "บันทึกไม่สำเร็จ")
		return
	}
	defer tx.Rollback()
	creating := id == ""
	if !creating && r.Method == http.MethodDelete {
		if self || b.Confirmation != "delete" {
			fail(400, "กรุณาพิมพ์ delete เพื่อยืนยัน")
			return
		}
		res, err := tx.ExecContext(ctx, "update admin_users set disabled_at=coalesce(disabled_at,now()),updated_at=now() where id=$1", id)
		if err != nil {
			fail(500, "ปิดบัญชีไม่สำเร็จ")
			return
		}
		if n, _ := res.RowsAffected(); n == 0 {
			fail(404, "ไม่พบบัญชี")
			return
		}
		if err = revokeAdminAccountSessions(ctx, tx, id); err != nil {
			fail(500, "ปิด session ไม่สำเร็จ")
			return
		}
		if err = a.insertActivityLogTx(ctx, tx, "backoffice", actor, "disable_admin_account", "admin_user", id, map[string]any{}); err != nil || tx.Commit() != nil {
			fail(500, "ปิดบัญชีไม่สำเร็จ")
			return
		}
		writeJSON(w, 200, map[string]string{"status": "disabled"})
		return
	}
	b.Name = strings.TrimSpace(b.Name)
	b.Email = normalizeEmail(b.Email)
	b.Phone = strings.TrimSpace(b.Phone)
	if b.Name == "" || len(b.Name) > 200 || len(b.Phone) > 40 {
		fail(400, "กรุณากรอกชื่อและเบอร์โทรให้ถูกต้อง")
		return
	}
	if !self {
		parsed, parseErr := mail.ParseAddress(b.Email)
		if parseErr != nil || parsed.Address != b.Email || len(b.Email) > 254 {
			fail(400, "กรุณากรอกอีเมลให้ถูกต้อง")
			return
		}
	}
	if b.Image != nil && (!validImageData(*b.Image, true) || len(*b.Image) > 2<<20) {
		fail(400, "รูปโปรไฟล์ไม่ถูกต้องหรือเกินขนาด")
		return
	}
	if (creating || b.Password != "") && (len(b.Password) < 8 || len(b.Password) > 72) {
		fail(400, "รหัสผ่านต้องมี 8–72 ไบต์")
		return
	}
	if !self {
		if _, err = tx.ExecContext(ctx, "select pg_advisory_xact_lock(hashtext($1))", "pos-login-email:"+b.Email); err != nil {
			fail(500, "บันทึกไม่สำเร็จ")
			return
		}
		var inUse bool
		if err = tx.QueryRowContext(ctx, `select exists(select 1 from admin_users where lower(email)=lower($1) and id<>$2 union all select 1 from pos_staff where lower(email)=lower($1))`, b.Email, id).Scan(&inUse); err != nil {
			fail(500, "ตรวจสอบอีเมลไม่สำเร็จ")
			return
		}
		if inUse {
			fail(409, "อีเมลนี้ถูกใช้งานแล้ว")
			return
		}
	}
	var passwordHash, oldEmail string
	var disabled bool
	if !creating {
		err = tx.QueryRowContext(ctx, "select email,password_hash,disabled_at is not null from admin_users where id=$1 for update", id).Scan(&oldEmail, &passwordHash, &disabled)
		if errors.Is(err, sql.ErrNoRows) {
			fail(404, "ไม่พบบัญชี")
			return
		}
		if err != nil {
			fail(500, "บันทึกไม่สำเร็จ")
			return
		}
		if self {
			if disabled {
				fail(http.StatusForbidden, "บัญชีถูกปิดใช้งาน")
				return
			}
			if b.Email != "" && b.Email != normalizeEmail(oldEmail) {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "อีเมลแอดมินแก้ไขได้ผ่าน Backoffice เท่านั้น", "code": "owner_email_locked"})
				return
			}
			if b.Password != "" && bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(b.CurrentPassword)) != nil {
				fail(403, "กรุณาระบุรหัสผ่านปัจจุบันให้ถูกต้อง")
				return
			}
		}
	}
	if b.Password != "" {
		raw, err := bcrypt.GenerateFromPassword([]byte(b.Password), bcrypt.DefaultCost)
		if err != nil {
			fail(400, "รหัสผ่านไม่ถูกต้อง")
			return
		}
		passwordHash = string(raw)
	}
	if creating {
		id = "admin-" + randHex(8)
		_, err = tx.ExecContext(ctx, `insert into admin_users(id,name,email,password_hash,verified_at,profile_phone) values($1,$2,$3,$4,now(),$5)`, id, b.Name, b.Email, passwordHash, b.Phone)
	} else {
		var image any
		if b.Image != nil {
			image = *b.Image
		}
		if self {
			_, err = tx.ExecContext(ctx, `update admin_users set name=$2,password_hash=$3,profile_phone=$4,profile_image=coalesce($5,profile_image),updated_at=now() where id=$1`, id, b.Name, passwordHash, b.Phone, image)
		} else {
			_, err = tx.ExecContext(ctx, `update admin_users set name=$2,email=$3,password_hash=$4,profile_phone=$5,profile_image=coalesce($6,profile_image),verified_at=coalesce(verified_at,now()),updated_at=now() where id=$1`, id, b.Name, b.Email, passwordHash, b.Phone, image)
		}
	}
	if err != nil {
		fail(500, "บันทึกบัญชีไม่สำเร็จ")
		return
	}
	if !creating && (b.Password != "" || (!self && b.Email != oldEmail)) {
		if err = revokeAdminAccountSessions(ctx, tx, id); err != nil {
			fail(500, "ยกเลิก session ไม่สำเร็จ")
			return
		}
	}
	actorType := "backoffice"
	if self {
		actorType = "admin"
	}
	if err = a.insertActivityLogTx(ctx, tx, actorType, actor, "update_admin_account", "admin_user", id, map[string]any{"created": creating, "passwordChanged": b.Password != ""}); err != nil || tx.Commit() != nil {
		fail(500, "บันทึกบัญชีไม่สำเร็จ")
		return
	}
	writeJSON(w, 200, map[string]any{"id": id, "status": "ok", "reauthenticate": self && b.Password != ""})
}
