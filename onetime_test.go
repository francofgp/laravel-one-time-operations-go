package onetime_test

import (
	"context"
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
	client := newApp(t, []onetime.Operation{r.operation(fooBar, runSync)},
		laraveltest.Env(map[string]string{"ONE_TIME_OPERATIONS_TABLE": "one_time_operations"}))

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
