package pages

import (
	"sort"
	"strconv"
	"strings"

	fcodeunits "github.com/hansjlachmann/goeasyerp/backend/foundation/codeunits"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/i18n"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/pages"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/system"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// Page 919 API Endpoints: the addresses an integration calls with an API token — the table API
// of every table (list, card, insert, modify, delete) and the document attachments — with the
// method, the permission they need and what they do. A temporary list made on every load from
// the page parameters: base_url (the address in front of every path; the browser's address
// when the page opens) and table (a table's number: only its addresses, and the attachment
// addresses with the table in them). A test checks every path against the server's routes.
const (
	apiEndpointsPageID = 919
	objectTypeTable    = 1 // Object's Type Table: the Table ID header field looks up the tables
)

// APIEndpoint is an address of the API as page 919 lists it: Path has placeholders in angle
// brackets (<key>, <entry_no>); DescriptionKey is its text in messages.yaml
type APIEndpoint struct {
	Method         string
	Path           string
	Permission     gtables.APIEndpointPermission
	DescriptionKey string
}

func init() {
	pages.OnOpenPage(apiEndpointsPageID, func(rec *gtables.APIEndpoint, page *pages.Open) error {
		// the Table ID lookup shows the tables of Objects (lookup_filters type: object_type)
		page.SetFilter("object_type", objectTypeTable)
		if page.Param("base_url") == "" {
			page.SetParam("base_url", page.Origin())
		}
		tableParam := page.Param("table")
		if tableParam == "" {
			return nil
		}
		_, ok := apiTableByParam(tableParam)
		if !ok {
			page.SetParam("table", "") // not a table: the header field refuses it
		}
		return nil
	})

	pages.OnFindRecords(apiEndpointsPageID, func(rec *gtables.APIEndpoint, page *pages.Open) error {
		return fillAPIEndpoints(rec, page.Param("base_url"), page.Param("table"))
	})
}

// apiTableByParam returns the table a Table ID parameter names: its number, or its name
func apiTableByParam(param string) (int, bool) {
	tableID, err := strconv.Atoi(strings.TrimSpace(param))
	if err != nil {
		id, found := gtables.TableIDByName(strings.TrimSpace(param))
		return id, found
	}
	_, ok := gtables.RegistryNameByID(tableID)
	return tableID, ok
}

// fillAPIEndpoints writes the addresses into the temporary record: every table's (or the one
// table's) table API, then the document attachments
func fillAPIEndpoints(rec *gtables.APIEndpoint, baseURL, tableParam string) error {
	language := fcodeunits.CurrentLanguage()
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	var tableIDs []int
	if tableParam != "" {
		tableID, ok := apiTableByParam(tableParam)
		if !ok {
			return nil
		}
		tableIDs = append(tableIDs, tableID)
	} else {
		tableIDs = apiTableIDs()
	}

	var records []*gtables.APIEndpoint
	add := func(endpoint APIEndpoint, tableID int, tableName, tableCaption string) {
		line := gtables.NewAPIEndpoint(rec)
		line.Entry_no = len(records) + 1
		line.Method = types.Code(endpoint.Method)
		line.Url = types.Text(system.CopyStr(baseURL+endpoint.Path, 1, 250))
		line.Table_id = tableID
		line.Table_name = types.Text(tableName)
		line.Table_caption = types.Text(system.CopyStr(tableCaption, 1, 100))
		line.Description = types.Text(system.CopyStr(i18n.GetInstance().Message(endpoint.DescriptionKey, language), 1, 250))
		line.Permission = endpoint.Permission
		line.Base_url = types.Text(system.CopyStr(baseURL, 1, 250))
		line.Object_type = objectTypeTable
		records = append(records, line)
	}

	for _, tableID := range tableIDs {
		tableName, _ := gtables.RegistryNameByID(tableID)
		caption := apiTableCaption(tableID, tableName, language)
		for _, endpoint := range TableEndpoints(tableName) {
			add(endpoint, tableID, tableName, caption)
		}
	}

	attachmentTable := ""
	attachmentTableID := 0
	if len(tableIDs) == 1 {
		attachmentTableID = tableIDs[0]
		attachmentTable, _ = gtables.RegistryNameByID(attachmentTableID)
	}
	attachmentCaption := apiTableCaption(gtables.DocumentAttachmentTableID, "Document_Attachment", language)
	for _, endpoint := range AttachmentEndpoints(attachmentTable, attachmentTableID) {
		add(endpoint, gtables.DocumentAttachmentTableID, "Document_Attachment", attachmentCaption)
	}
	return rec.InsertAll(records, false)
}

// apiTableIDs returns the numbers of every table, sorted
func apiTableIDs() []int {
	seen := map[int]bool{}
	var ids []int
	for _, name := range gtables.ListTableNames() {
		id, ok := gtables.TableIDByName(name)
		if ok && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	sort.Ints(ids)
	return ids
}

// apiTableCaption returns a table's caption in the language
func apiTableCaption(tableID int, tableName, language string) string {
	rec, ok := gtables.NewRecordByID(tableID)
	if !ok {
		return tableName
	}
	captioner, ok := rec.(interface {
		TableCaption(language ...string) string
	})
	if !ok {
		return tableName
	}
	return captioner.TableCaption(language)
}

// TableEndpoints returns a table's addresses in the table API: a setup table's record has no
// key, a posted table is neither inserted nor deleted through it (refusePosted)
func TableEndpoints(tableName string) []APIEndpoint {
	base := "/api/tables/" + tableName
	setup := false
	factory, ok := gtables.GetTableFactory(tableName)
	if ok {
		setup = factory().IsSetupTable()
	}
	posted := pages.GetTableMetadata().IsPosted(tableName)
	permissions := gtables.APIEndpoint_Permission

	endpoints := []APIEndpoint{
		{"GET", base + "/list", permissions.Read, "API_ENDPOINT_LIST"},
	}
	if setup {
		endpoints = append(endpoints,
			APIEndpoint{"GET", base + "/card", permissions.Read, "API_ENDPOINT_SETUP_CARD"},
			APIEndpoint{"PUT", base + "/modify", permissions.Modify, "API_ENDPOINT_SETUP_MODIFY"},
		)
		return endpoints
	}
	endpoints = append(endpoints, APIEndpoint{"GET", base + "/card/<key>", permissions.Read, "API_ENDPOINT_CARD"})
	if !posted {
		endpoints = append(endpoints, APIEndpoint{"POST", base + "/insert", permissions.Insert, "API_ENDPOINT_INSERT"})
	}
	endpoints = append(endpoints, APIEndpoint{"PUT", base + "/modify/<key>", permissions.Modify, "API_ENDPOINT_MODIFY"})
	if !posted {
		endpoints = append(endpoints, APIEndpoint{"DELETE", base + "/delete/<key>", permissions.Delete, "API_ENDPOINT_DELETE"})
	}
	return endpoints
}

// AttachmentEndpoints returns the document attachment addresses; with a table its name and
// number are in the addresses that find a record's files
func AttachmentEndpoints(tableName string, tableID int) []APIEndpoint {
	table := "<table>"
	recordTable := "<table id>"
	if tableName != "" {
		table = tableName
		recordTable = strconv.Itoa(tableID)
	}
	permissions := gtables.APIEndpoint_Permission
	return []APIEndpoint{
		{"GET", "/api/attachments?table=" + table + "&key=<key>", permissions.Read, "API_ENDPOINT_ATTACHMENTS_LIST"},
		{"GET", "/api/attachments?record_id=" + recordTable + ":<key>", permissions.Read, "API_ENDPOINT_ATTACHMENTS_LIST_ID"},
		{"POST", "/api/attachments", permissions.Modify, "API_ENDPOINT_ATTACHMENTS_ATTACH"},
		{"GET", "/api/attachments/<entry_no>/download", permissions.Read, "API_ENDPOINT_ATTACHMENTS_DOWNLOAD"},
		{"GET", "/api/attachments/<entry_no>/preview", permissions.Read, "API_ENDPOINT_ATTACHMENTS_PREVIEW"},
		{"DELETE", "/api/attachments/<entry_no>", permissions.Modify, "API_ENDPOINT_ATTACHMENTS_DELETE"},
	}
}
