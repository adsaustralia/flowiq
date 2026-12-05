package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type productKind struct {
	Name                 string `json:"name"`
	Quantity             int64  `json:"quantity"`
	Artwork              string `json:"artwork"`
	BackArtwork          string `json:"backArtwork,omitempty"`
	SameArtworkBothSides bool   `json:"sameArtworkBothSides,omitempty"`
}
type productCampaignLine struct {
	ProductID     string        `json:"productId"`
	MultipleKinds bool          `json:"multipleKinds"`
	Kinds         []productKind `json:"kinds"`
}
type productQuoteLine struct {
	productSpec
	Quantity        int64      `json:"quantity"`
	Cents           *int64     `json:"cents"`
	Issue           string     `json:"issue,omitempty"`
	ArtworkWarnings [][]string `json:"artworkWarnings"`
}
type productQuote struct {
	Fingerprint     string             `json:"fingerprint"`
	Lines           []productQuoteLine `json:"lines"`
	TotalCents      int64              `json:"totalCents"`
	Ready           bool               `json:"ready"`
	SubmissionReady bool               `json:"submissionReady"`
}
type productCampaign struct {
	ID                string                `json:"id"`
	Name              string                `json:"name"`
	Reference         string                `json:"reference"`
	DeliveryDate      string                `json:"deliveryDate"`
	Status            string                `json:"status"`
	Lines             []productCampaignLine `json:"lines"`
	Quote             productQuote          `json:"quote"`
	Revision          int                   `json:"revision"`
	CreatedBy         string                `json:"createdBy"`
	CreatedAt         time.Time             `json:"createdAt"`
	UpdatedAt         time.Time             `json:"updatedAt"`
	SubmissionStarted bool                  `json:"submissionStarted"`
	QuoteNo           string                `json:"quoteNo"`
	JobNos            []string              `json:"jobNos"`
}

const productCampaignFields = `id,name,reference,COALESCE(delivery_date::text,''),status,lines,quote,revision,created_by_name,created_at,updated_at,printiq_progress IS NOT NULL,quote_no,job_nos`

func scanProductCampaign(row pgx.Row) (productCampaign, error) {
	var c productCampaign
	err := row.Scan(&c.ID, &c.Name, &c.Reference, &c.DeliveryDate, &c.Status, &c.Lines, &c.Quote, &c.Revision, &c.CreatedBy, &c.CreatedAt, &c.UpdatedAt, &c.SubmissionStarted, &c.QuoteNo, &c.JobNos)
	return c, err
}

func productQuoteFor(lines []productCampaignLine, catalogue map[string]catalogueProduct, artwork map[string]productArtworkPage) (productQuote, error) {
	quote := productQuote{Lines: []productQuoteLine{}, Ready: len(lines) > 0, SubmissionReady: len(lines) > 0}
	if len(lines) > 100 {
		return quote, errors.New("A campaign can contain up to 100 products")
	}
	seen := map[string]bool{}
	for _, product := range lines {
		spec, exists := catalogue[product.ProductID]
		if !exists || seen[product.ProductID] {
			return quote, errors.New("Select each available product only once")
		}
		seen[product.ProductID] = true
		if len(product.Kinds) == 0 || len(product.Kinds) > 100 {
			return quote, errors.New("Each product needs between 1 and 100 kinds")
		}
		kinds := product.Kinds
		if !product.MultipleKinds {
			kinds = kinds[:1]
		}
		line := productQuoteLine{productSpec: spec.productSpec, ArtworkWarnings: make([][]string, len(kinds))}
		for i, kind := range kinds {
			if kind.Quantity < 1 || kind.Quantity > 1000000 || len(kind.Name) > 200 ||
				(product.MultipleKinds && strings.TrimSpace(kind.Name) == "") {
				return quote, errors.New("Enter a name and valid quantity for each active kind")
			}
			line.Quantity += kind.Quantity
			if spec.Service {
				continue
			}
			front, err := artworkSideWarnings(spec.productSpec, artwork, kind.Artwork)
			if err != nil {
				return quote, err
			}
			if kind.Artwork == "" {
				quote.Ready = false
				quote.SubmissionReady = false
			}
			if spec.Sides != "DS" {
				line.ArtworkWarnings[i] = front
				continue
			}
			for _, warning := range front {
				line.ArtworkWarnings[i] = append(line.ArtworkWarnings[i], "Front: "+warning)
			}
			if kind.SameArtworkBothSides {
				continue
			}
			if kind.BackArtwork == kind.Artwork && kind.Artwork != "" {
				quote.Ready = false
				quote.SubmissionReady = false
				line.ArtworkWarnings[i] = append(line.ArtworkWarnings[i], "Back: choose another page or use front artwork on both sides")
				continue
			}
			back, err := artworkSideWarnings(spec.productSpec, artwork, kind.BackArtwork)
			if err != nil {
				return quote, err
			}
			if kind.BackArtwork == "" {
				quote.Ready = false
				quote.SubmissionReady = false
			}
			for _, warning := range back {
				line.ArtworkWarnings[i] = append(line.ArtworkWarnings[i], "Back: "+warning)
			}
		}
		cents, err := spec.price(line.Quantity)
		if err != nil {
			quote.Ready = false
			line.Issue = err.Error()
		} else {
			if cents > 9007199254740991-quote.TotalCents {
				return quote, errors.New("Campaign price exceeds the supported range")
			}
			line.Cents = &cents
			quote.TotalCents += cents
		}
		quote.Lines = append(quote.Lines, line)
	}
	quote.Fingerprint = productQuoteFingerprint(quote)
	return quote, nil
}

func productQuoteFingerprint(quote productQuote) string {
	quote.Fingerprint = ""
	data, _ := json.Marshal(quote)
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

func artworkSideWarnings(product productSpec, artwork map[string]productArtworkPage, key string) ([]string, error) {
	if key == "" {
		return []string{"Artwork required"}, nil
	}
	page, ok := artwork[key]
	if !ok {
		return nil, errors.New("Select artwork from this campaign")
	}
	return checkProductArtwork(product, page), nil
}

func checkProductArtwork(product productSpec, page productArtworkPage) []string {
	warnings := []string{}
	if !page.TrimConfirmed {
		warnings = append(warnings, "Explicit TrimBox unconfirmed; check finished size")
	} else if !((math.Abs(page.Width-product.Width) <= 1 && math.Abs(page.Height-product.Height) <= 1) ||
		(math.Abs(page.Width-product.Height) <= 1 && math.Abs(page.Height-product.Width) <= 1)) {
		warnings = append(warnings, fmt.Sprintf("Artwork trim %.2f × %.2f mm differs from product %.2f × %.2f mm", page.Width, page.Height, product.Width, product.Height))
	}
	if page.BleedMM == nil {
		warnings = append(warnings, "Bleed unconfirmed")
	} else if *page.BleedMM < 2.99 {
		warnings = append(warnings, "BleedBox is below 3 mm on one or more edges")
	}
	return warnings
}

type productDB interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

func (a *app) productQuote(ctx context.Context, tenant, id string, lines []productCampaignLine, dbs ...productDB) (productQuote, error) {
	products, err := a.productCatalogue(ctx, tenant, dbs...)
	if err != nil {
		return productQuote{}, errors.New("Could not load catalogue prices")
	}
	byID := make(map[string]catalogueProduct, len(products))
	for _, product := range products {
		byID[product.ID] = product
	}
	files, err := a.productArtwork(ctx, tenant, id, dbs...)
	if err != nil {
		return productQuote{}, errors.New("Could not load campaign artwork")
	}
	pages := map[string]productArtworkPage{}
	for _, file := range files {
		for _, page := range file.Pages {
			pages[fmt.Sprintf("%s:%d", file.ID, page.Number)] = page
		}
	}
	return productQuoteFor(lines, byID, pages)
}

func (a *app) handleProductCampaigns(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	tenant, user := a.typeCTenant(w, r)
	if tenant == nil {
		return
	}
	ctx := r.Context()
	id := r.PathValue("campaignId")
	if id != "" {
		if _, err := uuid.Parse(id); err != nil {
			productError(w, 404, "Campaign not found")
			return
		}
	}
	pool := a.authStore.pool
	if r.Method == http.MethodGet {
		if id != "" {
			campaign, err := scanProductCampaign(pool.QueryRow(ctx, "SELECT "+productCampaignFields+" FROM type_c_product_campaigns WHERE id=$1 AND tenant_id=$2", id, tenant.ID))
			if err != nil {
				productError(w, 404, "Campaign not found")
				return
			}
			writeJSON(w, 200, map[string]any{"campaign": campaign})
			return
		}
		rows, err := pool.Query(ctx, `SELECT id,name,status,created_by_name,created_at,updated_at,
            jsonb_array_length(lines),COALESCE((quote->>'totalCents')::bigint,0),COALESCE((quote->>'ready')::bool,false)
            FROM type_c_product_campaigns WHERE tenant_id=$1 ORDER BY updated_at DESC`, tenant.ID)
		if err != nil {
			productError(w, 500, "Could not load product campaigns")
			return
		}
		defer rows.Close()
		campaigns := []map[string]any{}
		for rows.Next() {
			var id, name, status, creator string
			var created, updated time.Time
			var count int
			var cents int64
			var ready bool
			if rows.Scan(&id, &name, &status, &creator, &created, &updated, &count, &cents, &ready) != nil {
				productError(w, 500, "Could not read product campaigns")
				return
			}
			campaigns = append(campaigns, map[string]any{"id": id, "name": name, "status": status, "createdBy": creator,
				"createdAt": created, "updatedAt": updated, "itemCount": count, "totalPrice": float64(cents) / 100, "ready": ready})
		}
		if rows.Err() != nil {
			productError(w, 500, "Could not load product campaigns")
			return
		}
		writeJSON(w, 200, map[string]any{"campaigns": campaigns})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var payload struct {
		Name             string                `json:"name"`
		Reference        string                `json:"reference"`
		DeliveryDate     string                `json:"deliveryDate"`
		Lines            []productCampaignLine `json:"lines"`
		Revision         int                   `json:"revision"`
		Submit           bool                  `json:"submit"`
		QuoteFingerprint string                `json:"quoteFingerprint"`
	}
	if decodeJSONBody(r, &payload) != nil {
		productError(w, 400, "Invalid campaign")
		return
	}
	name := strings.TrimSpace(payload.Name)
	if name == "" || len(name) > 200 || len(payload.Reference) > 200 {
		productError(w, 400, "Enter a campaign name and a valid reference")
		return
	}
	if payload.DeliveryDate != "" {
		if _, err := time.Parse("2006-01-02", payload.DeliveryDate); err != nil {
			productError(w, 400, "Enter a valid delivery date")
			return
		}
	}
	if payload.Lines == nil {
		payload.Lines = []productCampaignLine{}
	}
	if id == "" && payload.Submit {
		productError(w, 400, "Save the campaign before submitting")
		return
	}
	if payload.Submit {
		a.submitTypeCProductCampaign(w, r, *tenant, *user, productCampaign{ID: id, Name: name, Reference: payload.Reference, DeliveryDate: payload.DeliveryDate, Lines: payload.Lines, Revision: payload.Revision}, payload.QuoteFingerprint)
		return
	}
	quote, err := a.productQuote(ctx, tenant.ID, id, payload.Lines)
	if err != nil {
		productError(w, 400, err.Error())
		return
	}
	var saved productCampaign
	if id == "" {
		saved, err = scanProductCampaign(pool.QueryRow(ctx, `INSERT INTO type_c_product_campaigns
            (id,tenant_id,name,reference,delivery_date,lines,quote,created_by_name)
            VALUES($1,$2,$3,$4,NULLIF($5,'')::date,$6,$7,$8) RETURNING `+productCampaignFields,
			uuid.NewString(), tenant.ID, name, payload.Reference, payload.DeliveryDate, payload.Lines, quote, user.Name))
	} else {
		saved, err = scanProductCampaign(pool.QueryRow(ctx, `UPDATE type_c_product_campaigns SET
            name=$3,reference=$4,delivery_date=NULLIF($5,'')::date,lines=$6,quote=$7,status=$8,
            revision=revision+1,updated_at=NOW() WHERE id=$1 AND tenant_id=$2 AND revision=$9 AND status='draft' AND printiq_progress IS NULL
            RETURNING `+productCampaignFields, id, tenant.ID, name, payload.Reference, payload.DeliveryDate, payload.Lines, quote, "draft", payload.Revision))
	}
	if errors.Is(err, pgx.ErrNoRows) {
		productError(w, 409, "Campaign changed or is no longer editable. Reload it and try again.")
		return
	}
	if err != nil {
		productError(w, 500, "Could not save campaign")
		return
	}
	writeJSON(w, 200, map[string]any{"campaign": saved})
}

func (a *app) handleProductQuote(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	tenant, _ := a.typeCTenant(w, r)
	if tenant == nil {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var payload struct {
		Lines []productCampaignLine `json:"lines"`
	}
	id := r.PathValue("campaignId")
	if decodeJSONBody(r, &payload) != nil {
		productError(w, 400, "Invalid quote request")
		return
	}
	if id != "" {
		if _, err := uuid.Parse(id); err != nil {
			productError(w, 404, "Campaign not found")
			return
		}
		var exists bool
		if err := a.authStore.pool.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM type_c_product_campaigns WHERE id=$1 AND tenant_id=$2)`, id, tenant.ID).Scan(&exists); err != nil || !exists {
			productError(w, 404, "Campaign not found")
			return
		}
	}
	quote, err := a.productQuote(r.Context(), tenant.ID, id, payload.Lines)
	if err != nil {
		productError(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, quote)
}
