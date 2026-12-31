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

// @derive(JSON) generates a codec for a struct type that encoding/json/v2 uses
// in place of reflection (see encoding/json/v2/arshal_derived.go). It must
// behave exactly like reflection with default options, so whatever it cannot
// reproduce is a compile error.
//
// The generated code imports encoding/json/v2 and encoding/json/jsontext.
// go/build adds those imports to the package (see addDerivedImports).

// jsonKind classifies a field type by how it is written.
type jsonKind int

const (
	jsonOther jsonKind = iota // encoded by encoding/json/v2
	jsonString
	jsonBool
	jsonInt
	jsonUint
	jsonFloat
	jsonSlice
	jsonMap
	jsonPointer
)

type jsonField struct {
	goName, name        string
	kind, elem          jsonKind // elem is the kind a jsonPointer points to
	omitzero, omitempty bool
}

// deriveJSON returns the source of a file declaring the codec of td.
func deriveJSON(pkgName string, td *syntax.TypeDecl, noders []*noder) (string, error) {
	typ := td.Name.Value
	st, _ := td.Type.(*syntax.StructType)
	if td.Alias || td.TParamList != nil || st == nil {
		return "", fmt.Errorf("@derive(JSON) requires a non-generic struct type, as in \"type %s struct\"", typ)
	}
	if method := jsonMethodOf(typ, noders); method != "" {
		return "", fmt.Errorf("@derive(JSON): %s already has a %s method", typ, method)
	}
	fields, err := jsonFields(st, declaredNames(noders))
	if err != nil {
		return "", fmt.Errorf("@derive(JSON): %s: %v", typ, err)
	}

	var b strings.Builder
	fmt.Fprintf(&b, `package %s

import (
	derive_jsontext "encoding/json/jsontext"
	derive_json "encoding/json/v2"
)

var _ = derive_json.MarshalEncode

func (*%[2]s) DeriveJSONFor() *%[2]s { return nil }
`, pkgName, typ)
	writeJSONMarshal(&b, typ, fields)
	writeJSONUnmarshal(&b, typ, fields)
	return b.String(), nil
}

func writeJSONMarshal(b *strings.Builder, typ string, fields []jsonField) {
	check := func(call string) {
		fmt.Fprintf(b, "\tif err := %s; err != nil {\n\t\treturn err\n\t}\n", call)
	}
	fmt.Fprintf(b, "\nfunc (derive_x *%s) DeriveMarshalJSONTo(derive_enc *derive_jsontext.Encoder) error {\n", typ)
	check("derive_json.DerivedBeginObject(derive_enc)")
	for _, f := range fields {
		x := "derive_x." + f.goName
		cond := jsonPresent(f, x)
		if cond != "" {
			fmt.Fprintf(b, "\tif %s {\n", cond)
		}
		fmt.Fprintf(b, "\tderive_json.DerivedName(derive_enc, %q)\n", f.name)
		switch f.kind {
		case jsonString:
			check(fmt.Sprintf("derive_json.DerivedString(derive_enc, %s)", x))
		case jsonBool:
			check(fmt.Sprintf("derive_json.DerivedBool(derive_enc, %s)", x))
		case jsonInt:
			check(fmt.Sprintf("derive_json.DerivedInt(derive_enc, int64(%s))", x))
		case jsonUint:
			check(fmt.Sprintf("derive_json.DerivedUint(derive_enc, uint64(%s))", x))
		default:
			check(fmt.Sprintf("derive_json.MarshalEncode(derive_enc, &%s)", x))
		}
		if cond != "" {
			b.WriteString("\t}\n")
		}
	}
	b.WriteString("\treturn derive_enc.WriteToken(derive_jsontext.EndObject)\n}\n")
}

// jsonPresent returns the condition under which the field x is written,
// or "" if it is always written.
func jsonPresent(f jsonField, x string) string {
	var conds []string
	if f.omitzero {
		switch f.kind {
		case jsonString:
			conds = append(conds, x+` != ""`)
		case jsonBool:
			conds = append(conds, x)
		case jsonInt, jsonUint, jsonFloat:
			conds = append(conds, x+" != 0")
		default:
			conds = append(conds, x+" != nil")
		}
	}
	if f.omitempty {
		switch {
		case f.kind == jsonString:
			conds = append(conds, x+` != ""`)
		case f.kind == jsonSlice || f.kind == jsonMap:
			conds = append(conds, "len("+x+") != 0")
		case f.kind == jsonPointer && f.elem == jsonString:
			conds = append(conds, fmt.Sprintf(`%s != nil && *%s != ""`, x, x))
		case f.kind == jsonPointer:
			conds = append(conds, x+" != nil")
		}
		// Numbers and booleans are never empty.
	}
	return strings.Join(conds, " && ")
}

func writeJSONUnmarshal(b *strings.Builder, typ string, fields []jsonField) {
	fmt.Fprintf(b, `
func (derive_x *%s) DeriveUnmarshalJSONFrom(derive_dec *derive_jsontext.Decoder) error {
	if err := derive_json.DerivedReadObject(derive_dec); err != nil {
		return err
	}
`, typ)
	if len(fields) > 0 {
		fmt.Fprintf(b, "\tvar derive_seen [%d]bool\n", len(fields))
	}
	b.WriteString(`	for derive_dec.PeekKind() != '}' {
		derive_name, err := derive_json.DerivedReadName(derive_dec)
		if err != nil {
			return err
		}
		switch string(derive_name) {
`)
	for i, f := range fields {
		x := "derive_x." + f.goName
		fmt.Fprintf(b, `		case %q:
			if derive_seen[%[2]d] {
				if err := derive_json.DerivedDuplicate(derive_dec, derive_name); err != nil {
					return err
				}
			}
			derive_seen[%[2]d] = true
`, f.name, i)
		var call string
		switch f.kind {
		case jsonString:
			call = "derive_json.DerivedReadString(derive_dec, &" + x + ")"
		case jsonBool:
			call = "derive_json.DerivedReadBool(derive_dec, &" + x + ")"
		default:
			call = "derive_json.UnmarshalDecode(derive_dec, &" + x + ")"
		}
		fmt.Fprintf(b, "\t\t\tif err := %s; err != nil {\n\t\t\t\treturn err\n\t\t\t}\n", call)
	}
	b.WriteString(`		default:
			if err := derive_json.DerivedSkipUnknown(derive_dec, derive_name); err != nil {
				return err
			}
		}
	}
	_, err := derive_dec.ReadToken()
	return err
}
`)
}

// jsonFields returns the JSON members of st, in order.
func jsonFields(st *syntax.StructType, shadowed map[string]bool) ([]jsonField, error) {
	var fields []jsonField
	names := make(map[string]string) // JSON name to Go name
	for i, field := range st.FieldList {
		if field.Name == nil {
			return nil, fmt.Errorf("embedded fields are not supported")
		}
		goName := field.Name.Value
		if goName == "_" {
			continue
		}

		var tag string
		if i < len(st.TagList) && st.TagList[i] != nil {
			tag, _ = strconv.Unquote(st.TagList[i].Value)
		}
		value, tagged := reflect.StructTag(tag).Lookup("json")
		if !tagged && (strings.HasPrefix(tag, "json:") || strings.Contains(tag, " json:")) {
			return nil, fmt.Errorf("field %s has a malformed json tag %#q", goName, tag)
		}
		if value == "-" {
			continue
		}
		if r, _ := utf8.DecodeRuneInString(goName); !unicode.IsUpper(r) {
			if tagged {
				return nil, fmt.Errorf("unexported field %s cannot have a json tag", goName)
			}
			continue
		}

		f := jsonField{goName: goName}
		name, options, hasOptions := strings.Cut(value, ",")
		if strings.ContainsAny(name, `'"\`) || !utf8.ValidString(name) || strings.ContainsFunc(name, unicode.IsControl) {
			return nil, fmt.Errorf("field %s: quotes, backslashes and control characters are not supported in JSON names", goName)
		}
		f.name = name
		if name == "" {
			f.name = goName
		}
		for hasOptions {
			var option string
			option, options, hasOptions = strings.Cut(options, ",")
			switch option {
			case "omitzero":
				f.omitzero = true
			case "omitempty":
				f.omitempty = true
			default:
				return nil, fmt.Errorf("field %s: unknown or unsupported json tag option %q", goName, option)
			}
		}

		typ := syntax.Unparen(field.Type)
		f.kind = jsonKindOf(typ, shadowed)
		if f.kind == jsonPointer {
			f.elem = jsonKindOf(syntax.Unparen(typ.(*syntax.Operation).X), shadowed)
		}
		switch typ.(type) {
		case *syntax.ChanType, *syntax.FuncType:
			return nil, fmt.Errorf("field %s: channels and functions cannot be encoded", goName)
		}
		basic := f.kind >= jsonString && f.kind <= jsonFloat
		reference := f.kind == jsonSlice || f.kind == jsonMap || f.kind == jsonPointer
		if f.omitzero && !basic && !reference {
			return nil, fmt.Errorf("field %s: omitzero is only supported for basic, slice, map and pointer types", goName)
		}
		if f.omitempty && (!basic && !reference || f.kind == jsonPointer && (f.elem < jsonString || f.elem > jsonFloat)) {
			return nil, fmt.Errorf("field %s: omitempty is only supported for basic, slice, map and pointer-to-basic types", goName)
		}

		if other, ok := names[f.name]; ok {
			return nil, fmt.Errorf("fields %s and %s have the same JSON name %q", other, goName, f.name)
		}
		names[f.name] = goName
		fields = append(fields, f)
	}
	if len(fields) == 0 && len(st.FieldList) > 0 {
		return nil, fmt.Errorf("struct has no exported fields to encode")
	}
	return fields, nil
}

func jsonKindOf(typ syntax.Expr, shadowed map[string]bool) jsonKind {
	switch typ := typ.(type) {
	case *syntax.Name:
		// A type defined by the package may have its own methods.
		if shadowed[typ.Value] {
			return jsonOther
		}
		switch typ.Value {
		case "string":
			return jsonString
		case "bool":
			return jsonBool
		case "int", "int8", "int16", "int32", "int64", "rune":
			return jsonInt
		case "uint", "uint8", "uint16", "uint32", "uint64", "uintptr", "byte":
			return jsonUint
		case "float32", "float64":
			return jsonFloat
		}
	case *syntax.SliceType:
		return jsonSlice
	case *syntax.MapType:
		return jsonMap
	case *syntax.Operation:
		if typ.Op == syntax.Mul && typ.Y == nil {
			return jsonPointer
		}
	}
	return jsonOther
}

// declaredNames returns the names of the package-level types.
func declaredNames(noders []*noder) map[string]bool {
	names := make(map[string]bool)
	for _, p := range noders {
		for _, decl := range p.file.DeclList {
			if td, ok := decl.(*syntax.TypeDecl); ok {
				names[td.Name.Value] = true
			}
		}
	}
	return names
}

// jsonMethodOf returns the name of a hand-written method of typ that
// encoding/json/v2 would use instead of a derived codec, or "".
func jsonMethodOf(typ string, noders []*noder) string {
	for _, p := range noders {
		for _, decl := range p.file.DeclList {
			fn, ok := decl.(*syntax.FuncDecl)
			if !ok || fn.Recv == nil {
				continue
			}
			recv := syntax.Unparen(fn.Recv.Type)
			if ptr, ok := recv.(*syntax.Operation); ok && ptr.Op == syntax.Mul && ptr.Y == nil {
				recv = syntax.Unparen(ptr.X)
			}
			if !isName(recv, typ) {
				continue
			}
			switch name := fn.Name.Value; name {
			case "MarshalJSON", "MarshalJSONTo", "MarshalText", "AppendText",
				"UnmarshalJSON", "UnmarshalJSONFrom", "UnmarshalText":
				return name
			}
		}
	}
	return ""
}
