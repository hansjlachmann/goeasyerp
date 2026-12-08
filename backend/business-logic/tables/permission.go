package tables

import (
	"strings"

	"github.com/hansjlachmann/goeasyerp/backend/foundation/session"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// permissionLogic is the business logic of table 2000000005 Permission: a row gives a role
// rights on table data (Read, Insert, Modify, Delete) or Execute on a report or codeunit. The
// key of a report or codeunit row is "REPORT 93" / "CODEUNIT 6" (session.ObjectKey), filled
// from Object Type and Object ID; a table data row's is the table's registry name, filled from
// its Object ID (and the Object ID from the name typed).
type permissionLogic struct{}

func init() { gtables.RegisterPermissionLogic(permissionLogic{}) }

// OnInsert fills the key of a report or codeunit row; a role's permissions hold in every
// company, so only a SUPER user of all companies changes them (securityadmin.go)
func (permissionLogic) OnInsert(rec *gtables.Permission) error {
	err := checkRolesAdmin(rec)
	if err != nil {
		return err
	}
	setPermissionObjectKey(rec)
	return nil
}

// OnModify: a SUPER user of all companies only
func (permissionLogic) OnModify(rec *gtables.Permission) error {
	return checkRolesAdmin(rec)
}

// OnDelete: a SUPER user of all companies only
func (permissionLogic) OnDelete(rec *gtables.Permission) error {
	return checkRolesAdmin(rec)
}

// OnRename: a SUPER user of all companies only
func (permissionLogic) OnRename(rec *gtables.Permission) error {
	return checkRolesAdmin(rec)
}

// OnValidate_Object_type: a report or codeunit row is keyed by its object
func (permissionLogic) OnValidate_Object_type(rec *gtables.Permission) error {
	setPermissionObjectKey(rec)
	return nil
}

// OnValidate_Object_id: a report or codeunit row is keyed by its object, a table data row by
// the table's name
func (permissionLogic) OnValidate_Object_id(rec *gtables.Permission) error {
	setPermissionObjectKey(rec)
	return nil
}

// OnValidate_Table_name: a table data row typed by its table's name gets the table's number
func (permissionLogic) OnValidate_Table_name(rec *gtables.Permission) error {
	if rec.Object_type == gtables.Permission_Object_type.TableData {
		rec.Object_id = permissionTableID(rec.Table_name.String())
	}
	return nil
}

// permissionTableID is the number of the table a permission names (any letter case), 0 when
// no table has that name
func permissionTableID(name string) int {
	for _, tableName := range gtables.ListTableNames() {
		if strings.EqualFold(tableName, name) {
			id, _ := gtables.TableIDByName(tableName)
			return id
		}
	}
	return 0
}

func setPermissionObjectKey(rec *gtables.Permission) {
	switch rec.Object_type {
	case gtables.Permission_Object_type.TableData:
		name, ok := gtables.RegistryNameByID(rec.Object_id)
		if ok {
			rec.Table_name = types.NewCode(name)
		}
	case gtables.Permission_Object_type.Report:
		rec.Table_name = types.NewCode(session.ObjectKey(session.ObjectReport, rec.Object_id))
	case gtables.Permission_Object_type.Codeunit:
		rec.Table_name = types.NewCode(session.ObjectKey(session.ObjectCodeunit, rec.Object_id))
	}
}
