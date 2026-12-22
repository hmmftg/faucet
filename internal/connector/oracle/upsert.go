package oracle

import (
	"context"
	"fmt"
	"strings"
)

// BuildUpsert builds a single-record Oracle 19c MERGE. Conflict columns
// must identify a unique key and cannot be updated by MERGE.
func (c *OracleConnector) BuildUpsert(_ context.Context, table string, record map[string]interface{}, keys []string) (string, []interface{}, error) {
	if table == "" || len(record) == 0 || len(keys) == 0 {
		return "", nil, fmt.Errorf("table, record and conflict keys are required")
	}
	keySet := make(map[string]bool, len(keys))
	var matches []string
	for _, key := range keys {
		if key == "" || keySet[key] || record[key] == nil || isEmptyUpsertKey(record[key]) {
			return "", nil, fmt.Errorf("missing, empty or duplicate conflict key %q", key)
		}
		keySet[key] = true
		q := c.QuoteIdentifier(key)
		matches = append(matches, "t."+q+" = s."+q)
	}
	columns := make([]string, 0, len(record))
	for col := range record {
		if col == "" {
			return "", nil, fmt.Errorf("empty column name")
		}
		columns = append(columns, col)
	}
	sortStrings(columns)
	var source, insertCols, values, updates []string
	args := make([]interface{}, 0, len(columns))
	for i, col := range columns {
		q := c.QuoteIdentifier(col)
		source = append(source, fmt.Sprintf(":%d AS %s", i+1, q))
		insertCols = append(insertCols, q)
		values = append(values, "s."+q)
		args = append(args, record[col])
		if !keySet[col] {
			updates = append(updates, "t."+q+" = s."+q)
		}
	}
	stmt := "MERGE INTO " + c.QuoteIdentifier(c.schemaName) + "." + c.QuoteIdentifier(table) +
		" t USING (SELECT " + strings.Join(source, ", ") + " FROM DUAL) s ON (" + strings.Join(matches, " AND ") + ")"
	if len(updates) > 0 {
		stmt += " WHEN MATCHED THEN UPDATE SET " + strings.Join(updates, ", ")
	}
	stmt += " WHEN NOT MATCHED THEN INSERT (" + strings.Join(insertCols, ", ") + ") VALUES (" + strings.Join(values, ", ") + ")"
	return stmt, args, nil
}

func isEmptyUpsertKey(value interface{}) bool {
	switch v := value.(type) {
	case string:
		return v == ""
	case []byte:
		return len(v) == 0
	default:
		return false
	}
}

// UpsertRecords executes a batch atomically using the table primary key.
// All statements are validated before opening the transaction.
func (c *OracleConnector) UpsertRecords(ctx context.Context, table string, records []map[string]interface{}) (int64, error) {
	if len(records) == 0 {
		return 0, fmt.Errorf("at least one record is required")
	}
	schema, err := c.IntrospectTable(ctx, table)
	if err != nil {
		return 0, err
	}
	if len(schema.PrimaryKey) == 0 {
		return 0, fmt.Errorf("upsert requires a primary key")
	}
	columns := make(map[string]bool, len(schema.Columns))
	for _, col := range schema.Columns {
		columns[col.Name] = true
	}
	type statement struct {
		sql string
		args []interface{}
	}
	statements := make([]statement, 0, len(records))
	for _, record := range records {
		for col := range record {
			if !columns[col] {
				return 0, fmt.Errorf("unknown column %q", col)
			}
		}
		sql, args, err := c.BuildUpsert(ctx, table, record, schema.PrimaryKey)
		if err != nil {
			return 0, err
		}
		statements = append(statements, statement{sql: sql, args: args})
	}
	tx, err := c.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	var affected int64
	for _, stmt := range statements {
		result, err := tx.ExecContext(ctx, stmt.sql, stmt.args...)
		if err != nil {
			return 0, err
		}
		n, err := result.RowsAffected()
		if err != nil {
			return 0, err
		}
		affected += n
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return affected, nil
}
