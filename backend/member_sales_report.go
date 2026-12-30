package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

type memberSalesAmount struct {
	Quantity           string `json:"quantity"`
	AmountSatang       int64  `json:"amountSatang"`
	QuantityIncomplete bool   `json:"quantityIncomplete,omitempty"`
}

func (a *memberSalesAmount) add(quantity string, amount int64, sign int64) {
	current, valid := new(big.Rat).SetString(a.Quantity)
	if !valid {
		current = new(big.Rat)
	}
	if value, ok := new(big.Rat).SetString(quantity); ok {
		current.Add(current, value.Mul(value, big.NewRat(sign, 1)))
	} else if amount != 0 {
		a.QuantityIncomplete = true
	}
	a.Quantity = current.RatString()
	a.AmountSatang += amount * sign
}

type memberSalesRow struct {
	MemberID        string            `json:"memberId"`
	Name            string            `json:"name"`
	Products        memberSalesAmount `json:"products"`
	ProductsRegular memberSalesAmount `json:"productsRegular"`
	ProductsSplit   memberSalesAmount `json:"productsSplit"`
	Shuttles        memberSalesAmount `json:"shuttles"`
	ShuttlesRegular memberSalesAmount `json:"shuttlesRegular"`
	ShuttlesSplit   memberSalesAmount `json:"shuttlesSplit"`
	ShuttlesUnknown memberSalesAmount `json:"shuttlesUnknown"`
	Entry           memberSalesAmount `json:"entry"`
	Booking         memberSalesAmount `json:"booking"`
	TotalSatang     int64             `json:"totalSatang"`
}

type memberSalesFilter struct {
	Start, End time.Time
	Categories []string
	Ascending  bool
	Limit      int
}

var memberSalesLocation = time.FixedZone("Asia/Bangkok", 7*60*60)

func parseMemberSalesFilter(r *http.Request) (memberSalesFilter, error) {
	q := r.URL.Query()
	f := memberSalesFilter{}
	var err error
	f.Start, err = time.ParseInLocation(time.DateOnly, q.Get("start"), memberSalesLocation)
	if err != nil {
		return f, fmt.Errorf("กรุณาระบุวันที่เริ่มต้น")
	}
	end, err := time.ParseInLocation(time.DateOnly, q.Get("end"), memberSalesLocation)
	if err != nil || end.Before(f.Start) {
		return f, fmt.Errorf("วันที่สิ้นสุดไม่ถูกต้อง")
	}
	f.End = end.AddDate(0, 0, 1)
	selected := map[string]bool{}
	for _, category := range strings.Split(q.Get("categories"), ",") {
		if category != "products" && category != "productsRegular" && category != "productsSplit" && category != "shuttles" && category != "shuttlesRegular" && category != "shuttlesSplit" && category != "shuttlesUnknown" && category != "entry" && category != "booking" {
			return f, fmt.Errorf("กรุณาเลือกหมวดรายงาน")
		}
		if !selected[category] {
			f.Categories = append(f.Categories, category)
			selected[category] = true
		}
	}
	if order := q.Get("order"); order != "" && order != "asc" && order != "desc" {
		return f, fmt.Errorf("ลำดับไม่ถูกต้อง")
	}
	f.Ascending = q.Get("order") == "asc"
	if limit := q.Get("limit"); limit != "" && limit != "all" {
		f.Limit, err = strconv.Atoi(limit)
		if err != nil || f.Limit < 1 || f.Limit > 10000 {
			return f, fmt.Errorf("จำนวนสมาชิกไม่ถูกต้อง")
		}
	}
	return f, nil
}

func (f memberSalesFilter) contains(at time.Time) bool {
	return !at.Before(f.Start) && at.Before(f.End)
}

func (f memberSalesFilter) includes(category string) bool {
	for _, selected := range f.Categories {
		if category == selected {
			return true
		}
	}
	return false
}

func (f memberSalesFilter) includesAny(categories ...string) bool {
	for _, category := range categories {
		if f.includes(category) {
			return true
		}
	}
	return false
}

type memberSalesShuttleBreakdown struct {
	memberSalesAmount
	Regular *memberSalesAmount `json:"regular,omitempty"`
	Split   *memberSalesAmount `json:"split,omitempty"`
	Unknown *memberSalesAmount `json:"unknown,omitempty"`
}

func newMemberSalesShuttleBreakdown() memberSalesShuttleBreakdown {
	return memberSalesShuttleBreakdown{memberSalesAmount: memberSalesAmount{Quantity: "0"}, Regular: &memberSalesAmount{Quantity: "0"}, Split: &memberSalesAmount{Quantity: "0"}, Unknown: &memberSalesAmount{Quantity: "0"}}
}

func (b *memberSalesShuttleBreakdown) addShare(quantity string, amount int64, split bool) {
	b.memberSalesAmount.add(quantity, amount, 1)
	if split {
		b.Split.add(quantity, amount, 1)
	} else {
		b.Regular.add(quantity, amount, 1)
	}
}

func memberSalesUnknownShuttle(amount memberSalesAmount) memberSalesShuttleBreakdown {
	if amount.Quantity == "" && amount.AmountSatang != 0 {
		amount.QuantityIncomplete = true
	}
	b := newMemberSalesShuttleBreakdown()
	b.memberSalesAmount = amount
	*b.Unknown = amount
	return b
}

func memberSalesShuttleDelta(current, previous memberSalesShuttleBreakdown) memberSalesShuttleBreakdown {
	delta := newMemberSalesShuttleBreakdown()
	delta.memberSalesAmount = current.memberSalesAmount
	delta.memberSalesAmount.add(previous.Quantity, previous.AmountSatang, -1)
	if current.QuantityIncomplete || previous.QuantityIncomplete {
		delta.QuantityIncomplete = true
	}
	if previous.Regular == nil {
		previous = newMemberSalesShuttleBreakdown()
	}
	for _, pair := range []struct{ out, now, before *memberSalesAmount }{{delta.Regular, current.Regular, previous.Regular}, {delta.Split, current.Split, previous.Split}, {delta.Unknown, current.Unknown, previous.Unknown}} {
		if pair.now == nil || pair.before == nil {
			return memberSalesUnknownShuttle(delta.memberSalesAmount)
		}
		*pair.out = *pair.now
		pair.out.add(pair.before.Quantity, pair.before.AmountSatang, -1)
		pair.out.QuantityIncomplete = pair.out.QuantityIncomplete || pair.before.QuantityIncomplete
		if pair.out.AmountSatang < 0 {
			return memberSalesUnknownShuttle(delta.memberSalesAmount)
		}
	}
	return delta
}

func memberSalesShuttleSnapshot(state SessionState, playerID int) memberSalesShuttleBreakdown {
	result := newMemberSalesShuttleBreakdown()
	if isLiveShare(state) {
		for _, hour := range normalizedHourSet(state.LiveShare.PlayerHours[strconv.Itoa(playerID)]) {
			count := liveSharePlayerCountForHour(state, hour)
			if count == 0 {
				continue
			}
			quantity := state.LiveShare.ShuttleHours[strconv.Itoa(hour)]
			if quantity <= 0 {
				continue
			}
			amount := int64(quantity) * int64(state.Settings.ShuttleFee) * 100
			// Distribute indivisible satang in player ID order.
			position := 0
			for _, other := range state.Players {
				if !other.Active || other.ID >= playerID {
					continue
				}
				for _, playedHour := range normalizedHourSet(state.LiveShare.PlayerHours[strconv.Itoa(other.ID)]) {
					if playedHour == hour {
						position++
						break
					}
				}
			}
			share := amount / int64(count)
			if int64(position) < amount%int64(count) {
				share++
			}
			result.addShare(big.NewRat(int64(quantity), int64(count)).RatString(), share, count > 1)
		}
		return result
	}
	for _, matches := range [][]Match{state.Live, state.History} {
		for _, match := range matches {
			if isCancelledMatch(match) && match.ShuttleReturned {
				continue
			}
			players := matchPlayers(match)
			found := false
			for _, id := range players {
				if id == playerID {
					found = true
					break
				}
			}
			if !found {
				continue
			}
			divisor := 1
			if match.ShuttlePricingMode == shuttlePricingSplit {
				divisor = len(players)
			}
			quantity := match.Shuttles
			if items := normalizedShuttleSeqItems(match, state); len(items) > 0 {
				quantity = len(items)
			}
			result.addShare(big.NewRat(int64(quantity), int64(divisor)).RatString(), playerMatchShuttleCostSatang(state, match, playerID), divisor > 1)
		}
	}
	return result
}

type memberSalesPayment struct {
	MemberID, Name, Kind, SourceID string
	Amount                         int64
	PaidAt                         time.Time
	VoidedAt                       sql.NullTime
	Snapshot                       []byte
	SessionID                      string
	PlayerID                       int
	Refund                         bool
}

type memberSalesPOSItem struct {
	ProductID       string `json:"productId"`
	Quantity        int64  `json:"quantity"`
	AmountSatang    int64  `json:"amountSatang"`
	LineTotalSatang int64  `json:"lineTotalSatang"`
	UnitPriceSatang int64  `json:"unitPriceSatang"`
	Shuttle         *bool  `json:"isShuttle,omitempty"`
}

func memberSalesPOSComponents(raw []byte, amount int64, shuttleProducts map[string]bool) (products, shuttles memberSalesAmount, split, ok bool) {
	var snapshot struct {
		SplitCount        int64                `json:"splitCount"`
		Items             []memberSalesPOSItem `json:"items"`
		ShuttleProductIDs map[string]bool      `json:"shuttleProductIds"`
	}
	if json.Unmarshal(raw, &snapshot) != nil || len(snapshot.Items) == 0 {
		return products, shuttles, false, false
	}
	count := max(1, snapshot.SplitCount)
	var productWeight, shuttleWeight int64
	for _, item := range snapshot.Items {
		if item.Quantity < 0 {
			return products, shuttles, false, false
		}
		weight := item.AmountSatang
		if weight == 0 {
			weight = item.LineTotalSatang
		}
		if weight == 0 {
			weight = item.UnitPriceSatang * item.Quantity
		}
		isShuttle := shuttleProducts[item.ProductID]
		if snapshot.ShuttleProductIDs != nil {
			isShuttle = snapshot.ShuttleProductIDs[item.ProductID]
		}
		if item.Shuttle != nil {
			isShuttle = *item.Shuttle
		}
		quantity := big.NewRat(item.Quantity, count).RatString()
		if isShuttle {
			shuttles.add(quantity, 0, 1)
			shuttleWeight += weight
		} else {
			products.add(quantity, 0, 1)
			productWeight += weight
		}
	}
	weight := productWeight + shuttleWeight
	if weight <= 0 && amount > 0 {
		return products, shuttles, false, false
	}
	if weight > 0 {
		// The allocation already includes discounts and tax. Assign every satang once.
		shuttles.AmountSatang = new(big.Int).Quo(new(big.Int).Mul(big.NewInt(amount), big.NewInt(shuttleWeight)), big.NewInt(weight)).Int64()
		products.AmountSatang = amount - shuttles.AmountSatang
	}
	return products, shuttles, count > 1, true
}

const memberSalesShuttleProductsQuery = `select product_id from match_shuttle_stock_usage where admin_id=$1 union select brand->>'posProductId' from session_settings ss join sessions s on s.id=ss.session_id cross join lateral jsonb_array_elements(case when jsonb_typeof(ss.shuttle_brands)='array' then ss.shuttle_brands else '[]'::jsonb end) brand where s.admin_id=$1 and coalesce(brand->>'posProductId','')<>'' union select brand->>'posProductId' from admin_default_settings ads cross join lateral jsonb_array_elements(case when jsonb_typeof(ads.settings->'shuttleBrands')='array' then ads.settings->'shuttleBrands' else '[]'::jsonb end) brand where ads.admin_id=$1 and coalesce(brand->>'posProductId','')<>''`

func (a *app) memberSalesShuttleProducts(ctx context.Context, adminID string) (map[string]bool, error) {
	rows, err := a.db.QueryContext(ctx, memberSalesShuttleProductsQuery, adminID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := map[string]bool{}
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			return nil, err
		}
		result[id] = true
	}
	return result, rows.Err()
}

func (a *app) loadMemberSalesPayments(ctx context.Context, adminID string, f memberSalesFilter) ([]memberSalesPayment, error) {
	rows, err := a.db.QueryContext(ctx, `
		select m.id,m.name,al.source_type,al.source_id,al.amount_satang,p.created_at,p.voided_at,al.snapshot,'',0,false
		from billing_payments p join billing_payment_allocations al on al.payment_id=p.id
		join billing_accounts ba on ba.id=p.billing_account_id and ba.admin_id=p.admin_id
		join members m on m.id=ba.member_id and m.admin_id=p.admin_id
		where p.admin_id=$1 and p.created_at<$3 and (al.source_type='match' or p.created_at >= $2 or p.voided_at >= $2)
		union all
		select m.id,m.name,'match',e.session_id||':'||e.player_id,e.amount_satang,e.created_at,null,e.sales_snapshot,e.session_id,e.player_id,not e.paid
		from player_payment_events e join sessions s on s.id=e.session_id join members m on m.id=e.member_id and m.admin_id=s.admin_id
		where s.admin_id=$1 and e.billing_payment_id is null and e.created_at<$3
		union all
		select m.id,m.name,'pos',sale.id,sale.total_satang,coalesce(p.created_at,sale.updated_at),p.voided_at,'{}'::jsonb,'',0,false
		from pos_sales sale join billing_accounts ba on ba.id=sale.billing_account_id and ba.admin_id=sale.admin_id join members m on m.id=ba.member_id and m.admin_id=sale.admin_id
		left join billing_payments p on p.id=sale.payment_id and p.admin_id=sale.admin_id
		where sale.admin_id=$1 and sale.split_mode='none' and (sale.status='paid' or p.voided_at is not null) and coalesce(p.created_at,sale.updated_at)<$3 and (coalesce(p.created_at,sale.updated_at)>=$2 or p.voided_at >=$2)
		and not exists(select 1 from billing_payment_allocations al join billing_payments bp on bp.id=al.payment_id and bp.admin_id=$1 where al.source_type='pos' and al.source_id=sale.id)
		union all
		select m.id,m.name,'pos','split:'||sp.id,sp.share_satang,coalesce(p.created_at,sp.updated_at),p.voided_at,'{}'::jsonb,'',0,false
		from pos_sale_splits sp join pos_sales sale on sale.id=sp.sale_id and sale.admin_id=$1 join billing_accounts ba on ba.id=sp.billing_account_id and ba.admin_id=sale.admin_id join members m on m.id=ba.member_id and m.admin_id=sale.admin_id
		left join billing_payments p on p.id=sp.payment_id and p.admin_id=sale.admin_id
		where (sp.status='paid' or p.voided_at is not null) and coalesce(p.created_at,sp.updated_at)<$3 and (coalesce(p.created_at,sp.updated_at)>=$2 or p.voided_at >=$2)
		and not exists(select 1 from billing_payment_allocations al join billing_payments bp on bp.id=al.payment_id and bp.admin_id=$1 where al.source_type='pos' and al.source_id='split:'||sp.id)
		order by 6,4`, adminID, f.Start, f.End)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []memberSalesPayment{}
	for rows.Next() {
		var p memberSalesPayment
		if err = rows.Scan(&p.MemberID, &p.Name, &p.Kind, &p.SourceID, &p.Amount, &p.PaidAt, &p.VoidedAt, &p.Snapshot, &p.SessionID, &p.PlayerID, &p.Refund); err != nil {
			return nil, err
		}
		result = append(result, p)
	}
	return result, rows.Err()
}

func (a *app) memberSalesPOSFallback(ctx context.Context, adminID, sourceID string) []byte {
	if splitID, split := parseSplitPOSSourceID(sourceID); split {
		var saleID string
		var count, position int
		var amount int64
		if err := a.db.QueryRowContext(ctx, `select sale.id,sale.split_count,sp.position,sp.share_satang from pos_sale_splits sp join pos_sales sale on sale.id=sp.sale_id where sp.id=$1 and sale.admin_id=$2`, splitID, adminID).Scan(&saleID, &count, &position, &amount); err != nil {
			return nil
		}
		return splitPOSBillingSnapshot(a.posSaleBillingSnapshot(ctx, adminID, saleID), splitID, position, count, 0, amount)
	}
	return a.posSaleBillingSnapshot(ctx, adminID, sourceID)
}

func (a *app) matchReportComponent(ctx context.Context, p memberSalesPayment, cached map[string]SessionState) (memberSalesShuttleBreakdown, bool) {
	var snapshot struct {
		Shuttle   *memberSalesShuttleBreakdown `json:"shuttleReport"`
		SessionID string                       `json:"sessionId"`
		PlayerID  int                          `json:"playerId"`
		Items     []PlayerPaymentItem          `json:"items"`
	}
	_ = json.Unmarshal(p.Snapshot, &snapshot)
	if snapshot.Shuttle != nil && snapshot.Shuttle.Regular != nil && snapshot.Shuttle.Split != nil && snapshot.Shuttle.Unknown != nil {
		return *snapshot.Shuttle, true
	}
	// Older Match receipts with individual shuttle lines recorded full-price
	// quantities. The combined shuttle-split line can contain mixed pricing.
	regularReceipt := newMemberSalesShuttleBreakdown()
	hasRegularLine, hasSplitLine := false, false
	for _, item := range snapshot.Items {
		if item.Key == "shuttle-split" {
			hasSplitLine = true
			continue
		}
		if strings.HasPrefix(item.Key, "shuttle-") {
			hasRegularLine = true
			regularReceipt.addShare(strconv.Itoa(item.Quantity), item.AmountSatang, false)
		}
	}
	if hasRegularLine && !hasSplitLine && (snapshot.Shuttle == nil || snapshot.Shuttle.AmountSatang == regularReceipt.AmountSatang && snapshot.Shuttle.Quantity == regularReceipt.Quantity) {
		return regularReceipt, true
	}
	unknown := func() (memberSalesShuttleBreakdown, bool) {
		if snapshot.Shuttle != nil {
			return memberSalesUnknownShuttle(snapshot.Shuttle.memberSalesAmount), false
		}
		return newMemberSalesShuttleBreakdown(), false
	}
	if p.SessionID == "" {
		p.SessionID = snapshot.SessionID
		p.PlayerID = snapshot.PlayerID
	}
	if p.SessionID == "" {
		if separator := strings.LastIndex(p.SourceID, ":"); separator > 0 {
			p.SessionID = p.SourceID[:separator]
			p.PlayerID, _ = strconv.Atoi(p.SourceID[separator+1:])
		}
	}
	if p.SessionID == "" || p.PlayerID == 0 {
		return unknown()
	}
	state, exists := cached[p.SessionID]
	if !exists {
		var err error
		state, err = a.loadStateWithPaymentTotals(ctx, p.SessionID, false)
		if err != nil {
			return unknown()
		}
		cached[p.SessionID] = state
	}
	component := memberSalesShuttleSnapshot(state, p.PlayerID)
	if snapshot.Shuttle != nil {
		if snapshot.Shuttle.AmountSatang == component.AmountSatang && snapshot.Shuttle.Quantity == component.Quantity {
			return component, true
		}
		return unknown()
	}
	var recordedShuttle int64
	if len(snapshot.Items) > 0 && !isLiveShare(state) {
		for _, item := range snapshot.Items {
			if strings.HasPrefix(item.Key, "shuttle-") {
				recordedShuttle += item.AmountSatang
			}
		}
		if recordedShuttle != component.AmountSatang {
			return memberSalesUnknownShuttle(memberSalesAmount{AmountSatang: recordedShuttle, QuantityIncomplete: true}), false
		}
		return component, true
	}
	for _, player := range state.Players {
		if player.ID == p.PlayerID {
			summary := playerPaymentSummary(state, player)
			if summary.FullTotalSatang == p.Amount {
				return component, true
			}
			break
		}
	}
	return unknown()
}

func bookingMemberSalesDate(detected string, confirmed sql.NullTime) (time.Time, bool) {
	if t, err := time.Parse(time.RFC3339, strings.TrimSpace(detected)); err == nil {
		return t, true
	}
	for _, layout := range []string{"2006-01-02 15:04:05", "2006-01-02 15:04", "20060102 150405", "20060102", "2006-01-02", "2006/01/02"} {
		if t, err := time.ParseInLocation(layout, strings.ReplaceAll(strings.TrimSpace(detected), "T", " "), memberSalesLocation); err == nil {
			return t, true
		}
	}
	return confirmed.Time, confirmed.Valid
}

func (a *app) addMemberBookingSales(ctx context.Context, adminID string, f memberSalesFilter, add func(string, string, string, memberSalesAmount, int64)) (bool, error) {
	rows, err := a.db.QueryContext(ctx, `
		select m.id,m.name,p.amount_thb::bigint*100,case when p.verification_status='passed' then p.detected_paid_at else '' end,coalesce(logs.paid_at,p.reviewed_at,case when p.verification_status='passed' then p.checked_at end,case when b.decision_source='auto_slip' then b.decision_at end)
		from booking_payments p join bookings b on b.id=p.booking_id and b.admin_id=$1 join members m on m.id=p.member_id and m.admin_id=$1
		left join lateral (select min(l.created_at) paid_at from activity_logs l where l.target_type='booking_batch' and l.target_id=coalesce(nullif(b.booking_batch_id,''),b.id) and l.action in ('paid_booking_batch','approve_booking_batch') and l.details::jsonb->>'adminId'=$1) logs on true
		where p.admin_id=$1 and p.status in ('approved','manual_paid') and b.status='confirmed' and b.payment_status='paid'
		and not exists(select 1 from bookings other where other.admin_id=$1 and coalesce(nullif(other.booking_batch_id,''),other.id)=coalesce(nullif(b.booking_batch_id,''),b.id) and (other.status<>'confirmed' or other.payment_status<>'paid'))
		union all
		select m.id,m.name,sum(b.total_price_thb)::bigint*100,'',min(logs.paid_at)
		from bookings b join members m on m.id=b.member_id and m.admin_id=b.admin_id
		left join lateral (select min(l.created_at) paid_at from activity_logs l where l.target_type='booking_batch' and l.target_id=coalesce(nullif(b.booking_batch_id,''),b.id) and l.action='paid_booking_batch' and l.details::jsonb->>'adminId'=$1) logs on true
		where b.admin_id=$1 and b.status='confirmed' and b.payment_status='paid' and not exists(select 1 from bookings other where other.admin_id=$1 and coalesce(nullif(other.booking_batch_id,''),other.id)=coalesce(nullif(b.booking_batch_id,''),b.id) and (other.status<>'confirmed' or other.payment_status<>'paid')) and not exists(select 1 from booking_payments p join bookings pb on pb.id=p.booking_id and pb.admin_id=$1 where p.status in ('approved','manual_paid') and coalesce(nullif(pb.booking_batch_id,''),pb.id)=coalesce(nullif(b.booking_batch_id,''),b.id))
		group by m.id,m.name,coalesce(nullif(b.booking_batch_id,''),b.id)`, adminID)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	incomplete := false
	for rows.Next() {
		var id, name, detected string
		var amount int64
		var confirmed sql.NullTime
		if err = rows.Scan(&id, &name, &amount, &detected, &confirmed); err != nil {
			return false, err
		}
		at, ok := bookingMemberSalesDate(detected, confirmed)
		if !ok {
			incomplete = true
			continue
		}
		if f.contains(at) {
			add(id, name, "booking", memberSalesAmount{Quantity: "1", AmountSatang: amount}, 1)
		}
	}
	if err = rows.Err(); err != nil {
		return incomplete, err
	}
	rows.Close()
	refunds, err := a.db.QueryContext(ctx, `select m.id,m.name,r.amount_satang from member_booking_refunds r join members m on m.id=r.member_id and m.admin_id=r.admin_id where r.admin_id=$1 and r.refunded_at >=$2 and r.refunded_at<$3 and exists(select 1 from bookings b where b.admin_id=$1 and coalesce(nullif(b.booking_batch_id,''),b.id)=r.booking_group_id and b.status='confirmed' and b.payment_status='paid') and not exists(select 1 from bookings b where b.admin_id=$1 and coalesce(nullif(b.booking_batch_id,''),b.id)=r.booking_group_id and (b.status<>'confirmed' or b.payment_status<>'paid'))`, adminID, f.Start, f.End)
	if err != nil {
		return incomplete, err
	}
	defer refunds.Close()
	for refunds.Next() {
		var id, name string
		var amount int64
		if err = refunds.Scan(&id, &name, &amount); err != nil {
			return incomplete, err
		}
		add(id, name, "booking", memberSalesAmount{Quantity: "0", AmountSatang: amount}, -1)
	}
	return incomplete, refunds.Err()
}

func (a *app) recordMemberBookingRefund(w http.ResponseWriter, r *http.Request, adminID, groupID string) {
	var body struct {
		RequestID    string `json:"requestId"`
		AmountSatang int64  `json:"amountSatang"`
		RefundedAt   string `json:"refundedAt"`
		Note         string `json:"note"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&body) != nil || body.AmountSatang <= 0 || strings.TrimSpace(body.RequestID) == "" || len(body.RequestID) > 100 || strings.TrimSpace(body.Note) == "" {
		writeJSON(w, 400, map[string]string{"error": "กรุณาระบุยอดเงินคืน วันเวลา และหมายเหตุ"})
		return
	}
	at, err := time.ParseInLocation("2006-01-02T15:04", body.RefundedAt, memberSalesLocation)
	if err != nil || at.After(time.Now().Add(time.Minute)) {
		writeJSON(w, 400, map[string]string{"error": "วันเวลาคืนเงินไม่ถูกต้อง"})
		return
	}
	ctx := r.Context()
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "ไม่สามารถบันทึกเงินคืนได้"})
		return
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `select pg_advisory_xact_lock(hashtext($1),hashtext($2))`, adminID, groupID); err != nil {
		writeJSON(w, 500, map[string]string{"error": "ไม่สามารถบันทึกเงินคืนได้"})
		return
	}
	id := adminID + ":" + body.RequestID
	var oldGroup string
	var oldAmount int64
	var oldAt time.Time
	if err = tx.QueryRowContext(ctx, `select booking_group_id,amount_satang,refunded_at from member_booking_refunds where id=$1 and admin_id=$2`, id, adminID).Scan(&oldGroup, &oldAmount, &oldAt); err == nil {
		if oldGroup == groupID && oldAmount == body.AmountSatang && oldAt.Equal(at) {
			writeJSON(w, 200, map[string]bool{"ok": true})
			return
		}
		writeJSON(w, 409, map[string]string{"error": "รายการคืนเงินซ้ำ"})
		return
	} else if err != sql.ErrNoRows {
		writeJSON(w, 500, map[string]string{"error": "ไม่สามารถตรวจสอบรายการคืนเงินได้"})
		return
	}
	var memberID string
	var received, refunded int64
	err = tx.QueryRowContext(ctx, `with selected as (select * from bookings where admin_id=$1 and coalesce(nullif(booking_batch_id,''),id)=$2 and payment_status='paid'), payments as (select p.member_id,p.amount_thb from booking_payments p join selected b on b.id=p.booking_id where p.admin_id=$1 and p.status in ('approved','manual_paid')) select coalesce((select min(member_id) from payments),(select min(member_id) from selected),''),coalesce((select sum(amount_thb)::bigint*100 from payments),(select sum(total_price_thb)::bigint*100 from selected),0),coalesce((select sum(amount_satang) from member_booking_refunds where admin_id=$1 and booking_group_id=$2),0)`, adminID, groupID).Scan(&memberID, &received, &refunded)
	if err != nil || memberID == "" || body.AmountSatang > received-refunded {
		writeJSON(w, 400, map[string]string{"error": "ไม่พบยอดชำระของสมาชิก หรือยอดคืนเกินยอดที่ชำระแล้ว"})
		return
	}
	if _, err = tx.ExecContext(ctx, `insert into member_booking_refunds(id,admin_id,booking_group_id,member_id,amount_satang,refunded_at,note) values($1,$2,$3,$4,$5,$6,$7)`, id, adminID, groupID, memberID, body.AmountSatang, at, strings.TrimSpace(body.Note)); err == nil {
		err = tx.Commit()
	}
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "ไม่สามารถบันทึกเงินคืนได้"})
		return
	}
	writeJSON(w, 201, map[string]bool{"ok": true})
}

func (a *app) writeMemberSalesReport(w http.ResponseWriter, r *http.Request, adminID string) {
	f, err := parseMemberSalesFilter(r)
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	ctx := r.Context()
	items := map[string]*memberSalesRow{}
	add := func(id, name, category string, component memberSalesAmount, sign int64) {
		group := category
		if strings.HasPrefix(category, "products") {
			group = "products"
		}
		if strings.HasPrefix(category, "shuttles") {
			group = "shuttles"
		}
		if !f.includesAny(category, group) {
			return
		}
		if component.AmountSatang == 0 && (component.Quantity == "" || component.Quantity == "0") {
			return
		}
		row := items[id]
		if row == nil {
			row = &memberSalesRow{MemberID: id, Name: name, Products: memberSalesAmount{Quantity: "0"}, ProductsRegular: memberSalesAmount{Quantity: "0"}, ProductsSplit: memberSalesAmount{Quantity: "0"}, Shuttles: memberSalesAmount{Quantity: "0"}, ShuttlesRegular: memberSalesAmount{Quantity: "0"}, ShuttlesSplit: memberSalesAmount{Quantity: "0"}, ShuttlesUnknown: memberSalesAmount{Quantity: "0"}, Booking: memberSalesAmount{Quantity: "0"}}
			items[id] = row
		}
		accumulate := func(target *memberSalesAmount) {
			target.add(component.Quantity, component.AmountSatang, sign)
			target.QuantityIncomplete = target.QuantityIncomplete || component.QuantityIncomplete
		}
		switch group {
		case "products":
			accumulate(&row.Products)
		case "shuttles":
			accumulate(&row.Shuttles)
		case "entry":
			accumulate(&row.Entry)
		case "booking":
			accumulate(&row.Booking)
		}
		switch category {
		case "productsRegular":
			accumulate(&row.ProductsRegular)
		case "productsSplit":
			accumulate(&row.ProductsSplit)
		case "shuttlesRegular":
			accumulate(&row.ShuttlesRegular)
		case "shuttlesSplit":
			accumulate(&row.ShuttlesSplit)
		case "shuttlesUnknown":
			accumulate(&row.ShuttlesUnknown)
		}
	}
	incomplete := false
	includeShuttles := f.includesAny("shuttles", "shuttlesRegular", "shuttlesSplit", "shuttlesUnknown")
	if f.includesAny("products", "productsRegular", "productsSplit") || includeShuttles || f.includes("entry") {
		var payments []memberSalesPayment
		var shuttles map[string]bool
		payments, err = a.loadMemberSalesPayments(ctx, adminID, f)
		if err == nil && (includeShuttles || f.includesAny("products", "productsRegular", "productsSplit")) {
			shuttles, err = a.memberSalesShuttleProducts(ctx, adminID)
		}
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": "ไม่สามารถโหลดรายงานยอดขายได้"})
			return
		}
		states := map[string]SessionState{}
		settled := map[string]memberSalesShuttleBreakdown{}
		addShuttleBreakdown := func(p memberSalesPayment, b memberSalesShuttleBreakdown, sign int64) {
			if b.Regular != nil {
				add(p.MemberID, p.Name, "shuttlesRegular", *b.Regular, sign)
			}
			if b.Split != nil {
				add(p.MemberID, p.Name, "shuttlesSplit", *b.Split, sign)
			}
			if b.Unknown != nil {
				add(p.MemberID, p.Name, "shuttlesUnknown", *b.Unknown, sign)
			}
		}
		for _, p := range payments {
			if p.Kind == "pos" {
				if !includeShuttles && !f.includesAny("products", "productsRegular", "productsSplit") {
					continue
				}
				products, shuttle, split, ok := memberSalesPOSComponents(p.Snapshot, p.Amount, shuttles)
				if !ok {
					products, shuttle, split, ok = memberSalesPOSComponents(a.memberSalesPOSFallback(ctx, adminID, p.SourceID), p.Amount, shuttles)
				}
				if !ok {
					incomplete = true
					continue
				}
				productCategory, shuttleCategory := "productsRegular", "shuttlesRegular"
				if split {
					productCategory, shuttleCategory = "productsSplit", "shuttlesSplit"
				}
				if f.contains(p.PaidAt) {
					add(p.MemberID, p.Name, productCategory, products, 1)
					add(p.MemberID, p.Name, shuttleCategory, shuttle, 1)
				}
				if p.VoidedAt.Valid && f.contains(p.VoidedAt.Time) {
					add(p.MemberID, p.Name, productCategory, products, -1)
					add(p.MemberID, p.Name, shuttleCategory, shuttle, -1)
				}
				continue
			}
			if f.includes("entry") && p.Kind == "match" {
				entry, ok := memberEntryComponent(p)
				if f.contains(p.PaidAt) {
					if !ok {
						incomplete = true
					}
					sign := int64(1)
					if p.Refund {
						sign = -1
					}
					add(p.MemberID, p.Name, "entry", entry, sign)
				}
				if p.VoidedAt.Valid && f.contains(p.VoidedAt.Time) {
					add(p.MemberID, p.Name, "entry", entry, -1)
					if !ok {
						incomplete = true
					}
				}
			}
			if !includeShuttles {
				continue
			}
			key := p.MemberID + ":" + p.SourceID
			previous := settled[key]
			if p.Refund {
				if previous.AmountSatang > 0 && f.contains(p.PaidAt) {
					addShuttleBreakdown(p, previous, -1)
				}
				delete(settled, key)
				continue
			}
			component, ok := a.matchReportComponent(ctx, p, states)
			if !ok {
				incomplete = true
				if component.Quantity == "" {
					component.QuantityIncomplete = true
				}
			}
			delta := memberSalesShuttleDelta(component, previous)
			if delta.AmountSatang > p.Amount || delta.AmountSatang < 0 {
				incomplete = true
				continue
			}
			settled[key] = component
			if f.contains(p.PaidAt) {
				addShuttleBreakdown(p, delta, 1)
			}
			if p.VoidedAt.Valid && f.contains(p.VoidedAt.Time) {
				addShuttleBreakdown(p, delta, -1)
			}
		}
	}
	if f.includes("booking") {
		var missing bool
		missing, err = a.addMemberBookingSales(ctx, adminID, f, add)
		incomplete = incomplete || missing
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": "ไม่สามารถโหลดรายงานค่าจองสนามได้"})
			return
		}
	}
	result := []memberSalesRow{}
	for _, row := range items {
		row.TotalSatang = row.Entry.AmountSatang + row.Products.AmountSatang + row.Shuttles.AmountSatang + row.Booking.AmountSatang
		if row.TotalSatang > 0 {
			result = append(result, *row)
		}
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].TotalSatang == result[j].TotalSatang {
			return result[i].MemberID < result[j].MemberID
		}
		if f.Ascending {
			return result[i].TotalSatang < result[j].TotalSatang
		}
		return result[i].TotalSatang > result[j].TotalSatang
	})
	total := len(result)
	if f.Limit > 0 && len(result) > f.Limit {
		result = result[:f.Limit]
	}
	writeJSON(w, 200, map[string]any{"items": result, "total": total, "categories": f.Categories, "incomplete": incomplete})
}

// Use the receipt at settlement. A later top-up carries the original entry
// line as well as a credit for already settled items.
func memberEntryComponent(p memberSalesPayment) (memberSalesAmount, bool) {
	var snap struct {
		Items []PlayerPaymentItem `json:"items"`
	}
	if json.Unmarshal(p.Snapshot, &snap) != nil || len(snap.Items) == 0 {
		return memberSalesAmount{}, false
	}
	var entry, credit, net int64
	for _, it := range snap.Items {
		net += it.AmountSatang
		switch it.Key {
		case "entry":
			entry += it.AmountSatang
		case "settled-credit":
			credit -= it.AmountSatang
		}
	}
	// Match's own payment event stores the post-payment summary, so the
	// credit includes this payment. POS snapshots are taken before settlement.
	if p.SessionID != "" && !p.Refund && net == 0 && credit > 0 {
		credit = max(0, credit-p.Amount)
		net = p.Amount
	}
	if entry <= credit {
		return memberSalesAmount{}, true
	}
	if net <= 0 || p.Amount <= 0 || entry-credit > net {
		return memberSalesAmount{}, false
	}
	v := entry - credit
	if net > p.Amount {
		v = (v*p.Amount + net/2) / net
	}
	return memberSalesAmount{Quantity: "1", AmountSatang: v}, true
}
