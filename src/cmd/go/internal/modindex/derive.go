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
	"sync"
)

// derivedImports lists, for each deriver, the packages imported by the code
// that the compiler generates for it.
var derivedImports = map[string][]string{
	"Binary":      {"encoding/binary", "math"},
	"HTTPRequest": {"fmt", "net/http", "strconv"},
	"JSON":        {"encoding/json/jsontext", "encoding/json/v2"},
}

// restBuffers holds buffers for the files that addDerivedImports reads.
var restBuffers = sync.Pool{New: func() any { return new(bytes.Buffer) }}

// addDerivedImports records the imports of the code that the compiler generates
// for "@derive". The file does not name those packages, but they must be
// built, and be listed for the compiler, before the file can be compiled.
//
// It may consume the rest of the file without keeping it in r.buf, so it must
// be the last to read from r.
func addDerivedImports(r *importReader, info *fileInfo) {
	// Such a declaration can only appear after the imports, so look for it
	// in the rest of the file. Most files have none, so read it into a
	// buffer that is used again.
	src := r.buf
	if !r.eof {
		rest := restBuffers.Get().(*bytes.Buffer)
		defer restBuffers.Put(rest)
		rest.Reset()
		rest.Write(r.buf)
		if _, err := rest.ReadFrom(r.b); err != nil {
			return // the compiler reports errors in the rest of the file
		}
		src = rest.Bytes()
	}
	if !mentionsDerive(src) {
		return
	}
	// Syntax errors are left to the compiler, too.
	f, _ := parser.ParseFile(token.NewFileSet(), info.name, src, parser.SkipObjectResolution)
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

// mentionsDerive reports whether src has "@derive", which may have space
// after the "@", outside lines that are comments.
func mentionsDerive(src []byte) bool {
	for off := 0; ; {
		i := bytes.IndexByte(src[off:], '@')
		if i < 0 {
			return false
		}
		at := off + i
		off = at + 1
		if !bytes.HasPrefix(bytes.TrimLeft(src[off:], " \t\r\n"), []byte("derive")) {
			continue
		}
		line := src[bytes.LastIndexByte(src[:at], '\n')+1 : at]
		if !bytes.HasPrefix(bytes.TrimLeft(line, " \t"), []byte("//")) {
			return true
		}
	}
}
