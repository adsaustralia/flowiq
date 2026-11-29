package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type typeCCampaign struct {
	ID         string           `json:"id"`
	Name       string           `json:"name"`
	FileName   string           `json:"fileName"`
	CreatedBy  string           `json:"createdBy"`
	CreatedAt  time.Time        `json:"createdAt"`
	UpdatedAt  time.Time        `json:"updatedAt"`
	Revision   int              `json:"revision"`
	ItemCount  int              `json:"itemCount"`
	TotalPrice float64          `json:"totalPrice"`
	Ready      bool             `json:"ready"`
	Preview    *typeCPreview    `json:"preview,omitempty"`
	Source     []byte           `json:"-"`
	Rates      []typeCStockRate `json:"-"`
}

const typeCCampaignColumns = `id,name,file_name,created_by_name,created_at,updated_at,revision,
 jsonb_array_length(preview->'lines'),(preview->>'totalPrice')::double precision,
 jsonb_array_length(preview->'missingStocks')=0`

func (a *app) loadTypeCCampaign(r *http.Request, tenantID, id string) (*typeCCampaign, error) {
	if _, err := uuid.Parse(id); err != nil {
		return nil, pgx.ErrNoRows
	}
	var c typeCCampaign
	var preview, rates []byte
	err := a.authStore.pool.QueryRow(r.Context(), "SELECT "+typeCCampaignColumns+",preview,rates_snapshot,source_workbook FROM type_c_campaigns WHERE tenant_id=$1 AND id=$2", tenantID, id).Scan(
		&c.ID, &c.Name, &c.FileName, &c.CreatedBy, &c.CreatedAt, &c.UpdatedAt, &c.Revision, &c.ItemCount, &c.TotalPrice, &c.Ready, &preview, &rates, &c.Source)
	if err != nil {
		return nil, err
	}
	if err = json.Unmarshal(preview, &c.Preview); err != nil {
		return nil, err
	}
	if err = json.Unmarshal(rates, &c.Rates); err != nil {
		return nil, err
	}
	return &c, nil
}

func (a *app) handleTypeCCampaigns(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	tenant, user := a.typeCTenant(w, r)
	if tenant == nil {
		return
	}
	id := r.PathValue("campaignId")
	if r.Method == http.MethodGet && id == "" {
		rows, err := a.authStore.pool.Query(r.Context(), "SELECT "+typeCCampaignColumns+" FROM type_c_campaigns WHERE tenant_id=$1 ORDER BY updated_at DESC,id", tenant.ID)
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": "Unable to load campaigns"})
			return
		}
		defer rows.Close()
		campaigns := []typeCCampaign{}
		for rows.Next() {
			var c typeCCampaign
			if err = rows.Scan(&c.ID, &c.Name, &c.FileName, &c.CreatedBy, &c.CreatedAt, &c.UpdatedAt, &c.Revision, &c.ItemCount, &c.TotalPrice, &c.Ready); err != nil {
				writeJSON(w, 500, map[string]string{"error": "Unable to read campaigns"})
				return
			}
			campaigns = append(campaigns, c)
		}
		if rows.Err() != nil {
			writeJSON(w, 500, map[string]string{"error": "Unable to read campaigns"})
			return
		}
		writeJSON(w, 200, map[string]any{"campaigns": campaigns})
		return
	}
	var previous *typeCCampaign
	if id != "" {
		var err error
		previous, err = a.loadTypeCCampaign(r, tenant.ID, id)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				writeJSON(w, 404, map[string]string{"error": "Campaign not found"})
			} else {
				writeJSON(w, 500, map[string]string{"error": "Unable to load campaign"})
			}
			return
		}
		if r.Method == http.MethodGet {
			writeJSON(w, 200, map[string]any{"campaign": previous})
			return
		}
	}
	raw, fileName, err := readTypeCUpload(w, r)
	if errors.Is(err, http.ErrMissingFile) && previous != nil {
		raw = previous.Source
		fileName = previous.FileName
		err = nil
	}
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	name := strings.TrimSpace(r.FormValue("name"))
	if name == "" || len(name) > 200 {
		writeJSON(w, 400, map[string]string{"error": "Enter a campaign name up to 200 characters"})
		return
	}
	revision, _ := strconv.Atoi(r.FormValue("revision"))
	if previous != nil && revision != previous.Revision {
		writeJSON(w, 409, map[string]string{"error": "This campaign was updated elsewhere. Reopen it before saving."})
		return
	}
	book, err := readTypeCWorkbook(raw)
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	rates, err := a.typeCRates(r, tenant.ID)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "Unable to load stock pricing"})
		return
	}
	preview, err := book.calculate(rates)
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	previewJSON, err := json.Marshal(preview)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "Unable to save calculation"})
		return
	}
	ratesJSON, err := json.Marshal(rates)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "Unable to save pricing snapshot"})
		return
	}
	if previous == nil {
		id = uuid.NewString()
		_, err = a.authStore.pool.Exec(r.Context(), `INSERT INTO type_c_campaigns(id,tenant_id,name,file_name,source_workbook,preview,rates_snapshot,created_by,created_by_name)
   VALUES($1,$2,$3,$4,$5,$6::jsonb,$7::jsonb,$8,$9)`, id, tenant.ID, name, fileName, raw, previewJSON, ratesJSON, user.ID, user.Name)
	} else {
		tag, updateErr := a.authStore.pool.Exec(r.Context(), `UPDATE type_c_campaigns SET name=$3,file_name=$4,source_workbook=$5,preview=$6::jsonb,rates_snapshot=$7::jsonb,revision=revision+1,updated_at=NOW() WHERE tenant_id=$1 AND id=$2 AND revision=$8`, tenant.ID, id, name, fileName, raw, previewJSON, ratesJSON, revision)
		err = updateErr
		if err == nil && tag.RowsAffected() == 0 {
			writeJSON(w, 409, map[string]string{"error": "This campaign was updated elsewhere. Reopen it before saving."})
			return
		}
	}
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "Unable to save campaign"})
		return
	}
	saved, err := a.loadTypeCCampaign(r, tenant.ID, id)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "Campaign saved but could not be reloaded. Refresh the dashboard."})
		return
	}
	status := http.StatusOK
	if previous == nil {
		status = http.StatusCreated
	}
	writeJSON(w, status, map[string]any{"campaign": saved})
}

// Used by new uploads and optional workbook replacements on saved campaigns.
func readTypeCUpload(w http.ResponseWriter, r *http.Request) ([]byte, string, error) {
	r.Body = http.MaxBytesReader(w, r.Body, 21<<20)
	if err := r.ParseMultipartForm(20 << 20); err != nil {
		return nil, "", fmt.Errorf("Upload an .xlsx workbook up to 20 MB")
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		return nil, "", err
	}
	defer file.Close()
	name := filepath.Base(strings.ReplaceAll(header.Filename, "\\", "/"))
	if !strings.EqualFold(filepath.Ext(name), ".xlsx") || len(name) > 500 {
		return nil, "", fmt.Errorf("Choose an .xlsx workbook with a file name up to 500 characters")
	}
	raw, err := io.ReadAll(io.LimitReader(file, (20<<20)+1))
	if err != nil || len(raw) > 20<<20 {
		return nil, "", fmt.Errorf("Workbook exceeds the 20 MB limit")
	}
	return raw, name, nil
}
