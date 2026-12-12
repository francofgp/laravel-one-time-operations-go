# AGENTS.md · laravel-one-time-operations-go

Port of `timokoerber/laravel-one-time-operations` (PHP) to Laravel for Go (`go.laravel.com`). See `README.md`.
PHP original, for reference: `../laravel-one-time-operations-php` (its `tests/Feature/OneTimeOperationCommandTest.php`
describes what the commands do). Research, plan and evidence: `../Workbench/projects/laravel-go/2026-12-primer-port/`.

## Commands

- `gofmt -w .` · `go vet ./...` · `go mod tidy -diff` · `go test -race ./...` before committing; CI runs them too, plus
  the tests on PostgreSQL and MySQL (`TEST_DATABASE_URL=...`), Windows and macOS, staticcheck, govulncheck,
  `go -C scripts/check-module-archive run .` and `compat/run.sh` (PHP and Go sharing a database; `DB=sqlite|mysql|postgres`,
  needs PHP 8.4 and Composer). `.github/workflows/nightly.yml` tests against go.laravel.com@0.x (the framework's development branch) every night.
- Actions are pinned by commit SHA with the version in a comment; Dependabot updates both.
- Go 1.27: `GOTOOLCHAIN=auto` downloads it when the installed Go is older.

## Structure

- `onetime.go`: `Operation`, `Config`, `Package`, `New`, `From`, `Register` (startup checks).
- `compat/`: the PHP compatibility check (`run.sh`) and its Go application (`goapp`, a nested module).
- `failure.go`: `failure`/`failf` for mistakes in the input or the application's files. Commands return them through
  `exit`, which prints the message and exits 1 without reporting it, as PHP does. Real errors are returned as they are.
- `store.go`: the operations table. `migrations/`: its migration (`migrations.Create(table)`, the PHP name in
  `migrations.Name`). `job.go`: `ProcessOperation`.
- `process.go`, `show.go`, `make.go`: the commands. Each mirrors the PHP command of the same name.
- Tests are in `package onetime_test` and use `newApp` (`helpers_test.go`): laraveltest on in-memory SQLite.

## Rules

- Parity with the PHP package is the point: same table, columns, migration name, command names, flags and messages.
  A deliberate difference goes to the README ("Differences") and to `parity.toml` as `diverged`.
- New behavior of a PHP ability gets a test, and its `[[ability]]` in `parity.toml` lists that test.
- Keep `go.laravel.com` on its latest release (Dependabot): the package-port directory ranks ports that fall two
  framework releases behind lower.
- Releases are consecutive patch tags (`v0.1.1`, `v0.1.2`, ...) with a `CHANGELOG.md` entry and a GitHub release.
  Never move or delete a published tag. Pushing and tagging only when the maintainer asks.
