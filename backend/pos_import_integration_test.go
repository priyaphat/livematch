package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func TestPOSExcelImportTransaction(t *testing.T) {
	dsn := os.Getenv("LIVEMATCH_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires QA PostgreSQL")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := t.Context()
	a := &app{db: db}
	id := "pos-import-test-" + randHex(6)
	other := id + "-other"
	for _, admin := range []string{id, other} {
		if _, err = db.ExecContext(ctx, `insert into admin_users(id,email,name,password_hash,verified_at) values($1,$1||'@test.invalid','QA','unused',now())`, admin); err != nil {
			t.Fatal(err)
		}
		defer db.ExecContext(ctx, `delete from admin_users where id=$1`, admin)
	}
	owner := adminUser{ID: id, POSRole: "owner", POSPermissions: allPOSPermissions()}
	otherOwner := owner
	otherOwner.ID = other
	call := func(user adminUser, rows ...posImportRow) *httptest.ResponseRecorder {
		t.Helper()
		body, _ := json.Marshal(map[string]any{"rows": rows})
		r := httptest.NewRequest(http.MethodPost, "/api/admin/pos/products/import", bytes.NewReader(body))
		w := httptest.NewRecorder()
		a.importPOSProducts(w, r, user)
		return w
	}
	initial := posImportRow{Row: 2, Barcode: "Ab001", Name: "Initial", Category: "QA", Unit: "ชิ้น", Quantity: 7, PriceSatang: 1050, CostSatang: 375}
	if w := call(owner, initial); w.Code != 200 {
		t.Fatalf("create %d %s", w.Code, w.Body.String())
	}
	if w := call(otherOwner, initial); w.Code != 200 {
		t.Fatalf("other tenant %d %s", w.Code, w.Body.String())
	}
	list, err := a.listPOSProducts(ctx, id)
	if err != nil || len(list) != 1 {
		t.Fatal(err, list)
	}
	existing := list[0]
	if _, err = db.ExecContext(ctx, `update pos_products set secondary_stock_quantity=3 where id=$1 and admin_id=$2`, existing.ID, id); err != nil {
		t.Fatal(err)
	}
	update := initial
	update.Barcode = "ab001"
	update.Name = "Updated"
	update.Quantity = 100
	update.CostSatang = 415
	update.Expected = &existing
	if w := call(owner, update); w.Code != 200 {
		t.Fatalf("update %d %s", w.Code, w.Body.String())
	}
	var primary, secondary int
	var cost int64
	var name string
	if err = db.QueryRowContext(ctx, `select stock_quantity,secondary_stock_quantity,cost_satang,name from pos_products where id=$1 and admin_id=$2`, existing.ID, id).Scan(&primary, &secondary, &cost, &name); err != nil || primary != 7 || secondary != 3 || cost != 415 || name != "Updated" {
		t.Fatalf("update mutated wrong fields: %d %d %d %s %v", primary, secondary, cost, name, err)
	}
	newRow := initial
	newRow.Barcode = "new-rollback"
	newRow.Name = "Should rollback"
	if w := call(owner, newRow, update); w.Code != 409 {
		t.Fatalf("stale preview %d %s", w.Code, w.Body.String())
	}
	var count int
	if err = db.QueryRowContext(ctx, `select count(*) from pos_products where admin_id=$1 and barcode='new-rollback'`, id).Scan(&count); err != nil || count != 0 {
		t.Fatal("transaction failed to roll back", count, err)
	}
	if w := call(owner, initial); w.Code != 409 {
		t.Fatalf("duplicate replay %d", w.Code)
	}
	if err = db.QueryRowContext(ctx, `select name from pos_products where admin_id=$1 and lower(barcode)='ab001'`, other).Scan(&name); err != nil || name != "Initial" {
		t.Fatal("cross tenant update", name, err)
	}
}
