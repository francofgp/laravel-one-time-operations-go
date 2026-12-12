package onetime_test

import (
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.laravel.com/laraveltest"
)

// makeApp returns a test application whose base path is a new directory, and
// that directory. Its clock is frozen at the time the PHP package's tests use.
func makeApp(t *testing.T, env ...map[string]string) (*laraveltest.Client, string) {
	t.Helper()
	base := t.TempDir()
	vars := map[string]string{"APP_BASE_PATH": base}
	for _, e := range env {
		for k, v := range e {
			vars[k] = v
		}
	}
	client := newApp(t, nil, laraveltest.Env(vars))
	client.TravelTo(time.Date(2015, 10, 21, 7, 28, 0, 0, time.UTC))

	return client, base
}

// read returns the file's contents and fails the test unless it is gofmt'ed Go.
func read(t *testing.T, path string) string {
	t.Helper()
	source, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parser.ParseFile(token.NewFileSet(), path, source, 0); err != nil {
		t.Fatalf("%s isn't valid Go: %v\n%s", path, err, source)
	}
	if formatted, _ := format.Source(source); string(formatted) != string(source) {
		t.Fatalf("%s isn't gofmt'ed:\n%s", path, source)
	}

	return string(source)
}

func TestMakeWritesTheOperationAndStartsTheList(t *testing.T) {
	client, base := makeApp(t)

	client.Command("operations:make AwesomeOperation").
		AssertSuccessful().
		AssertErrorOutputContains("One-time operation [2015_10_21_072800_awesome_operation] created successfully.").
		AssertErrorOutputContains("Install the package with `onetime.New(operations.All)` in `bootstrap/app.go`.")

	operation := read(t, filepath.Join(base, "operations", "2015_10_21_072800_awesome_operation.go"))
	for _, want := range []string{
		"package operations",
		`onetime "github.com/francofgp/laravel-one-time-operations-go"`,
		"var awesomeOperation = onetime.Operation{",
		`Name: "2015_10_21_072800_awesome_operation",`,
		"Sync: false,",
		`Queue: "default",`,
		`Tag: "",`,
		"Process: func(ctx context.Context) error {",
	} {
		if !strings.Contains(operation, want) {
			t.Errorf("the operation doesn't contain %q:\n%s", want, operation)
		}
	}
	list := read(t, filepath.Join(base, "operations", "operations.go"))
	if !strings.Contains(list, "var All = []onetime.Operation{\n\tawesomeOperation,\n}") {
		t.Errorf("the list doesn't hold the operation:\n%s", list)
	}
}

func TestMakeAddsToTheEndOfTheList(t *testing.T) {
	client, base := makeApp(t)

	client.Command("operations:make FooBarOperation").AssertSuccessful()
	client.Travel(time.Second)
	client.Command("make:operation narf-puit").
		AssertSuccessful().
		AssertErrorOutputContains("One-time operation [2015_10_21_072801_narf_puit] created successfully.").
		AssertErrorOutputMissing("Install the package")

	list := read(t, filepath.Join(base, "operations", "operations.go"))
	if !strings.Contains(list, "var All = []onetime.Operation{\n\tfooBarOperation,\n\tnarfPuit,\n}") {
		t.Errorf("the list doesn't hold both operations in order:\n%s", list)
	}
}

func TestMakeEssentialLeavesTheAttributesOut(t *testing.T) {
	for _, flag := range []string{"--essential", "-e"} {
		t.Run(flag, func(t *testing.T) {
			client, base := makeApp(t)

			client.Command("operations:make AwesomeOperation " + flag).AssertSuccessful()

			operation := read(t, filepath.Join(base, "operations", "2015_10_21_072800_awesome_operation.go"))
			for _, missing := range []string{"Sync:", "Queue:", "Tag:"} {
				if strings.Contains(operation, missing) {
					t.Errorf("the essential operation contains %q:\n%s", missing, operation)
				}
			}
			if !strings.Contains(operation, "Process: func(ctx context.Context) error {") {
				t.Errorf("the operation has no Process:\n%s", operation)
			}
		})
	}
}

func TestMakeUsesTheConfiguredDirectory(t *testing.T) {
	client, base := makeApp(t, map[string]string{"ONE_TIME_OPERATIONS_DIRECTORY": "database/one-time"})

	client.Command("operations:make AwesomeOperation").
		AssertSuccessful().
		AssertErrorOutputContains("Install the package with `onetime.New(onetime.All)`")

	operation := read(t, filepath.Join(base, "database", "one-time", "2015_10_21_072800_awesome_operation.go"))
	if !strings.Contains(operation, "package onetime\n") {
		t.Errorf("the operation isn't in the directory's package:\n%s", operation)
	}
}

func TestMakeKeepsTheListsPackageName(t *testing.T) {
	client, base := makeApp(t)
	dir := filepath.Join(base, "operations")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	existing := "package ops\n\nimport onetime \"github.com/francofgp/laravel-one-time-operations-go\"\n\nvar All = []onetime.Operation{}\n"
	if err := os.WriteFile(filepath.Join(dir, "operations.go"), []byte(existing), 0o644); err != nil {
		t.Fatal(err)
	}

	client.Command("operations:make AwesomeOperation").AssertSuccessful()

	if list := read(t, filepath.Join(dir, "operations.go")); !strings.Contains(list, "var All = []onetime.Operation{\n\tawesomeOperation,\n}") {
		t.Errorf("the operation wasn't added:\n%s", list)
	}
	if operation := read(t, filepath.Join(dir, "2015_10_21_072800_awesome_operation.go")); !strings.HasPrefix(operation, "package ops\n") {
		t.Errorf("the operation isn't in the list's package:\n%s", operation)
	}
}

func TestMakeRejectsBadNames(t *testing.T) {
	client, base := makeApp(t)

	client.Command("operations:make 123").AssertFailed().AssertErrorOutputContains("needs to start with a letter")
	client.Command("operations:make func").AssertFailed().AssertErrorOutputContains("needs to start with a letter")

	if _, err := os.Stat(filepath.Join(base, "operations", "operations.go")); err == nil {
		t.Fatal("a rejected name started the list")
	}
}

func TestMakeFailsWithoutAnAllList(t *testing.T) {
	client, base := makeApp(t)
	dir := filepath.Join(base, "operations")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "operations.go"), []byte("package operations\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	client.Command("operations:make AwesomeOperation").AssertFailed().AssertErrorOutputContains("couldn't find `var All")

	if _, err := os.Stat(filepath.Join(dir, "2015_10_21_072800_awesome_operation.go")); err == nil {
		t.Fatal("the operation was written without a list to add it to")
	}
}
