package main

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestBookingSettingsPreserveSlipOKCredentialsPostgres(t *testing.T) {
	dsn := os.Getenv("LIVEMATCH_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set LIVEMATCH_TEST_DATABASE_URL for booking settings integration")
	}
	t.Setenv("APP_ENCRYPTION_KEY", strings.Repeat("q", 32))
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	id := "qa-settings-credentials-" + randHex(6)
	if _, err = db.Exec("insert into admin_users(id,email,name,password_hash) values($1,$1||'@test.invalid','QA','unused')", id); err != nil {
		t.Fatal(err)
	}
	defer db.Exec("delete from admin_users where id=$1", id)
	a := &app{db: db}
	save := func(extra string) {
		t.Helper()
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodPut, "/api/admin/booking/settings?configurationScope=full",
			strings.NewReader(`{"openTime":"16:00","closeTime":"22:00","intervalMinutes":60,"blockDurationMinutes":60,"slipOKEnabled":true,"slipOKBranchId":"1234","slipOKLimitEnabled":true,"slipOKMonthlyCap":20`+extra+`}`))
		a.saveBookingSettings(w, r, adminUser{ID: id})
		if w.Code != http.StatusOK {
			t.Fatalf("save settings: %d %s", w.Code, w.Body.String())
		}
	}
	save(`,"slipOKApiKey":"qa-only-test-key"`)
	if settings := a.bookingSlipOKSettings(t.Context(), id); !settings.Enabled || settings.APIKey != "qa-only-test-key" || !settings.ready() {
		t.Fatal("Auto Slip credentials were not saved correctly")
	}
	// A subsequent save with a blank API key keeps the configured credential.
	save(`,"slipOKApiKey":"","showBookerName":false`)
	if settings := a.bookingSlipOKSettings(t.Context(), id); !settings.Enabled || settings.APIKey != "qa-only-test-key" {
		t.Fatal("saving another setting did not preserve the configured credential")
	}
}
