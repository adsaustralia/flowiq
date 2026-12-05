package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
)

type productTestPDF []byte

func TestProductPricing(t *testing.T) {
	item := catalogueProduct{productSpec: productSpec{Name: "Decal", Width: 300, Height: 300, Sides: "SS"},
		Pricing: &productPricing{Method: "item", RateCents: 500, MinimumQuantity: 1, Fixed: []productFixedBand{{1, 1, 3000}, {2, 9, 5000}, {10, 19, 8500}, {20, 29, 12000}}}}
	if err := item.validate(); err != nil {
		t.Fatal(err)
	}
	for qty, want := range map[int64]int64{1: 3000, 2: 5000, 9: 5000, 10: 8500, 19: 8500, 20: 12000, 29: 12000, 30: 15000} {
		if got, err := item.price(qty); err != nil || got != want {
			t.Fatalf("%d units: %d, %v", qty, got, err)
		}
	}
	item.Pricing.Fixed = append(item.Pricing.Fixed, productFixedBand{9, 10, 1})
	if err := item.validate(); err == nil {
		t.Fatal("accepted overlap")
	}
	item.Pricing = &productPricing{Method: "percentage", RateCents: 500, DiscountBP: []int64{0, 0, 500, 1000, 1500, 2000, 2500}}
	if got, _ := item.price(60); got != 27000 {
		t.Fatalf("percentage: %d", got)
	}
	item.Width, item.Height = 500, 1000
	item.Pricing = &productPricing{Method: "area", RateCents: 3000}
	if got, _ := item.price(12); got != 18000 {
		t.Fatalf("area: %d", got)
	}
	unit := int64(400)
	item.Pricing = &productPricing{Method: "item", RateCents: 500, MinimumQuantity: 10, UnitTiers: []*int64{nil, nil, &unit, nil, nil, nil, nil}}
	if _, err := item.price(9); err == nil {
		t.Fatal("accepted less than minimum")
	}
	if got, _ := item.price(10); got != 4000 {
		t.Fatalf("unit override: %d", got)
	}
}

func TestProductQuoteFingerprint(t *testing.T) {
	cents := int64(5000)
	quote := productQuote{Ready: true, TotalCents: cents, Lines: []productQuoteLine{{
		productSpec: productSpec{ID: "product", Name: "Decal", Width: 300, Height: 300, Sides: "SS"},
		Quantity:    8, Cents: &cents,
	}}}
	original := productQuoteFingerprint(quote)
	quote.Fingerprint = original
	if productQuoteFingerprint(quote) != original {
		t.Fatal("fingerprint depends on its own value")
	}
	quote.TotalCents++
	if productQuoteFingerprint(quote) == original {
		t.Fatal("price change did not invalidate quote")
	}
	quote.TotalCents--
	quote.Lines[0].Width++
	if productQuoteFingerprint(quote) == original {
		t.Fatal("specification change did not invalidate quote")
	}
}

func TestProductSubmissionWithoutPricing(t *testing.T) {
	product := catalogueProduct{productSpec: productSpec{ID: "p", Name: "Unpriced product", Sides: "SS"}}
	for _, assigned := range []string{"", "file:1"} {
		lines := []productCampaignLine{{ProductID: "p", Kinds: []productKind{{Quantity: 1, Artwork: assigned}}}}
		quote, err := productQuoteFor(lines, map[string]catalogueProduct{"p": product}, map[string]productArtworkPage{"file:1": {}})
		if err != nil || quote.SubmissionReady != (assigned != "") || quote.Ready || quote.Lines[0].Cents != nil {
			t.Fatalf("unpriced submission readiness is incorrect: %+v %v", quote, err)
		}
	}
}

func testTypeCProductCampaigns(t *testing.T, app *app, request func(string, string, string, any, bool) *httptest.ResponseRecorder, tenant string) {
	creates, accepts, products, failures := 0, 0, 0, 0
	rejectedName, rejectedStep, lastCode := "", "", ""
	uploads := map[string]string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == "/api/v1/odata/Customers" {
			_ = json.NewEncoder(w).Encode(map[string]any{"value": []any{map[string]any{"Contacts": []any{map[string]any{"Id": 1, "AddressId": 2, "Active": true, "IsDeliveryDefault": true}}, "Addresses": []any{map[string]any{"Id": 2, "Active": true, "PostCode": "3144"}}}}})
			return
		}
		var p map[string]any
		_ = json.NewDecoder(r.Body).Decode(&p)
		response := map[string]any{"IsError": false}
		step := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
		if step == "CreateQuoteWithDelivery" || step == "GetPrice" {
			lastCode = printIQStringValue(p["ProductCode"])
			if step == rejectedStep && lastCode == rejectedName {
				_ = json.NewEncoder(w).Encode(map[string]any{"IsError": true, "ErrorMessage": "Product code does not exist."})
				return
			}
		}
		switch step {
		case "CreateQuoteWithDelivery":
			creates++
			products = 1
			if valueAtPath(p, "Address", "AddressKey") != float64(2) || valueAtPath(p, "QuoteContact", "ContactKey") != float64(1) {
				t.Errorf("missing customer defaults: %#v", p)
			}
			if p["CustomerCode"] != "C" || p["Accept"] != "false" || p["TargetQuoteFreightPrice"] != nil {
				t.Errorf("incorrect Type C quote: %#v", p)
			}
			response["QuoteNo"], response["QQDKey"] = fmt.Sprintf("Q%d", creates), 1
		case "GetPrice":
			products++
			response["ProductKey"] = products
			response["QuoteDetails"] = map[string]any{"Products": []any{map[string]any{"ProductKey": products, "QQDKey": products}}}
		case "GetQuoteQuestions":
			response["QQDPKey"] = p["QQDKey"]
		case "SaveQuoteQuestions":
		case "AcceptQuote":
			accepts++
			jobs := []any{}
			for i := 1; i <= products; i++ {
				jobs = append(jobs, map[string]any{"JobNo": fmt.Sprintf("Q%d-J%d", creates, i)})
			}
			response["AcceptanceDetails"] = map[string]any{"Products": jobs}
		case "UploadArtworkURL":
			if failures > 0 {
				failures--
				response["IsError"], response["ErrorMessage"] = true, "Artwork rejected"
			} else {
				uploads[printIQStringValue(p["JobNo"])] = printIQStringValue(p["ArtworkUrl"])
			}
		default:
			t.Errorf("unexpected PrintIQ call: %s", r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(response)
	}))
	defer server.Close()
	app.optionService = newOptionService(server.URL, t.TempDir())
	app.optionService.setCachedLoginToken("test")
	app.logDir, app.campaignImageDir = t.TempDir(), t.TempDir()
	t.Setenv("APP_BASE_URL", "https://flowiq.test")
	const base = "/api/type-c/"
	query := "?tenantId=" + tenant
	ok := func(rec *httptest.ResponseRecorder, status int, dest any) {
		t.Helper()
		if rec.Code != status {
			t.Fatalf("response %d, want %d: %s", rec.Code, status, rec.Body.String())
		}
		if dest != nil && json.Unmarshal(rec.Body.Bytes(), dest) != nil {
			t.Fatalf("invalid response: %s", rec.Body.String())
		}
	}
	for _, role := range []string{"admin", "user"} {
		for _, method := range []string{"GET", "PUT", "POST"} {
			ok(request(role, method, base+"catalogue"+query, nil, false), 403, nil)
		}
		ok(request(role, "POST", base+"catalogue/test-price"+query, nil, false), 403, nil)
	}
	var seeded struct{ Products []catalogueProduct }
	ok(request("super_admin", "POST", base+"catalogue"+query, nil, false), 200, &seeded)
	if len(seeded.Products) != 55 {
		t.Fatalf("got %d seeded entries", len(seeded.Products))
	}
	ds, services := 0, 0
	for _, p := range seeded.Products {
		if err := p.validate(); err != nil {
			t.Fatalf("%s: %v", p.Name, err)
		}
		if p.Sides == "DS" {
			ds++
		}
		if p.Service {
			services++
		}
		if p.Pricing != nil {
			t.Fatal("seed invented a price")
		}
	}
	if ds != 15 || services != 2 {
		t.Fatalf("seeded DS=%d, services=%d", ds, services)
	}
	item := seeded.Products[0]
	item.Pricing = &productPricing{Method: "item", RateCents: 500, Fixed: []productFixedBand{{From: 1, To: 9, Cents: 5000}}}
	ok(request("super_admin", "PUT", base+"catalogue"+query, item, false), 200, nil)
	ok(request("super_admin", "POST", base+"catalogue"+query, nil, false), 200, &seeded)
	rec := request("admin", "GET", base+"products", nil, false)
	ok(rec, 200, nil)
	if strings.Contains(rec.Body.String(), "pricing") || strings.Contains(rec.Body.String(), "rateCents") {
		t.Fatal("customer received catalogue rates")
	}
	lines := []productCampaignLine{{ProductID: item.ID, MultipleKinds: true, Kinds: []productKind{{Name: "A", Quantity: 4}, {Name: "B", Quantity: 4}}}}
	var quote productQuote
	rec = request("user", "POST", base+"product-campaigns/quote", map[string]any{"lines": lines}, false)
	ok(rec, 200, &quote)
	if quote.TotalCents != 5000 || quote.Ready || quote.Lines[0].Quantity != 8 || strings.Contains(rec.Body.String(), "rateCents") {
		t.Fatalf("unexpected customer quote: %s", rec.Body.String())
	}
	draft := map[string]any{"name": "Spring Campaign", "deliveryDate": "2027-01-04", "lines": lines}
	var saved struct{ Campaign productCampaign }
	ok(request("user", "POST", base+"product-campaigns", draft, false), 200, &saved)
	route := base + "product-campaigns/" + saved.Campaign.ID
	ok(request("C2", "GET", route+query, nil, false), 404, nil)
	ok(request("C2", "GET", route+"/artwork"+query, nil, false), 404, nil)
	draft["revision"], draft["submit"] = saved.Campaign.Revision, true
	ok(request("user", "PUT", route, draft, false), 400, nil)

	t.Run("submission requires the displayed quote", func(t *testing.T) {
		var service catalogueProduct
		for _, product := range seeded.Products {
			if product.Service {
				service = product
				break
			}
		}
		service.Pricing = &productPricing{Method: "item", RateCents: 5000}
		ok(request("super_admin", "PUT", base+"catalogue"+query, service, false), 200, nil)
		serviceLines := []productCampaignLine{{ProductID: service.ID, Kinds: []productKind{{Quantity: 1}}}}
		payload := map[string]any{"name": "Quote acceptance", "deliveryDate": "2027-01-04", "lines": serviceLines}
		var created struct{ Campaign productCampaign }
		ok(request("user", "POST", base+"product-campaigns", payload, false), 200, &created)
		endpoint := base + "product-campaigns/" + created.Campaign.ID
		payload["submit"], payload["revision"] = true, created.Campaign.Revision
		ok(request("user", "PUT", endpoint, payload, false), 409, nil)
		payload["quoteFingerprint"] = created.Campaign.Quote.Fingerprint
		service.Pricing.RateCents = 7500
		ok(request("super_admin", "PUT", base+"catalogue"+query, service, false), 200, nil)
		ok(request("user", "PUT", endpoint, payload, false), 409, nil)
		var unchanged struct{ Campaign productCampaign }
		ok(request("user", "GET", endpoint, nil, false), 200, &unchanged)
		if unchanged.Campaign.Status != "draft" || unchanged.Campaign.Revision != created.Campaign.Revision || unchanged.Campaign.Quote.TotalCents != 5000 {
			t.Fatalf("rejected submission changed campaign: %+v", unchanged.Campaign)
		}
		var refreshed productQuote
		ok(request("user", "POST", endpoint+"/quote", map[string]any{"lines": serviceLines}, false), 200, &refreshed)
		payload["quoteFingerprint"] = refreshed.Fingerprint
		ok(request("user", "PUT", endpoint, payload, false), 200, &created)
		if created.Campaign.Status != "submitted" || created.Campaign.Quote.TotalCents != 7500 {
			t.Fatalf("updated quote was not submitted: %+v", created.Campaign)
		}
	})

	t.Run("submission without catalogue pricing", func(t *testing.T) {
		var catalogue struct{ Products []catalogueProduct }
		ok(request("super_admin", "PUT", base+"catalogue"+query, catalogueProduct{productSpec: productSpec{Name: "Unpriced service", Service: true, Sides: "SS"}}, false), 200, &catalogue)
		var id string
		for _, product := range catalogue.Products {
			if product.Name == "Unpriced service" {
				id = product.ID
			}
		}
		payload := map[string]any{"name": "Unpriced ADS review", "deliveryDate": "2027-01-04", "lines": []productCampaignLine{{ProductID: id, Kinds: []productKind{{Quantity: 1}}}}}
		var created struct{ Campaign productCampaign }
		ok(request("user", "POST", base+"product-campaigns", payload, false), 200, &created)
		payload["submit"], payload["revision"], payload["quoteFingerprint"] = true, created.Campaign.Revision, created.Campaign.Quote.Fingerprint
		ok(request("user", "PUT", base+"product-campaigns/"+created.Campaign.ID, payload, false), 200, &created)
		if created.Campaign.Status != "submitted" || created.Campaign.QuoteNo == "" || created.Campaign.Quote.Lines[0].Cents != nil {
			t.Fatalf("unpriced campaign was not submitted: %+v", created.Campaign)
		}
	})

	t.Run("confirmed product name correction", func(t *testing.T) {
		var service catalogueProduct
		for _, product := range seeded.Products {
			if product.Service {
				service = product
				break
			}
		}
		service.Pricing = &productPricing{Method: "item", RateCents: 7500}
		for _, step := range []string{"CreateQuoteWithDelivery", "GetPrice"} {
			serviceLines := []productCampaignLine{{ProductID: service.ID, MultipleKinds: true, Kinds: []productKind{{Name: "A", Quantity: 1}, {Name: "B", Quantity: 2}}}}
			payload := map[string]any{"name": "Corrected product", "deliveryDate": "2027-01-04", "lines": serviceLines}
			var created struct{ Campaign productCampaign }
			ok(request("user", "POST", base+"product-campaigns", payload, false), 200, &created)
			endpoint := base + "product-campaigns/" + created.Campaign.ID
			payload["submit"], payload["revision"], payload["quoteFingerprint"] = true, created.Campaign.Revision, created.Campaign.Quote.Fingerprint
			rejectedName, rejectedStep = service.Name, step
			ok(request("user", "PUT", endpoint, payload, false), 400, nil)
			beforeCreates, beforeAccepts := creates, accepts
			service.Name += " corrected"
			ok(request("super_admin", "PUT", base+"catalogue"+query, service, false), 200, nil)
			ok(request("user", "PUT", endpoint, payload, false), 200, &created)
			wantCreates := beforeCreates
			if step == "CreateQuoteWithDelivery" {
				wantCreates++
			}
			if lastCode != service.Name || creates != wantCreates || accepts != beforeAccepts+1 || len(created.Campaign.JobNos) != 2 || created.Campaign.Quote.TotalCents != 22500 {
				t.Fatalf("correction lost quote, pricing or products: %+v", created.Campaign)
			}
			ok(request("user", "PUT", endpoint, payload, false), 200, nil)
			if creates != wantCreates || accepts != beforeAccepts+1 {
				t.Fatal("repeated submission recreated quote/jobs")
			}
		}
		rejectedName, rejectedStep = "", ""
	})

	t.Run("multi-page artwork and locked quote", func(t *testing.T) {
		if _, err := exec.LookPath("pdfinfo"); err != nil {
			t.Skip("Poppler pdfinfo is unavailable")
		}
		var uploaded struct{ File productArtworkFile }
		pdf := buildProductTestPDF()
		ok(request("user", "POST", route+"/artwork", pdf, false), 201, &uploaded)
		if len(uploaded.File.Pages) != 2 || !uploaded.File.Pages[0].TrimConfirmed || uploaded.File.Pages[1].TrimConfirmed {
			t.Fatalf("bad PDF page geometry: %+v", uploaded.File.Pages)
		}
		var library struct{ Files []productArtworkFile }
		ok(request("user", "GET", route+"/artwork", nil, false), 200, &library)
		if len(library.Files) != 1 || library.Files[0].ID != uploaded.File.ID || len(library.Files[0].Pages) != 2 {
			t.Fatalf("saved artwork missing from campaign library: %+v", library.Files)
		}
		firstID := uploaded.File.ID
		ok(request("user", "POST", route+"/artwork", pdf, false), 200, &uploaded)
		if uploaded.File.ID != firstID {
			t.Fatal("duplicate PDF was saved twice")
		}
		ok(request("C2", "GET", route+"/artwork/"+uploaded.File.ID+query, nil, false), 404, nil)
		download := request("user", "GET", route+"/artwork/"+uploaded.File.ID, nil, false)
		ok(download, 200, nil)
		if !bytes.Equal(download.Body.Bytes(), pdf) {
			t.Fatal("download changed original artwork")
		}
		lines[0].Kinds[0].Artwork = firstID + ":1"
		lines[0].Kinds[1].Artwork = firstID + ":2"
		draft["lines"] = lines
		var displayed productQuote
		ok(request("user", "POST", route+"/quote", map[string]any{"lines": lines}, false), 200, &displayed)
		draft["quoteFingerprint"] = displayed.Fingerprint
		failures = 2
		ok(request("user", "PUT", route, draft, false), 400, nil)
		// A failed upload keeps completed quote/jobs and locks campaign edits.
		draft["submit"] = false
		ok(request("user", "PUT", route, draft, false), 409, nil)
		draft["submit"] = true
		beforeCreates, beforeAccepts := creates, accepts
		ok(request("user", "PUT", route, draft, false), 200, &saved)
		if creates != beforeCreates || accepts != beforeAccepts || len(uploads) != 2 || saved.Campaign.QuoteNo == "" || len(saved.Campaign.JobNos) != 2 {
			t.Fatal("resume recreated quote/jobs or lost assigned artwork")
		}
		for i, job := range saved.Campaign.JobNos {
			if !strings.Contains(uploads[job], fmt.Sprintf("-page-%d.pdf/", i+1)) {
				t.Fatalf("artwork routed to wrong job: %s -> %s", job, uploads[job])
			}
			file := request("", "GET", uploads[job], nil, false)
			ok(file, 200, nil)
			pages, err := readProductPDF(context.Background(), file.Body.Bytes())
			if err != nil || len(pages) != 1 {
				t.Fatalf("PrintIQ must receive only the assigned PDF page: %v", err)
			}
		}
		if saved.Campaign.Status != "submitted" || saved.Campaign.Quote.TotalCents != 5000 {
			t.Fatalf("bad submitted quote: %+v", saved.Campaign)
		}
		item.Pricing.Fixed[0].Cents = 7500
		ok(request("super_admin", "PUT", base+"catalogue"+query, item, false), 200, nil)
		ok(request("user", "GET", route, nil, false), 200, &saved)
		if saved.Campaign.Quote.TotalCents != 5000 {
			t.Fatal("submitted quote changed after a catalogue price edit")
		}
		draft["revision"] = saved.Campaign.Revision
		ok(request("user", "PUT", route, draft, false), 200, nil)
	})
	t.Run("double sided PrintIQ artwork", func(t *testing.T) {
		if _, err := exec.LookPath("pdfinfo"); err != nil {
			t.Skip("Poppler pdfinfo is unavailable")
		}
		item.Sides = "DS"
		ok(request("super_admin", "PUT", base+"catalogue"+query, item, false), 200, nil)
		payload := map[string]any{"name": "Double sided", "deliveryDate": "2027-01-04", "lines": []productCampaignLine{}}
		var created struct{ Campaign productCampaign }
		ok(request("user", "POST", base+"product-campaigns", payload, false), 200, &created)
		endpoint := base + "product-campaigns/" + created.Campaign.ID
		var uploaded struct{ File productArtworkFile }
		ok(request("user", "POST", endpoint+"/artwork", buildProductTestPDF(), false), 201, &uploaded)
		front, back := uploaded.File.ID+":1", uploaded.File.ID+":2"
		kinds := []productKind{{Name: "Different backs", Quantity: 1, Artwork: front, BackArtwork: back}, {Name: "Same both sides", Quantity: 1, Artwork: front, SameArtworkBothSides: true}}
		lines := []productCampaignLine{{ProductID: item.ID, MultipleKinds: true, Kinds: kinds}}
		var displayed productQuote
		ok(request("user", "POST", endpoint+"/quote", map[string]any{"lines": lines}, false), 200, &displayed)
		payload["lines"], payload["submit"], payload["revision"], payload["quoteFingerprint"] = lines, true, created.Campaign.Revision, displayed.Fingerprint
		ok(request("user", "PUT", endpoint, payload, false), 200, &created)
		for i, job := range created.Campaign.JobNos {
			file := request("", "GET", uploads[job], nil, false)
			ok(file, 200, nil)
			pages, err := readProductPDF(context.Background(), file.Body.Bytes())
			if err != nil || len(pages) != 2 || pages[0].Width < 300 || pages[0].Width > 318 {
				t.Fatalf("missing front/back artwork: %v %+v", err, pages)
			}
			if (i == 0 && pages[1].Width > 200) || (i == 1 && pages[1].Width < 299) {
				t.Fatalf("wrong back artwork for job %s: %+v", job, pages)
			}
		}
	})
}

func buildProductTestPDF() productTestPDF {
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R 4 0 R] /Count 2 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 900 900] /TrimBox [20 20 870 870] /BleedBox [10 10 880 880] /Resources << >> >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 462 640] /Resources << >> >>",
	}
	var buffer bytes.Buffer
	buffer.WriteString("%PDF-1.4\n")
	offsets := []int{0}
	for index, object := range objects {
		offsets = append(offsets, buffer.Len())
		fmt.Fprintf(&buffer, "%d 0 obj\n%s\nendobj\n", index+1, object)
	}
	xref := buffer.Len()
	fmt.Fprintf(&buffer, "xref\n0 %d\n0000000000 65535 f \n", len(offsets))
	for _, offset := range offsets[1:] {
		fmt.Fprintf(&buffer, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&buffer, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets), xref)
	return buffer.Bytes()
}

func TestDoubleSidedProductArtwork(t *testing.T) {
	product := catalogueProduct{productSpec: productSpec{ID: "p", Name: "Sign", Width: 300, Height: 300, Sides: "DS"},
		Pricing: &productPricing{Method: "item", RateCents: 500}}
	good := productArtworkPage{Width: 300, Height: 300, TrimConfirmed: true}
	pages := map[string]productArtworkPage{"file:1": good, "file:2": good}
	for _, tc := range []struct {
		name, front, back string
		same, ready       bool
	}{
		{"missing back", "file:1", "", false, false},
		{"missing front", "", "file:2", false, false},
		{"two pages", "file:1", "file:2", false, true},
		{"duplicate without explicit reuse", "file:1", "file:1", false, false},
		{"explicit reuse", "file:1", "", true, true},
		{"reuse still requires front", "", "", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lines := []productCampaignLine{{ProductID: "p", Kinds: []productKind{{Quantity: 1, Artwork: tc.front, BackArtwork: tc.back, SameArtworkBothSides: tc.same}}}}
			quote, err := productQuoteFor(lines, map[string]catalogueProduct{"p": product}, pages)
			if err != nil || quote.Ready != tc.ready || quote.SubmissionReady != tc.ready {
				t.Fatalf("ready=%v error=%v, want ready=%v", quote.Ready, err, tc.ready)
			}
		})
	}
	lines := []productCampaignLine{{ProductID: "p", Kinds: []productKind{{Quantity: 1, Artwork: "file:1", BackArtwork: "other:1"}}}}
	if _, err := productQuoteFor(lines, map[string]catalogueProduct{"p": product}, pages); err == nil {
		t.Fatal("accepted a back page outside this campaign")
	}
	product.Sides = "SS"
	lines[0].Kinds[0].BackArtwork = ""
	if quote, err := productQuoteFor(lines, map[string]catalogueProduct{"p": product}, pages); err != nil || !quote.Ready {
		t.Fatalf("single-sided quote must require only one page: %v", err)
	}
}
