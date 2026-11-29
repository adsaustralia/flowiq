package main

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"
)

func typeCTestWorkbook(t *testing.T) []byte {
	t.Helper()
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	parts := map[string]string{
		"[Content_Types].xml":        `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/><Override PartName="/xl/worksheets/sheet2.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/></Types>`,
		"xl/workbook.xml":            `<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="PRINT DB" sheetId="1" r:id="rId1"/><sheet name="DL ANZ ALLOCATION" sheetId="2" r:id="rId2"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Target="worksheets/sheet1.xml" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet"/><Relationship Id="rId2" Target="worksheets/sheet2.xml" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet"/></Relationships>`,
		"xl/styles.xml":              `<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><cellXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellXfs></styleSheet>`,
		"xl/drawings/preserved.xml":  "preserve drawing bytes",
	}
	parts["xl/worksheets/sheet1.xml"] = `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData><row r="20">` + typeCStringCell("C20", "Banner", "") + typeCStringCell("E20", "1000 x 1500", "") + typeCStringCell("F20", "DS", "") + `</row><row r="200">` + typeCStringCell("C200", "Single", "") + typeCStringCell("E200", "1000 x 1500", "") + `</row></sheetData></worksheet>`
	parts["xl/worksheets/sheet2.xml"] = `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><dimension ref="A1:AD161"/><sheetData><row r="4">` + typeCStringCell("AC4", "Banner", "") + typeCStringCell("AD4", "Single", "") + `</row><row r="5">` + typeCStringCell("AC5", "1000 × 1500", "") + typeCStringCell("AD5", "1000 x 1500", "") + `</row><row r="6">` + typeCStringCell("AC6", "Ferrous\nSquare cut", "") + typeCStringCell("AD6", "Ferrous\nSquare cut", "") + `</row><row r="7"><c r="AC7"><f>SUM(AC8:AC9)</f><v>8</v></c><c r="AD7"><v>8</v></c></row><row r="8"><c r="AC8"><v>3</v></c></row><row r="9"><c r="AC9"><v>5</v></c></row><row r="154"><c r="AC154"><v>8</v></c></row><row r="155"/><row r="161"/></sheetData></worksheet>`
	for name, data := range parts {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = w.Write([]byte(data)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func TestTypeCWorkbookCalculationsAndExports(t *testing.T) {
	raw := typeCTestWorkbook(t)
	book, err := readTypeCWorkbook(raw)
	if err != nil {
		t.Fatal(err)
	}
	rates := []typeCStockRate{{Stock: "Ferrous\nSquare cut", Rate: 13, LoadingPercent: 20}}
	p, err := book.calculate(rates)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Lines) != 2 || p.StartRow != 155 {
		t.Fatalf("bad preview: %+v", p)
	}
	ds, ss := p.Lines[0], p.Lines[1]
	if ds.Quantity != 8 || ds.SQM != 12 || math.Abs(*ds.Price-187.2) > 1e-9 || ds.Sides != "DS" {
		t.Fatalf("bad DS: %+v", ds)
	}
	if ss.Sides != "SS" || math.Abs(*ss.Price-156) > 1e-9 {
		t.Fatalf("SS must not receive loading: %+v", ss)
	}
	admin, err := book.export(p, rates, true)
	if err != nil {
		t.Fatal(err)
	}
	adminBook, err := readTypeCWorkbook(admin)
	if err != nil {
		t.Fatal(err)
	}
	if len(adminBook.sheets) != 3 || adminBook.sheets[2].Name != "STOCK RATES" {
		t.Fatal("super admin sheet missing")
	}
	assertTypeCStyle(t, adminBook)
	if !bytes.Equal(book.parts["xl/worksheets/sheet1.xml"], adminBook.parts["xl/worksheets/sheet1.xml"]) || !bytes.Equal(book.parts["xl/drawings/preserved.xml"], adminBook.parts["xl/drawings/preserved.xml"]) {
		t.Fatal("untouched content changed")
	}
	again, err := adminBook.calculate(rates)
	if err != nil {
		t.Fatal(err)
	}
	if again.StartRow != 155 {
		t.Fatalf("reprocessing appended duplicate rows: %d", again.StartRow)
	}
	consumer, err := adminBook.export(again, rates, false)
	if err != nil {
		t.Fatal(err)
	}
	consumerBook, err := readTypeCWorkbook(consumer)
	if err != nil {
		t.Fatal(err)
	}
	if len(consumerBook.sheets) != 2 {
		t.Fatal("non-super-admin export contains rate sheet")
	}
	for name, data := range consumerBook.parts {
		if strings.Contains(string(data), "STOCK RATES") || strings.Contains(name, "stock-rates") {
			t.Fatalf("restricted data retained in %s", name)
		}
	}
	if consumerBook.allocation["AC155"].Value != "DS" || consumerBook.allocation["AD155"].Value != "SS" || consumerBook.allocation["AC156"].Value != "8" || consumerBook.allocation["AC157"].Value != "12" {
		t.Fatal("output rows do not match preview")
	}
}

func TestTypeCWorkbookValidation(t *testing.T) {
	book, err := readTypeCWorkbook(typeCTestWorkbook(t))
	if err != nil {
		t.Fatal(err)
	}
	p, err := book.calculate(nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.MissingStocks) != 1 || p.Lines[0].Price != nil {
		t.Fatal("missing pricing silently treated as zero")
	}
	if _, err = book.export(p, nil, false); err == nil {
		t.Fatal("export accepted missing rates")
	}
	if typeCSameDimensions("1000 x 1500", "750 x 2000") {
		t.Fatal("dimension matching used area instead of width and height")
	}
	for _, dim := range []string{"0 x 1000", "1000", "1000 x -5"} {
		if _, err := typeCArea(dim); err == nil {
			t.Fatalf("accepted bad dimension %s", dim)
		}
	}
	cell := book.allocation["AC5"]
	cell.Value = "bad"
	book.allocation["AC5"] = cell
	if _, err := book.calculate(nil); err == nil {
		t.Fatal("invalid dimensions accepted")
	}
	if _, err := readTypeCWorkbook([]byte("not a workbook")); err == nil {
		t.Fatal("invalid archive accepted")
	}
}

// Optional real template check; no customer workbook is committed to the repo.
func TestTypeCSampleWorkbook(t *testing.T) {
	file := os.Getenv("FLOWIQ_TYPE_C_SAMPLE")
	if file == "" {
		t.Skip("FLOWIQ_TYPE_C_SAMPLE not set")
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	book, err := readTypeCWorkbook(raw)
	if err != nil {
		t.Fatal(err)
	}
	p, err := book.calculate(nil)
	if err != nil {
		t.Fatal(err)
	}
	rates := []typeCStockRate{}
	for _, stock := range p.MissingStocks {
		rates = append(rates, typeCStockRate{Stock: stock, Rate: 13, LoadingPercent: 20})
	}
	p, err = book.calculate(rates)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, l := range p.Lines {
		if l.Column == "AE" {
			found = true
			if l.Quantity != 8 || l.SQM != 12 || l.Sides != "DS" || math.Abs(*l.Price-187.2) > 1e-8 {
				t.Fatalf("AE example mismatch: %+v", l)
			}
		}
	}
	if !found {
		t.Fatal("AE item missing")
	}
	for _, privileged := range []bool{false, true} {
		data, err := book.export(p, rates, privileged)
		if err != nil {
			t.Fatal(err)
		}
		roundtrip, err := readTypeCWorkbook(data)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(book.parts["xl/worksheets/sheet1.xml"], roundtrip.parts["xl/worksheets/sheet1.xml"]) {
			t.Fatal("PRINT DB changed")
		}
		assertTypeCStyle(t, roundtrip)
		if _, err = roundtrip.calculate(rates); err != nil {
			t.Fatal(err)
		}
		if len(roundtrip.sheets) != 2+btoiTypeC(privileged) {
			t.Fatalf("unexpected sheets: %+v", roundtrip.sheets)
		}
		if dir := os.Getenv("FLOWIQ_TYPE_C_OUTPUT_DIR"); dir != "" {
			if err := os.WriteFile(fmt.Sprintf("%s/type-c-super-%t.xlsx", dir, privileged), data, 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	t.Logf("validated %d allocation items; %d matching warnings", len(p.Lines), len(p.Warnings))
}
func btoiTypeC(v bool) int {
	if v {
		return 1
	}
	return 0
}

func assertTypeCStyle(t *testing.T, book *typeCWorkbook) {
	t.Helper()
	var styles struct {
		Xfs struct {
			Count int `xml:"count,attr"`
			Items []struct {
				Format int `xml:"numFmtId,attr"`
			} `xml:"xf"`
		} `xml:"cellXfs"`
	}
	if err := xml.Unmarshal(book.parts["xl/styles.xml"], &styles); err != nil {
		t.Fatal(err)
	}
	if styles.Xfs.Count != len(styles.Xfs.Items) {
		t.Fatalf("style count mismatch: %d vs %d", styles.Xfs.Count, len(styles.Xfs.Items))
	}
	index, err := strconv.Atoi(book.allocation["AC157"].Style)
	if err != nil || index < 0 || index >= len(styles.Xfs.Items) || styles.Xfs.Items[index].Format != 2 {
		t.Fatalf("SQM does not use a valid decimal format: %d", index)
	}
}

func TestTypeCRowPreservationWithEmptyRows(t *testing.T) {
	source := `<row r="8"/><row r="9"><c r="AC9"><v>5</v></c></row>`
	rows := typeCRowRE.FindAllString(source, -1)
	if len(rows) != 2 || !strings.Contains(rows[1], `r="AC9"`) {
		t.Fatal("empty row swallowed subsequent source data")
	}
}
