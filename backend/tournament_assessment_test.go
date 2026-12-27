package main

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestTournamentAssessmentPostgres(t *testing.T) {
	dsn := os.Getenv("LIVEMATCH_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set LIVEMATCH_TEST_DATABASE_URL for assessment integration")
	}
	ctx := t.Context()
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a := &app{db: db}
	if err = a.migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if err = a.migrateTournament(ctx); err != nil {
		t.Fatal(err)
	}
	if err = a.migrateMediaSchema(ctx); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MEDIA_STORAGE_DIR", t.TempDir())
	id := "assessment-test-" + randHex(6)
	tid, other, entry, staff, umpire := id+"-t", id+"-other", id+"-e", id+"-s", id+"-u"
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`insert into admin_users(id,email,name,password_hash,pos_admin_number) values($1,$1||'@test.invalid','Owner','unused',nextval('pos_admin_number_seq'))`, id)
	defer db.ExecContext(ctx, `delete from admin_users where id=$1`, id)
	defer db.ExecContext(ctx, `delete from media_files where owner_scope=$1`, id)
	exec(`insert into admin_features(admin_id,tournament_enabled) values($1,true) on conflict(admin_id) do update set tournament_enabled=true`, id)
	for _, item := range []string{tid, other} {
		exec(`insert into tournaments(id,admin_id,name,public_token_hash) values($1,$2,'Tournament',$3)`, item, id, tournamentSecretDigest(item))
	}
	exec(`insert into tournament_staff(id,admin_id,staff_number,name,role,pin_hash) values($1,$2,$1,'Manager','tournament_admin','unused')`, staff, id)
	exec(`insert into tournament_officials(id,tournament_id,admin_id,code,first_name) values($1,$2,$3,'U-01','Director')`, umpire, tid, id)
	if err = insertAuthSessionWithPersistence(ctx, db, tournamentStaffSessionKind, staff, staff, true); err != nil {
		t.Fatal(err)
	}
	if err = insertAuthSessionWithPersistence(ctx, db, tournamentDirectorSessionKind, umpire, umpire, true); err != nil {
		t.Fatal(err)
	}
	exec(`insert into tournament_divisions(id,tournament_id,admin_id,code,name_th,format) values($1,$2,$3,'BG','ระดับ BG','doubles')`, id+"-division", tid, id)
	exec(`insert into tournament_entries(id,tournament_id,admin_id,division_id,registration_code,verification_code_hash,team_name,format,payload)
		values($1,$2,$3,$4,'CODE','hash','Team','doubles','{"members":[{"firstName":"First","pdpaConsent":true,"phone":"SECRET"},{"firstName":"Second","nickname":"Nickname","pdpaConsent":true}]}')`, entry, tid, id, id+"-division")
	const legacyPhoto = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAIAAAACCAYAAABytg0kAAAAEUlEQVR4nGJigAI4AxAAAP//AEgABdCvTH4AAAAASUVORK5CYII="
	rawPhoto, err := decodeDataURL(legacyPhoto)
	if err != nil {
		t.Fatal(err)
	}
	storedPhoto, err := writeMediaImage(ctx, db, id, "tournament_portrait", rawPhoto, false)
	if err != nil {
		t.Fatal(err)
	}
	exec(`update tournament_entries set payload=jsonb_set(payload||jsonb_build_object('pdpaConsent',true,'photoUrl',$2::text),
		'{members,1,photoUrl}',to_jsonb($3::text)) where id=$1`, entry, legacyPhoto, storedPhoto)

	call := func(method, path, body string, kind authSessionKind, token, key string, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		if token != "" {
			r.AddCookie(&http.Cookie{Name: authCookieName(kind), Value: token})
		}
		r.Header.Set("X-Assessment-Key", key)
		w := httptest.NewRecorder()
		switch {
		case strings.HasPrefix(path, "/api/public-tournament/"):
			a.handlePublicTournamentRoutes(w, r)
		case strings.HasPrefix(path, "/api/auth/"):
			a.handleAuthRoutes(w, r)
		default:
			a.handleTournamentRoutes(w, r)
		}
		if w.Code != want {
			t.Fatalf("%s %s: got %d, want %d: %s", method, path, w.Code, want, w.Body.String())
		}
		return w
	}
	managerPath := "/api/tournament/assessment?tournamentId=" + tid
	directorPath := "/api/auth/tournament/director/assessment"
	publicPath := "/api/public-tournament/assessment?token=" + tid
	photoQuery := "photoEntryId=" + entry + "&photoSlot="
	call("GET", publicPath+"&"+photoQuery+"1", "", "", "", "", 404)
	call("GET", publicPath, "", "", "", "", 404)
	config := `{"version":0,"config":{"public":true,"anonymous":true,"levels":[{"id":"low","name":"Low"},{"id":"high","name":"High"}],"evaluators":[{"id":"one","name":"One"},{"id":"two","name":"Two"}]}}`
	call("PUT", managerPath, config, tournamentStaffSessionKind, staff, "", 200)
	manager := call("GET", managerPath, "", tournamentStaffSessionKind, staff, "", 200)
	var managed struct{ Config assessmentConfig }
	if err = json.Unmarshal(manager.Body.Bytes(), &managed); err != nil || len(managed.Config.Evaluators) != 2 || managed.Config.Evaluators[0].Key == "" {
		t.Fatalf("evaluator config missing keys: %s, %v", manager.Body.String(), err)
	}
	key := managed.Config.Evaluators[0].Key
	public := call("GET", publicPath, "", "", "", "", 200)
	if strings.Contains(public.Body.String(), key) || strings.Contains(public.Body.String(), "SECRET") || strings.Contains(public.Body.String(), legacyPhoto) || strings.Contains(public.Body.String(), storedPhoto) {
		t.Fatalf("public response exposes private data: %s", public.Body.String())
	}
	call("GET", directorPath+"?tournamentId="+other, "", tournamentDirectorSessionKind, umpire, "", 403)
	call("PUT", directorPath, config, tournamentDirectorSessionKind, umpire, "", 403)
	score := func(slot int, evaluator, level string) string {
		body, _ := json.Marshal(map[string]any{"entryId": entry, "slot": slot, "evaluatorId": evaluator, "levelId": level})
		return string(body)
	}
	call("PATCH", publicPath, score(1, "two", "high"), "", "", key, 403)
	call("PATCH", publicPath, score(1, "one", "low"), "", "", "", 403)
	call("PATCH", publicPath, score(1, "one", "low"), "", "", key, 200)
	saved := call("PATCH", directorPath, score(1, "two", "high"), tournamentDirectorSessionKind, umpire, "", 200)
	var update assessmentRow
	if err := json.Unmarshal(saved.Body.Bytes(), &update); err != nil || update.Average != "high" || update.Scores["one"] != "low" || update.Scores["two"] != "high" {
		t.Fatalf("incorrect scores returned after save: %s (%v)", saved.Body.String(), err)
	}
	call("PATCH", directorPath, score(2, "two", "low"), tournamentDirectorSessionKind, umpire, "", 200)
	read := func(response *httptest.ResponseRecorder) []assessmentRow {
		t.Helper()
		var result struct{ Rows []assessmentRow }
		if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result.Rows
	}
	rows := read(call("GET", publicPath, "", "", "", "", 200))
	if len(rows) != 2 || rows[0].Format != "doubles" || rows[0].Average != "high" || rows[1].Average != "" || rows[1].Nickname != "Nickname" || rows[0].DivisionID != id+"-division" || rows[1].DivisionName != "ระดับ BG" {
		t.Fatalf("incomplete evaluator scores should suppress the second player average: %+v", rows)
	}
	call("PATCH", publicPath, score(2, "one", "low"), "", "", key, 200)
	rows = read(call("GET", publicPath, "", "", "", "", 200))
	if len(rows) != 2 || rows[0].Average != "high" || rows[1].Average != "low" {
		t.Fatalf("completed evaluator scores should expose both averages: %+v", rows)
	}
	if rows[0].HasPhoto || rows[1].HasPhoto {
		t.Fatalf("photos exposed with public roster disabled: %+v", rows)
	}
	call("GET", publicPath+"&"+photoQuery+"1", "", "", "", "", 404)
	privateRows := read(call("GET", directorPath, "", tournamentDirectorSessionKind, umpire, "", 200))
	if len(privateRows) != 2 || !privateRows[0].HasPhoto || !privateRows[1].HasPhoto {
		t.Fatalf("the director cannot find each athlete's photo: %+v", privateRows)
	}
	for _, slot := range []string{"1", "2"} {
		w := call("GET", directorPath+"?"+photoQuery+slot, "", tournamentDirectorSessionKind, umpire, "", 200)
		if w.Header().Get("Content-Type") != "image/png" || w.Body.String() != string(rawPhoto) {
			t.Fatalf("incorrect image for slot %s", slot)
		}
	}
	call("GET", directorPath+"?tournamentId="+other+"&"+photoQuery+"1", "", tournamentDirectorSessionKind, umpire, "", 403)
	exec(`update tournaments set settings='{"publicViewConfig":{"enabled":true}}' where id=$1`, tid)
	call("GET", publicPath+"&"+photoQuery+"2", "", "", "", "", 200)
	exec(`update tournament_entries set payload=jsonb_set(payload,'{members,1,pdpaConsent}','false') where id=$1`, entry)
	call("GET", publicPath+"&"+photoQuery+"1", "", "", "", "", 200)
	call("GET", publicPath+"&"+photoQuery+"2", "", "", "", "", 404)
	exec(`update tournament_entries set document_status='rejected' where id=$1`, entry)
	call("GET", directorPath+"?"+photoQuery+"1", "", tournamentDirectorSessionKind, umpire, "", 404)
	if rows = read(call("GET", managerPath, "", tournamentStaffSessionKind, staff, "", 200)); len(rows) != 0 {
		t.Fatalf("rejected athletes appeared in manager list: %+v", rows)
	}
	if rows = read(call("GET", directorPath, "", tournamentDirectorSessionKind, umpire, "", 200)); len(rows) != 0 {
		t.Fatalf("rejected athletes appeared in director list: %+v", rows)
	}
	if rows = read(call("GET", publicPath, "", "", "", "", 200)); len(rows) != 0 {
		t.Fatalf("rejected athletes appeared in public list: %+v", rows)
	}
	call("PATCH", directorPath, score(1, "one", "high"), tournamentDirectorSessionKind, umpire, "", 404)
	exec(`update tournament_entries set document_status='pending',withdrawn_at=now() where id=$1`, entry)
	if rows = read(call("GET", publicPath, "", "", "", "", 200)); len(rows) != 0 {
		t.Fatalf("withdrawn athletes leaked: %+v", rows)
	}
	if rows = read(call("GET", directorPath, "", tournamentDirectorSessionKind, umpire, "", 200)); len(rows) != 0 {
		t.Fatalf("withdrawn athletes appeared in director list: %+v", rows)
	}
	call("PATCH", publicPath, score(1, "one", "high"), "", "", key, 404)
	call("PUT", managerPath, strings.Replace(strings.Replace(config, `"version":0`, `"version":1`, 1), `"anonymous":true`, `"anonymous":false`, 1), tournamentStaffSessionKind, staff, "", 200)
	call("PATCH", publicPath, score(1, "one", "high"), "", "", key, 403)

	divisionID := id + "-division"
	exec(`update tournaments set settings=settings||jsonb_build_object('divisions',jsonb_build_array(
		jsonb_build_object('id',$2::text,'nameTh','BG','enabled',true,'formats',jsonb_build_array('singles','doubles')),
		jsonb_build_object('id','division-off','enabled',false,'formats',jsonb_build_array('doubles')))) where id=$1`, tid, divisionID)
	manager = call("GET", managerPath, "", tournamentStaffSessionKind, staff, "", 200)
	var settings struct {
		Config    assessmentConfig
		Divisions []assessmentDivision
	}
	if err := json.Unmarshal(manager.Body.Bytes(), &settings); err != nil || len(settings.Divisions) != 1 || settings.Divisions[0].ID != divisionID || len(settings.Divisions[0].Formats) != 2 {
		t.Fatalf("assessment settings did not expose the open division: %s (%v)", manager.Body.String(), err)
	}
	settings.Config.LevelPoints = map[string]int64{"low": 2, "high": 5}
	settings.Config.DivisionLimits = map[string]map[string]int64{divisionID: {"singles": 4, "doubles": 8}}
	marshalConfig := func(version int) string {
		raw, err := json.Marshal(map[string]any{"version": version, "config": settings.Config})
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	call("PUT", managerPath, marshalConfig(2), tournamentStaffSessionKind, staff, "", 200)
	settings.Config.LevelPoints["high"] = 1
	call("PUT", managerPath, marshalConfig(3), tournamentStaffSessionKind, staff, "", 400)
	settings.Config.LevelPoints["high"] = 5
	settings.Config.DivisionLimits["division-off"] = map[string]int64{"doubles": 7}
	call("PUT", managerPath, marshalConfig(3), tournamentStaffSessionKind, staff, "", 400)
	// A save by a client that still omits the new fields preserves the configured points and limits.
	settings.Config.LevelPoints = nil
	settings.Config.DivisionLimits = nil
	call("PUT", managerPath, marshalConfig(3), tournamentStaffSessionKind, staff, "", 200)
	public = call("GET", publicPath, "", "", "", "", 200)
	var publicSettings struct{ Config assessmentConfig }
	if err := json.Unmarshal(public.Body.Bytes(), &publicSettings); err != nil || publicSettings.Config.LevelPoints["high"] != 5 ||
		publicSettings.Config.DivisionLimits[divisionID]["singles"] != 4 || publicSettings.Config.DivisionLimits[divisionID]["doubles"] != 8 {
		t.Fatalf("public results configuration is missing: %s (%v)", public.Body.String(), err)
	}

	settings.Config.MultiDivisionMultiplier = new(float64)
	*settings.Config.MultiDivisionMultiplier = 0.605
	call("PUT", managerPath, marshalConfig(4), tournamentStaffSessionKind, staff, "", 400)
	*settings.Config.MultiDivisionMultiplier = 0.75
	call("PUT", managerPath, marshalConfig(4), tournamentStaffSessionKind, staff, "", 200)
	settings.Config.MultiDivisionMultiplier = nil
	call("PUT", managerPath, marshalConfig(5), tournamentStaffSessionKind, staff, "", 200)

	otherDivision := id + "-division-2"
	exec(`insert into tournament_divisions(id,tournament_id,admin_id,code,name_th,format) values($1,$2,$3,'N','ระดับ N','singles')`, otherDivision, tid, id)
	exec(`insert into tournament_entries(id,tournament_id,admin_id,division_id,registration_code,verification_code_hash,team_name,format,payload)
		values($1,$2,$3,$4,'MULTI-1','hash','Pair','doubles',
			'{"members":[{"firstName":"Unrelated","phone":"0877777777","pdpaConsent":true},{"firstName":"First spelling","phone":"0812345678","pdpaConsent":true}]}'),
		($5,$2,$3,$4,'MULTI-2','hash','Same division','singles','{"firstName":"Different spelling","phone":"081-234-5678","pdpaConsent":true}'),
		($6,$2,$3,$7,'MULTI-3','hash','Different division','singles','{"firstName":"Another spelling","phone":"+66 81 234 5678","pdpaConsent":true}'),
		($8,$2,$3,$7,'MULTI-4','hash','Excluded','singles','{"firstName":"Unrelated","phone":"0877777777","pdpaConsent":true}')`,
		id+"-m1", tid, id, divisionID, id+"-m2", id+"-m3", otherDivision, id+"-m4")
	exec(`update tournament_entries set document_status='rejected' where id=$1`, id+"-m4")
	public = call("GET", publicPath, "", "", "", "", 200)
	if strings.Contains(public.Body.String(), "0812345678") || strings.Contains(public.Body.String(), "0877777777") || strings.Contains(public.Body.String(), "+66") {
		t.Fatalf("assessment returned private phone numbers: %s", public.Body.String())
	}
	rows = read(public)
	flags := map[string]bool{}
	for _, row := range rows {
		flags[row.Name] = row.MultipleDivisions
	}
	if len(rows) != 4 || flags["Unrelated"] || !flags["First spelling"] || !flags["Different spelling"] || !flags["Another spelling"] {
		t.Fatalf("incorrect multi-division matches: %+v", rows)
	}
	registrationsPath := "/api/tournament/registrations?kind=players&view=summary&search=MULTI-1&pageSize=1&tournamentId=" + tid
	withoutAssessment := call("GET", registrationsPath, "", tournamentStaffSessionKind, staff, "", 200)
	if strings.Contains(withoutAssessment.Body.String(), `"assessment":`) {
		t.Fatalf("assessment data was returned on a regular registrations request: %s", withoutAssessment.Body.String())
	}
	for _, slot := range []int{1, 2} {
		body, _ := json.Marshal(map[string]any{"entryId": id + "-m1", "slot": slot, "evaluatorId": "one", "levelId": "high"})
		call("PATCH", directorPath, string(body), tournamentDirectorSessionKind, umpire, "", 200)
	}
	approval := call("GET", registrationsPath+"&withAssessment=true", "", tournamentStaffSessionKind, staff, "", 200)
	var approvalPage struct {
		Assessment struct {
			Rows                    []assessmentRow
			MultiDivisionMultiplier float64
		}
		Items []struct{ DocumentStatus string }
	}
	if err := json.Unmarshal(approval.Body.Bytes(), &approvalPage); err != nil ||
		len(approvalPage.Items) != 1 || approvalPage.Items[0].DocumentStatus != "pending" ||
		len(approvalPage.Assessment.Rows) != 2 || approvalPage.Assessment.MultiDivisionMultiplier != 0.75 {
		t.Fatalf("approval page must include results only for its own rows and keep manual status: %s (%v)", approval.Body.String(), err)
	}
	for index, row := range approvalPage.Assessment.Rows {
		if row.EntryID != id+"-m1" || row.Average != "" || row.MultipleDivisions != (index == 1) {
			t.Fatalf("incorrect approval result input: %+v", row)
		}
	}
	// All active evaluators must finish both athletes before a team result is available.
	for _, slot := range []int{1, 2} {
		body, _ := json.Marshal(map[string]any{"entryId": id + "-m1", "slot": slot, "evaluatorId": "two", "levelId": "high"})
		call("PATCH", directorPath, string(body), tournamentDirectorSessionKind, umpire, "", 200)
		approval = call("GET", registrationsPath+"&withAssessment=true", "", tournamentStaffSessionKind, staff, "", 200)
		if err := json.Unmarshal(approval.Body.Bytes(), &approvalPage); err != nil || len(approvalPage.Assessment.Rows) != 2 {
			t.Fatalf("assessment refresh incomplete: %s (%v)", approval.Body.String(), err)
		}
		if approvalPage.Assessment.Rows[0].Average != "high" || (slot == 1 && approvalPage.Assessment.Rows[1].Average != "") || (slot == 2 && approvalPage.Assessment.Rows[1].Average != "high") {
			t.Fatalf("team readiness did not reflect each evaluator: %+v", approvalPage.Assessment.Rows)
		}
	}
	if strings.Contains(approval.Body.String(), "0877777777") || strings.Contains(approval.Body.String(), `"evaluators":`) {
		t.Fatalf("assessment exposed unnecessary data in the approval list: %s", approval.Body.String())
	}
	var assessmentEvents int
	if err := db.QueryRowContext(ctx, `select count(*) from tournament_realtime_events
		where admin_id=$1 and tournament_id=$2 and event_type='assessment_update' and payload='{}'`, id, tid).Scan(&assessmentEvents); err != nil || assessmentEvents < 2 {
		t.Fatalf("assessment changes did not publish scoped refresh events: %d (%v)", assessmentEvents, err)
	}
	for _, exclusion := range []struct {
		status    string
		withdrawn bool
	}{
		{status: "rejected"},
		{status: "approved", withdrawn: true},
	} {
		exec(`update tournament_entries set document_status=$2,withdrawn_at=case when $3 then now() else null end where id=$1`,
			id+"-m3", exclusion.status, exclusion.withdrawn)
		for _, response := range []*httptest.ResponseRecorder{
			call("GET", managerPath, "", tournamentStaffSessionKind, staff, "", 200),
			call("GET", publicPath, "", "", "", "", 200),
		} {
			for _, row := range read(response) {
				if row.MultipleDivisions {
					t.Fatalf("excluded registration changed the score (status=%s, withdrawn=%t): %+v", exclusion.status, exclusion.withdrawn, row)
				}
			}
		}
	}
	if err := json.Unmarshal(public.Body.Bytes(), &publicSettings); err != nil || publicSettings.Config.MultiDivisionMultiplier == nil || *publicSettings.Config.MultiDivisionMultiplier != 0.75 {
		t.Fatalf("saved multiplier was not preserved: %s (%v)", public.Body.String(), err)
	}
}
