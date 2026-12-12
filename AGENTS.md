# AGENTS.md · laravel-one-time-operations-go

Port of `timokoerber/laravel-one-time-operations` (PHP) to Laravel for Go (`go.laravel.com`). See `README.md`.
PHP original, for reference: `../laravel-one-time-operations-php` (its `tests/Feature/OneTimeOperationCommandTest.php`
describes what the commands do). Research, plan and evidence: `../Workbench/projects/laravel-go/2026-12-primer-port/`.

## Commands

- `go vet ./...` · `gofmt -l .` (must print nothing) · `go test ./...`. All three before committing; CI runs them too.
- Go 1.27: `GOTOOLCHAIN=auto` downloads it when the installed Go is older.

## Structure

- `onetime.go`: `Operation`, `Config`, `Package`, `New`, `From`, `Register` (startup checks).
- `store.go`: the migration and the operations table. `job.go`: `ProcessOperation`.
- `process.go`, `show.go`, `make.go`: the commands. Each mirrors the PHP command of the same name.
- Tests are in `package onetime_test` and use `newApp` (`helpers_test.go`): laraveltest on in-memory SQLite.

## Rules

- Parity with the PHP package is the point: same table, columns, migration name, command names, flags and messages.
  A deliberate difference goes to the README ("Differences") and to `parity.toml` as `diverged`.
- New behavior of a PHP ability gets a test, and its `[[ability]]` in `parity.toml` lists that test.
- Keep `go.laravel.com` on its latest release (Dependabot): the package-port directory ranks ports that fall two
  framework releases behind lower.
- Releases are semver tags (`v0.1.0`). Pushing and tagging only when the maintainer asks.
