# One-Time Operations for Laravel for Go

[![Latest version](https://img.shields.io/github/v/release/francofgp/laravel-one-time-operations-go?style=flat-square)](https://github.com/francofgp/laravel-one-time-operations-go/releases)
[![Tests](https://img.shields.io/github/actions/workflow/status/francofgp/laravel-one-time-operations-go/ci.yml?branch=main&style=flat-square)](https://github.com/francofgp/laravel-one-time-operations-go/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/francofgp/laravel-one-time-operations-go.svg)](https://pkg.go.dev/github.com/francofgp/laravel-one-time-operations-go)

Run operations once after a deployment, just like you do with migrations.

A [Laravel for Go](https://github.com/laravel/go-framework) port of
[timokoerber/laravel-one-time-operations](https://github.com/TimoKoerber/laravel-one-time-operations).
Same commands, same flags, and the same `operations` table, so an application moving from PHP to Go
keeps the record of what already ran.

Use it for the work that has to happen once in every environment and doesn't belong in a migration:
filling a new column for existing rows, sending a one-off email to existing users, rebuilding a search
index after a schema change.

## Installation

Requires Go 1.27 and `go.laravel.com` v0.3 or later.

```shell
go get github.com/francofgp/laravel-one-time-operations-go
```

Install the package in `bootstrap/app.go`. Your application has no operations yet, so start with `nil`:

```go
import (
	onetime "github.com/francofgp/laravel-one-time-operations-go"
	laravel "go.laravel.com"
)

func Options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{onetime.New(nil)},
		// ...
	}
}
```

Create the `operations` table and your first operation, which starts the `operations.All` list in
`operations/operations.go`:

```shell
laravel migrate
laravel operations:make BackfillSlugs
```

Then pass that list to the package:

```go
import "app/operations"

Packages: []laravel.Package{onetime.New(operations.All)},
```

## Usage

### Create operations

```shell
laravel operations:make <name>
laravel operations:make <name> -e|--essential   # without the Sync, Queue and Tag attributes
laravel make:operation <name>                   # alias
```

`operations:make` writes `operations/2026_12_11_120000_backfill_slugs.go` and adds the operation to
the end of `All` in `operations/operations.go`:

```go
package operations

import (
	"context"

	onetime "github.com/francofgp/laravel-one-time-operations-go"
	"go.laravel.com/db"
)

var backfillSlugs = onetime.Operation{
	Name: "2026_12_11_120000_backfill_slugs",
	// Sync processes the operation right away instead of dispatching it
	// to the queue.
	Sync: false,
	// Queue is the queue that the job will be dispatched to. Empty uses
	// the queue connection's default queue.
	Queue: "",
	// Tag is a name that this operation can be filtered by.
	Tag: "",
	// Process processes the operation.
	Process: func(ctx context.Context) error {
		_, err := db.Exec(ctx, "update posts set slug = lower(replace(title, ' ', '-')) where slug is null")
		return err
	},
}
```

| Field | Default | What it does |
| --- | --- | --- |
| `Process` | required | The work. Its `ctx` carries your application. |
| `Sync` | `false` | `false` dispatches the operation to the queue, `true` runs it inside the command. |
| `Queue` | the connection's default | The queue the job is dispatched to. |
| `Tag` | none | A name that `operations:process --tag` filters by. |

To change the layout of new operations, put your own in `stubs/one-time-operation.go.stub`, beneath the
application's base path. It's a [`text/template`](https://pkg.go.dev/text/template) that receives
`{{.Package}}`, `{{.Import}}` (this module's import path), `{{.Variable}}` and `{{.Name}}`, and its result
has to be valid Go:

```go
package {{.Package}}

import (
	"context"

	onetime "{{.Import}}"
)

var {{.Variable}} = onetime.Operation{
	Name: "{{.Name}}",
	Tag:  "data",
	Process: func(ctx context.Context) error {
		return nil
	},
}
```

### Process operations

Run it in your deployment, after `migrate`:

```shell
laravel operations:process                      # every pending operation
laravel operations:process <name>               # one operation; asks before running it again
laravel operations:process --sync               # run every operation inside the command
laravel operations:process --async              # dispatch every operation to the queue
laravel operations:process --queue=<name>       # dispatch to this queue
laravel operations:process --tag=<tag>          # only operations with this tag (repeatable)
laravel operations:process --test               # run without recording, so you can run it again
laravel operations:process --isolated           # skip while another --isolated run holds the lock
laravel operations:process --isolated=12        # skip it and exit with status 12
```

`--isolated` takes a cache lock for up to an hour, so only one `--isolated` run processes operations at a
time; another one prints "The [operations:process] command is already running." and exits with status 0,
or with the status you give it. If more than one server deploys at once, run `operations:process --isolated`
on each: without it, every server dispatches the pending operations. The lock is in the cache, so the
servers need a shared cache store such as `database` or `redis`. A deployment script looks like this:

```shell
laravel migrate --force
laravel operations:process --isolated
```

A mistake on the command line, such as `--sync --async` or an operation that doesn't exist, prints the PHP
package's message and exits with status 1 without being reported to your error tracker. A failing
operation is reported, as any error of the application.

Operations run in name order, which is the order you created them in. An operation counts as
processed once it is dispatched: like the PHP package, an asynchronous operation is recorded when its
job is queued, not when the job finishes. The `dispatched` column says which ones went to the queue.

### Show operations

```shell
laravel operations:show                         # every operation
laravel operations:show pending processed disposed
```

`disposed` operations are in the table but no longer in `All`.

### Configuration

| Variable | Default | Sets |
| --- | --- | --- |
| `ONE_TIME_OPERATIONS_DIRECTORY` | `operations` | Where `operations:make` writes operations, beneath the application's base path (no absolute paths or `..`) |
| `ONE_TIME_OPERATIONS_TABLE` | `operations` | The table that records processed operations |
| `ONE_TIME_OPERATIONS_CONNECTION` | the default connection | The database connection of that table, one of `config.Database.Connections` |

Migrations in Laravel for Go run on the connection that `migrate` targets, so when the table lives on a
named connection, create it there with `laravel migrate --database=<name>`. A connection that isn't in
`config.Database.Connections` stops the application from starting.

You may also change the settings in code:

```go
onetime.New(operations.All, func(cfg *onetime.Config) {
	cfg.Table = "one_time_operations"
})
```

## Moving from PHP

The table, its columns, the operation names and the migration name
(`2023_02_28_000000_create_one_time_operations_table`) are the PHP package's. Point the Go application
at the same database and it skips the migration and the operations that already ran. The table that
either framework creates is the same on SQLite and PostgreSQL. On MySQL, `processed_at` is `datetime(6)`
when Go creates it and `timestamp` when PHP does: each framework's schema builder picks its own type for
timestamp columns. Port each
pending operation's `process()` body to an `onetime.Operation` with the same `Name` (the PHP file name
without `.php`).

## Differences from the PHP package

- **Operations are compiled code.** PHP finds operations by reading the operations directory. In Go
  they live in the `All` list, which `operations:make` keeps up to date, as `make:migration` does for
  migrations in Laravel for Go. To dispose of an operation, take it out of `All` (and delete its file)
  instead of only deleting the file.
- **Settings come from the environment or `New`.** There's no `config/one-time-operations.php` to
  publish: set `ONE_TIME_OPERATIONS_*` or pass a function to `onetime.New`.
- **`Process` takes a `ctx` and returns an error.** A failing synchronous operation stops
  `operations:process` and isn't recorded.
- **`Sync` instead of `$async`.** Go's zero value is `false`, so operations are asynchronous by
  default, as in PHP.
- **The table's connection.** PHP's migration creates the table on the configured connection. In Go,
  migrations run on the connection `migrate` targets, so a named connection needs
  `migrate --database=<name>`.
- **`Queue` is empty by default** and uses the queue connection's default queue. PHP's default is
  `'default'`.
- **`operations:make` keeps variable names unique.** Making `BackfillSlugs` twice gives the second one
  `backfillSlugs2`, since each operation is a variable in the same Go package. It also avoids Go's
  predeclared names, so `operations:make string` declares `string2`.
- **Operation names start with the UTC time**, as `make:migration` names do in Laravel for Go. PHP uses
  the application's timezone, which is UTC by default.
- **Dashes become underscores.** `operations:make narf-puit` is `…_narf_puit`, where PHP keeps
  `…_narf-puit`.
- **The custom stub is `stubs/one-time-operation.go.stub`**, a `text/template` of Go code, instead of
  PHP's `stubs/one-time-operation.stub`.
- **`--tag` needs a value.** `--tag` alone is a command-line error instead of the "empty tags" error,
  and `--tag=0` is a tag named `0`, where PHP treats it as empty.
- **`.php` and `.go` are taken off a name** in `operations:process <name>`. PHP's `rtrim('.php')` takes
  off any trailing `.`, `p` and `h` characters, so a name such as `..._refresh` loses its last letter
  there; Go doesn't copy that.
- **`operations:show` prints a table.**

`parity.toml` lists every ability of the PHP package and the test that covers it.

A Go application and a PHP application can share the database: either one skips the migration and the
operations that the other processed, and reads the other's rows. This was checked on MySQL with the table
created by each side.

## Testing

```shell
go test ./...                                                  # in-memory SQLite
TEST_DATABASE_URL=postgres://postgres@127.0.0.1/laravel go test ./...
TEST_DATABASE_URL=mysql://root@127.0.0.1/laravel go test ./...
DB=sqlite compat/run.sh                                        # a PHP app and a Go app sharing a database
```

## Changelog

Please see [CHANGELOG](CHANGELOG.md) for what has changed recently.

## Contributing

Please see [CONTRIBUTING](CONTRIBUTING.md) for details. Coding agents should read [AGENTS.md](AGENTS.md).

## Security Vulnerabilities

Please review [the security policy](SECURITY.md) on how to report security vulnerabilities.

## Credits

- [Timo Körber](https://github.com/TimoKoerber), author of the PHP package
- [Franco Giuliano Pértile](https://github.com/francofgp)
- [All Contributors](https://github.com/francofgp/laravel-one-time-operations-go/graphs/contributors)

## License

The MIT License (MIT). Please see [License File](LICENSE.md) for more information. Based on
[timokoerber/laravel-one-time-operations](https://github.com/TimoKoerber/laravel-one-time-operations) by
Timo Körber.
