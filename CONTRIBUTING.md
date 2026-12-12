# Contributing

Please open an issue before a substantial change. Include tests for observable behavior and update the README
when the public API or a command changes.

This package is a port: the PHP package's commands, flags, messages and table define its contract. A deliberate
difference goes to the README's "Differences from the PHP package" and to `parity.toml` as `diverged`, and a
new ability of the PHP package gets an `[[ability]]` in `parity.toml` with the test that covers it.

Before a pull request, run:

```shell
gofmt -w .
go vet ./...
go mod tidy -diff
go test -race ./...
```

CI also runs the tests on PostgreSQL and MySQL, on Windows and macOS, and `compat/run.sh`, which checks that a
Laravel PHP application with the PHP package and the Go application in `compat/goapp` can share a database in
both directions (`DB=sqlite compat/run.sh` runs it locally with PHP and Composer installed). A nightly workflow
runs govulncheck and the tests against Laravel for Go's development branch (`0.x`). To run them yourself, set `TEST_DATABASE_URL`, for example
`TEST_DATABASE_URL=postgres://postgres@127.0.0.1/laravel go test ./...`. Read [AGENTS.md](AGENTS.md) for the
package's conventions.
