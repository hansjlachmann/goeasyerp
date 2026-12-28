package reportlayout

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func writeLayout(t *testing.T, contents string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "12-orders.yaml")
	if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestRead(t *testing.T) {
	path := writeLayout(t, `report:
  id: 12
  page: {size: A4, orientation: portrait}
  data_items:
    - name: Order
      sections:
        - type: header
          print_on_every_page: true
          elements: [{text: ORDERS}, {caption: amount}, {lines: address}, {page_no: true}]
        - type: body
          elements:
            - {field: amount, align: right, decimal_places: "2:2"}
            - {value: tax}
        - type: footer
          elements: [{total: amount}, {total_value: tax}]
        - type: footer
          elements: [{total: amount}, {total_value: tax}]
`)
	layout, err := Read(path)
	if err != nil {
		t.Fatal(err)
	}
	if layout.ID != 12 || layout.File != "12-orders.yaml" || layout.FontSize != 9 {
		t.Fatalf("report %d, file %q, font size %g", layout.ID, layout.File, layout.FontSize)
	}
	item := layout.Item("Order")
	if item == nil || layout.Item("Missing") != nil {
		t.Fatal("Item should find only the declared data item")
	}
	if !slices.Equal(item.Totals, []string{"amount"}) || !slices.Equal(item.TotalValues, []string{"tax"}) {
		t.Errorf("totals = %v, total values = %v, want amount and tax once each", item.Totals, item.TotalValues)
	}
	if len(item.Sections) != 4 || !slices.Equal(item.SectionsOf(SectionFooter), item.Sections[2:]) {
		t.Fatal("SectionsOf should return both footers in file order")
	}
	for i, tags := range [][]string{
		{"text:ORDERS", "caption:amount", "lines:address", "page_no"},
		{"field:amount", "value:tax"},
		{"total:amount", "total_value:tax"},
	} {
		elements := item.Sections[i].Elements
		if len(elements) != len(tags) {
			t.Fatalf("section %d: got %d elements, want %d", i+1, len(elements), len(tags))
		}
		for j, tag := range tags {
			kind, _, _ := strings.Cut(tag, ":")
			e := elements[j]
			if e.Kind() != kind || e.Tag() != tag {
				t.Errorf("section %d, element %d: got kind %q, tag %q, want %q, %q", i+1, j+1, e.Kind(), e.Tag(), kind, tag)
			}
		}
	}
}

func TestReadMissingFile(t *testing.T) {
	_, err := Read(filepath.Join(t.TempDir(), "12-orders.yaml"))
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected a missing file error, got %v", err)
	}
}

func TestReadRejectsInvalidLayouts(t *testing.T) {
	section := func(properties string) string {
		return "report: {id: 12, data_items: [{name: Order, sections: [{" + properties + "}]}]}"
	}
	element := func(properties string) string {
		return section("type: body, elements: [{" + properties + "}]")
	}
	for _, tt := range []struct {
		name, contents, want string
	}{
		{"missing report", "{}", "no report section"},
		{"unknown property", "report: {id: 12, font_sze: 10}", "field font_sze not found"},
		{"wrong file number", "report: {id: 13}", "report number 13"},
		{"page size", "report: {id: 12, page: {size: A3}}", `page size "A3"`},
		{"orientation", "report: {id: 12, page: {orientation: sideways}}", `orientation "sideways"`},
		{"duplicate item", "report: {id: 12, data_items: [{name: Order}, {name: Order}]}", "data item Order twice"},
		{"unknown section", section("type: cover"), `type "cover"`},
		{"repeated body", section("type: body, print_on_every_page: true"), "print_on_every_page is for headers"},
		{"missing group", section("type: group_header"), "group is for group_header"},
		{"unexpected group", section("type: footer, group: customer"), "group is for group_header"},
		{"no source", element("width: 10"), "one of text"},
		{"two sources", element("field: amount, value: tax"), "one of text"},
		{"alignment", element("text: TITLE, align: top"), `align "top"`},
		{"decimal format", element(`field: amount, decimal_places: "2"`), `decimal_places "2"`},
		{"image without width", element("image: logo, height: 10"), "needs width and height"},
		{"box without height", element("box: true, width: 10"), "needs width and height"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			layout, err := Read(writeLayout(t, tt.contents))
			if layout != nil || err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Read returned (%v, %v), want nil and an error containing %q", layout, err, tt.want)
			}
		})
	}
}
