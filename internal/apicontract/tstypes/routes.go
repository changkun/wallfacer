// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package tstypes

import (
	"go/ast"
	"go/types"
	"slices"
	"strings"

	"latere.ai/x/wallfacer/internal/apicontract/routetypes"
)

// Route is a route of the server as the console calls it.
type Route struct {
	Call string // such as "GET /tasks/{id}"
	Doc  string
	routetypes.Route
}

// routes returns the interface that says what each route takes and gives, and the names of the
// routes that are not in it because they never answer with JSON.
func (g *generator) routes(all []Route) string {
	var b, others strings.Builder
	b.WriteString("/** What each route takes and gives. An address without /api/ is one in the open workspace. */\n")
	b.WriteString("export interface Routes {\n")
	for _, r := range all {
		if r.Other && len(r.Answers) == 0 {
			others.WriteString("\n  | " + quote(r.Call))
			continue
		}
		b.WriteString(comment(r.Doc, "  ") + "  " + quote(r.Call) + ": {\n")
		if r.Body != nil {
			b.WriteString("    body")
			if r.Body.Optional {
				b.WriteString("?")
			}
			b.WriteString(": " + g.body(r) + ";\n")
		}
		b.WriteString("    answer: " + g.answer(r) + ";\n  };\n")
	}
	b.WriteString("}\n\n/** The routes that answer with a file, a page or a stream, and never with JSON. */\n")
	b.WriteString("export type OtherRoute = never" + others.String() + ";\n")
	return b.String()
}

// answer returns the type of what a route answers with. One without an answer gives null.
func (g *generator) answer(r Route) string {
	var forms []string
	for _, t := range r.Answers {
		forms = append(forms, g.typed(r, t))
	}
	slices.Sort(forms)
	forms = slices.Compact(forms)
	if r.Other {
		forms = append(forms, "string")
	}
	if r.Empty || len(forms) == 0 {
		forms = append(forms, "null")
	}
	return strings.Join(forms, " | ")
}

// typed returns the form of a type that the compiler has found. A pointer stands for what it
// points to, because no handler answers with one that is nil.
func (g *generator) typed(r Route, t types.Type) string {
	switch t := types.Unalias(t).(type) {
	case *types.Pointer:
		return g.typed(r, t.Elem())
	case *types.Slice:
		return g.typed(r, t.Elem()) + "[]"
	case *types.Map:
		return "Record<string, " + g.typed(r, t.Elem()) + ">"
	case *types.Basic:
		if form, ok := basic[t.Name()]; ok {
			return form
		}
	case *types.Named:
		name := t.Obj()
		if dir, ours := strings.CutPrefix(name.Pkg().Path(), module); ours {
			if known := g.types[dir+"."+name.Name()]; known != nil {
				return g.want(known)
			}
		}
		if form, ok := foreign[name.Pkg().Name()+"."+name.Name()]; ok {
			return form
		}
	}
	g.fail("%s: no TypeScript form for the answer %s; give it a type with a name", r.Call, t)
	return "unknown"
}

// body returns the type of what a route reads. A field can be left out that is a pointer, a
// list, a map or a bool, or whose tag has omitzero: the handler takes the zero value for it.
func (g *generator) body(r Route) string {
	at := &goType{pkg: r.Body.Dir, name: r.Call, file: r.Body.File}
	st, ok := r.Body.Type.(*ast.StructType)
	if named := g.resolve(at, r.Body.Type); named != nil && named.spec != nil {
		if st, ok = named.spec.Type.(*ast.StructType); ok {
			at = named
		}
	}
	if !ok {
		return g.typeOf(at, r.Body.Type, "    ")
	}
	return g.object(at, st, "    ", true)
}

// canBeLeftOut reports whether a field of a body can be.
func canBeLeftOut(e ast.Expr) bool {
	switch e := e.(type) {
	case *ast.StarExpr, *ast.MapType:
		return true
	case *ast.ArrayType:
		return e.Len == nil
	default:
		return exprString(e) == "bool" || exprString(e) == "jsontext.Value"
	}
}
