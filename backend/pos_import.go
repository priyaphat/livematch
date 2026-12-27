package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

type posImportRow struct {
	Row         int               `json:"row"`
	Barcode     string            `json:"barcode"`
	Name        string            `json:"name"`
	Category    string            `json:"category"`
	Unit        string            `json:"unit"`
	Quantity    int               `json:"quantity"`
	CostSatang  int64             `json:"costSatang"`
	PriceSatang int64             `json:"priceSatang"`
	Expected    *posProductRecord `json:"expected,omitempty"`
}

func (a *app) importPOSCatalogValue(ctx context.Context, tx *sql.Tx, user adminUser, kind, name string) (string, error) {
	table := "pos_categories"
	if kind == "unit" {
		table = "pos_units"
	}
	var id, actual string
	err := tx.QueryRowContext(ctx, `select id,name from `+table+` where admin_id=$1 and lower(name)=lower($2)`, user.ID, name).Scan(&id, &actual)
	if errors.Is(err, sql.ErrNoRows) {
		id = kind + "-" + randHex(8)
		if _, err = tx.ExecContext(ctx, `insert into `+table+` (id,admin_id,name,active) values($1,$2,$3,true) on conflict (admin_id,lower(name)) do nothing`, id, user.ID, name); err != nil {
			return "", err
		}
		if err = tx.QueryRowContext(ctx, `select id,name from `+table+` where admin_id=$1 and lower(name)=lower($2)`, user.ID, name).Scan(&id, &actual); err != nil {
			return "", err
		}
	} else if err != nil {
		return "", err
	}
	if kind == "unit" {
		return actual, nil
	}
	return id, nil
}

func (a *app) importPOSProducts(w http.ResponseWriter, r *http.Request, user adminUser) {
	if !requirePOSPermission(w, user, "products") || !requirePOSPermission(w, user, "product_pricing") || !requirePOSPermission(w, user, "view_costs") {
		return
	}
	var body struct {
		Rows []posImportRow `json:"rows"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20)).Decode(&body) != nil || len(body.Rows) == 0 || len(body.Rows) > 2000 {
		writeJSON(w, 400, map[string]string{"error": "กรุณาระบุสินค้า 1–2,000 รายการ"})
		return
	}
	fail := func(status, row int, msg string) {
		writeJSON(w, status, map[string]any{"error": fmt.Sprintf("แถว %d: %s", row, msg), "row": row})
	}
	seen := map[string]bool{}
	for i := range body.Rows {
		x := &body.Rows[i]
		x.Barcode = strings.TrimSpace(x.Barcode)
		x.Name = strings.TrimSpace(x.Name)
		x.Category = strings.TrimSpace(x.Category)
		x.Unit = strings.TrimSpace(x.Unit)
		if x.Barcode == "" || len(x.Barcode) > 100 || x.Name == "" || len(x.Name) > 160 || x.Category == "" || len(x.Category) > 100 || x.Unit == "" || len(x.Unit) > 40 || x.Quantity < 0 || x.Quantity > 1000000 || x.CostSatang < 0 || x.CostSatang > 1000000000 || x.PriceSatang < 0 || x.PriceSatang > 1000000000 {
			fail(400, x.Row, "ข้อมูลสินค้าไม่ถูกต้อง")
			return
		}
		barcodeKey := strings.ToLower(x.Barcode)
		if seen[barcodeKey] {
			fail(400, x.Row, "บาร์โค้ดซ้ำในไฟล์")
			return
		}
		seen[barcodeKey] = true
		if x.Expected == nil && x.Category != "ค่าบริการ" && x.Quantity > 0 && (!hasPOSPermission(user, "stock") || !hasPOSPermission(user, "stock_adjust")) {
			fail(403, x.Row, "ไม่มีสิทธิ์เพิ่มสต็อก")
			return
		}
	}
	ctx := r.Context()
	settings, err := a.ensurePOSSettings(ctx, user.ID)
	if err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `select pg_advisory_xact_lock(hashtext($1))`, "pos-import:"+user.ID); err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	created, updated := 0, 0
	for _, x := range body.Rows {
		var previous posProductRecord
		err = tx.QueryRowContext(ctx, `select id,sku,category,name,price_satang,cost_satang,stock_quantity,secondary_stock_quantity,track_stock,low_stock_threshold,active,unit,units_per_pack,image_data,barcode,description,is_popular from pos_products where admin_id=$1 and lower(barcode)=lower($2) and deleted_at is null for update`, user.ID, x.Barcode).Scan(&previous.ID, &previous.SKU, &previous.Category, &previous.Name, &previous.PriceSatang, &previous.CostSatang, &previous.StockQuantity, &previous.SecondaryStockQuantity, &previous.TrackStock, &previous.LowStockThreshold, &previous.Active, &previous.Unit, &previous.UnitsPerPack, &previous.ImageData, &previous.Barcode, &previous.Description, &previous.Popular)
		exists := err == nil
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			writePOSInternalError(w, r, err)
			return
		}
		if exists != (x.Expected != nil) || exists && (x.Expected.ID != previous.ID || x.Expected.Name != previous.Name || x.Expected.Category != previous.Category || x.Expected.Unit != previous.Unit || x.Expected.PriceSatang != previous.PriceSatang || x.Expected.CostSatang != previous.CostSatang) {
			fail(409, x.Row, "ข้อมูลสินค้าเปลี่ยนแปลง กรุณาเลือกไฟล์เพื่อตรวจสอบอีกครั้ง")
			return
		}
		category, err := a.importPOSCatalogValue(ctx, tx, user, "category", x.Category)
		if err != nil {
			writePOSInternalError(w, r, err)
			return
		}
		unit, err := a.importPOSCatalogValue(ctx, tx, user, "unit", x.Unit)
		if err != nil {
			writePOSInternalError(w, r, err)
			return
		}
		if exists {
			next := previous
			next.Category = category
			next.Name = x.Name
			next.Unit = unit
			next.PriceSatang = x.PriceSatang
			next.CostSatang = x.CostSatang
			next.PriceTHB = roundedBaht(x.PriceSatang)
			next.CostTHB = roundedBaht(x.CostSatang)
			_, err = tx.ExecContext(ctx, `update pos_products set category=$3,name=$4,unit=$5,price_satang=$6,price_thb=$7,cost_satang=$8,cost_thb=$9,updated_at=now() where id=$1 and admin_id=$2 and deleted_at is null`, previous.ID, user.ID, category, x.Name, unit, next.PriceSatang, next.PriceTHB, next.CostSatang, next.CostTHB)
			if err == nil {
				err = a.insertActivityLogTx(ctx, tx, posActorType(user), posActorID(user), "update_pos_product", "pos_product", previous.ID, map[string]any{"adminId": user.ID, "source": "excel_import", "before": posProductAuditSnapshot(previous), "after": posProductAuditSnapshot(next)})
			}
			if err != nil {
				writePOSInternalError(w, r, err)
				return
			}
			updated++
		} else {
			track := x.Category != "ค่าบริการ"
			p := posProductRecord{ID: "product-" + randHex(8), SKU: "PROD-" + randHex(8), Barcode: x.Barcode, Name: x.Name, Category: category, Unit: unit, PriceSatang: x.PriceSatang, PriceTHB: roundedBaht(x.PriceSatang), CostSatang: x.CostSatang, CostTHB: roundedBaht(x.CostSatang), Active: true, TrackStock: track}
			if track {
				p.StockQuantity = x.Quantity
				p.LowStockThreshold = settings.DefaultLowStock
			}
			if err = a.insertPOSProductTx(ctx, tx, user, p); err != nil {
				if msg, _, conflict := posProductConflict(err); conflict {
					fail(409, x.Row, msg)
				} else {
					writePOSInternalError(w, r, err)
				}
				return
			}
			created++
		}
	}
	if err = tx.Commit(); err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	writeJSON(w, 200, map[string]int{"created": created, "updated": updated})
}
