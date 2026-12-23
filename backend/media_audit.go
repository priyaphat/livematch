package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
)

func uploadedStorageRoots() []mediaCleanupRoot {
	return []mediaCleanupRoot{
		{"media", mediaStorageDir()}, {"tournament", tournamentFileStorageDir()},
		{"booking", bookingSlipStorageDir()}, {"bells", announcementBellStorageDir()},
	}
}

// Production Compose requires the upload roots to be separate mounted paths.
// Checking mountinfo before creating anything avoids accepting uploads into a
// container writable layer when a volume was accidentally omitted.
func checkMediaStorage() error {
	var mountInfo []byte
	if os.Getenv("MEDIA_REQUIRE_MOUNTS") == "true" {
		var err error
		mountInfo, err = os.ReadFile("/proc/self/mountinfo")
		if err != nil {
			return fmt.Errorf("upload mount check: %w", err)
		}
	}
	for _, storage := range uploadedStorageRoots() {
		if mountInfo != nil {
			mounted := false
			for _, line := range strings.Split(string(mountInfo), "\n") {
				fields := strings.Fields(line)
				if len(fields) >= 6 && fields[4] == filepath.ToSlash(filepath.Clean(storage.directory)) {
					mounted = true
					break
				}
			}
			if !mounted {
				return fmt.Errorf("upload storage %s is not mounted: %s", storage.name, storage.directory)
			}
		}
		if err := os.MkdirAll(storage.directory, 0o750); err != nil {
			return fmt.Errorf("upload storage %s: %w", storage.name, err)
		}
		f, err := os.CreateTemp(storage.directory, ".storage-check-*")
		if err != nil {
			return fmt.Errorf("upload storage %s: %w", storage.name, err)
		}
		name := f.Name()
		_, err = f.WriteString("livematch-storage-check")
		if err == nil {
			err = f.Sync()
		}
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
		if removeErr := os.Remove(name); err == nil {
			err = removeErr
		}
		if err != nil {
			return fmt.Errorf("upload storage %s: %w", storage.name, err)
		}
	}
	return nil
}

type mediaAuditRecord struct {
	id, key, checksum string
	size              int64
}

func verifyMediaFile(root *os.Root, record mediaAuditRecord) error {
	if !filepath.IsLocal(filepath.FromSlash(record.key)) || record.size < 0 {
		return errors.New("invalid file metadata")
	}
	f, err := root.Open(filepath.FromSlash(record.key))
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || (record.size > 0 && info.Size() != record.size) {
		return errors.New("size or file type mismatch")
	}
	if record.checksum == "" {
		return nil // Old files without a checksum are reported but never auto-restored.
	}
	h := sha256.New()
	if _, err = io.Copy(h, f); err != nil {
		return err
	}
	if !strings.EqualFold(hex.EncodeToString(h.Sum(nil)), record.checksum) {
		return errors.New("checksum mismatch")
	}
	return nil
}

// Recover only exact missing bytes. Link a verified temporary file atomically,
// refusing to overwrite an existing file even if a concurrent upload wins.
func recoverMediaFile(destination, source *os.Root, record mediaAuditRecord) error {
	return recoverMediaFileFromKey(destination, source, record, record.key)
}

func recoverMediaFileFromKey(destination, source *os.Root, record mediaAuditRecord, sourceKey string) error {
	if len(record.checksum) != 64 || record.size <= 0 {
		return errors.New("missing checksum or size")
	}
	checkSource := record
	checkSource.key = sourceKey
	if err := verifyMediaFile(source, checkSource); err != nil {
		return err
	}
	key := filepath.FromSlash(record.key)
	if err := destination.MkdirAll(filepath.Dir(key), 0o750); err != nil {
		return err
	}
	input, err := source.Open(filepath.FromSlash(sourceKey))
	if err != nil {
		return err
	}
	defer input.Close()
	tmp := key + ".recover-" + randHex(8) + ".tmp"
	output, err := destination.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o640)
	if err != nil {
		return err
	}
	defer destination.Remove(tmp)
	_, err = io.Copy(output, io.LimitReader(input, record.size+1))
	if err == nil {
		err = output.Sync()
	}
	if closeErr := output.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	check := record
	check.key = tmp
	if err = verifyMediaFile(destination, check); err != nil {
		return err
	}
	return destination.Link(tmp, key)
}

// Existing volumes can contain exact image bytes under an older ID. Restrict
// matching to files of the expected size and verify SHA-256 before recovery.
func findMediaChecksum(root *os.Root, record mediaAuditRecord) string {
	var found string
	_ = fs.WalkDir(root.FS(), ".", func(key string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.Type().IsRegular() || key == record.key {
			return nil
		}
		info, err := entry.Info()
		if err != nil || info.Size() != record.size {
			return nil
		}
		candidate := record
		candidate.key = key
		if verifyMediaFile(root, candidate) == nil {
			found = key
			return fs.SkipAll
		}
		return nil
	})
	return found
}

func (a *app) runMediaAudit(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("media-audit", flag.ContinueOnError)
	backup := flags.String("recover-from", "", "directory containing verified media/, tournament/, booking/ subdirectories")
	legacy := flags.Bool("recover-legacy", false, "look for exact matching legacy image bytes retained in PostgreSQL")
	existing := flags.Bool("recover-existing", false, "look for exact matching bytes under an older name in the same volume")
	apply := flags.Bool("apply", false, "restore missing files from recover-from; otherwise report only")
	dryRun := flags.Bool("dry-run", false, "report only (default)")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *apply && (*dryRun || (*backup == "" && !*legacy && !*existing)) {
		return errors.New("apply requires a recovery source and cannot be combined with dry-run")
	}
	return a.withMediaJobLock(ctx, func() error {
		refs, err := loadMediaReferences(ctx, a.db)
		if err != nil {
			return err
		}
		known := make(map[string]bool)
		queries := map[string]string{
			"media":      `select id,storage_key,sha256,size_bytes from media_files`,
			"tournament": `select id,storage_key,sha256,size_bytes from tournament_files`,
			"booking":    `select id,slip_file_key,slip_sha256,slip_size_bytes from booking_payments where slip_file_key<>''`,
		}
		for _, storage := range uploadedStorageRoots() {
			query := queries[storage.name]
			if query == "" {
				continue
			}
			rows, err := a.db.QueryContext(ctx, query)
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
				known[record.id] = true
				if refs.contains(storage.name, record.key) {
					records = append(records, record)
				}
			}
			rows.Close()
			if err = rows.Err(); err != nil {
				return err
			}
			if err := a.auditMediaRoot(ctx, storage, records, *backup, *legacy, *existing, *apply); err != nil {
				return err
			}
		}
		for id := range refs.ids {
			if !known[id] {
				log.Printf("media audit id=%s state=missing-metadata", id)
			}
		}
		return nil
	})
}

func (a *app) auditMediaRoot(ctx context.Context, storage mediaCleanupRoot, records []mediaAuditRecord, backup string, legacy, existing, apply bool) error {
	root, err := os.OpenRoot(storage.directory)
	if err != nil {
		return fmt.Errorf("media audit root=%s: %w", storage.name, err)
	}
	defer root.Close()
	var source *os.Root
	if backup != "" {
		source, err = os.OpenRoot(filepath.Join(backup, storage.name))
		if err != nil {
			return fmt.Errorf("backup root=%s: %w", storage.name, err)
		}
		defer source.Close()
	}
	var valid, missing, invalid, recoverable, recovered int
	for _, record := range records {
		err := verifyMediaFile(root, record)
		if err == nil {
			valid++
			continue
		}
		if !errors.Is(err, os.ErrNotExist) {
			invalid++
			log.Printf("media audit root=%s id=%s state=invalid error=%v", storage.name, record.id, err)
			continue
		}
		missing++
		log.Printf("media audit root=%s id=%s state=missing", storage.name, record.id)
		if len(record.checksum) != 64 || record.size <= 0 {
			continue
		}
		if source != nil && verifyMediaFile(source, record) == nil {
			recoverable++
			if apply {
				if err = recoverMediaFile(root, source, record); err != nil {
					log.Printf("media audit root=%s id=%s recovery-failed=%v", storage.name, record.id, err)
					continue
				}
				recovered++
			}
			continue
		}
		if existing {
			if key := findMediaChecksum(root, record); key != "" {
				recoverable++
				if apply {
					if err := recoverMediaFileFromKey(root, root, record, key); err != nil {
						log.Printf("media audit root=%s id=%s existing-recovery-failed=%v", storage.name, record.id, err)
						continue
					}
					recovered++
				}
				continue
			}
		}
		if legacy {
			data, err := a.legacyMediaRecoveryBytes(ctx, storage.name, record)
			if err != nil {
				return err
			}
			if len(data) == 0 {
				continue
			}
			recoverable++
			if apply {
				if err := writeVerifiedUpload(storage.directory, record.key, data); err != nil {
					log.Printf("media audit root=%s id=%s legacy-recovery-failed=%v", storage.name, record.id, err)
					continue
				}
				recovered++
			}
		}
	}
	log.Printf("media audit root=%s referenced=%d valid=%d missing=%d invalid=%d recoverable=%d recovered=%d", storage.name, len(records), valid, missing, invalid, recoverable, recovered)
	return nil
}

func (a *app) legacyMediaRecoveryBytes(ctx context.Context, root string, record mediaAuditRecord) ([]byte, error) {
	matches := func(data []byte) bool {
		return int64(len(data)) == record.size && strings.EqualFold(fmt.Sprintf("%x", sha256.Sum256(data)), record.checksum)
	}
	if root == "booking" {
		var value string
		if err := a.db.QueryRowContext(ctx, `select slip_data from booking_payments where id=$1 and slip_file_key=$2`, record.id, record.key).Scan(&value); err != nil {
			return nil, err
		}
		data, _ := decodeDataURL(value)
		if matches(data) {
			return data, nil
		}
		return nil, nil
	}
	if root != "media" {
		return nil, nil
	}
	var recovery []byte
	if err := a.db.QueryRowContext(ctx, `select recovery_data from media_files where id=$1 and kind='pos' and storage_key=$2`, record.id, record.key).Scan(&recovery); err == nil && matches(recovery) {
		return recovery, nil
	}
	var avatar []byte
	if err := a.db.QueryRowContext(ctx, `select avatar_data from members where avatar_file_url=$1 and avatar_data is not null limit 1`, mediaURLPrefix+record.id).Scan(&avatar); err == nil && matches(avatar) {
		return avatar, nil
	}
	// Pending migrations retain source values and a list of the exact file IDs
	// they created. Re-read only those rows; do not search by display name.
	rows, err := a.db.QueryContext(ctx, `select source_table,source_column,source_id,source_hash from media_migration_candidates where $1=any(file_urls)`, mediaURLPrefix+record.id)
	if err != nil {
		return nil, err
	}
	type candidate struct{ table, column, id, hash string }
	var candidates []candidate
	for rows.Next() {
		var item candidate
		if err = rows.Scan(&item.table, &item.column, &item.id, &item.hash); err != nil {
			rows.Close()
			return nil, err
		}
		candidates = append(candidates, item)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return nil, err
	}
	for _, item := range candidates {
		for _, source := range mediaSources {
			if source.table != item.table || source.column != item.column {
				continue
			}
			expression := source.column + "::text"
			if source.avatar {
				expression = "encode(avatar_data,'hex')"
			}
			var raw string
			query := fmt.Sprintf("select coalesce(%s,'') from %s where %s=$1", expression, source.table, source.rowID())
			if err := a.db.QueryRowContext(ctx, query, item.id).Scan(&raw); err != nil || mediaSourceHash(raw) != item.hash {
				continue
			}
			if source.avatar {
				data, _ := hex.DecodeString(raw)
				if matches(data) {
					return data, nil
				}
			} else if source.json {
				var value any
				var found []byte
				if json.Unmarshal([]byte(raw), &value) == nil {
					_, _ = replaceMediaImages(value, func(text string) (string, error) {
						data, _ := decodeDataURL(text)
						if matches(data) {
							found = data
						}
						return text, nil
					})
				}
				if len(found) != 0 {
					return found, nil
				}
			} else {
				data, _ := decodeDataURL(raw)
				if matches(data) {
					return data, nil
				}
			}
		}
	}
	return nil, nil
}
