package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var managedImageReference = regexp.MustCompile(`(?:mf-[a-f0-9]{40}|tfile-[a-f0-9]{20})`)

type mediaReferences struct {
	booking map[string]bool
	ids     map[string]bool
}

type mediaReader interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func mediaReferenceQueries() []string {
	// Include archived and withdrawn rows and saved snapshots with no status filter.
	sources := []string{
		"select slip_file_key from booking_payments where slip_file_key<>''",
		"select unnest(file_urls) from media_migration_candidates",
		"select id from media_files where staged_until>now()",
		"select id from tournament_files where staged and (expires_at is null or expires_at>now())",
		"select slip_file_id from tournament_payments where slip_file_id is not null",
		"select payload::text from tournament_matches",
		"select snapshot::text from tournament_draw_revisions",
		"select snapshot::text from tournament_draw_previews where expires_at>now()",
		"select details::text from tournament_audit_logs",
	}
	for _, source := range mediaSources {
		column := source.column
		if source.avatar {
			column = "avatar_file_url"
		}
		sources = append(sources, fmt.Sprintf("select %s::text from %s where %s::text ~ '(mf-|tfile-)'", column, source.table, column))
	}
	return sources
}

func loadMediaReferences(ctx context.Context, db mediaReader) (mediaReferences, error) {
	refs := mediaReferences{booking: map[string]bool{}, ids: map[string]bool{}}
	for i, query := range mediaReferenceQueries() {
		rows, err := db.QueryContext(ctx, query)
		if err != nil {
			return refs, fmt.Errorf("read media references (%d): %w", i, err)
		}
		for rows.Next() {
			var value string
			if err = rows.Scan(&value); err != nil {
				rows.Close()
				return refs, err
			}
			if i == 0 {
				refs.booking[filepath.ToSlash(value)] = true
			} else {
				for _, id := range managedImageReference.FindAllString(value, -1) {
					refs.ids[id] = true
				}
			}
		}
		rows.Close()
		if err = rows.Err(); err != nil {
			return refs, err
		}
	}
	return refs, nil
}

func hasManagedMediaReference(ctx context.Context, tx *sql.Tx, id string) (bool, error) {
	// Booking slip storage keys refer to a different root.
	query := `select exists(select 1 from (` + strings.Join(mediaReferenceQueries()[1:], " union all ") +
		`) as refs(value) where strpos(value,$1)>0)`
	var referenced bool
	err := tx.QueryRowContext(ctx, query, id).Scan(&referenced)
	return referenced, err
}

type mediaCleanupRoot struct{ name, directory string }

func (a *app) runMediaCleanup(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("media-cleanup", flag.ContinueOnError)
	apply := flags.Bool("apply", false, "record candidates and remove files confirmed unreferenced for 30 days")
	dryRun := flags.Bool("dry-run", false, "report candidates without changes (default)")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *apply && *dryRun {
		return errors.New("choose apply or dry-run")
	}
	return a.withMediaJobLock(ctx, func() error {
		refs, err := loadMediaReferences(ctx, a.db)
		if err != nil {
			return err
		}
		for _, root := range []mediaCleanupRoot{
			{"media", mediaStorageDir()}, {"tournament", tournamentFileStorageDir()}, {"booking", bookingSlipStorageDir()},
		} {
			if err = a.scanMediaRoot(ctx, root, refs, *apply); err != nil {
				return err
			}
		}
		return nil
	})
}

func (refs mediaReferences) contains(rootName, key string) bool {
	if rootName == "booking" {
		return refs.booking[key]
	}
	id := strings.SplitN(filepath.Base(key), ".", 2)[0]
	return refs.ids[id]
}

func (a *app) scanMediaRoot(ctx context.Context, storage mediaCleanupRoot, refs mediaReferences, apply bool) error {
	root, err := os.OpenRoot(storage.directory)
	if err != nil {
		return err
	}
	defer root.Close()
	var candidates, removed, bytes int64
	err = fs.WalkDir(root.FS(), ".", func(key string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || time.Since(info.ModTime()) < 24*time.Hour {
			return nil
		}
		switch strings.ToLower(filepath.Ext(key)) {
		case ".png", ".jpg", ".jpeg", ".webp", ".pdf", ".tmp":
		default:
			return nil
		}
		if storage.name != "booking" && managedImageReference.FindString(filepath.Base(key)) == "" {
			return nil
		}
		if refs.contains(storage.name, key) {
			if apply {
				_, err = a.db.ExecContext(ctx, "delete from media_orphan_candidates where root_name=$1 and storage_key=$2", storage.name, key)
			}
			return err
		}
		candidates++
		bytes += info.Size()
		fingerprint := fmt.Sprintf("%d:%d", info.Size(), info.ModTime().UnixNano())
		log.Printf("media cleanup root=%s file=%q bytes=%d reason=no-reference", storage.name, key, info.Size())
		if !apply {
			return nil
		}
		var firstSeen time.Time
		err = a.db.QueryRowContext(ctx, `insert into media_orphan_candidates(root_name,storage_key,fingerprint)
			values($1,$2,$3) on conflict(root_name,storage_key) do update set fingerprint=excluded.fingerprint,
			first_seen=case when media_orphan_candidates.fingerprint=excluded.fingerprint then media_orphan_candidates.first_seen else now() end
			returning first_seen`, storage.name, key, fingerprint).Scan(&firstSeen)
		if err != nil || time.Since(firstSeen) < 30*24*time.Hour {
			return err
		}
		deleted, err := a.purgeMediaCandidate(ctx, root, storage.name, key, info)
		if deleted {
			removed++
		}
		return err
	})
	log.Printf("media cleanup root=%s apply=%v candidates=%d bytes=%d removed=%d", storage.name, apply, candidates, bytes, removed)
	return err
}

func (a *app) purgeMediaCandidate(ctx context.Context, root *os.Root, rootName, key string, info fs.FileInfo) (bool, error) {
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	table := map[string]string{"media": "media_files", "tournament": "tournament_files"}[rootName]
	if table != "" {
		var id string
		err = tx.QueryRowContext(ctx, "select id from "+table+" where storage_key=$1 for update", key).Scan(&id)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return false, err
		}
	}
	current, err := loadMediaReferences(ctx, tx)
	if err != nil {
		return false, err
	}
	if current.contains(rootName, key) {
		_, err := tx.ExecContext(ctx, "delete from media_orphan_candidates where root_name=$1 and storage_key=$2", rootName, key)
		if err != nil {
			return false, err
		}
		return false, tx.Commit()
	}
	latest, err := root.Lstat(key)
	if err != nil || !latest.Mode().IsRegular() || latest.Size() != info.Size() || !latest.ModTime().Equal(info.ModTime()) {
		return false, err
	}
	if table != "" {
		if _, err = tx.ExecContext(ctx, "delete from "+table+" where storage_key=$1", key); err != nil {
			return false, err
		}
	}
	// Stop new attachments before removing the bytes. A failed unlink leaves
	// an orphan that can be retried without leaving a live record broken.
	if err = tx.Commit(); err != nil {
		return false, err
	}
	if err = root.Remove(key); err != nil {
		return false, err
	}
	_, err = a.db.ExecContext(ctx, "delete from media_orphan_candidates where root_name=$1 and storage_key=$2", rootName, key)
	return true, err
}
