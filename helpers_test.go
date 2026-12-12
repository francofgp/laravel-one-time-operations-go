package onetime_test

import (
	"cmp"
	"context"
	"os"
	"sync"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"

	onetime "github.com/francofgp/laravel-one-time-operations-go"
)

// newApp builds a test application with the package installed for all, with
// the package's migration applied. It uses an in-memory SQLite database unless
// TEST_DATABASE_URL names another one, as CI does for PostgreSQL and MySQL.
func newApp(t testing.TB, all []onetime.Operation, with ...laraveltest.Option) *laraveltest.Client {
	t.Helper()

	with = append([]laraveltest.Option{
		laraveltest.Env(map[string]string{"DATABASE_URL": cmp.Or(os.Getenv("TEST_DATABASE_URL"), "sqlite::memory:"), "APP_BASE_PATH": t.TempDir()}),
		laraveltest.RefreshDatabase,
	}, with...)

	return laraveltest.New(t, laravel.Options{
		Drivers:  []db.Driver{sqlite.Driver, postgres.Driver, mysql.Driver},
		Packages: []laravel.Package{onetime.New(all)},
	}, with...)
}

// recorder records which operations ran.
type recorder struct {
	mu  sync.Mutex
	ran []string
}

func (r *recorder) operation(name string, change ...func(o *onetime.Operation)) onetime.Operation {
	operation := onetime.Operation{
		Name: name,
		Process: func(context.Context) error {
			r.mu.Lock()
			defer r.mu.Unlock()
			r.ran = append(r.ran, name)
			return nil
		},
	}
	for _, c := range change {
		c(&operation)
	}

	return operation
}

func (r *recorder) names() []string {
	r.mu.Lock()
	defer r.mu.Unlock()

	return append([]string(nil), r.ran...)
}

func runSync(o *onetime.Operation) { o.Sync = true }

func tagged(tag string) func(o *onetime.Operation) {
	return func(o *onetime.Operation) { o.Tag = tag }
}

func queued(queue string) func(o *onetime.Operation) {
	return func(o *onetime.Operation) { o.Queue = queue }
}
