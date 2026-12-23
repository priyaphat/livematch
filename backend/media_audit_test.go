package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestMediaAuditRecoversExactMissingFileOnly(t *testing.T) {
	backup, live := t.TempDir(), t.TempDir()
	data := []byte("original image bytes")
	record := mediaAuditRecord{id: "test", key: "owner/photo.jpg", size: int64(len(data)), checksum: fmt.Sprintf("%x", sha256.Sum256(data))}
	if err := writeVerifiedUpload(backup, record.key, data); err != nil {
		t.Fatal(err)
	}
	source, err := os.OpenRoot(backup)
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	destination, err := os.OpenRoot(live)
	if err != nil {
		t.Fatal(err)
	}
	defer destination.Close()
	if err = recoverMediaFile(destination, source, record); err != nil {
		t.Fatal(err)
	}
	if err = verifyMediaFile(destination, record); err != nil {
		t.Fatal(err)
	}
	if err = recoverMediaFile(destination, source, record); !os.IsExist(err) {
		t.Fatalf("expected no overwrite, got %v", err)
	}
	corrupt := record
	corrupt.checksum = fmt.Sprintf("%064d", 1)
	if err = recoverMediaFile(destination, source, corrupt); err == nil {
		t.Fatal("accepted wrong checksum")
	}
	escaped := record
	escaped.key = "../escape.jpg"
	if err = recoverMediaFile(destination, source, escaped); err == nil {
		t.Fatal("accepted escaped path")
	}
	if _, err = os.Stat(filepath.Join(live, "owner", "photo.jpg")); err != nil {
		t.Fatal(err)
	}
}
