package main

// Edit only the required OOXML parts. Unchanged ZIP members (including drawings,
// formatting and original formulas) are copied without a spreadsheet round-trip.
import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

type typeCCell struct {
	Ref     string `xml:"r,attr"`
	Type    string `xml:"t,attr"`
	Style   string `xml:"s,attr"`
	Value   string `xml:"v"`
	Formula string `xml:"f"`
	Inline  struct {
		Text string `xml:"t"`
		Runs []struct {
			Text string `xml:"t"`
		} `xml:"r"`
	} `xml:"is"`
}
type typeCSheet struct {
	Name string `xml:"name,attr"`
	ID   int    `xml:"sheetId,attr"`
	Rel  string `xml:"id,attr"`
}
type typeCRel struct {
	ID     string `xml:"Id,attr"`
	Target string `xml:"Target,attr"`
	Type   string `xml:"Type,attr"`
}
type typeCWorkbook struct {
	parts          map[string][]byte
	sheets         []typeCSheet
	rels           []typeCRel
	allocationPath string
	printCells     map[string]typeCCell
	allocation     map[string]typeCCell
}
type typeCLine struct {
	Column     string   `json:"column"`
	Name       string   `json:"name"`
	Dimensions string   `json:"dimensions"`
	Stock      string   `json:"stock"`
	Sides      string   `json:"sides"`
	Quantity   float64  `json:"quantity"`
	SQM        float64  `json:"sqm"`
	Price      *float64 `json:"price"`
}
type typeCPreview struct {
	Lines         []typeCLine `json:"lines"`
	MissingStocks []string    `json:"missingStocks"`
	Warnings      []string    `json:"warnings"`
	StartRow      int         `json:"startRow"`
	TotalPrice    float64     `json:"totalPrice"`
}

func typeCKey(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }
func typeCXML(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}
func typeCCol(n int) string {
	s := ""
	for n > 0 {
		n--
		s = string(rune('A'+n%26)) + s
		n /= 26
	}
	return s
}
func typeCRef(ref string) (int, int) {
	col, row := 0, 0
	for _, ch := range strings.ReplaceAll(ref, "$", "") {
		if ch >= 'A' && ch <= 'Z' {
			col = col*26 + int(ch-'A'+1)
		} else if ch >= '0' && ch <= '9' {
			row = row*10 + int(ch-'0')
		}
	}
	return col, row
}

var typeCDimensionRE = regexp.MustCompile(`(?i)^\s*([0-9]+(?:\.[0-9]+)?)\s*(?:mm)?\s*[x×]\s*([0-9]+(?:\.[0-9]+)?)\s*(?:mm)?\s*$`)
var typeCPrintRefRE = regexp.MustCompile(`(?i)^'?PRINT DB'?!\$?C\$?([0-9]+)$`)
var typeCRowRE = regexp.MustCompile(`(?s)<row\b[^>]*?(?:/>|>.*?</row>)`)
var typeCRowNumberRE = regexp.MustCompile(`\br="([0-9]+)"`)
var typeCCellRefRE = regexp.MustCompile(`^[A-Z]{1,3}[1-9][0-9]{0,6}$`)

func readTypeCWorkbook(raw []byte) (*typeCWorkbook, error) {
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return nil, errors.New("Invalid .xlsx workbook")
	}
	b := &typeCWorkbook{parts: map[string][]byte{}}
	var total uint64
	if len(zr.File) > 5000 {
		return nil, errors.New("Workbook contains too many parts")
	}
	for _, f := range zr.File {
		total += f.UncompressedSize64
		if total > 100<<20 || f.UncompressedSize64 > 40<<20 {
			return nil, errors.New("Workbook expands beyond the supported size")
		}
		if _, ok := b.parts[f.Name]; ok {
			return nil, errors.New("Workbook contains duplicate ZIP entries")
		}
		rd, err := f.Open()
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(io.LimitReader(rd, 40<<20+1))
		_ = rd.Close()
		if err != nil || len(data) > 40<<20 {
			return nil, errors.New("Unable to read workbook part")
		}
		b.parts[f.Name] = data
	}
	var wb struct {
		Sheets []typeCSheet `xml:"sheets>sheet"`
	}
	if err = xml.Unmarshal(b.parts["xl/workbook.xml"], &wb); err != nil {
		return nil, errors.New("Invalid workbook metadata")
	}
	b.sheets = wb.Sheets
	var rels struct {
		Items []typeCRel `xml:"Relationship"`
	}
	if err = xml.Unmarshal(b.parts["xl/_rels/workbook.xml.rels"], &rels); err != nil {
		return nil, err
	}
	b.rels = rels.Items
	var stringsXML struct {
		Items []struct {
			Text string `xml:"t"`
			Runs []struct {
				Text string `xml:"t"`
			} `xml:"r"`
		} `xml:"si"`
	}
	if data := b.parts["xl/sharedStrings.xml"]; len(data) > 0 {
		if err = xml.Unmarshal(data, &stringsXML); err != nil {
			return nil, err
		}
	}
	shared := []string{}
	for _, s := range stringsXML.Items {
		v := s.Text
		for _, r := range s.Runs {
			v += r.Text
		}
		shared = append(shared, v)
	}
	for _, s := range b.sheets {
		key := typeCKey(s.Name)
		if key != "print db" && key != "dl anz allocation" {
			continue
		}
		sheetPath := b.sheetPath(s.Rel)
		cells, err := typeCReadCells(b.parts[sheetPath], shared)
		if err != nil {
			return nil, err
		}
		if key == "print db" {
			b.printCells = cells
		} else {
			b.allocation = cells
			b.allocationPath = sheetPath
		}
	}
	if b.printCells == nil || b.allocation == nil {
		return nil, errors.New("Workbook must contain PRINT DB and DL ANZ ALLOCATION sheets")
	}
	return b, nil
}

func (b *typeCWorkbook) sheetPath(rel string) string {
	for _, r := range b.rels {
		if r.ID == rel {
			if strings.HasPrefix(r.Target, "/") {
				return strings.TrimPrefix(r.Target, "/")
			}
			return path.Clean(path.Join("xl", r.Target))
		}
	}
	return ""
}
func typeCReadCells(data []byte, shared []string) (map[string]typeCCell, error) {
	var sheet struct {
		Rows []struct {
			Cells []typeCCell `xml:"c"`
		} `xml:"sheetData>row"`
	}
	if len(data) == 0 {
		return nil, errors.New("Worksheet data is missing")
	}
	if err := xml.Unmarshal(data, &sheet); err != nil {
		return nil, err
	}
	cells := map[string]typeCCell{}
	for _, row := range sheet.Rows {
		for _, c := range row.Cells {
			col, rowNumber := typeCRef(c.Ref)
			if !typeCCellRefRE.MatchString(c.Ref) || col > 16384 || rowNumber > 1048576 {
				return nil, errors.New("Worksheet contains an invalid cell reference")
			}
			if _, exists := cells[c.Ref]; exists {
				return nil, errors.New("Worksheet contains duplicate cell references")
			}
			if c.Type == "s" {
				idx, err := strconv.Atoi(c.Value)
				if err != nil || idx < 0 || idx >= len(shared) {
					return nil, errors.New("Invalid shared string reference")
				}
				c.Value = shared[idx]
			}
			if c.Type == "inlineStr" {
				c.Value = c.Inline.Text
				for _, r := range c.Inline.Runs {
					c.Value += r.Text
				}
			}
			cells[c.Ref] = c
		}
	}
	return cells, nil
}
func typeCArea(s string) (float64, error) {
	m := typeCDimensionRE.FindStringSubmatch(s)
	if m == nil {
		return 0, fmt.Errorf("Invalid dimensions %q; expected width x height in mm", s)
	}
	w, _ := strconv.ParseFloat(m[1], 64)
	h, _ := strconv.ParseFloat(m[2], 64)
	if w <= 0 || h <= 0 || w > 1e7 || h > 1e7 {
		return 0, errors.New("Dimensions must be positive and within the supported range")
	}
	return w * h / 1e6, nil
}

func typeCSameDimensions(a, b string) bool {
	left, right := typeCDimensionRE.FindStringSubmatch(a), typeCDimensionRE.FindStringSubmatch(b)
	if left == nil || right == nil {
		return false
	}
	for i := 1; i <= 2; i++ {
		x, _ := strconv.ParseFloat(left[i], 64)
		y, _ := strconv.ParseFloat(right[i], 64)
		if x != y {
			return false
		}
	}
	return true
}
func (b *typeCWorkbook) quantity(col string) (float64, error) {
	c := b.allocation[col+"7"]
	// Read row 7 consistently, including the saved result of an Excel formula.
	v, err := strconv.ParseFloat(strings.TrimSpace(c.Value), 64)
	if err != nil || c.Type == "e" || v < 0 || v > 1e12 || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, fmt.Errorf("Invalid quantity at %s7; recalculate and save formulas in Excel", col)
	}
	return v, nil
}

// Only a complete result block in AB belongs to this processor. Labels appearing
// in source data must never cause an entire source row to be deleted.
func (b *typeCWorkbook) generatedStart() (int, error) {
	start := 0
	for ref, cell := range b.allocation {
		col, row := typeCRef(ref)
		if col != 28 || row <= 7 || typeCKey(cell.Value) != "ds/ss" {
			continue
		}
		complete := true
		for i, label := range []string{"ds/ss", "clean qty", "sqm", "price"} {
			if typeCKey(b.allocation[fmt.Sprintf("AB%d", row+i)].Value) != label {
				complete = false
				break
			}
		}
		if !complete {
			continue
		}
		for sourceRef, source := range b.allocation {
			c, r := typeCRef(sourceRef)
			if c < 28 && r >= row && r < row+4 && (source.Value != "" || source.Formula != "") {
				complete = false
				break
			}
		}
		if !complete {
			continue
		}
		if start != 0 {
			return 0, errors.New("Multiple generated result blocks found; keep only one before processing")
		}
		start = row
	}
	return start, nil
}
func (b *typeCWorkbook) calculate(rates []typeCStockRate) (*typeCPreview, error) {
	p := &typeCPreview{Lines: []typeCLine{}, MissingStocks: []string{}, Warnings: []string{}}
	pricing := map[string]typeCStockRate{}
	for _, r := range rates {
		pricing[typeCKey(r.Stock)] = r
	}
	missing := map[string]string{}
	maxCol, lastRow := 0, 7
	generatedStart, err := b.generatedStart()
	if err != nil {
		return nil, err
	}
	for ref, c := range b.allocation {
		col, row := typeCRef(ref)
		if row == 5 && strings.TrimSpace(c.Value) != "" && col > maxCol {
			maxCol = col
		}
	}
	for ref, c := range b.allocation {
		_, row := typeCRef(ref)
		if (c.Value != "" || c.Formula != "") && row > lastRow {
			lastRow = row
		}
	}
	p.StartRow = lastRow + 1
	if generatedStart != 0 {
		p.StartRow = generatedStart
	}
	if p.StartRow > 1048573 {
		return nil, errors.New("Not enough rows to add results")
	}
	for col := 29; col <= maxCol; col++ {
		letter := typeCCol(col)
		name := strings.TrimSpace(b.allocation[letter+"4"].Value)
		dim := strings.TrimSpace(b.allocation[letter+"5"].Value)
		if name == "" && dim == "" {
			continue
		}
		stock := strings.TrimSpace(b.allocation[letter+"6"].Value)
		if dim == "" {
			return nil, fmt.Errorf("%s5: dimensions are missing", letter)
		}
		area, err := typeCArea(dim)
		if err != nil {
			return nil, fmt.Errorf("%s5: %w", letter, err)
		}
		qty, err := b.quantity(letter)
		if err != nil {
			return nil, err
		}
		sides := "SS"
		matched := false
		var matchedRows []int
		if m := typeCPrintRefRE.FindStringSubmatch(strings.TrimSpace(b.allocation[letter+"4"].Formula)); m != nil {
			row, _ := strconv.Atoi(m[1])
			if typeCKey(b.printCells[fmt.Sprintf("C%d", row)].Value) == typeCKey(name) && typeCSameDimensions(b.printCells[fmt.Sprintf("E%d", row)].Value, dim) {
				matchedRows = []int{row}
			}
		}
		if len(matchedRows) == 0 {
			for ref, c := range b.printCells {
				cc, row := typeCRef(ref)
				if cc == 3 && typeCKey(c.Value) == typeCKey(name) {
					if typeCSameDimensions(b.printCells[fmt.Sprintf("E%d", row)].Value, dim) {
						matchedRows = append(matchedRows, row)
					}
				}
			}
		}
		for _, row := range matchedRows {
			v := strings.ToUpper(strings.TrimSpace(b.printCells[fmt.Sprintf("F%d", row)].Value))
			if v == "" || v == "0" {
				v = "SS"
			}
			if v != "SS" && v != "DS" {
				return nil, fmt.Errorf("PRINT DB!F%d: expected DS or SS", row)
			}
			if matched && sides != v {
				return nil, fmt.Errorf("%s: conflicting DS/SS matches in PRINT DB", letter)
			}
			sides = v
			matched = true
		}
		if !matched {
			p.Warnings = append(p.Warnings, letter+": no PRINT DB match; SS used by default")
		}
		line := typeCLine{Column: letter, Name: name, Dimensions: dim, Stock: stock, Sides: sides, Quantity: qty, SQM: area * qty}
		if rate, ok := pricing[typeCKey(stock)]; ok {
			price := line.SQM * rate.Rate
			if sides == "DS" {
				price *= 1 + rate.LoadingPercent/100
			}
			line.Price = &price
			p.TotalPrice += price
		} else if qty == 0 {
			zero := 0.0
			line.Price = &zero
		} else {
			if stock == "" {
				return nil, fmt.Errorf("%s6: stock is missing", letter)
			}
			missing[typeCKey(stock)] = stock
		}
		p.Lines = append(p.Lines, line)
	}
	if len(p.Lines) == 0 {
		return nil, errors.New("No allocation items found from column AC onward")
	}
	for _, s := range missing {
		p.MissingStocks = append(p.MissingStocks, s)
	}
	sort.Strings(p.MissingStocks)
	return p, nil
}

func typeCStringCell(ref, value, style string) string {
	return `<c r="` + ref + `"` + style + ` t="inlineStr"><is><t xml:space="preserve">` + typeCXML(value) + `</t></is></c>`
}
func typeCNumberCell(ref string, value float64, style string) string {
	return `<c r="` + ref + `"` + style + `><v>` + strconv.FormatFloat(value, 'f', -1, 64) + `</v></c>`
}

func (b *typeCWorkbook) export(p *typeCPreview, rates []typeCStockRate, superAdmin bool) ([]byte, error) {
	if len(p.MissingStocks) > 0 {
		return nil, errors.New("Missing stock pricing")
	}
	parts := map[string][]byte{}
	for k, v := range b.parts {
		parts[k] = v
	}
	decimalStyle := typeCDecimalStyle(parts)
	sheet := string(parts[b.allocationPath])
	// Remove prior generated rows, retaining all other source rows and their XML.
	oldStart, err := b.generatedStart()
	if err != nil {
		return nil, err
	}
	var outputRows strings.Builder
	for i, label := range []string{"DS/SS", "Clean Qty", "SQM", "Price"} {
		row := p.StartRow + i
		fmt.Fprintf(&outputRows, `<row r="%d" ht="20" customHeight="1">`, row)
		labelStyle := ""
		if s := b.allocation["AB6"].Style; s != "" {
			labelStyle = ` s="` + s + `"`
		}
		outputRows.WriteString(typeCStringCell(fmt.Sprintf("AB%d", row), label, labelStyle))
		for _, l := range p.Lines {
			ref := fmt.Sprintf("%s%d", l.Column, row)
			style := ""
			if s := b.allocation[l.Column+"7"].Style; s != "" {
				style = ` s="` + s + `"`
			}
			switch i {
			case 0:
				outputRows.WriteString(typeCStringCell(ref, l.Sides, style))
			case 1:
				outputRows.WriteString(typeCNumberCell(ref, l.Quantity, style))
			case 2:
				outputRows.WriteString(typeCNumberCell(ref, l.SQM, decimalStyle))
			case 3:
				outputRows.WriteString(typeCNumberCell(ref, *l.Price, decimalStyle))
			}
		}
		outputRows.WriteString(`</row>`)
	}
	inserted := false
	sheet = typeCRowRE.ReplaceAllStringFunc(sheet, func(row string) string {
		m := typeCRowNumberRE.FindStringSubmatch(row)
		if m == nil {
			return row
		}
		n, _ := strconv.Atoi(m[1])
		if oldStart != 0 && n >= oldStart && n < oldStart+4 {
			return ""
		}
		if n >= p.StartRow && n < p.StartRow+4 {
			return ""
		} // Replace blank formatted rows occupied by output.
		if n >= p.StartRow+4 && !inserted {
			inserted = true
			return outputRows.String() + row
		}
		return row
	})
	if !inserted {
		sheet = strings.Replace(sheet, "</sheetData>", outputRows.String()+"</sheetData>", 1)
	}
	dimRE := regexp.MustCompile(`<dimension\b[^>]*/>`)
	endCol, _ := typeCRef(p.Lines[len(p.Lines)-1].Column + "1")
	maxRow := p.StartRow + 3
	for ref := range b.allocation {
		c, r := typeCRef(ref)
		if c > endCol {
			endCol = c
		}
		if r > maxRow {
			maxRow = r
		}
	}
	sheet = dimRE.ReplaceAllString(sheet, fmt.Sprintf(`<dimension ref="A1:%s%d"/>`, typeCCol(endCol), maxRow))
	parts[b.allocationPath] = []byte(sheet)
	// Always remove incoming rate sheets before regenerating an authorized one.
	wb := string(parts["xl/workbook.xml"])
	rels := string(parts["xl/_rels/workbook.xml.rels"])
	ct := string(parts["[Content_Types].xml"])
	sheetTagRE := regexp.MustCompile(`<sheet\b[^>]*/>`)
	removedSheets := 0
	for index, s := range b.sheets {
		if typeCKey(s.Name) != "stock rates" {
			continue
		}
		sp := b.sheetPath(s.Rel)
		delete(parts, sp)
		delete(parts, path.Join(path.Dir(sp), "_rels", path.Base(sp)+".rels"))
		wb = sheetTagRE.ReplaceAllStringFunc(wb, func(tag string) string {
			var item typeCSheet
			if xml.Unmarshal([]byte(tag), &item) == nil && item.Name == s.Name {
				return ""
			}
			return tag
		})
		rels = typeCRemoveRel(rels, s.Rel)
		ct = typeCRemoveOverride(ct, "/"+sp)
		wb = typeCRemoveSheetMetadata(wb, index-removedSheets)
		removedSheets++
	}
	// A calc chain can refer to the removed/generated cells and is optional.
	for _, r := range b.rels {
		if strings.HasSuffix(r.Type, "/calcChain") {
			sp := b.sheetPath(r.ID)
			delete(parts, sp)
			rels = typeCRemoveRel(rels, r.ID)
			ct = typeCRemoveOverride(ct, "/"+sp)
		}
	}
	if superAdmin {
		id := 1
		for _, s := range b.sheets {
			if s.ID >= id {
				id = s.ID + 1
			}
		}
		relID := "rIdTypeCStockRates"
		for strings.Contains(rels, `Id="`+relID+`"`) {
			relID += "X"
		}
		target := fmt.Sprintf("worksheets/sheet%d.xml", id)
		for parts["xl/"+target] != nil {
			id++
			target = fmt.Sprintf("worksheets/sheet%d.xml", id)
		}
		wb = strings.Replace(wb, "</sheets>", fmt.Sprintf(`<sheet name="STOCK RATES" sheetId="%d" r:id="%s"/></sheets>`, id, relID), 1)
		rels = strings.Replace(rels, "</Relationships>", `<Relationship Id="`+relID+`" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="`+target+`"/></Relationships>`, 1)
		ct = strings.Replace(ct, "</Types>", `<Override PartName="/xl/`+target+`" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/></Types>`, 1)
		parts["xl/"+target] = []byte(typeCStockSheet(p, rates, decimalStyle))
	}
	// Strip defined names referring to restricted stock data, even in re-uploads.
	wb = regexp.MustCompile(`(?s)<definedName\b[^>]*>.*?</definedName>`).ReplaceAllStringFunc(wb, func(s string) string {
		if strings.Contains(strings.ToUpper(s), "STOCK RATES") {
			return ""
		}
		return s
	})
	parts["xl/workbook.xml"] = []byte(wb)
	parts["xl/_rels/workbook.xml.rels"] = []byte(rels)
	parts["[Content_Types].xml"] = []byte(ct)
	// Remove unused shared strings so a removed rate sheet cannot leak cached text.
	if !superAdmin {
		typeCRedactUnusedStrings(parts)
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	names := make([]string, 0, len(parts))
	for name := range parts {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		w, err := zw.Create(name)
		if err != nil {
			return nil, err
		}
		if _, err = w.Write(parts[name]); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func typeCRemoveSheetMetadata(workbook string, index int) string {
	// Sheet indexes are zero-based and must stay valid when an uploaded rate tab
	// was active, or when retained sheets follow it.
	workbook = regexp.MustCompile(`<workbookView\b[^>]*>`).ReplaceAllStringFunc(workbook, func(tag string) string {
		return regexp.MustCompile(`\b(activeTab|firstSheet)="([0-9]+)"`).ReplaceAllStringFunc(tag, func(attr string) string {
			m := regexp.MustCompile(`([a-zA-Z]+)="([0-9]+)"`).FindStringSubmatch(attr)
			n, _ := strconv.Atoi(m[2])
			if n == index {
				n = 0
			} else if n > index {
				n--
			}
			return fmt.Sprintf(`%s="%d"`, m[1], n)
		})
	})
	return regexp.MustCompile(`(?s)<definedName\b[^>]*>.*?</definedName>`).ReplaceAllStringFunc(workbook, func(tag string) string {
		attrRE := regexp.MustCompile(`\blocalSheetId="([0-9]+)"`)
		m := attrRE.FindStringSubmatch(tag)
		if m == nil {
			return tag
		}
		n, _ := strconv.Atoi(m[1])
		if n == index {
			return ""
		}
		if n > index {
			return attrRE.ReplaceAllString(tag, fmt.Sprintf(`localSheetId="%d"`, n-1))
		}
		return tag
	})
}

func typeCRemoveRel(s, id string) string {
	return regexp.MustCompile(`<Relationship\b[^>]*/>`).ReplaceAllStringFunc(s, func(tag string) string {
		var r typeCRel
		if xml.Unmarshal([]byte(tag), &r) == nil && r.ID == id {
			return ""
		}
		return tag
	})
}
func typeCRemoveOverride(s, name string) string {
	return regexp.MustCompile(`<Override\b[^>]*/>`).ReplaceAllStringFunc(s, func(tag string) string {
		var o struct {
			Part string `xml:"PartName,attr"`
		}
		if xml.Unmarshal([]byte(tag), &o) == nil && o.Part == name {
			return ""
		}
		return tag
	})
}
func typeCRedactUnusedStrings(parts map[string][]byte) {
	used := map[int]bool{}
	for name, data := range parts {
		if !strings.HasPrefix(name, "xl/worksheets/") || !strings.HasSuffix(name, ".xml") {
			continue
		}
		var s struct {
			Rows []struct {
				Cells []typeCCell `xml:"c"`
			} `xml:"sheetData>row"`
		}
		if xml.Unmarshal(data, &s) != nil {
			continue
		}
		for _, r := range s.Rows {
			for _, c := range r.Cells {
				if c.Type == "s" {
					i, e := strconv.Atoi(c.Value)
					if e == nil {
						used[i] = true
					}
				}
			}
		}
	}
	if data, ok := parts["xl/sharedStrings.xml"]; ok {
		index := 0
		parts["xl/sharedStrings.xml"] = []byte(regexp.MustCompile(`(?s)<si\b[^>]*?(?:/>|>.*?</si>)`).ReplaceAllStringFunc(string(data), func(s string) string {
			i := index
			index++
			if used[i] {
				return s
			}
			return `<si><t></t></si>`
		}))
	}
}
func typeCDecimalStyle(parts map[string][]byte) string {
	data := string(parts["xl/styles.xml"])
	blockRE := regexp.MustCompile(`(?s)<cellXfs\b[^>]*>.*?</cellXfs>`)
	block := blockRE.FindString(data)
	if block == "" {
		return ""
	}
	xfRE := regexp.MustCompile(`<xf\b`)
	count := len(xfRE.FindAllString(block, -1))
	block = regexp.MustCompile(`\bcount="[0-9]+"`).ReplaceAllString(block, fmt.Sprintf(`count="%d"`, count+1))
	block = strings.Replace(block, "</cellXfs>", `<xf numFmtId="2" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/></cellXfs>`, 1)
	parts["xl/styles.xml"] = []byte(blockRE.ReplaceAllStringFunc(data, func(string) string { return block }))
	return fmt.Sprintf(` s="%d"`, count)
}

func typeCStockSheet(p *typeCPreview, rates []typeCStockRate, decimalStyle string) string {
	var out strings.Builder
	out.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?><worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><cols><col min="1" max="1" width="65" customWidth="1"/><col min="2" max="5" width="18" customWidth="1"/><col min="6" max="6" width="26" customWidth="1"/></cols><sheetData><row r="1">`)
	for i, h := range []string{"Stock", "Rate per SQM", "DS Loading %", "Total SQM", "Total Price", "Last Generated"} {
		out.WriteString(typeCStringCell(typeCCol(i+1)+"1", h, ""))
	}
	out.WriteString(`</row>`)
	rateMap := map[string]typeCStockRate{}
	for _, r := range rates {
		rateMap[typeCKey(r.Stock)] = r
	}
	totals := map[string][2]float64{}
	names := map[string]string{}
	for _, l := range p.Lines {
		k := typeCKey(l.Stock)
		v := totals[k]
		v[0] += l.SQM
		v[1] += *l.Price
		totals[k] = v
		names[k] = l.Stock
	}
	keys := []string{}
	for k := range totals {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for i, k := range keys {
		n := strconv.Itoa(i + 2)
		v := totals[k]
		rate := rateMap[k]
		out.WriteString(`<row r="` + n + `">`)
		out.WriteString(typeCStringCell("A"+n, names[k], ""))
		out.WriteString(typeCNumberCell("B"+n, rate.Rate, decimalStyle))
		out.WriteString(typeCNumberCell("C"+n, rate.LoadingPercent, decimalStyle))
		out.WriteString(typeCNumberCell("D"+n, v[0], decimalStyle))
		out.WriteString(typeCNumberCell("E"+n, v[1], decimalStyle))
		out.WriteString(typeCStringCell("F"+n, time.Now().UTC().Format(time.RFC3339), ""))
		out.WriteString(`</row>`)
	}
	out.WriteString(`</sheetData></worksheet>`)
	return out.String()
}
