// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package types

import "go/ast"

// declareDerived declares the methods that the compiler generates for the
// @derive annotation x of the type obj. Only the signatures matter here; the
// compiler generates the bodies and reports invalid uses of @derive.
// (See cmd/compile/internal/noder/derive.go.)
func (check *Checker) declareDerived(obj *TypeName, x *ast.Derive) {
	if x == nil {
		return
	}
	named, _ := obj.typ.(*Named)
	if named == nil || obj.IsAlias() || named.TypeParams().Len() > 0 {
		return
	}
	for _, name := range x.Names {
		if name.Name != "String" {
			continue
		}
		if t, ok := named.Underlying().(*Basic); !ok || t.Info()&IsInteger == 0 {
			continue
		}
		recv := NewParam(name.Pos(), check.pkg, "", named)
		result := NewParam(name.Pos(), check.pkg, "", Typ[String])
		sig := NewSignatureType(recv, nil, nil, nil, NewTuple(result), false)
		named.AddMethod(NewFunc(name.Pos(), check.pkg, "String", sig))
	}
}
