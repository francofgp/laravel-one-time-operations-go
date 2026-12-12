package onetime

import (
	"context"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// MigrationName is the name of the migration that creates the operations
// table. It matches the PHP package's migration, so an application that moves
// from PHP doesn't run it again.
const MigrationName = "2023_02_28_000000_create_one_time_operations_table"

// Values of the dispatched column.
const (
	DispatchedSync  = "sync"
	DispatchedAsync = "async"
)

// Record is a row of the operations table.
type Record struct {
	ID          int64      `db:"id"`
	Name        string     `db:"name"`
	Dispatched  string     `db:"dispatched"`
	ProcessedAt *time.Time `db:"processed_at"`
}

// migration creates the table with the PHP package's columns.
func (p *Package) migration() db.Migration {
	return db.Migration{
		Name: MigrationName,
		Run: func(ctx context.Context) error {
			return schema.Create(p.on(ctx), p.cfg.Table, func(table *schema.Blueprint) {
				table.BigIncrements("id")
				table.String("name")
				table.Enum("dispatched", DispatchedSync, DispatchedAsync)
				table.Timestamp("processed_at").Nullable()
			})
		},
	}
}

// on binds ctx to the table's connection.
func (p *Package) on(ctx context.Context) context.Context {
	if p.cfg.Connection == "" {
		return ctx
	}

	return db.Connection(ctx, p.cfg.Connection)
}

// Records returns the rows of the operations table in the order they were
// written.
func (p *Package) Records(ctx context.Context) ([]Record, error) {
	return db.Table(p.cfg.Table).OrderBy("id").Get[Record](p.on(ctx))
}

// processed returns the latest row for the operation named name.
func (p *Package) processed(ctx context.Context, name string) (Record, bool, error) {
	records, err := db.Table(p.cfg.Table).WhereEq("name", name).OrderByDesc("id").Get[Record](p.on(ctx))
	if err != nil || len(records) == 0 {
		return Record{}, false, err
	}

	return records[0], true, nil
}

// store records that the operation named name was dispatched. Like the PHP
// package, it writes a new row each time.
func (p *Package) store(ctx context.Context, name string, async bool) error {
	dispatched := DispatchedSync
	if async {
		dispatched = DispatchedAsync
	}

	return db.Table(p.cfg.Table).Insert(p.on(ctx), db.Values{
		"name":         name,
		"dispatched":   dispatched,
		"processed_at": date.Now(ctx),
	})
}

// pending returns the operations without a row, in name order.
func (p *Package) pending(ctx context.Context) ([]Operation, error) {
	records, err := p.Records(ctx)
	if err != nil {
		return nil, err
	}
	done := make(map[string]bool, len(records))
	for _, record := range records {
		done[record.Name] = true
	}
	var pending []Operation
	for _, operation := range p.operations {
		if !done[operation.Name] {
			pending = append(pending, operation)
		}
	}

	return pending, nil
}
