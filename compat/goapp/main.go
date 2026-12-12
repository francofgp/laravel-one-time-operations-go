// Command goapp is the Laravel for Go application of the compatibility check
// (compat/run.sh): it shares a database with a Laravel PHP application that
// uses timokoerber/laravel-one-time-operations.
package main

import (
	"context"
	"log/slog"

	onetime "github.com/francofgp/laravel-one-time-operations-go"
	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
)

func operation(name string) onetime.Operation {
	return onetime.Operation{
		Name: name,
		Sync: true,
		Process: func(ctx context.Context) error {
			slog.InfoContext(ctx, "Go ran "+name)
			return nil
		},
	}
}

func main() {
	laravel.Run(laravel.Options{
		Drivers: []db.Driver{sqlite.Driver, postgres.Driver, mysql.Driver},
		Packages: []laravel.Package{onetime.New([]onetime.Operation{
			operation("2026_12_12_010409_backfill_slugs"),
			operation("2026_12_12_010411_notify_users"),
		})},
	})
}
