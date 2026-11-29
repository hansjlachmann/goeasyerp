package handlers

import (
	"github.com/gofiber/fiber/v2"

	apperrors "github.com/hansjlachmann/goeasyerp/backend/foundation/errors"
	ftables "github.com/hansjlachmann/goeasyerp/backend/foundation/tables"
)

// Compact answers of the table API (compact=true on /list and /card), for integrations: no
// captions block, and with a fields list each record holds only those fields and its primary
// key. Without compact the answer is the one the pages use — they send fields only to limit the
// FlowFields calculated and still need every field of the record.

// isCompact reports whether the request asks for a compact answer
func isCompact(c *fiber.Ctx) bool {
	return c.QueryBool("compact", false)
}

// checkCompactFields refuses a field the table does not have or never sends (sensitive): an
// integration's typing mistake would otherwise just leave the field out of the answer.
func checkCompactFields(table ftables.Table, fields []string, tableCaption string) *apperrors.AppError {
	known := make(map[string]bool)
	for _, f := range table.GetFields() {
		if !f.Sensitive {
			known[f.Name] = true
		}
	}
	for _, name := range fields {
		if !known[name] {
			return apperrors.UnknownField(name, tableCaption)
		}
	}
	return nil
}

// compactRecord keeps the fields asked for and the primary key fields of a record; no fields
// keeps the record as it is
func compactRecord(table ftables.Table, record map[string]interface{}, fields []string) map[string]interface{} {
	if len(fields) == 0 {
		return record
	}
	out := make(map[string]interface{}, len(fields)+2)
	for _, f := range table.GetFields() {
		if f.PrimaryKey {
			if v, ok := record[f.Name]; ok {
				out[f.Name] = v
			}
		}
	}
	for _, name := range fields {
		if v, ok := record[name]; ok {
			out[name] = v
		}
	}
	return out
}
