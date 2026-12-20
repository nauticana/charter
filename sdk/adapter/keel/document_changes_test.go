package keel

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/nauticana/keel/common"
	kmodel "github.com/nauticana/keel/model"

	"github.com/nauticana/charter/sdk/corpus"
	"github.com/nauticana/charter/sdk/model"
)

func TestDocumentStoreRecordsUpdatesOfLoggedKinds(t *testing.T) {
	store, db := newDocumentStore(t)
	db.logged = map[string]bool{"organization_unit": true}
	ctx := common.WithRequestID(common.WithCallerSession(context.Background(), common.CallerSession{UserID: 42, PartnerID: partner}), "req-7")

	if err := store.Save(ctx, partner, edited(t, store, "OU-FINANCE", "name", "Finance and Treasury")); err != nil {
		t.Fatal(err)
	}
	if len(db.changes) != 1 {
		t.Fatalf("changes = %d, want one per updated document", len(db.changes))
	}
	c := db.changes[0]
	if c.TableName != "organization_unit" || c.Action != kmodel.ChangeUpdate || c.RecordKey != (objKey{NS: ns, ID: "OU-FINANCE"}).String() ||
		c.PartnerID != partner || c.CreatedBy != 42 || c.RequestID != "req-7" {
		t.Fatalf("change = %+v", c)
	}
	if c.OldData["name"] == "Finance and Treasury" || c.NewData["name"] != "Finance and Treasury" || c.OldData["id"] != "OU-FINANCE" {
		t.Fatalf("images: before %v after %v", c.OldData["name"], c.NewData["name"])
	}

	if err := store.Save(ctx, partner, edited(t, store, "OU-FINANCE", "name", "Finance and Treasury")); err != nil || len(db.changes) != 1 {
		t.Fatalf("a replay is recorded: %d %v", len(db.changes), err)
	}
	if err := store.Save(ctx, partner, edited(t, store, "OU-SALES-OPERATIONS", "name", "Sales Operations and Excellence")); err != nil {
		t.Fatal(err)
	}
	if got := db.changes[len(db.changes)-1].RecordKey; got != (objKey{NS: ns, ID: "OU-SALES-OPERATIONS"}).String() {
		t.Fatalf("second update recorded as %q", got)
	}
}

func TestDocumentStoreSkipsKindsThatDoNotLog(t *testing.T) {
	store, db := newDocumentStore(t)
	db.noChangeLog = true
	if err := store.Save(context.Background(), partner, edited(t, store, "OU-FINANCE", "name", "Finance and Treasury")); err != nil {
		t.Fatal(err)
	}
	if len(db.changes) != 0 {
		t.Fatalf("an unlogged table recorded %d changes", len(db.changes))
	}
}

func TestDocumentStoreRefusesUnrecordedUpdates(t *testing.T) {
	for name, setup := range map[string]func(*memoryDB){
		"no change log": func(db *memoryDB) { db.noChangeLog = true },
		"record fails":  func(db *memoryDB) { db.failChangeLog = errors.New("log down") },
	} {
		t.Run(name, func(t *testing.T) {
			store, db := newDocumentStore(t)
			db.logged = map[string]bool{"organization_unit": true}
			setup(db)
			err := store.Save(context.Background(), partner, edited(t, store, "OU-FINANCE", "name", "Finance and Treasury"))
			if err == nil || (db.noChangeLog && !errors.Is(err, ErrNoChangeLog)) {
				t.Fatalf("save = %v, want refused", err)
			}
			got, err := store.Source(partner).Fetch(context.Background(), corpus.DocumentKey{Namespace: ns, ID: "OU-FINANCE"})
			if err != nil || got.Name == "Finance and Treasury" || len(db.changes) != 0 {
				t.Fatalf("an unrecorded update committed: %+v %v", got, err)
			}
		})
	}
}

// TestDocumentChangesCommitWithABoundChangeLog checks that a transaction carrying the change log receives the
// record, so it is published by the save's commit and lost with a failed one.
func TestDocumentChangesCommitWithABoundChangeLog(t *testing.T) {
	store, db := newDocumentStore(t)
	db.logged = map[string]bool{"organization_unit": true}
	db.boundChangeLog = true

	db.failCommit = true
	if err := store.Save(context.Background(), partner, edited(t, store, "OU-FINANCE", "name", "Finance and Treasury")); err == nil || len(db.changes) != 0 {
		t.Fatalf("a failed commit kept %d records: %v", len(db.changes), err)
	}
	db.failCommit = false
	if err := store.Save(context.Background(), partner, edited(t, store, "OU-FINANCE", "name", "Finance and Treasury")); err != nil {
		t.Fatal(err)
	}
	if len(db.changes) != 1 || db.changes[0].NewData["name"] != "Finance and Treasury" {
		t.Fatalf("changes = %+v", db.changes)
	}

	db.noChangeLog = true
	err := store.Save(context.Background(), partner, edited(t, store, "OU-FINANCE", "name", "Treasury"))
	if !errors.Is(err, ErrNoChangeLog) || len(db.changes) != 1 {
		t.Fatalf("save without a bound change log = %v, %d records", err, len(db.changes))
	}
}

func TestDocumentStoreRecordsNothingOfARefusedBatch(t *testing.T) {
	store, db := newDocumentStore(t)
	db.logged = map[string]bool{"organization_unit": true}
	measure := edited(t, store, "OM-OE-RESOLUTION-TIME", "currency", "JPY")
	measure.Value.(map[string]any)["currencyExponent"] = 2
	delete(measure.Value.(map[string]any), "unit")
	err := store.Save(context.Background(), partner, edited(t, store, "OU-FINANCE", "name", "Finance and Treasury"), measure)
	if !errors.Is(err, ErrCurrencyExponent) || len(db.changes) != 0 {
		t.Fatalf("a refused batch recorded %d changes: %v", len(db.changes), err)
	}
}

func TestDocumentChangesAreRedacted(t *testing.T) {
	store, db := newDocumentStore(t)
	db.logged = map[string]bool{"organization_unit": true}
	if err := store.Save(context.Background(), partner, edited(t, store, "OU-FINANCE", "name", "Finance password=hunter2")); err != nil {
		t.Fatal(err)
	}
	if got := db.changes[0].NewData["name"]; got != "Finance password=[redacted]" {
		t.Errorf("recorded name = %q", got)
	}
	nested := map[string]any{"contacts": []any{map[string]any{"note": "token=abc123", "count": int64(2)}}}
	documentChanges{}.redact(nested)
	if got := nested["contacts"].([]any)[0].(map[string]any); got["note"] != "token=[redacted]" || got["count"] != int64(2) {
		t.Errorf("nested image = %v", got)
	}
}

func TestDocumentStoreRecordsNoInsertOrVersion(t *testing.T) {
	store, db := newDocumentStore(t)
	db.logged = map[string]bool{"organization_unit": true, "process_task": true, "process_task_version": true}
	if err := store.Save(context.Background(), partner, edited(t, store, "TASK-OE-DETECT", "taskDefinitionVersion", "2")); err != nil {
		t.Fatal(err)
	}
	unit := edited(t, store, "OU-FINANCE", "id", "OU-TREASURY")
	if err := store.Save(context.Background(), partner, unit); err != nil {
		t.Fatal(err)
	}
	if len(db.changes) != 0 {
		t.Fatalf("new documents and versions recorded %d changes; the store keeps them", len(db.changes))
	}
}

// runtimeInstanceKinds change state as work runs; their history is in action records, so they are not logged.
var runtimeInstanceKinds = []model.Kind{model.KindProcessInstance, model.KindTaskInstance}

// TestSeedsLogEveryKindUpdatedInPlace checks that the seeds set log_changes on the table of every kind the store
// updates in place, runtime instances aside, and on no other table.
func TestSeedsLogEveryKindUpdatedInPlace(t *testing.T) {
	want := map[string]bool{}
	for _, k := range kindSpecs {
		if !k.versioned() && !k.once && !slices.Contains(evidenceKinds, k.kind) && !slices.Contains(runtimeInstanceKinds, k.kind) {
			want[k.root.name] = true
		}
	}
	got := map[string]bool{}
	for _, sf := range charterSeeds(t) {
		for _, st := range sf.Seeds {
			if st.Table != "table_setting" {
				continue
			}
			for _, row := range st.Rows {
				if row[1] != true || got[row[0].(string)] {
					t.Errorf("table_setting row %v is not a single log_changes true", row)
				}
				got[row[0].(string)] = true
			}
		}
	}
	for table := range want {
		if !got[table] {
			t.Errorf("%s is updated in place but not seeded to log changes", table)
		}
	}
	for table := range got {
		if !want[table] {
			t.Errorf("%s is seeded to log changes but no kind updates it in place", table)
		}
	}
}
