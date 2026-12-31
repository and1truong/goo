// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package noder

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"cmd/compile/internal/syntax"
)

// @derive(HTTPRequest) generates
//
//	func (*T) Bind(*http.Request) error
//
// which fills a struct from a request. Every exported field names its source
// with a tag:
//
//	ID    uint64   `path:"id"`            // r.PathValue; must not be empty
//	Limit int      `query:"limit"`        // optional: unchanged if absent
//	Tags  []string `query:"tag"`          // all values
//	Token string   `header:"X-Token,required"`
//	Body  Body     `bind:"-"`             // skipped
//
// A field may be a string, bool, integer or floating-point type, a type of this
// package based on one of those, or a type of this package with an
// UnmarshalText method. Outside the path, it may also be a pointer to or a
// slice of such a type. Binding stops at the first error.
//
// The generated code imports fmt, net/http and strconv. go/build adds those
// imports to the package, and go/types declares Bind (see go/types/derive.go).

type bindField struct {
	goName         string
	source, name   string // source is "path", "query" or "header"
	required       bool
	pointer, slice bool
	elem           string // element type as written
	parse          string // basic type to parse, or "" to use UnmarshalText
}

// deriveHTTPRequest returns the source of a file declaring the Bind method of td.
func deriveHTTPRequest(pkgName string, td *syntax.TypeDecl, noders []*noder) (string, error) {
	typ := td.Name.Value
	st, _ := td.Type.(*syntax.StructType)
	if td.Alias || td.TParamList != nil || st == nil {
		return "", fmt.Errorf("@derive(HTTPRequest) requires a non-generic struct type, as in \"type %s struct\"", typ)
	}
	fields, err := bindFields(st, noders)
	if err != nil {
		return "", fmt.Errorf("@derive(HTTPRequest): %s: %v", typ, err)
	}

	var b strings.Builder
	fmt.Fprintf(&b, `package %s

import (
	derive_fmt "fmt"
	derive_http "net/http"
	derive_strconv "strconv"
)

var (
	_ = derive_fmt.Errorf
	_ = derive_strconv.Itoa
)

func (derive_x *%s) Bind(derive_r *derive_http.Request) error {
`, pkgName, typ)
	for _, f := range fields {
		if f.source == "query" {
			b.WriteString("\tderive_query := derive_r.URL.Query()\n")
			break
		}
	}
	for _, f := range fields {
		writeBindField(&b, f)
	}
	b.WriteString("\treturn nil\n}\n")
	return b.String(), nil
}

func writeBindField(b *strings.Builder, f bindField) {
	what := fmt.Sprintf("%s %q", f.source, f.name) // for error messages
	fail := func(format string, args ...string) string {
		quoted := strconv.Quote("bind " + strings.ReplaceAll(what, "%", "%%") + ": " + format)
		return "return derive_fmt.Errorf(" + strings.Join(append([]string{quoted}, args...), ", ") + ")"
	}

	// convert writes the statements that turn derive_s into a value
	// and returns the expression for it.
	convert := func() string {
		if f.parse == "" {
			fmt.Fprintf(b, "var derive_v %s\nif err := derive_v.UnmarshalText([]byte(derive_s)); err != nil {\n%s\n}\n", f.elem, fail("%w", "err"))
			return "derive_v"
		}
		var call string
		switch f.parse {
		case "string":
			return f.elem + "(derive_s)"
		case "bool":
			call = "ParseBool(derive_s)"
		case "float32", "float64":
			call = "ParseFloat(derive_s, " + strings.TrimPrefix(f.parse, "float") + ")"
		case "int", "int8", "int16", "int32", "int64", "rune":
			call = "ParseInt(derive_s, 10, " + bitSize(f.parse) + ")"
		default:
			call = "ParseUint(derive_s, 10, " + bitSize(f.parse) + ")"
		}
		fmt.Fprintf(b, "derive_v, err := derive_strconv.%s\nif err != nil {\n%s\n}\n", call, fail("%w", "err"))
		return f.elem + "(derive_v)"
	}
	store := func() {
		v := convert()
		if f.pointer {
			fmt.Fprintf(b, "derive_p := %s\nderive_x.%s = &derive_p\n", v, f.goName)
		} else {
			fmt.Fprintf(b, "derive_x.%s = %s\n", f.goName, v)
		}
	}

	switch f.source {
	case "path":
		fmt.Fprintf(b, "{\nderive_s := derive_r.PathValue(%q)\nif derive_s == \"\" {\n%s\n}\n", f.name, fail("missing value"))
		store()
		b.WriteString("}\n")
		return
	case "query":
		fmt.Fprintf(b, "if derive_all := derive_query[%q]; len(derive_all) > 0 {\n", f.name)
	case "header":
		fmt.Fprintf(b, "if derive_all := derive_r.Header.Values(%q); len(derive_all) > 0 {\n", f.name)
	}
	if f.slice {
		fmt.Fprintf(b, "derive_list := make([]%s, 0, len(derive_all))\nfor _, derive_s := range derive_all {\n", f.elem)
		v := convert()
		fmt.Fprintf(b, "derive_list = append(derive_list, %s)\n}\nderive_x.%s = derive_list\n", v, f.goName)
	} else {
		b.WriteString("derive_s := derive_all[0]\n")
		store()
	}
	if f.required {
		fmt.Fprintf(b, "} else {\n%s\n}\n", fail("missing value"))
	} else {
		b.WriteString("}\n")
	}
}

// bitSize returns the bit size argument of strconv for an integer type.
func bitSize(typ string) string {
	switch typ {
	case "int8", "uint8", "byte":
		return "8"
	case "int16", "uint16":
		return "16"
	case "int32", "uint32", "rune":
		return "32"
	case "int64", "uint64":
		return "64"
	}
	return "0" // int, uint, uintptr
}

func bindFields(st *syntax.StructType, noders []*noder) ([]bindField, error) {
	types := typeDecls(noders)
	var fields []bindField
	seen := make(map[string]string) // source and name to Go name
	for i, field := range st.FieldList {
		var tag string
		if i < len(st.TagList) && st.TagList[i] != nil {
			tag, _ = strconv.Unquote(st.TagList[i].Value)
		}
		st := reflect.StructTag(tag)
		if st.Get("bind") == "-" {
			continue
		}
		if field.Name == nil {
			return nil, fmt.Errorf("embedded fields are not supported (use `bind:\"-\"` to skip one)")
		}
		f := bindField{goName: field.Name.Value}
		if f.goName == "_" {
			continue
		}

		var value string
		for _, source := range []string{"path", "query", "header"} {
			v, ok := st.Lookup(source)
			if !ok {
				continue
			}
			if f.source != "" {
				return nil, fmt.Errorf("field %s has both a %s and a %s tag", f.goName, f.source, source)
			}
			f.source, value = source, v
		}
		if r, _ := utf8.DecodeRuneInString(f.goName); !unicode.IsUpper(r) {
			if f.source != "" {
				return nil, fmt.Errorf("unexported field %s cannot have a %s tag", f.goName, f.source)
			}
			continue
		}
		if f.source == "" {
			return nil, fmt.Errorf("field %s has no path, query or header tag (use `bind:\"-\"` to skip it)", f.goName)
		}

		name, option, hasOption := strings.Cut(value, ",")
		if name == "" {
			return nil, fmt.Errorf("field %s has an empty %s name", f.goName, f.source)
		}
		f.name = name
		if hasOption {
			if option != "required" || f.source == "path" {
				return nil, fmt.Errorf("field %s: unknown %s tag option %q", f.goName, f.source, option)
			}
			f.required = true
		}
		key := f.source + " " + f.name
		if f.source == "header" {
			key = strings.ToLower(key) // header names are case-insensitive
		}
		if other, ok := seen[key]; ok {
			return nil, fmt.Errorf("fields %s and %s are both bound to %s %q", other, f.goName, f.source, f.name)
		}
		seen[key] = f.goName

		typ := syntax.Unparen(field.Type)
		switch t := typ.(type) {
		case *syntax.SliceType:
			f.slice, typ = true, syntax.Unparen(t.Elem)
		case *syntax.Operation:
			if t.Op == syntax.Mul && t.Y == nil {
				f.pointer, typ = true, syntax.Unparen(t.X)
			}
		}
		if f.source == "path" && (f.slice || f.pointer) {
			return nil, fmt.Errorf("field %s: a path value cannot be bound to a slice or pointer", f.goName)
		}
		n, _ := typ.(*syntax.Name)
		ok := false
		if n != nil {
			f.elem = n.Value
			f.parse, ok = bindParser(n.Value, types, noders, 0)
		}
		if !ok {
			return nil, fmt.Errorf("field %s: unsupported type (need a basic type, or a type of this package based on one or with an UnmarshalText method)", f.goName)
		}
		fields = append(fields, f)
	}
	return fields, nil
}

// bindParser returns how to parse a value of the named type: the basic type it
// is based on, or "" if the type has its own UnmarshalText method.
func bindParser(name string, types map[string]*syntax.TypeDecl, noders []*noder, depth int) (string, bool) {
	td := types[name]
	if td == nil {
		switch name {
		case "string", "bool", "int", "int8", "int16", "int32", "int64", "rune",
			"uint", "uint8", "uint16", "uint32", "uint64", "uintptr", "byte",
			"float32", "float64":
			return name, true
		}
		return "", false
	}
	if hasMethod(name, "UnmarshalText", noders) {
		return "", true
	}
	// A defined type does not inherit the methods of its underlying type,
	// but an alias is that type.
	under, ok := td.Type.(*syntax.Name)
	if !ok || depth > len(types) || td.TParamList != nil {
		return "", false
	}
	parse, ok := bindParser(under.Value, types, noders, depth+1)
	if parse == "" && !td.Alias {
		return "", false
	}
	return parse, ok
}

// typeDecls returns the package-level type declarations by name.
func typeDecls(noders []*noder) map[string]*syntax.TypeDecl {
	types := make(map[string]*syntax.TypeDecl)
	for _, p := range noders {
		for _, decl := range p.file.DeclList {
			if td, ok := decl.(*syntax.TypeDecl); ok {
				types[td.Name.Value] = td
			}
		}
	}
	return types
}

// hasMethod reports whether the package declares a method of that name
// on the type typ.
func hasMethod(typ, method string, noders []*noder) bool {
	for _, p := range noders {
		for _, decl := range p.file.DeclList {
			fn, ok := decl.(*syntax.FuncDecl)
			if !ok || fn.Recv == nil || fn.Name.Value != method {
				continue
			}
			recv := syntax.Unparen(fn.Recv.Type)
			if ptr, ok := recv.(*syntax.Operation); ok && ptr.Op == syntax.Mul && ptr.Y == nil {
				recv = syntax.Unparen(ptr.X)
			}
			if isName(recv, typ) {
				return true
			}
		}
	}
	return false
}
