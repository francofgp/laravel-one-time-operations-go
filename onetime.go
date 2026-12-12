// Package onetime runs one-time operations after a deployment, just like
// migrations. It is a port of timokoerber/laravel-one-time-operations for
// Laravel for Go.
//
// An application lists its operations in operations.All, which
// operations:make keeps up to date, and installs the package in
// bootstrap/app.go:
//
//	Packages: []laravel.Package{onetime.New(operations.All)}
//
// Deployments then run operations:process after migrate.
package onetime

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	laravel "go.laravel.com"

	"github.com/francofgp/laravel-one-time-operations-go/migrations"
)

// Operation is a piece of work that runs once, such as filling a new column
// for existing rows. operations:make writes one per file:
//
//	var backfillSlugs = onetime.Operation{
//		Name: "2026_12_11_120000_backfill_slugs",
//		Process: func(ctx context.Context) error {
//			// ...
//			return nil
//		},
//	}
type Operation struct {
	// Name identifies the operation in the operations table. operations:make
	// starts it with the time it was created, so operations run in the order
	// they were made.
	Name string
	// Process does the work. Its ctx carries the application.
	Process func(ctx context.Context) error
	// Sync processes the operation right away instead of dispatching it to
	// the queue. The PHP package's $async = false.
	Sync bool
	// Queue is the queue the operation is dispatched to. Empty uses the
	// connection's default queue.
	Queue string
	// Tag is a name that operations:process --tag filters by.
	Tag string
}

// Config is the package's settings.
type Config struct {
	// Directory is where operations:make writes operations, beneath the
	// application's base path: it can't be absolute or use ..
	// ONE_TIME_OPERATIONS_DIRECTORY sets it, and it is operations unless set.
	Directory string
	// Table stores the processed operations. ONE_TIME_OPERATIONS_TABLE sets
	// it, and it is operations unless set.
	Table string
	// Connection names the database connection of the table, one of
	// config.Database.Connections. ONE_TIME_OPERATIONS_CONNECTION sets it,
	// and the application's default connection is used unless set. Create
	// the table there with migrate --database=<name>.
	Connection string
}

// Package installs one-time operations in an application. Create one with
// [New].
type Package struct {
	all       []Operation
	configure []func(cfg *Config)

	cfg        Config
	basePath   string
	operations []Operation
	byName     map[string]Operation
}

// New returns the package for the operations in all. Each configure function
// changes the settings that the package read from the environment.
func New(all []Operation, configure ...func(cfg *Config)) *Package {
	return &Package{all: all, configure: configure}
}

// From returns the Package that ctx's application installed. It panics if the
// application didn't install it.
func From(ctx context.Context) *Package {
	return laravel.ServicesOf[*Package](ctx)
}

// Register installs the package's migration, job, and commands. It returns an
// error, which stops the application from starting, when two operations share
// a name, an operation has no name or no Process function, the directory isn't
// beneath the application's base path, or the configured connection doesn't
// exist.
func (p *Package) Register(app *laravel.Registrar) error {
	env := app.Env()
	cfg := Config{
		Directory:  env.String("ONE_TIME_OPERATIONS_DIRECTORY", "operations"),
		Table:      env.String("ONE_TIME_OPERATIONS_TABLE", "operations"),
		Connection: env.String("ONE_TIME_OPERATIONS_CONNECTION", ""),
	}
	for _, change := range p.configure {
		change(&cfg)
	}
	cfg.Directory = cmp.Or(cfg.Directory, "operations")
	cfg.Table = cmp.Or(cfg.Table, "operations")

	operations := slices.Clone(p.all)
	slices.SortStableFunc(operations, func(a, b Operation) int { return strings.Compare(a.Name, b.Name) })
	byName := make(map[string]Operation, len(operations))
	var problems []error
	for _, operation := range operations {
		switch {
		case operation.Name == "":
			problems = append(problems, errors.New("an operation has no name"))
		case byName[operation.Name].Name != "":
			problems = append(problems, fmt.Errorf("two operations are named %s", operation.Name))
		case operation.Process == nil:
			problems = append(problems, fmt.Errorf("the operation %s has no Process function", operation.Name))
		}
		if operation.Name != "" {
			byName[operation.Name] = operation
		}
	}
	if !filepath.IsLocal(cfg.Directory) {
		problems = append(problems, fmt.Errorf("ONE_TIME_OPERATIONS_DIRECTORY is set to %q: use a directory beneath the application's base path, without `..`", cfg.Directory))
	}
	if _, ok := app.Config().Database.Connections[cfg.Connection]; cfg.Connection != "" && !ok {
		problems = append(problems, fmt.Errorf("ONE_TIME_OPERATIONS_CONNECTION is set to %q, which isn't a connection in config.Database.Connections", cfg.Connection))
	}
	if err := errors.Join(problems...); err != nil {
		return err
	}

	p.cfg = cfg
	p.basePath = app.Config().App.BasePath
	p.operations = operations
	p.byName = byName

	app.Services(p)
	app.Migrations(migrations.Create(cfg.Table))
	app.Jobs(ProcessOperation{})
	app.Commands(
		&processCommand{p: p},
		&showCommand{p: p},
		&makeCommand{p: p},
	)

	return nil
}

var _ laravel.Package = (*Package)(nil)

// Config returns the package's settings.
func (p *Package) Config() Config {
	return p.cfg
}

// Operations returns the application's operations in name order, which is the
// order operations:process runs them in.
func (p *Package) Operations() []Operation {
	return slices.Clone(p.operations)
}

// Find returns the operation named name.
func (p *Package) Find(name string) (Operation, bool) {
	operation, ok := p.byName[name]

	return operation, ok
}
