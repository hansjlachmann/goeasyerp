package main

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// mergeObjects merges one extension file into base definitions of the given files and returns the
// merged definitions' directory
func mergeObjects(t *testing.T, core map[string]string, extFile, extension string) (string, error) {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "core", "application.yaml"), baseApp)
	for name, content := range core {
		writeFile(t, filepath.Join(dir, "core", name), content)
	}
	writeFile(t, filepath.Join(dir, "ext", "application.yaml"), extApp)
	writeFile(t, filepath.Join(dir, "ext", extFile), extension)
	out := filepath.Join(dir, "out")
	return out, run(filepath.Join(dir, "core"), filepath.Join(dir, "ext"), out, false)
}

const coreLedgerEntry = `table:
  id: 21
  name: "Customer Ledger Entry"
  api_name: Customer_ledger_entry
  fields:
    - name: entry_no
      no: 1
      type: int
      primary_key: true
`

// A table extension names its table by number, by name or by api_name, in any letter case and
// with spaces or underscores.
func TestTableExtensionByName(t *testing.T) {
	core := map[string]string{"tables/customer.yaml": coreCustomer, "tables/cust_ledger_entry.yaml": coreLedgerEntry}
	for _, extends := range []string{"21", `"21"`, "Customer Ledger Entry", "Customer_ledger_entry", "customer ledger entry", `"CUSTOMER_LEDGER_ENTRY"`} {
		out, err := mergeObjects(t, core, "tables/x.extend.yaml",
			"extends_table: "+extends+"\nfields:\n  - name: lp_points\n    no: 50000\n    type: int\n")
		if err != nil {
			t.Fatalf("extends_table: %s: %v", extends, err)
		}
		data, err := os.ReadFile(filepath.Join(out, "tables", "cust_ledger_entry.yaml"))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(data), "lp_points") {
			t.Errorf("extends_table: %s: the field went elsewhere", extends)
		}
		data, _ = os.ReadFile(filepath.Join(out, "tables", "customer.yaml"))
		if strings.Contains(string(data), "lp_points") {
			t.Errorf("extends_table: %s: the field went to Customer", extends)
		}
	}
}

func TestTableExtensionNameRefusals(t *testing.T) {
	twin := strings.Replace(strings.Replace(coreLedgerEntry, "id: 21", "id: 22", 1), "api_name: Customer_ledger_entry", "api_name: Customer", 1)
	for name, c := range map[string]struct {
		core    map[string]string
		extends string
		want    string
	}{
		"unknown name":   {map[string]string{"tables/customer.yaml": coreCustomer}, "Vendor", `table named "Vendor" not found`},
		"unknown number": {map[string]string{"tables/customer.yaml": coreCustomer}, "23", "table with ID 23 not found"},
		"missing":        {map[string]string{"tables/customer.yaml": coreCustomer}, `""`, "the table's number or name"},
		"ambiguous":      {map[string]string{"tables/customer.yaml": coreCustomer, "tables/twin.yaml": twin}, "Customer", "18 Customer, 22 Customer Ledger Entry): use the number"},
	} {
		_, err := mergeObjects(t, c.core, "tables/x.extend.yaml",
			"extends_table: "+c.extends+"\nfields:\n  - name: lp_points\n    no: 50000\n    type: int\n")
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want %q", name, err, c.want)
		}
	}
}

// A page extension names its page by number or by name; a name two pages share is refused.
func TestPageExtensionByName(t *testing.T) {
	core := map[string]string{
		"tables/customer.yaml":         coreCustomer,
		"pages/21-customer-card.yaml":  coreCard,
		"pages/22-customer-list.yaml":  coreList,
		"pages/48-sales-orders.yaml":   "page:\n  id: 48\n  type: List\n  name: Sales Orders\n",
		"pages/9305-sales-orders.yaml": "page:\n  id: 9305\n  type: List\n  name: Sales Orders\n",
	}
	ext := "\nactions:\n  - name: Loyalty Tiers\n    shortcut: Alt+Y\n    run_page: 50000\n"
	for _, extends := range []string{"21", "Customer Card", "customer_card"} {
		out, err := mergeObjects(t, core, "pages/x.extend.yaml", "extends: "+extends+ext)
		if err != nil {
			t.Fatalf("extends: %s: %v", extends, err)
		}
		data, _ := os.ReadFile(filepath.Join(out, "pages", "21-customer-card.yaml"))
		if !strings.Contains(string(data), "Loyalty Tiers") {
			t.Errorf("extends: %s: the action went elsewhere", extends)
		}
	}
	for extends, want := range map[string]string{
		"Sales Orders": "page name \"Sales Orders\" is used by more than one page (48 Sales Orders, 9305 Sales Orders): use the number",
		"Item Card":    `page named "Item Card" not found`,
		"30":           "page with ID 30 not found",
	} {
		_, err := mergeObjects(t, core, "pages/x.extend.yaml", "extends: "+extends+ext)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("extends: %s: got %v, want %q", extends, err, want)
		}
	}
}

// The base pages that share a name: an app extends them by number. A new name shared by two pages
// fails here, so it is a decision (the classic names are kept).
func TestSharedPageNames(t *testing.T) {
	pages, err := basePages(filepath.Join("..", "..", "backend", "definitions"))
	if err != nil {
		t.Fatal(err)
	}
	count := map[string]int{}
	for _, p := range pages {
		count[nameKey(p.names[0])]++
	}
	var shared []string
	for name, n := range count {
		if n > 1 {
			shared = append(shared, name)
		}
	}
	sort.Strings(shared)
	want := "purchase_orders sales_orders"
	if got := strings.Join(shared, " "); got != want {
		t.Errorf("page names shared by more than one page: %s, want %s", got, want)
	}
	tables, err := baseTables(filepath.Join("..", "..", "backend", "definitions"))
	if err != nil {
		t.Fatal(err)
	}
	owner := map[string]int{}
	for _, tb := range tables {
		for _, n := range tb.names {
			k := nameKey(n)
			if id, ok := owner[k]; ok && id != tb.id {
				t.Errorf("table name %q names tables %d and %d", n, id, tb.id)
			}
			owner[k] = tb.id
		}
	}
}
