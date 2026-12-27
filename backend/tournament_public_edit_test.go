package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"image"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPublicPlayerEditsPostgres(t *testing.T) {
	dsn := os.Getenv("LIVEMATCH_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set LIVEMATCH_TEST_DATABASE_URL for the public edit database test")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a := &app{db: db}
	ctx := t.Context()
	storage := t.TempDir()
	t.Setenv("MEDIA_STORAGE_DIR", storage)
	t.Setenv("TOURNAMENT_FILE_STORAGE_DIR", storage)
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	owner, tid, entry := "qa-edit-"+randHex(4), "qa-edit-tour-"+randHex(4), "qa-edit-entry-"+randHex(4)
	other := entry + "-other"
	exec(`insert into admin_users(id,email,name,password_hash) values($1,$1||'@test.invalid','test','unused')`, owner)
	defer db.Exec(`delete from admin_users where id=$1`, owner)
	exec(`insert into admin_features(admin_id,tournament_enabled) values($1,true) on conflict(admin_id) do update set tournament_enabled=true`, owner)
	defer db.Exec(`delete from media_files where owner_scope=$1`, owner)
	exec(`insert into tournaments(id,admin_id,name,public_token_hash) values($1,$2,'QA',$1)`, tid, owner)
	var pngBytes bytes.Buffer
	if err := png.Encode(&pngBytes, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	newPhoto := func() string {
		value, err := writeMediaImage(ctx, db, owner, "tournament_portrait", pngBytes.Bytes(), false)
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	shared, missing := newPhoto(), newPhoto()
	oldLogoID := "tfile-" + randHex(10)
	oldLogo := "/api/tournament/files/" + oldLogoID
	oldLogoKey := oldLogoID + ".png"
	oldLogoPath := filepath.Join(storage, oldLogoKey)
	if err := os.WriteFile(oldLogoPath, pngBytes.Bytes(), 0o640); err != nil {
		t.Fatal(err)
	}
	exec(`insert into tournament_files(id,admin_id,tournament_id,kind,storage_key,mime_type,size_bytes,sha256,staged)
		values($1,$2,$3,'team_logo',$4,'image/png',$5,'qa',false)`, oldLogoID, owner, tid, oldLogoKey, pngBytes.Len())
	imagePath := func(value string) string { return filepath.Join(storage, managedImageID(value)+".png") }
	if err := os.Remove(imagePath(missing)); err != nil {
		t.Fatal(err)
	}
	code := "QA-" + randHex(6)
	verify := "123456"
	profile := map[string]any{"pdpaConsent": true, "teamLogoUrl": oldLogo, "photoUrl": shared, "partnerPhotoUrl": missing,
		"healthInfo": "private health", "format": "doubles",
		"members": []any{
			map[string]any{"firstName": "First", "lastName": "Player", "phone": "0812345678", "photoUrl": shared, "idDocumentNo": "private id"},
			map[string]any{"firstName": "Second", "lastName": "Player", "phone": "0812345679", "photoUrl": missing},
		}}
	raw, _ := json.Marshal(profile)
	exec(`insert into tournament_entries(id,tournament_id,admin_id,registration_code,verification_code_hash,team_name,format,payload)
		values($1,$2,$3,$4,$5,'Old team','doubles',$6)`, entry, tid, owner, code, tournamentSecretDigest(verify), raw)
	exec(`insert into tournament_entries(id,tournament_id,admin_id,registration_code,verification_code_hash,team_name,format,payload)
		values($1,$2,$3,$4,$5,'Other','singles',jsonb_build_object('photoUrl',$6::text,'firstName','Other','lastName','Player'))`,
		other, tid, owner, code+"other", tournamentSecretDigest(verify), shared)
	exec(`insert into tournament_people(id,admin_id,first_name,phone,payload)
		values($1,$2,'First','0812345678',jsonb_build_object('photoUrl',$3::text,'healthInfo','keep'))`, entry, owner, shared)
	exec(`insert into tournament_entry_members(entry_id,person_id,slot) values($1,$1,1)`, entry)

	call := func(method, suffix string, payload map[string]any, files map[string][]byte, want int) *httptest.ResponseRecorder {
		t.Helper()
		body, _ := json.Marshal(payload)
		var buf bytes.Buffer
		contentType := "application/json"
		if method == http.MethodPatch {
			writer := multipart.NewWriter(&buf)
			_ = writer.WriteField("request", string(body))
			for key, data := range files {
				part, err := writer.CreateFormFile(key, "test.png")
				if err != nil {
					t.Fatal(err)
				}
				_, _ = part.Write(data)
			}
			_ = writer.Close()
			contentType = writer.FormDataContentType()
		} else {
			buf.Write(body)
		}
		r := httptest.NewRequest(method, "/api/public-tournament/player-status/edit"+suffix, &buf)
		r.Header.Set("Content-Type", contentType)
		w := httptest.NewRecorder()
		a.handlePublicTournamentRoutes(w, r)
		if w.Code != want {
			t.Fatalf("%s %s -> %d want %d: %s", method, suffix, w.Code, want, w.Body.String())
		}
		return w
	}
	creds := map[string]any{"code": code, "verification": verify}
	before := call("POST", "", creds, nil, 200)
	if strings.Contains(before.Body.String(), "private") || !strings.Contains(before.Body.String(), "0812345678") {
		t.Fatalf("unexpected edit form projection: %s", before.Body)
	}
	call("POST", "", map[string]any{"code": code, "verification": "wrong"}, nil, 404)
	call("POST", "/image", map[string]any{"code": code, "verification": verify, "slot": "teamLogo"}, nil, 200)
	change := func(id string, version int, fields map[string]any) map[string]any {
		return map[string]any{"code": code, "verification": verify, "id": id, "version": version, "changes": fields}
	}
	call("PATCH", "", change(other, 1, nil), nil, 404)
	call("PATCH", "", change(entry, 1, map[string]any{"skillVideoUrl": "javascript:alert(1)"}), nil, 400)
	call("PATCH", "", change(entry, 1, nil), map[string][]byte{"teamLogo": []byte("not an image")}, 415)
	if _, err := os.Stat(oldLogoPath); err != nil {
		t.Fatal("invalid save removed the original image", err)
	}
	allImages := map[string][]byte{}
	for _, slot := range publicPlayerEditSlots {
		allImages[slot.name] = pngBytes.Bytes()
	}
	call("PATCH", "", change(entry, 1, map[string]any{"teamName": "Updated team", "skillVideoUrl": " https://example.com/assessment ",
		"members": []any{map[string]string{"firstName": "Updated", "email": "new@example.com"}}}), allImages, 200)
	if result := call("POST", "", creds, nil, 200); !strings.Contains(result.Body.String(), "https://example.com/assessment") {
		t.Fatalf("assessment video was not returned in the editor: %s", result.Body)
	}
	if _, err := os.Stat(oldLogoPath); err != nil {
		t.Fatal("original logo was not retained for recovery", err)
	}
	if _, err := os.Stat(imagePath(shared)); err != nil {
		t.Fatal("shared photo was deleted", err)
	}
	var staleFiles int
	if err := db.QueryRowContext(ctx, `select (select count(*) from tournament_files where id=$1)+(select count(*) from media_files where id=$2)`, oldLogoID, managedImageID(missing)).Scan(&staleFiles); err != nil || staleFiles != 2 {
		t.Fatalf("replaced file records were lost: %d, %v", staleFiles, err)
	}
	call("POST", "/image", map[string]any{"code": code, "verification": verify, "slot": "partnerPhoto"}, nil, 200)
	for _, query := range []string{
		`select exists(select 1 from tournament_entries where id=$1 and team_name='Updated team' and payload->>'firstName'='Updated' and payload->>'healthInfo'='private health')`,
		`select exists(select 1 from tournament_people where id=$1 and first_name='Updated' and email='new@example.com' and payload->>'healthInfo'='keep')`,
		`select exists(select 1 from tournament_audit_logs where target_id=$1 and action='PUBLIC_EDIT_ENTRY' and details::text not like '%@%')`,
	} {
		var ok bool
		if err := db.QueryRowContext(ctx, query, entry).Scan(&ok); err != nil || !ok {
			t.Fatalf("save did not update expected record: %v, %s", err, query)
		}
	}
	exec(`update tournament_entries set document_status='approved',payment_status='paid',version=3 where id=$1`, entry)
	call("PATCH", "", change(entry, 2, nil), nil, 409)
	call("PATCH", "", change(entry, 3, map[string]any{"teamName": "Forbidden name"}), nil, 409)
	call("PATCH", "", change(entry, 3, map[string]any{"skillVideoUrl": "https://example.com/other",
		"members": []any{map[string]string{"phone": "0891234567"}}}), map[string][]byte{"teamLogo": pngBytes.Bytes()}, 200)
	var documentStatus, paymentStatus, skillVideoURL string
	if err := db.QueryRowContext(ctx, `select document_status,payment_status,payload->>'skillVideoUrl' from tournament_entries where id=$1`, entry).
		Scan(&documentStatus, &paymentStatus, &skillVideoURL); err != nil || documentStatus != "approved" || paymentStatus != "paid" || skillVideoURL != "https://example.com/other" {
		t.Fatalf("updating a link after approval changed status or lost the link: %s %s %s (%v)", documentStatus, paymentStatus, skillVideoURL, err)
	}
	exec(`insert into tournament_matches(id,tournament_id,admin_id,match_code,stage,payload)
		values($1,$2,$3,'QA-01','group',jsonb_build_object('teamAId',$4::text))`, entry, tid, owner, entry)
	call("PATCH", "", change(entry, 4, map[string]any{"skillVideoUrl": "https://example.com/after-publish"}), nil, 409)
	exec(`update tournament_entries set document_status='approved' where id=$1`, other)
	for _, attempt := range []struct {
		verification string
		want         int
	}{{"wrong", 404}, {verify, 200}} {
		body, _ := json.Marshal(map[string]string{"code": code + "other", "verification": attempt.verification})
		r := httptest.NewRequest(http.MethodPost, "/api/public-tournament/player-status/withdraw?token=stale-token", bytes.NewReader(body))
		w := httptest.NewRecorder()
		a.handlePublicTournamentRoutes(w, r)
		if w.Code != attempt.want {
			t.Fatalf("unexpected withdrawal response: %d %s", w.Code, w.Body)
		}
	}
	call("POST", "", map[string]any{"code": code + "other", "verification": verify}, nil, 409)

	exec(`insert into admin_features(admin_id,tournament_enabled) values($1,true)
		on conflict(admin_id) do update set tournament_enabled=true`, owner)
	token := randHex(24)
	if err := insertAuthSession(ctx, db, adminSessionKind, owner, token); err != nil {
		t.Fatal(err)
	}
	for _, filter := range []struct {
		status           string
		includeWithdrawn bool
		total            int
		first            string
	}{
		{"withdrawn", false, 1, other},
		{"pending", false, 0, ""},
		{"approved", false, 1, entry},
		{"all", false, 1, entry},
		{"all", true, 2, other},
	} {
		path := "/api/tournament/registrations?view=summary&kind=players&pageSize=1&tournamentId=" + tid + "&status=" + filter.status
		if filter.includeWithdrawn {
			path += "&includeWithdrawn=true"
		}
		r := httptest.NewRequest(http.MethodGet, path, nil)
		r.AddCookie(&http.Cookie{Name: authCookieName(adminSessionKind), Value: token})
		w := httptest.NewRecorder()
		a.tournamentRegistrationList(w, r)
		var result struct {
			Items      []struct{ ID string }
			Counts     map[string]int
			Pagination struct{ Total int }
		}
		if err := json.Unmarshal(w.Body.Bytes(), &result); w.Code != 200 || err != nil ||
			result.Pagination.Total != filter.total || result.Counts["withdrawn"] != 1 ||
			(filter.first != "" && (len(result.Items) != 1 || result.Items[0].ID != filter.first)) ||
			(filter.first == "" && len(result.Items) != 0) {
			t.Fatalf("unexpected registrations for %s: %d %s", filter.status, w.Code, w.Body)
		}
	}
}
