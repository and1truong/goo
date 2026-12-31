// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package types

import "go/ast"

// declareDerived declares the methods that the compiler generates for the
// @derive annotation x of the type obj and that other code may call. Only the
// signatures matter here; the compiler generates the bodies and reports invalid
// uses of @derive. (See cmd/compile/internal/noder/derive.go.)
func (check *Checker) declareDerived(obj *TypeName, x *ast.Derive) {
	if x == nil {
		return
	}
	named, _ := obj.typ.(*Named)
	if named == nil || obj.IsAlias() || named.TypeParams().Len() > 0 {
		return
	}
	for _, name := range x.Names {
		pos := name.Pos()
		declare := func(method string, recv Type, params []*Var, result Type) {
			sig := NewSignatureType(NewParam(pos, check.pkg, "", recv), nil, nil,
				NewTuple(params...), NewTuple(NewParam(pos, check.pkg, "", result)), false)
			named.AddMethod(NewFunc(pos, check.pkg, method, sig))
		}
		switch name.Name {
		case "String":
			if t, ok := named.Underlying().(*Basic); ok && t.Info()&IsInteger != 0 {
				declare("String", named, nil, Typ[String])
			}
		case "HTTPRequest":
			if _, ok := named.Underlying().(*Struct); !ok {
				continue
			}
			http := check.importPackage(name, "net/http", ".")
			request, _ := http.Scope().Lookup("Request").(*TypeName)
			if request == nil {
				continue // the import failed and has been reported
			}
			r := NewParam(pos, check.pkg, "r", NewPointer(request.Type()))
			declare("Bind", NewPointer(named), []*Var{r}, Universe.Lookup("error").Type())
		}
	}
}
