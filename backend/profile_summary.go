package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

// Use the same snapshot and VIP override as the member dashboard. Never return the venue's scoring rules.
func (a *app) profileRank(ctx context.Context, admin, member string) any {
	var tiers []byte
	var points float64
	var frame, tier string
	err := a.db.QueryRowContext(ctx, `select rs.config->'tiers',coalesce(mr.points,0),`+displayRankSQL+`,`+scoreRankSQL+`
 from members mem join member_rank_settings rs on rs.admin_id=mem.admin_id
 left join member_ranks mr on mr.admin_id=mem.admin_id and mr.member_id=mem.id
 where mem.admin_id=$1 and mem.id=$2 and mem.deleted_at is null and rs.config->>'enabled'='true'`, admin, member).Scan(&tiers, &points, &frame, &tier)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	var thresholds []int
	if err != nil || json.Unmarshal(tiers, &thresholds) != nil || len(thresholds) != 4 {
		return map[string]bool{"unavailable": true}
	}
	return map[string]any{"points": points, "frame": frame, "tier": tier, "tiers": thresholds}
}

// One slip covers all rows in a batch, independently of history pagination.
func (a *app) profileHolds(ctx context.Context, admin, member string) ([]bookingRecord, error) {
	rows, err := a.db.QueryContext(ctx, `select b.id,coalesce(b.booking_batch_id,''),c.name,b.start_at,b.end_at,b.total_price_thb,b.hold_expires_at
from bookings b join booking_courts c on c.id=b.court_id and c.admin_id=b.admin_id
where b.admin_id=$1 and b.member_id=$2 and b.status='hold' and b.payment_status='unpaid' and b.hold_expires_at>now()
and not exists (select 1 from bookings x where x.admin_id=b.admin_id and x.booking_batch_id=nullif(b.booking_batch_id,'')
and (x.member_id is distinct from b.member_id or x.status<>'hold' or x.payment_status<>'unpaid' or x.hold_expires_at is null or x.hold_expires_at<=now()))
order by b.hold_expires_at,b.start_at,b.id`, admin, member)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []bookingRecord{}
	for rows.Next() {
		var b bookingRecord
		var start, end, expires time.Time
		if err = rows.Scan(&b.ID, &b.BatchID, &b.CourtName, &start, &end, &b.TotalPrice, &expires); err != nil {
			return nil, err
		}
		b.StartAt = start.Format(time.RFC3339)
		b.EndAt = end.Format(time.RFC3339)
		b.HoldExpiresAt = expires.Format(time.RFC3339)
		b.Status = "hold"
		b.PaymentStatus = "unpaid"
		result = append(result, b)
	}
	return result, rows.Err()
}
