package onetime_test

import (
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"runtime"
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
		AssertErrorOutputContains("Pass `operations.All` to `onetime.New` in `bootstrap/app.go`.")

	operation := read(t, filepath.Join(base, "operations", "2015_10_21_072800_awesome_operation.go"))
	for _, want := range []string{
		"package operations",
		`onetime "github.com/francofgp/laravel-one-time-operations-go"`,
		"var awesomeOperation = onetime.Operation{",
		`Name: "2015_10_21_072800_awesome_operation",`,
		"Sync: false,",
		`Queue: "",`,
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
		AssertErrorOutputMissing("Pass `")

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
		AssertErrorOutputContains("Pass `onetime.All` to `onetime.New`")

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

func TestMakeGivesARepeatedNameItsOwnVariable(t *testing.T) {
	client, base := makeApp(t)

	client.Command("operations:make BackfillSlugs").AssertSuccessful()
	client.Travel(time.Second)
	client.Command("operations:make BackfillSlugs").AssertSuccessful()
	client.Travel(time.Second)
	client.Command("operations:make backfill_slugs").AssertSuccessful()
	client.Travel(time.Second)
	client.Command("operations:make context").AssertSuccessful()

	dir := filepath.Join(base, "operations")
	for file, variable := range map[string]string{
		"2015_10_21_072800_backfill_slugs.go": "backfillSlugs",
		"2015_10_21_072801_backfill_slugs.go": "backfillSlugs2",
		"2015_10_21_072802_backfill_slugs.go": "backfillSlugs3",
		"2015_10_21_072803_context.go":        "context2",
	} {
		if operation := read(t, filepath.Join(dir, file)); !strings.Contains(operation, "var "+variable+" = onetime.Operation{") {
			t.Errorf("%s doesn't declare %s:\n%s", file, variable, operation)
		}
	}
	list := read(t, filepath.Join(dir, "operations.go"))
	if !strings.Contains(list, "\tbackfillSlugs,\n\tbackfillSlugs2,\n\tbackfillSlugs3,\n\tcontext2,\n}") {
		t.Errorf("the list doesn't hold every operation:\n%s", list)
	}
}

func TestMakeFindsAllInAnotherFile(t *testing.T) {
	client, base := makeApp(t)
	dir := filepath.Join(base, "operations")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	existing := "package operations\n\nimport onetime \"github.com/francofgp/laravel-one-time-operations-go\"\n\nvar All = []onetime.Operation{}\n"
	if err := os.WriteFile(filepath.Join(dir, "list.go"), []byte(existing), 0o644); err != nil {
		t.Fatal(err)
	}

	client.Command("operations:make AwesomeOperation").AssertSuccessful().AssertErrorOutputMissing("Pass `")

	if list := read(t, filepath.Join(dir, "list.go")); !strings.Contains(list, "var All = []onetime.Operation{\n\tawesomeOperation,\n}") {
		t.Errorf("the operation wasn't added to list.go:\n%s", list)
	}
	if _, err := os.Stat(filepath.Join(dir, "operations.go")); err == nil {
		t.Error("make started a second list in operations.go")
	}
}

func TestMakeAddsToAListWithoutATrailingCommaOrWithComments(t *testing.T) {
	for name, existing := range map[string]string{
		"one line":         "var All = []onetime.Operation{fooBar}\n",
		"trailing comment": "var All = []onetime.Operation{\n\tfooBar, // the first one\n\t// more to come\n}\n",
		"no comma":         "var All = []onetime.Operation{\n\tfooBar}\n",
	} {
		t.Run(name, func(t *testing.T) {
			client, base := makeApp(t)
			dir := filepath.Join(base, "operations")
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			source := "package operations\n\nimport onetime \"github.com/francofgp/laravel-one-time-operations-go\"\n\nvar fooBar onetime.Operation\n\n" + existing
			if err := os.WriteFile(filepath.Join(dir, "operations.go"), []byte(source), 0o644); err != nil {
				t.Fatal(err)
			}

			client.Command("operations:make AwesomeOperation").AssertSuccessful()

			list := read(t, filepath.Join(dir, "operations.go"))
			if !strings.Contains(list, "fooBar") || !strings.Contains(list, "\tawesomeOperation,\n}") || strings.Count(list, "awesomeOperation") != 1 {
				t.Errorf("the operation wasn't added after fooBar:\n%s", list)
			}
		})
	}
}

func TestMakeDoesNotShadowPredeclaredIdentifiers(t *testing.T) {
	client, base := makeApp(t)

	client.Command("operations:make string").AssertSuccessful()

	operation := read(t, filepath.Join(base, "operations", "2015_10_21_072800_string.go"))
	if !strings.Contains(operation, "var string2 = onetime.Operation{") {
		t.Errorf("the operation shadows a predeclared identifier:\n%s", operation)
	}
}

func TestMakeCountsTheNamesOfTheTestsInThePackage(t *testing.T) {
	client, base := makeApp(t)
	dir := filepath.Join(base, "operations")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"operations.go":           "package operations\n\nimport onetime \"github.com/francofgp/laravel-one-time-operations-go\"\n\nvar All = []onetime.Operation{}\n",
		"internal_test.go":        "package operations\n\nvar backfillSlugs = 1\n",
		"external_test.go":        "package operations_test\n\nvar backfillSlugs2 = 1\n",
		"operations_list_test.go": "package operations\n\nvar All2 = All\n",
	}
	for file, source := range files {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	client.Command("operations:make BackfillSlugs").AssertSuccessful()

	if operation := read(t, filepath.Join(dir, "2015_10_21_072800_backfill_slugs.go")); !strings.Contains(operation, "var backfillSlugs2 = onetime.Operation{") {
		t.Errorf("the operation collides with the package's tests:\n%s", operation)
	}
}

func TestMakeStartsTheListInTheDirectorysPackage(t *testing.T) {
	client, base := makeApp(t)
	dir := filepath.Join(base, "operations")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "helpers.go"), []byte("package ops\n\nfunc helper() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	client.Command("operations:make AwesomeOperation").AssertSuccessful().AssertErrorOutputContains("Pass `ops.All` to `onetime.New`")

	if list := read(t, filepath.Join(dir, "operations.go")); !strings.Contains(list, "package ops\n") {
		t.Errorf("the list isn't in the directory's package:\n%s", list)
	}
	if operation := read(t, filepath.Join(dir, "2015_10_21_072800_awesome_operation.go")); !strings.HasPrefix(operation, "package ops\n") {
		t.Errorf("the operation isn't in the directory's package:\n%s", operation)
	}
}

func TestMakeUsesTheApplicationsStub(t *testing.T) {
	stub := func(t *testing.T, base, layout string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(base, "stubs"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(base, "stubs", "one-time-operation.go.stub"), []byte(layout), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("fills it in", func(t *testing.T) {
		client, base := makeApp(t)
		stub(t, base, `package {{.Package}}

import (
	"context"
	"log/slog"

	onetime "{{.Import}}"
)

var {{.Variable}} = onetime.Operation{Name: "{{.Name}}", Tag: "custom", Process: func(ctx context.Context) error {
	slog.InfoContext(ctx, "custom")
	return nil
}}
`)

		client.Command("operations:make AwesomeOperation --essential").AssertSuccessful()

		operation := read(t, filepath.Join(base, "operations", "2015_10_21_072800_awesome_operation.go"))
		for _, want := range []string{"package operations\n", `onetime "github.com/francofgp/laravel-one-time-operations-go"`, "var awesomeOperation = onetime.Operation{", `Name: "2015_10_21_072800_awesome_operation"`, `Tag: "custom"`} {
			if !strings.Contains(operation, want) {
				t.Errorf("the operation doesn't contain %q:\n%s", want, operation)
			}
		}
	})

	t.Run("rejects a stub that isn't Go", func(t *testing.T) {
		client, base := makeApp(t)
		stub(t, base, "<?php return new class {};\n")

		client.Command("operations:make AwesomeOperation").AssertFailed().AssertErrorOutputContains("doesn't make valid Go")
		if _, err := os.Stat(filepath.Join(base, "operations", "operations.go")); err == nil {
			t.Error("a failed stub started the list")
		}
	})

	t.Run("rejects an unknown field", func(t *testing.T) {
		client, base := makeApp(t)
		stub(t, base, "package {{.Pkg}}\n")

		client.Command("operations:make AwesomeOperation").AssertFailed().AssertErrorOutputContains("couldn't fill")
	})
}

func TestMakeIgnoresACommaInAComment(t *testing.T) {
	client, base := makeApp(t)
	dir := filepath.Join(base, "operations")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	source := "package operations\n\nimport onetime \"github.com/francofgp/laravel-one-time-operations-go\"\n\nvar fooBar onetime.Operation\n\nvar All = []onetime.Operation{fooBar /* run last, carefully */}\n"
	if err := os.WriteFile(filepath.Join(dir, "operations.go"), []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}

	client.Command("operations:make AwesomeOperation").AssertSuccessful()

	if list := read(t, filepath.Join(dir, "operations.go")); !strings.Contains(list, "fooBar, /* run last, carefully */") || !strings.Contains(list, "\tawesomeOperation,\n}") {
		t.Errorf("the operation wasn't added after fooBar:\n%s", list)
	}
}

func TestMakeReadsAPackageWithOnlyTests(t *testing.T) {
	client, base := makeApp(t)
	dir := filepath.Join(base, "operations")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "helpers_test.go"), []byte("package ops\n\nvar awesomeOperation = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	client.Command("operations:make AwesomeOperation").AssertSuccessful()

	if operation := read(t, filepath.Join(dir, "2015_10_21_072800_awesome_operation.go")); !strings.HasPrefix(operation, "package ops\n") || !strings.Contains(operation, "var awesomeOperation2 = ") {
		t.Errorf("the operation doesn't fit the tests' package:\n%s", operation)
	}
}

func TestMakeRemovesTheOperationWhenTheListCantBeWritten(t *testing.T) {
	client, base := makeApp(t)
	dir := filepath.Join(base, "operations")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	list := filepath.Join(dir, "operations.go")
	if err := os.WriteFile(list, []byte("package operations\n\nimport onetime \"github.com/francofgp/laravel-one-time-operations-go\"\n\nvar All = []onetime.Operation{}\n"), 0o444); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(list, 0o644) })

	client.Command("operations:make AwesomeOperation").AssertFailed().AssertErrorOutputContains("is read-only")

	if _, err := os.Stat(filepath.Join(dir, "2015_10_21_072800_awesome_operation.go")); err == nil {
		t.Error("the operation is left without a place in All")
	}
	client.Command("operations:make AwesomeOperation").AssertFailed().AssertErrorOutputMissing("already exists")
}

func TestMakeIgnoresAnAllInsideAFunction(t *testing.T) {
	client, base := makeApp(t)
	dir := filepath.Join(base, "operations")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	source := "package operations\n\nimport onetime \"github.com/francofgp/laravel-one-time-operations-go\"\n\nfunc local() {\n\tvar All = []onetime.Operation{}\n\t_ = All\n}\n\nvar All = []onetime.Operation{}\n"
	if err := os.WriteFile(filepath.Join(dir, "operations.go"), []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}

	client.Command("operations:make AwesomeOperation").AssertSuccessful()

	list := read(t, filepath.Join(dir, "operations.go"))
	if !strings.Contains(list, "var All = []onetime.Operation{}\n\t_ = All") || !strings.Contains(list, "var All = []onetime.Operation{\n\tawesomeOperation,\n}") {
		t.Errorf("the operation wasn't added to the package-level All:\n%s", list)
	}
}

func TestMakeKeepsTheListsPermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no Unix permission bits")
	}
	client, base := makeApp(t)
	dir := filepath.Join(base, "operations")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	list := filepath.Join(dir, "operations.go")
	if err := os.WriteFile(list, []byte("package operations\n\nimport onetime \"github.com/francofgp/laravel-one-time-operations-go\"\n\nvar All = []onetime.Operation{}\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(list, 0o640); err != nil {
		t.Fatal(err)
	}

	client.Command("operations:make AwesomeOperation").AssertSuccessful()

	if info, err := os.Stat(list); err != nil || info.Mode().Perm() != 0o640 {
		t.Fatalf("the list's permissions are %v (%v), want 0640", info.Mode().Perm(), err)
	}
}

func TestMakeStartsANewListReadableByOthers(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no Unix permission bits")
	}
	client, base := makeApp(t)

	client.Command("operations:make AwesomeOperation").AssertSuccessful()

	if info, err := os.Stat(filepath.Join(base, "operations", "operations.go")); err != nil || info.Mode().Perm() != 0o644 {
		t.Fatalf("the list's permissions are %v (%v), want 0644", info.Mode().Perm(), err)
	}
}

func TestMakeRefusesAnAllDeclaredOnlyInATest(t *testing.T) {
	client, base := makeApp(t)
	dir := filepath.Join(base, "operations")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "list_test.go"), []byte("package operations\n\nimport onetime \"github.com/francofgp/laravel-one-time-operations-go\"\n\nvar All = []onetime.Operation{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	client.Command("operations:make AwesomeOperation").AssertFailed().AssertErrorOutputContains("`All` is declared only in `operations/list_test.go`, a test file")

	if _, err := os.Stat(filepath.Join(dir, "operations.go")); err == nil {
		t.Error("make started a second All")
	}
}

func TestMakeRefusesAnOperationThatExists(t *testing.T) {
	client, _ := makeApp(t)

	client.Command("operations:make AwesomeOperation").AssertSuccessful()
	client.Command("operations:make AwesomeOperation").
		AssertFailed().
		AssertErrorOutputContains("an operation already exists in `operations/2015_10_21_072800_awesome_operation.go`")
}

func TestMakeReportsFilesItCantRead(t *testing.T) {
	t.Run("a Go file that doesn't parse", func(t *testing.T) {
		client, base := makeApp(t)
		dir := filepath.Join(base, "operations")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "broken.go"), []byte("package operations\n\nfunc {\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		client.Command("operations:make AwesomeOperation").AssertFailed().AssertErrorOutputContains("couldn't read")
	})

	t.Run("a stub that isn't a template", func(t *testing.T) {
		client, base := makeApp(t)
		if err := os.MkdirAll(filepath.Join(base, "stubs"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(base, "stubs", "one-time-operation.go.stub"), []byte("package {{.Package\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		client.Command("operations:make AwesomeOperation").AssertFailed().AssertErrorOutputContains("couldn't read `stubs/one-time-operation.go.stub`")
	})
}
