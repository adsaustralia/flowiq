package main

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestTypeCPostgresIsolation(t *testing.T) {
	databaseURL := os.Getenv("FLOWIQ_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("FLOWIQ_TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()
	base, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer base.Close()
	schema := "type_c_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, err = base.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := base.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Error(err)
		}
	}()
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	// Submission must complete without acquiring a second pool connection.
	cfg.MaxConns = 1
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	migrations, err := loadMigrationFiles("db/migrations")
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range migrations {
		data, e := os.ReadFile(m.Path)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = pool.Exec(ctx, string(data)); e != nil {
			t.Fatalf("%s: %v", m.Name, e)
		}
	}
	store := newAuthStore(pool)
	tenants := map[string]*TenantRecord{}
	for _, kind := range []string{"A", "B", "C", "C2"} {
		actual := kind
		if kind == "C2" {
			actual = "C"
		}
		tenant, e := store.createTenant("Tenant "+kind, kind, actual)
		if e != nil {
			t.Fatal(e)
		}
		tenants[kind] = tenant
	}
	for _, kind := range []string{"A", "B", "C"} {
		updated, e := store.updateTenant(tenants[kind].ID, "Renamed "+kind, kind)
		if e != nil || updated.Type != kind {
			t.Fatalf("tenant type mutated: %s %v", kind, e)
		}
	}
	api := &app{authStore: store, jwtSecret: []byte("type-c-test-only"), jwtExpiry: time.Hour}
	users := map[string]*AuthUser{}
	for _, role := range []string{"super_admin", "admin", "user"} {
		u, e := store.createUser(role, role+"@c.test", "test-password", role, &tenants["C"].ID)
		if e != nil {
			t.Fatal(e)
		}
		users[role] = u
	}
	for _, kind := range []string{"A", "B", "C2"} {
		u, e := store.createUser(kind, kind+"@c.test", "test-password", "admin", &tenants[kind].ID)
		if e != nil {
			t.Fatal(e)
		}
		users[kind] = u
	}
	request := func(who, method, url string, payload any, upload bool) *httptest.ResponseRecorder {
		var body bytes.Buffer
		contentType := "application/json"
		fields, multipartFields := payload.(map[string]string)
		pdf, pdfUpload := payload.(productTestPDF)
		if upload || multipartFields || pdfUpload {
			mw := multipart.NewWriter(&body)
			if upload {
				part, e := mw.CreateFormFile("file", "campaign.xlsx")
				if e != nil {
					t.Fatal(e)
				}
				_, _ = part.Write(typeCTestWorkbook(t))
			}
			if pdfUpload {
				part, e := mw.CreateFormFile("file", "artwork.pdf")
				if e != nil {
					t.Fatal(e)
				}
				if _, e := part.Write(pdf); e != nil {
					t.Fatal(e)
				}
			}
			for key, value := range fields {
				if err := mw.WriteField(key, value); err != nil {
					t.Fatal(err)
				}
			}
			_ = mw.Close()
			contentType = mw.FormDataContentType()
		} else if payload != nil {
			_ = json.NewEncoder(&body).Encode(payload)
		}
		req := httptest.NewRequest(method, url, &body)
		req.Header.Set("Content-Type", contentType)
		if who != "" {
			token, e := api.signAuthToken(*users[who])
			if e != nil {
				t.Fatal(e)
			}
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		api.routes().ServeHTTP(rec, req)
		return rec
	}
	t.Run("product catalogue", func(t *testing.T) { testTypeCProductCampaigns(t, api, request, tenants["C"].ID) })
	for _, who := range []string{"A", "B"} {
		for _, endpoint := range []string{"rates", "preview", "export", "campaigns"} {
			method := "GET"
			if endpoint != "rates" {
				method = "POST"
			}
			rec := request(who, method, "/api/type-c/"+endpoint, nil, false)
			if rec.Code != 403 {
				t.Fatalf("%s accessed C endpoint %s: %d", who, endpoint, rec.Code)
			}
		}
	}
	if rec := request("", "GET", "/api/type-c/rates", nil, false); rec.Code != 401 {
		t.Fatalf("unauthenticated access: %d", rec.Code)
	}
	for _, method := range []string{"GET", "PUT", "DELETE"} {
		for _, role := range []string{"user", "admin"} {
			if rec := request(role, method, "/api/type-c/rates?tenantId="+tenants["C"].ID, nil, false); rec.Code != 403 {
				t.Fatalf("%s accessed pricing: %d", role, rec.Code)
			}
		}
	}
	rate := typeCStockRate{Stock: "Ferrous\nSquare cut", Rate: 13, LoadingPercent: 20}
	if rec := request("super_admin", "PUT", "/api/type-c/rates?tenantId="+tenants["C"].ID, rate, false); rec.Code != 200 {
		t.Fatal(rec.Body.String())
	}
	for _, payload := range []any{map[string]any{"stock": "Missing price"}, map[string]any{"stock": "Missing loading", "rate": 13}} {
		if rec := request("super_admin", "PUT", "/api/type-c/rates?tenantId="+tenants["C"].ID, payload, false); rec.Code != 400 {
			t.Fatal("omitted pricing fields silently became zero")
		}
	}
	// A super admin can configure either tenant independently.
	otherRate := typeCStockRate{Stock: "Other stock", Rate: 7, LoadingPercent: 5}
	if rec := request("super_admin", "PUT", "/api/type-c/rates?tenantId="+tenants["C2"].ID, otherRate, false); rec.Code != 200 {
		t.Fatal(rec.Body.String())
	}
	if rec := request("super_admin", "GET", "/api/type-c/rates?tenantId="+tenants["C"].ID, nil, false); strings.Contains(rec.Body.String(), "Other stock") {
		t.Fatal("cross-tenant write changed another tenant's settings")
	}
	if rec := request("super_admin", "GET", "/api/type-c/rates?tenantId="+tenants["C2"].ID, nil, false); rec.Code != 200 || strings.Contains(rec.Body.String(), "Ferrous") {
		t.Fatalf("cross-tenant pricing leaked: %s", rec.Body.String())
	}
	// Spoofing a query tenant never changes the authenticated user's effective tenant.
	if rec := request("C2", "POST", "/api/type-c/export?tenantId="+tenants["C"].ID, nil, true); rec.Code != 400 {
		t.Fatalf("other tenant used configured pricing: %d %s", rec.Code, rec.Body.String())
	}
	if rec := request("user", "POST", "/api/type-c/preview", nil, true); rec.Code != 200 || !strings.Contains(rec.Body.String(), "187.2") {
		t.Fatalf("preview: %d %s", rec.Code, rec.Body.String())
	}
	for _, role := range []string{"admin", "user", "super_admin"} {
		url := "/api/type-c/export"
		if role == "super_admin" {
			url += "?tenantId=" + tenants["C"].ID
		}
		rec := request(role, "POST", url, nil, true)
		if rec.Code != 200 {
			t.Fatalf("%s export: %d %s", role, rec.Code, rec.Body.String())
		}
		book, e := readTypeCWorkbook(rec.Body.Bytes())
		if e != nil {
			t.Fatal(e)
		}
		expected := 2
		if role == "super_admin" {
			expected = 3
		}
		if len(book.sheets) != expected {
			t.Fatalf("%s sheet permissions: %d", role, len(book.sheets))
		}
	}
	// C tenants cannot enter Type B's order API.
	if rec := request("admin", "GET", "/api/orders", nil, false); rec.Code != 403 {
		t.Fatalf("C accessed Type B orders: %d", rec.Code)
	}
	if rec := request("super_admin", "PUT", "/api/type-c/rates?tenantId="+tenants["C"].ID, typeCStockRate{Stock: "Bad", Rate: -1}, false); rec.Code != 400 {
		t.Fatal("negative rate accepted")
	}
	if rec := request("super_admin", "GET", "/api/type-c/rates", nil, false); rec.Code != 403 {
		t.Fatal("super admin pricing without selected tenant accepted")
	}

	// Saved workbooks survive a new request and retain their applied pricing.
	created := request("user", "POST", "/api/type-c/campaigns", map[string]string{"name": "Saved campaign"}, true)
	if created.Code != 201 {
		t.Fatalf("save campaign: %d %s", created.Code, created.Body.String())
	}
	var result struct {
		Campaign typeCCampaign `json:"campaign"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	campaignID := result.Campaign.ID
	if campaignID == "" || !result.Campaign.Ready || result.Campaign.ItemCount != 2 || result.Campaign.Revision != 1 {
		t.Fatalf("saved metadata: %+v", result.Campaign)
	}
	if strings.Contains(created.Body.String(), "rates_snapshot") || strings.Contains(created.Body.String(), "source_workbook") || strings.Contains(created.Body.String(), "loadingPercent") {
		t.Fatal("saved response exposed source/pricing data")
	}
	if rec := request("user", "GET", "/api/type-c/campaigns", nil, false); rec.Code != 200 || !strings.Contains(rec.Body.String(), campaignID) {
		t.Fatalf("dashboard: %s", rec.Body.String())
	}
	if rec := request("user", "GET", "/api/type-c/campaigns/"+campaignID, nil, false); rec.Code != 200 {
		t.Fatalf("reopen: %s", rec.Body.String())
	}
	for _, method := range []string{"GET", "PUT"} {
		if rec := request("C2", method, "/api/type-c/campaigns/"+campaignID, nil, false); rec.Code != 404 {
			t.Fatalf("cross-tenant campaign %s: %d", method, rec.Code)
		}
	}
	if rec := request("C2", "POST", "/api/type-c/export?campaignId="+campaignID, nil, false); rec.Code != 404 {
		t.Fatal("cross-tenant workbook download allowed")
	}
	if rec := request("C2", "GET", "/api/type-c/campaigns", nil, false); strings.Contains(rec.Body.String(), campaignID) {
		t.Fatal("cross-tenant dashboard leaked campaign")
	}
	if rec := request("super_admin", "PUT", "/api/type-c/rates?tenantId="+tenants["C"].ID, typeCStockRate{Stock: rate.Stock, Rate: 99, LoadingPercent: 20}, false); rec.Code != 200 {
		t.Fatal(rec.Body.String())
	}
	for _, role := range []string{"user", "super_admin"} {
		url := "/api/type-c/export?campaignId=" + campaignID + "&revision=1"
		if role == "super_admin" {
			url += "&tenantId=" + tenants["C"].ID
		}
		rec := request(role, "POST", url, nil, false)
		if rec.Code != 200 {
			t.Fatalf("saved export: %s", rec.Body.String())
		}
		book, err := readTypeCWorkbook(rec.Body.Bytes())
		if err != nil {
			t.Fatal(err)
		}
		if book.allocation["AC158"].Value != "187.2" {
			t.Fatalf("saved pricing changed after rate edit: %s", book.allocation["AC158"].Value)
		}
		expected := 2
		if role == "super_admin" {
			expected = 3
		}
		if len(book.sheets) != expected {
			t.Fatal("saved export sheet permissions incorrect")
		}
	}
	update := map[string]string{"name": "Renamed campaign", "revision": "1"}
	if rec := request("user", "PUT", "/api/type-c/campaigns/"+campaignID, update, false); rec.Code != 200 {
		t.Fatalf("update without replacement: %s", rec.Body.String())
	}
	if rec := request("user", "PUT", "/api/type-c/campaigns/"+campaignID, update, false); rec.Code != 409 {
		t.Fatal("stale campaign edit overwrote newer revision")
	}
	if rec := request("user", "POST", "/api/type-c/export?campaignId="+campaignID+"&revision=1", nil, false); rec.Code != 409 {
		t.Fatal("stale dashboard download accepted")
	}
	if rec := request("user", "POST", "/api/type-c/preview?campaignId="+campaignID, nil, false); rec.Code != 200 {
		t.Fatalf("saved preview: %s", rec.Body.String())
	}
}
