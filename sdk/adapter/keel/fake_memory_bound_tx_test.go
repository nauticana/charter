package keel

import (
	"context"

	kmodel "github.com/nauticana/keel/model"
	"github.com/nauticana/keel/port"
)

// memoryBoundTx is a transaction whose change log writes through it: records are published by its commit.
type memoryBoundTx struct {
	*memoryTx
	pending []*kmodel.TableChangeLog
}

func (tx *memoryBoundTx) ChangeLog() port.TableLogger {
	if tx.db.noChangeLog {
		return nil
	}
	return &memoryBoundChangeLog{tx: tx}
}

func (tx *memoryBoundTx) Commit(ctx context.Context) error {
	if err := tx.memoryTx.Commit(ctx); err != nil {
		return err
	}
	tx.db.changes = append(tx.db.changes, tx.pending...)
	return nil
}

var (
	_ port.TxQueryService = (*memoryBoundTx)(nil)
	_ port.TxChangeLog    = (*memoryBoundTx)(nil)
)
