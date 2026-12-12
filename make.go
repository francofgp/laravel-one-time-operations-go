package onetime

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/scanner"
	"go/token"
	"go/types"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"text/template"
	"unicode"
	"unicode/utf8"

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
	p *Package

	essential bool
}

func (*makeCommand) Name() string        { return "operations:make" }
func (*makeCommand) Aliases() []string   { return []string{"make:operation"} }
func (*makeCommand) Description() string { return "Create a new one-time operation" }

func (cmd *makeCommand) Flags(flags *flag.FlagSet) {
	flags.BoolVar(&cmd.essential, "essential", false, "Create file without any attributes")
	flags.BoolVar(&cmd.essential, "e", false, "Shorthand for --essential")
}

func (*makeCommand) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "NAME", Description: "The name of the one-time operation", Required: true}}
}

func (cmd *makeCommand) Run(ctx context.Context, c *console.Console) error {
	return exit(c, cmd.make(ctx, c))
}

func (cmd *makeCommand) make(ctx context.Context, c *console.Console) error {
	snake := str.Snake(strings.TrimSuffix(strings.TrimSuffix(c.Args[0], ".php"), ".go"))
	variable := str.Camel(snake)
	if !identifier.MatchString(variable) || token.IsKeyword(variable) {
		return failf("operation name `%s` needs to start with a letter and have only letters, digits, dashes, and underscores", c.Args[0])
	}
	name := date.Now(ctx).UTC().Format("2006_01_02_150405") + "_" + snake

	dir := filepath.Join(cmd.p.basePath, cmd.p.cfg.Directory)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	pkg, err := scanPackage(dir)
	if err != nil {
		return err
	}
	if strings.HasSuffix(pkg.allFile, "_test.go") {
		return failf("`All` is declared only in `%s`, a test file: declare it in a file that `bootstrap/app.go` can import", display(cmd.p.cfg.Directory, filepath.Base(pkg.allFile)))
	}
	for base, n := variable, 2; pkg.declared[variable]; n++ {
		variable = fmt.Sprintf("%s%d", base, n)
	}
	list, err := addToAll(cmp.Or(pkg.allFile, filepath.Join(dir, listFile)), cmp.Or(pkg.name, packageName(dir)), variable)
	if err != nil {
		return err
	}
	source, err := cmd.stub(stubData{Package: list.pkg, Import: importPath, Variable: variable, Name: name})
	if err != nil {
		return err
	}
	file := filepath.Join(dir, name+".go")
	err = createFile(file, source)
	if errors.Is(err, fs.ErrExist) {
		return failf("an operation already exists in `%s`", display(cmd.p.cfg.Directory, name+".go"))
	}
	if err != nil {
		return err
	}
	if err := replaceFile(list.path, list.contents); err != nil {
		return errors.Join(err, os.Remove(file))
	}

	c.Successf("One-time operation [%s] created successfully.", name)
	c.Infof("Created `%s`.", display(cmd.p.cfg.Directory, name+".go"))
	if list.created {
		c.Infof("Pass `%s.All` to `onetime.New` in `bootstrap/app.go`.", list.pkg)
	}

	return nil
}

func display(dir, file string) string {
	return filepath.ToSlash(filepath.Join(dir, file))
}

// createFile writes data to a new file at path, and removes the file again if
// writing fails. Its error matches [fs.ErrExist] when there's a file at path
// already.
func createFile(path string, data []byte) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = file.Write(data)
	if err = errors.Join(err, file.Close()); err != nil {
		return errors.Join(err, os.Remove(path))
	}

	return nil
}

// replaceFile writes data to path through a temporary file in the same
// directory, so a failed write never leaves path half written. The file keeps
// its permissions, and a new one gets 0644.
func replaceFile(path string, data []byte) error {
	perm := fs.FileMode(0o644)
	if info, err := os.Stat(path); err == nil {
		perm = info.Mode().Perm()
		if perm&0o200 == 0 {
			return failf("`%s` is read-only", path)
		}
	}
	temp, err := os.CreateTemp(filepath.Dir(path), ".operations-*.tmp")
	if err != nil {
		return err
	}
	_, err = temp.Write(data)
	err = errors.Join(err, temp.Chmod(perm))
	if err = errors.Join(err, temp.Close()); err == nil {
		err = os.Rename(temp.Name(), path)
	}
	if err != nil {
		return errors.Join(err, os.Remove(temp.Name()))
	}

	return nil
}

// goPackage is what operations:make needs to know about the Go package in the
// operations directory.
type goPackage struct {
	// name is the package clause, or "" when the directory has no Go files.
	name string
	// declared holds the names that the package declares at package level or
	// imports, and Go's predeclared identifiers, so a new operation's variable
	// doesn't collide with or shadow them.
	declared map[string]bool
	// allFile is the file that declares All, or "" when none does.
	allFile string
}

// scanPackage reads the Go package in dir. Tests in the same package count,
// since their names share its scope. Tests in an external _test package don't.
func scanPackage(dir string) (goPackage, error) {
	pkg := goPackage{declared: map[string]bool{"All": true, "onetime": true, "context": true}}
	for _, name := range types.Universe.Names() {
		pkg.declared[name] = true
	}
	paths, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		return pkg, err
	}
	var files []*ast.File
	var names []string
	for _, path := range paths {
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			return pkg, failf("couldn't read `%s`: %v", path, err)
		}
		if pkg.name == "" && !strings.HasSuffix(path, "_test.go") {
			pkg.name = file.Name.Name
		}
		files, names = append(files, file), append(names, path)
	}
	for _, file := range files {
		if pkg.name == "" && !strings.HasSuffix(file.Name.Name, "_test") {
			pkg.name = file.Name.Name
		}
	}
	for i, file := range files {
		path := names[i]
		if file.Name.Name != pkg.name {
			continue
		}
		for _, spec := range file.Imports {
			name, _ := strconv.Unquote(spec.Path.Value)
			name = name[strings.LastIndex(name, "/")+1:]
			if spec.Name != nil {
				name = spec.Name.Name
			}
			pkg.declared[name] = true
		}
		for _, decl := range file.Decls {
			switch decl := decl.(type) {
			case *ast.FuncDecl:
				if decl.Recv == nil {
					pkg.declared[decl.Name.Name] = true
				}
			case *ast.GenDecl:
				for _, spec := range decl.Specs {
					switch spec := spec.(type) {
					case *ast.ValueSpec:
						for _, ident := range spec.Names {
							pkg.declared[ident.Name] = true
							if ident.Name == "All" && (pkg.allFile == "" || strings.HasSuffix(pkg.allFile, "_test.go")) {
								pkg.allFile = path
							}
						}
					case *ast.TypeSpec:
						pkg.declared[spec.Name.Name] = true
					}
				}
			}
		}
	}

	return pkg, nil
}

// list is the operations list file with an entry added.
type list struct {
	path     string
	pkg      string
	contents []byte
	created  bool
}

// addToAll returns the list file at path with variable added to the end of
// All. It starts a new file in package pkg when there's none.
func addToAll(path, pkg, variable string) (list, error) {
	source, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		contents, err := format.Source(listStub(pkg, variable))

		return list{path: path, pkg: pkg, contents: contents, created: true}, err
	}
	if err != nil {
		return list{}, err
	}

	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, source, parser.SkipObjectResolution)
	if err != nil {
		return list{}, failf("couldn't read `%s`: %v", path, err)
	}
	all := topLevelAll(file)
	if all == nil {
		return list{}, failf("couldn't find `var All = []onetime.Operation{...}` in `%s`", path)
	}

	at := fset.Position(all.Rbrace).Offset
	head := bytes.TrimRight(source[:at], " \t\r\n")
	if n := len(all.Elts); n > 0 {
		end := fset.Position(all.Elts[n-1].End()).Offset
		if !hasComma(source[end:at]) {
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

// topLevelAll returns the composite literal assigned to the package-level All
// in file, or nil. A variable named All inside a function doesn't count.
func topLevelAll(file *ast.File) *ast.CompositeLit {
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.VAR {
			continue
		}
		for _, spec := range gen.Specs {
			spec := spec.(*ast.ValueSpec)
			for i, ident := range spec.Names {
				if ident.Name == "All" && i < len(spec.Values) {
					all, _ := spec.Values[i].(*ast.CompositeLit)
					return all
				}
			}
		}
	}

	return nil
}

// hasComma reports whether the Go source between a list's last element and its
// closing brace has the element's comma. A comma inside a comment doesn't count.
func hasComma(source []byte) bool {
	var s scanner.Scanner
	s.Init(token.NewFileSet().AddFile("", -1, len(source)), source, nil, 0)
	for {
		switch _, tok, _ := s.Scan(); tok {
		case token.COMMA:
			return true
		case token.EOF:
			return false
		}
	}
}

// packageName turns a directory's name into a Go package name.
func packageName(dir string) string {
	name := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, filepath.Base(dir))
	if first, _ := utf8.DecodeRuneInString(name); !unicode.IsLetter(first) {
		return "operations"
	}

	return name
}

func listStub(pkg, variable string) []byte {
	return fmt.Appendf(nil, `// Package %[1]s lists the application's one-time operations.
package %[1]s

import onetime %[2]q

// All lists the one-time operations. operations:process runs them in name
// order, and operations:make adds each new operation to the end.
var All = []onetime.Operation{
	%[3]s,
}
`, pkg, importPath, variable)
}

// stubFile is the application's own layout for new operations, beneath its
// base path, as the PHP package's stubs/one-time-operation.stub.
const stubFile = "stubs/one-time-operation.go.stub"

// stubData is what an operation's layout fills in.
type stubData struct {
	// Package is the operations directory's package name.
	Package string
	// Import is this module's import path.
	Import string
	// Variable is the operation's variable name.
	Variable string
	// Name is the operation's name.
	Name string
}

// stub returns a new operation's source: the application's stubFile when it
// has one, as a text/template filled with data, or the built-in layout.
func (cmd *makeCommand) stub(data stubData) ([]byte, error) {
	path := filepath.Join(cmd.p.basePath, filepath.FromSlash(stubFile))
	layout, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return format.Source(operationStub(data, cmd.essential))
	}
	if err != nil {
		return nil, err
	}
	tmpl, err := template.New(stubFile).Parse(string(layout))
	if err != nil {
		return nil, failf("couldn't read `%s`: %v", stubFile, err)
	}
	var out bytes.Buffer
	if err := tmpl.Execute(&out, data); err != nil {
		return nil, failf("couldn't fill `%s`: %v", stubFile, err)
	}
	source, err := format.Source(out.Bytes())
	if err != nil {
		return nil, failf("`%s` doesn't make valid Go: %v", stubFile, err)
	}

	return source, nil
}

func operationStub(data stubData, essential bool) []byte {
	attributes := `
	// Sync processes the operation right away instead of dispatching it
	// to the queue.
	Sync: false,
	// Queue is the queue that the job will be dispatched to. Empty uses
	// the queue connection's default queue.
	Queue: "",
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
`, data.Package, data.Import, data.Variable, data.Name, attributes)
}
