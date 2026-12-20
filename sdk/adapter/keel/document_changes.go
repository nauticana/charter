package keel

import (
	"context"
	"fmt"

	"github.com/nauticana/keel/common"
	kmodel "github.com/nauticana/keel/model"
	"github.com/nauticana/keel/port"
)

// documentChanges records the in-place updates of documents whose kind table has keel's table_setting.log_changes
// set, one change per document holding it before and after. A record is made before the save commits, so a failed
// record rolls the save back; it commits with the save when the transaction is a keel port.TxChangeLog.
type documentChanges struct {
	db port.DatabaseRepository
}

func (c documentChanges) logs(table string) bool {
	def := c.db.GetTableDefinition(table)
	return def != nil && def.LogChanges
}

// record refuses a logged table without a change log, so no update goes unrecorded. CreatedBy is the session user,
// 0 for a system caller.
func (c documentChanges) record(ctx context.Context, tx port.QueryService, partner int64, table string, key objKey, before, after map[string]any) error {
	logger := c.db.ChangeLog()
	if bound, ok := tx.(port.TxChangeLog); ok {
		logger = bound.ChangeLog()
	}
	if logger == nil {
		return fmt.Errorf("%w: %s logs changes", ErrNoChangeLog, table)
	}
	c.redact(before)
	c.redact(after)
	session, _ := common.CallerSessionFromContext(ctx)
	change := &kmodel.TableChangeLog{TableName: table, RecordKey: key.String(), Action: kmodel.ChangeUpdate,
		OldData: before, NewData: after, PartnerID: partner, CreatedBy: int(session.UserID), RequestID: common.RequestIDFromContext(ctx)}
	if err := logger.LogChange(ctx, change); err != nil {
		return fmt.Errorf("%s %s: %w", table, key, err)
	}
	return nil
}

// redact applies keel's storage redaction to every string of a composed document, in place.
func (c documentChanges) redact(v any) any {
	switch v := v.(type) {
	case string:
		return common.RedactForStorage(v)
	case map[string]any:
		for k, item := range v {
			v[k] = c.redact(item)
		}
	case []any:
		for i, item := range v {
			v[i] = c.redact(item)
		}
	}
	return v
}
