package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const mediaURLPrefix = "/api/media/"
const maxManagedImageBytes = 16 << 20

func mediaStorageDir() string {
	if dir := strings.TrimSpace(os.Getenv("MEDIA_STORAGE_DIR")); dir != "" {
		return dir
	}
	return "/var/lib/livematch/media"
}

func (a *app) migrateMediaSchema(ctx context.Context) error {
	_, err := a.db.ExecContext(ctx, `
		create table if not exists media_files (
			id text primary key, owner_scope text not null, kind text not null,
			storage_key text not null unique, mime_type text not null,
			size_bytes bigint not null, sha256 text not null, created_at timestamptz not null default now(),
			staged_until timestamptz
		);
		alter table media_files add column if not exists recovery_data bytea;
		create table if not exists media_orphan_candidates (
			root_name text not null, storage_key text not null, fingerprint text not null,
			first_seen timestamptz not null default now(), primary key(root_name,storage_key)
		);
		create table if not exists media_migration_candidates (
			source_table text not null, source_id text not null, source_column text not null,
			source_hash text not null, replacement text not null, file_urls text[] not null,
			primary key(source_table,source_id,source_column)
		);
		alter table members add column if not exists avatar_file_url text not null default '';
	`)
	return err
}

type mediaWriter interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func writeMediaImage(ctx context.Context, db mediaWriter, owner, kind string, raw []byte, staged bool) (string, error) {
	if len(raw) == 0 || len(raw) > maxManagedImageBytes || owner == "" {
		return "", errors.New("ขนาดหรือเจ้าของรูปไม่ถูกต้อง")
	}
	mime, valid := detectMemberAvatar(raw)
	if !valid {
		return "", errors.New("รองรับรูป JPEG, PNG และ WebP")
	}
	if config, _, err := image.DecodeConfig(bytes.NewReader(raw)); err != nil || config.Width < 1 || config.Height < 1 {
		return "", errors.New("อ่านโครงสร้างไฟล์รูปไม่สำเร็จ")
	}
	ext := map[string]string{"image/jpeg": ".jpg", "image/png": ".png", "image/webp": ".webp"}[mime]
	id := "mf-" + randHex(20)
	key := id + ext
	root, err := os.OpenRoot(mediaStorageDir())
	if errors.Is(err, os.ErrNotExist) {
		if err = os.MkdirAll(mediaStorageDir(), 0o750); err == nil {
			root, err = os.OpenRoot(mediaStorageDir())
		}
	}
	if err != nil {
		return "", err
	}
	defer root.Close()
	file, err := root.OpenFile(key+".tmp", os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o640)
	if err != nil {
		return "", err
	}
	defer root.Remove(key + ".tmp")
	_, err = file.Write(raw)
	if err == nil {
		err = file.Sync()
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return "", err
	}
	saved, err := root.ReadFile(key + ".tmp")
	digest := sha256.Sum256(raw)
	if err != nil || sha256.Sum256(saved) != digest {
		return "", errors.New("ตรวจสอบไฟล์ที่บันทึกไม่สำเร็จ")
	}
	if err = root.Rename(key+".tmp", key); err != nil {
		return "", err
	}
	var recovery []byte
	if kind == "pos" {
		recovery = raw
	}
	_, err = db.ExecContext(ctx, `insert into media_files(id,owner_scope,kind,storage_key,mime_type,size_bytes,sha256,staged_until,recovery_data)
		values ($1,$2,$3,$4,$5,$6,$7,case when $8 then now()+interval '24 hours' end,$9)`,
		id, owner, kind, key, mime, len(raw), hex.EncodeToString(digest[:]), staged, recovery)
	if err != nil {
		return "", err
	}
	return mediaURLPrefix + id, nil
}

// Store a new uniquely named upload, validate the actual bytes on disk and
// publish atomically. Never overwrite an existing referenced upload.
func writeVerifiedUpload(directory, key string, raw []byte) error {
	if !filepath.IsLocal(filepath.FromSlash(key)) {
		return errors.New("invalid upload path")
	}
	if err := os.MkdirAll(directory, 0o750); err != nil {
		return err
	}
	root, err := os.OpenRoot(directory)
	if err != nil {
		return err
	}
	defer root.Close()
	key = filepath.FromSlash(key)
	if err = root.MkdirAll(filepath.Dir(key), 0o750); err != nil {
		return err
	}
	tmp := key + "." + randHex(8) + ".tmp"
	f, err := root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o640)
	if err != nil {
		return err
	}
	defer root.Remove(tmp)
	_, err = f.Write(raw)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err = verifyMediaFile(root, mediaAuditRecord{key: tmp, size: int64(len(raw)), checksum: fmt.Sprintf("%x", sha256.Sum256(raw))}); err != nil {
		return err
	}
	return root.Link(tmp, key)
}

func externalizeImage(ctx context.Context, db mediaWriter, owner, kind, value string) (string, error) {
	if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(value)), "data:image/") {
		return value, nil
	}
	raw, err := decodeDataURL(value)
	if err != nil {
		return "", err
	}
	return writeMediaImage(ctx, db, owner, kind, raw, false)
}

func externalizeImages(ctx context.Context, db mediaWriter, owner, kind string, values ...*string) error {
	for _, value := range values {
		if id := managedImageID(*value); id != "" {
			// Verify only a newly staged attachment. An old missing image should
			// not prevent an otherwise unrelated settings or product edit.
			var record mediaAuditRecord
			var staged bool
			if err := db.QueryRowContext(ctx, `select storage_key,sha256,size_bytes,staged_until is not null from media_files
				where id=$1 and owner_scope=$2 and kind=$3 and (staged_until is null or staged_until>now()) for update`, id, owner, kind).Scan(&record.key, &record.checksum, &record.size, &staged); err != nil {
				return errors.New("รูปที่อัปโหลดไม่ถูกต้องหรือหมดอายุ")
			}
			if staged {
				root, err := os.OpenRoot(mediaStorageDir())
				if err != nil {
					return err
				}
				err = verifyMediaFile(root, record)
				root.Close()
				if err != nil {
					if kind == "pos" {
						_, err = recoverPOSMediaBytes(ctx, db, id, record.key)
					}
				}
				if err != nil {
					return errors.New("ไม่พบไฟล์รูปที่อัปโหลด กรุณาอัปโหลดใหม่")
				}
			}
			result, err := db.ExecContext(ctx, `update media_files set staged_until=null
				where id=$1 and owner_scope=$2 and kind=$3 and (staged_until is null or staged_until>now())`, id, owner, kind)
			if err != nil {
				return err
			}
			if count, err := result.RowsAffected(); err != nil || count != 1 {
				return errors.New("รูปที่อัปโหลดไม่ถูกต้องหรือหมดอายุ")
			}
			continue
		}
		next, err := externalizeImage(ctx, db, owner, kind, *value)
		if err != nil {
			return err
		}
		*value = next
	}
	return nil
}

func validManagedImage(value string) bool {
	return managedImageID(value) != "" || validImageData(value, true)
}

func (a *app) stageManagedImage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	kind := r.URL.Query().Get("kind")
	var owner string
	if kind == "pos" {
		if person, ok := a.currentPOSPrincipal(r.Context(), r); ok &&
			(hasPOSPermission(person.User, "products") || hasPOSPermission(person.User, "settings")) {
			owner = person.User.ID
		}
	} else if kind == "coin_qr" {
		if _, ok := a.authenticateBackofficeSession(r); ok {
			owner = "coin-shop"
		}
	} else if kind == "booking_branding" || kind == "admin_branding" || kind == "coin_slip" {
		if person, ok := a.currentAdmin(r.Context(), r); ok {
			owner = person.ID
		}
	}
	if owner == "" {
		writeJSON(w, 403, map[string]string{"error": "ไม่มีสิทธิ์อัปโหลดรูป"})
		return
	}
	if !a.requireRequestRate(w, r, "media-upload:"+owner, 60, time.Minute) {
		return
	}
	const limit = 2 << 20
	r.Body = http.MaxBytesReader(w, r.Body, limit+(64<<10))
	part, _, err := r.FormFile("file")
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": "กรุณาแนบรูปขนาดไม่เกิน 2 MB"})
		return
	}
	defer r.MultipartForm.RemoveAll()
	defer part.Close()
	data, err := io.ReadAll(io.LimitReader(part, limit+1))
	if err != nil || len(data) > limit {
		writeJSON(w, 413, map[string]string{"error": "ไฟล์รูปมีขนาดเกิน 2 MB"})
		return
	}
	if _, valid := detectMemberAvatar(data); !valid {
		writeJSON(w, 415, map[string]string{"error": "รองรับรูป JPEG, PNG และ WebP"})
		return
	}
	url, err := writeMediaImage(r.Context(), a.db, owner, kind, data, true)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "บันทึกรูปไม่สำเร็จ"})
		return
	}
	writeJSON(w, 201, map[string]string{"fileId": managedImageID(url), "url": url})
}

func managedImageID(value string) string {
	id, ok := strings.CutPrefix(value, mediaURLPrefix+"mf-")
	if !ok || len(id) != 40 {
		return ""
	}
	if _, err := hex.DecodeString(id); err != nil {
		return ""
	}
	return "mf-" + id
}

func localImageBytes(ctx context.Context, db *sql.DB, owner, kind, value string) ([]byte, error) {
	id := managedImageID(value)
	if id == "" {
		return decodeDataURL(value)
	}
	var key string
	err := db.QueryRowContext(ctx, `select storage_key from media_files where id=$1 and owner_scope=$2 and kind=$3 and staged_until is null`, id, owner, kind).Scan(&key)
	if err != nil {
		return nil, err
	}
	data, err := readManagedImage(key)
	if err != nil && kind == "pos" {
		return recoverPOSMediaBytes(ctx, db, id, key)
	}
	return data, err
}

// Keep product and POS branding images recoverable if the binary volume is lost.
// The recovery copy stays off catalog responses and is read only for a missing file.
func recoverPOSMediaBytes(ctx context.Context, db mediaWriter, id, key string) ([]byte, error) {
	var raw []byte
	var size int64
	var checksum string
	if err := db.QueryRowContext(ctx, `select recovery_data,size_bytes,sha256 from media_files where id=$1 and kind='pos' and storage_key=$2`, id, key).Scan(&raw, &size, &checksum); err != nil {
		return nil, err
	}
	if len(raw) == 0 || len(raw) > maxManagedImageBytes || int64(len(raw)) != size || !strings.EqualFold(checksum, fmt.Sprintf("%x", sha256.Sum256(raw))) {
		return nil, errors.New("no verified POS image recovery copy")
	}
	// Restore atomically when possible. The verified copy can still be served if
	// another request already restored it or the storage is temporarily unavailable.
	_ = writeVerifiedUpload(mediaStorageDir(), key, raw)
	return raw, nil
}

// Preserve existing POS files on startup before any subsequent rebuild or
// database-only restore. Missing or mismatched files retain their metadata.
func (a *app) backfillPOSMediaRecovery(ctx context.Context) error {
	rows, err := a.db.QueryContext(ctx, `select id,storage_key,sha256,size_bytes from media_files where kind='pos' and recovery_data is null and size_bytes between 1 and $1`, maxManagedImageBytes)
	if err != nil {
		return err
	}
	var records []mediaAuditRecord
	for rows.Next() {
		var record mediaAuditRecord
		if err = rows.Scan(&record.id, &record.key, &record.checksum, &record.size); err != nil {
			rows.Close()
			return err
		}
		records = append(records, record)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return err
	}
	for _, record := range records {
		if filepath.Base(record.key) != record.key {
			continue
		}
		data, readErr := readManagedImage(record.key)
		if readErr != nil || int64(len(data)) != record.size || !strings.EqualFold(record.checksum, fmt.Sprintf("%x", sha256.Sum256(data))) {
			continue
		}
		if _, err = a.db.ExecContext(ctx, `update media_files set recovery_data=$1 where id=$2 and storage_key=$3 and sha256=$4 and recovery_data is null`, data, record.id, record.key, record.checksum); err != nil {
			return err
		}
	}
	return nil
}

// A legacy value may represent an earlier upload. Only use it if it matches
// the current file's metadata exactly.
func (a *app) matchLegacyMedia(ctx context.Context, id, owner, kind string, raw []byte) bool {
	if len(raw) == 0 {
		return false
	}
	var checksum string
	var size int64
	if err := a.db.QueryRowContext(ctx, `select sha256,size_bytes from media_files where id=$1 and owner_scope=$2 and kind=$3`, id, owner, kind).Scan(&checksum, &size); err != nil {
		return false
	}
	return size == int64(len(raw)) && strings.EqualFold(checksum, fmt.Sprintf("%x", sha256.Sum256(raw)))
}

// Serves an authenticated legacy image while the original is awaiting migration.
func serveLegacyImageValue(w http.ResponseWriter, r *http.Request, value string) {
	if managedImageID(value) != "" {
		http.Redirect(w, r, value, http.StatusTemporaryRedirect)
		return
	}
	if !strings.HasPrefix(strings.ToLower(value), "data:image/") {
		http.NotFound(w, r)
		return
	}
	raw, err := decodeDataURL(value)
	mime, valid := detectMemberAvatar(raw)
	if err != nil || !valid {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Cache-Control", "private, max-age=300")
	w.Header().Add("Vary", "Cookie")
	w.Header().Set("ETag", `"`+fmt.Sprintf("%x", sha256.Sum256(raw))+`"`)
	if serveThumbnail(w, r, bytes.NewReader(raw), w.Header().Get("ETag")) {
		return
	}
	http.ServeContent(w, r, "image", time.Time{}, bytes.NewReader(raw))
}

func (a *app) serveManagedImage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	id := strings.TrimPrefix(r.URL.Path, mediaURLPrefix)
	var owner, kind, key, mime string
	var staged sql.NullTime
	err := a.db.QueryRowContext(r.Context(), `select owner_scope,kind,storage_key,mime_type,staged_until from media_files where id=$1`, id).Scan(&owner, &kind, &key, &mime, &staged)
	if err != nil || filepath.Base(key) != key || !a.canReadManagedImage(r, owner, kind, staged.Valid, id) {
		http.NotFound(w, r)
		return
	}
	if staged.Valid || kind == "support" || kind == "coin_slip" || kind == "booking_slip" || kind == "director_document" {
		w.Header().Set("Cache-Control", "private, no-store")
	} else {
		w.Header().Set("Cache-Control", "private, max-age=3600")
		w.Header().Add("Vary", "Cookie")
		w.Header().Set("ETag", `"`+id+`"`)
	}
	if err := serveManagedImageFile(w, r, key, mime, kind == "pos" && !staged.Valid); err != nil {
		if kind == "pos" {
			if data, recoveryErr := recoverPOSMediaBytes(r.Context(), a.db, id, key); recoveryErr == nil {
				w.Header().Set("Content-Type", mime)
				http.ServeContent(w, r, key, time.Time{}, bytes.NewReader(data))
				return
			}
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Del("ETag")
		http.NotFound(w, r)
	}
}

func (a *app) canReadManagedImage(r *http.Request, owner, kind string, staged bool, id string) bool {
	switch kind {
	case "coin_qr":
		if _, ok := a.authenticateBackofficeSession(r); ok {
			return true
		}
		if !staged {
			_, ok := a.currentTournamentPrincipal(r.Context(), r)
			if ok {
				return true
			}
			_, ok = a.currentAdmin(r.Context(), r)
			return ok
		}
	case "booking_branding":
		if !staged {
			var visible bool
			_ = a.db.QueryRowContext(r.Context(), `select exists(select 1 from booking_settings
				where admin_id=$1 and (logo_data=$2 or (popup_enabled and popup_image=$2)
				or (payment_qr_mode='uploaded' and payment_qr_image=$2)))`, owner, mediaURLPrefix+id).Scan(&visible)
			if visible {
				return true
			}
		}
	case "tournament_portrait":
		if !a.features(r.Context(), owner).TournamentEnabled {
			return false
		}
		if p, ok := a.currentTournamentPrincipal(r.Context(), r); ok && p.AdminID == owner {
			return true
		}
		// A legacy portrait can be shared only while it is attached to a roster
		// entry that the public roster would currently include.
		if !staged {
			var visible bool
			_ = a.db.QueryRowContext(r.Context(), `select exists(select 1 from tournaments t
				where t.admin_id=$1 and t.archived_at is null and t.settings#>>'{publicViewConfig,enabled}'='true'
				and t.public_token_hash=$3 and ((t.settings->>'emblemUrl')=$2 or (t.settings->>'bannerUrl')=$2
				or exists(select 1 from tournament_entries e where e.tournament_id=t.id and e.admin_id=t.admin_id
				and strpos(e.payload::text,$2)>0`+tournamentPublicRosterFilterSQL+`)))`,
				owner, mediaURLPrefix+id, tournamentSecretDigest(r.URL.Query().Get("token"))).Scan(&visible)
			if visible {
				return true
			}
		}
	case "support", "coin_slip":
		if _, ok := a.authenticateBackofficeSession(r); ok {
			return true
		}
		if kind == "support" {
			return false
		}
	}
	if admin, ok := a.currentAdmin(r.Context(), r); ok && admin.ID == owner {
		return true
	}
	if kind == "pos" {
		principal, ok := a.currentPOSPrincipal(r.Context(), r)
		return ok && principal.User.ID == owner
	}
	return false
}

func serveManagedImageFile(w http.ResponseWriter, r *http.Request, key, mime string, product bool) error {
	root, err := os.OpenRoot(mediaStorageDir())
	if err != nil {
		return err
	}
	defer root.Close()
	file, err := root.Open(key)
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("invalid media file: %s", key)
	}
	if product && serveThumbnail(w, r, file, w.Header().Get("ETag")) {
		return nil
	}
	w.Header().Set("Content-Type", mime)
	http.ServeContent(w, r, info.Name(), info.ModTime(), file)
	return nil
}

func readManagedImage(key string) ([]byte, error) {
	root, err := os.OpenRoot(mediaStorageDir())
	if err != nil {
		return nil, err
	}
	defer root.Close()
	file, err := root.Open(key)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return io.ReadAll(io.LimitReader(file, maxManagedImageBytes+1))
}
