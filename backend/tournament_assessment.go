package main

import (
	"context"
	"crypto/hmac"
	"database/sql"
	"encoding/json"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

type assessmentOption struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Inactive bool   `json:"inactive,omitempty"`
	Key      string `json:"key,omitempty"`
}

type assessmentConfig struct {
	Public                  bool                        `json:"public"`
	Anonymous               bool                        `json:"anonymous"`
	Levels                  []assessmentOption          `json:"levels"`
	Evaluators              []assessmentOption          `json:"evaluators"`
	LevelPoints             map[string]int64            `json:"levelPoints,omitempty"`
	DivisionLimits          map[string]map[string]int64 `json:"divisionLimits,omitempty"`
	MultiDivisionMultiplier *float64                    `json:"multiDivisionMultiplier,omitempty"`
}

type assessmentDivision struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Formats []string `json:"formats"`
}

type assessmentRow struct {
	DivisionID        string            `json:"divisionId"`
	DivisionName      string            `json:"divisionName"`
	EntryID           string            `json:"entryId"`
	Format            string            `json:"format"`
	Slot              int               `json:"slot"`
	Name              string            `json:"name"`
	Nickname          string            `json:"nickname"`
	HasPhoto          bool              `json:"hasPhoto"`
	MultipleDivisions bool              `json:"multipleDivisions,omitempty"`
	Team              string            `json:"team"`
	Withdrawn         bool              `json:"withdrawn"`
	Scores            map[string]string `json:"scores"`
	Average           string            `json:"average"`
}

func assessmentOpenDivisions(ctx context.Context, db assessmentReader, adminID, tid string) ([]assessmentDivision, error) {
	var raw []byte
	err := db.QueryRowContext(ctx, `select coalesce(settings->'divisions','[]') from tournaments
		where admin_id=$1 and id=$2 and archived_at is null`, adminID, tid).Scan(&raw)
	if err != nil {
		return nil, err
	}
	var settings []struct {
		ID      string   `json:"id"`
		NameTH  string   `json:"nameTh"`
		NameEN  string   `json:"nameEn"`
		Enabled bool     `json:"enabled"`
		Formats []string `json:"formats"`
	}
	if err := json.Unmarshal(raw, &settings); err != nil {
		return nil, err
	}
	divisions := []assessmentDivision{}
	for _, item := range settings {
		if !item.Enabled || item.ID == "" {
			continue
		}
		division := assessmentDivision{ID: item.ID, Name: item.NameTH}
		if strings.TrimSpace(division.Name) == "" {
			division.Name = item.NameEN
		}
		if strings.TrimSpace(division.Name) == "" {
			division.Name = item.ID
		}
		for _, format := range []string{"singles", "doubles"} {
			if slices.Contains(item.Formats, format) {
				division.Formats = append(division.Formats, format)
			}
		}
		if len(division.Formats) > 0 {
			divisions = append(divisions, division)
		}
	}
	return divisions, nil
}

type assessmentReader interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func readAssessmentConfig(ctx context.Context, db assessmentReader, adminID, tid string) (assessmentConfig, int64, string, error) {
	var raw []byte
	var version int64
	var token string
	config := assessmentConfig{}
	err := db.QueryRowContext(ctx, `select coalesce(s.config,'{}'),coalesce(s.version,0),t.public_token
		from tournaments t left join tournament_assessment_settings s on s.tournament_id=t.id and s.admin_id=t.admin_id
		where t.admin_id=$1 and t.id=$2 and t.archived_at is null`, adminID, tid).Scan(&raw, &version, &token)
	if err == nil {
		err = json.Unmarshal(raw, &config)
	}
	return config, version, token, err
}

func assessmentAverage(levels []assessmentOption, scores map[string]string) string {
	ranks := make(map[string]int, len(levels))
	for i, level := range levels {
		ranks[level.ID] = i + 1
	}
	sum, count := 0, 0
	for _, level := range scores {
		if rank := ranks[level]; rank > 0 {
			sum += rank
			count++
		}
	}
	if count == 0 {
		return ""
	}
	// Round a tie toward the higher rank.
	return levels[(2*sum+count)/(2*count)-1].ID
}

func completeAssessmentAverage(config assessmentConfig, scores map[string]string) string {
	activeScores := map[string]string{}
	for _, evaluator := range config.Evaluators {
		if evaluator.Inactive {
			continue
		}
		level := scores[evaluator.ID]
		if level == "" || !slices.ContainsFunc(config.Levels, func(option assessmentOption) bool { return option.ID == level }) {
			return ""
		}
		activeScores[evaluator.ID] = level
	}
	return assessmentAverage(config.Levels, activeScores)
}

const assessmentEntryEligibility = ` e.withdrawn_at is null and e.document_status <> 'rejected'`

const assessmentPublicEligibility = ` e.document_status in ('pending','approved')
	and coalesce(e.payload->'members'->(slot-1)->>'pdpaConsent',
 case when slot=1 then e.payload->>'pdpaConsent' else e.payload->>'partnerPdpaConsent' end)='true'`

const assessmentPhotoSource = `case when slot=1 then ` + tournamentPrimaryPhotoSourceSQL + ` else ` + tournamentPartnerPhotoSourceSQL + ` end`

const assessmentPublicPhotoEligibility = `coalesce(e.payload->>'pdpaConsent','false')='true'
	and coalesce(e.payload->>'mergedInto','')=''
	and exists(select 1 from tournaments t where t.id=e.tournament_id and t.admin_id=e.admin_id
		and t.archived_at is null and t.settings#>>'{publicViewConfig,enabled}'='true')`

func (a *app) tournamentAssessment(w http.ResponseWriter, r *http.Request, public bool) {
	w.Header().Set("Cache-Control", "no-store")
	ctx := r.Context()
	tid := r.URL.Query().Get("tournamentId")
	var p tournamentPrincipal
	if public {
		token := r.URL.Query().Get("token")
		if token == "" || a.db.QueryRowContext(ctx, `select id,admin_id from tournaments where public_token_hash=$1 and archived_at is null`,
			tournamentSecretDigest(token)).Scan(&tid, &p.AdminID) != nil || !a.features(ctx, p.AdminID).TournamentEnabled {
			writeJSON(w, 404, map[string]string{"error": "ไม่พบตารางประเมินมือ"})
			return
		}
		p.Role = "anonymous"
	} else {
		var ok bool
		p, ok = a.requireTournamentPrincipal(w, r, "")
		if !ok {
			return
		}
		if p.Role == "director" {
			var assigned string
			if a.db.QueryRowContext(ctx, `select tournament_id from tournament_officials where id=$1 and admin_id=$2 and active`,
				p.ActorID, p.AdminID).Scan(&assigned) != nil || (tid != "" && tid != assigned) {
				writeJSON(w, 403, map[string]string{"error": "ไม่มีสิทธิ์ในรายการนี้"})
				return
			}
			tid = assigned
		}
	}
	manager := !public && (p.Role == "owner" || p.Role == "tournament_admin") && p.Permissions["editSettings"]
	if r.Method == http.MethodGet {
		config, version, token, err := readAssessmentConfig(ctx, a.db, p.AdminID, tid)
		if err != nil || (public && !config.Public) {
			writeJSON(w, 404, map[string]string{"error": "ไม่พบตารางประเมินมือ"})
			return
		}
		if r.URL.Query().Has("photoEntryId") {
			a.serveAssessmentPhoto(w, r, p.AdminID, tid, public)
			return
		}
		editor := assessmentEditor(config, r.Header.Get("X-Assessment-Key"))
		if !manager {
			for i := range config.Evaluators {
				config.Evaluators[i].Key = ""
			}
		}
		rows, err := a.assessmentRows(ctx, p.AdminID, tid, public, config, nil)
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": "โหลดตารางประเมินมือไม่สำเร็จ"})
			return
		}
		shareToken := ""
		var divisions []assessmentDivision
		if manager {
			shareToken, _ = decryptSecret(token)
			divisions, err = assessmentOpenDivisions(ctx, a.db, p.AdminID, tid)
			if err != nil {
				writeJSON(w, 500, map[string]string{"error": "โหลดระดับมือที่เปิดรับสมัครไม่สำเร็จ"})
				return
			}
		}
		writeJSON(w, 200, map[string]any{"config": config, "version": version, "rows": rows, "canManage": manager,
			"publicToken": shareToken, "editorId": editor, "divisions": divisions})
		return
	}
	if r.Method != http.MethodPatch && (r.Method != http.MethodPut || !manager) {
		writeJSON(w, 403, map[string]string{"error": "ไม่มีสิทธิ์แก้ไขตารางประเมินมือ"})
		return
	}
	if public && !requireBookingRate(w, r, "tournament-assessment-write", 60, time.Minute) {
		return
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "บันทึกตารางประเมินมือไม่สำเร็จ"})
		return
	}
	defer tx.Rollback()
	if err = lockTournamentDrawScope(ctx, tx, p.AdminID, tid); err != nil {
		writeJSON(w, 404, map[string]string{"error": "ไม่พบรายการแข่งขัน"})
		return
	}
	config, version, _, err := readAssessmentConfig(ctx, tx, p.AdminID, tid)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "โหลดการตั้งค่าไม่สำเร็จ"})
		return
	}
	if r.Method == http.MethodPut {
		a.saveAssessmentConfig(w, r, tx, p, tid, config, version)
		return
	}
	a.saveAssessmentScore(w, r, tx, p, tid, config, public)
}

func assessmentEditor(config assessmentConfig, key string) string {
	if !config.Public || !config.Anonymous || key == "" {
		return ""
	}
	for _, evaluator := range config.Evaluators {
		if !evaluator.Inactive && hmac.Equal([]byte(key), []byte(evaluator.Key)) {
			return evaluator.ID
		}
	}
	return ""
}

func (a *app) assessmentRows(ctx context.Context, adminID, tid string, public bool, config assessmentConfig, entryIDs []string) ([]assessmentRow, error) {
	hasPhoto := `(` + assessmentPhotoSource + `) is not null`
	name := `coalesce(nullif(concat_ws(' ',nullif(e.payload->'members'->(slot-1)->>'firstName',''),nullif(e.payload->'members'->(slot-1)->>'lastName','')),''),
		case when slot=1 then concat_ws(' ',e.payload->>'firstName',e.payload->>'lastName')
		else coalesce(nullif(e.payload->>'partnerName',''),concat_ws(' ',e.payload->>'partnerFirstName',e.payload->>'partnerLastName')) end)`
	nickname := `coalesce(nullif(e.payload->'members'->(slot-1)->>'nickname',''),case when slot=1 then e.payload->>'nickname' else e.payload->>'partnerNickname' end,'')`
	visible := "true"
	if public {
		hasPhoto += ` and ` + assessmentPublicPhotoEligibility
		visible = assessmentPublicEligibility
	}
	if entryIDs != nil {
		hasPhoto, name, nickname = "false", "''", "''"
	}
	visible = `($3::text[] is null or e.id=any($3)) and (` + visible + `)`
	query := `select e.id, slot, e.format, e.team_name, e.withdrawn_at is not null,
		coalesce(d.id,''), coalesce(nullif(d.name_th,''),nullif(d.name_en,''),d.code,''),
		` + name + `,` + nickname + `,(` + hasPhoto + `),
		coalesce(nullif(btrim(e.payload->'members'->(slot-1)->>'phone'),''),
			case when slot=1 then e.payload->>'phone' else e.payload->>'partnerPhone' end,''),
		coalesce((` + visible + `),false),
		case when ` + visible + ` then coalesce((select jsonb_object_agg(s.evaluator_id,s.level_id) from tournament_assessment_scores s
			where s.admin_id=e.admin_id and s.tournament_id=e.tournament_id and s.entry_id=e.id and s.slot=slots.slot), '{}') else '{}' end
		from tournament_entries e cross join lateral generate_series(1,case when e.format='doubles' then 2 else 1 end) as slots(slot)
		left join tournament_divisions d on d.id=e.division_id and d.admin_id=e.admin_id and d.tournament_id=e.tournament_id
		where e.admin_id=$1 and e.tournament_id=$2 and ` + assessmentEntryEligibility
	// Approval is paginated. Hydrate full assessment rows only for that page;
	// a separate narrow identity lookup is needed only when a visible athlete
	// actually has a phone number that can match another division.
	if entryIDs != nil {
		query += ` and e.id=any($3)`
	}
	rows, err := a.db.QueryContext(ctx, query+` order by e.created_at,e.id,slot`, adminID, tid, entryIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []assessmentRow{}
	var visiblePhones []string
	firstDivisionByPhone := map[string]string{}
	multipleDivisions := map[string]bool{}
	for rows.Next() {
		var item assessmentRow
		var raw []byte
		var phone string
		var isVisible bool
		if err := rows.Scan(&item.EntryID, &item.Slot, &item.Format, &item.Team, &item.Withdrawn, &item.DivisionID, &item.DivisionName, &item.Name, &item.Nickname, &item.HasPhoto, &phone, &isVisible, &raw); err != nil {
			return nil, err
		}
		phone = assessmentMatchPhone(phone)
		if phone != "" && item.DivisionID != "" {
			if first := firstDivisionByPhone[phone]; first == "" {
				firstDivisionByPhone[phone] = item.DivisionID
			} else if first != item.DivisionID {
				multipleDivisions[phone] = true
			}
		}
		if !isVisible {
			continue
		}
		_ = json.Unmarshal(raw, &item.Scores)
		item.Average = completeAssessmentAverage(config, item.Scores)
		items = append(items, item)
		visiblePhones = append(visiblePhones, phone)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	if entryIDs != nil && len(firstDivisionByPhone) > 0 {
		identities, queryErr := a.db.QueryContext(ctx, `select d.id,
			coalesce(nullif(btrim(e.payload->'members'->(slot-1)->>'phone'),''),case when slot=1 then e.payload->>'phone' else e.payload->>'partnerPhone' end,'')
			from tournament_entries e cross join lateral generate_series(1,case when e.format='doubles' then 2 else 1 end) as slots(slot)
			join tournament_divisions d on d.id=e.division_id and d.admin_id=e.admin_id and d.tournament_id=e.tournament_id
			where e.admin_id=$1 and e.tournament_id=$2 and `+assessmentEntryEligibility, adminID, tid)
		if queryErr != nil {
			return nil, queryErr
		}
		defer identities.Close()
		for identities.Next() {
			var divisionID, phone string
			if err = identities.Scan(&divisionID, &phone); err != nil {
				return nil, err
			}
			phone = assessmentMatchPhone(phone)
			if first, exists := firstDivisionByPhone[phone]; exists && first != divisionID {
				multipleDivisions[phone] = true
			}
		}
		if err = identities.Err(); err != nil {
			return nil, err
		}
	}
	for i, phone := range visiblePhones {
		items[i].MultipleDivisions = items[i].DivisionID != "" && multipleDivisions[phone]
	}
	return items, nil
}

func (a *app) approvalAssessment(ctx context.Context, adminID, tid string, items []map[string]any) map[string]any {
	entryIDs := make([]string, 0, len(items))
	for _, item := range items {
		if item["withdrawn"] != true && item["documentStatus"] != "rejected" {
			entryIDs = append(entryIDs, stringValue(item["id"], ""))
		}
	}
	if len(entryIDs) == 0 {
		return nil
	}
	config, _, _, err := readAssessmentConfig(ctx, a.db, adminID, tid)
	if err != nil || len(config.DivisionLimits) == 0 || len(config.Levels) == 0 {
		return nil
	}
	rows, err := a.assessmentRows(ctx, adminID, tid, false, config, entryIDs)
	if err != nil {
		return nil
	}
	results := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		results = append(results, map[string]any{
			"entryId": row.EntryID, "format": row.Format, "slot": row.Slot, "divisionId": row.DivisionID,
			"average": row.Average, "multipleDivisions": row.MultipleDivisions,
		})
	}
	levelIDs := make([]map[string]string, 0, len(config.Levels))
	for _, level := range config.Levels {
		levelIDs = append(levelIDs, map[string]string{"id": level.ID})
	}
	return map[string]any{
		"rows": results, "levels": levelIDs, "levelPoints": config.LevelPoints,
		"divisionLimits": config.DivisionLimits, "multiDivisionMultiplier": config.MultiDivisionMultiplier,
	}
}

func assessmentMatchPhone(value string) string {
	phone := onlyDigits(value)
	switch {
	case len(phone) == 13 && strings.HasPrefix(phone, "0066"):
		phone = "0" + phone[4:]
	case len(phone) == 11 && strings.HasPrefix(phone, "66"):
		phone = "0" + phone[2:]
	}
	if len(phone) != 10 || !strings.HasPrefix(phone, "0") {
		return ""
	}
	return phone
}

func (a *app) serveAssessmentPhoto(w http.ResponseWriter, r *http.Request, adminID, tid string, public bool) {
	params := r.URL.Query()
	slot, err := strconv.Atoi(params.Get("photoSlot"))
	if err != nil || (slot != 1 && slot != 2) {
		http.NotFound(w, r)
		return
	}
	query := `select ` + assessmentPhotoSource + ` from tournament_entries e cross join (select $4::int as slot) selected
		where e.admin_id=$1 and e.tournament_id=$2 and e.id=$3 and (slot=1 or e.format='doubles') and ` + assessmentEntryEligibility
	if public {
		query += ` and ` + assessmentPublicEligibility + ` and ` + assessmentPublicPhotoEligibility
	}
	var source sql.NullString
	if err := a.db.QueryRowContext(r.Context(), query, adminID, tid, params.Get("photoEntryId"), slot).Scan(&source); err != nil || !source.Valid {
		http.NotFound(w, r)
		return
	}
	if target, err := url.Parse(source.String); err == nil && (target.Scheme == "https" || target.Scheme == "http") && target.Hostname() != "" && target.User == nil {
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Location", target.String())
		w.WriteHeader(http.StatusFound)
		return
	}
	a.serveTournamentEntryMedia(w, r, adminID, tid, source.String, "player_photo")
}

func validAssessmentOptions(options []assessmentOption) bool {
	if len(options) > 40 {
		return false
	}
	seen := map[string]bool{}
	for i := range options {
		item := &options[i]
		item.Name = strings.TrimSpace(item.Name)
		if item.ID == "" || len(item.ID) > 64 || item.Name == "" || len(item.Name) > 240 || seen[item.ID] {
			return false
		}
		seen[item.ID] = true
	}
	return true
}

const assessmentPointsMax = (1 << 52) - 1 // Keep the sum of two scores exact in JavaScript.

func validAssessmentPoints(levels []assessmentOption, points map[string]int64) bool {
	var last int64
	configured := 0
	for i, level := range levels {
		value := int64(i + 1)
		if custom, ok := points[level.ID]; ok {
			value = custom
			configured++
		}
		if value <= last || value > assessmentPointsMax {
			return false
		}
		last = value
	}
	return configured == len(points)
}

func validAssessmentLimits(divisions []assessmentDivision, limits, previous map[string]map[string]int64) bool {
	open := make(map[string][]string, len(divisions))
	for _, division := range divisions {
		open[division.ID] = division.Formats
	}
	for id, formats := range limits {
		for format, value := range formats {
			if value <= 0 || value > 2*assessmentPointsMax || (format != "singles" && format != "doubles") {
				return false
			}
			if !slices.Contains(open[id], format) && previous[id][format] != value {
				return false
			}
		}
	}
	return true
}

func (a *app) saveAssessmentConfig(w http.ResponseWriter, r *http.Request, tx *sql.Tx, p tournamentPrincipal, tid string, previous assessmentConfig, version int64) {
	var body struct {
		Config  assessmentConfig `json:"config"`
		Version int64            `json:"version"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&body) != nil ||
		!validAssessmentOptions(body.Config.Levels) || !validAssessmentOptions(body.Config.Evaluators) {
		writeJSON(w, 400, map[string]string{"error": "รายการระดับมือหรือผู้ประเมินไม่ถูกต้อง"})
		return
	}
	if version != body.Version {
		writeJSON(w, 409, map[string]string{"error": "การตั้งค่าเปลี่ยนแล้ว กรุณาโหลดข้อมูลใหม่"})
		return
	}
	next := body.Config
	ctx := r.Context()
	if next.MultiDivisionMultiplier == nil {
		next.MultiDivisionMultiplier = previous.MultiDivisionMultiplier
	} else {
		value := *next.MultiDivisionMultiplier
		scaled := value * 100
		if value < 0.01 || value > 1 || math.Abs(scaled-math.Round(scaled)) > 1e-8 {
			writeJSON(w, 400, map[string]string{"error": "ตัวคูณลงหลายมือต้องอยู่ระหว่าง 0.01 ถึง 1.00 และมีทศนิยมไม่เกิน 2 ตำแหน่ง"})
			return
		}
	}
	if next.LevelPoints == nil {
		next.LevelPoints = make(map[string]int64)
		for _, level := range next.Levels {
			if points, exists := previous.LevelPoints[level.ID]; exists {
				next.LevelPoints[level.ID] = points
			}
		}
	}
	if !validAssessmentPoints(next.Levels, next.LevelPoints) {
		writeJSON(w, 400, map[string]string{"error": "คะแนนประจำระดับมือต้องเป็นจำนวนเต็มบวกและเรียงจากต่ำไปสูง"})
		return
	}
	if next.DivisionLimits == nil {
		next.DivisionLimits = previous.DivisionLimits
	} else {
		divisions, err := assessmentOpenDivisions(ctx, tx, p.AdminID, tid)
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": "โหลดระดับมือที่เปิดรับสมัครไม่สำเร็จ"})
			return
		}
		if !validAssessmentLimits(divisions, next.DivisionLimits, previous.DivisionLimits) {
			writeJSON(w, 400, map[string]string{"error": "เพดานต้องเป็นจำนวนเต็มบวกและตรงกับระดับมือและประเภทที่เปิดรับสมัคร"})
			return
		}
	}
	if !next.Public {
		next.Anonymous = false
	}
	levels, evaluators := []string{}, []string{}
	for i := range next.Levels {
		next.Levels[i].Key = ""
		levels = append(levels, next.Levels[i].ID)
	}
	for i := range next.Evaluators {
		item := &next.Evaluators[i]
		item.Key = ""
		if next.Anonymous {
			for _, prior := range previous.Evaluators {
				if prior.ID == item.ID {
					item.Key = prior.Key
					break
				}
			}
			if item.Key == "" {
				item.Key = randHex(24)
			}
		}
		evaluators = append(evaluators, item.ID)
	}
	var used bool
	err := tx.QueryRowContext(ctx, `select exists(select 1 from tournament_assessment_scores where admin_id=$1 and tournament_id=$2
		and (not(level_id=any($3::text[])) or not(evaluator_id=any($4::text[]))))`, p.AdminID, tid, levels, evaluators).Scan(&used)
	if err == nil && used {
		writeJSON(w, 409, map[string]string{"error": "ระดับมือหรือผู้ประเมินนี้มีคะแนนแล้ว กรุณาปิดการใช้งาน"})
		return
	}
	if err == nil {
		raw, _ := json.Marshal(next)
		_, err = tx.ExecContext(ctx, `insert into tournament_assessment_settings(tournament_id,admin_id,config)
			values($1,$2,$3) on conflict(tournament_id) do update set config=excluded.config,version=tournament_assessment_settings.version+1
			where tournament_assessment_settings.admin_id=$2`, tid, p.AdminID, raw)
	}
	if err == nil {
		err = insertTournamentRealtimeEventTx(ctx, tx, p.AdminID, tid, "", "assessment_update", struct{}{})
	}
	if err != nil || tx.Commit() != nil {
		writeJSON(w, 500, map[string]string{"error": "บันทึกการตั้งค่าไม่สำเร็จ"})
		return
	}
	writeJSON(w, 200, map[string]string{"status": "ok"})
}

func (a *app) saveAssessmentScore(w http.ResponseWriter, r *http.Request, tx *sql.Tx, p tournamentPrincipal, tid string, config assessmentConfig, public bool) {
	var body struct {
		EntryID     string `json:"entryId"`
		Slot        int    `json:"slot"`
		EvaluatorID string `json:"evaluatorId"`
		LevelID     string `json:"levelId"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&body) != nil || (body.Slot != 1 && body.Slot != 2) {
		writeJSON(w, 400, map[string]string{"error": "ข้อมูลคะแนนไม่ถูกต้อง"})
		return
	}
	editor := assessmentEditor(config, r.Header.Get("X-Assessment-Key"))
	if public && (editor == "" || editor != body.EvaluatorID) {
		writeJSON(w, 403, map[string]string{"error": "ลิงก์นี้ไม่มีสิทธิ์ลงคะแนนในคอลัมน์นี้"})
		return
	}
	activeEvaluator := slices.ContainsFunc(config.Evaluators, func(v assessmentOption) bool { return v.ID == body.EvaluatorID && !v.Inactive })
	activeLevel := body.LevelID == "" || slices.ContainsFunc(config.Levels, func(v assessmentOption) bool { return v.ID == body.LevelID && !v.Inactive })
	if !activeEvaluator || !activeLevel {
		writeJSON(w, 409, map[string]string{"error": "ระดับมือหรือผู้ประเมินไม่เปิดใช้งาน"})
		return
	}
	ctx := r.Context()
	query := `select exists(select 1 from tournament_entries e cross join (select $4::int as slot) as selected
		where e.admin_id=$1 and e.tournament_id=$2 and e.id=$3 and (slot=1 or e.format='doubles') and ` + assessmentEntryEligibility
	if public {
		query += " and " + assessmentPublicEligibility
	}
	var allowed bool
	err := tx.QueryRowContext(ctx, query+" for share of e)", p.AdminID, tid, body.EntryID, body.Slot).Scan(&allowed)
	if err == nil && !allowed {
		writeJSON(w, 404, map[string]string{"error": "ไม่พบใบสมัครที่ลงคะแนนได้"})
		return
	}
	if err == nil && body.LevelID == "" {
		_, err = tx.ExecContext(ctx, `delete from tournament_assessment_scores where tournament_id=$1 and admin_id=$2 and entry_id=$3 and slot=$4 and evaluator_id=$5`,
			tid, p.AdminID, body.EntryID, body.Slot, body.EvaluatorID)
	} else if err == nil {
		_, err = tx.ExecContext(ctx, `insert into tournament_assessment_scores(tournament_id,admin_id,entry_id,slot,evaluator_id,level_id)
			values($1,$2,$3,$4,$5,$6) on conflict(tournament_id,entry_id,slot,evaluator_id)
			do update set level_id=excluded.level_id,updated_at=now() where tournament_assessment_scores.admin_id=$2`,
			tid, p.AdminID, body.EntryID, body.Slot, body.EvaluatorID, body.LevelID)
	}
	var scores map[string]string
	if err == nil {
		var raw []byte
		err = tx.QueryRowContext(ctx, `select coalesce(jsonb_object_agg(evaluator_id,level_id),'{}')
			from tournament_assessment_scores where tournament_id=$1 and admin_id=$2 and entry_id=$3 and slot=$4`,
			tid, p.AdminID, body.EntryID, body.Slot).Scan(&raw)
		if err == nil {
			err = json.Unmarshal(raw, &scores)
		}
	}
	if err == nil {
		err = insertTournamentRealtimeEventTx(ctx, tx, p.AdminID, tid, "", "assessment_update", struct{}{})
	}
	if err != nil || tx.Commit() != nil {
		writeJSON(w, 500, map[string]string{"error": "บันทึกคะแนนไม่สำเร็จ"})
		return
	}
	if public {
		p.ActorID = body.EvaluatorID
		p.Name = "ผู้ประเมินผ่านลิงก์"
	}
	a.tournamentAuditWithIP(ctx, p, tid, "ASSESSMENT_SCORE", "entry", body.EntryID, "",
		map[string]any{"slot": body.Slot, "evaluatorId": body.EvaluatorID, "levelId": body.LevelID}, clientIP(r))
	writeJSON(w, 200, map[string]any{"status": "ok", "scores": scores, "average": completeAssessmentAverage(config, scores)})
}
