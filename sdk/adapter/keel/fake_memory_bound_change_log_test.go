package keel

import (
	"context"

	kmodel "github.com/nauticana/keel/model"
	"github.com/nauticana/keel/port"
)

// memoryBoundChangeLog records into its transaction, as keel's database change log bound to one does.
type memoryBoundChangeLog struct {
	port.TableLogger
	tx *memoryBoundTx
}

func (l *memoryBoundChangeLog) LogChange(_ context.Context, change *kmodel.TableChangeLog) error {
	if l.tx.db.failChangeLog != nil {
		return l.tx.db.failChangeLog
	}
	l.tx.pending = append(l.tx.pending, change)
	return nil
}

var _ port.TableLogger = (*memoryBoundChangeLog)(nil)
