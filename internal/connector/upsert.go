package connector

import "context"

// UpsertExecutor is an optional capability for atomic primary-key upserts.
type UpsertExecutor interface {
	UpsertRecords(ctx context.Context, table string, records []map[string]interface{}) (int64, error)
}
