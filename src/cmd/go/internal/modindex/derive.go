// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build !cmd_go_bootstrap

package modindex

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
)

// derivedImports lists, for each deriver, the packages imported by the code
// that the compiler generates for it.
var derivedImports = map[string][]string{
	"Binary":      {"encoding/binary", "math"},
	"HTTPRequest": {"fmt", "net/http", "strconv"},
	"JSON":        {"encoding/json/jsontext", "encoding/json/v2"},
}

// addDerivedImports records the imports of the code that the compiler generates
// for "@derive". The file does not name those packages, but they must be
// built, and be listed for the compiler, before the file can be compiled.
func addDerivedImports(r *importReader, info *fileInfo) {
	// Such a declaration can only appear after the imports,
	// so look for it in the rest of the file.
	r.readRest()
	if r.err != nil || !bytes.Contains(r.buf, []byte("@derive")) {
		r.err = nil // the compiler reports errors in the rest of the file
		return
	}
	// Syntax errors are left to the compiler, too.
	f, _ := parser.ParseFile(token.NewFileSet(), info.name, r.buf, parser.SkipObjectResolution)
	if f == nil {
		return
	}
	seen := make(map[string]bool)
	for _, decl := range f.Decls {
		d, ok := decl.(*ast.GenDecl)
		if !ok || d.Derive == nil {
			continue
		}
		for _, name := range d.Derive.Names {
			if seen[name.Name] {
				continue
			}
			seen[name.Name] = true
			for _, path := range derivedImports[name.Name] {
				info.imports = append(info.imports, fileImport{path, info.parsed.Package, nil})
			}
		}
	}
}
