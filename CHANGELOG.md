# Changelog

## v0.1.3

- Require `golang.org/x/net` v0.64.0 (and `golang.org/x/crypto` v0.60.0, which it needs), which fixes
  GO-2026-7051 and GO-2026-7052, so applications that use this package get the fixed versions.

## v0.1.2

- Mistakes on the command line (`--sync --async`, an empty tag, an unknown operation or filter, a bad
  operation name, a stub or list `operations:make` can't use) print the PHP package's message and exit with
  status 1 without being reported to the application's error tracker. Failing operations are still reported.
- `operations:process --isolated=<status>` exits with that status when another run holds the lock, and the
  message and lock name are Laravel PHP's (`The [operations:process] command is already running.`).
- `make:operation` is an alias of `operations:make`, as in PHP, instead of a second command.
- `operations:make` only adds to the package-level `All`, keeps the list file's permissions (a new one gets
  0644), and refuses an `All` that only a test file declares.
- `ONE_TIME_OPERATIONS_DIRECTORY` has to be beneath the application's base path: an absolute path or `..`
  stops the application from starting.
- CI runs govulncheck, and the module builds with Go 1.27.5 (`toolchain`), which fixes the standard library
  vulnerabilities of earlier 1.27 releases.
- README: a deployment script, and more differences from the PHP package.

## v0.1.1

- `operations:make` reads the whole operations package: it finds `All` in any file, starts the list in the
  directory's package, and keeps a new operation's variable from colliding with the package's names
  (tests included) or shadowing Go's predeclared identifiers.
- `operations:make` never leaves a half-written file behind: it writes the list through a temporary file, and
  removes the new operation again when the list can't be written. A comma inside a comment no longer hides a
  missing one when it adds to `All`.
- `operations:make` uses `stubs/one-time-operation.go.stub` when the application has one, like the PHP
  package's custom stub, and tells you which file it created.
- `operations:show` shows when an operation was first processed, as the PHP package does.
- `operations:process --isolated` returns the command's own error when an operation fails.
- The migration moved to the `migrations` package. `onetime.MigrationName` still names it.
- Argument names in `--help` are uppercase, like Laravel for Go's own commands.

## v0.1.0

- Port of timokoerber/laravel-one-time-operations 1.4.6 to Laravel for Go v0.3:
  `operations:make` (with `-e` and the `make:operation` alias), `operations:process` (`--test`, `--sync`,
  `--async`, `--queue`, `--tag`, `--isolated`) and `operations:show`.
- The PHP package's `operations` table, columns and migration name.
- Tests on SQLite, PostgreSQL and MySQL, and `parity.toml` with every ability of the PHP package.
