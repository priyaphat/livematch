package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

func changeBookingPriceMode(ctx context.Context, tx *sql.Tx, adminID string, same bool) error {
	var previous bool
	if err := tx.QueryRowContext(ctx, "select use_same_price from booking_settings where admin_id=$1 for update", adminID).Scan(&previous); err != nil {
		return err
	}
	if previous == same {
		return nil
	}
	if same {
		_, err := tx.ExecContext(ctx, "update booking_courts set separate_price_per_interval=price_per_interval where admin_id=$1 and deleted_at is null", adminID)
		return err
	}
	_, err := tx.ExecContext(ctx, "update booking_courts set price_per_interval=coalesce(separate_price_per_interval,price_per_interval),separate_price_per_interval=null where admin_id=$1 and deleted_at is null", adminID)
	return err
}

func bookingRangePrice(court bookingCourt, settings bookingSettingsRecord, start, end time.Time) (total, unit int) {
	total, unit, _ = bookingRangePriceSnapshot(court, settings, start, end)
	return
}

func bookingRangePriceSnapshot(court bookingCourt, settings bookingSettingsRecord, start, end time.Time) (total, unit int, snapshot string) {
	priceMap := map[string]int{}
	if !settings.UseSamePrice {
		_ = json.Unmarshal(court.SlotPrices, &priceMap)
	}
	unit = court.Price
	interval := time.Duration(settings.IntervalMinutes) * time.Minute
	if interval <= 0 {
		return 0, unit, "[]"
	}
	prices := []int{}
	for at := start; at.Before(end); at = at.Add(interval) {
		local := at.In(bangkokLocation)
		key := fmt.Sprintf("%d:%d", int(local.Weekday()), local.Hour()*60+local.Minute())
		price := court.Price
		if value, ok := priceMap[key]; ok {
			price = value
		}
		if at.Equal(start) {
			unit = price
		}
		total += price
		prices = append(prices, price)
	}
	encoded, _ := json.Marshal(prices)
	return total, unit, string(encoded)
}

func validBookingSlotPrice(key string, price int) bool {
	day, minute, ok := strings.Cut(key, ":")
	if !ok {
		return false
	}
	d, e1 := strconv.Atoi(day)
	m, e2 := strconv.Atoi(minute)
	return e1 == nil && e2 == nil && d >= 0 && d <= 6 && m >= 0 && m < 1440 && key == fmt.Sprintf("%d:%d", d, m) && price >= 0 && price <= 1000000
}

func (a *app) saveBookingPricing(w http.ResponseWriter, r *http.Request, user adminUser) {
	fail := func(status int, message string) { writeJSON(w, status, map[string]string{"error": message}) }
	var body struct {
		UseSamePrice bool                      `json:"useSamePrice"`
		Prices       map[string]map[string]int `json:"prices"`
		SharedPrice  *int                      `json:"sharedPrice"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&body) != nil {
		fail(400, "ข้อมูลราคาไม่ถูกต้อง")
		return
	}
	if body.SharedPrice != nil && (!body.UseSamePrice || *body.SharedPrice < 0 || *body.SharedPrice > 1000000) {
		fail(400, "ราคากลางต้องเป็นจำนวนเต็ม 0–1,000,000 บาท")
		return
	}
	for _, prices := range body.Prices {
		for key, price := range prices {
			if !validBookingSlotPrice(key, price) {
				fail(400, "วัน เวลา หรือราคาไม่ถูกต้อง")
				return
			}
		}
	}
	ctx := r.Context()
	if _, err := a.ensureBookingSettings(ctx, user.ID); err != nil {
		fail(500, "โหลดการตั้งค่าไม่สำเร็จ")
		return
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		fail(500, "บันทึกราคาไม่สำเร็จ")
		return
	}
	defer tx.Rollback()
	if err = changeBookingPriceMode(ctx, tx, user.ID, body.UseSamePrice); err != nil {
		fail(500, "บันทึกราคาไม่สำเร็จ")
		return
	}
	if _, err = tx.ExecContext(ctx, "update booking_settings set use_same_price=$2,updated_at=now() where admin_id=$1", user.ID, body.UseSamePrice); err != nil {
		fail(500, "บันทึกราคาไม่สำเร็จ")
		return
	}
	for id, prices := range body.Prices {
		if prices == nil {
			prices = map[string]int{}
		}
		encoded, _ := json.Marshal(prices)
		res, err := tx.ExecContext(ctx, "update booking_courts set slot_prices=$3,updated_at=now() where id=$1 and admin_id=$2 and deleted_at is null", id, user.ID, encoded)
		if err != nil {
			fail(500, "บันทึกราคาไม่สำเร็จ")
			return
		}
		if n, _ := res.RowsAffected(); n != 1 {
			fail(404, "ไม่พบสนาม")
			return
		}
	}
	if body.UseSamePrice {
		if _, err = tx.ExecContext(ctx, `update booking_courts set price_per_interval=coalesce($2,(select price_per_interval from booking_courts where admin_id=$1 and deleted_at is null order by sort_order,id limit 1)),updated_at=now() where admin_id=$1 and deleted_at is null`, user.ID, body.SharedPrice); err != nil {
			fail(500, "บันทึกราคารวมไม่สำเร็จ")
			return
		}
	}
	if err = a.insertActivityLogTx(ctx, tx, "admin", user.ID, "update_booking_pricing", "booking_settings", user.ID, map[string]any{"useSamePrice": body.UseSamePrice, "courts": len(body.Prices)}); err != nil || tx.Commit() != nil {
		fail(500, "บันทึกราคาไม่สำเร็จ")
		return
	}
	writeJSON(w, 200, map[string]string{"status": "ok"})
}
