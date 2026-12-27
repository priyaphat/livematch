package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

func TestAdminProfileEmailLockPostgres(t *testing.T) {
	dsn := os.Getenv("LIVEMATCH_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires QA PostgreSQL")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := t.Context()
	a := &app{db: db}
	id := "profile-lock-test-" + randHex(6)
	email := id + "@test.invalid"
	hash, err := bcrypt.GenerateFromPassword([]byte("Original123!"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `insert into admin_users(id,email,name,password_hash,verified_at) values($1,$2,'Profile QA',$3,now())`, id, email, string(hash)); err != nil {
		t.Fatal(err)
	}
	defer db.ExecContext(ctx, `delete from admin_users where id=$1`, id)
	if err = insertAuthSessionWithPersistence(ctx, db, adminSessionKind, id, id, true); err != nil {
		t.Fatal(err)
	}
	call := func(self bool, input adminAccountInput) *httptest.ResponseRecorder {
		t.Helper()
		raw, _ := json.Marshal(input)
		r := httptest.NewRequest(http.MethodPut, "/api/admin/profile", bytes.NewReader(raw))
		w := httptest.NewRecorder()
		if self {
			a.handleOwnAdminProfile(w, r, adminUser{ID: id})
		} else {
			a.handleBackofficeAdminAccount(w, r, "qa-backoffice", id)
		}
		return w
	}
	modified := email + ".new"
	w := call(true, adminAccountInput{Name: "Unwanted", Email: modified, CurrentPassword: "Original123!"})
	if w.Code != 400 || !bytes.Contains(w.Body.Bytes(), []byte("owner_email_locked")) {
		t.Fatalf("changed email %d %s", w.Code, w.Body.String())
	}
	var currentEmail, name, phone string
	if err = db.QueryRowContext(ctx, `select email,name,profile_phone from admin_users where id=$1`, id).Scan(&currentEmail, &name, &phone); err != nil || currentEmail != email || name != "Profile QA" {
		t.Fatalf("denied update changed profile %q %q %v", currentEmail, name, err)
	}
	picture := "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jp1sAAAAASUVORK5CYII="
	w = call(true, adminAccountInput{Name: "Updated QA", Phone: "0812345678", Image: &picture})
	if w.Code != 200 {
		t.Fatalf("omitted email %d %s", w.Code, w.Body.String())
	}
	w = call(true, adminAccountInput{Name: "Updated QA", Email: email, Phone: "0812345678"})
	if w.Code != 200 {
		t.Fatalf("legacy unchanged email %d %s", w.Code, w.Body.String())
	}
	var storedImage string
	if err = db.QueryRowContext(ctx, `select email,name,profile_phone,profile_image from admin_users where id=$1`, id).Scan(&currentEmail, &name, &phone, &storedImage); err != nil || currentEmail != email || name != "Updated QA" || phone != "0812345678" || storedImage != picture {
		t.Fatalf("profile fields incorrect %v", err)
	}
	var active int
	if err = db.QueryRowContext(ctx, `select count(*) from admin_sessions where admin_id=$1 and revoked_at is null`, id).Scan(&active); err != nil || active != 1 {
		t.Fatalf("profile update revoked session %d %v", active, err)
	}
	w = call(true, adminAccountInput{Name: name, Password: "Changed123!", CurrentPassword: "wrong"})
	if w.Code != 403 {
		t.Fatalf("wrong password %d", w.Code)
	}
	w = call(true, adminAccountInput{Name: name, Password: "Changed123!", CurrentPassword: "Original123!"})
	if w.Code != 200 || !bytes.Contains(w.Body.Bytes(), []byte(`"reauthenticate":true`)) {
		t.Fatalf("password update %d %s", w.Code, w.Body.String())
	}
	var newHash string
	if err = db.QueryRowContext(ctx, `select password_hash from admin_users where id=$1`, id).Scan(&newHash); err != nil || bcrypt.CompareHashAndPassword([]byte(newHash), []byte("Changed123!")) != nil {
		t.Fatal("password was not updated", err)
	}
	if err = db.QueryRowContext(ctx, `select count(*) from admin_sessions where admin_id=$1 and revoked_at is null`, id).Scan(&active); err != nil || active != 0 {
		t.Fatal("password did not revoke session", active, err)
	}
	w = call(false, adminAccountInput{Name: name, Email: modified, Phone: phone})
	if w.Code != 200 {
		t.Fatalf("Backoffice email update %d %s", w.Code, w.Body.String())
	}
	if err = db.QueryRowContext(ctx, `select email from admin_users where id=$1`, id).Scan(&currentEmail); err != nil || currentEmail != modified {
		t.Fatal("Backoffice email not updated", currentEmail, err)
	}
}
