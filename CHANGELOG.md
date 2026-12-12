# Changelog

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
