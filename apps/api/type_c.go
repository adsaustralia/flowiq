package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"mime"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
)

type typeCStockRate struct {
	Stock          string  `json:"stock"`
	Rate           float64 `json:"rate"`
	LoadingPercent float64 `json:"loadingPercent"`
}

func (a *app) registerTypeCRoutes(mux *http.ServeMux) {
	for _, method := range []string{"GET", "PUT", "POST"} {
		mux.Handle(method+" /api/type-c/catalogue", a.withAuth(a.requireRoles(http.HandlerFunc(a.handleProductCatalogue), "super_admin")))
	}
	mux.Handle("POST /api/type-c/catalogue/test-price", a.withAuth(a.requireRoles(http.HandlerFunc(a.handleCatalogueTestPrice), "super_admin")))
	mux.Handle("GET /api/type-c/products", a.withAuth(http.HandlerFunc(a.handleProductSpecs)))
	mux.Handle("GET /api/type-c/product-campaigns", a.withAuth(http.HandlerFunc(a.handleProductCampaigns)))
	mux.Handle("POST /api/type-c/product-campaigns", a.withAuth(http.HandlerFunc(a.handleProductCampaigns)))
	mux.Handle("GET /api/type-c/product-campaigns/{campaignId}", a.withAuth(http.HandlerFunc(a.handleProductCampaigns)))
	mux.Handle("PUT /api/type-c/product-campaigns/{campaignId}", a.withAuth(http.HandlerFunc(a.handleProductCampaigns)))
	mux.Handle("POST /api/type-c/product-campaigns/quote", a.withAuth(http.HandlerFunc(a.handleProductQuote)))
	mux.Handle("POST /api/type-c/product-campaigns/{campaignId}/quote", a.withAuth(http.HandlerFunc(a.handleProductQuote)))
	mux.Handle("GET /api/type-c/product-campaigns/{campaignId}/artwork", a.withAuth(http.HandlerFunc(a.handleProductArtwork)))
	mux.Handle("POST /api/type-c/product-campaigns/{campaignId}/artwork", a.withAuth(http.HandlerFunc(a.handleProductArtwork)))
	mux.Handle("GET /api/type-c/product-campaigns/{campaignId}/artwork/{fileId}", a.withAuth(http.HandlerFunc(a.handleProductArtwork)))
	mux.Handle("GET /api/type-c/campaigns", a.withAuth(http.HandlerFunc(a.handleTypeCCampaigns)))
	mux.Handle("POST /api/type-c/campaigns", a.withAuth(http.HandlerFunc(a.handleTypeCCampaigns)))
	mux.Handle("GET /api/type-c/campaigns/{campaignId}", a.withAuth(http.HandlerFunc(a.handleTypeCCampaigns)))
	mux.Handle("PUT /api/type-c/campaigns/{campaignId}", a.withAuth(http.HandlerFunc(a.handleTypeCCampaigns)))
	mux.Handle("GET /api/type-c/rates", a.withAuth(a.requireRoles(http.HandlerFunc(a.handleTypeCRates), "super_admin")))
	mux.Handle("PUT /api/type-c/rates", a.withAuth(a.requireRoles(http.HandlerFunc(a.handleTypeCRates), "super_admin")))
	mux.Handle("DELETE /api/type-c/rates", a.withAuth(a.requireRoles(http.HandlerFunc(a.handleTypeCRates), "super_admin")))
	mux.Handle("POST /api/type-c/preview", a.withAuth(http.HandlerFunc(a.handleTypeCWorkbook)))
	mux.Handle("POST /api/type-c/export", a.withAuth(http.HandlerFunc(a.handleTypeCWorkbook)))
}

func (a *app) typeCTenant(w http.ResponseWriter, r *http.Request) (*TenantRecord, *AuthUser) {
	user, err := a.userWithManagedTenant(r)
	if err != nil || user.TenantID == nil {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "Select an authorized Type C tenant"})
		return nil, nil
	}
	tenant, err := a.authStore.getTenant(*user.TenantID)
	if err != nil || tenant.Type != "C" {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "Excel processing requires a Type C tenant"})
		return nil, nil
	}
	return tenant, user
}

func (a *app) typeCRates(r *http.Request, tenantID string) ([]typeCStockRate, error) {
	rows, err := a.authStore.pool.Query(r.Context(), "SELECT stock_name,rate,loading_percent FROM type_c_stock_rates WHERE tenant_id=$1 ORDER BY stock_name", tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	rates := []typeCStockRate{}
	for rows.Next() {
		var rate typeCStockRate
		if err := rows.Scan(&rate.Stock, &rate.Rate, &rate.LoadingPercent); err != nil {
			return nil, err
		}
		rates = append(rates, rate)
	}
	return rates, rows.Err()
}

func (a *app) handleTypeCRates(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	tenant, _ := a.typeCTenant(w, r)
	if tenant == nil {
		return
	}
	if r.Method == http.MethodGet {
		rates, err := a.typeCRates(r, tenant.ID)
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": "Unable to load stock pricing"})
			return
		}
		writeJSON(w, 200, map[string]any{"rates": rates})
		return
	}
	var payload struct {
		Stock          string   `json:"stock"`
		Rate           *float64 `json:"rate"`
		LoadingPercent *float64 `json:"loadingPercent"`
	}
	if err := decodeJSONBody(r, &payload); err != nil {
		writeJSON(w, 400, map[string]string{"error": "Invalid stock pricing"})
		return
	}
	if r.Method == http.MethodPut && (payload.Rate == nil || payload.LoadingPercent == nil) {
		writeJSON(w, 400, map[string]string{"error": "Rate and DS loading percentage are required; enter 0 explicitly when applicable"})
		return
	}
	rate := typeCStockRate{Stock: payload.Stock}
	if payload.Rate != nil {
		rate.Rate = *payload.Rate
	}
	if payload.LoadingPercent != nil {
		rate.LoadingPercent = *payload.LoadingPercent
	}
	rate.Stock = strings.TrimSpace(rate.Stock)
	key := typeCKey(rate.Stock)
	if key == "" || len(rate.Stock) > 2000 || math.IsNaN(rate.Rate) || math.IsInf(rate.Rate, 0) || rate.Rate < 0 || rate.Rate > 1e9 || math.IsNaN(rate.LoadingPercent) || math.IsInf(rate.LoadingPercent, 0) || rate.LoadingPercent < 0 || rate.LoadingPercent > 10000 {
		writeJSON(w, 400, map[string]string{"error": "Enter a stock name, a non-negative rate and a loading percentage between 0 and 10000"})
		return
	}
	var err error
	if r.Method == http.MethodDelete {
		_, err = a.authStore.pool.Exec(r.Context(), "DELETE FROM type_c_stock_rates WHERE tenant_id=$1 AND stock_key=$2", tenant.ID, key)
	} else {
		_, err = a.authStore.pool.Exec(r.Context(), `INSERT INTO type_c_stock_rates(tenant_id,stock_key,stock_name,rate,loading_percent) VALUES($1,$2,$3,$4,$5)
   ON CONFLICT(tenant_id,stock_key) DO UPDATE SET stock_name=EXCLUDED.stock_name,rate=EXCLUDED.rate,loading_percent=EXCLUDED.loading_percent,updated_at=NOW()`, tenant.ID, key, rate.Stock, rate.Rate, rate.LoadingPercent)
	}
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "Unable to save stock pricing"})
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (a *app) handleTypeCWorkbook(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	tenant, user := a.typeCTenant(w, r)
	if tenant == nil {
		return
	}
	var raw []byte
	var fileName string
	var rates []typeCStockRate
	var err error
	var preview *typeCPreview
	if id := r.URL.Query().Get("campaignId"); id != "" {
		var saved *typeCCampaign
		saved, err = a.loadTypeCCampaign(r, tenant.ID, id)
		if err != nil {
			status, message := 500, "Unable to load campaign"
			if errors.Is(err, pgx.ErrNoRows) {
				status, message = 404, "Campaign not found"
			}
			writeJSON(w, status, map[string]string{"error": message})
			return
		}
		if rev := r.URL.Query().Get("revision"); rev != "" && rev != strconv.Itoa(saved.Revision) {
			writeJSON(w, 409, map[string]string{"error": "This campaign was updated elsewhere. Reopen it before downloading."})
			return
		}
		raw, fileName = saved.Source, saved.FileName
		if strings.HasSuffix(r.URL.Path, "/export") {
			rates = saved.Rates
			preview = saved.Preview
		}
	} else {
		raw, fileName, err = readTypeCUpload(w, r)
		if err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
	}
	if preview == nil {
		rates, err = a.typeCRates(r, tenant.ID)
	}
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "Unable to load this tenant's stock pricing"})
		return
	}
	book, err := readTypeCWorkbook(raw)
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	if preview == nil {
		preview, err = book.calculate(rates)
		if err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
	}
	if strings.HasSuffix(r.URL.Path, "/preview") {
		writeJSON(w, 200, preview)
		return
	}
	if len(preview.MissingStocks) > 0 {
		writeJSON(w, 400, map[string]string{"error": "Configure missing stock rates before generating: " + strings.Join(preview.MissingStocks, "; ")})
		return
	}
	output, err := book.export(preview, rates, user.Role == "super_admin")
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": fmt.Sprintf("Unable to generate workbook: %v", err)})
		return
	}
	name := "ADS-" + strings.TrimPrefix(filepath.Base(fileName), "ADS-")
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	w.Header().Set("Cache-Control", "no-store")
	_, _ = io.Copy(w, bytes.NewReader(output))
}
