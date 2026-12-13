package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"strings"
)

type mediaSource struct {
	table, column, owner, kind string
	json, avatar               bool
}

// Identifiers and owner expressions are fixed in code. Never accept them from CLI input.
var mediaSources = []mediaSource{
	{table: "tournament_entries", column: "payload", owner: "admin_id", kind: "tournament_portrait", json: true},
	{table: "tournament_people", column: "payload", owner: "admin_id", kind: "tournament_portrait", json: true},
	{table: "tournament_officials", column: "payload", owner: "admin_id", kind: "tournament_portrait", json: true},
	{table: "tournaments", column: "settings", owner: "admin_id", kind: "tournament_portrait", json: true},
	{table: "pos_products", column: "image_data", owner: "admin_id", kind: "pos"},
	{table: "pos_settings", column: "logo_data", owner: "admin_id", kind: "pos"},
	{table: "pos_settings", column: "navbar_icon_data", owner: "admin_id", kind: "pos"},
	{table: "pos_settings", column: "payment_qr_image", owner: "admin_id", kind: "pos"},
	{table: "admin_users", column: "logo_data", owner: "id", kind: "admin_branding"},
	{table: "booking_settings", column: "logo_data", owner: "admin_id", kind: "booking_branding"},
	{table: "booking_settings", column: "popup_image", owner: "admin_id", kind: "booking_branding"},
	{table: "booking_settings", column: "payment_qr_image", owner: "admin_id", kind: "booking_branding"},
	{table: "members", column: "avatar_data", owner: "admin_id", kind: "member_avatar", avatar: true},
	{table: "booking_payments", column: "slip_data", owner: "admin_id", kind: "booking_slip"},
	{table: "coin_purchase_orders", column: "slip_image", owner: "admin_id", kind: "coin_slip"},
	{table: "system_settings", column: "value", owner: "'coin-shop'", kind: "coin_qr"},
	{table: "support_issues", column: "images", owner: "'support:'||id", kind: "support", json: true},
}

func (s mediaSource) rowID() string {
	if s.table == "system_settings" {
		return "key"
	}
	if s.table == "pos_settings" || s.table == "booking_settings" {
		return "admin_id"
	}
	return "id"
}

func mediaSourceHash(value string) string {
	digest := sha256.Sum256([]byte(value))
	return hex.EncodeToString(digest[:])
}

func replaceMediaImages(value any, replace func(string) (string, error)) (any, error) {
	switch typed := value.(type) {
	case string:
		return replace(typed)
	case map[string]any:
		for key, item := range typed {
			next, err := replaceMediaImages(item, replace)
			if err != nil {
				return nil, err
			}
			typed[key] = next
		}
	case []any:
		for i, item := range typed {
			next, err := replaceMediaImages(item, replace)
			if err != nil {
				return nil, err
			}
			typed[i] = next
		}
	}
	return value, nil
}

func (a *app) runMediaMigration(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("media-migrate", flag.ContinueOnError)
	copyFiles := flags.Bool("apply", false, "copy and verify files without changing the source")
	finalize := flags.Bool("finalize", false, "replace verified legacy values after a restore rehearsal")
	dryRun := flags.Bool("dry-run", false, "report candidates without changing data (default)")
	limit := flags.Int("batch-size", 100, "maximum rows to examine per data source")
	selected := flags.String("source", "", "optional source in table.column form")
	after := flags.String("after-id", "", "skip earlier rows for the selected source")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if (*copyFiles && *finalize) || (*dryRun && (*copyFiles || *finalize)) || *limit < 1 || *limit > 1000 {
		return fmt.Errorf("choose one mode and a batch size from 1 to 1000")
	}
	if *after != "" && *selected == "" {
		return fmt.Errorf("after-id requires a specific source")
	}
	return a.withMediaJobLock(ctx, func() error {
		found := false
		for _, source := range mediaSources {
			if *selected != "" && *selected != source.table+"."+source.column {
				continue
			}
			found = true
			if err := a.migrateMediaSource(ctx, source, *copyFiles, *finalize, *limit, *after); err != nil {
				return err
			}
		}
		if !found {
			return fmt.Errorf("unknown media source %q", *selected)
		}
		return nil
	})
}

type mediaMigrationRow struct{ id, owner, raw string }

func (a *app) migrateMediaSource(ctx context.Context, source mediaSource, copyFiles, finalize bool, limit int, after string) error {
	rawExpr := "s." + source.column + "::text"
	matchExpr := rawExpr + " ~* 'data:image/'"
	if source.table == "system_settings" {
		matchExpr += " and s.key='coinPaymentQrImage'"
	}
	if source.avatar {
		rawExpr = "encode(s.avatar_data,'hex')"
		matchExpr = "s.avatar_data is not null and s.avatar_file_url=''"
	}
	presence := ""
	if copyFiles {
		presence = " and c.source_id is null"
	} else if finalize {
		presence = " and c.source_id is not null"
	}
	rowID := "s." + source.rowID()
	query := fmt.Sprintf(`select %s,coalesce(%s,''),%s from %s s
		left join media_migration_candidates c on c.source_table=$1 and c.source_column=$2 and c.source_id=%s
		where %s%s and %s>$4 order by %s limit $3`, rowID, source.owner, rawExpr, source.table, rowID, matchExpr, presence, rowID, rowID)
	if source.owner == "id" || source.owner == "admin_id" {
		query = strings.Replace(query, "coalesce("+source.owner+",", "coalesce(s."+source.owner+",", 1)
	}
	rows, err := a.db.QueryContext(ctx, query, source.table, source.column, limit, after)
	if err != nil {
		return fmt.Errorf("%s.%s: %w", source.table, source.column, err)
	}
	batch := []mediaMigrationRow{}
	for rows.Next() {
		var row mediaMigrationRow
		if err = rows.Scan(&row.id, &row.owner, &row.raw); err != nil {
			rows.Close()
			return err
		}
		batch = append(batch, row)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return err
	}
	failures := 0
	for _, row := range batch {
		if finalize {
			err = a.finalizeMediaRow(ctx, source, row)
		} else if copyFiles {
			err = a.copyMediaRow(ctx, source, row)
		}
		if err != nil {
			failures++
			log.Printf("media migration source=%s.%s row=%s failed; original retained: %v", source.table, source.column, row.id, err)
		}
	}
	log.Printf("media migration source=%s.%s selected=%d failed=%d", source.table, source.column, len(batch), failures)
	if len(batch) > 0 {
		log.Printf("media migration source=%s.%s after-id=%q", source.table, source.column, batch[len(batch)-1].id)
	}
	return nil
}

func (a *app) copyMediaRow(ctx context.Context, source mediaSource, row mediaMigrationRow) error {
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	fileURLs := []string{}
	copied := map[string]string{}
	replace := func(value string) (string, error) {
		if url, exists := copied[value]; exists {
			return url, nil
		}
		url, err := externalizeImage(ctx, tx, row.owner, source.kind, value)
		if err == nil && url != value {
			fileURLs = append(fileURLs, url)
			copied[value] = url
		}
		return url, err
	}
	var replacement string
	switch {
	case source.avatar:
		var data []byte
		if data, err = hex.DecodeString(row.raw); err == nil {
			replacement, err = writeMediaImage(ctx, tx, row.owner, source.kind, data, false)
			fileURLs = append(fileURLs, replacement)
		}
	case source.json:
		var value any
		decoder := json.NewDecoder(strings.NewReader(row.raw))
		decoder.UseNumber()
		if err = decoder.Decode(&value); err == nil {
			if value, err = replaceMediaImages(value, replace); err == nil {
				var data []byte
				data, err = json.Marshal(value)
				replacement = string(data)
			}
		}
	default:
		replacement, err = replace(row.raw)
	}
	if err != nil {
		return err
	}
	if len(fileURLs) == 0 {
		return fmt.Errorf("no supported image data")
	}
	_, err = tx.ExecContext(ctx, `insert into media_migration_candidates(source_table,source_id,source_column,source_hash,replacement,file_urls)
		values($1,$2,$3,$4,$5,$6)`, source.table, row.id, source.column, mediaSourceHash(row.raw), replacement, fileURLs)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (a *app) finalizeMediaRow(ctx context.Context, source mediaSource, row mediaMigrationRow) error {
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var hash, replacement string
	var urlJSON []byte
	var urls []string
	err = tx.QueryRowContext(ctx, `select source_hash,replacement,to_json(file_urls) from media_migration_candidates
		where source_table=$1 and source_id=$2 and source_column=$3 for update`, source.table, row.id, source.column).Scan(&hash, &replacement, &urlJSON)
	if err != nil {
		return err
	}
	if err = json.Unmarshal(urlJSON, &urls); err != nil {
		return err
	}
	if hash == mediaSourceHash(row.raw) {
		for _, url := range urls {
			var key, expected string
			if err = tx.QueryRowContext(ctx, `select storage_key,sha256 from media_files where id=$1 and owner_scope=$2`, managedImageID(url), row.owner).Scan(&key, &expected); err != nil {
				return err
			}
			data, readErr := readManagedImage(key)
			if readErr != nil || mediaSourceHash(string(data)) != expected {
				return fmt.Errorf("backup candidate file failed checksum")
			}
		}
		update := source.column + "=$2"
		check := source.column + "::text=$3"
		if source.json {
			update += "::jsonb"
		}
		if source.avatar {
			update = "avatar_file_url=$2,avatar_data=null,avatar_version=avatar_version+1"
			check = "encode(avatar_data,'hex')=$3 and avatar_file_url=''"
		}
		result, err := tx.ExecContext(ctx, fmt.Sprintf("update %s set %s where %s=$1 and %s", source.table, update, source.rowID(), check), row.id, replacement, row.raw)
		if err != nil {
			return err
		}
		if n, _ := result.RowsAffected(); n == 0 {
			log.Printf("media migration source changed during migration: %s row=%s", source.table, row.id)
		}
	} else {
		log.Printf("media migration source changed; rerun copy: %s row=%s", source.table, row.id)
	}
	_, err = tx.ExecContext(ctx, `delete from media_migration_candidates where source_table=$1 and source_id=$2 and source_column=$3`, source.table, row.id, source.column)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (a *app) withMediaJobLock(ctx context.Context, work func() error) error {
	conn, err := a.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	var locked bool
	if err := conn.QueryRowContext(ctx, "select pg_try_advisory_lock(77102531)").Scan(&locked); err != nil {
		return err
	}
	if !locked {
		return fmt.Errorf("another media job is running")
	}
	defer conn.ExecContext(context.Background(), "select pg_advisory_unlock(77102531)")
	return work()
}
