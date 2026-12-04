package keel

import (
	"context"

	kmodel "github.com/nauticana/keel/model"
	"github.com/nauticana/keel/port"
)

// memoryChangeLog records outside the save's transaction, as a logger that is not the database does.
type memoryChangeLog struct {
	port.TableLogger
	db *memoryDB
}

func (l *memoryChangeLog) LogChange(_ context.Context, change *kmodel.TableChangeLog) error {
	if l.db.failChangeLog != nil {
		return l.db.failChangeLog
	}
	l.db.changes = append(l.db.changes, change)
	return nil
}

var _ port.TableLogger = (*memoryChangeLog)(nil)
