package main

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
)

// Load the billing inputs for the selected sessions in one query. The existing
// revenue calculator remains responsible for the historical pricing rules.
func (a *app) matchSessionRevenues(ctx context.Context, adminID string, items []adminSessionItem) error {
	if len(items) == 0 {
		return nil
	}
	ids := make([]string, len(items))
	for i := range items {
		ids[i] = items[i].ID
	}
	memberTypes, err := a.memberTypesForAdmin(ctx, adminID, false)
	if err != nil {
		return err
	}
	prices := map[string]int64{}
	priceRows, err := a.db.QueryContext(ctx, `select id,price_satang from pos_products where admin_id=$1 and active and track_stock and deleted_at is null`, adminID)
	if err != nil {
		return err
	}
	for priceRows.Next() {
		var id string
		var price int64
		if err = priceRows.Scan(&id, &price); err != nil {
			priceRows.Close()
			return err
		}
		prices[id] = price
	}
	err = priceRows.Err()
	priceRows.Close()
	if err != nil {
		return err
	}
	rows, err := a.db.QueryContext(ctx, `
		select s.id, coalesce(s.session_type,'liveMatch'),
		case when ss.session_id is null then null else jsonb_build_object('entryFee',ss.entry_fee,'clubEntryFee',ss.club_entry_fee,'memberEntryFees',ss.member_entry_fees,'courtFeePerHour',ss.court_fee_per_hour,'shuttleFee',ss.shuttle_fee,'shuttleBrands',ss.shuttle_brands,'sessionFee',ss.session_fee) end,
		coalesce((select jsonb_agg(jsonb_build_object('id',p.id,'name',p.name,'active',p.active,'paid',p.paid,'clubMember',p.club_member,'memberTypeId',coalesce(p.member_type_id,''),'settledAmountSatang',p.settled_amount_satang)) from players p where p.session_id=s.id), '[]'::jsonb),
		coalesce((select jsonb_agg(jsonb_build_object('id',m.id,'a1',m.a1,'a2',m.a2,'b1',m.b1,'b2',m.b2,'shuttles',m.shuttles,'status',m.status,'shuttleSequence',m.shuttle_sequence,'shuttleSequenceItems',m.shuttle_sequence_items,'shuttleReturned',m.shuttle_returned,'shuttlePricingMode',m.shuttle_pricing_mode,'shuttlePriceSnapshot',m.shuttle_price_snapshot,'legacyShuttleFee',m.legacy_shuttle_fee) order by m.id) from matches m where m.session_id=s.id and m.phase='live'),'[]'::jsonb),
		coalesce((select jsonb_agg(jsonb_build_object('id',m.id,'a1',m.a1,'a2',m.a2,'b1',m.b1,'b2',m.b2,'shuttles',m.shuttles,'status',m.status,'shuttleSequence',m.shuttle_sequence,'shuttleSequenceItems',m.shuttle_sequence_items,'shuttleReturned',m.shuttle_returned,'shuttlePricingMode',m.shuttle_pricing_mode,'shuttlePriceSnapshot',m.shuttle_price_snapshot,'legacyShuttleFee',m.legacy_shuttle_fee) order by m.id desc) from matches m where m.session_id=s.id and m.phase='history'),'[]'::jsonb),
		coalesce((select jsonb_agg(jsonb_build_object('kind',h.kind,'target',h.target,'hour',h.hour,'quantity',h.quantity)) from live_share_hours h where h.session_id=s.id),'[]'::jsonb)
		from sessions s left join session_settings ss on ss.session_id=s.id where s.admin_id=$1 and s.id=any($2::text[])`, adminID, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	indexes := map[string]int{}
	for i := range items {
		indexes[items[i].ID] = i
	}
	for rows.Next() {
		var id, kind string
		var settings, players, live, history, hours []byte
		if err = rows.Scan(&id, &kind, &settings, &players, &live, &history, &hours); err != nil {
			return err
		}
		state := defaultState(id, "", "")
		state.Session.Type = normalizeSessionType(kind)
		if len(settings) > 0 {
			_ = json.Unmarshal(settings, &state.Settings)
		}
		normalizeSettings(&state.Settings)
		for i := range state.Settings.ShuttleBrands {
			brand := &state.Settings.ShuttleBrands[i]
			if price, ok := prices[strings.TrimSpace(brand.POSProductID)]; ok {
				brand.PriceSatang = price
				brand.Price = roundedBaht(price)
			}
		}
		if len(state.Settings.ShuttleBrands) > 0 {
			state.Settings.ShuttleFee = roundedBaht(state.Settings.ShuttleBrands[0].PriceSatang)
		}
		mergeMemberEntryFees(&state.Settings, memberTypes)
		if err = json.Unmarshal(players, &state.Players); err != nil {
			return err
		}
		if err = json.Unmarshal(live, &state.Live); err != nil {
			return err
		}
		if err = json.Unmarshal(history, &state.History); err != nil {
			return err
		}
		var hourRows []struct {
			Kind, Target   string
			Hour, Quantity int
		}
		if err = json.Unmarshal(hours, &hourRows); err != nil {
			return err
		}
		for _, hour := range hourRows {
			switch hour.Kind {
			case "court":
				state.LiveShare.CourtHours[hour.Target] = append(state.LiveShare.CourtHours[hour.Target], hour.Hour)
			case "player":
				state.LiveShare.PlayerHours[hour.Target] = append(state.LiveShare.PlayerHours[hour.Target], hour.Hour)
			case "shuttle":
				if hour.Quantity > 0 {
					state.LiveShare.ShuttleHours[strconv.Itoa(hour.Hour)] = hour.Quantity
				}
			}
		}
		items[indexes[id]].Revenue = totalRevenueExact(state)
	}
	return rows.Err()
}
