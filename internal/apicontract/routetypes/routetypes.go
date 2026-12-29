// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package routetypes reads from the code of the server what each route takes and gives, so
// that the console is told by the compiler and nobody writes it down a second time.
//
// A handler answers with JSON through one function and reads its body through another, itself
// or in a function that it hands its [net/http.ResponseWriter] to. The package follows the
// writer from the endpoint of a route to these two. It understands the forms that handlers are
// written in: methods, closures, functions that take or make a handler, and type parameters. What
// it cannot follow it reports, and the handler is then written more plainly.
package routetypes

import (
	"errors"
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"maps"
	"net/http"
	"slices"
	"strings"

	"golang.org/x/tools/go/packages"
)

// Route is what the handler of a route takes and gives.
type Route struct {
	// Answers are the types of the JSON that it answers with when it succeeds.
	Answers []types.Type
	// Body is the JSON that it reads, nil when it reads none.
	Body *Body
	// Empty reports whether it can succeed without an answer.
	Empty bool
	// Other reports whether it can answer with something else than JSON, such as a file or a stream.
	Other bool
}

// Body is the type of a request's body, as it is written in File of the package at Dir.
type Body struct {
	Dir      string // relative to the module
	File     *ast.File
	Type     ast.Expr
	Optional bool
}

// The functions that end the search, by their full names without the module.
var (
	answers  = []string{"internal/reply.JSON"}
	bodies   = []string{"internal/failure.Decode", "internal/handler.decodeBody"}
	optional = []string{"internal/failure.DecodeOptional", "internal/handler.decodeOptionalBody"}
	// Every failure has the same form, whatever the route.
	failures = []string{
		"(internal/failure.Failure).Answer", "(internal/failure.Failure).AnswerWith", "internal/failure.ReadBody",
		"latere.ai/x/pkg/httpjson.WriteError",
	}
	// These write an answer that is no JSON.
	others = []string{
		"(net/http.ResponseWriter).Write", "io.WriteString", "net/http.ServeContent", "net/http.Redirect",
		"github.com/coder/websocket.Accept",
		"(internal/edge.authProvider).HandleLogin", "(internal/edge.authProvider).HandleCallback",
	}
	// These get the writer for its headers alone.
	headers = []string{
		"net/http.SetCookie", "net/http.MaxBytesReader", "(*latere.ai/x/pkg/authkit/oidc.Client).SetSession",
		"(internal/edge.authProvider).BuildMe", "(internal/edge.authProvider).ClearSession",
	}
)

// Read returns for each of the packages what its routes take and give, by the name that a
// route has in a table of the package: a map from strings to handlers, or to structs with a
// handler in one of the fields. root is the folder of the module.
func Read(root string, pkgs ...string) ([]map[string]Route, error) {
	patterns := make([]string, len(pkgs))
	for i, pkg := range pkgs {
		patterns[i] = "./" + pkg
	}
	loaded, err := packages.Load(&packages.Config{
		Mode: packages.NeedName | packages.NeedFiles | packages.NeedModule | packages.NeedImports | packages.NeedDeps |
			packages.NeedSyntax | packages.NeedTypes | packages.NeedTypesInfo,
		Dir: root,
	}, patterns...)
	if err != nil {
		return nil, fmt.Errorf("load the code of the server: %w", err)
	}
	code := &code{module: loaded[0].Module.Path + "/", functions: map[*types.Func]function{}}
	var broken error
	packages.Visit(loaded, nil, func(p *packages.Package) {
		if p.Module == nil || p.Module.Path+"/" != code.module {
			return
		}
		if len(p.Errors) > 0 && broken == nil {
			broken = fmt.Errorf("the code of the server does not compile: %w", p.Errors[0])
			return
		}
		code.add(p)
	})
	if broken != nil {
		return nil, broken
	}
	routes, wrong := make([]map[string]Route, len(pkgs)), []error(nil)
	for i, pkg := range pkgs {
		at := slices.IndexFunc(loaded, func(p *packages.Package) bool { return p.PkgPath == code.module+pkg })
		var err error
		routes[i], err = code.routes(loaded[at])
		wrong = append(wrong, err)
	}
	if err := errors.Join(wrong...); err != nil {
		return nil, err
	}
	return routes, nil
}

// routes returns those in the tables of a package.
func (c *code) routes(p *packages.Package) (map[string]Route, error) {
	routes, wrong := map[string]Route{}, []error(nil)
	found := endpoints(p)
	for _, name := range slices.Sorted(maps.Keys(found)) {
		w := walk{code: c, seen: map[string]bool{}}
		for _, h := range found[name] {
			w.handler(place{p, nil}, h)
		}
		if w.err != nil {
			wrong = append(wrong, fmt.Errorf("route %s: %w", name, w.err))
		}
		routes[name] = w.route
	}
	return routes, errors.Join(wrong...)
}

// endpoints returns the handlers of each entry in a table of the package.
func endpoints(p *packages.Package) map[string][]ast.Expr {
	found := map[string][]ast.Expr{}
	for _, file := range p.Syntax {
		ast.Inspect(file, func(n ast.Node) bool {
			entry, ok := n.(*ast.KeyValueExpr)
			if !ok {
				return true
			}
			name := p.TypesInfo.Types[entry.Key].Value
			if name == nil || name.Kind() != constant.String {
				return true
			}
			values := []ast.Expr{entry.Value}
			if fields, ok := entry.Value.(*ast.CompositeLit); ok {
				values = nil
				for _, field := range fields.Elts {
					if field, ok := field.(*ast.KeyValueExpr); ok {
						values = append(values, field.Value)
					}
				}
			}
			for _, value := range values {
				if handles(p.TypesInfo.TypeOf(value)) {
					found[constant.StringVal(name)] = append(found[constant.StringVal(name)], value)
				}
			}
			return true
		})
	}
	return found
}

// handles reports whether t is a function that gets the writer of a request.
func handles(t types.Type) bool {
	sig, ok := t.Underlying().(*types.Signature)
	if !ok {
		return false
	}
	for param := range sig.Params().Variables() {
		if isWriter(param.Type()) {
			return true
		}
	}
	return false
}

func isWriter(t types.Type) bool {
	return t != nil && types.TypeString(t, nil) == "net/http.ResponseWriter"
}

// function is a function of the module with its code.
type function struct {
	decl *ast.FuncDecl
	pkg  *packages.Package
}

type code struct {
	module    string
	functions map[*types.Func]function
}

func (c *code) add(p *packages.Package) {
	for _, file := range p.Syntax {
		for _, decl := range file.Decls {
			decl, ok := decl.(*ast.FuncDecl)
			if !ok || decl.Body == nil {
				continue
			}
			if f, ok := p.TypesInfo.Defs[decl.Name].(*types.Func); ok {
				c.functions[f] = function{decl, p}
			}
		}
	}
}

// name returns the full name of a function, without the module.
func (c *code) name(f *types.Func) string { return strings.ReplaceAll(f.FullName(), c.module, "") }

// place is where an expression stands: its package, and what the parameters of the functions
// around it are for this route.
type place struct {
	pkg    *packages.Package
	params map[types.Object]param
}

// param is what a parameter stands for: the type of a value whose own type says less, or the
// function that is handed on.
type param struct {
	value types.Type
	fn    ast.Expr
	at    place
}

// walk follows the writer of one route.
type walk struct {
	code  *code
	route Route
	seen  map[string]bool
	err   error
}

// handler follows a function that gets the writer, however it is named.
func (w *walk) handler(at place, e ast.Expr) {
	switch e := ast.Unparen(e).(type) {
	case *ast.FuncLit:
		w.body(at, e.Body)
	case *ast.CallExpr: // it makes one, from others or not
		w.call(at, e)
	case *ast.Ident:
		w.named(at, e)
	case *ast.SelectorExpr:
		w.named(at, e.Sel)
	}
}

// named follows a handler that is written as a name.
func (w *walk) named(at place, id *ast.Ident) {
	switch o := at.pkg.TypesInfo.Uses[id].(type) {
	case *types.Func:
		if _, ours := w.code.functions[o.Origin()]; !ours {
			w.fail(at, id, "the handler %s is not in this module", w.code.name(o))
			return
		}
		w.function(o, nil, nil)
	case *types.Var:
		w.handed(at, id, o)
	}
}

// handed follows a function that is the value of a variable.
func (w *walk) handed(at place, e ast.Expr, v *types.Var) {
	given, ok := at.params[v]
	if !ok || given.fn == nil {
		w.fail(at, e, "the function %s is not known here", v.Name())
		return
	}
	w.handler(given.at, given.fn)
}

func (w *walk) fail(at place, e ast.Expr, format string, args ...any) {
	if w.err == nil {
		w.err = fmt.Errorf("%s: %s", at.pkg.Fset.Position(e.Pos()), fmt.Sprintf(format, args...))
	}
}

// body looks at every call in a block, those of the functions written in it too.
func (w *walk) body(at place, block *ast.BlockStmt) {
	ast.Inspect(block, func(n ast.Node) bool {
		c, ok := n.(*ast.CallExpr)
		switch {
		case !ok:
		case setsType(at, c):
			w.route.Other = true
		case w.concerns(at, c):
			w.call(at, c)
		}
		return true
	})
}

// setsType reports whether a call says of what kind the answer is, which is for JSON the
// matter of the function that writes it.
func setsType(at place, c *ast.CallExpr) bool {
	sel, ok := c.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Set" || len(c.Args) != 2 {
		return false
	}
	name := at.pkg.TypesInfo.Types[c.Args[0]].Value
	return name != nil && name.Kind() == constant.String && constant.StringVal(name) == "Content-Type"
}

// concerns reports whether a call has to do with the writer.
func (w *walk) concerns(at place, c *ast.CallExpr) bool {
	if sel, ok := c.Fun.(*ast.SelectorExpr); ok && isWriter(at.pkg.TypesInfo.TypeOf(sel.X)) {
		return sel.Sel.Name != "Header"
	}
	return slices.ContainsFunc(c.Args, func(arg ast.Expr) bool { return isWriter(at.pkg.TypesInfo.TypeOf(arg)) })
}

func (w *walk) call(at place, c *ast.CallExpr) {
	fun := ast.Unparen(c.Fun)
	switch generic := fun.(type) {
	case *ast.IndexExpr:
		fun = generic.X
	case *ast.IndexListExpr:
		fun = generic.X
	}
	var id *ast.Ident
	switch fun := fun.(type) {
	case *ast.Ident:
		id = fun
	case *ast.SelectorExpr:
		id = fun.Sel
	case *ast.FuncLit:
		return // its body is looked at where it stands
	default: // the function that another one returns
		w.handler(at, fun)
		return
	}
	switch o := at.pkg.TypesInfo.Uses[id].(type) {
	case *types.Var:
		w.handed(at, c, o)
	case *types.Func:
		w.known(at, c, id, o)
	}
}

// known handles the call of a function that has a name.
func (w *walk) known(at place, c *ast.CallExpr, id *ast.Ident, f *types.Func) {
	switch name := w.code.name(f); {
	case slices.Contains(failures, name), slices.Contains(headers, name):
	case slices.Contains(others, name):
		w.route.Other = true
	case slices.Contains(answers, name):
		w.answer(at, c)
	case name == "(net/http.ResponseWriter).WriteHeader":
		status := at.pkg.TypesInfo.Types[c.Args[0]].Value
		w.route.Empty = w.route.Empty || status != nil && constant.Compare(status, token.EQL, constant.MakeInt64(http.StatusNoContent))
	case slices.Contains(bodies, name), slices.Contains(optional, name):
		w.reads(at, c, id, slices.Contains(optional, name))
	default:
		if _, ours := w.code.functions[f.Origin()]; !ours {
			w.fail(at, c, "whether %s writes the answer is not known here", name)
			return
		}
		w.function(f, c.Args, &at)
	}
}

// answer notes the type of the value that a call writes, unless its status is a failure.
func (w *walk) answer(at place, c *ast.CallExpr) {
	if status := at.pkg.TypesInfo.Types[c.Args[1]].Value; status != nil {
		if code, exact := constant.Int64Val(status); exact && code >= http.StatusBadRequest {
			return
		}
	}
	t := at.typeOf(c.Args[2])
	if saysNothing(t) {
		w.fail(at, c, "the answer is of the type %s; give it one that says what it is", t)
		return
	}
	if !slices.ContainsFunc(w.route.Answers, func(known types.Type) bool { return types.Identical(known, t) }) {
		w.route.Answers = append(w.route.Answers, t)
	}
}

// saysNothing reports whether t leaves open what is in it.
func saysNothing(t types.Type) bool {
	switch t := t.(type) {
	case *types.TypeParam:
		return true
	case *types.Map:
		return saysNothing(t.Elem())
	case *types.Slice:
		return saysNothing(t.Elem())
	}
	_, open := t.Underlying().(*types.Interface)
	return open
}

// typeOf returns the type of a value, and for a parameter that of what is given for it.
func (at place) typeOf(e ast.Expr) types.Type {
	if id, ok := ast.Unparen(e).(*ast.Ident); ok {
		if given, ok := at.params[at.pkg.TypesInfo.Uses[id]]; ok && given.value != nil {
			return given.value
		}
	}
	return at.pkg.TypesInfo.TypeOf(e)
}

// reads notes the type that a call reads the body into.
func (w *walk) reads(at place, c *ast.CallExpr, id *ast.Ident, optional bool) {
	generic, ok := ast.Unparen(c.Fun).(*ast.IndexExpr)
	if !ok {
		w.fail(at, c, "%s is called without its type", id.Name)
		return
	}
	if _, open := at.pkg.TypesInfo.TypeOf(generic.Index).(*types.TypeParam); open {
		w.fail(at, c, "the type of the body is a type parameter")
		return
	}
	if w.route.Body != nil && w.route.Body.Type != generic.Index {
		w.fail(at, c, "the body is read in two places")
		return
	}
	w.route.Body = &Body{
		Dir: strings.TrimPrefix(at.pkg.PkgPath, w.code.module), File: fileOf(at.pkg, generic.Pos()),
		Type: generic.Index, Optional: optional,
	}
}

func fileOf(p *packages.Package, pos token.Pos) *ast.File {
	i := slices.IndexFunc(p.Syntax, func(f *ast.File) bool { return f.FileStart <= pos && pos < f.FileEnd })
	return p.Syntax[i]
}

// function follows a function of the module. args are given at a place, or nil for one that
// is not called here.
func (w *walk) function(f *types.Func, args []ast.Expr, at *place) {
	f = f.Origin()
	params, key := map[types.Object]param{}, f.FullName()
	for i, given := range args {
		into := f.Signature().Params()
		if i >= into.Len() {
			break // more of a variadic one
		}
		p := param{at: *at}
		switch t := types.Unalias(into.At(i).Type()).(type) {
		case *types.TypeParam, *types.Interface:
			p.value = at.typeOf(given)
			key += fmt.Sprint(" ", p.value)
		default:
			if _, ok := t.Underlying().(*types.Signature); !ok {
				continue
			}
			p.fn = given
			key += fmt.Sprint(" ", given.Pos())
		}
		params[into.At(i)] = p
	}
	// A function that was seen with the same values says nothing new, and one that calls itself
	// would never end.
	if w.seen[key] {
		return
	}
	w.seen[key] = true
	of := w.code.functions[f]
	w.body(place{of.pkg, params}, of.decl.Body)
}
