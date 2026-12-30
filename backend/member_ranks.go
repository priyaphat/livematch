package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"sort"
	"strconv"
	"time"
)

type rankRule struct {
	On      bool    `json:"on"`
	Points  float64 `json:"points"`
	Limited bool    `json:"limited"`
	Limit   int     `json:"limit"`
}
type rankConfig struct {
	Enabled   bool     `json:"enabled"`
	Start     string   `json:"start"`
	Days      int      `json:"days"`
	Tiers     []int    `json:"tiers"`
	Visit     rankRule `json:"visit"`
	Booking   rankRule `json:"booking"`
	Game      rankRule `json:"game"`
	Pay       rankRule `json:"pay"`
	Sources   []string `json:"sources"`
	VisitMode string   `json:"visitMode"`
	PayMode   string   `json:"payMode"`
	Baht      int      `json:"baht"`
}

func (c rankConfig) valid() bool {
	_, err := time.Parse("2006-01-02", c.Start)
	if err != nil || len(c.Tiers) != 4 || c.Days < 0 || c.Days > 36500 || c.Pay.On && (c.Baht < 1 || c.Baht > 100000000) || c.Visit.On && len(c.Sources) == 0 {
		return false
	}
	for i, v := range c.Tiers {
		if v < 0 || v > 1000000000 || i > 0 && v <= c.Tiers[i-1] {
			return false
		}
	}
	for _, v := range c.Sources {
		if v != "pos" && v != "booking" && v != "game" {
			return false
		}
	}
	for _, r := range []rankRule{c.Visit, c.Booking, c.Game, c.Pay} {
		if r.On && (r.Points <= 0 || r.Points > 1000000 || r.Limited && (r.Limit <= 0 || r.Limit > 1000000)) {
			return false
		}
	}
	return (c.VisitMode == "once" || c.VisitMode == "source" || c.VisitMode == "each") && (c.PayMode == "day" || c.PayMode == "bill" || c.PayMode == "carry" || c.PayMode == "ratio")
}
func rankMonday(t time.Time) time.Time {
	t = t.In(memberSalesLocation)
	d := time.Date(t.Year(), t.Month(), t.Day(), 3, 0, 0, 0, t.Location()).AddDate(0, 0, -(int(t.Weekday())+6)%7)
	if d.After(t) {
		d = d.AddDate(0, 0, -7)
	}
	return d
}
func (a *app) rankSettings(w http.ResponseWriter, r *http.Request, admin string) {
	var raw []byte
	var at, manual, lastRun sql.NullTime
	ctx := r.Context()
	if r.Method == "PUT" {
		var c rankConfig
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&c) != nil || !c.valid() {
			writeJSON(w, 400, map[string]string{"error": "ตรวจสอบวันเริ่ม คะแนน เพดาน และเกณฑ์แรงค์เรียงจากน้อยไปมาก"})
			return
		}
		raw, _ = json.Marshal(c)
		_, err := a.db.ExecContext(ctx, `insert into member_rank_settings(admin_id,config,evaluated_at) values($1,$2,$3) on conflict(admin_id) do update set config=excluded.config`, admin, raw, rankMonday(time.Now()))
		if err != nil {
			http.Error(w, "บันทึกไม่สำเร็จ", 500)
			return
		}
		a.notifyRankDisplays(ctx, admin)
	} else if r.Method != "GET" {
		w.WriteHeader(405)
		return
	}
	err := a.db.QueryRowContext(ctx, "select config,evaluated_at,manual_at,coalesce(last_run_at,manual_at) from member_rank_settings where admin_id=$1", admin).Scan(&raw, &at, &manual, &lastRun)
	if err == sql.ErrNoRows {
		writeJSON(w, 200, map[string]any{})
		return
	}
	if err != nil {
		http.Error(w, "โหลดไม่สำเร็จ", 500)
		return
	}
	writeJSON(w, 200, map[string]any{"config": json.RawMessage(raw), "cycle": at.Time, "manualAt": manual.Time, "lastRun": lastRun.Time})
}

type rankDay struct {
	games, pos, visits int
	bookings           []float64
	bills              []int64
}

func (r rankRule) award(n float64) float64 {
	if !r.On {
		return 0
	}
	if r.Limited {
		n = min(n, float64(r.Limit))
	}
	return n * r.Points
}
func (c rankConfig) score(days map[string]*rankDay) (float64, string) {
	keys := make([]string, 0, len(days))
	for k := range days {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var score float64
	var carry int64
	for _, k := range keys {
		d := days[k]
		visits := 0
		for source, n := range map[string]int{"game": d.games, "booking": d.visits, "pos": d.pos} {
			for _, selected := range c.Sources {
				if source == selected {
					if c.VisitMode == "source" {
						n = min(1, n)
					}
					visits += n
					break
				}
			}
		}
		if c.VisitMode == "once" {
			visits = min(1, visits)
		}
		score += c.Visit.award(float64(visits)) + c.Game.award(float64(d.games))
		for i, f := range d.bookings {
			if c.Booking.Limited && i >= c.Booking.Limit {
				break
			}
			score += c.Booking.award(1) * f
		}
		if c.Pay.On {
			base := int64(c.Baht) * 100
			var sum, units int64
			for _, v := range d.bills {
				sum += v
				units += v / base
			}
			switch c.PayMode {
			case "day":
				units = sum / base
			case "carry":
				units = (sum + carry) / base
				carry = (sum + carry) % base
			case "ratio":
				score += c.Pay.award(float64(sum) / float64(base))
				continue
			}
			score += c.Pay.award(float64(units))
		}
	}
	score = math.Round(score*10000) / 10000
	var tier string
	for i, n := range c.Tiers {
		if score >= float64(n) {
			tier = []string{"bronze", "silver", "gold", "platinum"}[i]
		}
	}
	return score, tier
}

// Consolidate each booking batch before applying the daily cap and refunds.
const rankEvents = `with batches as (
 select b.admin_id,coalesce(nullif(b.booking_batch_id,''),b.id) batch,min(b.member_id) member_id,
 min(b.start_at) visit,sum(b.total_price_thb)::bigint*100 price,max(coalesce(b.decision_at,b.updated_at)) confirmed
 from bookings b where b.admin_id=$1 group by 1,2
 having bool_and(b.status='confirmed' and b.payment_status='paid')
), paid as (
 select coalesce(nullif(b.booking_batch_id,''),b.id) batch,sum(p.amount_thb)::bigint*100 amount,
 max(coalesce(p.reviewed_at,p.checked_at,p.created_at)) at,min(p.member_id) member_id
 from booking_payments p join bookings b on b.id=p.booking_id and b.admin_id=p.admin_id
 where p.admin_id=$1 and p.status in ('approved','manual_paid') group by 1
), refunds as (select booking_group_id,sum(amount_satang)::bigint amount from member_booking_refunds where admin_id=$1 and refunded_at<$3 group by 1)
 select coalesce(p.member_id,b.member_id,''),'booking',coalesce(p.at,b.confirmed),b.visit,coalesce(p.amount,b.price),coalesce(r.amount,0)
 from batches b left join paid p using(batch) left join refunds r on r.booking_group_id=b.batch
 union all
 select pl.member_id,'game',case when m.finished_on='' then s.created_at else m.finished_on::timestamptz end,null,0,0
 from matches m join sessions s on s.id=m.session_id join players pl on pl.session_id=s.id and pl.id in (m.a1,m.a2,m.b1,m.b2)
 where s.admin_id=$1 and pl.member_id is not null and m.phase='history' and m.status<>'cancelled' and s.session_type<>'liveShare' and (case when m.finished_on='' then s.created_at else m.finished_on::timestamptz end)>=$2
 union all
 select ba.member_id,case when exists(select from billing_payment_allocations al where al.payment_id=p.id and al.source_type='pos') then 'pos' else 'payment' end,p.created_at,null,coalesce(nullif(p.amount_satang,0),p.amount_thb::bigint*100),0
 from billing_payments p join billing_accounts ba on ba.id=p.billing_account_id and ba.admin_id=$1
 where p.admin_id=$1 and ba.member_id is not null and p.created_at>=$2 and p.created_at<$3 and (p.status='paid' or p.voided_at>=$3)
 union all
 select e.member_id,'payment',e.created_at,null,e.amount_satang,0 from player_payment_events e join sessions s on s.id=e.session_id
 where s.admin_id=$1 and e.member_id is not null and e.paid and e.billing_payment_id is null and e.created_at>=$2 and e.created_at<$3 and not exists(select from player_payment_events v where v.session_id=e.session_id and v.player_id=e.player_id and not v.paid and v.created_at>=e.created_at and v.created_at<$3)
 order by 3,1,5`

func (a *app) evaluateRanks(ctx context.Context, admin string, now time.Time) error {
	return a.runRankEvaluation(ctx, admin, rankMonday(now), false, nil)
}
func (a *app) runRankEvaluation(ctx context.Context, admin string, cutoff time.Time, manual bool, count *int) error {
	tx, err := a.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var raw []byte
	err = tx.QueryRowContext(ctx, "select config from member_rank_settings where admin_id=$1 and config->>'enabled'='true' and ($3 or evaluated_at is null or evaluated_at<$2) and (manual_at is null or manual_at<$2) for update skip locked", admin, cutoff, manual).Scan(&raw)
	if err != nil {
		return err
	}
	var c rankConfig
	if err = json.Unmarshal(raw, &c); err != nil {
		return err
	}
	if !c.valid() {
		return errors.New("invalid stored rank config")
	}
	start, err := time.ParseInLocation("2006-01-02", c.Start, memberSalesLocation)
	if err != nil {
		return err
	}
	if d := cutoff.AddDate(0, 0, -c.Days); c.Days > 0 && d.After(start) {
		start = d
	}
	rows, err := tx.QueryContext(ctx, rankEvents, admin, start, cutoff)
	if err != nil {
		return err
	}
	defer rows.Close()
	all := map[string]map[string]*rankDay{}
	day := func(id string, t time.Time) *rankDay {
		if all[id] == nil {
			all[id] = map[string]*rankDay{}
		}
		k := t.In(memberSalesLocation).Format("2006-01-02")
		if all[id][k] == nil {
			all[id][k] = &rankDay{}
		}
		return all[id][k]
	}
	for rows.Next() {
		var id, kind string
		var at time.Time
		var visit sql.NullTime
		var amount, refund int64
		if err = rows.Scan(&id, &kind, &at, &visit, &amount, &refund); err != nil {
			return err
		}
		if id == "" || !at.Before(cutoff) {
			continue
		}
		if visit.Valid && !visit.Time.Before(start) && visit.Time.Before(cutoff) && amount > refund {
			day(id, visit.Time).visits++
		}
		if at.Before(start) {
			continue
		}
		d := day(id, at)
		if kind == "game" {
			d.games++
			continue
		}
		if kind == "pos" {
			d.pos++
		}
		if kind == "booking" && amount > 0 {
			d.bookings = append(d.bookings, float64(max(0, amount-refund))/float64(amount))
		}
		d.bills = append(d.bills, max(0, amount-refund))
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "delete from member_ranks where admin_id=$1", admin); err != nil {
		return err
	}
	var ids, tiers []string
	var points []float64
	for id, days := range all {
		v, t := c.score(days)
		ids = append(ids, id)
		tiers = append(tiers, t)
		points = append(points, v)
	}
	if len(ids) > 0 {
		_, err = tx.ExecContext(ctx, `insert into member_ranks(admin_id,member_id,points,tier) select $1,m.id,x.points,x.tier from unnest($2::text[],$3::float8[],$4::text[]) x(id,points,tier) join members m on m.id=x.id and m.admin_id=$1 and m.deleted_at is null`, admin, ids, points, tiers)
		if err != nil {
			return err
		}
	}
	// A manual run also covers any overdue weekly cutoff, never the next one.
	if count != nil {
		if err = tx.QueryRowContext(ctx, "select count(*) from members where admin_id=$1 and deleted_at is null", admin).Scan(count); err != nil {
			return err
		}
	}
	if _, err = tx.ExecContext(ctx, "update member_rank_settings set evaluated_at=$2,last_run_at=$4,manual_at=case when $3 then $4 else manual_at end where admin_id=$1", admin, rankMonday(cutoff), manual, cutoff); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	a.notifyRankDisplays(ctx, admin)
	return nil
}

const scoreRankSQL = `coalesce(nullif(mr.tier,''),case when rs.config->'tiers'->>0='0' then 'bronze' else '' end)`
const displayRankSQL = `case when mem.rank_vip then 'vip' else ` + scoreRankSQL + ` end`

func (a *app) manualRankEvaluation(w http.ResponseWriter, r *http.Request, admin string) {
	at := time.Now()
	var count int
	err := a.runRankEvaluation(r.Context(), admin, at, true, &count)
	if errors.Is(err, sql.ErrNoRows) {
		writeJSON(w, 409, map[string]string{"error": "ตรวจสอบว่าเปิดใช้งานแรงค์และไม่มีการประเมินอื่นอยู่"})
		return
	}
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "ประเมินไม่สำเร็จ โปรดลองอีกครั้ง"})
		return
	}
	writeJSON(w, 200, map[string]any{"manualAt": at, "count": count})
}

func (a *app) rankVIP(w http.ResponseWriter, r *http.Request, admin string) {
	ctx := r.Context()
	fail := func() {
		writeJSON(w, 500, map[string]string{"error": "จัดการรายชื่อ VIP ไม่สำเร็จ"})
	}
	switch r.Method {
	case "PUT":
		var in struct {
			ID  string
			VIP *bool
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in) != nil || in.ID == "" || in.VIP == nil {
			writeJSON(w, 400, map[string]string{"error": "กรุณาเลือกสมาชิก"})
			return
		}
		result, err := a.db.ExecContext(ctx, "update members set rank_vip=$3 where admin_id=$1 and id=$2 and deleted_at is null", admin, in.ID, *in.VIP)
		if err != nil {
			fail()
			return
		}
		if n, _ := result.RowsAffected(); n != 1 {
			writeJSON(w, 404, map[string]string{"error": "ไม่พบสมาชิก"})
			return
		}
		a.notifyRankDisplays(ctx, admin)
		writeJSON(w, 200, map[string]any{"id": in.ID, "vip": *in.VIP})
	case "GET":
		search := r.URL.Query().Get("q")
		offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
		rows, err := a.db.QueryContext(ctx, `select m.id,m.name,m.rank_vip,`+scoreRankSQL+`
        from members m left join member_ranks mr on mr.member_id=m.id and mr.admin_id=m.admin_id
        left join member_rank_settings rs on rs.admin_id=m.admin_id
        where m.admin_id=$1 and m.deleted_at is null and
        (case when $2='' then m.rank_vip else strpos(lower(m.name),lower($2))>0 or strpos(m.id,$2)>0 end)
        order by m.name,m.id limit 26 offset $3`, admin, search, max(offset, 0))
		if err != nil {
			fail()
			return
		}
		defer rows.Close()
		items := []map[string]any{}
		for rows.Next() {
			var id, name, tier string
			var vip bool
			if rows.Scan(&id, &name, &vip, &tier) != nil {
				fail()
				return
			}
			items = append(items, map[string]any{"id": id, "name": name, "vip": vip, "tier": tier})
		}
		if rows.Err() != nil {
			fail()
			return
		}
		writeJSON(w, 200, map[string]any{"items": items[:min(25, len(items))], "more": len(items) > 25})
	default:
		w.WriteHeader(405)
	}
}

func (a *app) notifyRankDisplays(ctx context.Context, admin string) {
	// Only wake displays currently waiting in this process. The regular roster
	// refresh covers other replicas and clients reconnecting between polls.
	a.queueSignals.mu.Lock()
	var ids []string
	for key := range a.queueSignals.subscribers {
		if key.sequence == "rank" {
			ids = append(ids, key.session)
		}
	}
	a.queueSignals.mu.Unlock()
	if len(ids) == 0 {
		return
	}
	rows, err := a.db.QueryContext(ctx, "select id from sessions where admin_id=$1 and id=any($2::text[])", admin, ids)
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			a.queueSignals.notify(id, "rank")
		}
	}
}

// Count by visible frame across the whole venue, independently of page/search.
// One statement gives the totals and page a consistent evaluation snapshot.
func (a *app) rankOverview(w http.ResponseWriter, r *http.Request, admin string) {
	q := r.URL.Query()
	offset, _ := strconv.Atoi(q.Get("offset"))
	var counts, items json.RawMessage
	var total int
	err := a.db.QueryRowContext(r.Context(), `
    with roster as materialized (
      select m.id,m.name,coalesce(mr.points,0) points, `+scoreRankSQL+` tier,
        case when rs.config->>'enabled'='true' then
          case when m.rank_vip then 'vip' else nullif(`+scoreRankSQL+`,'') end
        end as frame
      from members m
      left join member_rank_settings rs on rs.admin_id=m.admin_id
      left join member_ranks mr on mr.admin_id=m.admin_id and mr.member_id=m.id
      where m.admin_id=$1 and m.deleted_at is null
    ), grouped as (
      select coalesce(frame,'none') label,count(*) n from roster group by 1
    ), filtered as (
      select id,name,points,tier,coalesce(frame,'none') frame from roster
      where ($2='' or strpos(lower(name),lower($2))>0 or strpos(id,$2)>0)
        and ($3='' or coalesce(frame,'none')=$3)
    )
    select coalesce((select jsonb_object_agg(label,n) from grouped),'{}'),
      (select count(*) from filtered),
      coalesce((select jsonb_agg(row order by row.points desc,row.id)
        from (select * from filtered order by points desc,id limit 20 offset $4) row),'[]')`,
		admin, q.Get("q"), q.Get("frame"), max(offset, 0)).Scan(&counts, &total, &items)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "โหลดสรุปแรงค์ไม่สำเร็จ"})
		return
	}
	writeJSON(w, 200, map[string]any{"counts": counts, "total": total, "items": items})
}
