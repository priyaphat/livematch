package main

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"strings"
)

func publicTournamentImageURLTree(value any, token string) {
	_, _ = replaceMediaImages(value, func(path string) (string, error) {
		if id := tournamentStagedImageID(path); id != "" {
			return "/api/public-tournament/files/" + id + "?token=" + url.QueryEscape(token), nil
		}
		if managedImageID(path) != "" {
			return path + "?token=" + url.QueryEscape(token), nil
		}
		return path, nil
	})
}

func bindTournamentDirectorPhoto(ctx context.Context, db mediaWriter, adminID, tournamentID string, record map[string]any) error {
	photo, ok := record["photoUrl"].(string)
	if !ok || photo == "" {
		return nil
	}
	if fileID := tournamentStagedImageID(photo); fileID != "" {
		result, err := db.ExecContext(ctx, `update tournament_files set staged=false,expires_at=null where
			id=$1 and admin_id=$2 and tournament_id=$3 and kind='director_photo' and (not staged or expires_at>now())`,
			fileID, adminID, tournamentID)
		if err != nil {
			return err
		}
		if n, _ := result.RowsAffected(); n != 1 {
			return fmt.Errorf("รูปกรรมการไม่ถูกต้องหรือหมดอายุ")
		}
		return nil
	}
	err := externalizeImages(ctx, db, adminID, "tournament_portrait", &photo)
	if err == nil {
		record["photoUrl"] = photo
	}
	return err
}

func tournamentStagedImageID(value string) string {
	id, found := strings.CutPrefix(value, "/api/tournament/files/")
	if found && managedImageReference.MatchString(id) && strings.HasPrefix(id, "tfile-") && len(id) == 26 {
		return id
	}
	return ""
}

func bindTournamentImages(ctx context.Context, tx *sql.Tx, adminID, tournamentID string, entry map[string]any, members []map[string]any) error {
	fields := []string{"teamLogoUrl", "photoUrl", "partnerPhotoUrl"}
	total := int64(0)
	for index, field := range fields {
		value := stringValue(entry[field], "")
		if index > 0 && index <= len(members) && value == "" {
			value = stringValue(members[index-1]["photoUrl"], "")
		}
		if value == "" {
			continue
		}
		if fileID := tournamentStagedImageID(value); fileID != "" {
			var size int64
			kind := "player_photo"
			if index == 0 {
				kind = "team_logo"
			}
			err := tx.QueryRowContext(ctx, `update tournament_files set staged=false,expires_at=null
				where id=$1 and admin_id=$2 and tournament_id=$3 and kind=$4 and mime_type like 'image/%'
				and (not staged or expires_at>now()) returning size_bytes`, fileID, adminID, tournamentID, kind).Scan(&size)
			if err != nil {
				return fmt.Errorf("รูปอัปโหลดไม่ถูกต้องหรือหมดอายุ กรุณาเลือกรูปใหม่")
			}
			total += size
		} else if strings.HasPrefix(value, "data:image/") {
			raw, err := decodeDataURL(value)
			if err != nil || len(raw) > tournamentImageMaxBytes {
				return fmt.Errorf("รูปแต่ละรูปต้องไม่เกิน 5 MB")
			}
			total += int64(len(raw))
			value, err = writeMediaImage(ctx, tx, adminID, "tournament_portrait", raw, false)
			if err != nil {
				return err
			}
		} else if managedImageID(value) != "" {
			if err := externalizeImages(ctx, tx, adminID, "tournament_portrait", &value); err != nil {
				return err
			}
		}
		entry[field] = value
		if index > 0 && index <= len(members) {
			members[index-1]["photoUrl"] = value
		}
	}
	if total > tournamentRegistrationImagesMaxBytes {
		return fmt.Errorf("รูปทั้งหมดหลังบีบอัดต้องไม่เกิน 10 MB")
	}
	return nil
}
