package main

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
)

type stockAlert struct {
	ids                      []int64
	admin, location, summary string
	attempt                  int
}

// A short lease lets another process recover a job after a restart. Never hold
// product or configuration locks while uploading a photo.
func (a *app) processStockTelegram(ctx context.Context) (bool, error) {
	var j stockAlert
	// Claim one owner's pending events from the same polling window together.
	// Keep activation summaries and retries separate from new stock movements.
	rows, err := a.db.QueryContext(ctx, `with head as (
 select q.id,q.admin_id,q.product_id,q.attempts,q.due_at from pos_telegram_outbox q where q.due_at<=now()
 and not exists(select 1 from pos_telegram_outbox older where older.admin_id=q.admin_id and older.id<q.id)
 order by q.due_at,q.id limit 1 for update skip locked
 ), batch as materialized (
 select h.*, (select min(b.id) from pos_telegram_outbox b where b.admin_id=h.admin_id and b.id>h.id
 and (b.product_id='' or b.attempts<>h.attempts or b.due_at>least(now(),h.due_at+interval '2 seconds'))) as stop_id
 from head h)
 update pos_telegram_outbox o set attempts=o.attempts+1,due_at=now()+interval '45 seconds'
 from batch h where o.admin_id=h.admin_id and (o.id=h.id or (
 h.product_id<>'' and o.id>h.id and (h.stop_id is null or o.id<h.stop_id)))
 returning o.id,o.admin_id,o.location,o.attempts,o.summary_text`)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if err = rows.Scan(&id, &j.admin, &j.location, &j.attempt, &j.summary); err != nil {
			return false, err
		}
		j.ids = append(j.ids, id)
	}
	if err = rows.Err(); err != nil {
		return false, err
	}
	if len(j.ids) == 0 {
		return false, nil
	}
	timed, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	deliveryErr := a.deliverStockAlert(timed, j)
	if deliveryErr == nil || j.attempt >= 4 {
		_, err = a.db.ExecContext(ctx, "delete from pos_telegram_outbox where id=any($1)", j.ids)
	} else {
		_, err = a.db.ExecContext(ctx, `update pos_telegram_outbox set due_at=now()+$2*interval '1 second' where id=any($1)`, j.ids, 5*j.attempt*j.attempt)
	}
	if deliveryErr != nil {
		log.Printf("stock notification %d failed (attempt %d)", j.ids[0], j.attempt)
	}
	return true, err
}

func (a *app) runStockTelegram(ctx context.Context) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			for range 8 {
				more, err := a.processStockTelegram(ctx)
				if err != nil {
					log.Print("stock notification queue unavailable")
					break
				}
				if !more {
					break
				}
			}
		}
	}
}

func (a *app) deliverStockAlert(ctx context.Context, j stockAlert) error {
	s, err := readTelegramLink(ctx, a.db, j.admin)
	if err != nil {
		return err
	}
	target := s.target("pos")
	if !s.POSOn || !target.ready() || !a.features(ctx, j.admin).POSEnabled {
		return nil
	}
	text := j.summary
	var image string
	if text != "" {
		if j.location != "secondary" && !s.Primary || j.location != "primary" && !(s.Secondary && s.SecondaryAvailable) {
			return nil
		}
	} else {
		rows, err := a.db.QueryContext(ctx, `select case when q.location='primary' then 1 else 2 end,p.name,q.after_qty,p.unit,p.id,p.low_stock_threshold
 from pos_telegram_outbox q join pos_products p on p.admin_id=q.admin_id and p.id=q.product_id
 where q.admin_id=$1 and q.id=any($2) and p.active and p.track_stock and p.deleted_at is null
 and q.after_qty<q.before_qty and q.after_qty<=p.low_stock_threshold and (q.after_qty=0 or q.before_qty>p.low_stock_threshold)
 and ((q.location='primary' and $3 and p.stock_quantity<=p.low_stock_threshold)
 or (q.location='secondary' and $4 and p.secondary_stock_quantity<=p.low_stock_threshold))
 order by 1,q.after_qty,p.name,q.id`, j.admin, j.ids, s.Primary, s.Secondary && s.SecondaryAvailable)
		if err != nil {
			return err
		}
		defer rows.Close()
		var items []stockLine
		for rows.Next() {
			var item stockLine
			if err = rows.Scan(&item.loc, &item.name, &item.qty, &item.unit, &item.product, &item.limit); err != nil {
				return err
			}
			items = append(items, item)
		}
		if err = rows.Err(); err != nil {
			return err
		}
		switch len(items) {
		case 0:
			return nil
		case 1:
			item := items[0]
			title := "🟠 สินค้าใกล้หมด"
			if item.qty == 0 {
				title = "🔴 สินค้าหมด"
			}
			warehouse := s.PrimaryName
			if item.loc == 2 {
				warehouse = s.SecondaryName
			}
			text = fmt.Sprintf("%s\n\n%s\n📦 %s\nคงเหลือ %d %s\nเกณฑ์แจ้งเตือน %d %s", title, item.name, warehouse, item.qty, item.unit, item.limit, item.unit)
			if err = a.db.QueryRowContext(ctx, `select image_data from pos_products where admin_id=$1 and id=$2`, j.admin, item.product).Scan(&image); err != nil {
				return err
			}
		default:
			text = formatStockSummary(s, items, len(items))
		}
	}
	token, err := decryptSecret(target.token)
	if err != nil {
		return err
	}
	var photo []byte
	if image != "" {
		photo, _ = localImageBytes(ctx, a.db, j.admin, "pos", image)
	}
	// The destination may have been changed or disabled while preparing the image.
	var current bool
	if err = a.db.QueryRowContext(ctx, `select count(*)=cardinality($1::bigint[]) from pos_telegram_outbox q join telegram_preferences t using(admin_id)
 where q.id=any($1) and t.admin_id=$2 and t.revision=$3 and t.pos_enabled`, j.ids, j.admin, s.Revision).Scan(&current); err != nil {
		return err
	}
	if !current {
		return errors.New("configuration changed")
	}
	return sendTelegramNotification(ctx, token, target.chat, text, "", "product.jpg", photo)
}

func stockSummary(ctx context.Context, tx *sql.Tx, admin string, s telegramLink, primary, secondary bool) (string, error) {
	rows, err := tx.QueryContext(ctx, `select loc,name,qty,unit,count(*) over() from pos_products p
 cross join lateral (values (1,p.stock_quantity,$2::boolean),(2,p.secondary_stock_quantity,$3::boolean)) w(loc,qty,selected)
 where p.admin_id=$1 and active and track_stock and deleted_at is null and selected and qty<=low_stock_threshold
 order by loc,qty,name,p.id limit 400`, admin, primary, secondary)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	var items []stockLine
	var total int
	for rows.Next() {
		var item stockLine
		if err = rows.Scan(&item.loc, &item.name, &item.qty, &item.unit, &total); err != nil {
			return "", err
		}
		items = append(items, item)
	}
	if err = rows.Err(); err != nil {
		return "", err
	}
	return formatStockSummary(s, items, total), nil
}

type stockLine struct {
	loc, qty, limit     int
	name, unit, product string
}

func formatStockSummary(s telegramLink, items []stockLine, total int) string {
	var lines strings.Builder
	lines.WriteString("📦 สรุปสต็อกสินค้า")
	last, shown := 0, 0
	for _, item := range items {
		loc, qty, name, unit := item.loc, item.qty, item.name, item.unit
		line := ""
		if loc != last {
			warehouse := s.PrimaryName
			if loc == 2 {
				warehouse = s.SecondaryName
			}
			line = "\n\n" + warehouse
			last = loc
		}
		if qty == 0 {
			line += "\n🔴 " + name + " · หมด"
		} else {
			line += fmt.Sprintf("\n🟠 %s · เหลือ %d %s", name, qty, unit)
		}
		if utf8.RuneCountInString(lines.String())+utf8.RuneCountInString(line) > 3800 {
			break
		}
		lines.WriteString(line)
		shown++
	}
	if total == 0 {
		return "📦 สรุปสต็อกสินค้า\nไม่มีสินค้าใกล้หมดหรือหมดในคลังที่เลือก"
	}
	if shown < total {
		fmt.Fprintf(&lines, "\n… อีก %d รายการ ดูได้ในหน้าสต็อก POS", total-shown)
	}
	fmt.Fprintf(&lines, "\n\nรวม %d รายการ", total)
	return lines.String()
}

func telegramCaptionFits(text string) bool { return utf8.RuneCountInString(text) <= 1024 }

// Keep the keyboard on the same message as the photo, including text fallback.
// Only fall back on explicit rejection to avoid duplicates after a timeout.
func sendTelegramNotification(ctx context.Context, token, chat, text, markup, filename string, photo []byte) error {
	if len(photo) > 0 && telegramCaptionFits(text) {
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		_ = form.WriteField("chat_id", chat)
		_ = form.WriteField("caption", text)
		if markup != "" {
			_ = form.WriteField("reply_markup", markup)
		}
		part, err := form.CreateFormFile("photo", filename)
		if err != nil {
			return err
		}
		if _, err = part.Write(photo); err != nil {
			return err
		}
		if err = form.Close(); err != nil {
			return err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(telegramAPIBaseURL, "/")+"/bot"+token+"/sendPhoto", &body)
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", form.FormDataContentType())
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			return err
		}
		res.Body.Close()
		if res.StatusCode < 300 {
			return nil
		}
		if res.StatusCode != 400 && res.StatusCode != 413 {
			return errors.New("sendPhoto failed")
		}
	}
	values := url.Values{"chat_id": {chat}, "text": {text}}
	if markup != "" {
		values.Set("reply_markup", markup)
	}
	return telegramBotForm(ctx, token, "sendMessage", values)
}
