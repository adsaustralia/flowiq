package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"math"
	"mime"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const maxProductPDF = 20 << 20
const maxProductPages = 100

type productArtworkPage struct {
	Number        int      `json:"number"`
	Width         float64  `json:"width"`
	Height        float64  `json:"height"`
	TrimConfirmed bool     `json:"trimConfirmed"`
	BleedMM       *float64 `json:"bleedMm"`
}

type productArtworkFile struct {
	ID    string               `json:"id"`
	Name  string               `json:"name"`
	Pages []productArtworkPage `json:"pages"`
}

var productBoxPattern = regexp.MustCompile(`(?m)^Page\s+([0-9]+)\s+(CropBox|TrimBox|BleedBox):\s+(-?[0-9.]+)\s+(-?[0-9.]+)\s+(-?[0-9.]+)\s+(-?[0-9.]+)\s*$`)

func parseProductBoxes(output []byte, count int) ([]productArtworkPage, error) {
	type coordinates [4]float64
	byPage := make([]map[string]coordinates, count)
	for _, match := range productBoxPattern.FindAllSubmatch(output, -1) {
		index, _ := strconv.Atoi(string(match[1]))
		if index < 1 || index > count {
			continue
		}
		if byPage[index-1] == nil {
			byPage[index-1] = map[string]coordinates{}
		}
		var coords coordinates
		for i := range coords {
			coords[i], _ = strconv.ParseFloat(string(match[3+i]), 64)
		}
		byPage[index-1][string(match[2])] = coords
	}
	pages := make([]productArtworkPage, count)
	const mm = 25.4 / 72
	for index, boxes := range byPage {
		crop, hasCrop := boxes["CropBox"]
		trim, hasTrim := boxes["TrimBox"]
		if !hasCrop || !hasTrim || trim[2] <= trim[0] || trim[3] <= trim[1] {
			return nil, errors.New("Could not read PDF page boxes")
		}
		// Poppler reports the CropBox as the fallback when TrimBox is absent.
		// Equal boxes cannot prove that a separate TrimBox was supplied.
		page := productArtworkPage{Number: index + 1, Width: (trim[2] - trim[0]) * mm, Height: (trim[3] - trim[1]) * mm, TrimConfirmed: crop != trim}
		if bleed, ok := boxes["BleedBox"]; ok && page.TrimConfirmed {
			edge := math.Min(math.Min(trim[0]-bleed[0], trim[1]-bleed[1]), math.Min(bleed[2]-trim[2], bleed[3]-trim[3])) * mm
			page.BleedMM = &edge
		}
		pages[index] = page
	}
	return pages, nil
}

func readProductPDF(ctx context.Context, pdf []byte) ([]productArtworkPage, error) {
	if _, err := exec.LookPath("pdfinfo"); err != nil {
		return nil, errors.New("PDF processing is unavailable on the server")
	}
	file, err := os.CreateTemp("", "flowiq-product-*.pdf")
	if err != nil {
		return nil, err
	}
	defer os.Remove(file.Name())
	_, writeErr := file.Write(pdf)
	closeErr := file.Close()
	if writeErr != nil {
		return nil, writeErr
	}
	if closeErr != nil {
		return nil, closeErr
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	count, err := pdfPageCount(ctx, file.Name())
	if err != nil {
		return nil, errors.New("Could not open this PDF. Check that it is valid and unlocked")
	}
	if count > maxProductPages {
		return nil, fmt.Errorf("PDF exceeds the %d-page limit", maxProductPages)
	}
	cmd := exec.CommandContext(ctx, "pdfinfo", "-f", "1", "-l", strconv.Itoa(count), "-box", file.Name())
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	output, err := cmd.Output()
	if err != nil {
		return nil, errors.New("Could not read PDF page geometry")
	}
	return parseProductBoxes(output, count)
}

func (a *app) productArtwork(ctx context.Context, tenant, id string, dbs ...productDB) ([]productArtworkFile, error) {
	files := []productArtworkFile{}
	if id == "" {
		return files, nil
	}
	var db productDB = a.authStore.pool
	if len(dbs) > 0 {
		db = dbs[0]
	}
	rows, err := db.Query(ctx, `SELECT f.id,f.name,f.pages FROM type_c_product_artwork f
        JOIN type_c_product_campaigns c ON c.id=f.campaign_id WHERE c.id=$1 AND c.tenant_id=$2 ORDER BY f.created_at,f.id`, id, tenant)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var file productArtworkFile
		if err := rows.Scan(&file.ID, &file.Name, &file.Pages); err != nil {
			return nil, err
		}
		files = append(files, file)
	}
	return files, rows.Err()
}

func (a *app) handleProductArtwork(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	tenant, _ := a.typeCTenant(w, r)
	if tenant == nil {
		return
	}
	ctx := r.Context()
	id := r.PathValue("campaignId")
	if _, err := uuid.Parse(id); err != nil {
		productError(w, 404, "Campaign not found")
		return
	}
	pool := a.authStore.pool
	var status string
	if err := pool.QueryRow(ctx, `SELECT status FROM type_c_product_campaigns WHERE id=$1 AND tenant_id=$2`, id, tenant.ID).Scan(&status); err != nil {
		productError(w, 404, "Campaign not found")
		return
	}
	if r.Method == http.MethodGet {
		if fileID := r.PathValue("fileId"); fileID != "" {
			if _, err := uuid.Parse(fileID); err != nil {
				productError(w, 404, "Artwork not found")
				return
			}
			var name string
			var pdf []byte
			if err := pool.QueryRow(ctx, `SELECT name,pdf FROM type_c_product_artwork WHERE id=$1 AND campaign_id=$2`, fileID, id).Scan(&name, &pdf); err != nil {
				productError(w, 404, "Artwork not found")
				return
			}
			w.Header().Set("Content-Type", "application/pdf")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
			_, _ = w.Write(pdf)
			return
		}
		files, err := a.productArtwork(ctx, tenant.ID, id)
		if err != nil {
			productError(w, 500, "Could not load artwork")
			return
		}
		writeJSON(w, 200, map[string]any{"files": files})
		return
	}
	if status != "draft" {
		productError(w, 409, "Submitted campaigns cannot be edited")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxProductPDF+(64<<10))
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		productError(w, 400, "Choose a PDF up to 20 MB")
		return
	}
	defer r.MultipartForm.RemoveAll()
	source, header, err := r.FormFile("file")
	if err != nil {
		productError(w, 400, "Choose a PDF")
		return
	}
	defer source.Close()
	name := filepath.Base(strings.ReplaceAll(header.Filename, "\\", "/"))
	pdf, err := io.ReadAll(io.LimitReader(source, maxProductPDF+1))
	if err != nil || len(pdf) > maxProductPDF || len(name) > 240 || !strings.EqualFold(filepath.Ext(name), ".pdf") || !strings.HasPrefix(string(pdf[:min(len(pdf), 5)]), "%PDF-") {
		productError(w, 400, "Choose a valid PDF up to 20 MB")
		return
	}
	pages, err := readProductPDF(ctx, pdf)
	if err != nil {
		productError(w, 400, err.Error())
		return
	}
	hash := sha256.Sum256(pdf)
	tx, err := pool.Begin(ctx)
	if err != nil {
		productError(w, 500, "Could not save artwork")
		return
	}
	defer tx.Rollback(ctx)
	if err := tx.QueryRow(ctx, `SELECT status FROM type_c_product_campaigns WHERE id=$1 AND tenant_id=$2 AND printiq_progress IS NULL FOR UPDATE`, id, tenant.ID).Scan(&status); err != nil || status != "draft" {
		productError(w, 409, "Campaign is no longer editable")
		return
	}
	var existing productArtworkFile
	err = tx.QueryRow(ctx, `SELECT id,name,pages FROM type_c_product_artwork WHERE campaign_id=$1 AND sha256=$2`, id, hash[:]).Scan(&existing.ID, &existing.Name, &existing.Pages)
	if err == nil {
		writeJSON(w, 200, map[string]any{"file": existing})
		return
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		productError(w, 500, "Could not check artwork")
		return
	}
	var count, total int64
	if err := tx.QueryRow(ctx, `SELECT COUNT(*),COALESCE(SUM(octet_length(pdf)),0) FROM type_c_product_artwork WHERE campaign_id=$1`, id).Scan(&count, &total); err != nil {
		productError(w, 500, "Could not check artwork limits")
		return
	}
	if count >= 20 || total+int64(len(pdf)) > 100<<20 {
		productError(w, 400, "Campaign artwork is limited to 20 files and 100 MB total")
		return
	}
	file := productArtworkFile{ID: uuid.NewString(), Name: name, Pages: pages}
	if _, err := tx.Exec(ctx, `INSERT INTO type_c_product_artwork (id,campaign_id,name,pdf,pages,sha256) VALUES ($1,$2,$3,$4,$5,$6)`, file.ID, id, file.Name, pdf, pages, hash[:]); err != nil || tx.Commit(ctx) != nil {
		productError(w, 500, "Could not save artwork")
		return
	}
	writeJSON(w, 201, map[string]any{"file": file})
}
