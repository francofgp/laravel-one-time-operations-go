// Package migrations holds the migration that creates the one-time operations
// table, with the PHP package's name and columns.
package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// Name is the migration's name. It matches the PHP package's migration, so an
// application that moves from PHP doesn't run it again.
const Name = "2023_02_28_000000_create_one_time_operations_table"

// Create returns the migration that creates the operations table named table.
// Like every migration in Laravel for Go, it runs on the connection that
// migrate targets: a table on a named connection needs
// migrate --database=<name>.
func Create(table string) db.Migration {
	return db.Migration{
		Name: Name,
		Run: func(ctx context.Context) error {
			return schema.Create(ctx, table, func(table *schema.Blueprint) {
				table.BigIncrements("id")
				table.String("name")
				table.Enum("dispatched", "sync", "async")
				table.Timestamp("processed_at").Nullable()
			})
		},
	}
}
