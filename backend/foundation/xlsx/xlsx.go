// Package xlsx writes an Excel workbook (Office Open XML, .xlsx) of one sheet, row by row: a bold,
// frozen heading row with AutoFilter, then the rows — texts, numbers with a number format, dates
// and date-times as Excel dates, all values typed. The sheet is streamed into the zip as it is
// written, so a large list takes little memory. Only archive/zip and XML: no third-party library.
package xlsx

import (
	"archive/zip"
	"bufio"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Kind is the type of a cell
type Kind int

const (
	Text     Kind = iota // a text (inline string: never a formula)
	Number               // a number written as text with a point ("1234.5")
	Date                 // a date (Time's day)
	DateTime             // a date and time
	Empty                // no value
)

// Cell is one value of a row
type Cell struct {
	Kind   Kind
	Text   string    // Text; Number: the number with a point
	Time   time.Time // Date, DateTime
	Format string    // Number: the Excel number format ("#,##0.00"), blank General
}

// Column is a column of the sheet: its width in characters
type Column struct {
	Width float64
}

// Writer writes one workbook
type Writer struct {
	zip       *zip.Writer
	sheet     *bufio.Writer
	columns   int
	rows      int
	formats   map[string]int // number format → style index
	numFmts   []string       // custom number formats in style order (ids 164…)
	dateFmt   string
	closed    bool
	sheetName string
}

// MaxRows is the most rows a sheet holds (Excel's limit, the heading row included)
const MaxRows = 1048576

// maxCellText is the longest text Excel keeps in a cell
const maxCellText = 32767

// Styles: 0 General, 1 bold heading, 2 date, 3 date-time, 4… number formats
const (
	styleHeading  = 1
	styleDate     = 2
	styleDateTime = 3
	firstNumStyle = 4
)

// NewWriter starts a workbook on out with one sheet: its name (cut to Excel's 31 characters,
// without the characters Excel refuses), the columns' widths and the date format in Excel's
// notation ("dd.mm.yyyy")
func NewWriter(out io.Writer, sheetName string, columns []Column, dateFormat string) (*Writer, error) {
	w := &Writer{zip: zip.NewWriter(out), columns: len(columns), formats: map[string]int{}, dateFmt: dateFormat, sheetName: SheetName(sheetName)}
	if w.dateFmt == "" {
		w.dateFmt = "yyyy-mm-dd"
	}
	f, err := w.zip.Create("xl/worksheets/sheet1.xml")
	if err != nil {
		return nil, err
	}
	w.sheet = bufio.NewWriterSize(f, 64*1024)
	b := w.sheet
	_, _ = b.WriteString(xmlHeader)
	_, _ = b.WriteString(`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">`)
	// the heading row frozen
	_, _ = b.WriteString(`<sheetViews><sheetView workbookViewId="0"><pane ySplit="1" topLeftCell="A2" activePane="bottomLeft" state="frozen"/><selection pane="bottomLeft"/></sheetView></sheetViews>`)
	_, _ = b.WriteString(`<sheetFormatPr defaultRowHeight="15"/>`)
	if len(columns) > 0 {
		_, _ = b.WriteString("<cols>")
		for i, c := range columns {
			width := c.Width
			if width <= 0 {
				width = 12
			}
			_, _ = fmt.Fprintf(b, `<col min="%d" max="%d" width="%s" customWidth="1"/>`, i+1, i+1, strconv.FormatFloat(width, 'f', 2, 64))
		}
		_, _ = b.WriteString("</cols>")
	}
	_, _ = b.WriteString("<sheetData>")
	return w, nil
}

// SheetName is a sheet name Excel accepts: without : \ / ? * [ ], at most 31 characters, not blank
func SheetName(name string) string {
	name = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`:\/?*[]`, r) || r < 0x20 {
			return ' '
		}
		return r
	}, name)
	name = strings.TrimSpace(name)
	if utf8.RuneCountInString(name) > 31 {
		name = strings.TrimSpace(string([]rune(name)[:31]))
	}
	name = strings.Trim(name, "'")
	if name == "" {
		name = "Sheet1"
	}
	return name
}

// Heading writes the heading row (bold)
func (w *Writer) Heading(captions []string) error {
	cells := make([]Cell, len(captions))
	for i, c := range captions {
		cells[i] = Cell{Kind: Text, Text: c}
	}
	return w.row(cells, true)
}

// Row writes a row of values
func (w *Writer) Row(cells []Cell) error {
	return w.row(cells, false)
}

// ErrTooManyRows: the sheet is full (MaxRows)
var ErrTooManyRows = errors.New("xlsx: too many rows")

func (w *Writer) row(cells []Cell, heading bool) error {
	if w.closed {
		return errors.New("xlsx: writer closed")
	}
	if w.rows >= MaxRows {
		return ErrTooManyRows
	}
	w.rows++
	b := w.sheet
	_, _ = fmt.Fprintf(b, `<row r="%d">`, w.rows)
	for i, c := range cells {
		ref := ColumnName(i) + strconv.Itoa(w.rows)
		switch c.Kind {
		case Empty:
			continue
		case Number:
			n := strings.TrimSpace(c.Text)
			if _, err := strconv.ParseFloat(n, 64); err != nil {
				// not a number: as text
				w.textCell(ref, c.Text, heading)
				continue
			}
			style := 0
			if c.Format != "" {
				style = w.numberStyle(c.Format)
			}
			_, _ = fmt.Fprintf(b, `<c r="%s"%s><v>%s</v></c>`, ref, styleAttr(style), n)
		case Date, DateTime:
			if c.Time.IsZero() {
				continue
			}
			style := styleDate
			if c.Kind == DateTime {
				style = styleDateTime
			}
			_, _ = fmt.Fprintf(b, `<c r="%s"%s><v>%s</v></c>`, ref, styleAttr(style), serial(c.Time, c.Kind == DateTime))
		default:
			w.textCell(ref, c.Text, heading)
		}
	}
	_, _ = b.WriteString("</row>")
	return nil
}

func (w *Writer) textCell(ref, text string, heading bool) {
	if text == "" {
		return
	}
	style := 0
	if heading {
		style = styleHeading
	}
	if utf8.RuneCountInString(text) > maxCellText {
		text = string([]rune(text)[:maxCellText])
	}
	_, _ = fmt.Fprintf(w.sheet, `<c r="%s" t="inlineStr"%s><is><t xml:space="preserve">`, ref, styleAttr(style))
	escape(w.sheet, text)
	_, _ = w.sheet.WriteString("</t></is></c>")
}

func styleAttr(style int) string {
	if style == 0 {
		return ""
	}
	return fmt.Sprintf(` s="%d"`, style)
}

// numberStyle is the style of a number format (made the first time it is used)
func (w *Writer) numberStyle(format string) int {
	style, ok := w.formats[format]
	if !ok {
		style = firstNumStyle + len(w.numFmts)
		w.numFmts = append(w.numFmts, format)
		w.formats[format] = style
	}
	return style
}

// ColumnName is a column's letters: 0 → A, 25 → Z, 26 → AA
func ColumnName(i int) string {
	name := ""
	for i++; i > 0; i = (i - 1) / 26 {
		name = string(rune('A'+(i-1)%26)) + name
	}
	return name
}

// serial is Excel's date serial number (days since 1899-12-30, the time as a fraction)
func serial(t time.Time, withTime bool) string {
	day := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	days := int(day.Sub(time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)).Hours() / 24)
	if !withTime {
		return strconv.Itoa(days)
	}
	seconds := t.Hour()*3600 + t.Minute()*60 + t.Second()
	return strconv.FormatFloat(float64(days)+float64(seconds)/86400, 'f', 8, 64)
}

// escape writes text as XML character data, leaving out the characters XML does not allow
func escape(b *bufio.Writer, text string) {
	for _, r := range text {
		switch {
		case r == '<':
			_, _ = b.WriteString("&lt;")
		case r == '>':
			_, _ = b.WriteString("&gt;")
		case r == '&':
			_, _ = b.WriteString("&amp;")
		case r == '"':
			_, _ = b.WriteString("&quot;")
		case r == '\t' || r == '\n' || r == '\r' || (r >= 0x20 && r <= 0xD7FF) || (r >= 0xE000 && r <= 0xFFFD) || r >= 0x10000:
			if r == utf8.RuneError {
				continue
			}
			_, _ = b.WriteRune(r)
		}
	}
}

func escapeString(text string) string {
	var sb strings.Builder
	b := bufio.NewWriter(&sb)
	escape(b, text)
	_ = b.Flush()
	return sb.String()
}

// Close ends the sheet (AutoFilter over the written rows) and writes the workbook's other parts
func (w *Writer) Close() error {
	if w.closed {
		return nil
	}
	w.closed = true
	b := w.sheet
	_, _ = b.WriteString("</sheetData>")
	if w.columns > 0 && w.rows > 0 {
		_, _ = fmt.Fprintf(b, `<autoFilter ref="A1:%s%d"/>`, ColumnName(w.columns-1), w.rows)
	}
	_, _ = b.WriteString(`<pageMargins left="0.7" right="0.7" top="0.75" bottom="0.75" header="0.3" footer="0.3"/></worksheet>`)
	if err := b.Flush(); err != nil {
		return err
	}
	parts := []struct{ name, content string }{
		{"[Content_Types].xml", contentTypes},
		{"_rels/.rels", rootRels},
		{"xl/workbook.xml", w.workbook()},
		{"xl/_rels/workbook.xml.rels", workbookRels},
		{"xl/styles.xml", w.styles()},
	}
	for _, p := range parts {
		f, err := w.zip.Create(p.name)
		if err != nil {
			return err
		}
		if _, err := io.WriteString(f, p.content); err != nil {
			return err
		}
	}
	return w.zip.Close()
}

func (w *Writer) workbook() string {
	name := escapeString(w.sheetName)
	filter := ""
	if w.columns > 0 && w.rows > 0 {
		// the AutoFilter's hidden name, as Excel writes it
		filter = fmt.Sprintf(`<definedNames><definedName name="_xlnm._FilterDatabase" localSheetId="0" hidden="1">'%s'!$A$1:$%s$%d</definedName></definedNames>`,
			strings.ReplaceAll(name, "'", "''"), ColumnName(w.columns-1), w.rows)
	}
	return xmlHeader + `<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">` +
		`<sheets><sheet name="` + name + `" sheetId="1" r:id="rId1"/></sheets>` + filter + `</workbook>`
}

func (w *Writer) styles() string {
	var s strings.Builder
	_, _ = s.WriteString(xmlHeader)
	_, _ = s.WriteString(`<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">`)
	formats := append([]string{w.dateFmt, w.dateFmt + " hh:mm"}, w.numFmts...)
	_, _ = fmt.Fprintf(&s, `<numFmts count="%d">`, len(formats))
	for i, f := range formats {
		_, _ = fmt.Fprintf(&s, `<numFmt numFmtId="%d" formatCode="%s"/>`, 164+i, escapeString(f))
	}
	_, _ = s.WriteString(`</numFmts>`)
	_, _ = s.WriteString(`<fonts count="2"><font><sz val="11"/><name val="Calibri"/><family val="2"/></font><font><b/><sz val="11"/><name val="Calibri"/><family val="2"/></font></fonts>`)
	_, _ = s.WriteString(`<fills count="2"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill></fills>`)
	_, _ = s.WriteString(`<borders count="1"><border><left/><right/><top/><bottom/><diagonal/></border></borders>`)
	_, _ = s.WriteString(`<cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs>`)
	_, _ = fmt.Fprintf(&s, `<cellXfs count="%d">`, firstNumStyle+len(w.numFmts))
	_, _ = s.WriteString(`<xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/>`)
	_, _ = s.WriteString(`<xf numFmtId="0" fontId="1" fillId="0" borderId="0" xfId="0" applyFont="1"/>`)
	_, _ = s.WriteString(`<xf numFmtId="164" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/>`)
	_, _ = s.WriteString(`<xf numFmtId="165" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/>`)
	for i := range w.numFmts {
		_, _ = fmt.Fprintf(&s, `<xf numFmtId="%d" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/>`, 166+i)
	}
	_, _ = s.WriteString(`</cellXfs><cellStyles count="1"><cellStyle name="Normal" xfId="0" builtinId="0"/></cellStyles></styleSheet>`)
	return s.String()
}

// NumberFormat is the Excel number format of decimal places "min:max" (blank: 0:5): thousands
// grouped, min places always shown, more up to max when the value has them
func NumberFormat(places string) string {
	min, max := 0, 5
	minText, maxText, ok := strings.Cut(places, ":")
	if ok {
		min, _ = strconv.Atoi(minText)
		max, _ = strconv.Atoi(maxText)
	}
	if max < min {
		max = min
	}
	if max == 0 {
		return "#,##0"
	}
	return "#,##0." + strings.Repeat("0", min) + strings.Repeat("#", max-min)
}

// DateFormat turns a Go date layout ("02.01.2006") into Excel's notation ("dd.mm.yyyy")
func DateFormat(layout string) string {
	r := strings.NewReplacer("2006", "yyyy", "06", "yy", "01", "mm", "02", "dd")
	return r.Replace(layout)
}

const xmlHeader = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n"

const contentTypes = xmlHeader + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
	`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
	`<Default Extension="xml" ContentType="application/xml"/>` +
	`<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>` +
	`<Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>` +
	`<Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>` +
	`</Types>`

const rootRels = xmlHeader + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
	`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/>` +
	`</Relationships>`

const workbookRels = xmlHeader + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
	`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/>` +
	`<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>` +
	`</Relationships>`
