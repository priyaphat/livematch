package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"image"
	"io"
	"log"
	"net/http"
	"net/mail"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

const publicPlayerPublishedSQL = `select exists(select 1 from tournament_matches where admin_id=$1 and tournament_id=$2
	and (team_a_id=$3 or team_b_id=$3 or payload->>'teamAId'=$3 or payload->>'teamBId'=$3))`

type publicPlayerEditCredentials struct {
	Code         string `json:"code"`
	Verification string `json:"verification"`
	Slot         string `json:"slot,omitempty"`
}

type publicPlayerEditRequest struct {
	publicPlayerEditCredentials
	ID      string `json:"id"`
	Version int64  `json:"version"`
	Changes struct {
		TeamName      *string             `json:"teamName"`
		SkillVideoURL *string             `json:"skillVideoUrl"`
		Members       []map[string]string `json:"members"`
	} `json:"changes"`
}

type publicPlayerEditEntry struct {
	id, adminID, tournamentID, documentStatus, format, teamName string
	version                                                     int64
	withdrawn                                                   bool
	payload                                                     map[string]any
}

func publicPlayerEditBlocked(withdrawn, published bool) string {
	switch {
	case withdrawn:
		return "ใบสมัครนี้ถอนตัวแล้ว หากต้องการแก้ไขกรุณาติดต่อผู้จัด"
	case published:
		return "ทีมถูกจัดสายแล้ว กรุณาติดต่อผู้จัดเพื่อแก้ไขข้อมูล"
	default:
		return ""
	}
}

type publicPlayerEditQuerier interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

const publicPlayerEditLookupSQL = `select e.id,e.admin_id,e.tournament_id,e.document_status,e.format,e.team_name,e.version,e.withdrawn_at is not null,e.payload
	from tournament_entries e join tournaments t on t.id=e.tournament_id and t.admin_id=e.admin_id
	where e.registration_code=$1 and e.verification_code_hash=$2 and t.archived_at is null`

func loadPublicPlayerEditEntry(ctx context.Context, db publicPlayerEditQuerier, credentials publicPlayerEditCredentials) (publicPlayerEditEntry, error) {
	code, verification := strings.TrimSpace(credentials.Code), strings.TrimSpace(credentials.Verification)
	if code == "" || verification == "" {
		return publicPlayerEditEntry{}, sql.ErrNoRows
	}
	return scanPublicPlayerEditEntry(db.QueryRowContext(ctx, publicPlayerEditLookupSQL+` order by e.created_at desc limit 1`, code, tournamentSecretDigest(verification)))
}

func scanPublicPlayerEditEntry(row *sql.Row) (publicPlayerEditEntry, error) {
	var entry publicPlayerEditEntry
	var raw []byte
	err := row.Scan(&entry.id, &entry.adminID, &entry.tournamentID, &entry.documentStatus, &entry.format, &entry.teamName, &entry.version, &entry.withdrawn, &raw)
	if err == nil {
		err = json.Unmarshal(raw, &entry.payload)
	}
	return entry, err
}

// Older applications store the same profile fields at the entry level.
var publicPlayerMemberFields = []struct{ key, partner string }{
	{"firstName", "partnerFirstName"}, {"lastName", "partnerLastName"}, {"nickname", "partnerNickname"},
	{"phone", "partnerPhone"}, {"email", "partnerEmail"}, {"photoUrl", "partnerPhotoUrl"},
}

func (entry publicPlayerEditEntry) members() []map[string]any {
	count := 1
	if entry.format == "doubles" {
		count = 2
	}
	raw, _ := entry.payload["members"].([]any)
	members := make([]map[string]any, count)
	for i := range members {
		if i < len(raw) {
			members[i], _ = raw[i].(map[string]any)
		}
		if members[i] == nil {
			members[i] = map[string]any{"role": []string{"primary", "partner"}[i]}
			for _, field := range []struct{ key, partner string }{
				{"gender", "partnerGender"}, {"birthDate", "partnerBirthDate"}, {"nationality", "partnerNationality"},
				{"idDocumentNo", "partnerIdDocumentNo"}, {"address", "partnerAddress"}, {"club", "partnerClub"}, {"province", "partnerProvince"},
				{"emergencyContact", "partnerEmergencyContact"}, {"healthInfo", "partnerHealthInfo"},
				{"healthConsent", "partnerHealthConsent"}, {"pdpaConsent", "partnerPdpaConsent"},
			} {
				if value := entry.payload[[]string{field.key, field.partner}[i]]; value != nil {
					members[i][field.key] = value
				}
			}
		}
		for _, field := range publicPlayerMemberFields {
			alias := []string{field.key, field.partner}[i]
			if stringValue(members[i][field.key], "") == "" && entry.payload[alias] != nil {
				members[i][field.key] = entry.payload[alias]
			}
		}
	}
	return members
}

func publicPlayerEditImages(payload map[string]any, members []map[string]any) map[string]string {
	images := map[string]string{"teamLogo": stringValue(payload["teamLogoUrl"], ""), "playerPhoto": stringValue(members[0]["photoUrl"], "")}
	if len(members) == 2 {
		images["partnerPhoto"] = stringValue(members[1]["photoUrl"], "")
	}
	return images
}

func (a *app) handlePublicPlayerEdit(w http.ResponseWriter, r *http.Request, preview bool) {
	if r.Method != http.MethodPost && (preview || r.Method != http.MethodPatch) {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if !a.requireRequestRate(w, r, "public-player-edit", 60, time.Minute) {
		return
	}
	if r.Method == http.MethodPatch {
		a.savePublicPlayerEdit(w, r)
		return
	}
	var credentials publicPlayerEditCredentials
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&credentials) != nil {
		writeJSON(w, 400, map[string]string{"error": "กรุณาระบุเลขที่สมัครและรหัสยืนยัน"})
		return
	}
	entry, err := loadPublicPlayerEditEntry(r.Context(), a.db, credentials)
	if err != nil {
		writePublicPlayerEditLookupError(w, err)
		return
	}
	members := entry.members()
	images := publicPlayerEditImages(entry.payload, members)
	if preview {
		a.servePublicPlayerEditImage(w, r, entry, images[credentials.Slot])
		return
	}
	var published bool
	if err = a.db.QueryRowContext(r.Context(), publicPlayerPublishedSQL, entry.adminID, entry.tournamentID, entry.id).Scan(&published); err != nil {
		writePublicPlayerEditLookupError(w, err)
		return
	}
	if reason := publicPlayerEditBlocked(entry.withdrawn, published); reason != "" {
		writeJSON(w, 409, map[string]string{"error": reason, "code": "edit_blocked"})
		return
	}
	details := make([]map[string]string, len(members))
	for i, member := range members {
		details[i] = map[string]string{}
		for _, field := range publicPlayerMemberFields[:5] {
			details[i][field.key] = stringValue(member[field.key], "")
		}
	}
	hasImage := map[string]bool{}
	externalImages := map[string]string{}
	for slot, value := range images {
		if parsed, parseErr := url.Parse(value); parseErr == nil && (parsed.Scheme == "https" || parsed.Scheme == "http") && parsed.Host != "" {
			externalImages[slot] = value
		} else if managedImageID(value) != "" || tournamentStagedImageID(value) != "" || strings.HasPrefix(value, "data:image/") {
			hasImage[slot] = true
		}
	}
	writeJSON(w, 200, map[string]any{"id": entry.id, "version": entry.version, "teamName": entry.teamName,
		"skillVideoUrl": stringValue(entry.payload["skillVideoUrl"], ""),
		"format":        entry.format, "canEditNames": entry.documentStatus != "approved", "members": details,
		"hasImage": hasImage, "externalImages": externalImages})
}

func writePublicPlayerEditLookupError(w http.ResponseWriter, err error) {
	if errors.Is(err, sql.ErrNoRows) {
		writeJSON(w, 404, map[string]string{"error": "ไม่พบข้อมูลหรือรหัสยืนยันไม่ถูกต้อง", "code": "registration_not_found"})
	} else {
		writeJSON(w, 500, map[string]string{"error": "โหลดข้อมูลใบสมัครไม่สำเร็จ"})
	}
}

func (a *app) servePublicPlayerEditImage(w http.ResponseWriter, r *http.Request, entry publicPlayerEditEntry, value string) {
	w.Header().Set("Cache-Control", "private, no-store")
	if strings.HasPrefix(value, "data:image/") {
		writeTournamentInlineImage(w, r, value)
		return
	}
	rootDir := mediaStorageDir()
	var key, mime string
	var err error
	if id := managedImageID(value); id != "" {
		err = a.db.QueryRowContext(r.Context(), `select storage_key,mime_type from media_files
			where id=$1 and owner_scope=$2 and kind='tournament_portrait' and staged_until is null`, id, entry.adminID).Scan(&key, &mime)
	} else if id := tournamentStagedImageID(value); id != "" {
		rootDir = tournamentFileStorageDir()
		err = a.db.QueryRowContext(r.Context(), `select storage_key,mime_type from tournament_files
			where id=$1 and admin_id=$2 and tournament_id=$3 and kind in ('team_logo','player_photo') and not staged`,
			id, entry.adminID, entry.tournamentID).Scan(&key, &mime)
	}
	if err != nil || key == "" || !strings.HasPrefix(mime, "image/") {
		http.NotFound(w, r)
		return
	}
	root, err := os.OpenRoot(rootDir)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer root.Close()
	f, err := root.Open(filepath.FromSlash(key))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, "", info.ModTime(), f)
}

var publicPlayerEditSlots = []struct{ name, field string }{
	{"teamLogo", "teamLogoUrl"}, {"playerPhoto", "photoUrl"}, {"partnerPhoto", "partnerPhotoUrl"},
}

func (a *app) savePublicPlayerEdit(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, tournamentRegistrationImagesMaxBytes+(64<<10))
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		var sizeError *http.MaxBytesError
		if errors.As(err, &sizeError) {
			writeJSON(w, 413, map[string]string{"error": "ขนาดรูปทั้งหมดหลังบีบอัดต้องไม่เกิน 10 MB"})
		} else {
			writeJSON(w, 400, map[string]string{"error": "ข้อมูลแก้ไขใบสมัครไม่ถูกต้อง"})
		}
		return
	}
	defer r.MultipartForm.RemoveAll()
	var request publicPlayerEditRequest
	metadata := r.MultipartForm.Value["request"]
	if len(metadata) != 1 || len(metadata[0]) > 8<<10 {
		writeJSON(w, 400, map[string]string{"error": "ข้อมูลแก้ไขใบสมัครไม่ถูกต้อง"})
		return
	}
	decoder := json.NewDecoder(strings.NewReader(metadata[0]))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&request) != nil || decoder.Decode(new(any)) != io.EOF || request.Version < 1 {
		writeJSON(w, 400, map[string]string{"error": "ข้อมูลแก้ไขใบสมัครไม่ถูกต้อง"})
		return
	}

	ctx := r.Context()
	entry, err := loadPublicPlayerEditEntry(ctx, a.db, request.publicPlayerEditCredentials)
	if err != nil || request.ID != entry.id {
		if err == nil {
			err = sql.ErrNoRows
		}
		writePublicPlayerEditLookupError(w, err)
		return
	}
	uploads := make(map[string][]byte)
	total := 0
	for _, slot := range publicPlayerEditSlots {
		files := r.MultipartForm.File[slot.name]
		if len(files) == 0 {
			continue
		}
		if len(files) != 1 || (slot.name == "partnerPhoto" && entry.format != "doubles") || files[0].Size < 1 || files[0].Size > tournamentImageMaxBytes {
			writeJSON(w, 413, map[string]string{"error": "แนบรูปได้ช่องละ 1 รูป ขนาดไม่เกิน 5 MB และรูปคู่ใช้ได้เฉพาะประเภทคู่"})
			return
		}
		file, openErr := files[0].Open()
		if openErr != nil {
			writeJSON(w, 400, map[string]string{"error": "อ่านไฟล์รูปไม่สำเร็จ"})
			return
		}
		raw, readErr := io.ReadAll(io.LimitReader(file, tournamentImageMaxBytes+1))
		_ = file.Close()
		total += len(raw)
		if len(raw) > tournamentImageMaxBytes || total > tournamentRegistrationImagesMaxBytes {
			writeJSON(w, 413, map[string]string{"error": "รูปต้องไม่เกิน 5 MB ต่อรูป และรวมไม่เกิน 10 MB"})
			return
		}
		_, valid := detectMemberAvatar(raw)
		if _, _, decodeErr := image.DecodeConfig(bytes.NewReader(raw)); !valid || readErr != nil || decodeErr != nil {
			writeJSON(w, 415, map[string]string{"error": "กรุณาเลือกไฟล์รูป JPEG, PNG หรือ WebP ที่เปิดได้"})
			return
		}
		uploads[slot.name] = raw
	}
	if len(uploads) != len(r.MultipartForm.File) {
		writeJSON(w, 400, map[string]string{"error": "ช่องสำหรับรูปภาพไม่ถูกต้อง"})
		return
	}

	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		writePublicPlayerEditLookupError(w, err)
		return
	}
	defer tx.Rollback()
	if err = lockTournamentDrawScope(ctx, tx, entry.adminID, entry.tournamentID); err != nil {
		writePublicPlayerEditLookupError(w, err)
		return
	}
	entry, err = scanPublicPlayerEditEntry(tx.QueryRowContext(ctx, publicPlayerEditLookupSQL+` and e.id=$3 and e.admin_id=$4 and e.tournament_id=$5 for update of e`,
		strings.TrimSpace(request.Code), tournamentSecretDigest(strings.TrimSpace(request.Verification)), entry.id, entry.adminID, entry.tournamentID))
	if err != nil {
		writePublicPlayerEditLookupError(w, err)
		return
	}
	var published bool
	if err = tx.QueryRowContext(ctx, publicPlayerPublishedSQL, entry.adminID, entry.tournamentID, entry.id).Scan(&published); err != nil {
		writePublicPlayerEditLookupError(w, err)
		return
	}
	if reason := publicPlayerEditBlocked(entry.withdrawn, published); reason != "" {
		writeJSON(w, 409, map[string]string{"error": reason, "code": "edit_blocked"})
		return
	}
	if request.Version != entry.version {
		writeJSON(w, 409, map[string]string{"error": "ข้อมูลใบสมัครเปลี่ยนแล้ว กรุณาเปิดแบบแก้ไขใหม่", "code": "edit_conflict"})
		return
	}
	members := entry.members()
	memberChanges, changed, problem := applyPublicPlayerEditFields(&entry, members, request)
	if problem != nil {
		writeJSON(w, problem.Status, map[string]string{"error": problem.Message, "code": problem.Code})
		return
	}
	oldImages := publicPlayerEditImages(entry.payload, members)
	oldReferences := make(map[string]bool)
	for i, slot := range publicPlayerEditSlots {
		raw, exists := uploads[slot.name]
		if !exists {
			continue
		}
		newURL, writeErr := writeMediaImage(ctx, tx, entry.adminID, "tournament_portrait", raw, false)
		if writeErr != nil {
			writeJSON(w, 500, map[string]string{"error": "บันทึกรูปภาพไม่สำเร็จ"})
			return
		}
		oldReferences[oldImages[slot.name]] = true
		oldReferences[stringValue(entry.payload[slot.field], "")] = true
		entry.payload[slot.field] = newURL
		if i > 0 {
			members[i-1]["photoUrl"] = newURL
			memberChanges[i-1]["photoUrl"] = newURL
		}
		changed = append(changed, slot.field)
	}
	if len(changed) == 0 {
		writeJSON(w, 200, map[string]string{"status": "ok"})
		return
	}
	entry.payload["members"] = members
	raw, _ := json.Marshal(entry.payload)
	_, err = tx.ExecContext(ctx, `update tournament_entries set team_name=$4,payload=$5,version=version+1,updated_at=now()
		where id=$1 and admin_id=$2 and tournament_id=$3`, entry.id, entry.adminID, entry.tournamentID, entry.teamName, raw)
	for i, fields := range memberChanges {
		if err != nil || len(fields) == 0 {
			continue
		}
		memberRaw, _ := json.Marshal(fields)
		// Keep the person's protected fields and every field the applicant did not edit.
		_, err = tx.ExecContext(ctx, `update tournament_people p set
			first_name=coalesce($4::jsonb->>'firstName',p.first_name),last_name=coalesce($4::jsonb->>'lastName',p.last_name),
			nickname=coalesce($4::jsonb->>'nickname',p.nickname),phone=coalesce($4::jsonb->>'phone',p.phone),
			email=coalesce($4::jsonb->>'email',p.email),payload=p.payload||$4::jsonb,updated_at=now()
			from tournament_entry_members m where m.entry_id=$2 and m.slot=$3 and p.id=m.person_id and p.admin_id=$1`,
			entry.adminID, entry.id, i+1, memberRaw)
	}
	if err == nil {
		audit, _ := json.Marshal(map[string]any{"fields": changed})
		_, err = tx.ExecContext(ctx, `insert into tournament_audit_logs(admin_id,tournament_id,actor_type,actor_id,actor_name,action,target_type,target_id,reason,details,client_ip)
			values($1,$2,'public_player',$3,'ผู้สมัคร','PUBLIC_EDIT_ENTRY','entry',$3,'',$4,nullif($5,'')::inet)`,
			entry.adminID, entry.tournamentID, entry.id, audit, clientIP(r))
	}
	if err != nil || tx.Commit() != nil {
		writeJSON(w, 500, map[string]string{"error": "บันทึกข้อมูลใบสมัครไม่สำเร็จ"})
		return
	}
	a.emitTournamentRegistrationChanged(ctx, entry.adminID, entry.tournamentID, entry.id, "entry_update")
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	for old := range oldReferences {
		if err := a.cleanupReplacedPublicPlayerImage(cleanupCtx, entry, old); err != nil {
			log.Printf("cleanup replaced tournament image: %v", err)
		}
	}
	writeJSON(w, 200, map[string]string{"status": "ok"})
}

func applyPublicPlayerEditFields(entry *publicPlayerEditEntry, members []map[string]any, request publicPlayerEditRequest) ([]map[string]string, []string, *tournamentRegistrationError) {
	memberChanges := make([]map[string]string, len(members))
	for i := range memberChanges {
		memberChanges[i] = map[string]string{}
	}
	changed := []string{}
	if request.Changes.TeamName != nil {
		name := strings.TrimSpace(*request.Changes.TeamName)
		if entry.documentStatus == "approved" {
			return nil, nil, &tournamentRegistrationError{Status: 409, Code: "edit_names_locked", Message: "ผ่านการประเมินแล้ว กรุณาติดต่อผู้จัดเพื่อเปลี่ยนชื่อ"}
		}
		if name == "" || utf8.RuneCountInString(name) > 30 {
			return nil, nil, &tournamentRegistrationError{Status: 400, Code: "invalid_team_name", Message: "กรุณากรอกชื่อทีมไม่เกิน 30 ตัวอักษร"}
		}
		if name != entry.teamName {
			entry.teamName, entry.payload["teamName"] = name, name
			changed = append(changed, "teamName")
		}
	}
	if request.Changes.SkillVideoURL != nil {
		if entry.documentStatus == "approved" {
			return nil, nil, &tournamentRegistrationError{Status: 409, Code: "edit_video_locked", Message: "ผ่านการประเมินมือแล้ว กรุณาติดต่อผู้จัดเพื่อเปลี่ยนลิงก์คลิป"}
		}
		value := strings.TrimSpace(*request.Changes.SkillVideoURL)
		if value != "" {
			link, err := url.Parse(value)
			if len(value) > 2048 || err != nil || link.Hostname() == "" || (link.Scheme != "https" && link.Scheme != "http") {
				return nil, nil, &tournamentRegistrationError{Status: 400, Code: "invalid_skill_video_url", Message: "กรุณาใส่ลิงก์คลิปประเมินมือที่ขึ้นต้นด้วย https:// หรือ http://"}
			}
		}
		if value != stringValue(entry.payload["skillVideoUrl"], "") {
			entry.payload["skillVideoUrl"] = value
			changed = append(changed, "skillVideoUrl")
		}
	}
	if len(request.Changes.Members) > len(members) {
		return nil, nil, &tournamentRegistrationError{Status: 400, Code: "invalid_member_count", Message: "จำนวนนักกีฬาไม่ตรงกับใบสมัคร"}
	}
	for i, input := range request.Changes.Members {
		for key, raw := range input {
			index := slices.IndexFunc(publicPlayerMemberFields[:5], func(field struct{ key, partner string }) bool { return field.key == key })
			if index < 0 {
				return nil, nil, &tournamentRegistrationError{Status: 400, Code: "invalid_edit_field", Message: "ช่องข้อมูลนี้แก้ไขไม่ได้"}
			}
			value := strings.TrimSpace(raw)
			switch key {
			case "firstName", "lastName", "nickname":
				if entry.documentStatus == "approved" {
					return nil, nil, &tournamentRegistrationError{Status: 409, Code: "edit_names_locked", Message: "ผ่านการประเมินแล้ว กรุณาติดต่อผู้จัดเพื่อเปลี่ยนชื่อ"}
				}
				if (key != "nickname" && value == "") || utf8.RuneCountInString(value) > 120 {
					return nil, nil, &tournamentRegistrationError{Status: 400, Code: "invalid_member_name", Message: "กรุณากรอกชื่อและนามสกุลให้ถูกต้อง"}
				}
			case "phone":
				value = onlyDigits(value)
				if len(value) != 10 {
					return nil, nil, &tournamentRegistrationError{Status: 400, Code: "member_phone_invalid", Message: "เบอร์โทรต้องเป็นตัวเลข 10 หลัก"}
				}
			case "email":
				value = normalizeEmail(value)
				if value != "" {
					address, err := mail.ParseAddress(value)
					if err != nil || address.Address != value || len(value) > 254 {
						return nil, nil, &tournamentRegistrationError{Status: 400, Code: "invalid_email", Message: "กรุณากรอกอีเมลให้ถูกต้อง"}
					}
				}
			}
			if value != stringValue(members[i][key], "") {
				alias := []string{key, publicPlayerMemberFields[index].partner}[i]
				members[i][key], memberChanges[i][key], entry.payload[alias] = value, value, value
				changed = append(changed, alias)
			}
		}
		if i == 1 && (memberChanges[i]["firstName"] != "" || memberChanges[i]["lastName"] != "") {
			entry.payload["partnerName"] = strings.TrimSpace(stringValue(members[i]["firstName"], "") + " " + stringValue(members[i]["lastName"], ""))
		}
	}
	slices.Sort(changed)
	return memberChanges, changed, nil
}

func (a *app) cleanupReplacedPublicPlayerImage(ctx context.Context, entry publicPlayerEditEntry, value string) error {
	id := managedImageID(value)
	query := `select storage_key from media_files where id=$1 and owner_scope=$2 and kind='tournament_portrait' and staged_until is null for update`
	deleteQuery := `delete from media_files where id=$1`
	rootDir := mediaStorageDir()
	rootName := "media"
	args := []any{id, entry.adminID}
	if id == "" {
		id = tournamentStagedImageID(value)
		if id == "" {
			return nil
		}
		query = `select storage_key from tournament_files where id=$1 and admin_id=$2 and tournament_id=$3
			and kind in ('team_logo','player_photo') and not staged for update`
		deleteQuery = `delete from tournament_files where id=$1`
		args = []any{id, entry.adminID, entry.tournamentID}
		rootDir, rootName = tournamentFileStorageDir(), "tournament"
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var key string
	if err = tx.QueryRowContext(ctx, query, args...).Scan(&key); errors.Is(err, sql.ErrNoRows) {
		return nil
	} else if err != nil {
		return err
	}
	if referenced, err := hasManagedMediaReference(ctx, tx, id); err != nil || referenced {
		return err
	}
	root, err := os.OpenRoot(rootDir)
	if err != nil {
		return err
	}
	defer root.Close()
	info, err := root.Lstat(key)
	missing := errors.Is(err, os.ErrNotExist)
	if !missing && (err != nil || !info.Mode().IsRegular()) {
		return err
	}
	if _, err = tx.ExecContext(ctx, deleteQuery, id); err != nil {
		return err
	}
	// Remove the attachment record before unlinking. A failed unlink is picked up by media cleanup.
	if err = tx.Commit(); err != nil {
		return err
	}
	if !missing {
		if err = root.Remove(key); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	_, err = a.db.ExecContext(ctx, `delete from media_orphan_candidates where root_name=$1 and storage_key=$2`, rootName, key)
	return err
}
