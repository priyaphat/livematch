package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/mail"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgconn"
)

type posCostFilteringWriter struct {
	http.ResponseWriter
	status int
	body   bytes.Buffer
	path   string
}

func (w *posCostFilteringWriter) WriteHeader(status int)         { w.status = status }
func (w *posCostFilteringWriter) Write(body []byte) (int, error) { return w.body.Write(body) }

func redactPOSCostFields(value any, hideProcurementTotals bool) {
	switch typed := value.(type) {
	case map[string]any:
		for key, child := range typed {
			lower := strings.ToLower(key)
			sensitive := strings.Contains(lower, "cost") || strings.Contains(lower, "profit") || strings.Contains(lower, "margin")
			if hideProcurementTotals && (lower == "grosstotalsatang" || lower == "discountsatang" || lower == "allocateddiscountsatang" || lower == "nettotalsatang") {
				sensitive = true
			}
			if sensitive {
				delete(typed, key)
				continue
			}
			redactPOSCostFields(child, hideProcurementTotals)
		}
	case []any:
		for _, child := range typed {
			redactPOSCostFields(child, hideProcurementTotals)
		}
	}
}

func (w *posCostFilteringWriter) flush() {
	status := w.status
	if status == 0 {
		status = http.StatusOK
	}
	body := w.body.Bytes()
	if status >= 200 && status < 300 && strings.Contains(w.Header().Get("Content-Type"), "application/json") {
		var payload any
		if json.Unmarshal(body, &payload) == nil {
			hideProcurement := strings.HasPrefix(w.path, "stock/") || w.path == "reports/purchases"
			redactPOSCostFields(payload, hideProcurement)
			if encoded, err := json.Marshal(payload); err == nil {
				body = encoded
			}
		}
	}
	w.ResponseWriter.WriteHeader(status)
	_, _ = w.ResponseWriter.Write(body)
}

type posSettingsRecord struct {
	PromptPayType               string `json:"promptPayType"`
	PromptPayID                 string `json:"promptPayId"`
	PromptPayReceiverName       string `json:"promptPayReceiverName"`
	ReceiptHeader               string `json:"receiptHeader"`
	ReceiptFooter               string `json:"receiptFooter"`
	LogoData                    string `json:"logoData,omitempty"`
	DefaultLowStock             int    `json:"defaultLowStock"`
	Theme                       string `json:"theme"`
	Language                    string `json:"language"`
	TaxRatePercent              int    `json:"taxRatePercent"`
	PricesIncludeTax            bool   `json:"pricesIncludeTax"`
	InheritBookingPromptPay     bool   `json:"inheritBookingPromptPay"`
	PaymentQRImage              string `json:"paymentQrImage,omitempty"`
	StoreTaxID                  string `json:"storeTaxId"`
	StorePhone                  string `json:"storePhone"`
	StoreEmail                  string `json:"storeEmail"`
	StoreAddress                string `json:"storeAddress"`
	NavbarTitle                 string `json:"navbarTitle"`
	NavbarIconData              string `json:"navbarIconData,omitempty"`
	CustomerDisplayTitle        string `json:"customerDisplayTitle"`
	CustomerDisplayHighlight    string `json:"customerDisplayHighlight"`
	CustomerDisplaySubtitle     string `json:"customerDisplaySubtitle"`
	CustomerDisplayCardText     string `json:"customerDisplayCardText"`
	CustomerDisplayCTAText      string `json:"customerDisplayCtaText"`
	SecondaryStockEnabled       bool   `json:"secondaryStockEnabled"`
	PrimaryStockName            string `json:"primaryStockName"`
	SecondaryStockName          string `json:"secondaryStockName"`
	SaleStockLocation           string `json:"saleStockLocation"`
	EffectivePromptPayType      string `json:"effectivePromptPayType,omitempty"`
	EffectiveReceiverName       string `json:"effectivePromptPayReceiverName,omitempty"`
	EffectivePromptPayMask      string `json:"effectivePromptPayIdMasked,omitempty"`
	EffectivePromptPaySource    string `json:"effectivePromptPaySource,omitempty"`
	EffectivePromptPayAvailable bool   `json:"effectivePromptPayAvailable"`
}

func posSettingsAuditSnapshot(value posSettingsRecord) map[string]any {
	return map[string]any{
		"receiptHeader": value.ReceiptHeader, "receiptFooter": value.ReceiptFooter,
		"defaultLowStock": value.DefaultLowStock, "theme": value.Theme, "language": value.Language,
		"taxRatePercent": value.TaxRatePercent, "pricesIncludeTax": value.PricesIncludeTax,
		"inheritBookingPromptPay": value.InheritBookingPromptPay, "promptPayType": value.PromptPayType,
		"hasPromptPay": value.PromptPayID != "", "hasPaymentQR": value.PaymentQRImage != "",
		"hasLogo": value.LogoData != "", "hasNavbarIcon": value.NavbarIconData != "",
		"hasTaxId": value.StoreTaxID != "", "hasPhone": value.StorePhone != "",
		"hasEmail": value.StoreEmail != "", "hasAddress": value.StoreAddress != "",
		"navbarTitle": value.NavbarTitle, "customerDisplayTitle": value.CustomerDisplayTitle,
		"customerDisplayHighlight": value.CustomerDisplayHighlight,
		"secondaryStockEnabled":    value.SecondaryStockEnabled, "primaryStockName": value.PrimaryStockName,
		"secondaryStockName": value.SecondaryStockName, "saleStockLocation": value.SaleStockLocation,
	}
}

func posProductAuditSnapshot(value posProductRecord) map[string]any {
	return map[string]any{"sku": value.SKU, "name": value.Name, "category": value.Category, "unit": value.Unit, "unitsPerPack": value.UnitsPerPack, "priceSatang": value.PriceSatang, "costSatang": value.CostSatang, "stockQuantity": value.StockQuantity, "secondaryStockQuantity": value.SecondaryStockQuantity, "trackStock": value.TrackStock, "lowStockThreshold": value.LowStockThreshold, "active": value.Active, "popular": value.Popular, "hasImage": value.ImageData != "", "hasBarcode": value.Barcode != ""}
}

type posProductRecord struct {
	ID                     string `json:"id"`
	SKU                    string `json:"sku"`
	Category               string `json:"category"`
	Name                   string `json:"name"`
	PriceTHB               int    `json:"priceThb"`
	PriceSatang            int64  `json:"priceSatang"`
	CostTHB                int    `json:"costThb"`
	CostSatang             int64  `json:"costSatang"`
	StockQuantity          int    `json:"stockQuantity"`
	SecondaryStockQuantity int    `json:"secondaryStockQuantity"`
	TotalStockQuantity     int    `json:"totalStockQuantity"`
	SaleStockQuantity      int    `json:"saleStockQuantity"`
	TrackStock             bool   `json:"trackStock"`
	LowStockThreshold      int    `json:"lowStockThreshold"`
	Active                 bool   `json:"active"`
	LowStock               bool   `json:"lowStock"`
	Unit                   string `json:"unit"`
	UnitsPerPack           int    `json:"unitsPerPack"`
	ImageData              string `json:"imageData,omitempty"`
	Barcode                string `json:"barcode,omitempty"`
	Description            string `json:"description,omitempty"`
	Popular                bool   `json:"popular"`
}

type posProductPage struct {
	Items      []posProductRecord `json:"items"`
	Page       int                `json:"page"`
	PageSize   int                `json:"pageSize"`
	Total      int                `json:"total"`
	TotalPages int                `json:"totalPages"`
}

type posCatalogRecord struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Active    bool   `json:"active"`
	UsedCount int    `json:"usedCount"`
	Icon      string `json:"icon,omitempty"`
	Color     string `json:"color,omitempty"`
}

type posStockBatchItemRecord struct {
	ID                      int64  `json:"id"`
	ProductID               string `json:"productId"`
	ProductName             string `json:"productName"`
	ProductSKU              string `json:"productSku"`
	Delta                   int    `json:"delta"`
	Balance                 int    `json:"balance"`
	UnitCostTHB             int    `json:"unitCostThb"`
	TotalCostTHB            int    `json:"totalCostThb"`
	PreviousCostTHB         int    `json:"previousCostThb"`
	ResultingCostTHB        int    `json:"resultingCostThb"`
	UnitCostSatang          int64  `json:"unitCostSatang"`
	GrossTotalSatang        int64  `json:"grossTotalSatang"`
	AllocatedDiscountSatang int64  `json:"allocatedDiscountSatang"`
	NetTotalSatang          int64  `json:"netTotalSatang"`
	PreviousCostSatang      int64  `json:"previousCostSatang"`
	ResultingCostSatang     int64  `json:"resultingCostSatang"`
}

type posStockBatchRecord struct {
	ID                       string                    `json:"id"`
	Name                     string                    `json:"name"`
	Mode                     string                    `json:"mode"`
	Note                     string                    `json:"note,omitempty"`
	TotalCostTHB             int                       `json:"totalCostThb"`
	SupplierID               string                    `json:"supplierId,omitempty"`
	SupplierName             string                    `json:"supplierName,omitempty"`
	ExternalReferenceNo      string                    `json:"externalReferenceNo,omitempty"`
	DiscountType             string                    `json:"discountType"`
	DiscountRateBPS          int                       `json:"discountRateBps"`
	GrossTotalSatang         int64                     `json:"grossTotalSatang"`
	DiscountSatang           int64                     `json:"discountSatang"`
	NetTotalSatang           int64                     `json:"netTotalSatang"`
	TotalCostSatang          int64                     `json:"totalCostSatang"`
	CreatedAt                string                    `json:"createdAt"`
	ActorID                  string                    `json:"actorId"`
	ActorType                string                    `json:"actorType"`
	ActorName                string                    `json:"actorName"`
	StockLocation            string                    `json:"stockLocation"`
	SourceStockLocation      string                    `json:"sourceStockLocation,omitempty"`
	DestinationStockLocation string                    `json:"destinationStockLocation,omitempty"`
	Status                   string                    `json:"status"`
	CancelledAt              string                    `json:"cancelledAt,omitempty"`
	CancelledByID            string                    `json:"cancelledById,omitempty"`
	CancelledByType          string                    `json:"cancelledByType,omitempty"`
	CancelledByName          string                    `json:"cancelledByName,omitempty"`
	CancelReason             string                    `json:"cancelReason,omitempty"`
	CanCancel                bool                      `json:"canCancel"`
	Items                    []posStockBatchItemRecord `json:"items"`
}

type posSupplierRecord struct {
	ID            string `json:"id"`
	Code          string `json:"code"`
	Name          string `json:"name"`
	ContactPerson string `json:"contactPerson"`
	Phone         string `json:"phone"`
	Email         string `json:"email"`
	Address       string `json:"address"`
	Active        bool   `json:"active"`
	ProductsCount int    `json:"productsCount"`
}

type posSaleItemRecord struct {
	ProductID       string `json:"productId"`
	ProductName     string `json:"productName"`
	SKU             string `json:"sku"`
	Quantity        int    `json:"quantity"`
	UnitPrice       int    `json:"unitPriceThb"`
	UnitCostSatang  int64  `json:"unitCostSatang"`
	LineTotal       int    `json:"lineTotalThb"`
	UnitPriceSatang int64  `json:"unitPriceSatang"`
	LineTotalSatang int64  `json:"lineTotalSatang"`
	Note            string `json:"note,omitempty"`
	StockTracked    bool   `json:"stockTracked"`
}

type posSaleRecord struct {
	ID                 string              `json:"id"`
	BillingAccountID   string              `json:"billingAccountId,omitempty"`
	BuyerName          string              `json:"buyerName"`
	Status             string              `json:"status"`
	TotalTHB           int                 `json:"totalThb"`
	CostTHB            int                 `json:"costThb"`
	CostSatang         int64               `json:"costSatang"`
	PaymentID          string              `json:"paymentId,omitempty"`
	Note               string              `json:"note,omitempty"`
	CreatedAt          string              `json:"createdAt"`
	CreatedBy          string              `json:"createdBy"`
	CreatedByType      string              `json:"createdByType"`
	CreatedByName      string              `json:"createdByName"`
	Items              []posSaleItemRecord `json:"items"`
	SubtotalSatang     int64               `json:"subtotalSatang"`
	DiscountType       string              `json:"discountType"`
	DiscountRateBPS    int                 `json:"discountRateBps"`
	DiscountSatang     int64               `json:"discountSatang"`
	NetBeforeVATSatang int64               `json:"netBeforeVatSatang"`
	VATRateBPS         int                 `json:"vatRateBps"`
	VATSatang          int64               `json:"vatSatang"`
	PricesIncludeTax   bool                `json:"pricesIncludeTax"`
	TotalSatang        int64               `json:"totalSatang"`
	PaymentMethod      string              `json:"paymentMethod,omitempty"`
	CashReceivedSatang int64               `json:"cashReceivedSatang,omitempty"`
	ChangeSatang       int64               `json:"changeSatang,omitempty"`
	ReferenceNumber    string              `json:"referenceNumber,omitempty"`
	StockLocation      string              `json:"stockLocation"`
	SplitMode          string              `json:"splitMode"`
	SplitCount         int                 `json:"splitCount"`
}

func validStockLocation(value string) bool { return value == "primary" || value == "secondary" }

func productStockAt(p posProductRecord, location string) int {
	if location == "secondary" {
		return p.SecondaryStockQuantity
	}
	return p.StockQuantity
}

func applyProductStockFields(p *posProductRecord, saleLocation string) {
	p.TotalStockQuantity = p.StockQuantity + p.SecondaryStockQuantity
	p.SaleStockQuantity = productStockAt(*p, saleLocation)
	p.LowStock = p.TrackStock && p.SaleStockQuantity <= p.LowStockThreshold
}

type billingLine struct {
	SourceType   string          `json:"sourceType"`
	SourceID     string          `json:"sourceId"`
	Label        string          `json:"label"`
	AmountTHB    int             `json:"amountThb"`
	AmountSatang int64           `json:"amountSatang"`
	Snapshot     json.RawMessage `json:"snapshot,omitempty"`
}

type billingSummary struct {
	PaymentID        string        `json:"paymentId,omitempty"`
	BillingAccountID string        `json:"billingAccountId,omitempty"`
	MemberID         string        `json:"memberId,omitempty"`
	DisplayName      string        `json:"displayName"`
	MatchTotalTHB    int           `json:"matchTotalThb"`
	POSTotalTHB      int           `json:"posTotalThb"`
	TotalTHB         int           `json:"totalThb"`
	MatchTotalSatang int64         `json:"matchTotalSatang"`
	POSTotalSatang   int64         `json:"posTotalSatang"`
	TotalSatang      int64         `json:"totalSatang"`
	POSEnabled       bool          `json:"posEnabled"`
	PromptPayPayload string        `json:"promptPayPayload,omitempty"`
	ReceiverName     string        `json:"receiverName,omitempty"`
	Lines            []billingLine `json:"lines"`
	CalculatedAt     time.Time     `json:"calculatedAt"`
	DetailVersion    string        `json:"detailVersion,omitempty"`
}

type billingReceivable struct {
	BillingAccountID string        `json:"billingAccountId"`
	MemberID         string        `json:"memberId"`
	DisplayName      string        `json:"displayName"`
	MemberName       string        `json:"memberName,omitempty"`
	MatchDisplayName string        `json:"matchDisplayName,omitempty"`
	SearchAliases    []string      `json:"searchAliases,omitempty"`
	Phone            string        `json:"phone,omitempty"`
	MatchTotalSatang int64         `json:"matchTotalSatang"`
	POSTotalSatang   int64         `json:"posTotalSatang"`
	TotalSatang      int64         `json:"totalSatang"`
	LineCount        int           `json:"lineCount"`
	Lines            []billingLine `json:"lines"`
	CalculatedAt     time.Time     `json:"calculatedAt"`
	SummaryOnly      bool          `json:"summaryOnly,omitempty"`
	DetailVersion    string        `json:"detailVersion,omitempty"`
}

type billingPaymentHistory struct {
	PaymentID          string        `json:"paymentId"`
	BillingAccountID   string        `json:"billingAccountId,omitempty"`
	MemberID           string        `json:"memberId,omitempty"`
	DisplayName        string        `json:"displayName"`
	OriginSystem       string        `json:"originSystem"`
	Method             string        `json:"method"`
	AmountSatang       int64         `json:"amountSatang"`
	MatchTotalSatang   int64         `json:"matchTotalSatang"`
	POSTotalSatang     int64         `json:"posTotalSatang"`
	CashReceivedSatang int64         `json:"cashReceivedSatang,omitempty"`
	ChangeSatang       int64         `json:"changeSatang,omitempty"`
	ReferenceNumber    string        `json:"referenceNumber,omitempty"`
	ReceivedByType     string        `json:"receivedByType"`
	ReceivedByName     string        `json:"receivedByName"`
	CreatedAt          string        `json:"createdAt"`
	Status             string        `json:"status"`
	CanCancel          bool          `json:"canCancel"`
	VoidedAt           string        `json:"voidedAt,omitempty"`
	VoidedBy           string        `json:"voidedBy,omitempty"`
	Lines              []billingLine `json:"lines"`
}

func (a *app) ensurePOSSettings(ctx context.Context, adminID string) (posSettingsRecord, error) {
	_, err := a.db.ExecContext(ctx, `insert into pos_settings (admin_id) values ($1) on conflict (admin_id) do nothing`, adminID)
	if err != nil {
		return posSettingsRecord{}, err
	}
	return a.posSettings(ctx, adminID)
}

func (a *app) posSettings(ctx context.Context, adminID string) (posSettingsRecord, error) {
	var s posSettingsRecord
	err := a.db.QueryRowContext(ctx, `select promptpay_type,promptpay_id,promptpay_receiver_name,receipt_header,receipt_footer,logo_data,default_low_stock,theme,language,tax_rate_percent,prices_include_tax,inherit_booking_promptpay,payment_qr_image,store_tax_id,store_phone,store_email,store_address,navbar_title,navbar_icon_data,customer_display_title,customer_display_highlight,customer_display_subtitle,customer_display_card_text,customer_display_cta_text,secondary_stock_enabled,primary_stock_name,secondary_stock_name,sale_stock_location from pos_settings where admin_id=$1`, adminID).Scan(
		&s.PromptPayType, &s.PromptPayID, &s.PromptPayReceiverName, &s.ReceiptHeader, &s.ReceiptFooter, &s.LogoData, &s.DefaultLowStock, &s.Theme, &s.Language, &s.TaxRatePercent, &s.PricesIncludeTax, &s.InheritBookingPromptPay, &s.PaymentQRImage, &s.StoreTaxID, &s.StorePhone, &s.StoreEmail, &s.StoreAddress, &s.NavbarTitle, &s.NavbarIconData, &s.CustomerDisplayTitle, &s.CustomerDisplayHighlight, &s.CustomerDisplaySubtitle, &s.CustomerDisplayCardText, &s.CustomerDisplayCTAText, &s.SecondaryStockEnabled, &s.PrimaryStockName, &s.SecondaryStockName, &s.SaleStockLocation,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return a.ensurePOSSettings(ctx, adminID)
	}
	if !supportedPromptPayType(s.PromptPayType) {
		s.PromptPayType = "mobile"
		s.PromptPayID = ""
	}
	return s, err
}

func (a *app) effectivePOSPromptPay(ctx context.Context, adminID string, settings posSettingsRecord) (promptPaySettings, string) {
	if !settings.InheritBookingPromptPay {
		return promptPaySettings{ID: settings.PromptPayID, Type: settings.PromptPayType, ReceiverName: settings.PromptPayReceiverName}, "pos"
	}
	var inherited promptPaySettings
	if a.db.QueryRowContext(ctx, `select promptpay_type,promptpay_id,promptpay_receiver_name from booking_settings where admin_id=$1`, adminID).Scan(&inherited.Type, &inherited.ID, &inherited.ReceiverName) == nil && inherited.ID != "" && supportedPromptPayType(inherited.Type) {
		return inherited, "booking"
	}
	return promptPaySettings{ID: settings.PromptPayID, Type: settings.PromptPayType, ReceiverName: settings.PromptPayReceiverName}, "pos"
}

func (a *app) posCheckoutSettings(ctx context.Context, adminID string) (posSettingsRecord, error) {
	var s posSettingsRecord
	err := a.db.QueryRowContext(ctx, `select promptpay_type,promptpay_id,promptpay_receiver_name,inherit_booking_promptpay,
		tax_rate_percent,prices_include_tax,secondary_stock_enabled,sale_stock_location from pos_settings where admin_id=$1`, adminID).
		Scan(&s.PromptPayType, &s.PromptPayID, &s.PromptPayReceiverName, &s.InheritBookingPromptPay,
			&s.TaxRatePercent, &s.PricesIncludeTax, &s.SecondaryStockEnabled, &s.SaleStockLocation)
	if errors.Is(err, sql.ErrNoRows) {
		return a.ensurePOSSettings(ctx, adminID)
	}
	if !supportedPromptPayType(s.PromptPayType) {
		s.PromptPayType = "mobile"
		s.PromptPayID = ""
	}
	return s, err
}

func maskedPromptPayID(value string) string {
	value = strings.TrimSpace(value)
	if len(value) <= 4 {
		return strings.Repeat("•", len(value))
	}
	return strings.Repeat("•", len(value)-4) + value[len(value)-4:]
}

func (a *app) settingsWithEffectivePromptPay(ctx context.Context, adminID string, settings posSettingsRecord) posSettingsRecord {
	effective, source := a.effectivePOSPromptPay(ctx, adminID, settings)
	settings.EffectivePromptPayType = effective.Type
	settings.EffectiveReceiverName = effective.ReceiverName
	settings.EffectivePromptPayMask = maskedPromptPayID(effective.ID)
	settings.EffectivePromptPaySource = source
	settings.EffectivePromptPayAvailable = strings.TrimSpace(effective.ID) != ""
	return posProjectSettingsImages(settings)
}

func posSettingsImageURL(kind, value string) string {
	if strings.HasPrefix(strings.ToLower(value), "data:image/") {
		return "/api/admin/pos/settings/image/" + kind + "?v=" + tokenDigest(value)
	}
	return value
}

func posProjectSettingsImages(settings posSettingsRecord) posSettingsRecord {
	settings.LogoData = posSettingsImageURL("logo", settings.LogoData)
	settings.NavbarIconData = posSettingsImageURL("navbar", settings.NavbarIconData)
	settings.PaymentQRImage = posSettingsImageURL("qr", settings.PaymentQRImage)
	return settings
}

func (a *app) handleAdminPOS(w http.ResponseWriter, r *http.Request, user adminUser, action string) {
	w.Header().Set("Cache-Control", "no-store")
	path := strings.Trim(strings.TrimPrefix(action, "pos"), "/")
	if !a.requireFeature(w, r, user.ID, "pos") {
		return
	}
	if !authorizePOSPath(w, user, r.Method, path) {
		return
	}
	if path == "telegram" {
		a.posTelegramSettings(w, r, user)
		return
	}
	if r.Method == http.MethodGet && strings.HasPrefix(path, "products/") && strings.HasSuffix(path, "/image") {
		id := strings.TrimSuffix(strings.TrimPrefix(path, "products/"), "/image")
		a.servePOSProductImage(w, r, user.ID, id)
		return
	}
	if r.Method == http.MethodGet && strings.HasPrefix(path, "settings/image/") {
		kind := strings.TrimPrefix(path, "settings/image/")
		column := map[string]string{"logo": "logo_data", "navbar": "navbar_icon_data", "qr": "payment_qr_image"}[kind]
		if column == "" {
			http.NotFound(w, r)
			return
		}
		var value string
		if err := a.db.QueryRowContext(r.Context(), `select `+column+` from pos_settings where admin_id=$1`, user.ID).Scan(&value); err != nil {
			http.NotFound(w, r)
			return
		}
		serveLegacyImageValue(w, r, value)
		return
	}
	if (r.Method == http.MethodGet || (r.Method == http.MethodPost && path == "sales")) && !hasPOSPermission(user, "view_costs") {
		filtered := &posCostFilteringWriter{ResponseWriter: w, path: path}
		defer filtered.flush()
		w = filtered
	}
	if r.Method == http.MethodGet && (path == "reports" || strings.HasPrefix(path, "reports/")) {
		reportType := r.URL.Query().Get("reportType")
		if reportType == "" {
			switch path {
			case "reports":
				reportType = "overview"
			case "reports/sold-products":
				reportType = "sold_products"
			case "reports/purchases":
				reportType = "purchases"
			case "reports/inventory":
				reportType = "inventory"
			case "reports/transfers":
				reportType = "transfers"
			case "reports/special":
				reportType = "special"
			}
		}
		if reportType != "" && !requirePOSReportPermission(w, user, reportType) {
			return
		}
	}
	switch {
	case r.Method == http.MethodGet && path == "monitoring":
		a.writePOSMonitoring(w, r, user)
	case r.Method == http.MethodGet && path == "access":
		a.writePOSAccessSettings(w, r, user)
	case r.Method == http.MethodGet && path == "access/activity":
		a.writePOSActivity(w, r, user)
	case r.Method == http.MethodPatch && path == "access/owner":
		a.updatePOSOwner(w, r, user)
	case r.Method == http.MethodPost && path == "staff":
		a.createPOSStaff(w, r, user)
	case r.Method == http.MethodPatch && strings.HasPrefix(path, "staff/") && !strings.HasSuffix(path, "/reset-pin"):
		a.updatePOSStaff(w, r, user, strings.TrimPrefix(path, "staff/"))
	case r.Method == http.MethodPost && strings.HasPrefix(path, "staff/") && strings.HasSuffix(path, "/reset-pin"):
		id := strings.TrimSuffix(strings.TrimPrefix(path, "staff/"), "/reset-pin")
		a.resetPOSStaffPIN(w, r, user, id)
	case r.Method == http.MethodPost && strings.HasPrefix(path, "staff/") && strings.HasSuffix(path, "/logout"):
		id := strings.TrimSuffix(strings.TrimPrefix(path, "staff/"), "/logout")
		a.forceLogoutPOSStaff(w, r, user, id)
	case r.Method == http.MethodPut && path == "permissions":
		a.savePOSPermissions(w, r, user)
	case r.Method == http.MethodGet && (path == "" || path == "overview"):
		a.writePOSOverview(w, r, user.ID)
	case r.Method == http.MethodGet && path == "dashboard":
		a.writePOSDashboard(w, r, user.ID)
	case r.Method == http.MethodGet && path == "reports":
		a.writePOSReports(w, r, user.ID)
	case r.Method == http.MethodGet && path == "reports/sold-products":
		a.writePOSSoldProductsReport(w, r, user.ID)
	case r.Method == http.MethodGet && path == "reports/purchases":
		a.writePOSPurchasesReport(w, r, user.ID)
	case r.Method == http.MethodGet && path == "reports/inventory":
		a.writePOSInventoryReport(w, r, user.ID, hasPOSPermission(user, "report_inventory_values"))
	case r.Method == http.MethodGet && path == "reports/transfers":
		a.writePOSStockTransfersReport(w, r, user.ID)
	case r.Method == http.MethodGet && path == "reports/special":
		a.writePOSSpecialReport(w, r, user.ID)
	case r.Method == http.MethodPost && path == "reports/export-authorize":
		var body struct {
			Operation     string `json:"operation"`
			ReportType    string `json:"reportType"`
			StockLocation string `json:"stockLocation"`
		}
		_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&body)
		if !requirePOSReportPermission(w, user, body.ReportType) {
			return
		}
		action := "export_pos_report"
		if body.Operation == "print" {
			action = "print_pos_report"
		}
		stockLocation := body.StockLocation
		if !validStockLocation(stockLocation) {
			stockLocation = "all"
		}
		a.insertActivityLog(r.Context(), posActorType(user), posActorID(user), action, "pos_report", user.ID, map[string]any{"reportType": body.ReportType, "stockLocation": stockLocation})
		writeJSON(w, http.StatusOK, map[string]bool{"allowed": true})
	case r.Method == http.MethodGet && path == "products":
		a.writePOSProducts(w, r, user.ID)
	case r.Method == http.MethodGet && path == "categories":
		items, err := a.listPOSCategories(r.Context(), user.ID)
		if err != nil {
			writePOSInternalError(w, r, err)
			return
		}
		writeJSON(w, 200, map[string]any{"items": items})
	case r.Method == http.MethodGet && path == "units":
		items, err := a.listPOSUnits(r.Context(), user.ID)
		if err != nil {
			writePOSInternalError(w, r, err)
			return
		}
		writeJSON(w, 200, map[string]any{"items": items})
	case r.Method == http.MethodGet && path == "suppliers":
		a.writePOSSuppliers(w, r, user.ID)
	case r.Method == http.MethodPost && path == "suppliers":
		a.createPOSSupplier(w, r, user)
	case r.Method == http.MethodPatch && strings.HasPrefix(path, "suppliers/"):
		a.patchPOSSupplier(w, r, user, strings.TrimPrefix(path, "suppliers/"))
	case r.Method == http.MethodDelete && strings.HasPrefix(path, "suppliers/"):
		a.deletePOSSupplier(w, r, user, strings.TrimPrefix(path, "suppliers/"))
	case r.Method == http.MethodGet && path == "stock/summary":
		a.writePOSStockSummary(w, r, user.ID)
	case r.Method == http.MethodGet && path == "stock/batches":
		a.writePOSStockBatches(w, r, user.ID)
	case r.Method == http.MethodGet && path == "stock/movements":
		a.writePOSStockMovements(w, r, user.ID)
	case r.Method == http.MethodGet && path == "qr":
		a.writePOSQR(w, r, user.ID)
	case r.Method == http.MethodGet && path == "settings":
		settings, err := a.ensurePOSSettings(r.Context(), user.ID)
		if err != nil {
			writePOSInternalError(w, r, err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		if hasPOSPermission(user, "settings") {
			writeJSON(w, 200, a.settingsWithEffectivePromptPay(r.Context(), user.ID, settings))
			return
		}
		settings = posProjectSettingsImages(settings)
		writeJSON(w, 200, map[string]any{
			"promptPayType": "", "promptPayId": "", "promptPayReceiverName": "",
			"receiptHeader": settings.ReceiptHeader, "receiptFooter": settings.ReceiptFooter,
			"logoData": "", "defaultLowStock": settings.DefaultLowStock,
			"theme": settings.Theme, "language": settings.Language,
			"taxRatePercent": settings.TaxRatePercent, "pricesIncludeTax": settings.PricesIncludeTax,
			"inheritBookingPromptPay": settings.InheritBookingPromptPay, "paymentQrImage": "",
			"storeTaxId": "", "storePhone": "", "storeEmail": "", "storeAddress": "",
			"navbarTitle": settings.NavbarTitle, "navbarIconData": settings.NavbarIconData,
			"customerDisplayTitle": settings.CustomerDisplayTitle, "customerDisplayHighlight": settings.CustomerDisplayHighlight,
			"customerDisplaySubtitle": settings.CustomerDisplaySubtitle, "customerDisplayCardText": settings.CustomerDisplayCardText,
			"customerDisplayCtaText": settings.CustomerDisplayCTAText,
			"secondaryStockEnabled":  settings.SecondaryStockEnabled, "primaryStockName": settings.PrimaryStockName,
			"secondaryStockName": settings.SecondaryStockName, "saleStockLocation": settings.SaleStockLocation,
		})
	case r.Method == http.MethodGet && path == "members":
		a.writePOSMembers(w, r, user.ID)
	case r.Method == http.MethodPost && path == "members":
		a.createPOSMember(w, r, user)
	case r.Method == http.MethodGet && path == "member-types":
		items, err := a.memberTypesForAdmin(r.Context(), user.ID, false)
		if err != nil {
			writePOSInternalError(w, r, err)
			return
		}
		activeItems := make([]MemberType, 0, len(items))
		for _, item := range items {
			if item.Active {
				activeItems = append(activeItems, item)
			}
		}
		writeJSON(w, 200, map[string]any{"items": activeItems})
	case r.Method == http.MethodGet && path == "sales":
		a.writePOSSales(w, r, user.ID)
	case r.Method == http.MethodGet && strings.HasPrefix(path, "sales/"):
		a.writePOSHeldSale(w, r, user.ID, strings.TrimPrefix(path, "sales/"))
	case r.Method == http.MethodGet && path == "receivables":
		a.writePOSReceivables(w, r, user.ID)
	case r.Method == http.MethodGet && path == "receivables/affected":
		a.writePOSAffectedReceivables(w, r, user.ID)
	case r.Method == http.MethodGet && path == "payment-history":
		a.writePOSPaymentHistory(w, r, user.ID)
	case r.Method == http.MethodPut && path == "settings":
		a.savePOSSettings(w, r, user)
	case r.Method == http.MethodPost && path == "products/import":
		a.importPOSProducts(w, r, user)
	case r.Method == http.MethodPost && path == "products":
		a.createPOSProduct(w, r, user)
	case r.Method == http.MethodPost && path == "categories":
		a.createPOSCategory(w, r, user)
	case r.Method == http.MethodPatch && strings.HasPrefix(path, "categories/"):
		a.patchPOSCategory(w, r, user, strings.TrimPrefix(path, "categories/"))
	case r.Method == http.MethodDelete && strings.HasPrefix(path, "categories/"):
		a.deletePOSCategory(w, r, user, strings.TrimPrefix(path, "categories/"))
	case r.Method == http.MethodPost && path == "units":
		a.createPOSUnit(w, r, user)
	case r.Method == http.MethodPatch && strings.HasPrefix(path, "units/"):
		a.patchPOSUnit(w, r, user, strings.TrimPrefix(path, "units/"))
	case r.Method == http.MethodDelete && strings.HasPrefix(path, "units/"):
		a.deletePOSUnit(w, r, user, strings.TrimPrefix(path, "units/"))
	case r.Method == http.MethodPost && path == "stock/batch":
		a.adjustPOSStockBatch(w, r, user)
	case r.Method == http.MethodPost && strings.HasPrefix(path, "stock/batches/") && strings.HasSuffix(path, "/cancel"):
		id := strings.TrimSuffix(strings.TrimPrefix(path, "stock/batches/"), "/cancel")
		a.cancelPOSStockBatch(w, r, user, id)
	case r.Method == http.MethodPatch && strings.HasPrefix(path, "products/") && !strings.HasSuffix(path, "/stock"):
		a.patchPOSProduct(w, r, user, strings.TrimPrefix(path, "products/"))
	case r.Method == http.MethodDelete && strings.HasPrefix(path, "products/"):
		a.deletePOSProduct(w, r, user, strings.TrimPrefix(path, "products/"))
	case r.Method == http.MethodPost && strings.HasPrefix(path, "products/") && strings.HasSuffix(path, "/stock"):
		id := strings.TrimSuffix(strings.TrimPrefix(path, "products/"), "/stock")
		a.adjustPOSStock(w, r, user, id)
	case r.Method == http.MethodPost && path == "guests":
		a.createPOSGuest(w, r, user)
	case r.Method == http.MethodPost && path == "sales":
		a.createPOSSale(w, r, user)
	case r.Method == http.MethodPost && strings.HasPrefix(path, "sales/") && strings.HasSuffix(path, "/void"):
		id := strings.TrimSuffix(strings.TrimPrefix(path, "sales/"), "/void")
		a.voidPOSSale(w, r, user, id)
	case r.Method == http.MethodPost && strings.HasPrefix(path, "payments/") && strings.HasSuffix(path, "/void"):
		id := strings.TrimSuffix(strings.TrimPrefix(path, "payments/"), "/void")
		a.voidPOSPayment(w, r, user, id)
	case r.Method == http.MethodGet && path == "billing-summary":
		a.writePOSBillingSummary(w, r, user)
	case r.Method == http.MethodPost && path == "settlements":
		a.handlePOSSettlement(w, r, user)
	case r.Method == http.MethodPost && path == "settlements/batch":
		a.handlePOSSettlementBatch(w, r, user)
	default:
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
	}
}

// Keep legacy image bytes out of catalog and report responses until migration is finalized.
const posProductImageProjection = `case when image_data ilike 'data:image/%' then '/api/admin/pos/products/'||id||'/image' else image_data end`

func posProductImageURL(id string) string {
	return "/api/admin/pos/products/" + id + "/image"
}

func (a *app) servePOSProductImage(w http.ResponseWriter, r *http.Request, adminID, id string) {
	var value string
	if err := a.db.QueryRowContext(r.Context(), `select image_data from pos_products where id=$1 and admin_id=$2 and deleted_at is null`, id, adminID).Scan(&value); err != nil {
		http.NotFound(w, r)
		return
	}
	serveLegacyImageValue(w, r, value)
}

func (a *app) listPOSProducts(ctx context.Context, adminID string) ([]posProductRecord, error) {
	items := []posProductRecord{}
	settings, _ := a.ensurePOSSettings(ctx, adminID)
	rows, err := a.db.QueryContext(ctx, `select id,sku,category,name,price_thb,price_satang,cost_thb,cost_satang,stock_quantity,secondary_stock_quantity,track_stock,low_stock_threshold,active,unit,units_per_pack,`+posProductImageProjection+`,barcode,description,is_popular from pos_products where admin_id=$1 and deleted_at is null order by active desc,is_popular desc,category,name`, adminID)
	if err != nil {
		return items, err
	}
	defer rows.Close()
	for rows.Next() {
		var p posProductRecord
		if err = rows.Scan(&p.ID, &p.SKU, &p.Category, &p.Name, &p.PriceTHB, &p.PriceSatang, &p.CostTHB, &p.CostSatang, &p.StockQuantity, &p.SecondaryStockQuantity, &p.TrackStock, &p.LowStockThreshold, &p.Active, &p.Unit, &p.UnitsPerPack, &p.ImageData, &p.Barcode, &p.Description, &p.Popular); err != nil {
			return items, err
		}
		applyProductStockFields(&p, settings.SaleStockLocation)
		items = append(items, p)
	}
	return items, rows.Err()
}

func (a *app) writePOSProducts(w http.ResponseWriter, r *http.Request, adminID string) {
	settings, err := a.posCheckoutSettings(r.Context(), adminID)
	if err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	pageSize, _ := strconv.Atoi(r.URL.Query().Get("pageSize"))
	if page < 1 {
		page = 1
	}
	if pageSize < 5 || pageSize > 100 {
		pageSize = 20
	}
	search := strings.TrimSpace(r.URL.Query().Get("search"))
	category := strings.TrimSpace(r.URL.Query().Get("category"))
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	if status != "active" && status != "inactive" {
		status = "all"
	}

	var total int
	filter := `admin_id=$1 and deleted_at is null
		and ($2='' or id ilike '%%'||$2||'%%' or name ilike '%%'||$2||'%%' or sku ilike '%%'||$2||'%%' or barcode ilike '%%'||$2||'%%')
		and ($3='' or lower(category)=lower($3))
		and ($4='all' or active=($4='active'))`
	if err := a.db.QueryRowContext(r.Context(), `select count(*) from pos_products where `+filter, adminID, search, category, status).Scan(&total); err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	items := []posProductRecord{}
	rows, err := a.db.QueryContext(r.Context(), `select id,sku,category,name,price_thb,price_satang,cost_thb,cost_satang,stock_quantity,secondary_stock_quantity,track_stock,low_stock_threshold,active,unit,units_per_pack,`+posProductImageProjection+`,barcode,description,is_popular from pos_products where `+filter+` order by active desc,is_popular desc,lower(name),id limit $5 offset $6`, adminID, search, category, status, pageSize, (page-1)*pageSize)
	if err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var p posProductRecord
		if err = rows.Scan(&p.ID, &p.SKU, &p.Category, &p.Name, &p.PriceTHB, &p.PriceSatang, &p.CostTHB, &p.CostSatang, &p.StockQuantity, &p.SecondaryStockQuantity, &p.TrackStock, &p.LowStockThreshold, &p.Active, &p.Unit, &p.UnitsPerPack, &p.ImageData, &p.Barcode, &p.Description, &p.Popular); err != nil {
			writePOSInternalError(w, r, err)
			return
		}
		applyProductStockFields(&p, settings.SaleStockLocation)
		items = append(items, p)
	}
	totalPages := (total + pageSize - 1) / pageSize
	if totalPages == 0 {
		totalPages = 1
	}
	writeJSON(w, 200, posProductPage{Items: items, Page: page, PageSize: pageSize, Total: total, TotalPages: totalPages})
}

func (a *app) listPOSSales(ctx context.Context, adminID, status string, limit, offset int) ([]posSaleRecord, error) {
	return queryPOSSales(ctx, a.db, adminID, status, "", limit, offset)
}

type posSaleReader interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func queryPOSSales(ctx context.Context, db posSaleReader, adminID, status, saleID string, limit, offset int) ([]posSaleRecord, error) {
	if limit < 1 || limit > 200 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}
	items := []posSaleRecord{}
	rows, err := db.QueryContext(ctx, `select s.id,coalesce(s.billing_account_id,''),s.buyer_name,s.status,s.total_thb,s.cost_thb,s.cost_satang,coalesce(s.payment_id,''),s.note,to_char(s.created_at at time zone 'Asia/Bangkok','YYYY-MM-DD HH24:MI'),s.created_by,s.created_by_type,s.created_by_name,s.subtotal_satang,s.discount_type,s.discount_rate_bps,s.discount_satang,s.net_before_vat_satang,s.vat_rate_bps,s.vat_satang,s.prices_include_tax,s.total_satang,coalesce(bp.method,''),coalesce(bp.cash_received_satang,0),coalesce(bp.change_satang,0),coalesce(bp.reference_number,''),s.stock_location,s.split_mode,s.split_count from pos_sales s left join billing_payments bp on bp.id=s.payment_id where s.admin_id=$1 and ($2='' or $2='all' or s.status=$2) and ($5='' or s.id=$5) order by s.created_at desc limit $3 offset $4`, adminID, status, limit, offset, saleID)
	if err != nil {
		return items, err
	}
	defer rows.Close()
	byID := map[string]int{}
	for rows.Next() {
		var sale posSaleRecord
		sale.Items = []posSaleItemRecord{}
		if err = rows.Scan(&sale.ID, &sale.BillingAccountID, &sale.BuyerName, &sale.Status, &sale.TotalTHB, &sale.CostTHB, &sale.CostSatang, &sale.PaymentID, &sale.Note, &sale.CreatedAt, &sale.CreatedBy, &sale.CreatedByType, &sale.CreatedByName, &sale.SubtotalSatang, &sale.DiscountType, &sale.DiscountRateBPS, &sale.DiscountSatang, &sale.NetBeforeVATSatang, &sale.VATRateBPS, &sale.VATSatang, &sale.PricesIncludeTax, &sale.TotalSatang, &sale.PaymentMethod, &sale.CashReceivedSatang, &sale.ChangeSatang, &sale.ReferenceNumber, &sale.StockLocation, &sale.SplitMode, &sale.SplitCount); err != nil {
			return items, err
		}
		items = append(items, sale)
		byID[sale.ID] = len(items) - 1
	}
	if err = rows.Err(); err != nil || len(items) == 0 {
		return items, err
	}
	ids := make([]string, 0, len(items))
	for _, sale := range items {
		ids = append(ids, sale.ID)
	}
	if err = rows.Close(); err != nil {
		return items, err
	}
	itemRows, err := db.QueryContext(ctx, `select sale_id,coalesce(product_id,''),product_name,sku,quantity,unit_price_thb,unit_cost_satang,line_total_thb,unit_price_satang,line_total_satang,note,stock_tracked from pos_sale_items where sale_id=any($1) order by id`, ids)
	if err != nil {
		return items, err
	}
	defer itemRows.Close()
	for itemRows.Next() {
		var saleID string
		var item posSaleItemRecord
		if err = itemRows.Scan(&saleID, &item.ProductID, &item.ProductName, &item.SKU, &item.Quantity, &item.UnitPrice, &item.UnitCostSatang, &item.LineTotal, &item.UnitPriceSatang, &item.LineTotalSatang, &item.Note, &item.StockTracked); err != nil {
			return items, err
		}
		if index, ok := byID[saleID]; ok {
			items[index].Items = append(items[index].Items, item)
		}
	}
	return items, itemRows.Err()
}

func posCheckoutDetails(ctx context.Context, tx *sql.Tx, adminID, saleID string, response map[string]any) error {
	sales, err := queryPOSSales(ctx, tx, adminID, "all", saleID, 1, 0)
	if err != nil {
		return err
	}
	if len(sales) != 1 {
		return sql.ErrNoRows
	}
	response["sale"] = sales[0]
	rows, err := tx.QueryContext(ctx, `select p.id,p.stock_quantity,p.secondary_stock_quantity from pos_products p
		where p.admin_id=$1 and p.id in (
		select product_id from pos_sale_items where sale_id=$2
		union select product_id from pos_stock_movements where admin_id=$1 and sale_id=$2)`, adminID, saleID)
	if err != nil {
		return err
	}
	defer rows.Close()
	type stockBalance struct {
		ID        string `json:"id"`
		Primary   int    `json:"primaryStock"`
		Secondary int    `json:"secondaryStock"`
	}
	balances := []stockBalance{}
	for rows.Next() {
		var balance stockBalance
		if err = rows.Scan(&balance.ID, &balance.Primary, &balance.Secondary); err != nil {
			return err
		}
		balances = append(balances, balance)
	}
	response["stockBalances"] = balances
	if err = rows.Err(); err != nil {
		return err
	}
	if err = rows.Close(); err != nil {
		return err
	}
	accounts := []string{}
	if sales[0].BillingAccountID != "" {
		accounts = append(accounts, sales[0].BillingAccountID)
	}
	if sales[0].SplitMode == "equal" {
		accountRows, err := tx.QueryContext(ctx, `select billing_account_id from pos_sale_splits where sale_id=$1 order by position`, saleID)
		if err != nil {
			return err
		}
		defer accountRows.Close()
		for accountRows.Next() {
			var id string
			if err = accountRows.Scan(&id); err != nil {
				return err
			}
			accounts = append(accounts, id)
		}
		if err = accountRows.Err(); err != nil {
			return err
		}
	}
	response["affectedAccountIds"] = accounts
	return nil
}

// A receivable groups multiple sales. Recall one actual unpaid sale, never the
// aggregate or a synthetic billing item. The mutation validates it again under lock.
func (a *app) writePOSHeldSale(w http.ResponseWriter, r *http.Request, adminID, saleID string) {
	sales, err := queryPOSSales(r.Context(), a.db, adminID, "open", saleID, 1, 0)
	if err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	if len(sales) != 1 || saleID == "" {
		writeJSON(w, 404, map[string]string{"error": "ไม่พบบิลที่ยังไม่ชำระ"})
		return
	}
	sale := sales[0]
	if sale.SplitMode == "equal" {
		var blocked bool
		if err = a.db.QueryRowContext(r.Context(), `select exists(select 1 from pos_sale_splits where sale_id=$1 and status<>'open')`, saleID).Scan(&blocked); err != nil {
			writePOSInternalError(w, r, err)
			return
		}
		if blocked {
			writeJSON(w, 409, map[string]string{"error": "บิลหารมีผู้ชำระแล้ว ไม่สามารถแก้ไขได้"})
			return
		}
	}
	writeJSON(w, 200, sale)
}

func (a *app) writePOSSales(w http.ResponseWriter, r *http.Request, adminID string) {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	pageSize, _ := strconv.Atoi(r.URL.Query().Get("pageSize"))
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 200 {
		pageSize = 50
	}
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	items, err := a.listPOSSales(r.Context(), adminID, status, pageSize, (page-1)*pageSize)
	if err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	var total int
	if err = a.db.QueryRowContext(r.Context(), `select count(*) from pos_sales where admin_id=$1 and ($2='' or $2='all' or status=$2)`, adminID, status).Scan(&total); err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	totalPages := (total + pageSize - 1) / pageSize
	if totalPages == 0 {
		totalPages = 1
	}
	writeJSON(w, 200, map[string]any{"items": items, "page": page, "pageSize": pageSize, "total": total, "totalPages": totalPages})
}

func (a *app) writePOSMembers(w http.ResponseWriter, r *http.Request, adminID string) {
	search := strings.TrimSpace(r.URL.Query().Get("search"))
	rows, err := a.db.QueryContext(r.Context(), `select m.id,m.name,m.phone,coalesce(ba.id,'') from members m left join billing_accounts ba on ba.admin_id=m.admin_id and ba.member_id=m.id where m.admin_id=$1 and m.active and m.deleted_at is null and ($2='' or m.name ilike '%%'||$2||'%%' or m.phone ilike '%%'||$2||'%%') order by lower(m.name),m.id limit 100`, adminID, search)
	if err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id, name, phone, accountID string
		if err = rows.Scan(&id, &name, &phone, &accountID); err != nil {
			writePOSInternalError(w, r, err)
			return
		}
		items = append(items, map[string]any{"id": id, "name": name, "phone": displayPhone(phone), "billingAccountId": accountID})
	}
	writeJSON(w, 200, map[string]any{"items": items})
}

func (a *app) createPOSMember(w http.ResponseWriter, r *http.Request, user adminUser) {
	var body struct {
		Name         string `json:"name"`
		Phone        string `json:"phone"`
		MemberTypeID string `json:"memberTypeId"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10)).Decode(&body) != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "ข้อมูลสมาชิกไม่ถูกต้อง"})
		return
	}
	member, err := a.createMember(r.Context(), user.ID, body.Name, body.Phone, body.MemberTypeID, posActorType(user), posActorID(user))
	if err != nil {
		message := err.Error()
		if message == "กรุณากรอกชื่อและเบอร์โทรให้ถูกต้อง" || message == "ประเภทสมาชิกไม่ถูกต้องหรือปิดใช้งานแล้ว" || message == "เบอร์โทรนี้มีอยู่แล้ว" {
			writeJSON(w, http.StatusConflict, map[string]string{"error": message})
			return
		}
		writePOSInternalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"id": member.ID, "name": member.Name, "phone": member.Phone,
		"billingAccountId": "", "memberTypeId": member.MemberTypeID,
	})
}

func (a *app) listPOSCustomers(ctx context.Context, adminID string) ([]map[string]any, error) {
	items := []map[string]any{}
	rows, err := a.db.QueryContext(ctx, `
		select 'member',m.id,m.name,m.phone,coalesce(ba.id,''),''
		from members m left join billing_accounts ba on ba.admin_id=m.admin_id and ba.member_id=m.id
		where m.admin_id=$1 and m.deleted_at is null and m.active
		union all
		select 'guest',ba.id,ba.display_name,ba.phone,ba.id,'' from billing_accounts ba
		where ba.admin_id=$1 and ba.kind='guest' and ba.active
		union all
		select 'player',p.session_id||':'||p.id::text,p.name,'',coalesce(p.billing_account_id,''),coalesce(s.name,p.session_id)
		from players p join sessions s on s.id=p.session_id
		where s.admin_id=$1 and p.active and p.member_id is null
		  and coalesce(s.usage_started_at,s.created_at) >= date_trunc('day',now() at time zone 'Asia/Bangkok') at time zone 'Asia/Bangkok'
		order by 3`, adminID)
	if err != nil {
		return items, err
	}
	defer rows.Close()
	for rows.Next() {
		var kind, id, name, phone, accountID, sessionName string
		if err = rows.Scan(&kind, &id, &name, &phone, &accountID, &sessionName); err != nil {
			return items, err
		}
		items = append(items, map[string]any{"kind": kind, "id": id, "name": name, "phone": displayPhone(phone), "billingAccountId": accountID, "sessionName": sessionName})
	}
	return items, rows.Err()
}

func (a *app) listPOSStockMovements(ctx context.Context, adminID string, limit int) ([]map[string]any, error) {
	if limit < 1 || limit > 200 {
		limit = 100
	}
	items, _, err := a.listPOSStockMovementsPage(ctx, adminID, posStockMovementFilters{Page: 1, PageSize: limit})
	return items, err
}

type posStockMovementFilters struct {
	Page          int
	PageSize      int
	Search        string
	MovementType  string
	StockLocation string
	ProductID     string
}

const posStockMovementTypeSQL = `case
	when m.reason='restock_cancel' then 'out'
	when m.reason='stock_out_cancel' then 'in'
	when coalesce(b.mode,'')<>'' then b.mode
	when m.reason in ('restock','void') then 'in'
	when m.reason='sale' then 'out'
	else 'adjust'
end`

func normalizePOSStockMovementFilters(filters posStockMovementFilters) posStockMovementFilters {
	if filters.Page < 1 {
		filters.Page = 1
	}
	if filters.PageSize < 1 {
		filters.PageSize = 20
	} else if filters.PageSize > 100 {
		filters.PageSize = 100
	}
	filters.Search = strings.TrimSpace(filters.Search)
	filters.ProductID = strings.TrimSpace(filters.ProductID)
	if !validStockLocation(filters.StockLocation) {
		filters.StockLocation = ""
	}
	switch filters.MovementType {
	case "in", "out", "adjust", "transfer":
	default:
		filters.MovementType = ""
	}
	return filters
}

func (a *app) listPOSStockMovementsPage(ctx context.Context, adminID string, rawFilters posStockMovementFilters) ([]map[string]any, int, error) {
	filters := normalizePOSStockMovementFilters(rawFilters)
	searchPattern := "%" + filters.Search + "%"
	filterSQL := `m.admin_id=$1
		and ($2='' or m.stock_location=$2)
		and ($3='' or ` + posStockMovementTypeSQL + `=$3)
		and ($4='' or m.product_id=$4)
		and ($5='' or p.name ilike $6 or p.sku ilike $6 or coalesce(b.name,'') ilike $6 or coalesce(b.external_reference_no,'') ilike $6 or m.reason ilike $6 or m.note ilike $6 or coalesce(b.supplier_name,'') ilike $6)`
	args := []any{adminID, filters.StockLocation, filters.MovementType, filters.ProductID, filters.Search, searchPattern}
	var total int
	if err := a.db.QueryRowContext(ctx, `select count(*) from pos_stock_movements m join pos_products p on p.id=m.product_id left join pos_stock_batches b on b.id=m.batch_id where `+filterSQL, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	items := []map[string]any{}
	queryArgs := append(args, filters.PageSize, (filters.Page-1)*filters.PageSize)
	rows, err := a.db.QueryContext(ctx, `select m.id,m.product_id,p.name,p.sku,m.delta,m.balance,m.reason,m.note,coalesce(m.sale_id,''),coalesce(m.batch_id,''),coalesce(b.name,''),coalesce(b.supplier_name,''),coalesce(b.mode,''),m.unit_cost_satang,m.gross_total_satang,m.allocated_discount_satang,m.net_total_satang,m.previous_cost_satang,m.resulting_cost_satang,to_char(m.created_at at time zone 'Asia/Bangkok','YYYY-MM-DD HH24:MI'),m.actor_id,m.actor_type,m.actor_name,m.stock_location,coalesce(m.reversal_of_movement_id,0),coalesce((select reversal.id from pos_stock_movements reversal where reversal.reversal_of_movement_id=m.id limit 1),0) from pos_stock_movements m join pos_products p on p.id=m.product_id left join pos_stock_batches b on b.id=m.batch_id where `+filterSQL+` order by m.created_at desc,m.id desc limit $7 offset $8`, queryArgs...)
	if err != nil {
		return items, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, reversalOfMovementID, reversedByMovementID int64
		var productID, productName, sku, reason, note, saleID, batchID, referenceNo, supplierName, batchMode, createdAt, actorID, actorType, actorName, stockLocation string
		var delta, balance int
		var unitCostSatang, grossTotalSatang, allocatedDiscountSatang, netTotalSatang, previousCostSatang, resultingCostSatang int64
		if err = rows.Scan(&id, &productID, &productName, &sku, &delta, &balance, &reason, &note, &saleID, &batchID, &referenceNo, &supplierName, &batchMode, &unitCostSatang, &grossTotalSatang, &allocatedDiscountSatang, &netTotalSatang, &previousCostSatang, &resultingCostSatang, &createdAt, &actorID, &actorType, &actorName, &stockLocation, &reversalOfMovementID, &reversedByMovementID); err != nil {
			return items, 0, err
		}
		movementType := batchMode
		if reason == "restock_cancel" {
			movementType = "out"
		} else if reason == "stock_out_cancel" {
			movementType = "in"
		} else if movementType == "" && (reason == "restock" || reason == "void") {
			movementType = "in"
		} else if movementType == "" && reason == "sale" {
			movementType = "out"
		} else if movementType == "" {
			movementType = "adjust"
		}
		items = append(items, map[string]any{"id": id, "referenceNo": referenceNo, "batchId": batchID, "productId": productID, "productName": productName, "productSku": sku, "type": movementType, "quantity": delta, "beforeStock": balance - delta, "afterStock": balance, "delta": delta, "balance": balance, "reason": reason, "note": note, "supplierName": supplierName, "saleId": saleID, "stockLocation": stockLocation, "unitCostSatang": unitCostSatang, "grossTotalSatang": grossTotalSatang, "allocatedDiscountSatang": allocatedDiscountSatang, "netTotalSatang": netTotalSatang, "previousCostSatang": previousCostSatang, "resultingCostSatang": resultingCostSatang, "createdAt": createdAt, "actorId": actorID, "actorType": actorType, "actorName": actorName, "reversalOfMovementId": reversalOfMovementID, "reversedByMovementId": reversedByMovementID})
	}
	return items, total, rows.Err()
}

func (a *app) listPOSStockBatches(ctx context.Context, adminID string, limit int) ([]posStockBatchRecord, error) {
	if limit < 1 || limit > 200 {
		limit = 100
	}
	items := []posStockBatchRecord{}
	rows, err := a.db.QueryContext(ctx, `select id,name,mode,note,total_cost_thb,coalesce(supplier_id,''),supplier_name,external_reference_no,discount_type,discount_rate_bps,gross_total_satang,discount_satang,net_total_satang,total_cost_satang,to_char(created_at at time zone 'Asia/Bangkok','YYYY-MM-DD HH24:MI'),actor_id,actor_type,actor_name,stock_location,coalesce(source_stock_location,''),coalesce(destination_stock_location,''),status,coalesce(to_char(cancelled_at at time zone 'Asia/Bangkok','YYYY-MM-DD HH24:MI'),''),cancelled_by_id,cancelled_by_type,cancelled_by_name,cancel_reason from pos_stock_batches where admin_id=$1 order by created_at desc,id desc limit $2`, adminID, limit)
	if err != nil {
		return items, err
	}
	defer rows.Close()
	for rows.Next() {
		var item posStockBatchRecord
		if err = rows.Scan(&item.ID, &item.Name, &item.Mode, &item.Note, &item.TotalCostTHB, &item.SupplierID, &item.SupplierName, &item.ExternalReferenceNo, &item.DiscountType, &item.DiscountRateBPS, &item.GrossTotalSatang, &item.DiscountSatang, &item.NetTotalSatang, &item.TotalCostSatang, &item.CreatedAt, &item.ActorID, &item.ActorType, &item.ActorName, &item.StockLocation, &item.SourceStockLocation, &item.DestinationStockLocation, &item.Status, &item.CancelledAt, &item.CancelledByID, &item.CancelledByType, &item.CancelledByName, &item.CancelReason); err != nil {
			return items, err
		}
		item.CanCancel = item.Status == "active" && (item.Mode == "in" || item.Mode == "out")
		item.Items = []posStockBatchItemRecord{}
		movementRows, queryErr := a.db.QueryContext(ctx, `select m.id,m.product_id,p.name,p.sku,m.delta,m.balance,m.unit_cost_thb,m.total_cost_thb,m.previous_cost_thb,m.resulting_cost_thb,m.unit_cost_satang,m.gross_total_satang,m.allocated_discount_satang,m.net_total_satang,m.previous_cost_satang,m.resulting_cost_satang from pos_stock_movements m join pos_products p on p.id=m.product_id where m.batch_id=$1 and m.reversal_of_movement_id is null order by m.id`, item.ID)
		if queryErr != nil {
			return items, queryErr
		}
		for movementRows.Next() {
			var movement posStockBatchItemRecord
			if queryErr = movementRows.Scan(&movement.ID, &movement.ProductID, &movement.ProductName, &movement.ProductSKU, &movement.Delta, &movement.Balance, &movement.UnitCostTHB, &movement.TotalCostTHB, &movement.PreviousCostTHB, &movement.ResultingCostTHB, &movement.UnitCostSatang, &movement.GrossTotalSatang, &movement.AllocatedDiscountSatang, &movement.NetTotalSatang, &movement.PreviousCostSatang, &movement.ResultingCostSatang); queryErr != nil {
				movementRows.Close()
				return items, queryErr
			}
			if item.Mode == "transfer" && movement.Delta < 0 {
				continue
			}
			item.Items = append(item.Items, movement)
		}
		queryErr = movementRows.Err()
		movementRows.Close()
		if queryErr != nil {
			return items, queryErr
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func stockListLimit(r *http.Request) int {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit < 1 || limit > 200 {
		return 100
	}
	return limit
}

func (a *app) writePOSStockBatches(w http.ResponseWriter, r *http.Request, adminID string) {
	items, err := a.listPOSStockBatches(r.Context(), adminID, stockListLimit(r))
	if err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	location := strings.TrimSpace(r.URL.Query().Get("stockLocation"))
	if validStockLocation(location) {
		filtered := items[:0]
		for _, item := range items {
			if item.StockLocation == location || item.SourceStockLocation == location || item.DestinationStockLocation == location {
				filtered = append(filtered, item)
			}
		}
		items = filtered
	}
	writeJSON(w, 200, map[string]any{"items": items})
}

func (a *app) writePOSStockMovements(w http.ResponseWriter, r *http.Request, adminID string) {
	page, pageSize, _ := paginationParams(r, 20, 100)
	if r.URL.Query().Get("pageSize") == "" && r.URL.Query().Get("limit") != "" {
		pageSize = stockListLimit(r)
	}
	filters := posStockMovementFilters{
		Page:          page,
		PageSize:      pageSize,
		Search:        r.URL.Query().Get("search"),
		MovementType:  strings.TrimSpace(r.URL.Query().Get("type")),
		StockLocation: strings.TrimSpace(r.URL.Query().Get("stockLocation")),
		ProductID:     r.URL.Query().Get("productId"),
	}
	filters = normalizePOSStockMovementFilters(filters)
	items, total, err := a.listPOSStockMovementsPage(r.Context(), adminID, filters)
	if err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	writeJSON(w, 200, map[string]any{"items": items, "page": filters.Page, "pageSize": filters.PageSize, "total": total, "totalPages": (total + filters.PageSize - 1) / filters.PageSize})
}

func (a *app) writePOSStockSummary(w http.ResponseWriter, r *http.Request, adminID string) {
	var productCount, totalUnits, lowStockCount, outOfStockCount, batchCount, movementCount int
	var inventoryCostSatang, inventoryRetailSatang int64
	location := r.URL.Query().Get("stockLocation")
	if !validStockLocation(location) {
		settings, _ := a.ensurePOSSettings(r.Context(), adminID)
		location = settings.SaleStockLocation
	}
	stockExpression := "stock_quantity"
	if location == "secondary" {
		stockExpression = "secondary_stock_quantity"
	}
	err := a.db.QueryRowContext(r.Context(), `select count(*),coalesce(sum(`+stockExpression+`),0),coalesce(sum(`+stockExpression+`*cost_satang),0),coalesce(sum(`+stockExpression+`*price_satang),0),count(*) filter (where `+stockExpression+`>0 and `+stockExpression+`<=low_stock_threshold),count(*) filter (where `+stockExpression+`<=0) from pos_products where admin_id=$1 and deleted_at is null and track_stock`, adminID).Scan(&productCount, &totalUnits, &inventoryCostSatang, &inventoryRetailSatang, &lowStockCount, &outOfStockCount)
	if err == nil {
		err = a.db.QueryRowContext(r.Context(), `select (select count(*) from pos_stock_batches where admin_id=$1),(select count(*) from pos_stock_movements where admin_id=$1)`, adminID).Scan(&batchCount, &movementCount)
	}
	if err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	writeJSON(w, 200, map[string]any{"productCount": productCount, "totalUnits": totalUnits, "inventoryCostSatang": inventoryCostSatang, "inventoryRetailSatang": inventoryRetailSatang, "lowStockCount": lowStockCount, "outOfStockCount": outOfStockCount, "batchCount": batchCount, "movementCount": movementCount})
}

func (a *app) posReport(ctx context.Context, adminID string) (map[string]any, error) {
	result := map[string]any{"salesThb": 0, "costThb": 0, "grossProfitThb": 0, "costSatang": int64(0), "grossProfitSatang": int64(0), "cashThb": 0, "promptPayThb": 0, "outstandingThb": 0, "lowStockCount": 0}
	var sales, cash, promptpay, outstanding, low int
	var costSatang int64
	settings, _ := a.ensurePOSSettings(ctx, adminID)
	stockExpression := "stock_quantity"
	if settings.SaleStockLocation == "secondary" && settings.SecondaryStockEnabled {
		stockExpression = "secondary_stock_quantity"
	}
	err := a.db.QueryRowContext(ctx, `
		select
			coalesce(sum(s.total_thb) filter (where s.status='paid' and s.created_at >= date_trunc('day',now() at time zone 'Asia/Bangkok') at time zone 'Asia/Bangkok'),0),
			coalesce(sum(s.cost_satang) filter (where s.status='paid' and s.created_at >= date_trunc('day',now() at time zone 'Asia/Bangkok') at time zone 'Asia/Bangkok'),0),
			coalesce((select sum(amount_thb) from billing_payments where admin_id=$1 and status='paid' and method='cash' and created_at >= date_trunc('day',now() at time zone 'Asia/Bangkok') at time zone 'Asia/Bangkok'),0),
			coalesce((select sum(amount_thb) from billing_payments where admin_id=$1 and status='paid' and method='promptpay' and created_at >= date_trunc('day',now() at time zone 'Asia/Bangkok') at time zone 'Asia/Bangkok'),0),
			coalesce((select sum(total_thb) from pos_sales where admin_id=$1 and status='open'),0),
			(select count(*) from pos_products where admin_id=$1 and active and track_stock and `+stockExpression+`<=low_stock_threshold)
		from pos_sales s
		where s.admin_id=$1`, adminID).Scan(&sales, &costSatang, &cash, &promptpay, &outstanding, &low)
	if err != nil {
		return result, err
	}
	grossProfitSatang := int64(sales)*100 - costSatang
	result["salesThb"], result["costThb"], result["grossProfitThb"] = sales, roundedBaht(costSatang), roundedBaht(grossProfitSatang)
	result["costSatang"], result["grossProfitSatang"] = costSatang, grossProfitSatang
	result["cashThb"], result["promptPayThb"], result["outstandingThb"], result["lowStockCount"] = cash, promptpay, outstanding, low
	return result, nil
}

func (a *app) writePOSOverview(w http.ResponseWriter, r *http.Request, adminID string) {
	settings, err := a.ensurePOSSettings(r.Context(), adminID)
	if err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	products, err := a.listPOSProducts(r.Context(), adminID)
	if err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	sales, err := a.listPOSSales(r.Context(), adminID, "", 100, 0)
	if err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	customers, _ := a.listPOSCustomers(r.Context(), adminID)
	movements, _ := a.listPOSStockMovements(r.Context(), adminID, 100)
	stockBatches, _ := a.listPOSStockBatches(r.Context(), adminID, 100)
	report, _ := a.posReport(r.Context(), adminID)
	categories, _ := a.listPOSCategories(r.Context(), adminID)
	units, _ := a.listPOSUnits(r.Context(), adminID)
	writeJSON(w, 200, map[string]any{"enabled": a.features(r.Context(), adminID).POSEnabled, "settings": settings, "products": products, "categories": categories, "units": units, "sales": sales, "customers": customers, "stockMovements": movements, "stockBatches": stockBatches, "report": report})
}

func (a *app) writePOSDashboard(w http.ResponseWriter, r *http.Request, adminID string) {
	settings, _ := a.ensurePOSSettings(r.Context(), adminID)
	stockExpression := "stock_quantity"
	if settings.SaleStockLocation == "secondary" && settings.SecondaryStockEnabled {
		stockExpression = "secondary_stock_quantity"
	}
	rangeKey := strings.TrimSpace(r.URL.Query().Get("range"))
	days := 1
	if rangeKey == "1w" {
		days = 7
	} else if rangeKey == "1m" {
		days = 30
	} else {
		rangeKey = "1d"
	}
	location, err := time.LoadLocation("Asia/Bangkok")
	if err != nil {
		location = time.FixedZone("Asia/Bangkok", 7*60*60)
	}
	now := time.Now().In(location)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, location)
	start := today.AddDate(0, 0, -(days - 1))
	end := now
	previousStart := start.AddDate(0, 0, -days)
	previousEnd := previousStart.Add(end.Sub(start))

	var salesSatang, previousSalesSatang, costSatang int64
	var completedBills int
	err = a.db.QueryRowContext(r.Context(), `
		with scoped as (
			select s.total_satang,s.cost_satang,coalesce(bp.created_at,s.updated_at,s.created_at) paid_at
			from pos_sales s left join billing_payments bp on bp.id=s.payment_id
			where s.admin_id=$1 and s.status='paid'
		)
		select coalesce(sum(total_satang) filter(where paid_at >= $2 and paid_at <= $3),0),
			coalesce(sum(cost_satang) filter(where paid_at >= $2 and paid_at <= $3),0),
			count(*) filter(where paid_at >= $2 and paid_at <= $3),
			coalesce(sum(total_satang) filter(where paid_at >= $4 and paid_at < $5),0)
		from scoped`, adminID, start, end, previousStart, previousEnd).Scan(&salesSatang, &costSatang, &completedBills, &previousSalesSatang)
	if err != nil {
		writePOSInternalError(w, r, err)
		return
	}

	var heldCount, lowStockCount int
	err = a.db.QueryRowContext(r.Context(), `
		select
			(select count(*) from billing_accounts ba join members m on m.id=ba.member_id
			 where ba.admin_id=$1 and ba.kind='member' and ba.active and m.active and m.deleted_at is null
			 and (exists(select 1 from pos_sales ps where ps.billing_account_id=ba.id and ps.status='open')
			 or exists(select 1 from players p join sessions s on s.id=p.session_id where s.admin_id=ba.admin_id and p.active and not p.paid and p.billing_account_id=ba.id) or exists(select 1 from players p join sessions s on s.id=p.session_id where s.admin_id=ba.admin_id and p.active and not p.paid and p.member_id=ba.member_id))),
			(select count(*) from pos_products where admin_id=$1 and active and track_stock and deleted_at is null and `+stockExpression+`<=low_stock_threshold)`, adminID).Scan(&heldCount, &lowStockCount)
	if err != nil {
		writePOSInternalError(w, r, err)
		return
	}

	lowStockItems := []map[string]any{}
	rows, err := a.db.QueryContext(r.Context(), `select id,name,sku,`+stockExpression+`,low_stock_threshold,unit,`+posProductImageProjection+` from pos_products where admin_id=$1 and active and track_stock and deleted_at is null and `+stockExpression+`<=low_stock_threshold order by `+stockExpression+`,lower(name) limit 20`, adminID)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var id, name, sku, unit, imageData string
			var stock, threshold int
			if rows.Scan(&id, &name, &sku, &stock, &threshold, &unit, &imageData) == nil {
				lowStockItems = append(lowStockItems, map[string]any{"id": id, "name": name, "sku": sku, "stock": stock, "lowStockThreshold": threshold, "unit": unit, "imageData": imageData})
			}
		}
	}

	timelineCount, bucketHours := days, 24
	if days == 1 {
		timelineCount, bucketHours = 12, 2
	}
	timelineValues := make([]int64, timelineCount)
	timelineRows, queryErr := a.db.QueryContext(r.Context(), `select coalesce(bp.created_at,s.updated_at,s.created_at),s.total_satang from pos_sales s left join billing_payments bp on bp.id=s.payment_id where s.admin_id=$1 and s.status='paid' and coalesce(bp.created_at,s.updated_at,s.created_at) >= $2 and coalesce(bp.created_at,s.updated_at,s.created_at) <= $3 order by 1`, adminID, start, end)
	if queryErr == nil {
		defer timelineRows.Close()
		for timelineRows.Next() {
			var paidAt time.Time
			var total int64
			if timelineRows.Scan(&paidAt, &total) != nil {
				continue
			}
			localPaidAt := paidAt.In(location)
			index := int(localPaidAt.Sub(start).Hours()) / bucketHours
			if days > 1 {
				index = int(localPaidAt.Sub(start).Hours()) / 24
			}
			if index >= 0 && index < len(timelineValues) {
				timelineValues[index] += total
			}
		}
	}
	timeline := make([]map[string]any, 0, timelineCount)
	peakLabel, peakSatang := "-", int64(0)
	for index, amount := range timelineValues {
		point := start.Add(time.Duration(index*bucketHours) * time.Hour)
		label := point.Format("15:04")
		if days > 1 {
			label = point.Format("02/01")
		}
		timeline = append(timeline, map[string]any{"label": label, "amountSatang": amount})
		if amount > peakSatang {
			peakSatang, peakLabel = amount, label
		}
	}

	categories := []map[string]any{}
	categoryRows, queryErr := a.db.QueryContext(r.Context(), `
		select coalesce(nullif(c.name,''),nullif(p.category,''),'ไม่ระบุหมวดหมู่'),
			coalesce(sum(round(i.line_total_satang::numeric*s.total_satang/nullif(s.subtotal_satang,0))),0)::bigint,
			coalesce(sum(i.quantity),0)::bigint
		from pos_sales s
		join pos_sale_items i on i.sale_id=s.id
		left join pos_products p on p.id=i.product_id
		left join pos_categories c on c.admin_id=s.admin_id and (c.id=p.category or lower(c.name)=lower(p.category))
		left join billing_payments bp on bp.id=s.payment_id
		where s.admin_id=$1 and s.status='paid' and coalesce(bp.created_at,s.updated_at,s.created_at) >= $2 and coalesce(bp.created_at,s.updated_at,s.created_at) <= $3
		group by 1 order by 2 desc,1 limit 5`, adminID, start, end)
	if queryErr == nil {
		defer categoryRows.Close()
		for categoryRows.Next() {
			var name string
			var total, quantity int64
			if categoryRows.Scan(&name, &total, &quantity) == nil {
				categories = append(categories, map[string]any{"name": name, "totalSatang": total, "quantity": quantity})
			}
		}
	}

	recentSales := []map[string]any{}
	recentRows, queryErr := a.db.QueryContext(r.Context(), `
		select s.id,coalesce(s.payment_id,''),s.buyer_name,s.total_satang,coalesce(bp.method,'cash'),s.created_by_name,
			coalesce(sum(i.quantity),0)::bigint,to_char(coalesce(bp.created_at,s.updated_at,s.created_at) at time zone 'Asia/Bangkok','YYYY-MM-DD HH24:MI')
		from pos_sales s left join billing_payments bp on bp.id=s.payment_id left join pos_sale_items i on i.sale_id=s.id
		where s.admin_id=$1 and s.status='paid' and coalesce(bp.created_at,s.updated_at,s.created_at) >= $2 and coalesce(bp.created_at,s.updated_at,s.created_at) <= $3
		group by s.id,bp.method,bp.created_at order by coalesce(bp.created_at,s.updated_at,s.created_at) desc,s.id desc limit 5`, adminID, start, end)
	if queryErr == nil {
		defer recentRows.Close()
		for recentRows.Next() {
			var id, paymentID, buyerName, method, actorName, createdAt string
			var totalSatang, itemCount int64
			if recentRows.Scan(&id, &paymentID, &buyerName, &totalSatang, &method, &actorName, &itemCount, &createdAt) == nil {
				recentSales = append(recentSales, map[string]any{"id": id, "paymentId": paymentID, "buyerName": buyerName, "totalSatang": totalSatang, "method": method, "actorName": actorName, "itemCount": itemCount, "createdAt": createdAt})
			}
		}
	}

	changePercent := float64(0)
	if previousSalesSatang > 0 {
		changePercent = float64(salesSatang-previousSalesSatang) * 100 / float64(previousSalesSatang)
	} else if salesSatang > 0 {
		changePercent = 100
	}
	averageBillSatang := int64(0)
	if completedBills > 0 {
		averageBillSatang = (salesSatang + int64(completedBills)/2) / int64(completedBills)
	}
	writeJSON(w, 200, map[string]any{
		"range": rangeKey, "from": start.Format(time.RFC3339), "to": end.Format(time.RFC3339),
		"salesSatang": salesSatang, "previousSalesSatang": previousSalesSatang, "salesChangePercent": changePercent,
		"costSatang": costSatang, "grossProfitSatang": salesSatang - costSatang,
		"completedBills": completedBills, "averageBillSatang": averageBillSatang,
		"heldCount": heldCount, "lowStockCount": lowStockCount, "lowStockItems": lowStockItems,
		"timeline": timeline, "peakLabel": peakLabel, "categories": categories, "recentSales": recentSales,
	})
}

func posReportPeriod(values url.Values) (string, time.Time, time.Time, string, string, error) {
	location, err := time.LoadLocation("Asia/Bangkok")
	if err != nil {
		location = time.FixedZone("Asia/Bangkok", 7*60*60)
	}
	now := time.Now().In(location)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, location)
	rangeKey := strings.TrimSpace(values.Get("range"))
	start, end := today, now
	startDate, endDate := today.Format("2006-01-02"), today.Format("2006-01-02")
	switch rangeKey {
	case "week":
		weekday := (int(today.Weekday()) + 6) % 7
		start = today.AddDate(0, 0, -weekday)
		startDate = start.Format("2006-01-02")
	case "month":
		start = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, location)
		startDate = start.Format("2006-01-02")
	case "custom":
		startDate, endDate = strings.TrimSpace(values.Get("startDate")), strings.TrimSpace(values.Get("endDate"))
		start, err = time.ParseInLocation("2006-01-02", startDate, location)
		if err != nil {
			return "", time.Time{}, time.Time{}, "", "", errors.New("วันที่เริ่มต้นไม่ถูกต้อง")
		}
		endDay, parseErr := time.ParseInLocation("2006-01-02", endDate, location)
		if parseErr != nil {
			return "", time.Time{}, time.Time{}, "", "", errors.New("วันที่สิ้นสุดไม่ถูกต้อง")
		}
		if endDay.Before(start) {
			return "", time.Time{}, time.Time{}, "", "", errors.New("วันที่สิ้นสุดต้องไม่น้อยกว่าวันที่เริ่มต้น")
		}
		end = endDay.AddDate(0, 0, 1)
	default:
		rangeKey = "day"
	}
	return rangeKey, start, end, startDate, endDate, nil
}

func (a *app) writePOSReports(w http.ResponseWriter, r *http.Request, adminID string) {
	rangeKey, start, end, startDate, endDate, err := posReportPeriod(r.URL.Query())
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	topPage, _ := strconv.Atoi(r.URL.Query().Get("topPage"))
	vatPage, _ := strconv.Atoi(r.URL.Query().Get("vatPage"))
	if topPage < 1 {
		topPage = 1
	}
	if vatPage < 1 {
		vatPage = 1
	}
	topPageSize, vatPageSize := 20, 25
	if r.URL.Query().Get("exportAll") == "1" {
		topPage, vatPage, topPageSize, vatPageSize = 1, 1, 1_000_000, 1_000_000
	}
	stockLocation := reportStockLocation(r.URL.Query())
	stockClause := reportSaleStockClause("s", stockLocation)
	topSearch := strings.TrimSpace(r.URL.Query().Get("topSearch"))
	vatSearch := strings.TrimSpace(r.URL.Query().Get("vatSearch"))
	var totalSales, totalSubtotal, totalDiscount, totalVAT, totalCOGS int64
	var completedBills int
	err = a.db.QueryRowContext(r.Context(), `
		select coalesce(sum(s.total_satang),0),coalesce(sum(s.subtotal_satang),0),coalesce(sum(s.discount_satang),0),
			coalesce(sum(s.vat_satang),0),coalesce(sum(s.cost_satang),0),count(*)
		from pos_sales s left join billing_payments bp on bp.id=s.payment_id
		where s.admin_id=$1 and s.status='paid' and coalesce(bp.created_at,s.updated_at,s.created_at)>=$2 and coalesce(bp.created_at,s.updated_at,s.created_at)<$3`+stockClause, adminID, start, end).Scan(&totalSales, &totalSubtotal, &totalDiscount, &totalVAT, &totalCOGS, &completedBills)
	if err != nil {
		writePOSInternalError(w, r, err)
		return
	}

	var topSellersTotal int
	err = a.db.QueryRowContext(r.Context(), `select count(*) from (
		select 1 from pos_sales s join pos_sale_items i on i.sale_id=s.id left join billing_payments bp on bp.id=s.payment_id
		where s.admin_id=$1 and s.status='paid' and coalesce(bp.created_at,s.updated_at,s.created_at)>=$2 and coalesce(bp.created_at,s.updated_at,s.created_at)<$3
		and ($4='' or i.product_name ilike '%%'||$4||'%%' or i.sku ilike '%%'||$4||'%%')`+stockClause+`
		group by i.product_id,i.product_name,i.sku) ranked`, adminID, start, end, topSearch).Scan(&topSellersTotal)
	if err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	topSellers := []map[string]any{}
	rows, err := a.db.QueryContext(r.Context(), `
		select coalesce(i.product_id,''),i.product_name,i.sku,coalesce(sum(i.quantity),0)::bigint,
			coalesce(sum(i.line_total_satang),0)::bigint,coalesce(sum(i.unit_cost_satang*i.quantity),0)::bigint
		from pos_sales s join pos_sale_items i on i.sale_id=s.id left join billing_payments bp on bp.id=s.payment_id
		where s.admin_id=$1 and s.status='paid' and coalesce(bp.created_at,s.updated_at,s.created_at)>=$2 and coalesce(bp.created_at,s.updated_at,s.created_at)<$3
		and ($4='' or i.product_name ilike '%%'||$4||'%%' or i.sku ilike '%%'||$4||'%%')`+stockClause+`
		group by i.product_id,i.product_name,i.sku order by 4 desc,5 desc,lower(i.product_name) limit $5 offset $6`, adminID, start, end, topSearch, topPageSize, (topPage-1)*topPageSize)
	if err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	for rows.Next() {
		var id, name, sku string
		var quantity, revenue, cost int64
		if err = rows.Scan(&id, &name, &sku, &quantity, &revenue, &cost); err != nil {
			writePOSInternalError(w, r, err)
			return
		}
		topSellers = append(topSellers, map[string]any{"id": id, "name": name, "sku": sku, "quantity": quantity, "revenueSatang": revenue, "costSatang": cost, "profitSatang": revenue - cost})
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		writePOSInternalError(w, r, err)
		return
	}
	rows.Close()

	paymentStats := map[string]int64{"cashSatang": 0, "promptPaySatang": 0}
	var cashSatang, promptPaySatang int64
	err = a.db.QueryRowContext(r.Context(), `
		select coalesce(sum(s.total_satang) filter(where coalesce(bp.method,'cash')='cash'),0),coalesce(sum(s.total_satang) filter(where bp.method='promptpay'),0)
		from pos_sales s left join billing_payments bp on bp.id=s.payment_id
		where s.admin_id=$1 and s.status='paid' and (bp.id is null or bp.status='paid') and coalesce(bp.created_at,s.updated_at,s.created_at)>=$2 and coalesce(bp.created_at,s.updated_at,s.created_at)<$3`+stockClause, adminID, start, end).Scan(&cashSatang, &promptPaySatang)
	if err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	paymentStats["cashSatang"], paymentStats["promptPaySatang"] = cashSatang, promptPaySatang

	var vatSalesTotal int
	err = a.db.QueryRowContext(r.Context(), `select count(*) from pos_sales s left join billing_payments bp on bp.id=s.payment_id
		where s.admin_id=$1 and s.status='paid' and coalesce(bp.created_at,s.updated_at,s.created_at)>=$2 and coalesce(bp.created_at,s.updated_at,s.created_at)<$3
		and ($4='' or s.buyer_name ilike '%%'||$4||'%%' or s.created_by_name ilike '%%'||$4||'%%')`+stockClause, adminID, start, end, vatSearch).Scan(&vatSalesTotal)
	if err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	salesRows := []map[string]any{}
	saleRows, err := a.db.QueryContext(r.Context(), `
		select s.id,coalesce(s.payment_id,''),to_char(coalesce(bp.created_at,s.updated_at,s.created_at) at time zone 'Asia/Bangkok','YYYY-MM-DD HH24:MI'),
			s.subtotal_satang,s.discount_satang,s.net_before_vat_satang,s.vat_satang,s.total_satang,s.vat_rate_bps,s.prices_include_tax,
			coalesce(bp.method,'cash'),coalesce(sum(i.quantity),0)::bigint,s.created_by_name,s.buyer_name
		from pos_sales s left join billing_payments bp on bp.id=s.payment_id left join pos_sale_items i on i.sale_id=s.id
		where s.admin_id=$1 and s.status='paid' and coalesce(bp.created_at,s.updated_at,s.created_at)>=$2 and coalesce(bp.created_at,s.updated_at,s.created_at)<$3
		and ($4='' or s.buyer_name ilike '%%'||$4||'%%' or s.created_by_name ilike '%%'||$4||'%%')`+stockClause+`
		group by s.id,bp.created_at,bp.method order by coalesce(bp.created_at,s.updated_at,s.created_at),s.id limit $5 offset $6`, adminID, start, end, vatSearch, vatPageSize, (vatPage-1)*vatPageSize)
	if err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	for saleRows.Next() {
		var id, paymentID, createdAt, method, actorName, buyerName string
		var subtotal, discount, netBeforeVAT, vat, total, itemCount int64
		var vatRateBPS int
		var pricesIncludeTax bool
		if err = saleRows.Scan(&id, &paymentID, &createdAt, &subtotal, &discount, &netBeforeVAT, &vat, &total, &vatRateBPS, &pricesIncludeTax, &method, &itemCount, &actorName, &buyerName); err != nil {
			writePOSInternalError(w, r, err)
			return
		}
		salesRows = append(salesRows, map[string]any{"id": id, "paymentId": paymentID, "createdAt": createdAt, "subtotalSatang": subtotal, "discountSatang": discount, "netBeforeVatSatang": netBeforeVAT, "vatSatang": vat, "totalSatang": total, "vatRateBps": vatRateBPS, "pricesIncludeTax": pricesIncludeTax, "method": method, "itemCount": itemCount, "actorName": actorName, "buyerName": buyerName})
	}
	if err = saleRows.Err(); err != nil {
		saleRows.Close()
		writePOSInternalError(w, r, err)
		return
	}
	saleRows.Close()

	averageBill := int64(0)
	if completedBills > 0 {
		averageBill = (totalSales + int64(completedBills)/2) / int64(completedBills)
	}
	profit := totalSales - totalCOGS
	writeJSON(w, 200, map[string]any{
		"range": rangeKey, "startDate": startDate, "endDate": endDate, "stockLocation": stockLocation,
		"summary":    map[string]any{"totalSalesSatang": totalSales, "totalSubtotalSatang": totalSubtotal, "totalDiscountSatang": totalDiscount, "totalVatSatang": totalVAT, "totalCogsSatang": totalCOGS, "grossProfitSatang": profit, "completedBills": completedBills, "averageBillSatang": averageBill},
		"topSellers": topSellers, "paymentStats": paymentStats, "sales": salesRows,
		"topSellersPagination": map[string]any{"page": topPage, "pageSize": topPageSize, "total": topSellersTotal, "totalPages": (topSellersTotal + topPageSize - 1) / topPageSize},
		"salesPagination":      map[string]any{"page": vatPage, "pageSize": vatPageSize, "total": vatSalesTotal, "totalPages": (vatSalesTotal + vatPageSize - 1) / vatPageSize},
	})
}

func posReportPagination(values url.Values, pageKey string, defaultSize int) (int, int) {
	page, _ := strconv.Atoi(values.Get(pageKey))
	pageSize, _ := strconv.Atoi(values.Get("pageSize"))
	if page < 1 {
		page = 1
	}
	if pageSize < 5 || pageSize > 100 {
		pageSize = defaultSize
	}
	if values.Get("exportAll") == "1" {
		return 1, 1_000_000
	}
	return page, pageSize
}

func reportStockLocation(values url.Values) string {
	value := strings.TrimSpace(values.Get("stockLocation"))
	if validStockLocation(value) {
		return value
	}
	return "all"
}

func reportSaleStockClause(alias, location string) string {
	if location == "primary" {
		return " and " + alias + ".stock_location='primary'"
	}
	if location == "secondary" {
		return " and " + alias + ".stock_location='secondary'"
	}
	return ""
}

func (a *app) writePOSSoldProductsReport(w http.ResponseWriter, r *http.Request, adminID string) {
	rangeKey, start, end, startDate, endDate, err := posReportPeriod(r.URL.Query())
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	page, pageSize := posReportPagination(r.URL.Query(), "page", 25)
	search := strings.TrimSpace(r.URL.Query().Get("search"))
	stockLocation := reportStockLocation(r.URL.Query())
	base := `from pos_sales s join pos_sale_items i on i.sale_id=s.id left join billing_payments bp on bp.id=s.payment_id
		where s.admin_id=$1 and s.status='paid' and coalesce(bp.created_at,s.updated_at,s.created_at)>=$2 and coalesce(bp.created_at,s.updated_at,s.created_at)<$3
		and ($4='' or i.product_name ilike '%%'||$4||'%%' or i.sku ilike '%%'||$4||'%%')` + reportSaleStockClause("s", stockLocation)
	var total int
	if err = a.db.QueryRowContext(r.Context(), `select count(*) from (select 1 `+base+` group by i.product_id,i.product_name) q`, adminID, start, end, search).Scan(&total); err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	items := []map[string]any{}
	rows, err := a.db.QueryContext(r.Context(), `select coalesce(i.product_id,''),i.product_name,sum(i.quantity)::bigint,count(distinct s.id)::bigint,coalesce(sum(round(i.line_total_satang::numeric*s.total_satang/nullif(s.subtotal_satang,0))),0)::bigint `+base+`
		group by i.product_id,i.product_name order by sum(i.quantity) desc,5 desc,lower(i.product_name) limit $5 offset $6`, adminID, start, end, search, pageSize, (page-1)*pageSize)
	if err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var id, name string
		var quantity, billCount, revenue int64
		if err = rows.Scan(&id, &name, &quantity, &billCount, &revenue); err != nil {
			writePOSInternalError(w, r, err)
			return
		}
		items = append(items, map[string]any{"productId": id, "name": name, "quantity": quantity, "billCount": billCount, "revenueSatang": revenue})
	}
	if err = rows.Err(); err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	var totalQuantity, totalRevenue int64
	if err = a.db.QueryRowContext(r.Context(), `select coalesce(sum(i.quantity),0)::bigint,coalesce(sum(round(i.line_total_satang::numeric*s.total_satang/nullif(s.subtotal_satang,0))),0)::bigint `+base, adminID, start, end, search).Scan(&totalQuantity, &totalRevenue); err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"range": rangeKey, "startDate": startDate, "endDate": endDate, "stockLocation": stockLocation, "items": items,
		"summary":    map[string]any{"totalQuantity": totalQuantity, "totalRevenueSatang": totalRevenue},
		"pagination": map[string]any{"page": page, "pageSize": pageSize, "total": total, "totalPages": (total + pageSize - 1) / pageSize},
	})
}

func (a *app) writePOSPurchasesReport(w http.ResponseWriter, r *http.Request, adminID string) {
	rangeKey, start, end, startDate, endDate, err := posReportPeriod(r.URL.Query())
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	page, pageSize := posReportPagination(r.URL.Query(), "page", 25)
	search := strings.TrimSpace(r.URL.Query().Get("search"))
	supplierID := strings.TrimSpace(r.URL.Query().Get("supplierId"))
	stockLocation := reportStockLocation(r.URL.Query())
	base := `from pos_stock_batches b
		left join pos_suppliers s on s.id=b.supplier_id and s.admin_id=b.admin_id
		where b.admin_id=$1 and b.mode='in' and b.status='active' and b.supplier_name<>'' and b.created_at>=$2 and b.created_at<$3
		and ($4='' or b.name ilike '%%'||$4||'%%' or b.external_reference_no ilike '%%'||$4||'%%' or b.supplier_name ilike '%%'||$4||'%%' or coalesce(s.code,'') ilike '%%'||$4||'%%' or b.actor_name ilike '%%'||$4||'%%'
			or exists(select 1 from pos_stock_movements sm join pos_products sp on sp.id=sm.product_id where sm.batch_id=b.id and (sp.name ilike '%%'||$4||'%%' or sp.sku ilike '%%'||$4||'%%')))
		and ($5='' or b.supplier_id=$5)`
	if validStockLocation(stockLocation) {
		base += " and b.stock_location='" + stockLocation + "'"
	}
	var total int
	if err = a.db.QueryRowContext(r.Context(), `select count(*) `+base, adminID, start, end, search, supplierID).Scan(&total); err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	items := []map[string]any{}
	rows, err := a.db.QueryContext(r.Context(), `
		select b.id,b.name,coalesce(b.supplier_id,''),coalesce(s.code,''),b.supplier_name,b.external_reference_no,b.note,
			coalesce((select count(*) from pos_stock_movements m where m.batch_id=b.id),0),
			coalesce((select sum(greatest(m.delta,0)) from pos_stock_movements m where m.batch_id=b.id),0)::bigint,
			case when b.gross_total_satang=0 then b.total_cost_satang else b.gross_total_satang end,
			b.discount_satang,case when b.net_total_satang=0 then b.total_cost_satang else b.net_total_satang end,
			to_char(b.created_at at time zone 'Asia/Bangkok','YYYY-MM-DD HH24:MI'),b.actor_name,
			coalesce((select string_agg(p.name||' × '||greatest(m.delta,0)::text, ', ' order by lower(p.name)) from pos_stock_movements m join pos_products p on p.id=m.product_id where m.batch_id=b.id),''),
			coalesce((select jsonb_agg(jsonb_build_object(
				'productId',m.product_id,'productName',p.name,'productSku',p.sku,'quantity',greatest(m.delta,0),
				'unitCostSatang',m.unit_cost_satang,'grossTotalSatang',m.gross_total_satang,
				'discountSatang',m.allocated_discount_satang,'netTotalSatang',m.net_total_satang
			) order by m.id) from pos_stock_movements m join pos_products p on p.id=m.product_id where m.batch_id=b.id),'[]'::jsonb)
		`+base+` order by b.created_at desc,b.id desc limit $6 offset $7`, adminID, start, end, search, supplierID, pageSize, (page-1)*pageSize)
	if err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var id, referenceNo, rowSupplierID, supplierCode, supplierName, externalReferenceNo, note, createdAt, actorName, products string
		var lines json.RawMessage
		var itemCount int
		var totalQuantity, grossTotal, discount, netTotal int64
		if err = rows.Scan(&id, &referenceNo, &rowSupplierID, &supplierCode, &supplierName, &externalReferenceNo, &note, &itemCount, &totalQuantity, &grossTotal, &discount, &netTotal, &createdAt, &actorName, &products, &lines); err != nil {
			writePOSInternalError(w, r, err)
			return
		}
		items = append(items, map[string]any{"id": id, "referenceNo": referenceNo, "supplierId": rowSupplierID, "supplierCode": supplierCode, "supplierName": supplierName, "externalReferenceNo": externalReferenceNo, "note": note, "itemCount": itemCount, "totalQuantity": totalQuantity, "grossTotalSatang": grossTotal, "discountSatang": discount, "netTotalSatang": netTotal, "createdAt": createdAt, "actorName": actorName, "products": products, "lines": lines})
	}
	if err = rows.Err(); err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	var totalQuantity, grossTotal, discountTotal, netTotal int64
	if err = a.db.QueryRowContext(r.Context(), `select coalesce(sum(total_quantity),0)::bigint,coalesce(sum(gross_total),0)::bigint,coalesce(sum(discount),0)::bigint,coalesce(sum(net_total),0)::bigint from (
		select coalesce((select sum(greatest(m.delta,0)) from pos_stock_movements m where m.batch_id=b.id),0)::bigint total_quantity,
			case when b.gross_total_satang=0 then b.total_cost_satang else b.gross_total_satang end gross_total,
			b.discount_satang discount,case when b.net_total_satang=0 then b.total_cost_satang else b.net_total_satang end net_total `+base+`
	) totals`, adminID, start, end, search, supplierID).Scan(&totalQuantity, &grossTotal, &discountTotal, &netTotal); err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"range": rangeKey, "startDate": startDate, "endDate": endDate, "stockLocation": stockLocation, "items": items,
		"summary":    map[string]any{"purchaseCount": total, "totalQuantity": totalQuantity, "grossTotalSatang": grossTotal, "discountSatang": discountTotal, "netTotalSatang": netTotal},
		"pagination": map[string]any{"page": page, "pageSize": pageSize, "total": total, "totalPages": (total + pageSize - 1) / pageSize},
	})
}

func (a *app) writePOSInventoryReport(w http.ResponseWriter, r *http.Request, adminID string, includeValues bool) {
	page, pageSize := posReportPagination(r.URL.Query(), "page", 25)
	search := strings.TrimSpace(r.URL.Query().Get("search"))
	category := strings.TrimSpace(r.URL.Query().Get("category"))
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	stockStatus := strings.TrimSpace(r.URL.Query().Get("stockStatus"))
	packStatus := strings.TrimSpace(r.URL.Query().Get("packStatus"))
	stockLocation := reportStockLocation(r.URL.Query())
	stockExpression := "(p.stock_quantity+p.secondary_stock_quantity)"
	if stockLocation == "primary" {
		stockExpression = "p.stock_quantity"
	}
	if stockLocation == "secondary" {
		stockExpression = "p.secondary_stock_quantity"
	}
	if status != "active" && status != "inactive" {
		status = "all"
	}
	if stockStatus != "normal" && stockStatus != "low" && stockStatus != "out" {
		stockStatus = "all"
	}
	if packStatus != "configured" && packStatus != "unconfigured" {
		packStatus = "all"
	}
	filter := `p.admin_id=$1 and p.deleted_at is null and p.track_stock
		and ($2='' or p.name ilike '%%'||$2||'%%' or p.sku ilike '%%'||$2||'%%' or p.barcode ilike '%%'||$2||'%%')
		and ($3='' or lower(coalesce(nullif(c.name,''),p.category))=lower($3) or p.category=$3) and ($4='all' or p.active=($4='active'))
		and ($5='all' or ($5='out' and ` + stockExpression + `=0) or ($5='low' and ` + stockExpression + `>0 and ` + stockExpression + `<=p.low_stock_threshold) or ($5='normal' and ` + stockExpression + `>p.low_stock_threshold))
		and ($6='all' or ($6='configured' and p.units_per_pack>0) or ($6='unconfigured' and p.units_per_pack=0))`
	args := []any{adminID, search, category, status, stockStatus, packStatus}
	var total int
	if err := a.db.QueryRowContext(r.Context(), `select count(*) from pos_products p left join pos_categories c on c.admin_id=p.admin_id and (c.id=p.category or lower(c.name)=lower(p.category)) where `+filter, args...).Scan(&total); err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	items := []map[string]any{}
	rows, err := a.db.QueryContext(r.Context(), `select p.id,p.name,coalesce(nullif(c.name,''),p.category),coalesce(nullif(u.name,''),p.unit),p.active,`+stockExpression+`,p.low_stock_threshold,p.units_per_pack,p.cost_satang,p.price_satang
		from pos_products p left join pos_categories c on c.admin_id=p.admin_id and (c.id=p.category or lower(c.name)=lower(p.category)) left join pos_units u on u.admin_id=p.admin_id and (u.id=p.unit or lower(u.name)=lower(p.unit)) where `+filter+` order by p.active desc,lower(p.name),p.id limit $7 offset $8`, append(args, pageSize, (page-1)*pageSize)...)
	if err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var id, name, itemCategory, unit string
		var active bool
		var stock, low, pack int
		var cost, price int64
		if err = rows.Scan(&id, &name, &itemCategory, &unit, &active, &stock, &low, &pack, &cost, &price); err != nil {
			writePOSInternalError(w, r, err)
			return
		}
		var fullPacks, remainder any
		if packs, units, configured := posPackBreakdown(stock, pack); configured {
			fullPacks, remainder = packs, units
		}
		stockLabel := "normal"
		if stock == 0 {
			stockLabel = "out"
		} else if stock <= low {
			stockLabel = "low"
		}
		item := map[string]any{
			"productId": id, "name": name, "category": itemCategory, "unit": unit, "active": active,
			"stockQuantity": stock, "stockStatus": stockLabel, "unitsPerPack": pack, "fullPacks": fullPacks, "remainderUnits": remainder,
		}
		if includeValues {
			item["costSatang"] = cost
			item["costValueSatang"] = int64(stock) * cost
			item["priceSatang"] = price
			item["retailValueSatang"] = int64(stock) * price
		}
		items = append(items, item)
	}
	if err = rows.Err(); err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"asOf": time.Now().In(time.FixedZone("Asia/Bangkok", 7*60*60)).Format(time.RFC3339), "stockLocation": stockLocation, "items": items,
		"pagination": map[string]any{"page": page, "pageSize": pageSize, "total": total, "totalPages": (total + pageSize - 1) / pageSize},
	})
}

func (a *app) writePOSStockTransfersReport(w http.ResponseWriter, r *http.Request, adminID string) {
	rangeKey, start, end, startDate, endDate, err := posReportPeriod(r.URL.Query())
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	page, pageSize := posReportPagination(r.URL.Query(), "page", 25)
	search, location := strings.TrimSpace(r.URL.Query().Get("search")), reportStockLocation(r.URL.Query())
	filter := `b.admin_id=$1 and b.mode='transfer' and b.created_at>=$2 and b.created_at<$3 and ($4='' or b.name ilike '%%'||$4||'%%' or b.note ilike '%%'||$4||'%%' or b.actor_name ilike '%%'||$4||'%%'
		or exists(select 1 from pos_stock_movements sm join pos_products sp on sp.id=sm.product_id where sm.batch_id=b.id and (sp.name ilike '%%'||$4||'%%' or sp.sku ilike '%%'||$4||'%%')))`
	if validStockLocation(location) {
		filter += " and (b.source_stock_location='" + location + "' or b.destination_stock_location='" + location + "')"
	}
	var total int
	if err = a.db.QueryRowContext(r.Context(), `select count(*) from pos_stock_batches b where `+filter, adminID, start, end, search).Scan(&total); err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	rows, err := a.db.QueryContext(r.Context(), `select b.id,b.name,b.note,b.source_stock_location,b.destination_stock_location,to_char(b.created_at at time zone 'Asia/Bangkok','YYYY-MM-DD HH24:MI'),b.actor_name,coalesce((select sum(m.delta) from pos_stock_movements m where m.batch_id=b.id and m.reason='transfer_in'),0)::bigint,coalesce((select jsonb_agg(jsonb_build_object('productId',m.product_id,'productName',p.name,'productSku',p.sku,'quantity',m.delta) order by m.id) from pos_stock_movements m join pos_products p on p.id=m.product_id where m.batch_id=b.id and m.reason='transfer_in'),'[]'::jsonb) from pos_stock_batches b where `+filter+` order by b.created_at desc,b.id desc limit $5 offset $6`, adminID, start, end, search, pageSize, (page-1)*pageSize)
	if err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	var totalQuantity int64
	for rows.Next() {
		var id, name, note, source, destination, createdAt, actor string
		var quantity int64
		var lines json.RawMessage
		if err = rows.Scan(&id, &name, &note, &source, &destination, &createdAt, &actor, &quantity, &lines); err != nil {
			writePOSInternalError(w, r, err)
			return
		}
		totalQuantity += quantity
		items = append(items, map[string]any{"id": id, "referenceNo": name, "note": note, "sourceStockLocation": source, "destinationStockLocation": destination, "createdAt": createdAt, "actorName": actor, "totalQuantity": quantity, "lines": lines})
	}
	_ = a.db.QueryRowContext(r.Context(), `select coalesce(sum(m.delta),0)::bigint from pos_stock_batches b join pos_stock_movements m on m.batch_id=b.id and m.reason='transfer_in' where `+filter, adminID, start, end, search).Scan(&totalQuantity)
	writeJSON(w, 200, map[string]any{"range": rangeKey, "startDate": startDate, "endDate": endDate, "stockLocation": location, "summary": map[string]any{"transferCount": total, "totalQuantity": totalQuantity}, "items": items, "pagination": map[string]any{"page": page, "pageSize": pageSize, "total": total, "totalPages": max(1, (total+pageSize-1)/pageSize)}})
}

func posPackBreakdown(stockQuantity, unitsPerPack int) (int, int, bool) {
	if unitsPerPack <= 0 {
		return 0, 0, false
	}
	return stockQuantity / unitsPerPack, stockQuantity % unitsPerPack, true
}

func specialMemberTypeName(state SessionState, player Player) string {
	if strings.TrimSpace(player.MemberTypeName) != "" {
		return player.MemberTypeName
	}
	for _, memberType := range state.MemberTypes {
		if memberType.ID == player.MemberTypeID {
			return memberType.Name
		}
	}
	if player.ClubMember {
		return "สมาชิกชมรม"
	}
	return "สมาชิกทั่วไป"
}

func specialShuttleBrandName(state SessionState, match Match, brandID string) string {
	normalized := normalizedBrandID(brandID)
	for _, brand := range match.ShuttlePriceSnapshot {
		if normalizedBrandID(brand.ID) == normalized && strings.TrimSpace(brand.Name) != "" {
			return brand.Name
		}
	}
	for _, brand := range state.Settings.ShuttleBrands {
		if normalizedBrandID(brand.ID) == normalized && strings.TrimSpace(brand.Name) != "" {
			return brand.Name
		}
	}
	return defaultShuttleBrandName
}

type specialShuttleCostKey struct {
	matchID   int
	brandID   string
	number    int
	productID string
}

func (a *app) specialShuttleCosts(ctx context.Context, adminID, sessionID string) (map[specialShuttleCostKey]int64, error) {
	// A historical movement is accepted only if it identifies exactly one usage.
	// New usages carry their own nullable cost snapshot (including an explicit zero).
	rows, err := a.db.QueryContext(ctx, `select u.match_id,u.brand_id,u.shuttle_number,u.product_id,
 coalesce(u.unit_cost_satang, case when m.matches=1 and m.cost>0 then m.cost end)
 from match_shuttle_stock_usage u
 left join lateral (select count(*) matches,min(unit_cost_satang) cost from pos_stock_movements
 where admin_id=u.admin_id and product_id=u.product_id and stock_location=u.stock_location
 and reason='match_use' and actor_id=u.session_id
 and note=format('Match %s เกม %s · %s #%s',u.session_id,u.match_id,u.brand_id,u.shuttle_number)) m on true
 where u.admin_id=$1 and u.session_id=$2 and u.active`, adminID, sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	costs := make(map[specialShuttleCostKey]int64)
	for rows.Next() {
		var key specialShuttleCostKey
		var cost sql.NullInt64
		if err := rows.Scan(&key.matchID, &key.brandID, &key.number, &key.productID, &cost); err != nil {
			return nil, err
		}
		if cost.Valid {
			costs[key] = cost.Int64
			// Earlier session JSON may predate the product snapshot. The active
			// usage is uniquely keyed by match, brand and shuttle number.
			key.productID = ""
			costs[key] = cost.Int64
		}
	}
	return costs, rows.Err()
}

func buildPOSSpecialSession(state SessionState, occurredAt time.Time, costs map[specialShuttleCostKey]int64) map[string]any {
	entryGroups := map[string]map[string]any{}
	var entryTotal int64
	for _, player := range state.Players {
		feeSatang := int64(playerEntryFee(state, player)) * 100
		name := specialMemberTypeName(state, player)
		key := name + ":" + strconv.FormatInt(feeSatang, 10)
		group := entryGroups[key]
		if group == nil {
			group = map[string]any{"memberTypeId": player.MemberTypeID, "memberTypeName": name, "quantity": 0, "unitPriceSatang": feeSatang, "totalSatang": int64(0)}
			entryGroups[key] = group
		}
		quantity := group["quantity"].(int) + 1
		group["quantity"] = quantity
		group["totalSatang"] = int64(quantity) * feeSatang
		entryTotal += feeSatang
	}
	entryFees := make([]map[string]any, 0, len(entryGroups))
	for _, group := range entryGroups {
		entryFees = append(entryFees, group)
	}
	sort.Slice(entryFees, func(i, j int) bool {
		return fmt.Sprint(entryFees[i]["memberTypeName"]) < fmt.Sprint(entryFees[j]["memberTypeName"])
	})

	shuttleGroups := map[string]map[string]any{}
	shuttleTotal, shuttleQuantity := int64(0), 0
	matches := append(append([]Match{}, state.Live...), state.History...)
	for _, match := range matches {
		if isCancelledMatch(match) && match.ShuttleReturned {
			continue
		}
		items := normalizedShuttleSeqItems(match, state)
		if len(items) == 0 && match.Shuttles > 0 {
			for number := 1; number <= match.Shuttles; number++ {
				items = append(items, ShuttleSeqItem{BrandID: defaultShuttleBrandID, Number: number})
			}
		}
		for _, item := range items {
			priceSatang := shuttleItemPriceSatang(state, match, item)
			name := specialShuttleBrandName(state, match, item.BrandID)
			if strings.TrimSpace(item.ProductName) != "" {
				name = strings.TrimSpace(item.ProductName)
			}
			key := normalizedBrandID(item.BrandID) + ":" + strconv.FormatInt(priceSatang, 10) + ":" + name + ":" + item.POSProductID
			cost, known := costs[specialShuttleCostKey{match.ID, normalizedBrandID(item.BrandID), item.Number, item.POSProductID}]
			// A row with missing cost must never be shown as zero-cost profit.
			if !known {
				key += ":unknown"
				known = false
			}
			group := shuttleGroups[key]
			if group == nil {
				group = map[string]any{"brandId": normalizedBrandID(item.BrandID), "brandName": name, "productId": item.POSProductID, "rowKey": key, "quantity": 0, "unitPriceSatang": priceSatang, "totalSatang": int64(0), "grossProfitSatang": nil}
				if known {
					group["grossProfitSatang"] = int64(0)
				}
				shuttleGroups[key] = group
			}
			quantity := group["quantity"].(int) + 1
			group["quantity"] = quantity
			group["totalSatang"] = int64(quantity) * priceSatang
			if known {
				group["grossProfitSatang"] = group["grossProfitSatang"].(int64) + priceSatang - cost
			}
			shuttleQuantity++
			shuttleTotal += priceSatang
		}
	}
	shuttles := make([]map[string]any, 0, len(shuttleGroups))
	for _, group := range shuttleGroups {
		shuttles = append(shuttles, group)
	}
	sort.Slice(shuttles, func(i, j int) bool {
		return fmt.Sprint(shuttles[i]["brandName"]) < fmt.Sprint(shuttles[j]["brandName"])
	})
	return map[string]any{
		"id": state.Session.ID, "name": state.Session.Name, "occurredAt": occurredAt.In(time.FixedZone("Asia/Bangkok", 7*60*60)).Format(time.RFC3339),
		"gameCount": len(state.Live) + len(state.History), "playerCount": len(state.Players), "entryFees": entryFees, "shuttles": shuttles,
		"shuttleQuantity": shuttleQuantity, "entryFeeTotalSatang": entryTotal, "shuttleTotalSatang": shuttleTotal, "totalSatang": entryTotal + shuttleTotal,
	}
}

func (a *app) writePOSSpecialReport(w http.ResponseWriter, r *http.Request, adminID string) {
	rangeKey, start, end, startDate, endDate, err := posReportPeriod(r.URL.Query())
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	posPage, pageSize := posReportPagination(r.URL.Query(), "posPage", 20)
	sessionPage, sessionPageSize := posReportPagination(r.URL.Query(), "sessionPage", 10)
	if r.URL.Query().Get("exportAll") == "1" {
		posPage, sessionPage = 1, 1
	}
	stockLocation := reportStockLocation(r.URL.Query())
	search := strings.TrimSpace(r.URL.Query().Get("search"))
	// Allocate by cumulative line value before applying search. The differences
	// of rounded cumulative amounts sum to the original paid bill to the satang.
	base := `with lines as (
      select i.*,s.total_satang paid_total,
          sum(i.line_total_satang) over(partition by s.id) line_sum,
          sum(i.line_total_satang) over(partition by s.id order by i.id) cumulative,
          row_number() over(partition by s.id order by i.id) row_no
      from pos_sales s join pos_sale_items i on i.sale_id=s.id
      left join billing_payments bp on bp.id=s.payment_id
      where s.admin_id=$1 and s.status='paid' and coalesce(bp.created_at,s.updated_at,s.created_at)>=$2
      and coalesce(bp.created_at,s.updated_at,s.created_at)<$3` + reportSaleStockClause("s", stockLocation) + `
     ), allocated as (
      select *, case when line_sum=0 then case when row_no=1 then paid_total else 0 end
     else (round(cumulative*paid_total/line_sum)-round((cumulative-line_total_satang)*paid_total/line_sum))::bigint end revenue
      from lines
     ) `
	filtered := ` from allocated i where ($4='' or i.product_name ilike '%'||$4||'%' or i.sku ilike '%'||$4||'%')`
	var posTotal int
	if err = a.db.QueryRowContext(r.Context(), base+`select count(*) from (select 1`+filtered+` group by i.product_id,i.product_name,i.unit_price_satang) q`, adminID, start, end, search).Scan(&posTotal); err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	posItems := []map[string]any{}
	rows, err := a.db.QueryContext(r.Context(), base+`select coalesce(i.product_id,''),i.product_name,i.unit_price_satang,
      sum(i.quantity)::bigint,count(distinct i.sale_id)::bigint,sum(i.revenue)::bigint,
      case when bool_and(i.unit_cost_satang>0) then sum(i.revenue-i.unit_cost_satang*i.quantity)::bigint end
      `+filtered+` group by i.product_id,i.product_name,i.unit_price_satang
      order by sum(i.quantity) desc,lower(i.product_name),i.product_id,i.unit_price_satang limit $5 offset $6`,
		adminID, start, end, search, pageSize, (posPage-1)*pageSize)
	if err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	for rows.Next() {
		var id, name string
		var price, quantity, bills, revenue int64
		var profit sql.NullInt64
		if err = rows.Scan(&id, &name, &price, &quantity, &bills, &revenue, &profit); err != nil {
			rows.Close()
			writePOSInternalError(w, r, err)
			return
		}
		item := map[string]any{"productId": id, "name": name, "unitPriceSatang": price, "quantity": quantity, "billCount": bills, "revenueSatang": revenue, "grossProfitSatang": nil}
		if profit.Valid {
			item["grossProfitSatang"] = profit.Int64
		}
		posItems = append(posItems, item)
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		writePOSInternalError(w, r, err)
		return
	}
	rows.Close()
	var posQuantity, posRevenue int64
	if err = a.db.QueryRowContext(r.Context(), base+`select coalesce(sum(i.quantity),0)::bigint`+filtered, adminID, start, end, search).Scan(&posQuantity); err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	if err = a.db.QueryRowContext(r.Context(), `select coalesce(sum(s.total_satang),0)::bigint from pos_sales s left join billing_payments bp on bp.id=s.payment_id where s.admin_id=$1 and s.status='paid' and coalesce(bp.created_at,s.updated_at,s.created_at)>=$2 and coalesce(bp.created_at,s.updated_at,s.created_at)<$3`+reportSaleStockClause("s", stockLocation), adminID, start, end).Scan(&posRevenue); err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	var cashReceived, promptPayReceived int64
	if cashReceived, promptPayReceived, err = a.posSpecialPaymentTotals(r.Context(), adminID, start, end, stockLocation); err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	bookingCount, bookingRevenue, bookingItems, err := a.posSpecialBookingBreakdown(r.Context(), adminID, start, end)
	if err != nil {
		writePOSInternalError(w, r, err)
		return
	}

	type sessionRef struct {
		id         string
		occurredAt time.Time
	}
	refs := []sessionRef{}
	sessionRows, err := a.db.QueryContext(r.Context(), `select id,coalesce(usage_started_at,created_at) from sessions where admin_id=$1 and coalesce(session_type,'liveMatch')='liveMatch' and coalesce(usage_started_at,created_at)>=$2 and coalesce(usage_started_at,created_at)<$3 order by coalesce(usage_started_at,created_at),id`, adminID, start, end)
	if err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	for sessionRows.Next() {
		var ref sessionRef
		if err = sessionRows.Scan(&ref.id, &ref.occurredAt); err != nil {
			sessionRows.Close()
			writePOSInternalError(w, r, err)
			return
		}
		refs = append(refs, ref)
	}
	sessionRows.Close()
	allSessions := make([]map[string]any, 0, len(refs))
	var matchEntry, matchShuttle int64
	matchPlayers, matchShuttleQuantity := 0, 0
	for _, ref := range refs {
		state, loadErr := a.loadStateWithPaymentTotals(r.Context(), ref.id, false)
		if loadErr != nil {
			writePOSInternalError(w, r, loadErr)
			return
		}
		costs, costErr := a.specialShuttleCosts(r.Context(), adminID, ref.id)
		if costErr != nil {
			writePOSInternalError(w, r, costErr)
			return
		}
		item := buildPOSSpecialSession(state, ref.occurredAt, costs)
		allSessions = append(allSessions, item)
		matchPlayers += item["playerCount"].(int)
		matchShuttleQuantity += item["shuttleQuantity"].(int)
		matchEntry += item["entryFeeTotalSatang"].(int64)
		matchShuttle += item["shuttleTotalSatang"].(int64)
	}
	sessions := []map[string]any{}
	if len(allSessions) > 0 {
		from := min((sessionPage-1)*sessionPageSize, len(allSessions))
		to := min(from+sessionPageSize, len(allSessions))
		sessions = allSessions[from:to]
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"range": rangeKey, "startDate": startDate, "endDate": endDate, "stockLocation": stockLocation, "posItems": posItems, "sessions": sessions, "bookingItems": bookingItems,
		"summary":           map[string]any{"posQuantity": posQuantity, "posRevenueSatang": posRevenue, "matchPlayerCount": matchPlayers, "matchEntryFeeSatang": matchEntry, "matchShuttleQuantity": matchShuttleQuantity, "matchShuttleSatang": matchShuttle, "sessionCount": len(allSessions), "totalSatang": posRevenue + matchEntry + matchShuttle, "cashReceivedSatang": cashReceived, "promptPayReceivedSatang": promptPayReceived, "bookingCount": bookingCount, "bookingRevenueSatang": bookingRevenue},
		"posPagination":     map[string]any{"page": posPage, "pageSize": pageSize, "total": posTotal, "totalPages": (posTotal + pageSize - 1) / pageSize},
		"sessionPagination": map[string]any{"page": sessionPage, "pageSize": sessionPageSize, "total": len(allSessions), "totalPages": (len(allSessions) + sessionPageSize - 1) / sessionPageSize},
	})
}

// posSpecialBookingRevenue reports confirmed court-booking batches that have
// been fully paid. The report follows the booking dashboard convention and
// filters by the time the booking batch was created, not by its play date.
func (a *app) posSpecialBookingRevenue(ctx context.Context, adminID string, start, end time.Time) (int, int64, error) {
	count, revenue, _, err := a.posSpecialBookingBreakdown(ctx, adminID, start, end)
	return count, revenue, err
}

// bookingReportSlotPrices returns only a breakdown that reconciles to the
// charged amount. Current court settings must never be used for an old booking.
func bookingReportSlotPrices(snapshot []byte, slots, first, total int) ([]int, bool) {
	if slots <= 0 {
		return nil, false
	}
	var prices []int
	if len(snapshot) > 0 && string(snapshot) != "null" {
		if json.Unmarshal(snapshot, &prices) != nil || len(prices) != slots {
			return nil, false
		}
		sum := 0
		for _, price := range prices {
			if price < 0 {
				return nil, false
			}
			sum += price
		}
		return prices, sum == total
	}
	// Legacy recorded unit rate can be used when it reconciles to the
	// recorded total; otherwise the original mixed rates are unavailable.
	if first < 0 || first*slots != total {
		return nil, false
	}
	prices = make([]int, slots)
	for i := range prices {
		prices[i] = first
	}
	return prices, true
}

func (a *app) posSpecialBookingBreakdown(ctx context.Context, adminID string, start, end time.Time) (int, int64, []map[string]any, error) {
	rows, err := a.db.QueryContext(ctx, `
  with booking_groups as (
   select coalesce(nullif(booking_batch_id,''),id) group_id,min(created_at) created_at,
    bool_and(status='confirmed') confirmed,bool_and(payment_status='paid') paid
   from bookings where admin_id=$1 group by coalesce(nullif(booking_batch_id,''),id)
  )
  select g.group_id,b.interval_minutes,b.unit_price_thb,b.total_price_thb,
   extract(epoch from (b.end_at-b.start_at))::bigint,b.slot_price_snapshot
  from bookings b join booking_groups g on g.group_id=coalesce(nullif(b.booking_batch_id,''),b.id)
  where b.admin_id=$1 and g.created_at >=$2 and g.created_at <$3 and g.confirmed and g.paid
 `, adminID, start, end)
	if err != nil {
		return 0, 0, nil, err
	}
	defer rows.Close()
	batches := map[string]bool{}
	type rateKey struct{ price, interval int }
	byRate := map[rateKey]int{}
	var revenue, unknownRevenue int64
	unknownQty := 0
	for rows.Next() {
		var group string
		var interval, first, total int
		var seconds int64
		var snapshot []byte
		if err = rows.Scan(&group, &interval, &first, &total, &seconds, &snapshot); err != nil {
			return 0, 0, nil, err
		}
		batches[group] = true
		revenue += int64(total) * 100
		slots := 0
		if interval > 0 && seconds > 0 && seconds%int64(interval*60) == 0 {
			slots = int(seconds / int64(interval*60))
		}
		prices, ok := bookingReportSlotPrices(snapshot, slots, first, total)
		if !ok {
			unknownQty++
			unknownRevenue += int64(total) * 100
			continue
		}
		for _, price := range prices {
			byRate[rateKey{price, interval}]++
		}
	}
	if err = rows.Err(); err != nil {
		return 0, 0, nil, err
	}
	items := []map[string]any{}
	keys := make([]rateKey, 0, len(byRate))
	for key := range byRate {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].price == keys[j].price {
			return keys[i].interval < keys[j].interval
		}
		return keys[i].price < keys[j].price
	})
	for _, key := range keys {
		qty := byRate[key]
		items = append(items, map[string]any{"quantity": qty, "intervalMinutes": key.interval, "unitPriceSatang": int64(key.price) * 100, "totalSatang": int64(qty) * int64(key.price) * 100, "hasBreakdown": true})
	}
	if unknownQty > 0 {
		items = append(items, map[string]any{"quantity": unknownQty, "intervalMinutes": 0, "unitPriceSatang": nil, "totalSatang": unknownRevenue, "hasBreakdown": false})
	}
	return len(batches), revenue, items, nil
}

// posSpecialPaymentTotals reports money actually received for POS and Match.
// Allocation amounts are used instead of the payment total so a combined payment
// is counted once without including any unrelated source. Legacy Match payment
// events are included only when they have not been migrated to billing_payments.
func (a *app) posSpecialPaymentTotals(ctx context.Context, adminID string, start, end time.Time, stockLocation string) (int64, int64, error) {
	locationFilter := ""
	if stockLocation == "primary" || stockLocation == "secondary" {
		locationFilter = ` and (allocation.source_type='match' or exists(
			select 1 from pos_sales allocated_sale
			where allocated_sale.id=allocation.source_id and allocated_sale.admin_id=payment.admin_id and allocated_sale.stock_location=$4
		))`
	}
	query := `with received as (
		select payment.method,allocation.amount_satang
		from billing_payments payment
		join billing_payment_allocations allocation on allocation.payment_id=payment.id
		where payment.admin_id=$1 and payment.status='paid'
		  and payment.created_at >= $2 and payment.created_at < $3
		  and allocation.source_type in ('pos','match')` + locationFilter + `
		union all
		select coalesce(payment.method,'cash'),sale.total_satang
		from pos_sales sale
		left join billing_payments payment on payment.id=sale.payment_id
		where sale.admin_id=$1 and sale.status='paid'
		  and (payment.id is null or payment.status='paid')
		  and coalesce(payment.created_at,sale.updated_at,sale.created_at) >= $2
		  and coalesce(payment.created_at,sale.updated_at,sale.created_at) < $3
		  and not exists(
			select 1 from billing_payment_allocations allocated
			where allocated.source_type='pos' and (
				allocated.source_id=sale.id
				or exists(
					select 1 from pos_sale_splits allocated_split
					where allocated.source_id='split:'||allocated_split.id and allocated_split.sale_id=sale.id
				)
			)
		  )` + reportSaleStockClause("sale", stockLocation) + `
		union all
		select event.payment_method,event.amount_satang
		from player_payment_events event
		join sessions session on session.id=event.session_id
		where session.admin_id=$1 and event.paid and event.billing_payment_id is null
		  and event.created_at >= $2 and event.created_at < $3
	)
	select coalesce(sum(amount_satang) filter(where method='cash'),0)::bigint,
	       coalesce(sum(amount_satang) filter(where method='promptpay'),0)::bigint
	from received`
	args := []any{adminID, start, end}
	if locationFilter != "" {
		args = append(args, stockLocation)
	}
	var cash, promptPay int64
	err := a.db.QueryRowContext(ctx, query, args...).Scan(&cash, &promptPay)
	return cash, promptPay, err
}

func (a *app) listPOSCategories(ctx context.Context, adminID string) ([]posCatalogRecord, error) {
	return a.listPOSCatalog(ctx, adminID, "category")
}

func (a *app) listPOSUnits(ctx context.Context, adminID string) ([]posCatalogRecord, error) {
	return a.listPOSCatalog(ctx, adminID, "unit")
}

func (a *app) listPOSCatalog(ctx context.Context, adminID, kind string) ([]posCatalogRecord, error) {
	items := []posCatalogRecord{}
	table, productColumn := "pos_categories", "category"
	if kind == "unit" {
		table, productColumn = "pos_units", "unit"
	}
	selectFields := `c.id,c.name,c.active,(select count(*) from pos_products p where p.admin_id=c.admin_id and p.deleted_at is null and (p.%s=c.id or lower(p.%s)=lower(c.name))),'',''`
	if kind == "category" {
		selectFields = `c.id,c.name,c.active,(select count(*) from pos_products p where p.admin_id=c.admin_id and p.deleted_at is null and (p.%s=c.id or lower(p.%s)=lower(c.name))),c.icon,c.color`
	}
	query := fmt.Sprintf(`select `+selectFields+` from %s c where c.admin_id=$1 order by c.active desc,lower(c.name)`, productColumn, productColumn, table)
	rows, err := a.db.QueryContext(ctx, query, adminID)
	if err != nil {
		return items, err
	}
	defer rows.Close()
	for rows.Next() {
		var item posCatalogRecord
		if err = rows.Scan(&item.ID, &item.Name, &item.Active, &item.UsedCount, &item.Icon, &item.Color); err != nil {
			return items, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func decodePOSCatalog(w http.ResponseWriter, r *http.Request) (string, bool, string, string, bool) {
	var b struct {
		Name   string `json:"name"`
		Active *bool  `json:"active"`
		Icon   string `json:"icon"`
		Color  string `json:"color"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&b) != nil {
		writeJSON(w, 400, map[string]string{"error": "invalid catalog"})
		return "", false, "", "", false
	}
	b.Name = strings.TrimSpace(b.Name)
	if b.Name == "" || len(b.Name) > 100 {
		writeJSON(w, 400, map[string]string{"error": "กรุณาระบุชื่อไม่เกิน 100 ตัวอักษร"})
		return "", false, "", "", false
	}
	active := true
	if b.Active != nil {
		active = *b.Active
	}
	b.Icon, b.Color = strings.TrimSpace(b.Icon), strings.TrimSpace(b.Color)
	if b.Icon == "" {
		b.Icon = "Package"
	}
	if b.Color == "" {
		b.Color = "#EF4444"
	}
	if len(b.Icon) > 40 || len(b.Color) > 20 {
		writeJSON(w, 400, map[string]string{"error": "ข้อมูลรูปแบบหมวดหมู่ไม่ถูกต้อง"})
		return "", false, "", "", false
	}
	return b.Name, active, b.Icon, b.Color, true
}

func (a *app) createPOSCategory(w http.ResponseWriter, r *http.Request, user adminUser) {
	a.createPOSCatalog(w, r, user, "category")
}
func (a *app) createPOSUnit(w http.ResponseWriter, r *http.Request, user adminUser) {
	a.createPOSCatalog(w, r, user, "unit")
}
func (a *app) patchPOSCategory(w http.ResponseWriter, r *http.Request, user adminUser, id string) {
	a.patchPOSCatalog(w, r, user, id, "category")
}
func (a *app) patchPOSUnit(w http.ResponseWriter, r *http.Request, user adminUser, id string) {
	a.patchPOSCatalog(w, r, user, id, "unit")
}
func (a *app) deletePOSCategory(w http.ResponseWriter, r *http.Request, user adminUser, id string) {
	a.deletePOSCatalog(w, r, user, id, "category")
}
func (a *app) deletePOSUnit(w http.ResponseWriter, r *http.Request, user adminUser, id string) {
	a.deletePOSCatalog(w, r, user, id, "unit")
}

func (a *app) createPOSCatalog(w http.ResponseWriter, r *http.Request, user adminUser, kind string) {
	name, active, icon, color, ok := decodePOSCatalog(w, r)
	if !ok {
		return
	}
	table, prefix := "pos_categories", "category-"
	if kind == "unit" {
		table, prefix = "pos_units", "unit-"
	}
	id := prefix + randHex(8)
	query := fmt.Sprintf(`insert into %s (id,admin_id,name,active%s) values ($1,$2,$3,$4%s)`, table, map[bool]string{true: ",icon,color"}[kind == "category"], map[bool]string{true: ",$5,$6"}[kind == "category"])
	args := []any{id, user.ID, name, active}
	if kind == "category" {
		args = append(args, icon, color)
	}
	if _, err := a.db.ExecContext(r.Context(), query, args...); err != nil {
		writeJSON(w, 409, map[string]string{"error": "มีชื่อนี้แล้ว"})
		return
	}
	a.insertActivityLog(r.Context(), posActorType(user), posActorID(user), "create_pos_"+kind, "pos_"+kind, id, map[string]any{"adminId": user.ID, "name": name})
	writeJSON(w, 201, posCatalogRecord{ID: id, Name: name, Active: active, Icon: icon, Color: color})
}

func (a *app) patchPOSCatalog(w http.ResponseWriter, r *http.Request, user adminUser, id, kind string) {
	name, active, icon, color, ok := decodePOSCatalog(w, r)
	if !ok {
		return
	}
	table, column := "pos_categories", "category"
	if kind == "unit" {
		table, column = "pos_units", "unit"
	}
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	defer tx.Rollback()
	var oldName string
	if err = tx.QueryRowContext(r.Context(), fmt.Sprintf(`select name from %s where id=$1 and admin_id=$2 for update`, table), id, user.ID).Scan(&oldName); err != nil {
		writeJSON(w, 404, map[string]string{"error": "not found"})
		return
	}
	updateQuery := fmt.Sprintf(`update %s set name=$3,active=$4 where id=$1 and admin_id=$2`, table)
	updateArgs := []any{id, user.ID, name, active}
	if kind == "category" {
		updateQuery = fmt.Sprintf(`update %s set name=$3,active=$4,icon=$5,color=$6 where id=$1 and admin_id=$2`, table)
		updateArgs = append(updateArgs, icon, color)
	}
	if _, err = tx.ExecContext(r.Context(), updateQuery, updateArgs...); err == nil {
		_, err = tx.ExecContext(r.Context(), fmt.Sprintf(`update pos_products set %s=$3,updated_at=now() where admin_id=$1 and lower(%s)=lower($2)`, column, column), user.ID, oldName, name)
	}
	if err != nil || tx.Commit() != nil {
		writeJSON(w, 409, map[string]string{"error": "ชื่อซ้ำหรือแก้ไขไม่สำเร็จ"})
		return
	}
	a.insertActivityLog(r.Context(), posActorType(user), posActorID(user), "update_pos_"+kind, "pos_"+kind, id, map[string]any{"adminId": user.ID, "name": name})
	writeJSON(w, 200, posCatalogRecord{ID: id, Name: name, Active: active, Icon: icon, Color: color})
}

func (a *app) deletePOSCatalog(w http.ResponseWriter, r *http.Request, user adminUser, id, kind string) {
	table, column := "pos_categories", "category"
	if kind == "unit" {
		table, column = "pos_units", "unit"
	}
	var used int
	query := fmt.Sprintf(`select (select count(*) from pos_products p where p.admin_id=c.admin_id and p.deleted_at is null and lower(p.%s)=lower(c.name)) from %s c where c.id=$1 and c.admin_id=$2`, column, table)
	if err := a.db.QueryRowContext(r.Context(), query, id, user.ID).Scan(&used); err != nil {
		writeJSON(w, 404, map[string]string{"error": "not found"})
		return
	}
	if used > 0 {
		writeJSON(w, 409, map[string]string{"error": "ลบไม่ได้ เนื่องจากมีสินค้าใช้งานรายการนี้อยู่"})
		return
	}
	if _, err := a.db.ExecContext(r.Context(), fmt.Sprintf(`delete from %s where id=$1 and admin_id=$2`, table), id, user.ID); err != nil {
		writeJSON(w, 500, map[string]string{"error": "ลบไม่สำเร็จ"})
		return
	}
	a.insertActivityLog(r.Context(), posActorType(user), posActorID(user), "delete_pos_"+kind, "pos_"+kind, id, map[string]any{"adminId": user.ID})
	writeJSON(w, 200, map[string]bool{"deleted": true})
}

func decodePOSSupplier(w http.ResponseWriter, r *http.Request) (posSupplierRecord, bool) {
	var supplier posSupplierRecord
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&supplier) != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "ข้อมูลซัพพลายเออร์ไม่ถูกต้อง"})
		return supplier, false
	}
	supplier.Name = strings.TrimSpace(supplier.Name)
	supplier.ContactPerson = strings.TrimSpace(supplier.ContactPerson)
	supplier.Phone = strings.TrimSpace(supplier.Phone)
	supplier.Email = strings.TrimSpace(supplier.Email)
	supplier.Address = strings.TrimSpace(supplier.Address)
	if supplier.Name == "" || supplier.Phone == "" || len(supplier.Name) > 160 || len(supplier.ContactPerson) > 120 || len(supplier.Phone) > 40 || len(supplier.Email) > 160 || len(supplier.Address) > 500 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "กรุณาระบุชื่อและเบอร์โทรศัพท์ซัพพลายเออร์"})
		return supplier, false
	}
	return supplier, true
}

func (a *app) writePOSSuppliers(w http.ResponseWriter, r *http.Request, adminID string) {
	rows, err := a.db.QueryContext(r.Context(), `
		select s.id,s.code,s.name,s.contact_person,s.phone,s.email,s.address,s.active,
			(select count(distinct m.product_id) from pos_stock_batches b join pos_stock_movements m on m.batch_id=b.id where b.supplier_id=s.id)
		from pos_suppliers s where s.admin_id=$1 and s.active order by lower(s.name),s.id`, adminID)
	if err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	defer rows.Close()
	items := []posSupplierRecord{}
	for rows.Next() {
		var item posSupplierRecord
		if err = rows.Scan(&item.ID, &item.Code, &item.Name, &item.ContactPerson, &item.Phone, &item.Email, &item.Address, &item.Active, &item.ProductsCount); err != nil {
			writePOSInternalError(w, r, err)
			return
		}
		items = append(items, item)
	}
	writeJSON(w, 200, map[string]any{"items": items})
}

func (a *app) createPOSSupplier(w http.ResponseWriter, r *http.Request, user adminUser) {
	supplier, ok := decodePOSSupplier(w, r)
	if !ok {
		return
	}
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(r.Context(), `select pg_advisory_xact_lock(hashtext($1))`, "pos-supplier:"+user.ID); err != nil {
		writeJSON(w, 500, map[string]string{"error": "สร้างรหัสซัพพลายเออร์ไม่สำเร็จ"})
		return
	}
	var sequence int
	if err = tx.QueryRowContext(r.Context(), `select coalesce(max(nullif(regexp_replace(code,'\D','','g'),'')::int),0)+1 from pos_suppliers where admin_id=$1`, user.ID).Scan(&sequence); err != nil {
		writeJSON(w, 500, map[string]string{"error": "สร้างรหัสซัพพลายเออร์ไม่สำเร็จ"})
		return
	}
	supplier.ID = "supplier-" + randHex(8)
	supplier.Code = fmt.Sprintf("SUP-%04d", sequence)
	supplier.Active = true
	if _, err = tx.ExecContext(r.Context(), `insert into pos_suppliers (id,admin_id,code,name,contact_person,phone,email,address) values ($1,$2,$3,$4,$5,$6,$7,$8)`, supplier.ID, user.ID, supplier.Code, supplier.Name, supplier.ContactPerson, supplier.Phone, supplier.Email, supplier.Address); err != nil || tx.Commit() != nil {
		writeJSON(w, 409, map[string]string{"error": "เพิ่มซัพพลายเออร์ไม่สำเร็จ"})
		return
	}
	a.insertActivityLog(r.Context(), posActorType(user), posActorID(user), "create_pos_supplier", "pos_supplier", supplier.ID, map[string]any{"code": supplier.Code, "adminId": user.ID})
	writeJSON(w, http.StatusCreated, supplier)
}

func (a *app) patchPOSSupplier(w http.ResponseWriter, r *http.Request, user adminUser, id string) {
	supplier, ok := decodePOSSupplier(w, r)
	if !ok {
		return
	}
	var saved posSupplierRecord
	err := a.db.QueryRowContext(r.Context(), `update pos_suppliers set name=$3,contact_person=$4,phone=$5,email=$6,address=$7,updated_at=now() where id=$1 and admin_id=$2 and active returning id,code,name,contact_person,phone,email,address,active`, id, user.ID, supplier.Name, supplier.ContactPerson, supplier.Phone, supplier.Email, supplier.Address).Scan(&saved.ID, &saved.Code, &saved.Name, &saved.ContactPerson, &saved.Phone, &saved.Email, &saved.Address, &saved.Active)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		writeJSON(w, 409, map[string]string{"error": "แก้ไขซัพพลายเออร์ไม่สำเร็จ"})
		return
	}
	if errors.Is(err, sql.ErrNoRows) {
		writeJSON(w, 404, map[string]string{"error": "ไม่พบซัพพลายเออร์"})
		return
	}
	a.insertActivityLog(r.Context(), posActorType(user), posActorID(user), "update_pos_supplier", "pos_supplier", id, map[string]any{"adminId": user.ID})
	writeJSON(w, 200, saved)
}

func (a *app) deletePOSSupplier(w http.ResponseWriter, r *http.Request, user adminUser, id string) {
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	defer tx.Rollback()
	var used bool
	err = tx.QueryRowContext(r.Context(), `select exists(select 1 from pos_stock_batches where admin_id=$1 and supplier_id=$2)`, user.ID, id).Scan(&used)
	if err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	if used {
		writeJSON(w, http.StatusConflict, map[string]any{"error": "ลบไม่ได้ เนื่องจากซัพพลายเออร์นี้มีประวัติรับสินค้าแล้ว", "code": "SUPPLIER_IN_USE"})
		return
	}
	result, err := tx.ExecContext(r.Context(), `update pos_suppliers set active=false,updated_at=now() where id=$1 and admin_id=$2 and active`, id, user.ID)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "ลบซัพพลายเออร์ไม่สำเร็จ"})
		return
	}
	if count, _ := result.RowsAffected(); count == 0 {
		writeJSON(w, 404, map[string]string{"error": "ไม่พบซัพพลายเออร์"})
		return
	}
	if err = tx.Commit(); err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	a.insertActivityLog(r.Context(), posActorType(user), posActorID(user), "disable_pos_supplier", "pos_supplier", id, map[string]any{"adminId": user.ID})
	writeJSON(w, 200, map[string]bool{"deleted": true})
}

func posSettingsFieldsInclude(fields map[string]json.RawMessage, keys ...string) bool {
	for _, key := range keys {
		if _, present := fields[key]; present {
			return true
		}
	}
	return false
}

func (a *app) savePOSSettings(w http.ResponseWriter, r *http.Request, user adminUser) {
	previous, err := a.ensurePOSSettings(r.Context(), user.ID)
	if err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	var raw json.RawMessage
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 6<<20)).Decode(&raw) != nil {
		writeJSON(w, 400, map[string]string{"error": "ข้อมูลตั้งค่าไม่ถูกต้อง"})
		return
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || len(fields) == 0 {
		writeJSON(w, 400, map[string]string{"error": "ข้อมูลตั้งค่าไม่ถูกต้อง"})
		return
	}
	b := previous
	if json.Unmarshal(raw, &b) != nil {
		writeJSON(w, 400, map[string]string{"error": "ข้อมูลตั้งค่าไม่ถูกต้อง"})
		return
	}
	if b.LogoData == posSettingsImageURL("logo", previous.LogoData) {
		b.LogoData = previous.LogoData
	}
	if b.NavbarIconData == posSettingsImageURL("navbar", previous.NavbarIconData) {
		b.NavbarIconData = previous.NavbarIconData
	}
	if b.PaymentQRImage == posSettingsImageURL("qr", previous.PaymentQRImage) {
		b.PaymentQRImage = previous.PaymentQRImage
	}
	storeTouched := posSettingsFieldsInclude(fields, "promptPayType", "promptPayId", "promptPayReceiverName", "receiptHeader", "logoData", "defaultLowStock", "inheritBookingPromptPay", "paymentQrImage", "storeTaxId", "storePhone", "storeEmail", "storeAddress", "navbarTitle", "navbarIconData")
	stockTouched := posSettingsFieldsInclude(fields, "secondaryStockEnabled", "primaryStockName", "secondaryStockName", "saleStockLocation")
	displayTouched := posSettingsFieldsInclude(fields, "customerDisplayTitle", "customerDisplayHighlight", "customerDisplaySubtitle", "customerDisplayCardText", "customerDisplayCtaText")
	printerTouched := posSettingsFieldsInclude(fields, "receiptFooter")
	taxTouched := posSettingsFieldsInclude(fields, "taxRatePercent", "pricesIncludeTax")
	promptPayTouched := posSettingsFieldsInclude(fields, "promptPayType", "promptPayId", "promptPayReceiverName", "inheritBookingPromptPay", "paymentQrImage")
	themeTouched := posSettingsFieldsInclude(fields, "theme", "language")

	if storeTouched {
		b.ReceiptHeader = strings.TrimSpace(b.ReceiptHeader)
		b.StoreTaxID, b.StorePhone = strings.TrimSpace(b.StoreTaxID), strings.TrimSpace(b.StorePhone)
		b.StoreEmail, b.StoreAddress = strings.ToLower(strings.TrimSpace(b.StoreEmail)), strings.TrimSpace(b.StoreAddress)
		b.NavbarTitle = strings.TrimSpace(b.NavbarTitle)
	}
	if printerTouched {
		b.ReceiptFooter = strings.TrimSpace(b.ReceiptFooter)
	}
	if stockTouched {
		b.PrimaryStockName, b.SecondaryStockName = strings.TrimSpace(b.PrimaryStockName), strings.TrimSpace(b.SecondaryStockName)
		if b.PrimaryStockName == "" {
			b.PrimaryStockName = "สต็อกหลัก"
		}
		if b.SecondaryStockName == "" {
			b.SecondaryStockName = "สต็อกที่ 2"
		}
		if !validStockLocation(b.SaleStockLocation) || !b.SecondaryStockEnabled {
			b.SaleStockLocation = "primary"
		}
	}
	if displayTouched {
		b.CustomerDisplayTitle, b.CustomerDisplayHighlight = strings.TrimSpace(b.CustomerDisplayTitle), strings.TrimSpace(b.CustomerDisplayHighlight)
		b.CustomerDisplaySubtitle, b.CustomerDisplayCardText, b.CustomerDisplayCTAText = strings.TrimSpace(b.CustomerDisplaySubtitle), strings.TrimSpace(b.CustomerDisplayCardText), strings.TrimSpace(b.CustomerDisplayCTAText)
		if b.CustomerDisplayTitle == "" {
			b.CustomerDisplayTitle = "พร้อมเสิร์ฟความอร่อย"
		}
		if b.CustomerDisplayHighlight == "" {
			b.CustomerDisplayHighlight = "เครื่องดื่ม & เบเกอรี่สดใหม่"
		}
		if b.CustomerDisplaySubtitle == "" {
			b.CustomerDisplaySubtitle = "เชิญสั่งรายการเครื่องดื่ม กาแฟสด และเบเกอรี่ได้ที่เคาน์เตอร์\nหน้าจอจะแสดงรายการสินค้าและยอดเงินชำระแบบเรียลไทม์"
		}
		if b.CustomerDisplayCardText == "" {
			b.CustomerDisplayCardText = "คัดสรรวัตถุดิบคุณภาพเพื่อรสชาติที่ดีที่สุด"
		}
		if b.CustomerDisplayCTAText == "" {
			b.CustomerDisplayCTAText = "สั่งรายการได้ที่พนักงานแคชเชียร์"
		}
	}
	validEmail := true
	if storeTouched && b.StoreEmail != "" {
		parsed, err := mail.ParseAddress(b.StoreEmail)
		validEmail = err == nil && strings.EqualFold(parsed.Address, b.StoreEmail)
	}
	validTaxID := b.StoreTaxID == ""
	if storeTouched && len(b.StoreTaxID) == 13 {
		validTaxID = true
		for _, c := range b.StoreTaxID {
			if c < '0' || c > '9' {
				validTaxID = false
				break
			}
		}
	}
	invalidStockSettings := stockTouched && (len(b.PrimaryStockName) > 80 || len(b.SecondaryStockName) > 80)
	invalidStoreSettings := storeTouched && (b.ReceiptHeader == "" || b.DefaultLowStock < 0 || b.DefaultLowStock > 1_000_000 || len(b.ReceiptHeader) > 200 || len(b.NavbarTitle) > 80 || len(b.PromptPayReceiverName) > 200 || len(b.StorePhone) > 30 || len(b.StoreEmail) > 254 || len(b.StoreAddress) > 500 || !validEmail || !validTaxID || !posImageWithinLimit(b.LogoData, 2*1024*1024) || !validManagedImage(b.LogoData) || !posImageWithinLimit(b.NavbarIconData, 2*1024*1024) || !validManagedImage(b.NavbarIconData) || !posImageWithinLimit(b.PaymentQRImage, 2*1024*1024) || !validManagedImage(b.PaymentQRImage))
	invalidDisplaySettings := displayTouched && (len(b.CustomerDisplayTitle) > 120 || len(b.CustomerDisplayHighlight) > 120 || len(b.CustomerDisplaySubtitle) > 300 || len(b.CustomerDisplayCardText) > 300 || len(b.CustomerDisplayCTAText) > 160)
	invalidPrinterSettings := printerTouched && len(b.ReceiptFooter) > 500
	invalidTaxSettings := taxTouched && (b.TaxRatePercent < 0 || b.TaxRatePercent > 100)
	if invalidStoreSettings {
		writeJSON(w, 400, map[string]string{"error": "กรุณาตรวจข้อมูลร้าน อีเมล เลขผู้เสียภาษี และรูปภาพอีกครั้ง"})
		return
	}
	if invalidStockSettings {
		writeJSON(w, 400, map[string]string{"error": "กรุณาตรวจชื่อและการตั้งค่าคลังสินค้าอีกครั้ง"})
		return
	}
	if invalidDisplaySettings {
		writeJSON(w, 400, map[string]string{"error": "กรุณาตรวจข้อความจอลูกค้าอีกครั้ง"})
		return
	}
	if invalidPrinterSettings {
		writeJSON(w, 400, map[string]string{"error": "ข้อความท้ายใบเสร็จยาวเกิน 500 ตัวอักษร"})
		return
	}
	if invalidTaxSettings {
		writeJSON(w, 400, map[string]string{"error": "อัตราภาษีต้องอยู่ระหว่าง 0 ถึง 100"})
		return
	}
	if promptPayTouched {
		b.PromptPayType, b.PromptPayID, b.PromptPayReceiverName = strings.TrimSpace(b.PromptPayType), strings.TrimSpace(b.PromptPayID), strings.TrimSpace(b.PromptPayReceiverName)
		if b.PromptPayType == "" {
			b.PromptPayType = "mobile"
		}
		if b.PromptPayType != "mobile" && b.PromptPayType != "national_id" && b.PromptPayType != "ewallet" {
			writeJSON(w, 400, map[string]string{"error": "ประเภท PromptPay ไม่ถูกต้อง"})
			return
		}
		if b.PromptPayID != "" {
			if _, _, err := normalizePromptPayTarget(promptPaySettings{ID: b.PromptPayID, Type: b.PromptPayType}); err != nil {
				writeJSON(w, 400, map[string]string{"error": "PromptPay setting ไม่ถูกต้อง"})
				return
			}
		}
	}
	if themeTouched {
		if b.Theme != "dark" {
			b.Theme = "light"
		}
		if b.Language != "en" {
			b.Language = "th"
		}
	}
	if previous.SecondaryStockEnabled && !b.SecondaryStockEnabled {
		var remaining int64
		if err := a.db.QueryRowContext(r.Context(), `select coalesce(sum(secondary_stock_quantity),0) from pos_products where admin_id=$1 and deleted_at is null and track_stock`, user.ID).Scan(&remaining); err != nil {
			writePOSInternalError(w, r, err)
			return
		}
		if remaining != 0 {
			writeJSON(w, http.StatusConflict, map[string]any{"error": fmt.Sprintf("ยังปิดสต็อกที่ 2 ไม่ได้: คงเหลือ %d ชิ้น กรุณาโอนกลับสต็อกหลักให้หมดก่อน", remaining), "remainingSecondaryStockQuantity": remaining})
			return
		}
	}
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	defer tx.Rollback()
	if err = externalizeImages(r.Context(), tx, user.ID, "pos", &b.LogoData, &b.NavbarIconData, &b.PaymentQRImage); err != nil {
		writeJSON(w, 400, map[string]string{"error": "บันทึกรูป POS ไม่สำเร็จ"})
		return
	}
	_, err = tx.ExecContext(r.Context(), `insert into pos_settings (admin_id,promptpay_type,promptpay_id,promptpay_receiver_name,receipt_header,receipt_footer,logo_data,default_low_stock,theme,language,tax_rate_percent,prices_include_tax,inherit_booking_promptpay,payment_qr_image,store_tax_id,store_phone,store_email,store_address,navbar_title,navbar_icon_data,customer_display_title,customer_display_highlight,customer_display_subtitle,customer_display_card_text,customer_display_cta_text,secondary_stock_enabled,primary_stock_name,secondary_stock_name,sale_stock_location) values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,$25,$26,$27,$28,$29) on conflict (admin_id) do update set promptpay_type=excluded.promptpay_type,promptpay_id=excluded.promptpay_id,promptpay_receiver_name=excluded.promptpay_receiver_name,receipt_header=excluded.receipt_header,receipt_footer=excluded.receipt_footer,logo_data=excluded.logo_data,default_low_stock=excluded.default_low_stock,theme=excluded.theme,language=excluded.language,tax_rate_percent=excluded.tax_rate_percent,prices_include_tax=excluded.prices_include_tax,inherit_booking_promptpay=excluded.inherit_booking_promptpay,payment_qr_image=excluded.payment_qr_image,store_tax_id=excluded.store_tax_id,store_phone=excluded.store_phone,store_email=excluded.store_email,store_address=excluded.store_address,navbar_title=excluded.navbar_title,navbar_icon_data=excluded.navbar_icon_data,customer_display_title=excluded.customer_display_title,customer_display_highlight=excluded.customer_display_highlight,customer_display_subtitle=excluded.customer_display_subtitle,customer_display_card_text=excluded.customer_display_card_text,customer_display_cta_text=excluded.customer_display_cta_text,secondary_stock_enabled=excluded.secondary_stock_enabled,primary_stock_name=excluded.primary_stock_name,secondary_stock_name=excluded.secondary_stock_name,sale_stock_location=excluded.sale_stock_location,updated_at=now()`, user.ID, b.PromptPayType, b.PromptPayID, b.PromptPayReceiverName, b.ReceiptHeader, b.ReceiptFooter, b.LogoData, b.DefaultLowStock, b.Theme, b.Language, b.TaxRatePercent, b.PricesIncludeTax, b.InheritBookingPromptPay, b.PaymentQRImage, b.StoreTaxID, b.StorePhone, b.StoreEmail, b.StoreAddress, b.NavbarTitle, b.NavbarIconData, b.CustomerDisplayTitle, b.CustomerDisplayHighlight, b.CustomerDisplaySubtitle, b.CustomerDisplayCardText, b.CustomerDisplayCTAText, b.SecondaryStockEnabled, b.PrimaryStockName, b.SecondaryStockName, b.SaleStockLocation)
	if err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	if err = a.insertActivityLogTx(r.Context(), tx, posActorType(user), posActorID(user), "update_pos_settings", "pos_settings", user.ID, map[string]any{"adminId": user.ID, "before": posSettingsAuditSnapshot(previous), "after": posSettingsAuditSnapshot(b)}); err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	if err = tx.Commit(); err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]string{"status": "settings_updated"})
}

func decodePOSProduct(w http.ResponseWriter, r *http.Request) (posProductRecord, bool) {
	var p posProductRecord
	var raw json.RawMessage
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 3<<20)).Decode(&raw) != nil || json.Unmarshal(raw, &p) != nil {
		writeJSON(w, 400, map[string]string{"error": "invalid product"})
		return p, false
	}
	var fields map[string]json.RawMessage
	_ = json.Unmarshal(raw, &fields)
	if _, present := fields["trackStock"]; !present {
		p.TrackStock = true
	}
	p.SKU, p.Category, p.Name, p.Unit = strings.TrimSpace(p.SKU), strings.TrimSpace(p.Category), strings.TrimSpace(p.Name), strings.TrimSpace(p.Unit)
	p.Barcode, p.Description = strings.TrimSpace(p.Barcode), strings.TrimSpace(p.Description)
	if p.CostSatang == 0 && p.CostTHB > 0 {
		p.CostSatang = int64(p.CostTHB) * 100
	}
	if p.PriceSatang == 0 && p.PriceTHB > 0 {
		p.PriceSatang = int64(p.PriceTHB) * 100
	}
	p.CostTHB = roundedBaht(p.CostSatang)
	p.PriceTHB = roundedBaht(p.PriceSatang)
	if !p.TrackStock {
		p.StockQuantity = 0
		p.SecondaryStockQuantity = 0
		p.LowStockThreshold = 0
		p.UnitsPerPack = 0
	}
	if p.SKU == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "กรุณากรอกรหัส SKU", "code": "sku_required"})
		return p, false
	}
	keepExistingImage := r.Method == http.MethodPatch && strings.HasPrefix(r.URL.Path, "/api/admin/pos/products/") && p.ImageData == r.URL.Path+"/image"
	validImage := keepExistingImage || (posImageWithinLimit(p.ImageData, 2*1024*1024) && validManagedImage(p.ImageData))
	if p.Name == "" || len(p.Name) > 160 || len(p.SKU) > 80 || len(p.Barcode) > 100 || len(p.Description) > 1000 || len(p.Category) > 100 || len(p.Unit) > 40 || !validImage || p.PriceSatang < 0 || p.PriceSatang > 1_000_000_000 || p.CostSatang < 0 || p.CostSatang > 1_000_000_000 || p.StockQuantity < 0 || p.SecondaryStockQuantity < 0 || (!p.TrackStock && (p.StockQuantity != 0 || p.SecondaryStockQuantity != 0)) || p.LowStockThreshold < 0 || p.UnitsPerPack < 0 || p.UnitsPerPack > 1_000_000 {
		writeJSON(w, 400, map[string]string{"error": "invalid product"})
		return p, false
	}
	return p, true
}

func posProductConflict(err error) (message, code string, ok bool) {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23505" {
		return "", "", false
	}
	switch pgErr.ConstraintName {
	case "idx_pos_products_sku":
		return "รหัส SKU นี้ถูกใช้แล้ว กรุณาใช้รหัสอื่น", "duplicate_sku", true
	case "idx_pos_products_barcode":
		return "บาร์โค้ดนี้ถูกใช้กับสินค้าอื่นแล้ว", "duplicate_barcode", true
	default:
		return "ข้อมูลสินค้าซ้ำกับรายการเดิม", "duplicate_product", true
	}
}

func roundedBaht(satang int64) int {
	return int((satang + 50) / 100)
}

func posImageWithinLimit(data string, maxBytes int) bool {
	if data == "" || managedImageID(data) != "" {
		return true
	}
	comma := strings.IndexByte(data, ',')
	if comma < 0 {
		return false
	}
	raw, err := base64.StdEncoding.DecodeString(data[comma+1:])
	return err == nil && len(raw) <= maxBytes
}

func (a *app) insertPOSProductTx(ctx context.Context, tx *sql.Tx, user adminUser, p posProductRecord) error {
	_, err := tx.ExecContext(ctx, `insert into pos_products (id,admin_id,sku,category,name,price_thb,price_satang,cost_thb,cost_satang,stock_quantity,secondary_stock_quantity,track_stock,low_stock_threshold,active,unit,units_per_pack,image_data,barcode,description,is_popular) values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20)`, p.ID, user.ID, p.SKU, p.Category, p.Name, p.PriceTHB, p.PriceSatang, p.CostTHB, p.CostSatang, p.StockQuantity, p.SecondaryStockQuantity, p.TrackStock, p.LowStockThreshold, p.Active, p.Unit, p.UnitsPerPack, p.ImageData, p.Barcode, p.Description, p.Popular)
	if err != nil {
		return err
	}
	for _, initial := range []struct {
		location string
		quantity int
	}{{"primary", p.StockQuantity}, {"secondary", p.SecondaryStockQuantity}} {
		if p.TrackStock && initial.quantity > 0 {
			if _, err = tx.ExecContext(ctx, `insert into pos_stock_movements (admin_id,product_id,delta,balance,reason,note,actor_id,actor_type,actor_name,unit_cost_thb,total_cost_thb,previous_cost_thb,resulting_cost_thb,unit_cost_satang,gross_total_satang,net_total_satang,resulting_cost_satang,stock_location) values ($1,$2,$3,$3,'restock','สต็อกเริ่มต้น',$4,$5,$6,$7,$8,0,$7,$9,$10,$10,$9,$11)`, user.ID, p.ID, initial.quantity, posActorID(user), posActorType(user), posActorName(user), p.CostTHB, initial.quantity*p.CostTHB, p.CostSatang, int64(initial.quantity)*p.CostSatang, initial.location); err != nil {
				return err
			}
		}
	}
	if err = a.insertActivityLogTx(ctx, tx, posActorType(user), posActorID(user), "create_pos_product", "pos_product", p.ID, map[string]any{"adminId": user.ID, "after": posProductAuditSnapshot(p)}); err != nil {
		return err
	}
	return nil
}

func (a *app) createPOSProduct(w http.ResponseWriter, r *http.Request, user adminUser) {
	p, ok := decodePOSProduct(w, r)
	if !ok {
		return
	}
	if p.TrackStock && p.LowStockThreshold == 0 {
		settings, _ := a.ensurePOSSettings(r.Context(), user.ID)
		p.LowStockThreshold = settings.DefaultLowStock
	}
	p.ID = "product-" + randHex(8)
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	defer tx.Rollback()
	if err = externalizeImages(r.Context(), tx, user.ID, "pos", &p.ImageData); err != nil {
		writeJSON(w, 400, map[string]string{"error": "บันทึกรูป POS ไม่สำเร็จ"})
		return
	}
	if err = a.insertPOSProductTx(r.Context(), tx, user, p); err != nil {
		if message, code, conflict := posProductConflict(err); conflict {
			writeJSON(w, http.StatusConflict, map[string]string{"error": message, "code": code})
		} else {
			writePOSInternalError(w, r, err)
		}
		return
	}
	if err = tx.Commit(); err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	writeJSON(w, 201, p)
}

func (a *app) patchPOSProduct(w http.ResponseWriter, r *http.Request, user adminUser, id string) {
	p, ok := decodePOSProduct(w, r)
	if !ok {
		return
	}
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	defer tx.Rollback()
	var previous posProductRecord
	if err = tx.QueryRowContext(r.Context(), `select sku,category,name,price_satang,cost_satang,stock_quantity,secondary_stock_quantity,track_stock,low_stock_threshold,active,unit,units_per_pack,image_data,barcode,description,is_popular from pos_products where id=$1 and admin_id=$2 and deleted_at is null for update`, id, user.ID).Scan(&previous.SKU, &previous.Category, &previous.Name, &previous.PriceSatang, &previous.CostSatang, &previous.StockQuantity, &previous.SecondaryStockQuantity, &previous.TrackStock, &previous.LowStockThreshold, &previous.Active, &previous.Unit, &previous.UnitsPerPack, &previous.ImageData, &previous.Barcode, &previous.Description, &previous.Popular); err != nil {
		writeJSON(w, 404, map[string]string{"error": "product not found"})
		return
	}
	if previous.TrackStock && !p.TrackStock && (previous.StockQuantity != 0 || previous.SecondaryStockQuantity != 0) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "กรุณาปรับยอดทั้งสองสต็อกเป็นศูนย์ก่อนปิดการติดตามสต็อก"})
		return
	}
	if !hasPOSPermission(user, "view_costs") {
		// Hidden/default client values must not overwrite the stored average cost.
		p.CostSatang = previous.CostSatang
		p.CostTHB = roundedBaht(previous.CostSatang)
	}
	if p.ImageData == posProductImageURL(id) {
		p.ImageData = previous.ImageData
	} else if err = externalizeImages(r.Context(), tx, user.ID, "pos", &p.ImageData); err != nil {
		writeJSON(w, 400, map[string]string{"error": "บันทึกรูป POS ไม่สำเร็จ"})
		return
	}
	result, err := tx.ExecContext(r.Context(), `update pos_products set category=$3,name=$4,price_thb=$5,price_satang=$6,cost_thb=$7,cost_satang=$8,track_stock=$9,low_stock_threshold=$10,active=$11,unit=$12,units_per_pack=$13,image_data=$14,barcode=$15,description=$16,is_popular=$17,updated_at=now() where id=$1 and admin_id=$2 and deleted_at is null`, id, user.ID, p.Category, p.Name, p.PriceTHB, p.PriceSatang, p.CostTHB, p.CostSatang, p.TrackStock, p.LowStockThreshold, p.Active, p.Unit, p.UnitsPerPack, p.ImageData, p.Barcode, p.Description, p.Popular)
	if err != nil {
		writeJSON(w, 409, map[string]string{"error": "SKU ซ้ำหรือข้อมูลสินค้าไม่ถูกต้อง"})
		return
	}
	if count, _ := result.RowsAffected(); count == 0 {
		writeJSON(w, 404, map[string]string{"error": "product not found"})
		return
	}
	p.SKU, p.StockQuantity, p.SecondaryStockQuantity = previous.SKU, previous.StockQuantity, previous.SecondaryStockQuantity
	if err = a.insertActivityLogTx(r.Context(), tx, posActorType(user), posActorID(user), "update_pos_product", "pos_product", id, map[string]any{"adminId": user.ID, "before": posProductAuditSnapshot(previous), "after": posProductAuditSnapshot(p)}); err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	if err = tx.Commit(); err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "product_updated"})
}

func (a *app) deletePOSProduct(w http.ResponseWriter, r *http.Request, user adminUser, id string) {
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	defer tx.Rollback()
	var name, sku string
	var stock int
	if err = tx.QueryRowContext(r.Context(), `select name,sku,stock_quantity from pos_products where id=$1 and admin_id=$2 and deleted_at is null for update`, id, user.ID).Scan(&name, &sku, &stock); err != nil {
		writeJSON(w, 404, map[string]string{"error": "product not found"})
		return
	}
	result, err := tx.ExecContext(r.Context(), `update pos_products set active=false,deleted_at=now(),updated_at=now() where id=$1 and admin_id=$2 and deleted_at is null`, id, user.ID)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "ปิดการขายสินค้าไม่สำเร็จ"})
		return
	}
	if count, _ := result.RowsAffected(); count == 0 {
		writeJSON(w, 404, map[string]string{"error": "product not found"})
		return
	}
	if err = a.insertActivityLogTx(r.Context(), tx, posActorType(user), posActorID(user), "disable_pos_product", "pos_product", id, map[string]any{"adminId": user.ID, "name": name, "sku": sku, "stockQuantity": stock, "beforeActive": true, "afterActive": false}); err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	if err = tx.Commit(); err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"deleted": true})
}

func (a *app) adjustPOSStock(w http.ResponseWriter, r *http.Request, user adminUser, id string) {
	var b struct {
		Delta      int    `json:"delta"`
		CostTHB    *int   `json:"costThb"`
		CostSatang *int64 `json:"costSatang"`
		Note       string `json:"note"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&b) != nil {
		writeJSON(w, 400, map[string]string{"error": "invalid stock adjustment"})
		return
	}
	if b.CostSatang == nil && b.CostTHB != nil {
		value := int64(*b.CostTHB) * 100
		b.CostSatang = &value
	}
	if (b.Delta == 0 && b.CostTHB == nil && b.CostSatang == nil) || (b.CostTHB != nil && *b.CostTHB < 0) || (b.CostSatang != nil && *b.CostSatang < 0) || len(b.Note) > 300 {
		writeJSON(w, 400, map[string]string{"error": "invalid stock adjustment"})
		return
	}
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	defer tx.Rollback()
	var previousBalance int
	var previousCostSatang int64
	var trackStock bool
	if err = tx.QueryRowContext(r.Context(), `select stock_quantity,cost_satang,track_stock from pos_products where id=$1 and admin_id=$2 and deleted_at is null for update`, id, user.ID).Scan(&previousBalance, &previousCostSatang, &trackStock); err != nil {
		writeJSON(w, 404, map[string]string{"error": "product not found"})
		return
	}
	if !trackStock {
		writeJSON(w, 409, map[string]string{"error": "สินค้านี้ไม่ติดตามสต็อก"})
		return
	}
	var balance int
	var costTHB *int
	if b.CostSatang != nil {
		value := roundedBaht(*b.CostSatang)
		costTHB = &value
	}
	if err = tx.QueryRowContext(r.Context(), `update pos_products set stock_quantity=stock_quantity+$3,cost_thb=coalesce($4,cost_thb),cost_satang=coalesce($5,cost_satang),updated_at=now() where id=$1 and admin_id=$2 and deleted_at is null and stock_quantity+$3>=0 returning stock_quantity`, id, user.ID, b.Delta, costTHB, b.CostSatang).Scan(&balance); err != nil {
		writeJSON(w, 409, map[string]string{"error": "สต็อกไม่เพียงพอหรือไม่พบสินค้า"})
		return
	}
	if b.Delta != 0 {
		reason := "adjustment"
		if b.Delta > 0 {
			reason = "restock"
		}
		_, err = tx.ExecContext(r.Context(), `insert into pos_stock_movements (admin_id,product_id,delta,balance,reason,note,actor_id,actor_type,actor_name,stock_location) values ($1,$2,$3,$4,$5,$6,$7,$8,$9,'primary')`, user.ID, id, b.Delta, balance, reason, strings.TrimSpace(b.Note), posActorID(user), posActorType(user), posActorName(user))
	}
	resultingCostSatang := previousCostSatang
	if b.CostSatang != nil {
		resultingCostSatang = *b.CostSatang
	}
	if err == nil {
		err = a.insertActivityLogTx(r.Context(), tx, posActorType(user), posActorID(user), "adjust_pos_stock", "pos_product", id, map[string]any{
			"adminId": user.ID, "delta": b.Delta, "beforeQuantity": previousBalance, "afterQuantity": balance,
			"beforeCostSatang": previousCostSatang, "afterCostSatang": resultingCostSatang, "hasNote": strings.TrimSpace(b.Note) != "",
		})
	}
	if err != nil || tx.Commit() != nil {
		writeJSON(w, 500, map[string]string{"error": "บันทึกสต็อกไม่สำเร็จ"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "stock_adjusted"})
}

type posStockBatchRequest struct {
	Name                     string                   `json:"name"`
	Mode                     string                   `json:"mode"`
	Note                     string                   `json:"note"`
	SupplierID               string                   `json:"supplierId"`
	ExternalReferenceNo      string                   `json:"externalReferenceNo"`
	DiscountType             string                   `json:"discountType"`
	DiscountAmountSatang     int64                    `json:"discountAmountSatang"`
	DiscountRateBPS          int                      `json:"discountRateBps"`
	StockLocation            string                   `json:"stockLocation"`
	SourceStockLocation      string                   `json:"sourceStockLocation"`
	DestinationStockLocation string                   `json:"destinationStockLocation"`
	Items                    []posStockBatchItemInput `json:"items"`
}

type posStockBatchItemInput struct {
	ProductID        string `json:"productId"`
	Quantity         int    `json:"quantity"`
	TargetQuantity   int    `json:"targetQuantity"`
	CostTHB          *int   `json:"costThb"`
	CostSatang       *int64 `json:"costSatang"`
	TotalValueSatang *int64 `json:"totalValueSatang"`
	Note             string `json:"note"`
}

func weightedAverageCostSatang(currentQuantity int, currentCostSatang int64, incomingQuantity int, incomingNetSatang int64) int64 {
	newQuantity := currentQuantity + incomingQuantity
	if newQuantity <= 0 {
		return currentCostSatang
	}
	total := int64(currentQuantity)*currentCostSatang + incomingNetSatang
	return (total + int64(newQuantity)/2) / int64(newQuantity)
}

func unitCostFromLineTotalSatang(lineTotalSatang int64, quantity int) int64 {
	if lineTotalSatang < 0 || quantity <= 0 {
		return 0
	}
	return (lineTotalSatang + int64(quantity)/2) / int64(quantity)
}

func stockDiscountSatang(grossSatang int64, discountType string, amountSatang int64, rateBPS int) int64 {
	if discountType == "percent" {
		rate := int64(rateBPS)
		return (grossSatang/10000)*rate + ((grossSatang%10000)*rate+5000)/10000
	}
	return amountSatang
}

func allocateStockDiscount(unitCosts []int64, quantities []int, discountSatang int64) ([]int64, error) {
	if len(unitCosts) != len(quantities) || discountSatang < 0 {
		return nil, errors.New("invalid discount")
	}
	lineTotals := make([]int64, len(unitCosts))
	for index := range unitCosts {
		if unitCosts[index] < 0 || quantities[index] <= 0 {
			return nil, errors.New("invalid discount item")
		}
		lineTotals[index] = unitCosts[index] * int64(quantities[index])
	}
	return allocateStockDiscountByLineTotals(lineTotals, quantities, discountSatang)
}

func allocateStockDiscountByLineTotals(lineTotals []int64, quantities []int, discountSatang int64) ([]int64, error) {
	allocated := make([]int64, len(lineTotals))
	if len(lineTotals) != len(quantities) || discountSatang < 0 {
		return nil, errors.New("invalid discount")
	}
	capacities := append([]int64(nil), lineTotals...)
	var gross int64
	for index := range capacities {
		if capacities[index] < 0 || quantities[index] <= 0 || gross > math.MaxInt64-capacities[index] {
			return nil, errors.New("invalid discount item")
		}
		gross += capacities[index]
	}
	if discountSatang > gross {
		return nil, errors.New("discount exceeds gross total")
	}
	remaining := discountSatang
	for remaining > 0 {
		activeUnits := int64(0)
		for index := range capacities {
			if allocated[index] < capacities[index] {
				activeUnits += int64(quantities[index])
			}
		}
		if activeUnits == 0 {
			return nil, errors.New("discount cannot be allocated")
		}
		perUnit := remaining / activeUnits
		progress := int64(0)
		if perUnit > 0 {
			for index := range capacities {
				capacityLeft := capacities[index] - allocated[index]
				if capacityLeft <= 0 {
					continue
				}
				share := perUnit * int64(quantities[index])
				if share > capacityLeft {
					share = capacityLeft
				}
				if share > remaining-progress {
					share = remaining - progress
				}
				allocated[index] += share
				progress += share
			}
		}
		remaining -= progress
		if remaining == 0 {
			break
		}
		progress = 0
		for index := range capacities {
			capacityLeft := capacities[index] - allocated[index]
			if capacityLeft <= 0 {
				continue
			}
			share := int64(quantities[index])
			if share > capacityLeft {
				share = capacityLeft
			}
			if share > remaining-progress {
				share = remaining - progress
			}
			allocated[index] += share
			progress += share
			if progress == remaining {
				break
			}
		}
		if progress == 0 {
			return nil, errors.New("discount cannot be allocated")
		}
		remaining -= progress
	}
	return allocated, nil
}

func (a *app) adjustPOSStockBatch(w http.ResponseWriter, r *http.Request, user adminUser) {
	var b posStockBatchRequest
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 128<<10)).Decode(&b) != nil || (b.Mode != "in" && b.Mode != "out" && b.Mode != "adjust" && b.Mode != "transfer") || len(b.Items) == 0 || len(b.Items) > 200 || len(b.Note) > 300 {
		writeJSON(w, 400, map[string]string{"error": "invalid stock batch"})
		return
	}
	b.Name, b.Note, b.SupplierID, b.ExternalReferenceNo = strings.TrimSpace(b.Name), strings.TrimSpace(b.Note), strings.TrimSpace(b.SupplierID), strings.TrimSpace(b.ExternalReferenceNo)
	if b.StockLocation == "" {
		b.StockLocation = "primary"
	}
	settings, _ := a.ensurePOSSettings(r.Context(), user.ID)
	if !validStockLocation(b.StockLocation) || (b.StockLocation == "secondary" && !settings.SecondaryStockEnabled) {
		writeJSON(w, 400, map[string]string{"error": "สต็อกที่เลือกไม่ถูกต้อง"})
		return
	}
	if b.Mode == "transfer" {
		if !settings.SecondaryStockEnabled || !validStockLocation(b.SourceStockLocation) || !validStockLocation(b.DestinationStockLocation) || b.SourceStockLocation == b.DestinationStockLocation {
			writeJSON(w, 400, map[string]string{"error": "ต้นทางหรือปลายทางการโอนไม่ถูกต้อง"})
			return
		}
		b.StockLocation = b.SourceStockLocation
	}
	if b.DiscountType == "" {
		b.DiscountType = "amount"
	}
	if b.Mode != "in" {
		b.SupplierID, b.ExternalReferenceNo, b.DiscountType, b.DiscountAmountSatang, b.DiscountRateBPS = "", "", "amount", 0, 0
	}
	if b.Name == "" || len(b.Name) > 160 {
		writeJSON(w, 400, map[string]string{"error": "กรุณาระบุชื่อรายการไม่เกิน 160 ตัวอักษร"})
		return
	}
	if len(b.ExternalReferenceNo) > 120 {
		writeJSON(w, 400, map[string]string{"error": "เลขที่ใบส่งของหรือเลขบิลต้องไม่เกิน 120 ตัวอักษร"})
		return
	}
	if (b.DiscountType != "amount" && b.DiscountType != "percent") || b.DiscountAmountSatang < 0 || b.DiscountRateBPS < 0 || b.DiscountRateBPS > 10000 {
		writeJSON(w, 400, map[string]string{"error": "ส่วนลดไม่ถูกต้อง"})
		return
	}
	ids := make([]string, 0, len(b.Items))
	seen := map[string]bool{}
	for index := range b.Items {
		item := &b.Items[index]
		item.ProductID, item.Note = strings.TrimSpace(item.ProductID), strings.TrimSpace(item.Note)
		if item.CostSatang == nil && item.CostTHB != nil {
			value := int64(*item.CostTHB) * 100
			item.CostSatang = &value
		}
		// Backward compatibility: older clients send costSatang per unit.
		if b.Mode == "in" && item.TotalValueSatang == nil && item.CostSatang != nil && item.Quantity > 0 && *item.CostSatang <= math.MaxInt64/int64(item.Quantity) {
			value := *item.CostSatang * int64(item.Quantity)
			item.TotalValueSatang = &value
		}
		if item.ProductID == "" || seen[item.ProductID] || item.Quantity > 1_000_000 || item.TargetQuantity > 1_000_000 || len(item.Note) > 300 || (b.Mode != "adjust" && item.Quantity <= 0) || (b.Mode == "adjust" && item.TargetQuantity < 0) || (item.CostSatang != nil && (*item.CostSatang < 0 || *item.CostSatang > 1_000_000_000)) || (item.TotalValueSatang != nil && (*item.TotalValueSatang < 0 || *item.TotalValueSatang > 1_000_000_000_000_000)) || (b.Mode == "in" && item.TotalValueSatang == nil) {
			writeJSON(w, 400, map[string]string{"error": "ข้อมูลสินค้าในรายการไม่ถูกต้อง"})
			return
		}
		seen[item.ProductID] = true
		ids = append(ids, item.ProductID)
	}
	sort.Strings(ids)
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(r.Context(), `select pg_advisory_xact_lock(hashtext($1))`, "pos-stock-batch:"+user.ID+":"+strings.ToLower(b.Name)); err != nil {
		writeJSON(w, 500, map[string]string{"error": "ล็อกเอกสารสต็อกไม่สำเร็จ"})
		return
	}
	var duplicate bool
	if err = tx.QueryRowContext(r.Context(), `select exists(select 1 from pos_stock_batches where admin_id=$1 and lower(name)=lower($2))`, user.ID, b.Name).Scan(&duplicate); err != nil {
		writeJSON(w, 500, map[string]string{"error": "ตรวจสอบเลขที่เอกสารไม่สำเร็จ"})
		return
	}
	if duplicate {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "เลขที่เอกสารนี้ถูกบันทึกแล้ว"})
		return
	}
	type lockedProduct struct {
		primaryStock   int
		secondaryStock int
		trackStock     bool
		costSatang     int64
		name           string
	}
	locked := map[string]lockedProduct{}
	for _, id := range ids {
		var p lockedProduct
		if err = tx.QueryRowContext(r.Context(), `select stock_quantity,secondary_stock_quantity,track_stock,cost_satang,name from pos_products where id=$1 and admin_id=$2 and deleted_at is null for update`, id, user.ID).Scan(&p.primaryStock, &p.secondaryStock, &p.trackStock, &p.costSatang, &p.name); err != nil {
			writeJSON(w, 404, map[string]string{"error": "ไม่พบสินค้าในรายการ"})
			return
		}
		if !p.trackStock {
			writeJSON(w, 400, map[string]string{"error": "สินค้าที่ไม่ติดตามสต็อกไม่สามารถทำรายการสต็อกได้"})
			return
		}
		locked[id] = p
	}
	supplierName := ""
	if b.SupplierID != "" {
		if err = tx.QueryRowContext(r.Context(), `select name from pos_suppliers where id=$1 and admin_id=$2 and active`, b.SupplierID, user.ID).Scan(&supplierName); err != nil {
			writeJSON(w, 400, map[string]string{"error": "ไม่พบซัพพลายเออร์"})
			return
		}
	}
	lineTotals := make([]int64, len(b.Items))
	quantities := make([]int, len(b.Items))
	var grossTotalSatang int64
	if b.Mode == "in" {
		for index, item := range b.Items {
			lineTotals[index], quantities[index] = *item.TotalValueSatang, item.Quantity
			if grossTotalSatang > math.MaxInt64-lineTotals[index] {
				writeJSON(w, 400, map[string]string{"error": "มูลค่ารวมสินค้าเกินขอบเขตที่รองรับ"})
				return
			}
			grossTotalSatang += lineTotals[index]
		}
	}
	discountSatang := stockDiscountSatang(grossTotalSatang, b.DiscountType, b.DiscountAmountSatang, b.DiscountRateBPS)
	allocatedDiscounts, allocationErr := allocateStockDiscountByLineTotals(lineTotals, quantities, discountSatang)
	if b.Mode != "in" {
		allocatedDiscounts = make([]int64, len(b.Items))
		allocationErr = nil
	}
	if allocationErr != nil {
		writeJSON(w, 400, map[string]string{"error": "ส่วนลดเกินมูลค่าสินค้า"})
		return
	}
	batchID := "stock-" + randHex(8)
	if _, err = tx.ExecContext(r.Context(), `insert into pos_stock_batches (id,admin_id,name,mode,note,actor_id,actor_type,actor_name,supplier_id,supplier_name,external_reference_no,discount_type,discount_rate_bps,gross_total_satang,discount_satang,net_total_satang,total_cost_satang,total_cost_thb,stock_location,source_stock_location,destination_stock_location) values ($1,$2,$3,$4,$5,$6,$7,$8,nullif($9,''),$10,$11,$12,$13,$14,$15,$16,$16,$17,$18,nullif($19,''),nullif($20,''))`, batchID, user.ID, b.Name, b.Mode, b.Note, posActorID(user), posActorType(user), posActorName(user), b.SupplierID, supplierName, b.ExternalReferenceNo, b.DiscountType, b.DiscountRateBPS, grossTotalSatang, discountSatang, grossTotalSatang-discountSatang, roundedBaht(grossTotalSatang-discountSatang), b.StockLocation, b.SourceStockLocation, b.DestinationStockLocation); err != nil {
		writeJSON(w, 500, map[string]string{"error": "สร้างเอกสารสต็อกไม่สำเร็จ"})
		return
	}
	var totalBatchCostSatang int64
	auditItems := make([]map[string]any, 0, len(b.Items))
	for index, item := range b.Items {
		product := locked[item.ProductID]
		current := product.primaryStock
		if b.StockLocation == "secondary" {
			current = product.secondaryStock
		}
		delta := item.Quantity
		if b.Mode == "out" {
			delta = -item.Quantity
		}
		if b.Mode == "adjust" {
			delta = item.TargetQuantity - current
		}
		if b.Mode == "transfer" {
			delta = -item.Quantity
		}
		if current+delta < 0 {
			writeJSON(w, http.StatusConflict, map[string]any{"error": "สต็อกสินค้าไม่เพียงพอ", "productId": item.ProductID, "available": current})
			return
		}
		balance := current + delta
		unitCostSatang := product.costSatang
		resultingCostSatang := product.costSatang
		grossLineSatang := int64(delta) * unitCostSatang
		if grossLineSatang < 0 {
			grossLineSatang = -grossLineSatang
		}
		allocatedDiscountSatang := int64(0)
		netLineSatang := grossLineSatang
		if b.Mode == "in" {
			grossLineSatang = *item.TotalValueSatang
			unitCostSatang = unitCostFromLineTotalSatang(grossLineSatang, item.Quantity)
			allocatedDiscountSatang = allocatedDiscounts[index]
			netLineSatang = grossLineSatang - allocatedDiscountSatang
			resultingCostSatang = weightedAverageCostSatang(product.primaryStock+product.secondaryStock, product.costSatang, item.Quantity, netLineSatang)
		}
		totalBatchCostSatang += netLineSatang
		auditItems = append(auditItems, map[string]any{"productId": item.ProductID, "delta": delta, "beforeQuantity": current, "afterQuantity": balance, "beforeCostSatang": product.costSatang, "afterCostSatang": resultingCostSatang, "grossSatang": grossLineSatang, "discountSatang": allocatedDiscountSatang, "netSatang": netLineSatang})
		if b.Mode == "transfer" {
			if b.SourceStockLocation == "primary" {
				_, err = tx.ExecContext(r.Context(), `update pos_products set stock_quantity=$3,secondary_stock_quantity=secondary_stock_quantity+$4,updated_at=now() where id=$1 and admin_id=$2`, item.ProductID, user.ID, balance, item.Quantity)
			} else {
				_, err = tx.ExecContext(r.Context(), `update pos_products set secondary_stock_quantity=$3,stock_quantity=stock_quantity+$4,updated_at=now() where id=$1 and admin_id=$2`, item.ProductID, user.ID, balance, item.Quantity)
			}
		} else if b.StockLocation == "secondary" {
			_, err = tx.ExecContext(r.Context(), `update pos_products set secondary_stock_quantity=$3,cost_satang=$4,cost_thb=$5,updated_at=now() where id=$1 and admin_id=$2`, item.ProductID, user.ID, balance, resultingCostSatang, roundedBaht(resultingCostSatang))
		} else {
			_, err = tx.ExecContext(r.Context(), `update pos_products set stock_quantity=$3,cost_satang=$4,cost_thb=$5,updated_at=now() where id=$1 and admin_id=$2`, item.ProductID, user.ID, balance, resultingCostSatang, roundedBaht(resultingCostSatang))
		}
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": "บันทึกรายการสต็อกไม่สำเร็จ"})
			return
		}
		if delta != 0 || b.Mode == "adjust" {
			reason := "adjustment"
			if b.Mode == "in" {
				reason = "restock"
			}
			if b.Mode == "transfer" {
				reason = "transfer_out"
			}
			movementNote := b.Note
			if item.Note != "" {
				if movementNote != "" {
					movementNote += " • "
				}
				movementNote += item.Note
			}
			if _, err = tx.ExecContext(r.Context(), `insert into pos_stock_movements (admin_id,product_id,batch_id,delta,balance,reason,note,actor_id,actor_type,actor_name,unit_cost_thb,total_cost_thb,previous_cost_thb,resulting_cost_thb,unit_cost_satang,gross_total_satang,allocated_discount_satang,net_total_satang,previous_cost_satang,resulting_cost_satang,stock_location) values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21)`, user.ID, item.ProductID, batchID, delta, balance, reason, movementNote, posActorID(user), posActorType(user), posActorName(user), roundedBaht(unitCostSatang), roundedBaht(netLineSatang), roundedBaht(product.costSatang), roundedBaht(resultingCostSatang), unitCostSatang, grossLineSatang, allocatedDiscountSatang, netLineSatang, product.costSatang, resultingCostSatang, b.StockLocation); err != nil {
				writeJSON(w, 500, map[string]string{"error": "บันทึกประวัติสต็อกไม่สำเร็จ"})
				return
			}
			if b.Mode == "transfer" {
				destinationBalance := product.secondaryStock + item.Quantity
				if b.DestinationStockLocation == "primary" {
					destinationBalance = product.primaryStock + item.Quantity
				}
				if _, err = tx.ExecContext(r.Context(), `insert into pos_stock_movements (admin_id,product_id,batch_id,delta,balance,reason,note,actor_id,actor_type,actor_name,unit_cost_satang,gross_total_satang,net_total_satang,previous_cost_satang,resulting_cost_satang,stock_location) values ($1,$2,$3,$4,$5,'transfer_in',$6,$7,$8,$9,$10,$11,$11,$10,$10,$12)`, user.ID, item.ProductID, batchID, item.Quantity, destinationBalance, movementNote, posActorID(user), posActorType(user), posActorName(user), product.costSatang, netLineSatang, b.DestinationStockLocation); err != nil {
					writePOSInternalError(w, r, err)
					return
				}
			}
		}
	}
	if b.Mode != "in" {
		grossTotalSatang, discountSatang = totalBatchCostSatang, 0
	}
	if _, err = tx.ExecContext(r.Context(), `update pos_stock_batches set gross_total_satang=$2,discount_satang=$3,net_total_satang=$4,total_cost_satang=$4,total_cost_thb=$5 where id=$1`, batchID, grossTotalSatang, discountSatang, totalBatchCostSatang, roundedBaht(totalBatchCostSatang)); err != nil {
		writeJSON(w, 500, map[string]string{"error": "สรุปต้นทุนเอกสารไม่สำเร็จ"})
		return
	}
	if err = a.insertActivityLogTx(r.Context(), tx, posActorType(user), posActorID(user), "adjust_pos_stock_batch", "pos_stock_batch", batchID, map[string]any{"adminId": user.ID, "mode": b.Mode, "name": b.Name, "externalReferenceNo": b.ExternalReferenceNo, "supplierId": b.SupplierID, "items": auditItems, "grossTotalSatang": grossTotalSatang, "discountSatang": discountSatang, "netTotalSatang": totalBatchCostSatang}); err != nil {
		writeJSON(w, 500, map[string]string{"error": "บันทึก audit สต็อกไม่สำเร็จ"})
		return
	}
	if err = tx.Commit(); err != nil {
		writeJSON(w, 500, map[string]string{"error": "บันทึกรายการสต็อกไม่สำเร็จ"})
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": batchID, "grossTotalSatang": grossTotalSatang, "discountSatang": discountSatang, "netTotalSatang": totalBatchCostSatang})
}

func reversedAverageCostSatang(currentQuantity int, currentCostSatang int64, quantityDelta int, valueDeltaSatang int64, zeroQuantityCostSatang int64) (int64, bool) {
	resultingQuantity := currentQuantity + quantityDelta
	if currentQuantity < 0 || resultingQuantity < 0 || currentCostSatang < 0 {
		return 0, false
	}
	if currentQuantity > 0 && currentCostSatang > math.MaxInt64/int64(currentQuantity) {
		return 0, false
	}
	resultingValue := int64(currentQuantity)*currentCostSatang + valueDeltaSatang
	if resultingValue < 0 {
		return 0, false
	}
	if resultingQuantity == 0 {
		if zeroQuantityCostSatang < 0 {
			return 0, false
		}
		return zeroQuantityCostSatang, true
	}
	return (resultingValue + int64(resultingQuantity)/2) / int64(resultingQuantity), true
}

func (a *app) cancelPOSStockBatch(w http.ResponseWriter, r *http.Request, user adminUser, rawID string) {
	id := strings.TrimSpace(rawID)
	var body struct {
		Reason string `json:"reason"`
	}
	if id == "" || json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&body) != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "ข้อมูลการยกเลิกไม่ถูกต้อง", "code": "INVALID_STOCK_BATCH_CANCELLATION"})
		return
	}
	body.Reason = strings.TrimSpace(body.Reason)
	if body.Reason == "" || utf8.RuneCountInString(body.Reason) > 300 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "กรุณาระบุเหตุผลยกเลิกไม่เกิน 300 ตัวอักษร", "code": "INVALID_STOCK_BATCH_CANCELLATION_REASON"})
		return
	}
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(r.Context(), `select pg_advisory_xact_lock(hashtext($1))`, "pos-stock-batch-cancel:"+user.ID+":"+id); err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	var mode, status, stockLocation, batchName string
	err = tx.QueryRowContext(r.Context(), `select mode,status,stock_location,name from pos_stock_batches where id=$1 and admin_id=$2 for update`, id, user.ID).Scan(&mode, &status, &stockLocation, &batchName)
	if errors.Is(err, sql.ErrNoRows) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "ไม่พบเอกสารสต็อก", "code": "STOCK_BATCH_NOT_FOUND"})
		return
	}
	if err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	if status == "cancelled" {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "เอกสารนี้ถูกยกเลิกไปแล้ว", "code": "STOCK_BATCH_ALREADY_CANCELLED"})
		return
	}
	if mode != "in" && mode != "out" {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "ยกเลิกได้เฉพาะเอกสาร Stock In และ Stock Out", "code": "STOCK_BATCH_TYPE_NOT_CANCELLABLE"})
		return
	}
	type originalMovement struct {
		id, netTotalSatang, grossTotalSatang, allocatedDiscountSatang, unitCostSatang, previousCostSatang int64
		productID, productName, location                                                                  string
		delta                                                                                             int
	}
	movements := []originalMovement{}
	rows, queryErr := tx.QueryContext(r.Context(), `select m.id,m.product_id,p.name,m.delta,m.stock_location,m.unit_cost_satang,m.gross_total_satang,m.allocated_discount_satang,m.net_total_satang,m.previous_cost_satang from pos_stock_movements m join pos_products p on p.id=m.product_id and p.admin_id=m.admin_id where m.batch_id=$1 and m.admin_id=$2 and m.reversal_of_movement_id is null order by m.product_id,m.id`, id, user.ID)
	if queryErr != nil {
		writePOSInternalError(w, r, queryErr)
		return
	}
	for rows.Next() {
		var movement originalMovement
		if queryErr = rows.Scan(&movement.id, &movement.productID, &movement.productName, &movement.delta, &movement.location, &movement.unitCostSatang, &movement.grossTotalSatang, &movement.allocatedDiscountSatang, &movement.netTotalSatang, &movement.previousCostSatang); queryErr != nil {
			rows.Close()
			writePOSInternalError(w, r, queryErr)
			return
		}
		movements = append(movements, movement)
	}
	queryErr = rows.Err()
	rows.Close()
	if queryErr != nil {
		writePOSInternalError(w, r, queryErr)
		return
	}
	if len(movements) == 0 {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "เอกสารไม่มีรายการต้นฉบับสำหรับย้อนกลับ", "code": "STOCK_BATCH_CANCEL_INVALID_VALUE"})
		return
	}
	auditItems := make([]map[string]any, 0, len(movements))
	for _, movement := range movements {
		var primaryStock, secondaryStock int
		var currentCostSatang int64
		if err = tx.QueryRowContext(r.Context(), `select stock_quantity,secondary_stock_quantity,cost_satang from pos_products where id=$1 and admin_id=$2 for update`, movement.productID, user.ID).Scan(&primaryStock, &secondaryStock, &currentCostSatang); err != nil {
			writePOSInternalError(w, r, err)
			return
		}
		quantity := movement.delta
		if quantity < 0 {
			quantity = -quantity
		}
		locationStock := primaryStock
		if movement.location == "secondary" {
			locationStock = secondaryStock
		}
		reversalDelta := quantity
		valueDeltaSatang := movement.netTotalSatang
		reason := "stock_out_cancel"
		if mode == "in" {
			reversalDelta = -quantity
			valueDeltaSatang = -movement.netTotalSatang
			reason = "restock_cancel"
			if locationStock < quantity {
				writeJSON(w, http.StatusConflict, map[string]any{"error": "สต็อกสินค้าไม่เพียงพอสำหรับยกเลิก Stock In", "code": "STOCK_BATCH_CANCEL_INSUFFICIENT_STOCK", "productId": movement.productID, "productName": movement.productName, "required": quantity, "available": locationStock, "stockLocation": movement.location})
				return
			}
		}
		newLocationStock := locationStock + reversalDelta
		newCostSatang, valid := reversedAverageCostSatang(primaryStock+secondaryStock, currentCostSatang, reversalDelta, valueDeltaSatang, movement.previousCostSatang)
		if mode == "in" {
			var hasLaterValuationInput bool
			if err = tx.QueryRowContext(r.Context(), `select exists(select 1 from pos_stock_movements where admin_id=$1 and product_id=$2 and id>$3 and reason in ('restock','restock_cancel','stock_out_cancel'))`, user.ID, movement.productID, movement.id).Scan(&hasLaterValuationInput); err != nil {
				writePOSInternalError(w, r, err)
				return
			}
			if !hasLaterValuationInput {
				newCostSatang, valid = movement.previousCostSatang, movement.previousCostSatang >= 0
			}
		}
		if !valid {
			writeJSON(w, http.StatusConflict, map[string]any{"error": "มูลค่าสินค้าคงเหลือไม่เพียงพอสำหรับย้อนเอกสาร", "code": "STOCK_BATCH_CANCEL_INVALID_VALUE", "productId": movement.productID, "productName": movement.productName})
			return
		}
		if movement.location == "secondary" {
			_, err = tx.ExecContext(r.Context(), `update pos_products set secondary_stock_quantity=$3,cost_satang=$4,cost_thb=$5,updated_at=now() where id=$1 and admin_id=$2`, movement.productID, user.ID, newLocationStock, newCostSatang, roundedBaht(newCostSatang))
		} else {
			_, err = tx.ExecContext(r.Context(), `update pos_products set stock_quantity=$3,cost_satang=$4,cost_thb=$5,updated_at=now() where id=$1 and admin_id=$2`, movement.productID, user.ID, newLocationStock, newCostSatang, roundedBaht(newCostSatang))
		}
		if err != nil {
			writePOSInternalError(w, r, err)
			return
		}
		note := "ยกเลิกเอกสาร " + batchName + " • " + body.Reason
		if _, err = tx.ExecContext(r.Context(), `insert into pos_stock_movements (admin_id,product_id,batch_id,delta,balance,reason,note,actor_id,actor_type,actor_name,unit_cost_thb,total_cost_thb,previous_cost_thb,resulting_cost_thb,unit_cost_satang,gross_total_satang,allocated_discount_satang,net_total_satang,previous_cost_satang,resulting_cost_satang,stock_location,reversal_of_movement_id) values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22)`, user.ID, movement.productID, id, reversalDelta, newLocationStock, reason, note, posActorID(user), posActorType(user), posActorName(user), roundedBaht(movement.unitCostSatang), roundedBaht(movement.netTotalSatang), roundedBaht(currentCostSatang), roundedBaht(newCostSatang), movement.unitCostSatang, movement.grossTotalSatang, movement.allocatedDiscountSatang, movement.netTotalSatang, currentCostSatang, newCostSatang, movement.location, movement.id); err != nil {
			writePOSInternalError(w, r, err)
			return
		}
		auditItems = append(auditItems, map[string]any{"productId": movement.productID, "delta": reversalDelta, "beforeQuantity": locationStock, "afterQuantity": newLocationStock, "beforeCostSatang": currentCostSatang, "afterCostSatang": newCostSatang, "reversalOfMovementId": movement.id})
	}
	if _, err = tx.ExecContext(r.Context(), `update pos_stock_batches set status='cancelled',cancelled_at=now(),cancelled_by_id=$2,cancelled_by_type=$3,cancelled_by_name=$4,cancel_reason=$5 where id=$1 and admin_id=$6 and status='active'`, id, posActorID(user), posActorType(user), posActorName(user), body.Reason, user.ID); err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	if err = a.insertActivityLogTx(r.Context(), tx, posActorType(user), posActorID(user), "cancel_pos_stock_batch", "pos_stock_batch", id, map[string]any{"adminId": user.ID, "mode": mode, "reason": body.Reason, "items": auditItems}); err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	if err = tx.Commit(); err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "status": "cancelled", "cancelReason": body.Reason})
}

func ensureBillingAccountTx(ctx context.Context, tx *sql.Tx, adminID, kind, sourceID, name, phone string) (string, error) {
	if kind == "member" {
		var id, memberName, memberPhone string
		err := tx.QueryRowContext(ctx, `select coalesce((select id from billing_accounts where admin_id=$1 and member_id=m.id),''),m.name,m.phone from members m where m.id=$2 and m.admin_id=$1 and m.deleted_at is null`, adminID, sourceID).Scan(&id, &memberName, &memberPhone)
		if err != nil {
			return "", err
		}
		if id != "" {
			return id, nil
		}
		id = "account-" + randHex(8)
		_, err = tx.ExecContext(ctx, `insert into billing_accounts (id,admin_id,kind,member_id,display_name,phone) values ($1,$2,'member',$3,$4,$5) on conflict (admin_id,member_id) where member_id is not null do update set display_name=excluded.display_name,phone=excluded.phone,updated_at=now()`, id, adminID, sourceID, memberName, memberPhone)
		if err != nil {
			return "", err
		}
		_ = tx.QueryRowContext(ctx, `select id from billing_accounts where admin_id=$1 and member_id=$2`, adminID, sourceID).Scan(&id)
		_, _ = tx.ExecContext(ctx, `update players p set billing_account_id=$3 from sessions s where p.session_id=s.id and s.admin_id=$1 and p.member_id=$2`, adminID, sourceID, id)
		return id, nil
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return "", errors.New("guest name is required")
	}
	id := "account-" + randHex(8)
	_, err := tx.ExecContext(ctx, `insert into billing_accounts (id,admin_id,kind,display_name,phone) values ($1,$2,'guest',$3,$4)`, id, adminID, name, strings.TrimSpace(phone))
	return id, err
}

func (a *app) createPOSGuest(w http.ResponseWriter, r *http.Request, user adminUser) {
	var b struct{ Name, Phone string }
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&b) != nil || strings.TrimSpace(b.Name) == "" || len(b.Name) > 160 {
		writeJSON(w, 400, map[string]string{"error": "กรุณาระบุชื่อขาจร"})
		return
	}
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	defer tx.Rollback()
	id, err := ensureBillingAccountTx(r.Context(), tx, user.ID, "guest", "", b.Name, b.Phone)
	if err != nil || tx.Commit() != nil {
		writeJSON(w, 500, map[string]string{"error": "สร้างขาจรไม่สำเร็จ"})
		return
	}
	writeJSON(w, 201, map[string]any{"id": id, "kind": "guest", "name": strings.TrimSpace(b.Name), "phone": strings.TrimSpace(b.Phone), "billingAccountId": id})
}

type posSaleRequest struct {
	RequestID            string   `json:"requestId"`
	BuyerType            string   `json:"buyerType"`
	BuyerID              string   `json:"buyerId"`
	BuyerName            string   `json:"buyerName"`
	BuyerIDs             []string `json:"buyerIds"`
	SplitMode            string   `json:"splitMode"`
	Phone                string   `json:"phone"`
	Action               string   `json:"action"`
	Method               string   `json:"method"`
	Note                 string   `json:"note"`
	ExpectedTotalTHB     int      `json:"expectedTotalThb"`
	ExpectedTotalSatang  int64    `json:"expectedTotalSatang"`
	DiscountType         string   `json:"discountType"`
	DiscountAmountSatang int64    `json:"discountAmountSatang"`
	DiscountRateBPS      int      `json:"discountRateBps"`
	CashReceivedSatang   int64    `json:"cashReceivedSatang"`
	ReferenceNumber      string   `json:"referenceNumber"`
	ReplaceSaleIDs       []string `json:"replaceSaleIds"`
	Items                []struct {
		ProductID string `json:"productId"`
		Quantity  int    `json:"quantity"`
		Note      string `json:"note"`
	} `json:"items"`
}

func validPaymentMethod(value string) bool { return value == "cash" || value == "promptpay" }

func roundDivHalfUp(value, divisor int64) int64 {
	if divisor <= 0 || value <= 0 {
		return 0
	}
	return (value + divisor/2) / divisor
}

func equalSplitShares(total int64, count int) []int64 {
	if total < 0 || count < 1 {
		return []int64{}
	}
	shares := make([]int64, count)
	base, remainder := total/int64(count), total%int64(count)
	for index := range shares {
		shares[index] = base
		if int64(index) < remainder {
			shares[index]++
		}
	}
	return shares
}

// saleTotalsAfterFinalDiscount keeps the accounting identity intact for both
// VAT-inclusive and VAT-exclusive stores when a cashier discounts the final bill.
func saleTotalsAfterFinalDiscount(subtotalSatang, currentTotalSatang, requestedFinalDiscount int64, vatRateBPS int, pricesIncludeTax bool) (discountSatang, netBeforeVATSatang, vatSatang, totalSatang int64) {
	if requestedFinalDiscount < 0 {
		requestedFinalDiscount = 0
	}
	if requestedFinalDiscount > currentTotalSatang {
		requestedFinalDiscount = currentTotalSatang
	}
	totalSatang = currentTotalSatang - requestedFinalDiscount
	if vatRateBPS <= 0 {
		netBeforeVATSatang = totalSatang
	} else if pricesIncludeTax {
		netBeforeVATSatang = totalSatang
		vatSatang = roundDivHalfUp(netBeforeVATSatang*int64(vatRateBPS), int64(10000+vatRateBPS))
	} else {
		netBeforeVATSatang = roundDivHalfUp(totalSatang*10000, int64(10000+vatRateBPS))
		if netBeforeVATSatang > totalSatang {
			netBeforeVATSatang = totalSatang
		}
		vatSatang = totalSatang - netBeforeVATSatang
	}
	discountSatang = subtotalSatang - netBeforeVATSatang
	if discountSatang < 0 {
		discountSatang = 0
	}
	return
}

func (a *app) createPOSSale(w http.ResponseWriter, r *http.Request, user adminUser) {
	var b posSaleRequest
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 128<<10)).Decode(&b) != nil || len(b.Items) == 0 || len(b.Items) > 100 || len(b.Note) > 500 {
		writeJSON(w, 400, map[string]string{"error": "invalid sale"})
		return
	}
	b.RequestID, b.BuyerType, b.BuyerID, b.BuyerName, b.Action, b.Method, b.SplitMode = strings.TrimSpace(b.RequestID), strings.TrimSpace(b.BuyerType), strings.TrimSpace(b.BuyerID), strings.TrimSpace(b.BuyerName), strings.TrimSpace(b.Action), strings.TrimSpace(b.Method), strings.TrimSpace(b.SplitMode)
	if b.Action == "open" {
		b.Action = "hold"
	}
	if b.Action != "hold" && b.Action != "pay" {
		writeJSON(w, 400, map[string]string{"error": "invalid sale action"})
		return
	}
	isSplit := b.Action == "hold" && b.SplitMode == "equal"
	if b.SplitMode != "" && b.SplitMode != "none" && b.SplitMode != "equal" {
		writeJSON(w, 400, map[string]string{"error": "รูปแบบการหารบิลไม่ถูกต้อง"})
		return
	}
	if isSplit && (b.BuyerType != "member" || len(b.BuyerIDs) < 2 || len(b.BuyerIDs) > 50) {
		writeJSON(w, 400, map[string]string{"error": "บิลหารต้องเลือกสมาชิกอย่างน้อย 2 คน"})
		return
	}
	isReplacingHeldSale := len(b.ReplaceSaleIDs) == 1
	if isReplacingHeldSale {
		isSplit = false
	}
	if b.Action == "hold" && !isSplit && !isReplacingHeldSale && (b.BuyerType != "member" || b.BuyerID == "") {
		writeJSON(w, 400, map[string]string{"error": "บิลพักยอดต้องเลือกสมาชิกในระบบ"})
		return
	}
	if b.Action == "pay" && !validPaymentMethod(b.Method) {
		writeJSON(w, 400, map[string]string{"error": "invalid payment method"})
		return
	}
	if b.DiscountType == "" {
		b.DiscountType = "amount"
	}
	if (b.DiscountType != "amount" && b.DiscountType != "percent") || b.DiscountAmountSatang < 0 || b.DiscountRateBPS < 0 || b.DiscountRateBPS > 10000 || len(b.RequestID) > 120 || len(b.ReferenceNumber) > 160 {
		writeJSON(w, 400, map[string]string{"error": "ข้อมูลส่วนลดหรือการชำระเงินไม่ถูกต้อง"})
		return
	}
	if (b.DiscountAmountSatang > 0 || b.DiscountRateBPS > 0) && !requirePOSPermission(w, user, "discounts") {
		return
	}
	settings, err := a.posCheckoutSettings(r.Context(), user.ID)
	if err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	var effective promptPaySettings
	if b.Action == "pay" {
		effective, _ = a.effectivePOSPromptPay(r.Context(), user.ID, settings)
	}
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	defer tx.Rollback()
	saleStockLocation := settings.SaleStockLocation
	if !settings.SecondaryStockEnabled || !validStockLocation(saleStockLocation) {
		saleStockLocation = "primary"
	}
	if b.RequestID != "" {
		if _, err = tx.ExecContext(r.Context(), `select pg_advisory_xact_lock(hashtextextended($1,0))`, user.ID+":sale:"+b.RequestID); err != nil {
			writePOSInternalError(w, r, err)
			return
		}
		var existingID, existingStatus string
		var existingTotal int64
		if tx.QueryRowContext(r.Context(), `select id,status,total_satang from pos_sales where admin_id=$1 and request_id=$2`, user.ID, b.RequestID).Scan(&existingID, &existingStatus, &existingTotal) == nil {
			response := map[string]any{"saleId": existingID, "status": existingStatus, "totalSatang": existingTotal, "duplicate": true}
			if existingStatus == "paid" || existingStatus == "open" {
				if err = posCheckoutDetails(r.Context(), tx, user.ID, existingID, response); err != nil {
					writePOSInternalError(w, r, err)
					return
				}
			}
			writeJSON(w, 200, response)
			return
		}
	}
	// Editing a parked sale must keep its stock reserved.  The old implementation
	// voided the sale first (returning stock) and then attempted to sell synthetic
	// billing item IDs.  Lock the original sale and treat its quantities as stock
	// already reserved by this transaction instead.
	oldReserved := map[string]int{}
	oldPrices := map[string]posSaleItemRecord{}
	oldProductPrices := map[string]posSaleItemRecord{}
	var originalSplitAccounts []string
	replaceSaleID := ""
	replaceAccountID, replaceBuyerName, replaceStockLocation := "", "", ""
	if len(b.ReplaceSaleIDs) > 1 {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "แก้ไขพร้อมกันได้ครั้งละ 1 บิล"})
		return
	}
	if len(b.ReplaceSaleIDs) == 1 {
		replaceSaleID = strings.TrimSpace(b.ReplaceSaleIDs[0])
		var replaceStatus, replaceSplitMode string
		var originalVATRateBPS int
		err = tx.QueryRowContext(r.Context(), `select status,coalesce(billing_account_id,''),buyer_name,stock_location,split_mode,vat_rate_bps,prices_include_tax from pos_sales where id=$1 and admin_id=$2 for update`, replaceSaleID, user.ID).Scan(&replaceStatus, &replaceAccountID, &replaceBuyerName, &replaceStockLocation, &replaceSplitMode, &originalVATRateBPS, &settings.PricesIncludeTax)
		if err != nil || replaceStatus != "open" {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "บิลที่ดึงกลับถูกแก้ไขหรือชำระไปแล้ว กรุณารีเฟรช"})
			return
		}
		if replaceSplitMode == "equal" {
			if b.Action != "hold" {
				writeJSON(w, 409, map[string]string{"error": "กรุณาบันทึกพักบิลหารก่อนชำระแต่ละส่วน"})
				return
			}
			splitRows, splitErr := tx.QueryContext(r.Context(), `select billing_account_id,status from pos_sale_splits where sale_id=$1 order by position for update`, replaceSaleID)
			if splitErr != nil {
				writePOSInternalError(w, r, splitErr)
				return
			}
			blocked := false
			for splitRows.Next() {
				var id, status string
				if splitErr = splitRows.Scan(&id, &status); splitErr != nil {
					break
				}
				originalSplitAccounts = append(originalSplitAccounts, id)
				blocked = blocked || status != "open"
			}
			if splitErr == nil {
				splitErr = splitRows.Err()
			}
			splitRows.Close()
			if splitErr != nil {
				writePOSInternalError(w, r, splitErr)
				return
			}
			if blocked || len(originalSplitAccounts) < 2 {
				writeJSON(w, 409, map[string]string{"error": "บิลหารมีการชำระหรือถูกแก้ไขแล้ว"})
				return
			}
			isSplit = true
		}
		settings.TaxRatePercent = originalVATRateBPS / 100
		rows, rowErr := tx.QueryContext(r.Context(), `select product_id,quantity,product_name,sku,unit_price_thb,unit_price_satang,unit_cost_satang,note,stock_tracked from pos_sale_items where sale_id=$1 and product_id is not null order by id for update`, replaceSaleID)
		if rowErr != nil {
			writePOSInternalError(w, r, rowErr)
			return
		}
		for rows.Next() {
			var item posSaleItemRecord
			if rowErr = rows.Scan(&item.ProductID, &item.Quantity, &item.ProductName, &item.SKU, &item.UnitPrice, &item.UnitPriceSatang, &item.UnitCostSatang, &item.Note, &item.StockTracked); rowErr != nil {
				break
			}
			if item.StockTracked {
				oldReserved[item.ProductID] += item.Quantity
			}
			oldPrices[item.ProductID+"\x00"+item.Note] = item
			if _, exists := oldProductPrices[item.ProductID]; !exists {
				oldProductPrices[item.ProductID] = item
			}
		}
		rows.Close()
		if rowErr != nil {
			writePOSInternalError(w, r, rowErr)
			return
		}
	}
	accountID, buyerName := "", b.BuyerName
	splitAccountIDs := []string{}
	splitNames := []string{}
	if len(originalSplitAccounts) > 0 {
		splitAccountIDs = originalSplitAccounts
		b.SplitMode = "equal"
	} else if isSplit {
		seen := map[string]bool{}
		for _, rawID := range b.BuyerIDs {
			memberID := strings.TrimSpace(rawID)
			if memberID == "" || seen[memberID] {
				err = errors.New("duplicate split member")
				break
			}
			seen[memberID] = true
			var splitAccountID string
			splitAccountID, err = ensureBillingAccountTx(r.Context(), tx, user.ID, "member", memberID, "", "")
			if err != nil {
				break
			}
			var splitName string
			_ = tx.QueryRowContext(r.Context(), `select display_name from billing_accounts where id=$1`, splitAccountID).Scan(&splitName)
			splitAccountIDs = append(splitAccountIDs, splitAccountID)
			splitNames = append(splitNames, splitName)
		}
		buyerName = "หารร่วม · " + strings.Join(splitNames, ", ")
	} else if b.BuyerType == "member" {
		accountID, err = ensureBillingAccountTx(r.Context(), tx, user.ID, "member", b.BuyerID, "", "")
	} else if b.BuyerType != "anonymous" {
		err = errors.New("invalid buyer")
	}
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": "ไม่พบผู้ซื้อหรือข้อมูลผู้ซื้อไม่ถูกต้อง"})
		return
	}
	if accountID != "" && buyerName == "" {
		_ = tx.QueryRowContext(r.Context(), `select display_name from billing_accounts where id=$1`, accountID).Scan(&buyerName)
	}
	if replaceSaleID != "" {
		accountID, buyerName = replaceAccountID, replaceBuyerName
		saleStockLocation = replaceStockLocation
	}
	saleID := "sale-" + randHex(8)
	type lockedProduct struct{ record posProductRecord }
	requestedTotals := map[string]int{}
	for _, item := range b.Items {
		if item.Quantity <= 0 || item.Quantity > 1000 || len(item.Note) > 500 {
			writeJSON(w, 400, map[string]string{"error": "จำนวนสินค้าหรือหมายเหตุไม่ถูกต้อง"})
			return
		}
		requestedTotals[item.ProductID] += item.Quantity
	}
	productIDs := make([]string, 0, len(requestedTotals))
	for id := range requestedTotals {
		productIDs = append(productIDs, id)
	}
	sort.Strings(productIDs)
	locked := map[string]lockedProduct{}
	for _, productID := range productIDs {
		var p posProductRecord
		err = tx.QueryRowContext(r.Context(), `select id,sku,name,price_thb,price_satang,cost_thb,cost_satang,stock_quantity,secondary_stock_quantity,track_stock from pos_products where id=$1 and admin_id=$2 and active and deleted_at is null for update`, productID, user.ID).Scan(&p.ID, &p.SKU, &p.Name, &p.PriceTHB, &p.PriceSatang, &p.CostTHB, &p.CostSatang, &p.StockQuantity, &p.SecondaryStockQuantity, &p.TrackStock)
		available := productStockAt(p, saleStockLocation) + oldReserved[productID]
		if err != nil || (p.TrackStock && available < requestedTotals[productID]) {
			writeJSON(w, http.StatusConflict, map[string]any{"error": "สต็อกสินค้าไม่เพียงพอ", "productId": productID, "available": available, "stockLocation": saleStockLocation})
			return
		}
		locked[productID] = lockedProduct{record: p}
	}
	var subtotalSatang int64
	var costSatang int64
	items := make([]posSaleItemRecord, 0, len(b.Items))
	for _, requested := range b.Items {
		p := locked[requested.ProductID].record
		old, exists := oldPrices[requested.ProductID+"\x00"+strings.TrimSpace(requested.Note)]
		if !exists {
			old, exists = oldProductPrices[requested.ProductID]
		}
		if exists {
			p.Name, p.SKU, p.PriceTHB, p.PriceSatang, p.CostSatang = old.ProductName, old.SKU, old.UnitPrice, old.UnitPriceSatang, old.UnitCostSatang
		}
		lineTotalSatang := p.PriceSatang * int64(requested.Quantity)
		line := posSaleItemRecord{ProductID: p.ID, ProductName: p.Name, SKU: p.SKU, Quantity: requested.Quantity, UnitPrice: p.PriceTHB, UnitPriceSatang: p.PriceSatang, UnitCostSatang: p.CostSatang, LineTotal: roundedBaht(lineTotalSatang), LineTotalSatang: lineTotalSatang, Note: strings.TrimSpace(requested.Note), StockTracked: p.TrackStock}
		subtotalSatang += lineTotalSatang
		costSatang += p.CostSatang * int64(requested.Quantity)
		items = append(items, line)
	}
	discountSatang := b.DiscountAmountSatang
	if b.DiscountType == "percent" {
		discountSatang = roundDivHalfUp(subtotalSatang*int64(b.DiscountRateBPS), 10000)
	}
	if discountSatang > subtotalSatang {
		discountSatang = subtotalSatang
	}
	netBeforeVATSatang := subtotalSatang - discountSatang
	vatRateBPS, vatSatang, totalSatang := settings.TaxRatePercent*100, int64(0), netBeforeVATSatang
	if settings.TaxRatePercent > 0 {
		if settings.PricesIncludeTax {
			vatSatang = roundDivHalfUp(netBeforeVATSatang*int64(vatRateBPS), int64(10000+vatRateBPS))
		} else {
			vatSatang = roundDivHalfUp(netBeforeVATSatang*int64(vatRateBPS), 10000)
			totalSatang += vatSatang
		}
	}
	if b.ExpectedTotalSatang == 0 && b.ExpectedTotalTHB > 0 {
		b.ExpectedTotalSatang = int64(b.ExpectedTotalTHB) * 100
	}
	if b.ExpectedTotalSatang > 0 && b.ExpectedTotalSatang != totalSatang {
		writeJSON(w, http.StatusConflict, map[string]any{"error": "ยอดชำระเปลี่ยนแปลง กรุณาตรวจสอบยอดล่าสุด", "totalSatang": totalSatang})
		return
	}
	if b.Action == "pay" && b.Method == "cash" && b.CashReceivedSatang < totalSatang {
		writeJSON(w, 400, map[string]any{"error": "ยอดเงินสดไม่เพียงพอ", "totalSatang": totalSatang})
		return
	}
	status := "open"
	paymentID := ""
	if b.Action == "pay" {
		status, paymentID = "paid", "payment-"+randHex(8)
		changeSatang := int64(0)
		if b.Method == "cash" {
			changeSatang = b.CashReceivedSatang - totalSatang
		}
		_, err = tx.ExecContext(r.Context(), `insert into billing_payments (id,admin_id,billing_account_id,amount_thb,amount_satang,method,received_by,received_by_type,received_by_name,cash_received_satang,change_satang,reference_number,receiver_name,origin_system) values ($1,$2,nullif($3,''),$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,'pos')`, paymentID, user.ID, accountID, roundedBaht(totalSatang), totalSatang, b.Method, posActorID(user), posActorType(user), posActorName(user), b.CashReceivedSatang, changeSatang, strings.TrimSpace(b.ReferenceNumber), effective.ReceiverName)
	}
	if err == nil {
		splitMode, splitCount := "none", 1
		if isSplit {
			splitMode, splitCount = "equal", len(splitAccountIDs)
		}
		_, err = tx.ExecContext(r.Context(), `insert into pos_sales (id,admin_id,billing_account_id,buyer_name,status,total_thb,cost_thb,cost_satang,payment_id,note,created_by,created_by_type,created_by_name,request_id,subtotal_satang,discount_type,discount_rate_bps,discount_satang,net_before_vat_satang,vat_rate_bps,vat_satang,prices_include_tax,total_satang,stock_location,split_mode,split_count) values ($1,$2,nullif($3,''),$4,$5,$6,$7,$8,nullif($9,''),$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,$25,$26)`, saleID, user.ID, accountID, buyerName, status, roundedBaht(totalSatang), roundedBaht(costSatang), costSatang, paymentID, strings.TrimSpace(b.Note), posActorID(user), posActorType(user), posActorName(user), b.RequestID, subtotalSatang, b.DiscountType, b.DiscountRateBPS, discountSatang, netBeforeVATSatang, vatRateBPS, vatSatang, settings.PricesIncludeTax, totalSatang, saleStockLocation, splitMode, splitCount)
	}
	if err == nil && paymentID != "" {
		shuttleProducts, _ := a.memberSalesShuttleProducts(r.Context(), user.ID)
		snapshot, _ := json.Marshal(map[string]any{"saleId": saleID, "buyerName": buyerName, "subtotalSatang": subtotalSatang, "discountSatang": discountSatang, "vatSatang": vatSatang, "totalSatang": totalSatang, "pricesIncludeTax": settings.PricesIncludeTax, "items": items, "shuttleProductIds": shuttleProducts})
		_, err = tx.ExecContext(r.Context(), `insert into billing_payment_allocations (payment_id,source_type,source_id,amount_thb,amount_satang,label,snapshot) values ($1,'pos',$2,$3,$4,$5,$6)`, paymentID, saleID, roundedBaht(totalSatang), totalSatang, "สินค้า · "+saleID, snapshot)
	}
	if err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	newReserved := map[string]int{}
	for _, item := range items {
		newReserved[item.ProductID] += item.Quantity
	}
	if replaceSaleID != "" {
		_, err = tx.ExecContext(r.Context(), `update pos_sales set status='void',note=case when note='' then 'แก้ไขบิลและสร้างรายการใหม่' else note end,voided_at=now(),updated_at=now() where id=$1 and admin_id=$2 and status='open'`, replaceSaleID, user.ID)
		if err != nil {
			writePOSInternalError(w, r, err)
			return
		}
		if len(originalSplitAccounts) > 0 {
			if _, err = tx.ExecContext(r.Context(), `update pos_sale_splits set status='void',updated_at=now() where sale_id=$1 and status='open'`, replaceSaleID); err != nil {
				writePOSInternalError(w, r, err)
				return
			}
		}
	}
	adjustedProducts := map[string]bool{}
	for _, item := range items {
		_, err = tx.ExecContext(r.Context(), `insert into pos_sale_items (sale_id,product_id,product_name,sku,quantity,unit_price_thb,unit_cost_thb,unit_cost_satang,line_total_thb,unit_price_satang,line_total_satang,note,stock_tracked) values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`, saleID, item.ProductID, item.ProductName, item.SKU, item.Quantity, item.UnitPrice, roundedBaht(item.UnitCostSatang), item.UnitCostSatang, item.LineTotal, item.UnitPriceSatang, item.LineTotalSatang, item.Note, item.StockTracked)
		if err != nil {
			writePOSInternalError(w, r, err)
			return
		}
		if !item.StockTracked || adjustedProducts[item.ProductID] {
			continue
		}
		adjustedProducts[item.ProductID] = true
		delta := oldReserved[item.ProductID] - newReserved[item.ProductID]
		delete(oldReserved, item.ProductID)
		if delta == 0 {
			continue
		}
		var balance int
		if saleStockLocation == "secondary" {
			err = tx.QueryRowContext(r.Context(), `update pos_products set secondary_stock_quantity=secondary_stock_quantity+$3,updated_at=now() where id=$1 and admin_id=$2 and secondary_stock_quantity+$3>=0 returning secondary_stock_quantity`, item.ProductID, user.ID, delta).Scan(&balance)
		} else {
			err = tx.QueryRowContext(r.Context(), `update pos_products set stock_quantity=stock_quantity+$3,updated_at=now() where id=$1 and admin_id=$2 and stock_quantity+$3>=0 returning stock_quantity`, item.ProductID, user.ID, delta).Scan(&balance)
		}
		if err == nil {
			absoluteDelta := delta
			if absoluteDelta < 0 {
				absoluteDelta = -absoluteDelta
			}
			lineCostSatang := item.UnitCostSatang * int64(absoluteDelta)
			reason, note := "sale", "ขายสินค้าเพิ่มจากการแก้ไขบิล"
			if delta > 0 {
				reason, note = "void", "คืนจากการลดจำนวนสินค้าในบิลที่แก้ไข"
			}
			_, err = tx.ExecContext(r.Context(), `insert into pos_stock_movements (admin_id,product_id,sale_id,delta,balance,reason,note,actor_id,actor_type,actor_name,unit_cost_thb,total_cost_thb,previous_cost_thb,resulting_cost_thb,unit_cost_satang,gross_total_satang,net_total_satang,previous_cost_satang,resulting_cost_satang,stock_location) values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$11,$11,$13,$14,$14,$13,$13,$15)`, user.ID, item.ProductID, saleID, delta, balance, reason, note, posActorID(user), posActorType(user), posActorName(user), roundedBaht(item.UnitCostSatang), roundedBaht(lineCostSatang), item.UnitCostSatang, lineCostSatang, saleStockLocation)
		}
		if err != nil {
			writePOSInternalError(w, r, err)
			return
		}
	}
	// Products removed from the edited cart are returned only when the revised
	// bill is saved, never at the moment the cashier opens it for editing.
	for productID, quantity := range oldReserved {
		if quantity <= 0 {
			continue
		}
		var balance int
		if saleStockLocation == "secondary" {
			err = tx.QueryRowContext(r.Context(), `update pos_products set secondary_stock_quantity=secondary_stock_quantity+$3,updated_at=now() where id=$1 and admin_id=$2 returning secondary_stock_quantity`, productID, user.ID, quantity).Scan(&balance)
		} else {
			err = tx.QueryRowContext(r.Context(), `update pos_products set stock_quantity=stock_quantity+$3,updated_at=now() where id=$1 and admin_id=$2 returning stock_quantity`, productID, user.ID, quantity).Scan(&balance)
		}
		if err == nil {
			_, err = tx.ExecContext(r.Context(), `insert into pos_stock_movements (admin_id,product_id,sale_id,delta,balance,reason,note,actor_id,actor_type,actor_name,stock_location) values ($1,$2,$3,$4,$5,'void',$6,$7,$8,$9,$10)`, user.ID, productID, saleID, quantity, balance, "คืนจากการลบสินค้าในบิลที่แก้ไข", posActorID(user), posActorType(user), posActorName(user), saleStockLocation)
		}
		if err != nil {
			writePOSInternalError(w, r, err)
			return
		}
	}
	if err == nil && isSplit {
		shares := equalSplitShares(totalSatang, len(splitAccountIDs))
		for index, splitAccountID := range splitAccountIDs {
			share := shares[index]
			_, err = tx.ExecContext(r.Context(), `insert into pos_sale_splits (id,sale_id,billing_account_id,position,share_satang) values ($1,$2,$3,$4,$5)`, "split-"+randHex(8), saleID, splitAccountID, index, share)
			if err != nil {
				break
			}
		}
	}
	if err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	auditSaleItems := make([]map[string]any, 0, len(items))
	for _, item := range items {
		auditSaleItems = append(auditSaleItems, map[string]any{"productId": item.ProductID, "quantity": item.Quantity, "unitPriceSatang": item.UnitPriceSatang, "unitCostSatang": item.UnitCostSatang, "lineTotalSatang": item.LineTotalSatang})
	}
	if err = a.insertActivityLogTx(r.Context(), tx, posActorType(user), posActorID(user), "create_pos_sale", "pos_sale", saleID, map[string]any{
		"adminId": user.ID, "billingAccountId": accountID, "buyerType": b.BuyerType, "status": status,
		"subtotalSatang": subtotalSatang, "discountType": b.DiscountType, "discountRateBps": b.DiscountRateBPS,
		"discountSatang": discountSatang, "vatRateBps": vatRateBPS, "vatSatang": vatSatang,
		"pricesIncludeTax": settings.PricesIncludeTax, "totalSatang": totalSatang, "costSatang": costSatang,
		"paymentMethod": b.Method, "paymentId": paymentID, "cashReceivedSatang": b.CashReceivedSatang,
		"hasReference": strings.TrimSpace(b.ReferenceNumber) != "", "items": auditSaleItems,
		"splitMode": b.SplitMode, "splitCount": len(splitAccountIDs),
	}); err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	response := map[string]any{"saleId": saleID, "status": status, "totalThb": roundedBaht(totalSatang), "totalSatang": totalSatang, "paymentId": paymentID, "billingAccountId": accountID, "splitMode": b.SplitMode, "splitCount": len(splitAccountIDs)}
	if status == "paid" || status == "open" {
		if err = posCheckoutDetails(r.Context(), tx, user.ID, saleID, response); err != nil {
			writePOSInternalError(w, r, err)
			return
		}
	}
	affectedAccounts := append([]string{}, splitAccountIDs...)
	if accountID != "" {
		affectedAccounts = append(affectedAccounts, accountID)
	}
	response["affectedAccountIds"] = affectedAccounts
	if err = tx.Commit(); err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	writeJSON(w, 201, response)
}

func (a *app) voidPOSSale(w http.ResponseWriter, r *http.Request, user adminUser, saleID string) {
	var b struct {
		Note string `json:"note"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&b)
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	defer tx.Rollback()
	var status, stockLocation string
	err = tx.QueryRowContext(r.Context(), `select status,stock_location from pos_sales where id=$1 and admin_id=$2 for update`, saleID, user.ID).Scan(&status, &stockLocation)
	if errors.Is(err, sql.ErrNoRows) {
		writeJSON(w, 404, map[string]string{"error": "sale not found"})
		return
	}
	if err != nil || status != "open" {
		writeJSON(w, 409, map[string]string{"error": "ยกเลิกได้เฉพาะบิลที่ยังไม่ชำระ"})
		return
	}
	var splitCount, paidSplitCount int
	splitRows, splitErr := tx.QueryContext(r.Context(), `select status from pos_sale_splits where sale_id=$1 for update`, saleID)
	if splitErr != nil {
		writePOSInternalError(w, r, splitErr)
		return
	}
	for splitRows.Next() {
		var splitStatus string
		if err = splitRows.Scan(&splitStatus); err != nil {
			splitRows.Close()
			writePOSInternalError(w, r, err)
			return
		}
		splitCount++
		if splitStatus == "paid" {
			paidSplitCount++
		}
	}
	err = splitRows.Err()
	splitRows.Close()
	if err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	if paidSplitCount > 0 {
		writeJSON(w, 409, map[string]string{"error": "บิลหารมีสมาชิกชำระแล้ว ต้องคืนเงินก่อนยกเลิกทั้งชุด"})
		return
	}
	rows, err := tx.QueryContext(r.Context(), `select product_id,quantity,unit_cost_satang,stock_tracked from pos_sale_items where sale_id=$1 and product_id is not null for update`, saleID)
	if err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	type returned struct {
		id             string
		quantity       int
		unitCostSatang int64
		stockTracked   bool
	}
	returns := []returned{}
	for rows.Next() {
		var item returned
		_ = rows.Scan(&item.id, &item.quantity, &item.unitCostSatang, &item.stockTracked)
		returns = append(returns, item)
	}
	rows.Close()
	for _, item := range returns {
		if !item.stockTracked {
			continue
		}
		var balance int
		if stockLocation == "secondary" {
			err = tx.QueryRowContext(r.Context(), `update pos_products set secondary_stock_quantity=secondary_stock_quantity+$3,updated_at=now() where id=$1 and admin_id=$2 returning secondary_stock_quantity`, item.id, user.ID, item.quantity).Scan(&balance)
		} else {
			err = tx.QueryRowContext(r.Context(), `update pos_products set stock_quantity=stock_quantity+$3,updated_at=now() where id=$1 and admin_id=$2 returning stock_quantity`, item.id, user.ID, item.quantity).Scan(&balance)
		}
		if err != nil {
			writePOSInternalError(w, r, err)
			return
		}
		lineCostSatang := item.unitCostSatang * int64(item.quantity)
		_, err = tx.ExecContext(r.Context(), `insert into pos_stock_movements (admin_id,product_id,sale_id,delta,balance,reason,note,actor_id,actor_type,actor_name,unit_cost_thb,total_cost_thb,previous_cost_thb,resulting_cost_thb,unit_cost_satang,gross_total_satang,net_total_satang,previous_cost_satang,resulting_cost_satang,stock_location) values ($1,$2,$3,$4,$5,'void',$6,$7,$8,$9,$10,$11,$10,$10,$12,$13,$13,$12,$12,$14)`, user.ID, item.id, saleID, item.quantity, balance, strings.TrimSpace(b.Note), posActorID(user), posActorType(user), posActorName(user), roundedBaht(item.unitCostSatang), roundedBaht(lineCostSatang), item.unitCostSatang, lineCostSatang, stockLocation)
		if err != nil {
			writePOSInternalError(w, r, err)
			return
		}
	}
	_, err = tx.ExecContext(r.Context(), `update pos_sales set status='void',note=case when $3='' then note else $3 end,voided_at=now(),updated_at=now() where id=$1 and admin_id=$2`, saleID, user.ID, strings.TrimSpace(b.Note))
	if err == nil && splitCount > 0 {
		_, err = tx.ExecContext(r.Context(), `update pos_sale_splits set status='void',updated_at=now() where sale_id=$1 and status='open'`, saleID)
	}
	returnItems := make([]map[string]any, 0, len(returns))
	for _, item := range returns {
		returnItems = append(returnItems, map[string]any{"productId": item.id, "quantityReturned": item.quantity, "unitCostSatang": item.unitCostSatang})
	}
	if err == nil {
		err = a.insertActivityLogTx(r.Context(), tx, posActorType(user), posActorID(user), "void_pos_sale", "pos_sale", saleID, map[string]any{"adminId": user.ID, "beforeStatus": status, "afterStatus": "void", "hasNote": strings.TrimSpace(b.Note) != "", "returnedItems": returnItems})
	}
	if err != nil || tx.Commit() != nil {
		writeJSON(w, 500, map[string]string{"error": "ยกเลิกบิลไม่สำเร็จ"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "sale_voided"})
}

func (a *app) voidPOSPayment(w http.ResponseWriter, r *http.Request, user adminUser, paymentID string) {
	var body struct {
		Note string `json:"note"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&body)
	note := strings.TrimSpace(body.Note)
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	defer tx.Rollback()
	conflict := func(code, message string) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": message, "code": code})
	}
	var paymentStatus string
	if err = tx.QueryRowContext(r.Context(), `select status from billing_payments where id=$1 and admin_id=$2 for update`, paymentID, user.ID).Scan(&paymentStatus); errors.Is(err, sql.ErrNoRows) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "ไม่พบรายการชำระเงิน", "code": "POS_PAYMENT_NOT_FOUND"})
		return
	} else if err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	if paymentStatus != "paid" {
		conflict("POS_PAYMENT_ALREADY_VOID", "รายการชำระเงินนี้ถูกยกเลิกไปแล้ว")
		return
	}
	rows, err := tx.QueryContext(r.Context(), `select source_type,source_id from billing_payment_allocations where payment_id=$1 order by id for update`, paymentID)
	if err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	saleSet := map[string]bool{}
	for rows.Next() {
		var sourceType, sourceID string
		if err = rows.Scan(&sourceType, &sourceID); err != nil {
			rows.Close()
			writePOSInternalError(w, r, err)
			return
		}
		if sourceType != "pos" {
			rows.Close()
			conflict("POS_PAYMENT_CONTAINS_MATCH", "ยกเลิกไม่ได้ เนื่องจากรายการชำระนี้มียอด Match รวมอยู่")
			return
		}
		if strings.HasPrefix(sourceID, "split:") {
			rows.Close()
			conflict("POS_PAYMENT_SPLIT_NOT_CANCELLABLE", "บิลหารต้องจัดการการชำระของทุกส่วนก่อน จึงยังยกเลิกจากหน้านี้ไม่ได้")
			return
		}
		saleSet[sourceID] = true
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		writePOSInternalError(w, r, err)
		return
	}
	rows.Close()
	if len(saleSet) == 0 {
		conflict("POS_PAYMENT_HAS_NO_SALES", "ไม่พบรายการขาย POS ในการชำระนี้")
		return
	}
	saleIDs := make([]string, 0, len(saleSet))
	for saleID := range saleSet {
		saleIDs = append(saleIDs, saleID)
	}
	sort.Strings(saleIDs)
	returnedItems := []map[string]any{}
	for _, saleID := range saleIDs {
		var saleStatus, salePaymentID, stockLocation string
		if err = tx.QueryRowContext(r.Context(), `select status,coalesce(payment_id,''),stock_location from pos_sales where id=$1 and admin_id=$2 for update`, saleID, user.ID).Scan(&saleStatus, &salePaymentID, &stockLocation); err != nil {
			conflict("POS_PAYMENT_SALE_CHANGED", "ข้อมูลบิลขายเปลี่ยนไปแล้ว กรุณารีเฟรชและลองใหม่")
			return
		}
		if saleStatus != "paid" || salePaymentID != paymentID {
			conflict("POS_PAYMENT_SALE_CHANGED", "บิลขายไม่ได้ผูกกับการชำระนี้เพียงรายการเดียว")
			return
		}
		itemRows, queryErr := tx.QueryContext(r.Context(), `select product_id,quantity,unit_cost_satang,stock_tracked from pos_sale_items where sale_id=$1 and product_id is not null order by id for update`, saleID)
		if queryErr != nil {
			writePOSInternalError(w, r, queryErr)
			return
		}
		type returnItem struct {
			ProductID      string
			Quantity       int
			UnitCostSatang int64
			StockTracked   bool
		}
		items := []returnItem{}
		for itemRows.Next() {
			var item returnItem
			if err = itemRows.Scan(&item.ProductID, &item.Quantity, &item.UnitCostSatang, &item.StockTracked); err != nil {
				itemRows.Close()
				writePOSInternalError(w, r, err)
				return
			}
			items = append(items, item)
		}
		itemRows.Close()
		for _, item := range items {
			if !item.StockTracked {
				continue
			}
			var balance int
			if stockLocation == "secondary" {
				err = tx.QueryRowContext(r.Context(), `update pos_products set secondary_stock_quantity=secondary_stock_quantity+$3,updated_at=now() where id=$1 and admin_id=$2 returning secondary_stock_quantity`, item.ProductID, user.ID, item.Quantity).Scan(&balance)
			} else {
				err = tx.QueryRowContext(r.Context(), `update pos_products set stock_quantity=stock_quantity+$3,updated_at=now() where id=$1 and admin_id=$2 returning stock_quantity`, item.ProductID, user.ID, item.Quantity).Scan(&balance)
			}
			if err != nil {
				writePOSInternalError(w, r, err)
				return
			}
			lineCostSatang := item.UnitCostSatang * int64(item.Quantity)
			_, err = tx.ExecContext(r.Context(), `insert into pos_stock_movements (admin_id,product_id,sale_id,delta,balance,reason,note,actor_id,actor_type,actor_name,unit_cost_thb,total_cost_thb,previous_cost_thb,resulting_cost_thb,unit_cost_satang,gross_total_satang,net_total_satang,previous_cost_satang,resulting_cost_satang,stock_location) values ($1,$2,$3,$4,$5,'void',$6,$7,$8,$9,$10,$11,$10,$10,$12,$13,$13,$12,$12,$14)`, user.ID, item.ProductID, saleID, item.Quantity, balance, note, posActorID(user), posActorType(user), posActorName(user), roundedBaht(item.UnitCostSatang), roundedBaht(lineCostSatang), item.UnitCostSatang, lineCostSatang, stockLocation)
			if err != nil {
				writePOSInternalError(w, r, err)
				return
			}
			returnedItems = append(returnedItems, map[string]any{"saleId": saleID, "productId": item.ProductID, "quantityReturned": item.Quantity, "unitCostSatang": item.UnitCostSatang, "stockLocation": stockLocation})
		}
		if _, err = tx.ExecContext(r.Context(), `update pos_sales set status='void',note=case when $3='' then note else $3 end,voided_at=now(),updated_at=now() where id=$1 and admin_id=$2`, saleID, user.ID, note); err != nil {
			writePOSInternalError(w, r, err)
			return
		}
	}
	if _, err = tx.ExecContext(r.Context(), `update billing_payments set status='void',voided_at=now(),voided_by=$3 where id=$1 and admin_id=$2`, paymentID, user.ID, posActorID(user)); err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	if err = a.insertActivityLogTx(r.Context(), tx, posActorType(user), posActorID(user), "void_pos_payment", "billing_payment", paymentID, map[string]any{"adminId": user.ID, "saleIds": saleIDs, "note": note, "returnedItems": returnedItems}); err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	if err = tx.Commit(); err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "payment_voided", "paymentId": paymentID, "saleIds": saleIDs})
}

func (a *app) billingAccountIdentity(ctx context.Context, adminID, accountID string) (string, string, string, error) {
	var memberID, name string
	err := a.db.QueryRowContext(ctx, `select coalesce(member_id,''),display_name from billing_accounts where id=$1 and admin_id=$2 and active`, accountID, adminID).Scan(&memberID, &name)
	return accountID, memberID, name, err
}

func (a *app) posSaleBillingSnapshot(ctx context.Context, adminID, saleID string) json.RawMessage {
	var sale struct {
		ID                string          `json:"saleId"`
		BuyerName         string          `json:"buyerName"`
		SubtotalSatang    int64           `json:"subtotalSatang"`
		DiscountSatang    int64           `json:"discountSatang"`
		VATSatang         int64           `json:"vatSatang"`
		TotalSatang       int64           `json:"totalSatang"`
		PricesIncludeTax  bool            `json:"pricesIncludeTax"`
		CreatedAt         string          `json:"createdAt"`
		Items             []any           `json:"items"`
		ShuttleProductIDs map[string]bool `json:"shuttleProductIds"`
	}
	sale.Items = []any{}
	if a.db.QueryRowContext(ctx, `select id,buyer_name,subtotal_satang,discount_satang,vat_satang,total_satang,prices_include_tax,to_char(created_at at time zone 'Asia/Bangkok','YYYY-MM-DD HH24:MI') from pos_sales where id=$1 and admin_id=$2`, saleID, adminID).Scan(&sale.ID, &sale.BuyerName, &sale.SubtotalSatang, &sale.DiscountSatang, &sale.VATSatang, &sale.TotalSatang, &sale.PricesIncludeTax, &sale.CreatedAt) != nil {
		return json.RawMessage(`{}`)
	}
	rows, err := a.db.QueryContext(ctx, `select coalesce(product_id,''),product_name,sku,quantity,unit_price_satang,unit_cost_satang,line_total_satang,note,stock_tracked from pos_sale_items where sale_id=$1 order by id`, saleID)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var productID, name, sku, note string
			var quantity int
			var unitPrice, unitCost, lineTotal int64
			var stockTracked bool
			if rows.Scan(&productID, &name, &sku, &quantity, &unitPrice, &unitCost, &lineTotal, &note, &stockTracked) == nil {
				sale.Items = append(sale.Items, map[string]any{"productId": productID, "name": name, "sku": sku, "quantity": quantity, "unitPriceSatang": unitPrice, "unitCostSatang": unitCost, "amountSatang": lineTotal, "note": note, "stockTracked": stockTracked})
			}
		}
		rows.Close()
	}
	sale.ShuttleProductIDs, _ = a.memberSalesShuttleProducts(ctx, adminID)
	raw, _ := json.Marshal(sale)
	return raw
}

func splitPOSSourceID(splitID string) string { return "split:" + splitID }

func parseSplitPOSSourceID(sourceID string) (string, bool) {
	if !strings.HasPrefix(sourceID, "split:") {
		return "", false
	}
	id := strings.TrimSpace(strings.TrimPrefix(sourceID, "split:"))
	return id, id != ""
}

func splitPOSBillingSnapshot(raw json.RawMessage, splitID string, position, count, paidCount int, share int64) json.RawMessage {
	value := map[string]any{}
	_ = json.Unmarshal(raw, &value)
	value["splitId"] = splitID
	value["splitMode"] = "equal"
	value["splitPosition"] = position + 1
	value["splitCount"] = count
	value["splitPaidCount"] = paidCount
	value["shareSatang"] = share
	encoded, _ := json.Marshal(value)
	return encoded
}

func billingLinePaymentLabel(line billingLine) (string, string) {
	if line.SourceType != "pos" || len(line.Snapshot) == 0 {
		return line.Label, ""
	}
	var snapshot struct {
		Items []struct {
			Name        string `json:"name"`
			ProductName string `json:"productName"`
		} `json:"items"`
	}
	if json.Unmarshal(line.Snapshot, &snapshot) != nil {
		return line.Label, ""
	}
	names := make([]string, 0, len(snapshot.Items))
	seen := map[string]bool{}
	for _, item := range snapshot.Items {
		name := strings.TrimSpace(item.Name)
		if name == "" {
			name = strings.TrimSpace(item.ProductName)
		}
		if name != "" && !seen[name] {
			seen[name] = true
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return line.Label, ""
	}
	return "สินค้า · " + strings.Join(names, ", "), "เลขที่ " + line.SourceID
}

type billingSummaryCache struct {
	states    map[string]SessionState
	snapshots map[string]json.RawMessage
}

// Preload POS snapshots for all requested accounts to avoid per-sale queries.
func (a *app) preloadBillingSnapshots(ctx context.Context, adminID string, accountIDs []string, cache *billingSummaryCache) error {
	if len(accountIDs) == 0 {
		return nil
	}
	rows, err := a.db.QueryContext(ctx, `select s.id,jsonb_build_object(
		'saleId',s.id,'buyerName',s.buyer_name,'subtotalSatang',s.subtotal_satang,'discountSatang',s.discount_satang,
		'vatSatang',s.vat_satang,'totalSatang',s.total_satang,'pricesIncludeTax',s.prices_include_tax,
		'createdAt',to_char(s.created_at at time zone 'Asia/Bangkok','YYYY-MM-DD HH24:MI'),
		'shuttleProductIds',coalesce((select jsonb_object_agg(product_id,true) from (`+memberSalesShuttleProductsQuery+`) as shuttle_products(product_id)),'{}'::jsonb),'items',coalesce((select jsonb_agg(jsonb_build_object(
			'productId',coalesce(i.product_id,''),'name',i.product_name,'sku',i.sku,'quantity',i.quantity,
			'unitPriceSatang',i.unit_price_satang,'unitCostSatang',i.unit_cost_satang,'amountSatang',i.line_total_satang,
			'note',i.note,'stockTracked',i.stock_tracked) order by i.id) from pos_sale_items i where i.sale_id=s.id),'[]'::jsonb))
		from pos_sales s where s.admin_id=$1 and s.status='open' and
		(s.billing_account_id=any($2) or s.id in (select sale_id from pos_sale_splits where billing_account_id=any($2) and status='open'))`,
		adminID, accountIDs)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var snapshot json.RawMessage
		if err = rows.Scan(&id, &snapshot); err != nil {
			return err
		}
		cache.snapshots[id] = snapshot
	}
	return rows.Err()
}

func (a *app) billingSummaryForAccount(ctx context.Context, adminID, accountID string, includePOS bool) (billingSummary, error) {
	return a.billingSummaryForAccountWithQR(ctx, adminID, accountID, includePOS, true)
}

func (a *app) billingSummaryForAccountWithQR(ctx context.Context, adminID, accountID string, includePOS, includeQR bool) (billingSummary, error) {
	accountID, memberID, name, err := a.billingAccountIdentity(ctx, adminID, accountID)
	if err != nil {
		return billingSummary{}, err
	}
	result := billingSummary{BillingAccountID: accountID, MemberID: memberID, DisplayName: name, POSEnabled: a.features(ctx, adminID).POSEnabled}
	cache := billingSummaryCache{states: map[string]SessionState{}, snapshots: map[string]json.RawMessage{}}
	return a.loadBillingSummary(ctx, adminID, result, includePOS, includeQR, &cache)
}

func (a *app) loadBillingSummary(ctx context.Context, adminID string, result billingSummary, includePOS, includeQR bool, cache *billingSummaryCache) (billingSummary, error) {
	result.Lines = []billingLine{}
	result.CalculatedAt = time.Now().UTC()
	type matchRef struct {
		sessionID, sessionName string
		playerID               int
	}
	var matchRefs []matchRef
	rows, err := a.db.QueryContext(ctx, `select p.session_id,p.id,coalesce(s.name,p.session_id) from players p join sessions s on s.id=p.session_id where s.admin_id=$1 and ((nullif($2,'') is not null and p.member_id=$2) or p.billing_account_id=$3) and p.active and not p.paid order by s.updated_at`, adminID, result.MemberID, result.BillingAccountID)
	if err != nil {
		return result, err
	}
	for rows.Next() {
		var ref matchRef
		if err = rows.Scan(&ref.sessionID, &ref.playerID, &ref.sessionName); err != nil {
			rows.Close()
			return result, err
		}
		matchRefs = append(matchRefs, ref)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return result, err
	}
	for _, ref := range matchRefs {
		state, ok := cache.states[ref.sessionID]
		if !ok {
			var loadErr error
			state, loadErr = a.loadSessionState(ctx, ref.sessionID, false, true)
			if loadErr != nil {
				continue
			}
			cache.states[ref.sessionID] = state
		}
		for _, player := range state.Players {
			if player.ID == ref.playerID && player.Active && !player.Paid {
				detail := playerPaymentSummary(state, player)
				if detail.TotalSatang <= 0 {
					break
				}
				snapshot, _ := json.Marshal(map[string]any{"sessionId": ref.sessionID, "sessionName": ref.sessionName, "playerId": ref.playerID, "playerName": player.Name, "items": detail.Items, "matchHistory": detail.MatchHistory, "amountSatang": detail.TotalSatang, "shuttleReport": memberSalesShuttleSnapshot(state, player.ID)})
				result.MatchTotalSatang += detail.TotalSatang
				result.Lines = append(result.Lines, billingLine{SourceType: "match", SourceID: fmt.Sprintf("%s:%d", ref.sessionID, ref.playerID), Label: "ค่าแข่งขัน · " + ref.sessionName, AmountTHB: roundedBaht(detail.TotalSatang), AmountSatang: detail.TotalSatang, Snapshot: snapshot})
				break
			}
		}
	}
	if includePOS && result.POSEnabled {
		var saleLines []billingLine
		rows, queryErr := a.db.QueryContext(ctx, `select id,total_thb,total_satang from pos_sales s where s.admin_id=$1 and s.billing_account_id=$2 and s.status='open' and s.total_satang>0 and exists(select 1 from pos_sale_items i where i.sale_id=s.id and i.quantity>0) order by s.created_at`, adminID, result.BillingAccountID)
		if queryErr != nil {
			return result, queryErr
		}
		for rows.Next() {
			line := billingLine{SourceType: "pos"}
			if err = rows.Scan(&line.SourceID, &line.AmountTHB, &line.AmountSatang); err != nil {
				rows.Close()
				return result, err
			}
			line.Label = "สินค้า · " + line.SourceID
			saleLines = append(saleLines, line)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return result, err
		}
		getSnapshot := func(id string) json.RawMessage {
			if raw, ok := cache.snapshots[id]; ok {
				return raw
			}
			raw := a.posSaleBillingSnapshot(ctx, adminID, id)
			cache.snapshots[id] = raw
			return raw
		}
		for _, line := range saleLines {
			line.Snapshot = getSnapshot(line.SourceID)
			result.POSTotalSatang += line.AmountSatang
			result.Lines = append(result.Lines, line)
		}
		type splitRef struct {
			splitID, saleID            string
			position, count, paidCount int
			share                      int64
		}
		var splits []splitRef
		splitRows, queryErr := a.db.QueryContext(ctx, `select sp.id,sp.sale_id,sp.position,sp.share_satang,s.split_count,(select count(*) from pos_sale_splits paid where paid.sale_id=sp.sale_id and paid.status='paid') from pos_sale_splits sp join pos_sales s on s.id=sp.sale_id where s.admin_id=$1 and sp.billing_account_id=$2 and sp.status='open' and s.status='open' and sp.share_satang>0 and exists(select 1 from pos_sale_items i where i.sale_id=s.id and i.quantity>0) order by s.created_at,sp.position`, adminID, result.BillingAccountID)
		if queryErr != nil {
			return result, queryErr
		}
		for splitRows.Next() {
			var split splitRef
			if err = splitRows.Scan(&split.splitID, &split.saleID, &split.position, &split.share, &split.count, &split.paidCount); err != nil {
				splitRows.Close()
				return result, err
			}
			splits = append(splits, split)
		}
		err = splitRows.Err()
		splitRows.Close()
		if err != nil {
			return result, err
		}
		for _, split := range splits {
			raw := getSnapshot(split.saleID)
			result.POSTotalSatang += split.share
			result.Lines = append(result.Lines, billingLine{SourceType: "pos", SourceID: splitPOSSourceID(split.splitID), Label: fmt.Sprintf("สินค้าแบ่งจ่าย · %s · ส่วนที่ %d/%d", split.saleID, split.position+1, split.count), AmountTHB: roundedBaht(split.share), AmountSatang: split.share, Snapshot: splitPOSBillingSnapshot(raw, split.splitID, split.position, split.count, split.paidCount, split.share)})
		}
	}
	result.TotalSatang = result.MatchTotalSatang + result.POSTotalSatang
	result.MatchTotalTHB = roundedBaht(result.MatchTotalSatang)
	result.POSTotalTHB = roundedBaht(result.POSTotalSatang)
	result.TotalTHB = roundedBaht(result.TotalSatang)
	if includeQR && result.TotalSatang > 0 && includePOS && result.POSEnabled {
		settings, _ := a.posCheckoutSettings(ctx, adminID)
		effective, _ := a.effectivePOSPromptPay(ctx, adminID, settings)
		result.ReceiverName = effective.ReceiverName
		result.PromptPayPayload, _ = promptPayPayloadSatang(effective, result.TotalSatang)
	}
	return result, nil
}

func (a *app) writePOSBillingSummary(w http.ResponseWriter, r *http.Request, user adminUser) {
	accountID := strings.TrimSpace(r.URL.Query().Get("accountId"))
	if accountID == "" {
		memberID := strings.TrimSpace(r.URL.Query().Get("memberId"))
		playerRef := strings.TrimSpace(r.URL.Query().Get("playerRef"))
		tx, err := a.db.BeginTx(r.Context(), nil)
		if err == nil {
			if memberID != "" {
				accountID, err = ensureBillingAccountTx(r.Context(), tx, user.ID, "member", memberID, "", "")
			} else {
				parts := strings.Split(playerRef, ":")
				playerID := 0
				if len(parts) == 2 {
					playerID, _ = strconv.Atoi(parts[1])
				}
				var name string
				if len(parts) != 2 || playerID <= 0 {
					err = errors.New("invalid player")
				} else {
					err = tx.QueryRowContext(r.Context(), `select p.name,coalesce(p.billing_account_id,'') from players p join sessions s on s.id=p.session_id where p.session_id=$1 and p.id=$2 and s.admin_id=$3 and p.active for update`, parts[0], playerID, user.ID).Scan(&name, &accountID)
				}
				if err == nil && accountID == "" {
					accountID, err = ensureBillingAccountTx(r.Context(), tx, user.ID, "guest", "", name, "")
				}
				if err == nil {
					_, err = tx.ExecContext(r.Context(), `update players set billing_account_id=$3 where session_id=$1 and id=$2`, parts[0], playerID, accountID)
				}
			}
			if err == nil {
				err = tx.Commit()
			}
		}
		if err != nil {
			writeJSON(w, 404, map[string]string{"error": "billing account not found"})
			return
		}
	}
	summary, err := a.billingSummaryForAccountWithQR(r.Context(), user.ID, accountID, true, r.URL.Query().Get("qr") != "0")
	if err != nil {
		writeJSON(w, 404, map[string]string{"error": "billing account not found"})
		return
	}
	writeJSON(w, 200, summary)
}

type billingAccountBalance struct {
	Match, POS int64
}

// Load accounts and their outstanding Match and POS balances in batches.
// The Session cache is shared with detail loading so each session is hydrated
// at most once per request. Do not compute a second Match pricing formula.
func (a *app) billingAccountBalances(ctx context.Context, adminID string, ids []string, posEnabled bool, cache *billingSummaryCache) (map[string]billingAccountBalance, error) {
	result := make(map[string]billingAccountBalance, len(ids))
	if len(ids) == 0 {
		return result, nil
	}
	rows, err := a.db.QueryContext(ctx, `select id from billing_accounts where admin_id=$1 and active and id=any($2)`, adminID, ids)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		result[id] = billingAccountBalance{}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	type ref struct {
		account, session string
		player           int
	}
	refs := []ref{}
	rows, err = a.db.QueryContext(ctx, `select ba.id,p.session_id,p.id from billing_accounts ba
 join players p on ((ba.member_id is not null and p.member_id=ba.member_id) or p.billing_account_id=ba.id)
 join sessions s on s.id=p.session_id where ba.admin_id=$1 and ba.active and ba.id=any($2)
 and s.admin_id=$1 and p.active and not p.paid`, adminID, ids)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var item ref
		if err = rows.Scan(&item.account, &item.session, &item.player); err != nil {
			rows.Close()
			return nil, err
		}
		refs = append(refs, item)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	amountsBySession := map[string]map[int]PlayerPaymentSummary{}
	for _, item := range refs {
		state, ok := cache.states[item.session]
		if !ok {
			state, err = a.loadSessionState(ctx, item.session, false, true)
			if err != nil {
				return nil, err
			}
			cache.states[item.session] = state
		}
		amounts, ok := amountsBySession[item.session]
		if !ok {
			amounts = sessionPaymentAmounts(state)
			for _, player := range state.Players {
				if !player.Active || player.Paid {
					delete(amounts, player.ID)
				}
			}
			amountsBySession[item.session] = amounts
		}
		// refs already contain only active unpaid players in the database.
		if summary, ok := amounts[item.player]; ok {
			balance := result[item.account]
			balance.Match += summary.TotalSatang
			result[item.account] = balance
		}
	}
	if !posEnabled {
		return result, nil
	}
	rows, err = a.db.QueryContext(ctx, `select account_id,sum(amount)::bigint from (
   select s.billing_account_id account_id,s.total_satang amount from pos_sales s
   where s.admin_id=$1 and s.status='open' and s.total_satang>0 and s.billing_account_id=any($2)
   and exists(select 1 from pos_sale_items i where i.sale_id=s.id and i.quantity>0)
   union all
   select sp.billing_account_id,sp.share_satang from pos_sale_splits sp join pos_sales s on s.id=sp.sale_id
   where s.admin_id=$1 and s.status='open' and sp.status='open' and sp.share_satang>0 and sp.billing_account_id=any($2)
   and exists(select 1 from pos_sale_items i where i.sale_id=s.id and i.quantity>0)
 ) q group by account_id`, adminID, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var total int64
		if err = rows.Scan(&id, &total); err != nil {
			return nil, err
		}
		if balance, ok := result[id]; ok {
			balance.POS = total
			result[id] = balance
		}
	}
	return result, rows.Err()
}

func (a *app) writePOSReceivables(w http.ResponseWriter, r *http.Request, adminID string) {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	pageSize, _ := strconv.Atoi(r.URL.Query().Get("pageSize"))
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 50
	}
	search := strings.TrimSpace(r.URL.Query().Get("search"))
	filter := `ba.admin_id=$1 and ba.kind='member' and ba.active and m.active and m.deleted_at is null and ($2='' or ba.display_name ilike '%'||$2||'%' or m.name ilike '%'||$2||'%' or m.phone ilike '%'||$2||'%' or exists(select 1 from players search_player join sessions search_session on search_session.id=search_player.session_id where search_session.admin_id=ba.admin_id and search_player.active and not search_player.paid and (search_player.billing_account_id=ba.id or search_player.member_id=ba.member_id) and search_player.name ilike '%'||$2||'%') or exists(select 1 from pos_sales search_sale join pos_sale_items search_item on search_item.sale_id=search_sale.id where search_sale.admin_id=ba.admin_id and search_sale.status='open' and (search_sale.billing_account_id=ba.id or exists(select 1 from pos_sale_splits search_split where search_split.sale_id=search_sale.id and search_split.billing_account_id=ba.id and search_split.status='open')) and (search_sale.id ilike '%'||$2||'%' or search_item.product_name ilike '%'||$2||'%' or search_item.note ilike '%'||$2||'%'))) and (exists(select 1 from pos_sales ps where ps.billing_account_id=ba.id and ps.status='open') or exists(select 1 from pos_sale_splits sp join pos_sales ps on ps.id=sp.sale_id where sp.billing_account_id=ba.id and sp.status='open' and ps.status='open') or exists(select 1 from players p join sessions s on s.id=p.session_id where s.admin_id=ba.admin_id and p.active and not p.paid and p.billing_account_id=ba.id) or exists(select 1 from players p join sessions s on s.id=p.session_id where s.admin_id=ba.admin_id and p.active and not p.paid and p.member_id=ba.member_id))`
	rows, err := a.db.QueryContext(r.Context(), `select ba.id,ba.member_id,ba.display_name,m.name,m.phone,coalesce((select p.name from players p join sessions s on s.id=p.session_id where s.admin_id=ba.admin_id and p.active and not p.paid and (p.billing_account_id=ba.id or p.member_id=ba.member_id) order by s.updated_at desc,p.id desc limit 1),'') from billing_accounts ba join members m on m.id=ba.member_id where `+filter+` order by lower(m.name),ba.id`, adminID, search)
	if err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	defer rows.Close()
	items := []billingReceivable{}
	for rows.Next() {
		var item billingReceivable
		var billingName string
		if err = rows.Scan(&item.BillingAccountID, &item.MemberID, &billingName, &item.MemberName, &item.Phone, &item.MatchDisplayName); err != nil {
			break
		}
		item.DisplayName = item.MemberName
		if item.MatchDisplayName != "" {
			item.DisplayName = item.MatchDisplayName
			if !strings.EqualFold(item.MatchDisplayName, item.MemberName) {
				item.DisplayName += " (สมาชิก: " + item.MemberName + ")"
			}
		}
		item.SearchAliases = []string{item.MatchDisplayName, item.MemberName, billingName}
		items = append(items, item)
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	cache := billingSummaryCache{states: map[string]SessionState{}, snapshots: map[string]json.RawMessage{}}
	posEnabled := a.features(r.Context(), adminID).POSEnabled
	ids := make([]string, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.BillingAccountID)
	}
	balances, balanceErr := a.billingAccountBalances(r.Context(), adminID, ids, posEnabled, &cache)
	if balanceErr != nil {
		writePOSInternalError(w, r, balanceErr)
		return
	}
	eligible := items[:0]
	for _, item := range items {
		if b := balances[item.BillingAccountID]; b.Match+b.POS > 0 {
			eligible = append(eligible, item)
		}
	}
	total := len(eligible)
	totalPages := max(1, (total+pageSize-1)/pageSize)
	page = min(page, totalPages)
	from := min((page-1)*pageSize, total)
	items = eligible[from:min(from+pageSize, total)]
	if posEnabled {
		ids := make([]string, 0, len(items))
		for _, item := range items {
			ids = append(ids, item.BillingAccountID)
		}
		if err = a.preloadBillingSnapshots(r.Context(), adminID, ids, &cache); err != nil {
			writePOSInternalError(w, r, err)
			return
		}
	}
	receivables := items[:0]
	for _, item := range items {
		identity := billingSummary{BillingAccountID: item.BillingAccountID, MemberID: item.MemberID, DisplayName: item.DisplayName, POSEnabled: posEnabled}
		summary, summaryErr := a.loadBillingSummary(r.Context(), adminID, identity, true, false, &cache)
		if summaryErr != nil {
			writePOSInternalError(w, r, summaryErr)
			return
		}
		if summary.TotalSatang <= 0 {
			continue
		}
		item.MatchTotalSatang, item.POSTotalSatang, item.TotalSatang = summary.MatchTotalSatang, summary.POSTotalSatang, summary.TotalSatang
		item.Lines, item.LineCount, item.CalculatedAt = summary.Lines, len(summary.Lines), summary.CalculatedAt
		if r.URL.Query().Get("view") == "summary" {
			item.SummaryOnly = true
			item.DetailVersion = billingLinesVersion(summary.Lines)
			item.Lines = compactBillingLines(summary.Lines)
		}
		receivables = append(receivables, item)
	}
	writeJSON(w, 200, map[string]any{"items": receivables, "page": page, "pageSize": pageSize, "total": total, "totalPages": totalPages, "calculatedAt": time.Now().UTC()})
}

func billingLinesVersion(lines []billingLine) string {
	raw, _ := json.Marshal(lines)
	var normalized any
	if json.Unmarshal(raw, &normalized) == nil {
		raw, _ = json.Marshal(normalized)
	}
	return tokenDigest(string(raw))
}

func compactBillingLines(lines []billingLine) []billingLine {
	items := make([]billingLine, 0, len(lines))
	for _, line := range lines {
		var payload map[string]json.RawMessage
		_ = json.Unmarshal(line.Snapshot, &payload)
		metadata := map[string]json.RawMessage{}
		for _, key := range []string{"saleId", "splitMode", "splitCount", "splitPosition", "splitPaidCount", "discountSatang"} {
			if value, ok := payload[key]; ok {
				metadata[key] = value
			}
		}
		if line.SourceType == "pos" {
			line.Label, _ = billingLinePaymentLabel(line)
		}
		line.Snapshot, _ = json.Marshal(metadata)
		items = append(items, line)
	}
	return items
}

// Hold mutations can touch many split participants. Resolve the affected
// accounts in one request and share loaded Match sessions and sale snapshots.
func (a *app) writePOSAffectedReceivables(w http.ResponseWriter, r *http.Request, adminID string) {
	ids := r.URL.Query()["accountId"]
	if len(ids) == 0 || len(ids) > 50 {
		writeJSON(w, 400, map[string]string{"error": "จำนวนบัญชีไม่ถูกต้อง"})
		return
	}
	cache := billingSummaryCache{states: map[string]SessionState{}, snapshots: map[string]json.RawMessage{}}
	items := []billingSummary{}
	seen := map[string]bool{}
	posEnabled := a.features(r.Context(), adminID).POSEnabled
	if posEnabled {
		if err := a.preloadBillingSnapshots(r.Context(), adminID, ids, &cache); err != nil {
			writePOSInternalError(w, r, err)
			return
		}
	}
	for _, id := range ids {
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		accountID, memberID, name, err := a.billingAccountIdentity(r.Context(), adminID, id)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			writePOSInternalError(w, r, err)
			return
		}
		summary, err := a.loadBillingSummary(r.Context(), adminID, billingSummary{BillingAccountID: accountID, MemberID: memberID, DisplayName: name, POSEnabled: posEnabled}, true, false, &cache)
		if err != nil {
			writePOSInternalError(w, r, err)
			return
		}
		summary.DetailVersion = billingLinesVersion(summary.Lines)
		items = append(items, summary)
	}
	writeJSON(w, 200, map[string]any{"items": items})
}

func (a *app) listBillingPaymentHistory(ctx context.Context, adminID, sessionID string, page, pageSize int) ([]billingPaymentHistory, int, error) {
	return a.listBillingPaymentHistoryFiltered(ctx, adminID, sessionID, "", "", "paid", page, pageSize)
}

func (a *app) listBillingPaymentHistoryFiltered(ctx context.Context, adminID, sessionID, search, method, status string, page, pageSize int) ([]billingPaymentHistory, int, error) {
	return a.listBillingPaymentHistoryPage(ctx, adminID, sessionID, search, method, status, page, pageSize, true)
}

func (a *app) listBillingPaymentHistoryPage(ctx context.Context, adminID, sessionID, search, method, status string, page, pageSize int, includeLines bool) ([]billingPaymentHistory, int, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 50
	}
	search = strings.TrimSpace(strings.ToLower(search))
	searchLike := "%" + search + "%"
	if method != "cash" && method != "promptpay" {
		method = ""
	}
	if status != "paid" && status != "void" {
		status = ""
	}
	filter := `bp.admin_id=$1 and ($6='' or bp.status=$6) and ($2='' or exists(select 1 from billing_payment_allocations session_allocation where session_allocation.payment_id=bp.id and session_allocation.source_type='match' and split_part(session_allocation.source_id,':',1)=$2)) and ($3='' or lower(bp.id) like $4 or lower(coalesce(ba.display_name,'')) like $4 or lower(coalesce(bp.received_by_name,'')) like $4 or lower(coalesce(bp.reference_number,'')) like $4 or bp.id in (select bpa.payment_id from billing_payment_allocations bpa join billing_payments search_payment on search_payment.id=bpa.payment_id and search_payment.admin_id=$1 where lower(coalesce(bpa.label,'')) like $4)) and ($5='' or bp.method=$5)`
	var total int
	if err := a.db.QueryRowContext(ctx, `select count(*) from billing_payments bp left join billing_accounts ba on ba.id=bp.billing_account_id where `+filter, adminID, sessionID, search, searchLike, method, status).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := a.db.QueryContext(ctx, `select bp.id,coalesce(bp.billing_account_id,''),coalesce(ba.member_id,''),coalesce(ba.display_name,'ลูกค้าหน้าร้าน'),bp.origin_system,bp.method,bp.amount_satang,bp.cash_received_satang,bp.change_satang,bp.reference_number,bp.received_by_type,bp.received_by_name,to_char(bp.created_at at time zone 'Asia/Bangkok','YYYY-MM-DD HH24:MI'),coalesce(a.match_total,0),coalesce(a.pos_total,0),bp.status,coalesce(to_char(bp.voided_at at time zone 'Asia/Bangkok','YYYY-MM-DD HH24:MI'),''),coalesce(bp.voided_by,'') from (select bp.* from billing_payments bp left join billing_accounts ba on ba.id=bp.billing_account_id where `+filter+` order by bp.created_at desc,bp.id desc limit $7 offset $8) bp left join billing_accounts ba on ba.id=bp.billing_account_id left join lateral (select sum(amount_satang) filter(where source_type='match') as match_total,sum(amount_satang) filter(where source_type='pos') as pos_total from billing_payment_allocations where payment_id=bp.id) a on true order by bp.created_at desc,bp.id desc`, adminID, sessionID, search, searchLike, method, status, pageSize, (page-1)*pageSize)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := []billingPaymentHistory{}
	for rows.Next() {
		var item billingPaymentHistory
		if err = rows.Scan(&item.PaymentID, &item.BillingAccountID, &item.MemberID, &item.DisplayName, &item.OriginSystem, &item.Method, &item.AmountSatang, &item.CashReceivedSatang, &item.ChangeSatang, &item.ReferenceNumber, &item.ReceivedByType, &item.ReceivedByName, &item.CreatedAt, &item.MatchTotalSatang, &item.POSTotalSatang, &item.Status, &item.VoidedAt, &item.VoidedBy); err != nil {
			return nil, 0, err
		}
		item.Lines = []billingLine{}
		items = append(items, item)
	}
	if err = rows.Err(); err != nil {
		return nil, 0, err
	}
	rows.Close()
	if !includeLines {
		return items, total, nil
	}
	if len(items) == 0 {
		return items, total, nil
	}
	ids := make([]string, 0, len(items))
	byID := make(map[string]int, len(items))
	for index := range items {
		ids = append(ids, items[index].PaymentID)
		byID[items[index].PaymentID] = index
		items[index].CanCancel = items[index].Status == "paid"
	}
	lineRows, err := a.db.QueryContext(ctx, `select a.payment_id,a.source_type,a.source_id,a.label,a.amount_thb,a.amount_satang,a.snapshot,
		exists(select 1 from pos_sales s where s.id=a.source_id and s.admin_id=$2 and s.status='paid' and s.payment_id=a.payment_id)
		from billing_payment_allocations a where a.payment_id=any($1) order by a.payment_id,a.id`, ids, adminID)
	if err != nil {
		return nil, 0, err
	}
	defer lineRows.Close()
	for lineRows.Next() {
		var paymentID string
		var eligible bool
		var line billingLine
		if err = lineRows.Scan(&paymentID, &line.SourceType, &line.SourceID, &line.Label, &line.AmountTHB, &line.AmountSatang, &line.Snapshot, &eligible); err != nil {
			return nil, 0, err
		}
		item := &items[byID[paymentID]]
		item.Lines = append(item.Lines, line)
		item.CanCancel = item.CanCancel && eligible && line.SourceType == "pos" && !strings.HasPrefix(line.SourceID, "split:")
	}
	if err = lineRows.Err(); err != nil {
		return nil, 0, err
	}
	for index := range items {
		items[index].CanCancel = items[index].CanCancel && len(items[index].Lines) > 0
	}
	return items, total, nil
}

func (a *app) writePOSPaymentHistory(w http.ResponseWriter, r *http.Request, adminID string) {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	pageSize, _ := strconv.Atoi(r.URL.Query().Get("pageSize"))
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 50
	}
	status := strings.TrimSpace(strings.ToLower(r.URL.Query().Get("status")))
	if status == "completed" {
		status = "paid"
	}
	if status == "refunded" {
		status = "void"
	}
	items, total, err := a.listBillingPaymentHistoryFiltered(r.Context(), adminID, "", r.URL.Query().Get("search"), r.URL.Query().Get("method"), status, page, pageSize)
	if err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	writeJSON(w, 200, map[string]any{"items": items, "page": page, "pageSize": pageSize, "total": total, "totalPages": max(1, (total+pageSize-1)/pageSize)})
}

func (a *app) sessionPaymentHistory(ctx context.Context, state SessionState) ([]map[string]any, error) {
	var adminID string
	if err := a.db.QueryRowContext(ctx, `select coalesce(admin_id,'') from sessions where id=$1`, state.Session.ID).Scan(&adminID); err != nil {
		return nil, err
	}
	payments, _, err := a.listBillingPaymentHistory(ctx, adminID, state.Session.ID, 1, 100)
	if err != nil {
		return nil, err
	}
	items := []map[string]any{}
	for _, payment := range payments {
		items = append(items, map[string]any{"id": payment.PaymentID, "paymentId": payment.PaymentID, "playerName": payment.DisplayName, "paid": true, "amount": thbFromSatang(payment.AmountSatang), "amountThb": thbFromSatang(payment.AmountSatang), "amountSatang": payment.AmountSatang, "matchTotalSatang": payment.MatchTotalSatang, "posTotalSatang": payment.POSTotalSatang, "paymentMethod": payment.Method, "originSystem": payment.OriginSystem, "receivedByName": payment.ReceivedByName, "createdAt": payment.CreatedAt, "lines": payment.Lines})
	}
	rows, err := a.db.QueryContext(ctx, `select e.id,e.player_id,coalesce(p.name,''),e.paid,e.amount_satang,e.payment_method,to_char(e.created_at at time zone 'Asia/Bangkok','DD/MM/YYYY HH24:MI') from player_payment_events e left join players p on p.session_id=e.session_id and p.id=e.player_id where e.session_id=$1 and e.billing_payment_id is null order by e.created_at desc,e.id desc limit 100`, state.Session.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, amountSatang int64
		var playerID int
		var name, method, createdAt string
		var paid bool
		if err = rows.Scan(&id, &playerID, &name, &paid, &amountSatang, &method, &createdAt); err != nil {
			return nil, err
		}
		if name == "" {
			name = fmt.Sprintf("ผู้เล่น #%d", playerID)
		}
		items = append(items, map[string]any{"id": fmt.Sprintf("legacy-%d", id), "playerId": playerID, "playerName": name, "paid": paid, "amount": thbFromSatang(amountSatang), "amountThb": thbFromSatang(amountSatang), "amountSatang": amountSatang, "paymentMethod": method, "originSystem": "match", "createdAt": createdAt, "lines": []billingLine{}})
	}
	return items, rows.Err()
}

func (a *app) writeSessionPaymentEvents(w http.ResponseWriter, r *http.Request, state SessionState) {
	if compactMatchView(r) && r.URL.Query().Get("all") != "1" && r.URL.Query().Get("all") != "true" {
		page, size, offset := paginationParams(r, 20, 100)
		items, total, err := a.matchPaymentHistoryPage(r.Context(), state.Session.ID, r.URL.Query().Get("search"), page, size, offset)
		if err != nil {
			writePOSInternalError(w, r, err)
			return
		}
		writeJSON(w, 200, map[string]any{"items": items, "pagination": paginationPayload(page, size, total), "total": total, "page": page, "pageSize": size})
		return
	}
	items, err := a.sessionPaymentHistory(r.Context(), state)
	if err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	if r.URL.Query().Get("all") == "1" || r.URL.Query().Get("all") == "true" {
		writeJSON(w, 200, map[string]any{"items": items, "total": len(items), "page": 1, "pageSize": len(items)})
		return
	}
	paged, page, pageSize := paginate(items, r)
	writeJSON(w, 200, map[string]any{"items": paged, "total": len(items), "page": page, "pageSize": pageSize})
}

func (a *app) matchPaymentHistoryPage(ctx context.Context, sessionID, search string, page, size, offset int) ([]map[string]any, int, error) {
	var adminID string
	if err := a.db.QueryRowContext(ctx, `select coalesce(admin_id,'') from sessions where id=$1`, sessionID).Scan(&adminID); err != nil {
		return nil, 0, err
	}
	payments, billingTotal, err := a.listBillingPaymentHistoryPage(ctx, adminID, sessionID, search, "", "paid", page, size, false)
	if err != nil {
		return nil, 0, err
	}
	items := []map[string]any{}
	for _, payment := range payments {
		items = append(items, map[string]any{"id": payment.PaymentID, "paymentId": payment.PaymentID, "playerName": payment.DisplayName, "paid": true, "amount": thbFromSatang(payment.AmountSatang), "amountThb": thbFromSatang(payment.AmountSatang), "amountSatang": payment.AmountSatang, "matchTotalSatang": payment.MatchTotalSatang, "posTotalSatang": payment.POSTotalSatang, "paymentMethod": payment.Method, "originSystem": payment.OriginSystem, "receivedByName": payment.ReceivedByName, "createdAt": payment.CreatedAt, "lines": payment.Lines})
	}
	filter := `e.session_id=$1 and e.billing_payment_id is null and ($2='' or coalesce(p.name,'') ilike $3)`
	search = strings.TrimSpace(search)
	pattern := "%" + search + "%"
	var legacyTotal int
	if err = a.db.QueryRowContext(ctx, `select count(*) from player_payment_events e left join players p on p.session_id=e.session_id and p.id=e.player_id where `+filter, sessionID, search, pattern).Scan(&legacyTotal); err != nil {
		return nil, 0, err
	}
	if remaining := size - len(items); remaining > 0 {
		rows, err := a.db.QueryContext(ctx, `select e.id,e.player_id,coalesce(p.name,''),e.paid,e.amount_satang,e.payment_method,to_char(e.created_at at time zone 'Asia/Bangkok','DD/MM/YYYY HH24:MI') from player_payment_events e left join players p on p.session_id=e.session_id and p.id=e.player_id where `+filter+` order by e.created_at desc,e.id desc limit $4 offset $5`, sessionID, search, pattern, remaining, max(0, offset-billingTotal))
		if err != nil {
			return nil, 0, err
		}
		defer rows.Close()
		for rows.Next() {
			var id, amountSatang int64
			var playerID int
			var name, method, createdAt string
			var paid bool
			if err = rows.Scan(&id, &playerID, &name, &paid, &amountSatang, &method, &createdAt); err != nil {
				return nil, 0, err
			}
			if name == "" {
				name = fmt.Sprintf("ผู้เล่น #%d", playerID)
			}
			items = append(items, map[string]any{"id": fmt.Sprintf("legacy-%d", id), "playerId": playerID, "playerName": name, "paid": paid, "amount": thbFromSatang(amountSatang), "amountThb": thbFromSatang(amountSatang), "amountSatang": amountSatang, "paymentMethod": method, "originSystem": "match", "createdAt": createdAt, "lines": []billingLine{}})
		}
		if err = rows.Err(); err != nil {
			return nil, 0, err
		}
	}
	return items, billingTotal + legacyTotal, nil
}

func (a *app) writeMatchPaymentDetails(w http.ResponseWriter, r *http.Request, adminID, sessionID, paymentID string) {
	var allowed bool
	if err := a.db.QueryRowContext(r.Context(), `select exists(select 1 from billing_payments bp join billing_payment_allocations a on a.payment_id=bp.id where bp.id=$1 and bp.admin_id=$2 and bp.status='paid' and a.source_type='match' and split_part(a.source_id,':',1)=$3)`, paymentID, adminID, sessionID).Scan(&allowed); err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	if !allowed {
		http.NotFound(w, r)
		return
	}
	rows, err := a.db.QueryContext(r.Context(), `select source_type,source_id,label,amount_thb,amount_satang,snapshot from billing_payment_allocations where payment_id=$1 order by id`, paymentID)
	if err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	defer rows.Close()
	lines := []billingLine{}
	for rows.Next() {
		var line billingLine
		if err = rows.Scan(&line.SourceType, &line.SourceID, &line.Label, &line.AmountTHB, &line.AmountSatang, &line.Snapshot); err != nil {
			writePOSInternalError(w, r, err)
			return
		}
		lines = append(lines, line)
	}
	if err = rows.Err(); err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	writeJSON(w, 200, map[string]any{"lines": lines})
}

func (a *app) writeSessionBillingSync(w http.ResponseWriter, r *http.Request, state SessionState) {
	var adminID string
	if err := a.db.QueryRowContext(r.Context(), `select coalesce(admin_id,'') from sessions where id=$1`, state.Session.ID).Scan(&adminID); err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	players := []map[string]any{}
	cache := billingSummaryCache{states: map[string]SessionState{state.Session.ID: state}, snapshots: map[string]json.RawMessage{}}
	posEnabled := a.features(r.Context(), adminID).POSEnabled
	ids := []string{}
	seen := map[string]bool{}
	for _, player := range state.Players {
		if player.Active && player.MemberID != "" && player.BillingAccountID != "" && !seen[player.BillingAccountID] {
			ids = append(ids, player.BillingAccountID)
			seen[player.BillingAccountID] = true
		}
	}
	balances, err := a.billingAccountBalances(r.Context(), adminID, ids, posEnabled, &cache)
	if err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	calculatedAt := time.Now().UTC()
	for _, player := range state.Players {
		if !player.Active || player.MemberID == "" || player.BillingAccountID == "" {
			continue
		}
		balance, ok := balances[player.BillingAccountID]
		if !ok {
			continue
		}
		players = append(players, map[string]any{"playerId": player.ID, "memberId": player.MemberID, "billingAccountId": player.BillingAccountID, "paid": player.Paid, "matchTotalSatang": balance.Match, "posTotalSatang": balance.POS, "totalSatang": balance.Match + balance.POS, "calculatedAt": calculatedAt})
	}
	payload := map[string]any{"players": players, "version": state.Version, "serverTime": time.Now().UTC()}
	if !compactMatchView(r) {
		history, _ := a.sessionPaymentHistory(r.Context(), state)
		payload["paymentHistory"] = history
	}
	writeJSON(w, 200, payload)
}

func (a *app) settleBillingAccount(ctx context.Context, user adminUser, accountID, method string, expectedTotalSatang, cashReceivedSatang int64, referenceNumber string, includePOS bool, originSystem string) (billingSummary, error) {
	return a.settleBillingAccountWithDiscount(ctx, user, accountID, method, expectedTotalSatang, cashReceivedSatang, referenceNumber, includePOS, originSystem, "amount", 0, 0)
}

type settlementExpectation struct {
	Sources     []billingLine
	RequestID   string
	RequestHash string
}

func (a *app) settleBillingAccountWithDiscount(ctx context.Context, user adminUser, accountID, method string, expectedTotalSatang, cashReceivedSatang int64, referenceNumber string, includePOS bool, originSystem, discountType string, discountAmountSatang int64, discountRateBPS int, expectations ...settlementExpectation) (billingSummary, error) {
	if !validPaymentMethod(method) {
		return billingSummary{}, errors.New("invalid payment method")
	}
	if originSystem != "match" && originSystem != "pos" {
		return billingSummary{}, errors.New("invalid payment origin")
	}
	summary := billingSummary{}
	var expectation settlementExpectation
	if len(expectations) > 0 {
		expectation = expectations[0]
	}
	expectedSources := expectation.Sources
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return summary, err
	}
	defer tx.Rollback()
	// Match writes lock the session before replacing player rows. Use the same
	// order for combined payments so a stale Match save cannot undo a payment.
	lockedSessions := map[string]bool{}
	sessionRows, err := tx.QueryContext(ctx, `select s.id from sessions s where s.admin_id=$1 and exists(select 1 from players p join billing_accounts ba on ba.id=$2 and ba.admin_id=$1 where p.session_id=s.id and p.active and not p.paid and (p.billing_account_id=ba.id or (ba.member_id is not null and p.member_id=ba.member_id))) order by s.id for update of s`, user.ID, accountID)
	if err != nil {
		return summary, err
	}
	for sessionRows.Next() {
		var id string
		if err = sessionRows.Scan(&id); err != nil {
			sessionRows.Close()
			return summary, err
		}
		lockedSessions[id] = true
	}
	err = sessionRows.Err()
	sessionRows.Close()
	if err != nil {
		return summary, err
	}
	if _, err = tx.ExecContext(ctx, `select pg_advisory_xact_lock(hashtextextended($1,0))`, user.ID+":"+accountID); err != nil {
		return summary, err
	}
	if err = tx.QueryRowContext(ctx, `select id from billing_accounts where id=$1 and admin_id=$2 and active for update`, accountID, user.ID).Scan(&accountID); err != nil {
		return summary, err
	}
	if expectation.RequestID != "" {
		var storedHash, storedAccount, storedStatus string
		var storedResponse []byte
		err = tx.QueryRowContext(ctx, `select settlement_request_hash,coalesce(billing_account_id,''),status,settlement_response
			from billing_payments where admin_id=$1 and settlement_request_id=$2`, user.ID, expectation.RequestID).Scan(&storedHash, &storedAccount, &storedStatus, &storedResponse)
		if err == nil {
			if storedAccount != accountID || storedHash != expectation.RequestHash || storedStatus != "paid" || json.Unmarshal(storedResponse, &summary) != nil {
				return summary, errors.New("ข้อมูลการชำระเงินซ้ำไม่ตรงกับรายการเดิม")
			}
			rows, queryErr := tx.QueryContext(ctx, `select source_type,source_id,label,amount_thb,amount_satang,snapshot from billing_payment_allocations where payment_id=$1 order by id`, summary.PaymentID)
			if queryErr != nil {
				return summary, queryErr
			}
			defer rows.Close()
			summary.Lines = []billingLine{}
			for rows.Next() {
				var line billingLine
				if err = rows.Scan(&line.SourceType, &line.SourceID, &line.Label, &line.AmountTHB, &line.AmountSatang, &line.Snapshot); err != nil {
					return summary, err
				}
				summary.Lines = append(summary.Lines, line)
			}
			if err = rows.Err(); err != nil {
				return summary, err
			}
			return summary, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return summary, err
		}
	}
	if len(expectedSources) > 0 {
		summary.Lines = expectedSources
	} else {
		summary, err = a.billingSummaryForAccountWithQR(ctx, user.ID, accountID, includePOS, false)
		if err != nil {
			return summary, err
		}
		if summary.TotalSatang <= 0 {
			return summary, errors.New("ไม่มียอดค้างชำระ")
		}
	}
	lockedSources := map[string]bool{}
	for _, line := range summary.Lines {
		lockedSources[line.SourceType+":"+line.SourceID] = true
		if line.SourceType == "pos" {
			var status string
			if splitID, split := parseSplitPOSSourceID(line.SourceID); split {
				err = tx.QueryRowContext(ctx, `select sp.status from pos_sale_splits sp join pos_sales s on s.id=sp.sale_id where sp.id=$1 and s.admin_id=$2 and s.status='open' for update of sp,s`, splitID, user.ID).Scan(&status)
			} else {
				err = tx.QueryRowContext(ctx, `select status from pos_sales where id=$1 and admin_id=$2 for update`, line.SourceID, user.ID).Scan(&status)
			}
			if err != nil || status != "open" {
				return summary, errors.New("ยอด POS เปลี่ยนแปลง กรุณาลองใหม่")
			}
		} else {
			parts := strings.Split(line.SourceID, ":")
			if len(parts) != 2 || !lockedSessions[parts[0]] {
				return summary, errors.New("ยอด Match เปลี่ยนแปลง กรุณาลองใหม่")
			}
			playerID, _ := strconv.Atoi(parts[1])
			var paid bool
			if err = tx.QueryRowContext(ctx, `select paid from players where session_id=$1 and id=$2 for update`, parts[0], playerID).Scan(&paid); err != nil || paid {
				return summary, errors.New("ยอด Match เปลี่ยนแปลง กรุณาลองใหม่")
			}
		}
	}
	// Recalculate after all source rows are locked. The total shown by the browser is
	// only an optimistic snapshot; this value is authoritative for the payment.
	summary, err = a.billingSummaryForAccountWithQR(ctx, user.ID, accountID, includePOS, false)
	if err != nil {
		return summary, err
	}
	for _, line := range summary.Lines {
		if !lockedSources[line.SourceType+":"+line.SourceID] {
			return summary, errors.New("ยอดค้างชำระเปลี่ยนแปลง กรุณาลองใหม่")
		}
	}
	if summary.TotalSatang <= 0 {
		return summary, errors.New("ไม่มียอดค้างชำระ")
	}
	if len(expectedSources) > 0 {
		expected := map[string]int64{}
		for _, line := range expectedSources {
			expected[line.SourceType+":"+line.SourceID] = line.AmountSatang
		}
		if len(expected) != len(summary.Lines) {
			return summary, errors.New("ยอดค้างชำระเปลี่ยนแปลง กรุณาลองใหม่")
		}
		for _, line := range summary.Lines {
			amount, exists := expected[line.SourceType+":"+line.SourceID]
			if !exists || amount != line.AmountSatang {
				return summary, errors.New("ยอดค้างชำระเปลี่ยนแปลง กรุณาลองใหม่")
			}
		}
	}
	if discountType == "" {
		discountType = "amount"
	}
	if discountType != "amount" && discountType != "percent" || discountAmountSatang < 0 || discountRateBPS < 0 || discountRateBPS > 10000 {
		return summary, errors.New("ข้อมูลส่วนลดไม่ถูกต้อง")
	}
	requestedDiscount := discountAmountSatang
	if discountType == "percent" {
		requestedDiscount = roundDivHalfUp(summary.POSTotalSatang*int64(discountRateBPS), 10000)
	}
	if requestedDiscount > summary.POSTotalSatang {
		requestedDiscount = summary.POSTotalSatang
	}
	if requestedDiscount > 0 {
		remaining, remainingBase := requestedDiscount, summary.POSTotalSatang
		for index := range summary.Lines {
			line := &summary.Lines[index]
			if line.SourceType != "pos" || line.AmountSatang <= 0 {
				continue
			}
			allocated := remaining
			if line.AmountSatang < remainingBase {
				allocated = line.AmountSatang * requestedDiscount / summary.POSTotalSatang
			}
			if allocated > remaining {
				allocated = remaining
			}
			if allocated > line.AmountSatang {
				allocated = line.AmountSatang
			}
			if allocated == 0 {
				remainingBase -= line.AmountSatang
				continue
			}
			var saleSubtotal, saleTotal int64
			var saleVATRate int
			var salePricesIncludeTax bool
			saleID := line.SourceID
			if splitID, split := parseSplitPOSSourceID(line.SourceID); split {
				err = tx.QueryRowContext(ctx, `select s.id,s.subtotal_satang,s.total_satang,s.vat_rate_bps,s.prices_include_tax from pos_sale_splits sp join pos_sales s on s.id=sp.sale_id where sp.id=$1 and s.admin_id=$2 and sp.status='open' and s.status='open' for update of sp,s`, splitID, user.ID).Scan(&saleID, &saleSubtotal, &saleTotal, &saleVATRate, &salePricesIncludeTax)
				if err == nil {
					_, err = tx.ExecContext(ctx, `update pos_sale_splits set share_satang=greatest(0,share_satang-$2),updated_at=now() where id=$1 and status='open'`, splitID, allocated)
				}
			} else {
				err = tx.QueryRowContext(ctx, `select subtotal_satang,total_satang,vat_rate_bps,prices_include_tax from pos_sales where id=$1 and admin_id=$2 and status='open' for update`, saleID, user.ID).Scan(&saleSubtotal, &saleTotal, &saleVATRate, &salePricesIncludeTax)
			}
			if err != nil {
				return summary, err
			}
			newDiscount, newNet, newVAT, newTotal := saleTotalsAfterFinalDiscount(saleSubtotal, saleTotal, allocated, saleVATRate, salePricesIncludeTax)
			_, err = tx.ExecContext(ctx, `update pos_sales set discount_type='amount',discount_rate_bps=0,discount_satang=$3,net_before_vat_satang=$4,vat_satang=$5,total_satang=$6,total_thb=$7,updated_at=now() where id=$1 and admin_id=$2 and status='open'`, saleID, user.ID, newDiscount, newNet, newVAT, newTotal, roundedBaht(newTotal))
			if err != nil {
				return summary, err
			}
			line.AmountSatang -= allocated
			line.AmountTHB = roundedBaht(line.AmountSatang)
			remaining -= allocated
			remainingBase -= line.AmountSatang + allocated
		}
		summary.POSTotalSatang -= requestedDiscount - remaining
		summary.TotalSatang -= requestedDiscount - remaining
	}
	if expectedTotalSatang > 0 && expectedTotalSatang != summary.TotalSatang {
		return summary, errors.New("ยอดชำระเปลี่ยนแปลง กรุณาตรวจสอบยอดล่าสุด")
	}
	if method == "cash" && cashReceivedSatang < summary.TotalSatang {
		return summary, errors.New("ยอดเงินสดไม่เพียงพอ")
	}
	paymentID := "payment-" + randHex(8)
	settings, _ := a.ensurePOSSettings(ctx, user.ID)
	effective, _ := a.effectivePOSPromptPay(ctx, user.ID, settings)
	changeSatang := int64(0)
	if method == "cash" {
		changeSatang = cashReceivedSatang - summary.TotalSatang
	}
	_, err = tx.ExecContext(ctx, `insert into billing_payments (id,admin_id,billing_account_id,amount_thb,amount_satang,method,received_by,received_by_type,received_by_name,cash_received_satang,change_satang,reference_number,receiver_name,origin_system) values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`, paymentID, user.ID, accountID, roundedBaht(summary.TotalSatang), summary.TotalSatang, method, posActorID(user), posActorType(user), posActorName(user), cashReceivedSatang, changeSatang, strings.TrimSpace(referenceNumber), effective.ReceiverName, originSystem)
	if err != nil {
		return summary, err
	}
	for _, line := range summary.Lines {
		_, err = tx.ExecContext(ctx, `insert into billing_payment_allocations (payment_id,source_type,source_id,amount_thb,amount_satang,label,snapshot) values ($1,$2,$3,$4,$5,$6,$7)`, paymentID, line.SourceType, line.SourceID, line.AmountTHB, line.AmountSatang, line.Label, []byte(line.Snapshot))
		if err != nil {
			return summary, err
		}
		if line.SourceType == "pos" {
			if splitID, split := parseSplitPOSSourceID(line.SourceID); split {
				var saleID string
				err = tx.QueryRowContext(ctx, `update pos_sale_splits set status='paid',payment_id=$2,updated_at=now() where id=$1 and status='open' returning sale_id`, splitID, paymentID).Scan(&saleID)
				if err == nil {
					_, err = tx.ExecContext(ctx, `update pos_sales set status='paid',payment_id=$2,updated_at=now() where id=$1 and status='open' and not exists(select 1 from pos_sale_splits where sale_id=$1 and status='open')`, saleID, paymentID)
				}
			} else {
				_, err = tx.ExecContext(ctx, `update pos_sales set status='paid',payment_id=$2,updated_at=now() where id=$1 and status='open'`, line.SourceID, paymentID)
			}
		} else {
			parts := strings.Split(line.SourceID, ":")
			playerID, _ := strconv.Atoi(parts[1])
			_, err = tx.ExecContext(ctx, `update players set paid=true,coupon=false,settled_amount_satang=settled_amount_satang+$3 where session_id=$1 and id=$2 and not paid`, parts[0], playerID, line.AmountSatang)
			if err == nil {
				_, err = tx.ExecContext(ctx, `delete from couples where session_id=$1 and (player_a=$2 or player_b=$2)`, parts[0], playerID)
			}
			if err == nil {
				_, err = tx.ExecContext(ctx, `insert into player_payment_events (session_id,player_id,member_id,paid,amount_thb,amount_satang,payment_method,actor_id,billing_payment_id) select $1,$2,p.member_id,true,$3,$4,$5,$6,$7 from players p where p.session_id=$1 and p.id=$2`, parts[0], playerID, line.AmountTHB, line.AmountSatang, method, posActorID(user), paymentID)
			}
		}
		if err != nil {
			return summary, err
		}
	}
	allocationSources := make([]map[string]any, 0, len(summary.Lines))
	changedSessions := map[string]bool{}
	for _, line := range summary.Lines {
		allocationSources = append(allocationSources, map[string]any{"sourceType": line.SourceType, "sourceId": line.SourceID, "amountSatang": line.AmountSatang})
		if line.SourceType == "match" {
			changedSessions[strings.SplitN(line.SourceID, ":", 2)[0]] = true
		}
	}
	for id := range changedSessions {
		if _, err = tx.ExecContext(ctx, `update sessions set version=version+1,updated_at=now() where id=$1 and admin_id=$2`, id, user.ID); err != nil {
			return summary, err
		}
	}
	if err = a.insertActivityLogTx(ctx, tx, posActorType(user), posActorID(user), "settle_combined_bill", "billing_payment", paymentID, map[string]any{
		"adminId": user.ID, "billingAccountId": accountID, "amountSatang": summary.TotalSatang,
		"method": method, "originSystem": originSystem, "matchSatang": summary.MatchTotalSatang,
		"posSatang": summary.POSTotalSatang, "cashReceivedSatang": cashReceivedSatang,
		"changeSatang": changeSatang, "hasReference": strings.TrimSpace(referenceNumber) != "", "allocations": allocationSources,
	}); err != nil {
		return summary, err
	}
	summary.PaymentID = paymentID
	if expectation.RequestID != "" {
		metadata := summary
		metadata.Lines = nil
		response, encodeErr := json.Marshal(metadata)
		if encodeErr != nil {
			return summary, encodeErr
		}
		if _, err = tx.ExecContext(ctx, `update billing_payments set settlement_request_id=$2, settlement_request_hash=$3, settlement_response=$4 where id=$1 and admin_id=$5`, paymentID, expectation.RequestID, expectation.RequestHash, response, user.ID); err != nil {
			return summary, err
		}
	}
	if err = tx.Commit(); err != nil {
		return summary, err
	}
	return summary, nil
}

func posSettlementPublicError(err error) (string, bool) {
	message := err.Error()
	publicMessages := map[string]bool{
		"invalid payment method": true, "invalid payment origin": true,
		"ไม่มียอดค้างชำระ": true, "ยอด POS เปลี่ยนแปลง กรุณาลองใหม่": true,
		"invalid match reference": true, "ยอด Match เปลี่ยนแปลง กรุณาลองใหม่": true,
		"ยอดชำระเปลี่ยนแปลง กรุณาตรวจสอบยอดล่าสุด": true, "ยอดเงินสดไม่เพียงพอ": true,
		"ข้อมูลส่วนลดไม่ถูกต้อง":                  true,
		"ยอดค้างชำระเปลี่ยนแปลง กรุณาลองใหม่":     true,
		"ข้อมูลการชำระเงินซ้ำไม่ตรงกับรายการเดิม": true,
	}
	return message, publicMessages[message]
}

func writePOSSettlementError(w http.ResponseWriter, r *http.Request, summary billingSummary, err error) {
	if message, ok := posSettlementPublicError(err); ok {
		writeJSON(w, http.StatusConflict, map[string]any{"error": message, "summary": summary})
		return
	}
	writePOSInternalError(w, r, err)
}

type posSettlementInput struct {
	BillingAccountID     string        `json:"billingAccountId"`
	Method               string        `json:"method"`
	ExpectedTotal        int           `json:"expectedTotalThb"`
	ExpectedTotalSatang  int64         `json:"expectedTotalSatang"`
	CashReceivedSatang   int64         `json:"cashReceivedSatang"`
	ReferenceNumber      string        `json:"referenceNumber"`
	DiscountType         string        `json:"discountType"`
	DiscountAmountSatang int64         `json:"discountAmountSatang"`
	DiscountRateBPS      int           `json:"discountRateBps"`
	ExpectedSources      []billingLine `json:"expectedSources"`
	RequestID            string        `json:"requestId"`
}

func (a *app) executePOSSettlement(ctx context.Context, user adminUser, b posSettlementInput) (billingSummary, error) {
	if b.ExpectedTotalSatang == 0 && b.ExpectedTotal > 0 {
		b.ExpectedTotalSatang = int64(b.ExpectedTotal) * 100
	}
	raw, _ := json.Marshal(b)
	expectation := settlementExpectation{Sources: b.ExpectedSources, RequestID: strings.TrimSpace(b.RequestID), RequestHash: tokenDigest(string(raw))}
	return a.settleBillingAccountWithDiscount(ctx, user, strings.TrimSpace(b.BillingAccountID), strings.TrimSpace(b.Method), b.ExpectedTotalSatang, b.CashReceivedSatang, b.ReferenceNumber, true, "pos", strings.TrimSpace(b.DiscountType), b.DiscountAmountSatang, b.DiscountRateBPS, expectation)
}

func (a *app) handlePOSSettlement(w http.ResponseWriter, r *http.Request, user adminUser) {
	var b posSettlementInput
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&b) != nil {
		writeJSON(w, 400, map[string]string{"error": "invalid settlement"})
		return
	}
	if (b.DiscountAmountSatang > 0 || b.DiscountRateBPS > 0) && !requirePOSPermission(w, user, "discounts") {
		return
	}
	requestID := strings.TrimSpace(b.RequestID)
	if len(requestID) > 128 {
		writeJSON(w, 400, map[string]string{"error": "invalid requestId"})
		return
	}
	summary, err := a.executePOSSettlement(r.Context(), user, b)
	if err != nil {
		writePOSSettlementError(w, r, summary, err)
		return
	}
	writeJSON(w, 200, map[string]any{"status": "paid", "summary": summary})
}

// Each account commits separately so a failed bill does not undo other payments.
// Server-side sequencing avoids browser round trips and shared split/session lock races.
func (a *app) handlePOSSettlementBatch(w http.ResponseWriter, r *http.Request, user adminUser) {
	var payload struct {
		Items []posSettlementInput `json:"items"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&payload) != nil || len(payload.Items) == 0 || len(payload.Items) > 50 {
		writeJSON(w, 400, map[string]string{"error": "จำนวนบิลไม่ถูกต้อง"})
		return
	}
	accounts, requests := map[string]bool{}, map[string]bool{}
	for _, item := range payload.Items {
		accountID, requestID := strings.TrimSpace(item.BillingAccountID), strings.TrimSpace(item.RequestID)
		if accountID == "" || requestID == "" || len(requestID) > 128 || accounts[accountID] || requests[requestID] {
			writeJSON(w, 400, map[string]string{"error": "ข้อมูลบิลหรือเลขคำขอซ้ำ"})
			return
		}
		accounts[accountID], requests[requestID] = true, true
		if (item.DiscountAmountSatang > 0 || item.DiscountRateBPS > 0) && !requirePOSPermission(w, user, "discounts") {
			return
		}
	}
	results := make([]map[string]any, 0, len(payload.Items))
	for _, item := range payload.Items {
		summary, err := a.executePOSSettlement(r.Context(), user, item)
		if err != nil {
			message, ok := posSettlementPublicError(err)
			if !ok {
				message = "ไม่สามารถยืนยันผลการชำระ กรุณาลองใหม่"
			}
			results = append(results, map[string]any{"billingAccountId": item.BillingAccountID, "error": message, "retryable": !ok})
			continue
		}
		results = append(results, map[string]any{"billingAccountId": item.BillingAccountID, "summary": summary})
	}
	writeJSON(w, 200, map[string]any{"items": results})
}

func (a *app) writePOSQR(w http.ResponseWriter, r *http.Request, adminID string) {
	amountSatang, _ := strconv.ParseInt(r.URL.Query().Get("amountSatang"), 10, 64)
	if amountSatang <= 0 {
		amount, _ := strconv.Atoi(r.URL.Query().Get("amount"))
		amountSatang = int64(amount) * 100
	}
	if amountSatang <= 0 {
		writeJSON(w, 400, map[string]string{"error": "invalid amount"})
		return
	}
	settings, err := a.posCheckoutSettings(r.Context(), adminID)
	if err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	effective, source := a.effectivePOSPromptPay(r.Context(), adminID, settings)
	payload, err := promptPayPayloadSatang(effective, amountSatang)
	if err != nil {
		if err := a.db.QueryRowContext(r.Context(), `select payment_qr_image from pos_settings where admin_id=$1`, adminID).Scan(&settings.PaymentQRImage); err != nil {
			writePOSInternalError(w, r, err)
			return
		}
		if settings.PaymentQRImage != "" {
			writeJSON(w, 200, map[string]any{"promptPayPayload": "", "receiverName": effective.ReceiverName, "amountSatang": amountSatang, "source": "image", "fallbackImage": posSettingsImageURL("qr", settings.PaymentQRImage)})
			return
		}
		writeJSON(w, 409, map[string]string{"error": "ยังไม่ได้ตั้งค่า PromptPay หรือ QR สำหรับ POS"})
		return
	}
	writeJSON(w, 200, map[string]any{"promptPayPayload": payload, "receiverName": effective.ReceiverName, "amountThb": float64(amountSatang) / 100, "amountSatang": amountSatang, "source": source})
}

func (a *app) writeCombinedPlayerPaymentSummary(w http.ResponseWriter, r *http.Request, state SessionState, player Player) {
	base := playerPaymentSummary(state, player)
	var adminID string
	if err := a.db.QueryRowContext(r.Context(), `select coalesce(admin_id,'') from sessions where id=$1`, state.Session.ID).Scan(&adminID); err != nil || adminID == "" {
		writeJSON(w, http.StatusOK, base)
		return
	}
	features := a.features(r.Context(), adminID)
	if !features.POSEnabled {
		writeJSON(w, http.StatusOK, base)
		return
	}
	var accountID string
	_ = a.db.QueryRowContext(r.Context(), `select coalesce(billing_account_id,'') from players where session_id=$1 and id=$2`, state.Session.ID, player.ID).Scan(&accountID)
	if accountID == "" && player.MemberID == "" {
		writeJSON(w, http.StatusOK, base)
		return
	}
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeJSON(w, http.StatusOK, base)
		return
	}
	if accountID == "" {
		accountID, err = ensureBillingAccountTx(r.Context(), tx, adminID, "member", player.MemberID, "", "")
	}
	if err == nil {
		err = tx.Commit()
	} else {
		_ = tx.Rollback()
	}
	if err != nil {
		writeJSON(w, http.StatusOK, base)
		return
	}
	summary, err := a.billingSummaryForAccount(r.Context(), adminID, accountID, true)
	if err != nil {
		writeJSON(w, http.StatusOK, base)
		return
	}
	items := make([]PlayerPaymentItem, 0, len(summary.Lines))
	for index, line := range summary.Lines {
		label, description := billingLinePaymentLabel(line)
		items = append(items, paymentItem(fmt.Sprintf("%s-%d", line.SourceType, index), label, description, 1, line.AmountSatang, line.AmountSatang))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"playerId": player.ID, "playerName": player.Name, "sessionType": state.Session.Type,
		"paid": player.Paid, "items": items, "totalThb": thbFromSatang(summary.TotalSatang), "totalSatang": summary.TotalSatang, "matchTotalThb": thbFromSatang(summary.MatchTotalSatang), "matchTotalSatang": summary.MatchTotalSatang,
		"posTotalThb": thbFromSatang(summary.POSTotalSatang), "posTotalSatang": summary.POSTotalSatang, "billingAccountId": accountID, "posEnabled": true,
		"promptPayPayload": summary.PromptPayPayload, "receiverName": summary.ReceiverName, "calculatedAt": summary.CalculatedAt,
		"matchHistory": base.MatchHistory, "matchBreakdownItems": base.Items,
		"fullTotalThb": base.FullTotalTHB, "fullTotalSatang": base.FullTotalSatang,
		"settledAmountThb": base.SettledAmountTHB, "settledAmountSatang": base.SettledAmountSatang,
	})
}

func (a *app) settlePlayerCombinedBill(w http.ResponseWriter, r *http.Request, state SessionState, player Player) {
	user, ok := a.currentAdmin(r.Context(), r)
	if !ok {
		writeAuthFailure(w, r, adminSessionKind)
		return
	}
	var b struct {
		Method              string `json:"method"`
		ExpectedTotal       int    `json:"expectedTotalThb"`
		ExpectedTotalSatang int64  `json:"expectedTotalSatang"`
		CashReceivedSatang  int64  `json:"cashReceivedSatang"`
		ReferenceNumber     string `json:"referenceNumber"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&b) != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid settlement"})
		return
	}
	if !a.features(r.Context(), user.ID).POSEnabled {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "POS combined payment is unavailable"})
		return
	}
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	var accountID string
	_ = tx.QueryRowContext(r.Context(), `select coalesce(billing_account_id,'') from players where session_id=$1 and id=$2`, state.Session.ID, player.ID).Scan(&accountID)
	if accountID == "" && player.MemberID != "" {
		accountID, err = ensureBillingAccountTx(r.Context(), tx, user.ID, "member", player.MemberID, "", "")
	} else if accountID == "" {
		err = errors.New("billing account is unavailable")
	}
	if err == nil {
		err = tx.Commit()
	} else {
		_ = tx.Rollback()
	}
	if err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	if b.ExpectedTotalSatang == 0 {
		b.ExpectedTotalSatang = int64(b.ExpectedTotal) * 100
	}
	if b.Method == "cash" && b.CashReceivedSatang == 0 {
		b.CashReceivedSatang = b.ExpectedTotalSatang
	}
	summary, err := a.settleBillingAccount(r.Context(), user, accountID, strings.TrimSpace(b.Method), b.ExpectedTotalSatang, b.CashReceivedSatang, b.ReferenceNumber, true, "match")
	if err != nil {
		writePOSSettlementError(w, r, summary, err)
		return
	}
	nextState, err := a.loadState(r.Context(), state.Session.ID)
	if err != nil {
		writePOSInternalError(w, r, err)
		return
	}
	nextState.Session.Unlocked = true
	if compactMatchView(r) {
		writeJSON(w, http.StatusOK, map[string]any{"state": matchMutationResponse(r, nextState), "summary": summary})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"state": nextState, "summary": summary})
}
