package objects

import (
	"database/sql"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/hansjlachmann/goeasyerp/backend/foundation/database"
)

// varcharType is the length of a column definition's VARCHAR(n) type.
var varcharType = regexp.MustCompile(`(?i)^\s*\S+\s+VARCHAR\((\d+)\)`)

// textType matches a column definition of the unlimited TEXT type.
var textType = regexp.MustCompile(`(?i)^\s*\S+\s+TEXT\b`)

// widenColumns makes the text columns of an existing table as wide as the table definition
// says (PostgreSQL; SQLite stores text without a length). A field whose length grew in the YAML
// keeps its old VARCHAR(n) column otherwise, and values the definition allows are refused.
// Columns are only ever widened: a field whose length shrank keeps its wider column (the field
// check holds new values to the new length; narrowing could cut or refuse stored data) and is
// reported. Widening a VARCHAR changes only the table's definition: no rewrite, indexes kept.
func widenColumns(db *sql.DB, tableName string, schemaColumns map[string]string, dbType database.DBType) error {
	if dbType != database.DBTypePostgres {
		return nil
	}
	current, err := varcharLengths(db, tableName)
	if err != nil {
		return err
	}
	for column, def := range schemaColumns {
		length, ok := current[column]
		if !ok {
			continue // not a VARCHAR column in the database (or not there)
		}
		var newType string
		m := varcharType.FindStringSubmatch(def)
		if m != nil {
			want, err := strconv.Atoi(m[1])
			if err != nil {
				return fmt.Errorf("column %s: %w", column, err)
			}
			if want < length {
				fmt.Printf("  ! Column %s.%s is VARCHAR(%d), the definition says %d: kept wider\n", tableName, column, length, want)
				continue
			}
			if want == length {
				continue
			}
			newType = fmt.Sprintf("VARCHAR(%d)", want)
		} else {
			if !textType.MatchString(def) {
				continue // another type: a migration's job
			}
			newType = "TEXT"
		}
		stmt := fmt.Sprintf(`ALTER TABLE %s ALTER COLUMN %s TYPE %s`, quoteIdent(tableName), quoteIdent(column), newType)
		_, err := db.Exec(stmt)
		if err != nil {
			return fmt.Errorf("failed to widen column %s: %w", column, err)
		}
		fmt.Printf("  ↔ Widened column: %s.%s VARCHAR(%d) → %s\n", tableName, column, length, newType)
	}
	return nil
}

// varcharLengths is the length of every VARCHAR column of a PostgreSQL table, by lower-case name.
func varcharLengths(db *sql.DB, tableName string) (map[string]int, error) {
	rows, err := db.Query(`
		SELECT column_name, character_maximum_length FROM information_schema.columns
		WHERE table_schema = current_schema() AND table_name = $1
		  AND data_type = 'character varying' AND character_maximum_length IS NOT NULL
	`, tableName)
	if err != nil {
		return nil, fmt.Errorf("failed to get column lengths: %w", err)
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var name string
		var length int
		err := rows.Scan(&name, &length)
		if err != nil {
			return nil, fmt.Errorf("failed to scan column length: %w", err)
		}
		out[strings.ToLower(name)] = length
	}
	return out, rows.Err()
}

func quoteIdent(name string) string { return `"` + strings.ReplaceAll(name, `"`, `""`) + `"` }
