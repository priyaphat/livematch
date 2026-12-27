package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const tournamentSlipExistsSQL = `exists(select 1 from tournament_files f
	where f.id=tournament_entries.payload->>'slipFileId'
	and f.admin_id=tournament_entries.admin_id and f.tournament_id=tournament_entries.tournament_id
	and f.kind='payment_slip' and not f.staged)`

const tournamentPaymentBucketSQL = `case
	when payment_status='paid' then 'paid'
	when payment_status='partial' then 'partial'
	when payment_status='pending_verify' and coalesce(payload->>'slipFileId','')<>'' then 'pending_verify'
	when payload->>'slipStatus'='rejected' then 'rejected'
	when document_status='approved' and not waiting_list and payment_status='unpaid'
		and coalesce(payload->>'slipFileId','')='' then 'awaiting_slip'
	else 'other' end`

const tournamentPaymentsScopeSQL = ` and withdrawn_at is null
	and (source in ('online','public') or coalesce(payload->>'slipFileId','')<>'' or payment_status in ('pending_verify','partial','paid'))
	and (payment_status<>'pending_verify' or coalesce(payload->>'slipFileId','')<>'')`

const tournamentPlayerRegistrationBucketSQL = `case when withdrawn_at is not null then 'withdrawn' else document_status end`

const tournamentTeamLogoSourceSQL = `nullif(payload->>'teamLogoUrl','')`
const tournamentPrimaryPhotoSourceSQL = `coalesce(nullif(payload->'members'->0->>'photoUrl',''),nullif(payload->>'photoUrl',''))`
const tournamentPartnerPhotoSourceSQL = `coalesce(nullif(payload->'members'->1->>'photoUrl',''),nullif(payload->>'partnerPhotoUrl',''))`
const tournamentPublicRosterFilterSQL = ` and coalesce(payload->>'pdpaConsent','false')='true'
	and (document_status in ('pending','approved') or withdrawn_at is not null)
	and coalesce(payload->>'mergedInto','')=''`

const tournamentEntryImagesSQL = `jsonb_build_object(
	'teamLogoUrl',case when ` + tournamentTeamLogoSourceSQL + ` ilike 'data:image/%' then
		'/api/tournament/players/'||id||'/logo?tournamentId='||tournament_id||'&v='||md5(` + tournamentTeamLogoSourceSQL + `)
		when ` + tournamentTeamLogoSourceSQL + ` not ilike 'data:%' then ` + tournamentTeamLogoSourceSQL + ` end,
	'photoUrl',case when ` + tournamentPrimaryPhotoSourceSQL + ` ilike 'data:image/%' then
		'/api/tournament/players/'||id||'/photo?tournamentId='||tournament_id||'&v='||md5(` + tournamentPrimaryPhotoSourceSQL + `)
		when ` + tournamentPrimaryPhotoSourceSQL + ` not ilike 'data:%' then ` + tournamentPrimaryPhotoSourceSQL + ` end,
	'partnerPhotoUrl',case when ` + tournamentPartnerPhotoSourceSQL + ` ilike 'data:image/%' then
		'/api/tournament/players/'||id||'/partner-photo?tournamentId='||tournament_id||'&v='||md5(` + tournamentPartnerPhotoSourceSQL + `)
		when ` + tournamentPartnerPhotoSourceSQL + ` not ilike 'data:%' then ` + tournamentPartnerPhotoSourceSQL + ` end)`

const tournamentEntrySummaryFieldsSQL = `jsonb_build_object(
	'tournamentId',tournament_id, 'divisionId',coalesce(division_id,''), 'teamName',coalesce(nullif(team_name,''),'ทีมไม่ระบุชื่อ'),
	'groupName',group_name, 'seed',seed,
	'registrationCode',registration_code, 'format',format,
	'registrationSource',case when source in ('online','public') then 'online' else source end,
	'documentStatus',document_status, 'paymentStatus',payment_status, 'waitingList',waiting_list,
	'waitingPosition',waiting_position, 'checkedIn',checked_in, 'withdrawn',withdrawn_at is not null,
	'noShow',case when payload->>'noShow'='true' then true else false end,
	'amountPaid',amount_paid_satang::numeric/100, 'amountDue',greatest(amount_due_satang-amount_paid_satang,0)::numeric/100,
	'firstName',coalesce(payload->>'firstName',''), 'lastName',coalesce(payload->>'lastName',''),
	'nickname',payload->>'nickname', 'partnerName',payload->>'partnerName', 'partnerNickname',payload->>'partnerNickname',
	'club',payload->>'club', 'province',payload->>'province',
	'skillVideoUrl',case when payload->>'skillVideoUrl' ~* '^https?://' and length(payload->>'skillVideoUrl')<=2048 then payload->>'skillVideoUrl' end,
	'checkInTime',coalesce(payload->>'checkInTime',to_char(checked_in_at at time zone 'Asia/Bangkok','YYYY-MM-DD HH24:MI')),
	'createdAt',coalesce(payload->>'createdAt',created_at::text), 'slipStatus',payload->>'slipStatus',
	'paymentChannel',payload->>'paymentChannel', 'slipTransferBank',payload->>'slipTransferBank',
	'slipTransferAmount',case when jsonb_typeof(payload->'slipTransferAmount')='number' then payload->'slipTransferAmount' end,
	'members',coalesce((select jsonb_agg(jsonb_build_object('firstName',coalesce(m->>'firstName',''),
		'lastName',coalesce(m->>'lastName',''),'nickname',m->>'nickname') order by member_order)
		from jsonb_array_elements(case when jsonb_typeof(payload->'members')='array' then payload->'members' else '[]'::jsonb end)
		with ordinality as member(m,member_order)),'[]'::jsonb))||` + tournamentEntryImagesSQL

// Dashboard and settings only need aggregate inputs, not names, image
// references, slip metadata or expanded member records.
const tournamentEntryDashboardSQL = `jsonb_build_object(
	'tournamentId',tournament_id,'divisionId',coalesce(division_id,''),
	'documentStatus',document_status,'paymentStatus',payment_status,
	'checkedIn',checked_in,'withdrawn',withdrawn_at is not null,
	'amountPaid',amount_paid_satang::numeric/100,
	'amountDue',greatest(amount_due_satang-amount_paid_satang,0)::numeric/100,
	'gender',payload->>'gender')`

const tournamentEntrySettingsSQL = `jsonb_build_object(
	'tournamentId',tournament_id,'divisionId',coalesce(division_id,''))`

const tournamentEntrySummarySQL = tournamentEntrySummaryFieldsSQL + `||jsonb_build_object('hasSlip',` + tournamentSlipExistsSQL + `)`

func (a *app) writeTournamentEntryImage(w http.ResponseWriter, r *http.Request, adminID, tournamentID, id, slot string, public bool) {
	sourceSQL := map[string]string{"logo": tournamentTeamLogoSourceSQL, "photo": tournamentPrimaryPhotoSourceSQL, "partner-photo": tournamentPartnerPhotoSourceSQL}[slot]
	if sourceSQL == "" {
		http.NotFound(w, r)
		return
	}
	var source string
	query := `select ` + sourceSQL + ` from tournament_entries where admin_id=$1 and tournament_id=$2 and id=$3`
	if public {
		query += tournamentPublicRosterFilterSQL
	}
	err := a.db.QueryRowContext(r.Context(), query, adminID, tournamentID, id).Scan(&source)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if public {
		// The share token and consent must be checked on each revalidation.
		w.Header().Set("Cache-Control", "private, no-cache")
	}
	writeTournamentInlineImage(w, r, source)
}

func writeTournamentInlineImage(w http.ResponseWriter, r *http.Request, source string) {
	header, data, found := strings.Cut(source, ",")
	if !found || len(data) > base64.StdEncoding.EncodedLen(tournamentImageMaxBytes) {
		http.NotFound(w, r)
		return
	}
	body, err := base64.StdEncoding.DecodeString(data)
	mime := http.DetectContentType(body)
	if err != nil || (mime != "image/jpeg" && mime != "image/png" && mime != "image/webp") || header != "data:"+mime+";base64" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", mime)
	if w.Header().Get("Cache-Control") == "" {
		w.Header().Set("Cache-Control", "private, max-age=300")
		w.Header().Add("Vary", "Cookie")
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
		w.Header().Set("ETag", `"`+tokenDigest(source)+`"`)
	}
	http.ServeContent(w, r, "image", time.Time{}, bytes.NewReader(body))
}

const tournamentOfficialSummarySQL = `jsonb_build_object(
	'tournamentId',tournament_id,'code',code,'firstName',first_name,'lastName',last_name,'nickname',nickname,
	'phone',phone,'email',email,'active',active,'approvalStatus',approval_status,'loginCodeLast4',login_code_last4,
	'codeExpiresAt',coalesce(to_char(code_expires_at at time zone 'Asia/Bangkok','YYYY-MM-DD HH24:MI'),''),
	'certification',payload->>'certification','clubAffiliation',payload->>'clubAffiliation',
	'applicationSource',payload->>'applicationSource','experienceNote',payload->>'experienceNote',
	'pdpaConsent',payload->'pdpaConsent','documentFileId',payload->>'documentFileId','approvalNote',payload->>'approvalNote',
	'photoUrl',case when payload->>'photoUrl' not ilike 'data:%' then payload->>'photoUrl' end
)||(select jsonb_build_object('assignedMatches',count(*),
	'completedMatches',count(*) filter(where m.status in ('finished','walkover','retired','disqualified')),
	'hoursWorked',round(coalesce(sum(greatest(extract(epoch from m.ended_at-m.started_at),0)),0)/3600,1))
	from tournament_matches m where m.admin_id=tournament_officials.admin_id
		and m.tournament_id=tournament_officials.tournament_id and m.official_id=tournament_officials.id)`

func tournamentRegistrationEventPayload(envelope map[string]any) map[string]any {
	entry, _ := envelope["entity"].(map[string]any)
	compact := map[string]any{}
	for _, key := range []string{
		"id", "tournamentId", "divisionId", "teamName", "registrationCode", "registrationSource",
		"format", "documentStatus", "paymentStatus", "waitingList", "waitingPosition", "checkedIn",
		"withdrawn", "amountPaid", "amountDue", "firstName", "lastName", "nickname", "partnerName",
		"partnerNickname", "club", "province", "checkInTime", "createdAt", "slipStatus", "hasSlip",
	} {
		if value, ok := entry[key]; ok {
			compact[key] = value
		}
	}
	for _, key := range []string{"teamLogoUrl", "photoUrl", "partnerPhotoUrl"} {
		if imageURL := stringValue(entry[key], ""); imageURL != "" && !strings.HasPrefix(strings.ToLower(imageURL), "data:") {
			compact[key] = imageURL
		}
	}
	return map[string]any{"entity": compact}
}

func (a *app) emitTournamentRegistrationChanged(ctx context.Context, adminID, tournamentID, entryID, event string) {
	entry, err := a.tournamentEntrySummary(ctx, adminID, entryID)
	if err == nil && stringValue(entry["tournamentId"], "") == tournamentID {
		a.emitTournamentRealtimeEvent(ctx, adminID, tournamentID, entryID, event, map[string]any{"entity": entry})
	}
}

func (a *app) tournamentEntrySummary(ctx context.Context, adminID, entryID string) (map[string]any, error) {
	rows, err := a.tournamentPayloadRows(ctx, `select id,`+tournamentEntrySummarySQL+
		` from tournament_entries where admin_id=$1 and id=$2`, adminID, entryID)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, sql.ErrNoRows
	}
	return rows[0], nil
}

func (a *app) writeTournamentWorkspaceOverview(w http.ResponseWriter, r *http.Request, p tournamentPrincipal, id string) {
	var raw []byte
	err := a.db.QueryRowContext(r.Context(), `select jsonb_build_object(
		'applicants',count(*) filter(where e.withdrawn_at is null),
		'active',count(*) filter(where e.withdrawn_at is null and e.document_status<>'rejected'),
		'totalEntries',count(*),
		'pendingPlayers',count(*) filter(where e.withdrawn_at is null and e.document_status='pending'),
		'online',count(*) filter(where e.withdrawn_at is null and e.source in ('online','public')),
		'pendingPayments',count(*) filter(where e.withdrawn_at is null and e.payment_status='pending_verify'
			and coalesce(e.payload->>'slipFileId','')<>''),
		'pendingAmount',coalesce(sum(greatest(e.amount_due_satang-e.amount_paid_satang,0)) filter(
			where e.withdrawn_at is null and e.payment_status='pending_verify' and coalesce(e.payload->>'slipFileId','')<>''),0)/100.0,
		'directors',(select count(*) from tournament_officials where admin_id=$1 and tournament_id=$2),
		'pendingDirectors',(select count(*) from tournament_officials where admin_id=$1 and tournament_id=$2 and approval_status='pending'),
		'divisionCounts',coalesce((select jsonb_object_agg(division||'|'||format,registered) from (
			select coalesce(division_id,'') division,format,count(*) registered from tournament_entries
			where admin_id=$1 and tournament_id=$2 and withdrawn_at is null and not waiting_list
				and document_status<>'rejected' group by division_id,format
		) counts),'{}'::jsonb)
	) from tournament_entries e where e.admin_id=$1 and e.tournament_id=$2`, p.AdminID, id).Scan(&raw)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "โหลดจำนวนผู้สมัครไม่สำเร็จ"})
		return
	}
	writeJSON(w, 200, json.RawMessage(raw))
}

func (a *app) tournamentWorkspace(w http.ResponseWriter, r *http.Request) {
	p, ok := a.requireTournamentPrincipal(w, r, "")
	if !ok {
		return
	}
	if p.Role == "director" {
		writeJSON(w, 403, map[string]string{"error": "ไม่มีสิทธิ์เปิดรายการแข่งขัน"})
		return
	}
	id := r.URL.Query().Get("tournamentId")
	view := r.URL.Query().Get("view")
	switch view {
	case "home", "member", "approval", "assessment", "tournament", "setting", "report":
	default:
		writeJSON(w, 400, map[string]string{"error": "เมนูรายการแข่งขันไม่ถูกต้อง"})
		return
	}
	ctx := r.Context()
	w.Header().Set("Cache-Control", "no-store")
	if r.URL.Query().Get("summaryOnly") == "true" {
		var exists bool
		err := a.db.QueryRowContext(ctx, `select exists(select 1 from tournaments where admin_id=$1 and id=$2 and archived_at is null)`, p.AdminID, id).Scan(&exists)
		if err != nil || !exists {
			writeJSON(w, 404, map[string]string{"error": "ไม่พบรายการแข่งขัน"})
			return
		}
		a.writeTournamentWorkspaceOverview(w, r, p, id)
		return
	}
	var raw []byte
	var token string
	err := a.db.QueryRowContext(ctx, `select settings||jsonb_build_object(
		'id',id,'name',name,'status',status,'description',description,'organizer',organizer,'venue',venue,
		'startDate',coalesce(to_char(start_at at time zone 'Asia/Bangkok','YYYY-MM-DD'),settings->>'startDate',''),
		'endDate',coalesce(to_char(end_at at time zone 'Asia/Bangkok','YYYY-MM-DD'),settings->>'endDate',''),
		'maxParticipants',max_participants,'version',version,'pricingFreeParticipants',pricing_free_snapshot,
		'pricingCoinPerParticipant',pricing_per_participant_snapshot,'chargedCoin',charged_coin
	) ,public_token from tournaments where admin_id=$1 and id=$2 and archived_at is null`, p.AdminID, id).Scan(&raw, &token)
	if errors.Is(err, sql.ErrNoRows) {
		writeJSON(w, 404, map[string]string{"error": "ไม่พบรายการแข่งขัน"})
		return
	}
	tournament := map[string]any{}
	if err != nil || json.Unmarshal(raw, &tournament) != nil {
		writeJSON(w, 500, map[string]string{"error": "โหลดข้อมูลรายการแข่งขันไม่สำเร็จ"})
		return
	}
	tournament["publicToken"], _ = decryptSecret(token)
	if view != "setting" {
		if strings.HasPrefix(strings.ToLower(stringValue(tournament["emblemUrl"], "")), "data:") {
			tournament["emblemUrl"] = "/api/tournament/tournaments/" + url.PathEscape(id) + "/emblem"
		}
		if strings.HasPrefix(strings.ToLower(stringValue(tournament["bannerUrl"], "")), "data:") {
			delete(tournament, "bannerUrl")
		}
		if config, ok := tournament["publicViewConfig"].(map[string]any); ok {
			if strings.HasPrefix(strings.ToLower(stringValue(config["posterUrl"], "")), "data:") {
				delete(config, "posterUrl")
			}
		}
	}
	out := map[string]any{"tournament": tournament}
	queries := map[string]string{
		"players": `select id,` + tournamentEntrySummaryFieldsSQL + ` from tournament_entries where admin_id=$1 and tournament_id=$2 order by created_at,id`,
		"umpires": `select id,jsonb_build_object('tournamentId',tournament_id,'firstName',first_name,'lastName',last_name,
			'nickname',nickname,'code',code,'active',active,'approvalStatus',approval_status,'certification',payload->>'certification',
			'clubAffiliation',payload->>'clubAffiliation')
			from tournament_officials where admin_id=$1 and tournament_id=$2 order by created_at,id`,
	}
	if view == "home" {
		queries["players"] = `select id,` + tournamentEntryDashboardSQL + ` from tournament_entries where admin_id=$1 and tournament_id=$2 order by created_at,id`
	}
	if view == "setting" {
		queries["players"] = `select id,` + tournamentEntrySettingsSQL + ` from tournament_entries where admin_id=$1 and tournament_id=$2 order by created_at,id`
	}
	if view == "home" || view == "tournament" || view == "report" {
		projection := `payload`
		if r.URL.Query().Get("compact") == "true" {
			projection = `(payload - 'timeline') || jsonb_build_object('timeline','[]'::jsonb)`
		}
		queries["matches"] = `select id,` + projection + `||jsonb_build_object('version',version)
			from tournament_matches where admin_id=$1 and tournament_id=$2 order by created_at,id`
	}
	if view == "tournament" && r.URL.Query().Get("scoreSheets") == "true" {
		divisionID, format := r.URL.Query().Get("divisionId"), r.URL.Query().Get("format")
		if divisionID == "" || (format != "singles" && format != "doubles") {
			writeJSON(w, 400, map[string]string{"error": "กรุณาระบุระดับมือและประเภทการแข่งขัน"})
			return
		}
		items, queryErr := a.tournamentPayloadRows(ctx, `select id,payload||jsonb_build_object('version',version) from tournament_matches
			where admin_id=$1 and tournament_id=$2 and division_id=$3 and payload->>'format'=$4 order by created_at,id`, p.AdminID, id, divisionID, format)
		if queryErr != nil {
			writeJSON(w, 500, map[string]string{"error": "โหลดใบบันทึกคะแนนไม่สำเร็จ"})
			return
		}
		writeJSON(w, 200, items)
		return
	}
	if view == "member" || view == "approval" || view == "assessment" {
		delete(queries, "players")
	}
	if view != "tournament" && view != "report" {
		delete(queries, "umpires")
	}
	if view == "member" && r.URL.Query().Get("matchId") != "" {
		rows, queryErr := a.tournamentPayloadRows(ctx, `select id,payload||jsonb_build_object('version',version)
			from tournament_matches where admin_id=$1 and tournament_id=$2 and id=$3`, p.AdminID, id, r.URL.Query().Get("matchId"))
		if queryErr != nil || len(rows) == 0 {
			writeJSON(w, 404, map[string]string{"error": "ไม่พบข้อมูลแมตช์"})
			return
		}
		writeJSON(w, 200, rows[0])
		return
	}
	if view == "tournament" {
		queries["players"] = `select id,` + tournamentEntrySummaryFieldsSQL + `
			from tournament_entries where admin_id=$1 and tournament_id=$2 order by created_at,id`
		queries["drawRevisions"] = `select id::text,snapshot from tournament_draw_revisions
			where admin_id=$1 and tournament_id=$2 order by created_at,id`
		if r.URL.Query().Get("compact") == "true" {
			queries["drawRevisions"] = `select id::text,jsonb_build_object('version',version,'summary',coalesce(snapshot->>'summary',''),
				'createdBy',coalesce(snapshot->>'createdBy',created_by),'createdAt',coalesce(snapshot->>'createdAt',created_at::text))
				from tournament_draw_revisions where admin_id=$1 and tournament_id=$2 order by created_at,id`
		}
	}
	if view == "report" {
		queries["incidents"] = `select id,jsonb_build_object('tournamentId',tournament_id,'type',incident_type,
			'description',description,'status',status,'reportedBy',reported_by,'timestamp',to_char(created_at at time zone 'Asia/Bangkok','YYYY-MM-DD HH24:MI'))
			from tournament_incidents where admin_id=$1 and tournament_id=$2 order by created_at desc`
	}
	for key, query := range queries {
		items, queryErr := a.tournamentPayloadRows(ctx, query, p.AdminID, id)
		if queryErr != nil {
			writeJSON(w, 500, map[string]string{"error": "โหลดข้อมูลรายการแข่งขันไม่สำเร็จ"})
			return
		}
		if key == "matches" {
			for _, item := range items {
				item["participantsResolved"] = tournamentMatchParticipantsResolved(item)
			}
		}
		out[key] = items
	}
	writeJSON(w, 200, out)
}
