package onetime

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"

	laravel "go.laravel.com"
	"go.laravel.com/console"
	"go.laravel.com/date"
	"go.laravel.com/str"
)

// importPath is this module's import path, which generated files import.
const importPath = "github.com/francofgp/laravel-one-time-operations-go"

// listFile is the file in the operations directory that holds All.
const listFile = "operations.go"

var identifier = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]*$`)

// makeCommand is operations:make and its alias make:operation, a port of the
// PHP package's OneTimeOperationsMakeCommand. It writes an operation's file
// and adds the operation to All, as make:migration does for migrations.
type makeCommand struct {
	p    *Package
	name string

	essential bool
}

func (cmd *makeCommand) Name() string    { return cmd.name }
func (*makeCommand) Description() string { return "Create a new one-time operation" }

func (cmd *makeCommand) Flags(flags *flag.FlagSet) {
	flags.BoolVar(&cmd.essential, "essential", false, "Create file without any attributes")
	flags.BoolVar(&cmd.essential, "e", false, "Shorthand for --essential")
}

func (*makeCommand) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "name", Description: "The name of the one-time operation", Required: true}}
}

func (cmd *makeCommand) Run(ctx context.Context, c *console.Console) error {
	snake := str.Snake(strings.TrimSuffix(strings.TrimSuffix(c.Args[0], ".php"), ".go"))
	variable := str.Camel(snake)
	if !identifier.MatchString(variable) || token.IsKeyword(variable) {
		return fmt.Errorf("operation name `%s` needs to start with a letter and have only letters, digits, dashes, and underscores", c.Args[0])
	}
	name := date.Now(ctx).UTC().Format("2006_01_02_150405") + "_" + snake

	dir := filepath.Join(cmd.p.basePath, cmd.p.cfg.Directory)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	list, err := addToAll(filepath.Join(dir, listFile), variable)
	if err != nil {
		return err
	}
	file := filepath.Join(dir, name+".go")
	err = createFile(file, operationStub(list.pkg, variable, name, cmd.essential))
	if errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("an operation already exists in `%s`", display(cmd.p.cfg.Directory, name+".go"))
	}
	if err != nil {
		return err
	}
	if err := os.WriteFile(list.path, list.contents, 0o644); err != nil {
		return err
	}

	c.Infof("One-time operation [%s] created successfully.", name)
	if list.created {
		c.Infof("Install the package with `onetime.New(%s.All)` in `bootstrap/app.go`.", list.pkg)
	}

	return nil
}

func display(dir, file string) string {
	return filepath.ToSlash(filepath.Join(dir, file))
}

// createFile writes data to a new file at path. Its error matches
// [fs.ErrExist] when there's a file at path already.
func createFile(path string, data []byte) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = file.Write(data)

	return errors.Join(err, file.Close())
}

// list is the operations list file with an entry added.
type list struct {
	path     string
	pkg      string
	contents []byte
	created  bool
}

// addToAll returns the list file at path with variable added to the end of
// All. It starts a new file when there's none.
func addToAll(path, variable string) (list, error) {
	source, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		pkg := packageName(filepath.Dir(path))
		contents, err := format.Source(listStub(pkg, variable))

		return list{path: path, pkg: pkg, contents: contents, created: true}, err
	}
	if err != nil {
		return list{}, err
	}

	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, source, parser.SkipObjectResolution)
	if err != nil {
		return list{}, fmt.Errorf("couldn't read `%s`: %w", path, err)
	}
	var all *ast.CompositeLit
	ast.Inspect(file, func(node ast.Node) bool {
		spec, ok := node.(*ast.ValueSpec)
		if !ok || all != nil {
			return all == nil
		}
		for i, ident := range spec.Names {
			if ident.Name == "All" && i < len(spec.Values) {
				all, _ = spec.Values[i].(*ast.CompositeLit)
			}
		}
		return false
	})
	if all == nil {
		return list{}, fmt.Errorf("couldn't find `var All = []onetime.Operation{...}` in `%s`", path)
	}

	at := fset.Position(all.Rbrace).Offset
	head := bytes.TrimRight(source[:at], " \t\r\n")
	if n := len(all.Elts); n > 0 {
		end := fset.Position(all.Elts[n-1].End()).Offset
		if !bytes.Contains(source[end:at], []byte(",")) {
			head = slices.Concat(source[:end], []byte(","), bytes.TrimRight(source[end:at], " \t\r\n"))
		}
	}
	var out bytes.Buffer
	out.Write(head)
	out.WriteString("\n\t" + variable + ",\n")
	out.Write(source[at:])
	contents, err := format.Source(out.Bytes())
	if err != nil {
		return list{}, err
	}

	return list{path: path, pkg: file.Name.Name, contents: contents}, nil
}

// packageName turns a directory's name into a Go package name.
func packageName(dir string) string {
	name := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, filepath.Base(dir))
	if name == "" || !unicode.IsLetter(rune(name[0])) {
		return "operations"
	}

	return name
}

func listStub(pkg, variable string) []byte {
	return fmt.Appendf(nil, `// Package %[1]s lists the application's one-time operations.
package %[1]s

import onetime %[2]q

// All lists the one-time operations that operations:process runs, in name
// order. operations:make adds each new operation to the end.
var All = []onetime.Operation{
	%[3]s,
}
`, pkg, importPath, variable)
}

func operationStub(pkg, variable, name string, essential bool) []byte {
	attributes := `
	// Sync processes the operation right away instead of dispatching it
	// to the queue.
	Sync: false,
	// Queue is the queue that the job will be dispatched to.
	Queue: "default",
	// Tag is a name that this operation can be filtered by.
	Tag: "",`
	if essential {
		attributes = ""
	}

	return fmt.Appendf(nil, `package %[1]s

import (
	"context"

	onetime %[2]q
)

var %[3]s = onetime.Operation{
	Name: %[4]q,%[5]s
	// Process processes the operation.
	Process: func(ctx context.Context) error {
		return nil
	},
}
`, pkg, importPath, variable, name, attributes)
}
