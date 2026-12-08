package tables

import (
	"testing"

	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// A table data permission can be entered by the table's number or its name: each fills the other
func TestPermissionTableDataByObjectID(t *testing.T) {
	logic := permissionLogic{}

	rec := &gtables.Permission{}
	rec.Object_type = gtables.Permission_Object_type.TableData
	rec.Object_id = gtables.SalesHeaderTableID
	if err := logic.OnValidate_Object_id(rec); err != nil {
		t.Fatal(err)
	}
	if rec.Table_name.String() != "SALES_HEADER" {
		t.Errorf("Object ID %d: name %q, want SALES_HEADER", gtables.SalesHeaderTableID, rec.Table_name.String())
	}

	rec = &gtables.Permission{}
	rec.Object_type = gtables.Permission_Object_type.TableData
	rec.Table_name = types.NewCode("customer")
	if err := logic.OnValidate_Table_name(rec); err != nil {
		t.Fatal(err)
	}
	if rec.Object_id != gtables.CustomerTableID {
		t.Errorf("name CUSTOMER: Object ID %d, want %d", rec.Object_id, gtables.CustomerTableID)
	}

	// a report row keeps its own key
	rec = &gtables.Permission{}
	rec.Object_type = gtables.Permission_Object_type.Report
	rec.Object_id = 93
	if err := logic.OnValidate_Object_id(rec); err != nil {
		t.Fatal(err)
	}
	if rec.Table_name.String() != "REPORT 93" {
		t.Errorf("report row: name %q, want REPORT 93", rec.Table_name.String())
	}
}
