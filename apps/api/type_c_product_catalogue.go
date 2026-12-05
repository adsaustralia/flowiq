package main

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/google/uuid"
)

//go:embed type_c_fusion_catalogue.txt
var fusionCatalogue string

var catalogueSize = regexp.MustCompile(`(?i)([0-9]+(?:\.[0-9]+)?)\s*x\s*([0-9]+(?:\.[0-9]+)?)$`)
var catalogueDS = regexp.MustCompile(`(?i)\bDS\b`)
var productTierStarts = [...]int64{1, 2, 10, 50, 100, 250, 500}

type productSpec struct {
	ID      string  `json:"id"`
	Name    string  `json:"name"`
	SKU     string  `json:"sku"`
	Stock   string  `json:"stock"`
	Width   float64 `json:"width"`
	Height  float64 `json:"height"`
	Sides   string  `json:"sides"`
	Service bool    `json:"service"`
}

type productFixedBand struct {
	From  int64 `json:"from"`
	To    int64 `json:"to"`
	Cents int64 `json:"cents"`
}

type productPricing struct {
	Method          string             `json:"method"`
	RateCents       int64              `json:"rateCents"`
	MinimumQuantity int64              `json:"minimumQuantity"`
	UnitTiers       []*int64           `json:"unitTiers"`
	DiscountBP      []int64            `json:"discountBps"`
	Fixed           []productFixedBand `json:"fixed"`
}

type catalogueProduct struct {
	productSpec
	Pricing *productPricing `json:"pricing"`
}

func seedProductSpec(name string) productSpec {
	spec := productSpec{Name: name, Sides: "SS", Service: !strings.HasPrefix(name, "FL ")}
	if catalogueDS.MatchString(name) {
		spec.Sides = "DS"
	}
	if match := catalogueSize.FindStringSubmatch(name); match != nil {
		spec.Width, _ = strconv.ParseFloat(match[1], 64)
		spec.Height, _ = strconv.ParseFloat(match[2], 64)
	}
	return spec
}

func (p catalogueProduct) validate() error {
	if p.Name == "" || len(p.Name) > 240 || len(p.SKU) > 120 || len(p.Stock) > 240 || (p.Sides != "SS" && p.Sides != "DS") ||
		p.Width < 0 || p.Height < 0 || p.Width > 100000 || p.Height > 100000 ||
		(p.Service && (p.Width != 0 || p.Height != 0)) || (!p.Service && (p.Width <= 0 || p.Height <= 0)) {
		return errors.New("Enter a product name, valid finished dimensions and SS or DS")
	}
	rate := p.Pricing
	if rate == nil {
		return nil
	}
	if rate.RateCents < 0 || rate.RateCents > 100000000 || rate.MinimumQuantity < 0 || rate.MinimumQuantity > 1000000 {
		return errors.New("Enter a valid price and minimum quantity")
	}
	switch rate.Method {
	case "item":
		if len(rate.UnitTiers) != 0 && len(rate.UnitTiers) != len(productTierStarts) {
			return errors.New("Enter seven per-item tiers or leave them unset")
		}
		for _, value := range rate.UnitTiers {
			if value != nil && (*value < 0 || *value > 100000000) {
				return errors.New("Invalid per-item tier price")
			}
		}
	case "percentage":
		if len(rate.DiscountBP) != len(productTierStarts) {
			return errors.New("Enter all seven percentage tiers")
		}
		for _, value := range rate.DiscountBP {
			if value < 0 || value > 10000 {
				return errors.New("Discount must be between 0 and 100 percent")
			}
		}
	case "area":
		if p.Service {
			return errors.New("Square-metre pricing requires a finished size")
		}
	default:
		return errors.New("Select a pricing method")
	}
	if len(rate.Fixed) > 100 {
		return errors.New("Too many fixed-price bands")
	}
	for i, band := range rate.Fixed {
		if band.From < 1 || band.To < band.From || band.To > 1000000 || band.Cents < 0 || band.Cents > 100000000 {
			return errors.New("Invalid fixed-price band")
		}
		for _, prior := range rate.Fixed[:i] {
			if band.From <= prior.To && prior.From <= band.To {
				return errors.New("Fixed-price bands overlap")
			}
		}
	}
	return nil
}

func (p catalogueProduct) price(quantity int64) (int64, error) {
	if quantity <= 0 || quantity > 1000000 {
		return 0, errors.New("Enter a valid quantity")
	}
	if p.Pricing == nil {
		return 0, errors.New("Pricing is pending")
	}
	rate := p.Pricing
	if quantity < rate.MinimumQuantity {
		return 0, fmt.Errorf("Minimum quantity is %d", rate.MinimumQuantity)
	}
	for _, band := range rate.Fixed {
		if quantity >= band.From && quantity <= band.To {
			return band.Cents, nil
		}
	}
	tier := 0
	for index, start := range productTierStarts {
		if quantity >= start {
			tier = index
		}
	}
	switch rate.Method {
	case "percentage":
		return (quantity*rate.RateCents*(10000-rate.DiscountBP[tier]) + 5000) / 10000, nil
	case "area":
		cents := math.Round(p.Width * p.Height / 1000000 * float64(quantity) * float64(rate.RateCents))
		if cents > 9007199254740991 {
			return 0, errors.New("Price exceeds the supported range")
		}
		return int64(cents), nil
	default:
		unit := rate.RateCents
		if len(rate.UnitTiers) > tier && rate.UnitTiers[tier] != nil {
			unit = *rate.UnitTiers[tier]
		}
		return quantity * unit, nil
	}
}

func (a *app) productCatalogue(ctx context.Context, tenant string, dbs ...productDB) ([]catalogueProduct, error) {
	var db productDB = a.authStore.pool
	if len(dbs) > 0 {
		db = dbs[0]
	}
	rows, err := db.Query(ctx, `SELECT id,name,sku,stock,width_mm,height_mm,sides,service,pricing
        FROM type_c_products WHERE tenant_id=$1 ORDER BY name`, tenant)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	products := []catalogueProduct{}
	for rows.Next() {
		var p catalogueProduct
		if err := rows.Scan(&p.ID, &p.Name, &p.SKU, &p.Stock, &p.Width, &p.Height, &p.Sides, &p.Service, &p.Pricing); err != nil {
			return nil, err
		}
		products = append(products, p)
	}
	return products, rows.Err()
}

func (a *app) handleProductCatalogue(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	tenant, _ := a.typeCTenant(w, r)
	if tenant == nil {
		return
	}
	ctx := r.Context()
	switch r.Method {
	case http.MethodPost:
		tx, err := a.authStore.pool.Begin(ctx)
		if err != nil {
			productError(w, 500, "Could not load the FUSION catalogue")
			return
		}
		defer tx.Rollback(ctx)
		for _, name := range strings.Split(strings.TrimSpace(fusionCatalogue), "\n") {
			p := seedProductSpec(strings.TrimSpace(name))
			_, err = tx.Exec(ctx, `INSERT INTO type_c_products (id,tenant_id,name,width_mm,height_mm,sides,service)
                VALUES ($1,$2,$3,$4,$5,$6,$7) ON CONFLICT DO NOTHING`, uuid.NewSHA1(uuid.NameSpaceOID, []byte(tenant.ID+"|"+p.Name)).String(), tenant.ID, p.Name, p.Width, p.Height, p.Sides, p.Service)
			if err != nil {
				productError(w, 500, "Could not load the FUSION catalogue")
				return
			}
		}
		if tx.Commit(ctx) != nil {
			productError(w, 500, "Could not load the FUSION catalogue")
			return
		}
	case http.MethodPut:
		r.Body = http.MaxBytesReader(w, r.Body, 128<<10)
		var p catalogueProduct
		if decodeJSONBody(r, &p) != nil {
			productError(w, 400, "Invalid product")
			return
		}
		p.Name = strings.TrimSpace(p.Name)
		p.SKU = strings.TrimSpace(p.SKU)
		p.Stock = strings.TrimSpace(p.Stock)
		if err := p.validate(); err != nil {
			productError(w, 400, err.Error())
			return
		}
		if p.ID == "" {
			p.ID = uuid.NewString()
			_, err := a.authStore.pool.Exec(ctx, `INSERT INTO type_c_products (id,tenant_id,name,sku,stock,width_mm,height_mm,sides,service,pricing)
                VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, p.ID, tenant.ID, p.Name, p.SKU, p.Stock, p.Width, p.Height, p.Sides, p.Service, p.Pricing)
			if err != nil {
				productError(w, 400, "Could not add product. Check for a duplicate name.")
				return
			}
		} else {
			if _, err := uuid.Parse(p.ID); err != nil {
				productError(w, 400, "Invalid product ID")
				return
			}
			tag, err := a.authStore.pool.Exec(ctx, `UPDATE type_c_products SET name=$3,sku=$4,stock=$5,width_mm=$6,height_mm=$7,sides=$8,service=$9,pricing=$10
                WHERE id=$1 AND tenant_id=$2`, p.ID, tenant.ID, p.Name, p.SKU, p.Stock, p.Width, p.Height, p.Sides, p.Service, p.Pricing)
			if err != nil {
				productError(w, 400, "Could not save product. Check for a duplicate name.")
				return
			}
			if tag.RowsAffected() == 0 {
				productError(w, 404, "Product not found")
				return
			}
		}
	}
	products, err := a.productCatalogue(ctx, tenant.ID)
	if err != nil {
		productError(w, 500, "Could not read the product catalogue")
		return
	}
	writeJSON(w, 200, map[string]any{"products": products})
}

func (a *app) handleProductSpecs(w http.ResponseWriter, r *http.Request) {
	tenant, _ := a.typeCTenant(w, r)
	if tenant == nil {
		return
	}
	products, err := a.productCatalogue(r.Context(), tenant.ID)
	if err != nil {
		productError(w, 500, "Could not read the product catalogue")
		return
	}
	specs := make([]productSpec, 0, len(products))
	for _, product := range products {
		specs = append(specs, product.productSpec)
	}
	writeJSON(w, 200, map[string]any{"products": specs})
}

func productError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func (a *app) handleCatalogueTestPrice(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	tenant, _ := a.typeCTenant(w, r)
	if tenant == nil {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 128<<10)
	var payload struct {
		Product  catalogueProduct `json:"product"`
		Quantity int64            `json:"quantity"`
	}
	if decodeJSONBody(r, &payload) != nil {
		productError(w, 400, "Invalid pricing test")
		return
	}
	payload.Product.Name = strings.TrimSpace(payload.Product.Name)
	if err := payload.Product.validate(); err != nil {
		productError(w, 400, err.Error())
		return
	}
	if payload.Quantity == 0 {
		writeJSON(w, 200, map[string]int64{"cents": 0})
		return
	}
	cents, err := payload.Product.price(payload.Quantity)
	if err != nil {
		productError(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, map[string]int64{"cents": cents})
}
