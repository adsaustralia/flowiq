package main

import (
	"encoding/xml"
	"fmt"
	"strings"
	"testing"
)

func TestTypeCCleanQuantityUsesRowSeven(t *testing.T) {
	book, err := readTypeCWorkbook(typeCTestWorkbook(t))
	if err != nil {
		t.Fatal(err)
	}
	cell := book.allocation["AC7"]
	cell.Value = "999" // Saved row-7 result deliberately differs from underlying cells.
	book.allocation["AC7"] = cell
	qty, err := book.quantity("AC")
	if err != nil || qty != 999 {
		t.Fatalf("Clean Qty must copy row 7: %v, %v", qty, err)
	}
	cell.Value = ""
	book.allocation["AC7"] = cell
	if _, err := book.quantity("AC"); err == nil {
		t.Fatal("formula without a saved result was accepted")
	}
}

func TestTypeCSourceLabelsAreNotGeneratedRows(t *testing.T) {
	book, err := readTypeCWorkbook(typeCTestWorkbook(t))
	if err != nil {
		t.Fatal(err)
	}
	// A store/metadata cell can legitimately contain one of the result labels.
	book.allocation["A8"] = typeCCell{Ref: "A8", Value: "Price"}
	data := strings.Replace(string(book.parts[book.allocationPath]), `<row r="8">`, `<row r="8">`+typeCStringCell("A8", "Price", ""), 1)
	// Even a complete set of labels is not ours when source metadata shares the rows.
	var rows strings.Builder
	for i, label := range []string{"DS/SS", "Clean Qty", "SQM", "Price"} {
		row := 150 + i
		ref := fmt.Sprintf("AB%d", row)
		book.allocation[ref] = typeCCell{Ref: ref, Value: label}
		fmt.Fprintf(&rows, `<row r="%d">`, row)
		if i == 0 {
			rows.WriteString(typeCStringCell("A150", "Original metadata", ""))
			book.allocation["A150"] = typeCCell{Ref: "A150", Value: "Original metadata"}
		}
		rows.WriteString(typeCStringCell(ref, label, ""))
		rows.WriteString(`</row>`)
	}
	data = strings.Replace(data, `<row r="154">`, rows.String()+`<row r="154">`, 1)
	book.parts[book.allocationPath] = []byte(data)
	rates := []typeCStockRate{{Stock: "Ferrous\nSquare cut", Rate: 13, LoadingPercent: 20}}
	p, err := book.calculate(rates)
	if err != nil {
		t.Fatal(err)
	}
	out, err := book.export(p, rates, false)
	if err != nil {
		t.Fatal(err)
	}
	result, err := readTypeCWorkbook(out)
	if err != nil {
		t.Fatal(err)
	}
	for _, ref := range []string{"A8", "AC8", "A150", "AB150", "AB151", "AB152", "AB153"} {
		if result.allocation[ref].Value != book.allocation[ref].Value {
			t.Fatalf("source cell %s was lost", ref)
		}
	}
}

func TestTypeCReprocessingKeepsResultsAndTrailingNotesInPlace(t *testing.T) {
	book, err := readTypeCWorkbook(typeCTestWorkbook(t))
	if err != nil {
		t.Fatal(err)
	}
	rates := []typeCStockRate{{Stock: "Ferrous\nSquare cut", Rate: 13, LoadingPercent: 20}}
	p, err := book.calculate(rates)
	if err != nil {
		t.Fatal(err)
	}
	out, err := book.export(p, rates, true)
	if err != nil {
		t.Fatal(err)
	}
	book, err = readTypeCWorkbook(out)
	if err != nil {
		t.Fatal(err)
	}
	book.parts[book.allocationPath] = []byte(strings.Replace(string(book.parts[book.allocationPath]), `<row r="161"/>`, `<row r="161">`+typeCStringCell("A161", "Keep this note", "")+`</row>`, 1))
	book.allocation["A161"] = typeCCell{Ref: "A161", Value: "Keep this note"}
	p, err = book.calculate(rates)
	if err != nil {
		t.Fatal(err)
	}
	if p.StartRow != 155 {
		t.Fatalf("result rows moved from 155 to %d", p.StartRow)
	}
	out, err = book.export(p, rates, false)
	if err != nil {
		t.Fatal(err)
	}
	result, err := readTypeCWorkbook(out)
	if err != nil {
		t.Fatal(err)
	}
	if result.allocation["A161"].Value != "Keep this note" || result.allocation["AB155"].Value != "DS/SS" {
		t.Fatal("source note or result placement changed")
	}
}

func TestTypeCSharedStringCleanupKeepsBlankEntryIndexes(t *testing.T) {
	parts := map[string][]byte{
		"xl/sharedStrings.xml":     []byte(`<sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><si/><si><t>PRIVATE RATE NOTE</t></si><si><t>Original artwork</t></si></sst>`),
		"xl/worksheets/sheet1.xml": []byte(`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData><row r="1"><c r="A1" t="s"><v>2</v></c></row></sheetData></worksheet>`),
	}
	typeCRedactUnusedStrings(parts)
	var stringsXML struct {
		Items []struct {
			Text string `xml:"t"`
		} `xml:"si"`
	}
	if err := xml.Unmarshal(parts["xl/sharedStrings.xml"], &stringsXML); err != nil {
		t.Fatal(err)
	}
	if len(stringsXML.Items) != 3 || stringsXML.Items[2].Text != "Original artwork" || strings.Contains(string(parts["xl/sharedStrings.xml"]), "PRIVATE RATE NOTE") {
		t.Fatal("cleanup changed original string indexes or retained private text")
	}
}

func TestTypeCRemovedRateSheetDoesNotLeaveInvalidSheetIndexes(t *testing.T) {
	workbook := `<workbook><bookViews><workbookView activeTab="2" firstSheet="2"/></bookViews><definedNames><definedName name="RateSelection" localSheetId="2">$A$1</definedName><definedName name="LaterSheetPrintArea" localSheetId="3">$A$1:$B$5</definedName><definedName name="AllocationPrintArea" localSheetId="1">$A$1:$HK$158</definedName></definedNames></workbook>`
	result := typeCRemoveSheetMetadata(workbook, 2)
	if !strings.Contains(result, `activeTab="0" firstSheet="0"`) || strings.Contains(result, "RateSelection") || !strings.Contains(result, `name="LaterSheetPrintArea" localSheetId="2"`) || !strings.Contains(result, `name="AllocationPrintArea" localSheetId="1"`) {
		t.Fatalf("invalid retained workbook indexes: %s", result)
	}
}
