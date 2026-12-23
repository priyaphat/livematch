package main

import (
	"bytes"
	"database/sql"
	"encoding/base64"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLegacyImageUsesBrowserCacheAndETag(t *testing.T) {
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	value := "data:image/png;base64," + base64.StdEncoding.EncodeToString(buffer.Bytes())
	w := httptest.NewRecorder()
	serveLegacyImageValue(w, httptest.NewRequest(http.MethodGet, "/image", nil), value)
	if w.Code != 200 || w.Header().Get("Cache-Control") != "private, max-age=300" || w.Header().Get("ETag") == "" || !strings.Contains(w.Header().Get("Vary"), "Cookie") {
		t.Fatalf("headers: %d %v", w.Code, w.Header())
	}
	r := httptest.NewRequest(http.MethodGet, "/image", nil)
	r.Header.Set("If-None-Match", w.Header().Get("ETag"))
	cached := httptest.NewRecorder()
	serveLegacyImageValue(cached, r, value)
	if cached.Code != 304 || cached.Body.Len() != 0 {
		t.Fatalf("conditional image: %d %d bytes", cached.Code, cached.Body.Len())
	}
}

func TestManagedMediaMigrationAndCleanupPostgres(t *testing.T) {
	dsn := os.Getenv("LIVEMATCH_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set LIVEMATCH_TEST_DATABASE_URL for media integration")
	}
	ctx := t.Context()
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	root := t.TempDir()
	t.Setenv("MEDIA_STORAGE_DIR", root)
	t.Setenv("TOURNAMENT_FILE_STORAGE_DIR", t.TempDir())
	t.Setenv("BOOKING_SLIP_STORAGE_DIR", t.TempDir())
	a := &app{db: db}
	for _, migrate := range []func() error{
		func() error { return a.migrate(ctx) },
		func() error { return a.migrateTournament(ctx) },
		func() error { return a.migrateMediaSchema(ctx) },
	} {
		if err = migrate(); err != nil {
			t.Fatal(err)
		}
	}
	id := "media-test-" + randHex(5)
	var buffer bytes.Buffer
	if err = png.Encode(&buffer, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	original := "data:image/png;base64," + base64.StdEncoding.EncodeToString(buffer.Bytes())
	if _, err = db.ExecContext(ctx, "insert into admin_users(id,email,name,password_hash,logo_data) values($1,$1||'@test.invalid','test','unused',$2)", id, original); err != nil {
		t.Fatal(err)
	}
	defer db.Exec("delete from admin_users where id=$1", id)
	if err := a.runMediaMigration(ctx, []string{"--apply"}); err != nil {
		t.Fatal(err)
	}
	var current, replacement string
	if err := db.QueryRowContext(ctx, "select logo_data from admin_users where id=$1", id).Scan(&current); err != nil || current != original {
		t.Fatalf("copy changed original: %s, %v", current, err)
	}
	if err := db.QueryRowContext(ctx, "select replacement from media_migration_candidates where source_id=$1", id).Scan(&replacement); err != nil {
		t.Fatal(err)
	}
	// Simulate a file lost after a migration copy but before finalize.
	var copiedKey string
	if err := db.QueryRowContext(ctx, "select storage_key from media_files where id=$1", managedImageID(replacement)).Scan(&copiedKey); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, copiedKey)); err != nil {
		t.Fatal(err)
	}
	if err := a.runMediaAudit(ctx, []string{"--dry-run", "--recover-legacy"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, copiedKey)); !os.IsNotExist(err) {
		t.Fatalf("dry-run wrote a file: %v", err)
	}
	if err := a.runMediaAudit(ctx, []string{"--apply", "--recover-legacy"}); err != nil {
		t.Fatal(err)
	}
	if recovered, err := os.ReadFile(filepath.Join(root, copiedKey)); err != nil || !bytes.Equal(recovered, buffer.Bytes()) {
		t.Fatalf("legacy recovery did not restore exact bytes: %v", err)
	}
	if err := a.runMediaMigration(ctx, []string{"--apply"}); err != nil {
		t.Fatal(err)
	}
	if err := a.runMediaMigration(ctx, []string{"--finalize"}); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, "select logo_data from admin_users where id=$1", id).Scan(&current); err != nil || current != replacement {
		t.Fatalf("finalize failed: %s, %v", current, err)
	}
	restored, err := localImageBytes(ctx, db, id, "admin_branding", current)
	if err != nil || !bytes.Equal(restored, buffer.Bytes()) {
		t.Fatalf("managed image changed: %v", err)
	}
	if _, err = localImageBytes(ctx, db, "foreign", "admin_branding", current); err == nil {
		t.Fatal("cross-account media read should fail")
	}
	posURL, err := writeMediaImage(ctx, db, id, "pos", buffer.Bytes(), false)
	if err != nil {
		t.Fatal(err)
	}
	posID := managedImageID(posURL)
	posKey := posID + ".png"
	defer db.Exec(`delete from media_files where id=$1`, posID)
	if err := os.Remove(filepath.Join(root, posKey)); err != nil {
		t.Fatal(err)
	}
	if recovered, err := localImageBytes(ctx, db, id, "pos", posURL); err != nil || !bytes.Equal(recovered, buffer.Bytes()) {
		t.Fatalf("POS recovery lost uploaded bytes: %v", err)
	}
	if restored, err := os.ReadFile(filepath.Join(root, posKey)); err != nil || !bytes.Equal(restored, buffer.Bytes()) {
		t.Fatalf("POS file was not reconstructed: %v", err)
	}
	if _, err := localImageBytes(ctx, db, "foreign", "pos", posURL); err == nil {
		t.Fatal("cross-account POS recovery should fail")
	}
	if _, err := db.Exec(`update media_files set recovery_data=null where id=$1`, posID); err != nil {
		t.Fatal(err)
	}
	if err := a.backfillPOSMediaRecovery(ctx); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, posKey)); err != nil {
		t.Fatal(err)
	}
	if recovered, err := localImageBytes(ctx, db, id, "pos", posURL); err != nil || !bytes.Equal(recovered, buffer.Bytes()) {
		t.Fatalf("POS backfill did not preserve the uploaded bytes: %v", err)
	}
	stagedURL, err := writeMediaImage(ctx, db, id, "admin_branding", buffer.Bytes(), true)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, managedImageID(stagedURL)+".png")); err != nil {
		t.Fatal(err)
	}
	if err := externalizeImages(ctx, db, id, "admin_branding", &stagedURL); err == nil {
		t.Fatal("attached a staged image whose bytes were missing")
	}
	orphan, err := writeMediaImage(ctx, db, id, "admin_branding", buffer.Bytes(), false)
	if err != nil {
		t.Fatal(err)
	}
	key := strings.TrimPrefix(orphan, mediaURLPrefix) + ".png"
	path := filepath.Join(root, key)
	past := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(path, past, past); err != nil {
		t.Fatal(err)
	}
	if err := a.runMediaCleanup(ctx, []string{"--dry-run"}); err != nil {
		t.Fatal(err)
	}
	if err := a.runMediaCleanup(ctx, []string{"--apply"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal("file was removed before the grace period", err)
	}
	conn, err := db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = conn.ExecContext(ctx, "select pg_advisory_lock(77102531)"); err != nil {
		conn.Close()
		t.Fatal(err)
	}
	overlapErr := a.runMediaCleanup(ctx, []string{"--apply"})
	_, unlockErr := conn.ExecContext(ctx, "select pg_advisory_unlock(77102531)")
	conn.Close()
	if overlapErr == nil || unlockErr != nil {
		t.Fatalf("overlapping cleanup must be rejected: cleanup=%v unlock=%v", overlapErr, unlockErr)
	}
	if _, err := db.ExecContext(ctx, "update media_orphan_candidates set first_seen=now()-interval '31 days' where storage_key=$1", key); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "update admin_users set logo_data=$2 where id=$1", id, orphan); err != nil {
		t.Fatal(err)
	}
	if err := a.runMediaCleanup(ctx, []string{"--apply"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal("a file that regained a reference was removed", err)
	}
	if _, err := db.ExecContext(ctx, "update admin_users set logo_data=$2 where id=$1", id, current); err != nil {
		t.Fatal(err)
	}
	if err := a.runMediaCleanup(ctx, []string{"--apply"}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "update media_orphan_candidates set first_seen=now()-interval '31 days' where storage_key=$1", key); err != nil {
		t.Fatal(err)
	}
	if err := a.runMediaCleanup(ctx, []string{"--apply"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("expired orphan still exists: %v", err)
	}
	if _, err := localImageBytes(ctx, db, id, "admin_branding", current); err != nil {
		t.Fatal("referenced file was removed", err)
	}
}
