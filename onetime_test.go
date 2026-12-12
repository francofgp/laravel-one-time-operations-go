package onetime_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/schema"

	onetime "github.com/francofgp/laravel-one-time-operations-go"
)

func process(context.Context) error { return nil }

func TestBadOperationsStopTheApplicationFromStarting(t *testing.T) {
	cases := map[string]struct {
		all  []onetime.Operation
		want string
	}{
		"duplicate name": {
			all:  []onetime.Operation{{Name: fooBar, Process: process}, {Name: fooBar, Process: process}},
			want: "two operations are named " + fooBar,
		},
		"no name":    {all: []onetime.Operation{{Process: process}}, want: "an operation has no name"},
		"no process": {all: []onetime.Operation{{Name: fooBar}}, want: "the operation " + fooBar + " has no Process function"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := laravel.New(laravel.Options{
				Config:   laraveltest.Config(),
				Env:      config.NewEnv(nil),
				Packages: []laravel.Package{onetime.New(tc.all)},
			})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want an error containing %q", err, tc.want)
			}
		})
	}
}

func TestOperationsRunInNameOrder(t *testing.T) {
	var r recorder
	client := newApp(t, []onetime.Operation{r.operation(nullTag, runSync), r.operation(fooBar, runSync), r.operation(narfPuit, runSync)})

	client.Command("operations:process").AssertSuccessful()

	got := strings.Join(r.names(), ",")
	if want := strings.Join([]string{fooBar, narfPuit, nullTag}, ","); got != want {
		t.Fatalf("ran %s, want %s", got, want)
	}
}

func TestTheTableMatchesThePHPPackage(t *testing.T) {
	client := newApp(t, nil)

	columns, err := schema.Columns(client.Context(), "operations")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]db.ColumnInfo{}
	for _, column := range columns {
		got[column.Name] = column
	}
	for _, name := range []string{"id", "name", "dispatched", "processed_at"} {
		if _, ok := got[name]; !ok {
			t.Errorf("the table has no %s column: %v", name, columns)
		}
	}
	if len(got) != 4 {
		t.Errorf("the table has %d columns, want 4: %v", len(got), columns)
	}
	if !got["id"].AutoIncrement || got["name"].Nullable || got["dispatched"].Nullable || !got["processed_at"].Nullable {
		t.Errorf("columns don't match the PHP migration: %+v", columns)
	}
	client.AssertDatabaseHas("migrations", db.Values{"migration": onetime.MigrationName})
}

func TestTheTableNameComesFromTheEnvironment(t *testing.T) {
	var r recorder
	// SQLite, because on PostgreSQL and MySQL RefreshDatabase reuses one
	// migrated copy per test binary, whose table is named operations.
	client := newApp(t, []onetime.Operation{r.operation(fooBar, runSync)},
		laraveltest.Env(map[string]string{"ONE_TIME_OPERATIONS_TABLE": "one_time_operations", "DATABASE_URL": "sqlite::memory:"}))

	client.Command("operations:process").AssertSuccessful()

	client.AssertDatabaseHas("one_time_operations", db.Values{"name": fooBar, "dispatched": "sync"})
	if onetime.From(client.Context()).Config().Table != "one_time_operations" {
		t.Fatal("the config doesn't have the table from the environment")
	}
}

func TestConfigureChangesTheSettings(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{onetime.New(nil, func(cfg *onetime.Config) { cfg.Directory = "database/operations" })},
	})

	if got := onetime.From(client.Context()).Config(); got.Directory != "database/operations" || got.Table != "operations" {
		t.Fatalf("got %+v", got)
	}
}

func TestTheTableCanLiveOnANamedConnection(t *testing.T) {
	url := "sqlite:" + filepath.ToSlash(filepath.Join(t.TempDir(), "operations.sqlite"))
	var r recorder
	client := newApp(t, []onetime.Operation{r.operation(fooBar, runSync)},
		laraveltest.Env(map[string]string{"ONE_TIME_OPERATIONS_CONNECTION": "operations"}),
		laraveltest.OptionFunc(func(_ testing.TB, options *laravel.Options) {
			options.Configure = func(cfg *config.Config, _ *config.Env) {
				cfg.Database.Connections = map[string]config.Connection{"operations": {URL: url}}
			}
		}))

	client.Command("migrate --database=operations").AssertSuccessful()
	client.Command("operations:process").AssertSuccessful()

	named := db.Connection(client.Context(), "operations")
	names, err := db.Table("operations").Pluck[string](named, "name")
	if err != nil || len(names) != 1 || names[0] != fooBar {
		t.Fatalf("the named connection has %v (%v), want %s", names, err, fooBar)
	}
	client.AssertDatabaseEmpty("operations")
	client.Command("operations:show processed").AssertSuccessful().AssertOutputContains(fooBar)
}

func TestAMissingConnectionStopsTheApplicationFromStarting(t *testing.T) {
	_, err := laravel.New(laravel.Options{
		Config:   laraveltest.Config(),
		Env:      config.NewEnv(map[string]string{"ONE_TIME_OPERATIONS_CONNECTION": "reporting"}),
		Packages: []laravel.Package{onetime.New(nil)},
	})

	if err == nil || !strings.Contains(err.Error(), `ONE_TIME_OPERATIONS_CONNECTION is set to "reporting"`) {
		t.Fatalf("got %v, want an error about the connection", err)
	}
}

func TestTheDispatchedColumnOnlyTakesSyncOrAsync(t *testing.T) {
	client := newApp(t, nil)

	err := db.Table("operations").Insert(client.Context(), db.Values{"name": fooBar, "dispatched": "later", "processed_at": nil})
	if err == nil {
		t.Fatal("the table took a dispatched value other than sync or async")
	}
}

func TestADirectoryOutsideTheBasePathStopsTheApplicationFromStarting(t *testing.T) {
	for _, directory := range []string{"../operations", "/srv/operations", "database/../../operations"} {
		_, err := laravel.New(laravel.Options{
			Config:   laraveltest.Config(),
			Env:      config.NewEnv(map[string]string{"ONE_TIME_OPERATIONS_DIRECTORY": directory}),
			Packages: []laravel.Package{onetime.New(nil)},
		})
		if err == nil || !strings.Contains(err.Error(), "ONE_TIME_OPERATIONS_DIRECTORY is set to") {
			t.Errorf("%s: got %v, want an error about the directory", directory, err)
		}
	}
}
