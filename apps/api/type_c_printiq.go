package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/pdfcpu/pdfcpu/pkg/api"
)

func (o *optionService) typeCQuoteDefaults(customerCode string) (map[string]any, error) {
	filter := url.QueryEscape("Code eq '" + strings.ReplaceAll(customerCode, "'", "''") + "'")
	customers, err := o.fetchAllODataPages(o.baseURL + "/api/v1/odata/Customers?$filter=" + filter + "&$expand=Addresses,Contacts")
	if err != nil || len(customers) != 1 {
		return nil, fmt.Errorf("Could not load PrintIQ delivery defaults for customer %s", customerCode)
	}
	return typeCQuoteDefaults(customers[0])
}

func typeCQuoteDefaults(customer map[string]any) (map[string]any, error) {
	contacts, _ := customer["Contacts"].([]any)
	addresses, _ := customer["Addresses"].([]any)
	for _, raw := range contacts {
		contact, _ := raw.(map[string]any)
		if contact["Active"] != true || contact["IsDeliveryDefault"] != true || isZeroValue(contact["Id"]) {
			continue
		}
		for _, rawAddress := range addresses {
			address, _ := rawAddress.(map[string]any)
			if address["Active"] != true || isZeroValue(address["Id"]) || printIQStringValue(address["Id"]) != printIQStringValue(contact["AddressId"]) || strings.TrimSpace(printIQStringValue(address["PostCode"])) == "" {
				continue
			}
			quoteAddress := map[string]any{"AddressKey": address["Id"]}
			for source, target := range map[string]string{"Name": "AddressName", "Address1": "AddressLine1", "Address2": "AddressLine2", "Address3": "AddressLine3", "City": "City", "Country": "Country", "PostCode": "PostCode"} {
				setStringIfPresent(quoteAddress, target, printIQStringValue(address[source]))
			}
			if !isZeroValue(address["StateID"]) {
				quoteAddress["StateID"] = address["StateID"]
			}
			quoteContact := map[string]any{"ContactKey": contact["Id"]}
			for _, key := range []string{"FirstName", "Surname", "Email", "Phone", "Mobile"} {
				setStringIfPresent(quoteContact, key, printIQStringValue(contact[key]))
			}
			defaults := map[string]any{"Address": quoteAddress, "DeliveryContact": quoteContact, "QuoteContact": quoteContact}
			if manager := printIQStringValue(customer["AccountManagerId"]); manager != "" && manager != "00000000-0000-0000-0000-000000000000" {
				defaults["AccountManagerID"] = manager
			}
			return defaults, nil
		}
	}
	return nil, fmt.Errorf("Configure a default delivery contact with an active address and postcode in PrintIQ for this customer")
}

func typeCPrintIQPlan(c productCampaign, tenant TenantRecord, user AuthUser) printIQMarketPlan {
	plan := printIQMarketPlan{Market: "Type C", CalculateFreight: true, Values: orderFormValues{
		CampaignName: c.Name, CustomerReference: c.Reference, DueDate: c.DeliveryDate,
		CustomerCode: tenant.Code, CreatedByDisplayName: c.CreatedBy,
		Contact: contactDetails{FirstName: user.Name, Email: user.Email},
	}}
	for i, line := range c.Lines {
		spec := c.Quote.Lines[i]
		kinds := line.Kinds
		if !line.MultipleKinds {
			kinds = kinds[:1]
		}
		for _, kind := range kinds {
			artwork := kind.Artwork
			if spec.Service {
				artwork = ""
			} else if spec.Sides == "DS" {
				back := kind.BackArtwork
				if kind.SameArtworkBothSides {
					back = kind.Artwork
				}
				artwork += "|" + back
			}
			plan.Products = append(plan.Products, printIQSheetProduct{
				ProductCode: spec.Name, Quantity: int(kind.Quantity), SheetCode: kind.Name, ArtworkImageID: artwork,
			})
		}
	}
	return plan
}

func (a *app) typeCPrintIQArtworks(ctx context.Context, db productDB, tenant, campaign string, products []printIQSheetProduct) (map[string]*printIQArtworkUpload, error) {
	uploads := map[string]*printIQArtworkUpload{}
	dir, err := os.MkdirTemp("", "flowiq-type-c-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	for _, product := range products {
		key := product.ArtworkImageID
		if key == "" || uploads[key] != nil {
			continue
		}
		if front, back, paired := strings.Cut(key, "|"); paired {
			if _, err := a.typeCPrintIQArtworks(ctx, db, tenant, campaign, []printIQSheetProduct{{ArtworkImageID: front}, {ArtworkImageID: back}}); err != nil {
				return nil, err
			}
			pages := []io.ReadSeeker{}
			for _, side := range []string{front, back} {
				fileID, number, _ := strings.Cut(side, ":")
				page, _ := strconv.Atoi(number)
				content, err := a.readCampaignImage(ctx, fmt.Sprintf("type-c-%s-%s-page-%d.pdf", campaign, fileID, page))
				if err != nil {
					return nil, err
				}
				pages = append(pages, bytes.NewReader(content))
			}
			var merged bytes.Buffer
			if err := api.MergeRaw(pages, &merged, false, nil); err != nil {
				return nil, err
			}
			stored := fmt.Sprintf("type-c-%s-%x-front-back.pdf", campaign, sha256.Sum256([]byte(key)))
			if err := a.storeCampaignImage(ctx, stored, "application/pdf", merged.Bytes()); err != nil {
				return nil, err
			}
			artworkURL, err := a.resolvePrintIQArtworkURL(ctx, campaignPrintImage{StoredName: stored})
			if err != nil {
				return nil, err
			}
			uploads[key] = &printIQArtworkUpload{ArtworkURL: artworkURL, OverrideFileName: product.ProductCode + "-front-back"}
			continue
		}
		fileID, pageText, ok := strings.Cut(key, ":")
		page, err := strconv.Atoi(pageText)
		if !ok || err != nil || page < 1 {
			return nil, fmt.Errorf("Invalid artwork assignment")
		}
		var name string
		var pdf []byte
		err = db.QueryRow(ctx, `SELECT f.name,f.pdf FROM type_c_product_artwork f
			JOIN type_c_product_campaigns c ON c.id=f.campaign_id
			WHERE f.id::text=$1 AND c.id=$2 AND c.tenant_id=$3 AND jsonb_array_length(f.pages)>=$4`, fileID, campaign, tenant, page).Scan(&name, &pdf)
		if err != nil {
			return nil, fmt.Errorf("Assigned artwork page not found")
		}
		source := filepath.Join(dir, "source.pdf")
		if err = os.WriteFile(source, pdf, 0600); err != nil {
			return nil, err
		}
		path, err := extractSinglePDFPageFile(ctx, source, dir, page)
		if err != nil {
			return nil, err
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		stored := fmt.Sprintf("type-c-%s-%s-page-%d.pdf", campaign, fileID, page)
		if err = a.storeCampaignImage(ctx, stored, "application/pdf", content); err != nil {
			return nil, err
		}
		artworkURL, err := a.resolvePrintIQArtworkURL(ctx, campaignPrintImage{StoredName: stored})
		parsed, parseErr := url.Parse(artworkURL)
		if err != nil {
			return nil, err
		}
		if parseErr != nil || parsed.Host == "" || (parsed.Scheme != "https" && parsed.Scheme != "http") {
			return nil, fmt.Errorf("Configure public artwork storage or APP_BASE_URL before submitting to PrintIQ")
		}
		uploads[key] = &printIQArtworkUpload{ArtworkURL: artworkURL, OverrideFileName: fmt.Sprintf("%s-page-%d", strings.TrimSuffix(name, filepath.Ext(name)), page)}
	}
	return uploads, nil
}

func (a *app) submitTypeCProductCampaign(w http.ResponseWriter, r *http.Request, tenant TenantRecord, user AuthUser, input productCampaign, fingerprint string) {
	ctx := r.Context()
	conn, err := a.authStore.pool.Acquire(ctx)
	if err != nil {
		productError(w, 503, "Could not start submission")
		return
	}
	defer conn.Release()
	// A session lock spans durable checkpoints without holding a row transaction open.
	var locked bool
	if err = conn.QueryRow(ctx, `SELECT pg_try_advisory_lock(hashtextextended($1,0))`, "type-c:"+input.ID).Scan(&locked); err != nil || !locked {
		productError(w, 409, "Submission is already running. Reload the campaign shortly.")
		return
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := conn.Exec(cleanup, `SELECT pg_advisory_unlock(hashtextextended($1,0))`, "type-c:"+input.ID); err != nil {
			_ = conn.Conn().Close(cleanup)
		}
	}()
	c, err := scanProductCampaign(conn.QueryRow(ctx, "SELECT "+productCampaignFields+" FROM type_c_product_campaigns WHERE id=$1 AND tenant_id=$2", input.ID, tenant.ID))
	if err != nil {
		productError(w, 404, "Campaign not found")
		return
	}
	if c.Status == "submitted" {
		writeJSON(w, 200, map[string]any{"campaign": c})
		return
	}
	if c.Revision != input.Revision {
		productError(w, 409, "Campaign changed. Reload it and try again.")
		return
	}
	encoded, _ := json.Marshal([]any{input.Name, input.Reference, input.DeliveryDate, input.Lines, fingerprint})
	hash := fmt.Sprintf("%x", sha256.Sum256(encoded))
	journal := &printIQJournal{}
	if c.SubmissionStarted {
		var raw []byte
		err = conn.QueryRow(ctx, `SELECT printiq_progress FROM type_c_product_campaigns WHERE id=$1 AND tenant_id=$2`, c.ID, tenant.ID).Scan(&raw)
		if err != nil || json.Unmarshal(raw, journal) != nil || journal.Fingerprint != hash {
			productError(w, 409, "Submission inputs changed. Reload the saved campaign to resume.")
			return
		}
	} else {
		input.Quote, err = a.productQuote(ctx, tenant.ID, c.ID, input.Lines, conn)
		if err != nil || !input.Quote.SubmissionReady || input.DeliveryDate == "" || strings.TrimSpace(tenant.Code) == "" {
			productError(w, 400, "Complete artwork, delivery date and client code before submitting")
			return
		}
		if fingerprint == "" || input.Quote.Fingerprint != fingerprint {
			productError(w, 409, "Quote changed. Review the updated quote and submit again.")
			return
		}
		input.CreatedBy = c.CreatedBy
		plan := typeCPrintIQPlan(input, tenant, user)
		plan.QuoteDefaults, err = a.optionService.typeCQuoteDefaults(tenant.Code)
		if err != nil {
			productError(w, 400, err.Error())
			return
		}
		artworks, err := a.typeCPrintIQArtworks(ctx, conn, tenant.ID, c.ID, plan.Products)
		if err != nil {
			productError(w, 400, err.Error())
			return
		}
		journal = &printIQJournal{ID: c.ID, Fingerprint: hash, Plans: []printIQMarketPlan{plan}, CustomerCode: tenant.Code, Artworks: artworks, Steps: map[string]*printIQSavedStep{}}
		c, err = scanProductCampaign(conn.QueryRow(ctx, `UPDATE type_c_product_campaigns SET
			name=$3,reference=$4,delivery_date=$5,lines=$6,quote=$7,printiq_progress=$8
			WHERE id=$1 AND tenant_id=$2 AND revision=$9 AND status='draft' AND printiq_progress IS NULL RETURNING `+productCampaignFields,
			c.ID, tenant.ID, input.Name, input.Reference, input.DeliveryDate, input.Lines, input.Quote, journal, c.Revision))
		if err != nil {
			productError(w, 409, "Campaign changed. Reload it and try again.")
			return
		}
	}
	journal.Plans[0].Values.DueDate = c.DeliveryDate
	journal.Plans[0].Values.CreatedByDisplayName = c.CreatedBy
	journal.uncertainFailure = func(failure *printIQSubmissionFailure) bool {
		message := strings.ToLower(printIQStringValue(failure.Body["printIqMessage"]))
		return strings.Contains(message, "object reference not set") || strings.Contains(message, "nullable object must have a value")
	}
	journal.save = func() error {
		_, err := conn.Exec(ctx, `UPDATE type_c_product_campaigns SET printiq_progress=$3,updated_at=NOW() WHERE id=$1 AND tenant_id=$2`, c.ID, tenant.ID, journal)
		return err
	}
	for _, step := range journal.Steps {
		if step.State == "failed" && step.Failure != nil && journal.uncertainFailure(step.Failure) {
			step.State = "pending"
			if err := journal.save(); err != nil {
				productError(w, 503, "Could not save PrintIQ reconciliation state")
				return
			}
		}
	}
	if err := refreshTypeCPrintIQNames(ctx, conn, tenant.ID, c, journal); err != nil {
		productError(w, 409, err.Error())
		return
	}
	result, failure := a.submitPrintIQMarket(createRequestID(), &campaignRecord{ID: c.ID, TenantID: tenant.ID}, user, journal.Plans[0], journal.CustomerCode, nil, nil, journal.Artworks, journal)
	if failure != nil {
		writeJSON(w, failure.Status, failure.Body)
		return
	}
	c, err = scanProductCampaign(conn.QueryRow(ctx, `UPDATE type_c_product_campaigns SET status='submitted',quote_no=$3,job_nos=$4,
		revision=revision+1,updated_at=NOW() WHERE id=$1 AND tenant_id=$2 RETURNING `+productCampaignFields, c.ID, tenant.ID, result.QuoteNo, result.JobNos))
	if err != nil {
		productError(w, 503, "PrintIQ submission completed. Retry to save the existing quote and jobs.")
		return
	}
	writeJSON(w, 200, map[string]any{"campaign": c})
}

func refreshTypeCPrintIQNames(ctx context.Context, db productDB, tenant string, c productCampaign, journal *printIQJournal) error {
	plan := &journal.Plans[0]
	index, changed := 0, false
	for _, line := range c.Lines {
		count := len(line.Kinds)
		if !line.MultipleKinds {
			count = 1
		}
		end, failed := index+count, false
		for i := index; i < end; i++ {
			failed = failed || isPrintIQProductMappingFailure(journal.Steps[fmt.Sprintf("%s:%d", plan.Market, i)])
		}
		if !failed {
			index = end
			continue
		}
		var name string
		if err := db.QueryRow(ctx, `SELECT name FROM type_c_products WHERE id=$1 AND tenant_id=$2`, line.ProductID, tenant).Scan(&name); err != nil {
			return fmt.Errorf("Could not load the corrected product name")
		}
		for ; index < end; index++ {
			step := journal.Steps[fmt.Sprintf("%s:%d", plan.Market, index)]
			if step == nil {
				plan.Products[index].ProductCode = name
			} else if isPrintIQProductMappingFailure(step) {
				if err := step.correctProduct(plan.Values, &plan.Products[index], name); err != nil {
					return err
				}
			}
		}
		changed = true
	}
	if changed {
		return journal.save()
	}
	return nil
}
