// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package noder

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"cmd/compile/internal/syntax"
)

// deriveBinary generates the methods that encoding/binary calls instead of
// using reflection:
//
//	func (T) DeriveBinaryFor() *T
//	func (T) DeriveBinaryEncode(b []byte, big bool)
//	func (*T) DeriveBinaryDecode(b []byte, big bool)
//
// DeriveBinaryFor tells encoding/binary that the other methods belong to T,
// and are not promoted from an embedded field.
func deriveBinary(pkg string, td *syntax.TypeDecl, noders []*noder) (string, error) {
	typ := td.Name.Value
	st, ok := td.Type.(*syntax.StructType)
	if !ok || td.Alias || td.TParamList != nil {
		return "", fmt.Errorf("@derive(Binary) requires a non-generic struct type")
	}
	g := &binaryGen{types: typeDecls(noders), seen: map[string]bool{typ: true}}
	layout, err := g.structLayout(st, "")
	if err != nil {
		return "", fmt.Errorf("@derive(Binary): %v", err)
	}

	var b strings.Builder
	fmt.Fprintf(&b, `package %s

import (
	derive_binary "encoding/binary"
	derive_math "math"
)

var (
	_ = derive_binary.BigEndian
	_ = derive_math.Float32bits
)

func (%[2]s) DeriveBinaryFor() *%[2]s { return nil }
`, pkg, typ)

	// Only blank fields need their size computed. Array lengths are taken
	// with len, which does not evaluate its argument, so derive_i is never
	// read.
	var vars string
	if len(g.blanks) > 0 {
		vars = "\tvar derive_i int\n\t_ = derive_i\n" + strings.Join(g.blanks, "")
	}
	for _, m := range []struct {
		recv, name string
		emit       func(*binaryType, *strings.Builder, string, string, int)
	}{
		{typ, "DeriveBinaryEncode", (*binaryType).encode},
		{"*" + typ, "DeriveBinaryDecode", (*binaryType).decode},
	} {
		fmt.Fprintf(&b, "\nfunc (derive_x %s) %s(derive_b []byte, derive_big bool) {\n%s\tif derive_big {\n", m.recv, m.name, vars)
		m.emit(layout, &b, "derive_x", "BigEndian", 0)
		b.WriteString("\t} else {\n")
		m.emit(layout, &b, "derive_x", "LittleEndian", 0)
		b.WriteString("\t}\n}\n")
	}
	return b.String(), nil
}

// A binaryType describes how a fixed-size type is encoded.
type binaryType struct {
	basic  string        // basic type, "array", or "struct"
	name   string        // how the source names the type, for conversions
	elem   *binaryType   // of an array
	fields []binaryField // of a struct
}

type binaryField struct {
	name  string // Go field name, or "" for a blank field
	blank string // variable standing in for a blank field
	typ   *binaryType
}

type binaryGen struct {
	types  map[string]*syntax.TypeDecl
	seen   map[string]bool // types being laid out
	blanks []string        // declarations of the variables for blank fields
}

// layout returns the encoding of the type x of the field called path.
func (g *binaryGen) layout(x syntax.Expr, path string) (*binaryType, error) {
	switch t := syntax.Unparen(x).(type) {
	case *syntax.Name:
		if td := g.types[t.Value]; td != nil {
			if td.TParamList != nil {
				return nil, fmt.Errorf("field %s: generic types are not supported", path)
			}
			if g.seen[t.Value] {
				return nil, fmt.Errorf("field %s: recursive type %s", path, t.Value)
			}
			g.seen[t.Value] = true
			defer delete(g.seen, t.Value)
			under, err := g.layout(td.Type, path)
			if err != nil {
				return nil, err
			}
			named := *under
			named.name = t.Value
			return &named, nil
		}
		switch t.Value {
		case "bool", "int8", "uint8", "byte", "int16", "uint16", "int32", "rune", "uint32",
			"int64", "uint64", "float32", "float64", "complex64", "complex128":
			return &binaryType{basic: t.Value, name: t.Value}, nil
		case "int", "uint", "uintptr", "string":
			return nil, fmt.Errorf("field %s: %s has no fixed size", path, t.Value)
		}
	case *syntax.ArrayType:
		if t.Len != nil {
			elem, err := g.layout(t.Elem, path)
			if err != nil {
				return nil, err
			}
			return &binaryType{basic: "array", elem: elem}, nil
		}
	case *syntax.StructType:
		return g.structLayout(t, path+".")
	case *syntax.IndexExpr:
		return nil, fmt.Errorf("field %s: generic types are not supported", path)
	case *syntax.SelectorExpr:
		return nil, fmt.Errorf("field %s: types of other packages are not supported", path)
	}
	return nil, fmt.Errorf("field %s: unsupported type (need a fixed-size type)", path)
}

func (g *binaryGen) structLayout(st *syntax.StructType, prefix string) (*binaryType, error) {
	result := &binaryType{basic: "struct"}
	for _, field := range st.FieldList {
		var name string
		if field.Name != nil {
			name = field.Name.Value
		} else if n, ok := syntax.Unparen(field.Type).(*syntax.Name); ok {
			name = n.Value // embedded
		} else {
			return nil, fmt.Errorf("unsupported embedded field (need a fixed-size type of this package)")
		}
		path := prefix + name
		if r, _ := utf8.DecodeRuneInString(name); name != "_" && !unicode.IsUpper(r) {
			return nil, fmt.Errorf("unexported field %s cannot be set by binary.Read (use _ for padding)", path)
		}
		typ, err := g.layout(field.Type, path)
		if err != nil {
			return nil, err
		}
		f := binaryField{name: name, typ: typ}
		if name == "_" {
			// A blank field cannot be named, so measure a variable of its type.
			qualified := false
			syntax.Inspect(field.Type, func(n syntax.Node) bool {
				_, ok := n.(*syntax.SelectorExpr)
				qualified = qualified || ok
				return !qualified
			})
			if qualified {
				return nil, fmt.Errorf("field %s: the type of a blank field cannot refer to other packages", path)
			}
			var src strings.Builder
			if _, err := syntax.Fprint(&src, field.Type, syntax.LineForm); err != nil {
				return nil, err
			}
			f.name, f.blank = "", fmt.Sprintf("derive_p%d", len(g.blanks))
			g.blanks = append(g.blanks, fmt.Sprintf("\tvar %s %s\n\t_ = %[1]s\n", f.blank, src.String()))
		}
		result.fields = append(result.fields, f)
	}
	return result, nil
}

// size returns an expression for the encoded size of the value x.
func (t *binaryType) size(x string) string {
	switch t.basic {
	case "bool", "int8", "uint8", "byte":
		return "1"
	case "int16", "uint16":
		return "2"
	case "int32", "rune", "uint32", "float32":
		return "4"
	case "int64", "uint64", "float64", "complex64":
		return "8"
	case "complex128":
		return "16"
	case "array":
		return "len(" + x + ")*" + t.elem.size(x+"[derive_i]")
	}
	sizes := []string{"0"}
	for _, f := range t.fields {
		sizes = append(sizes, f.typ.size(f.expr(x)))
	}
	return "(" + strings.Join(sizes, " + ") + ")"
}

func (f binaryField) expr(x string) string {
	if f.blank != "" {
		return f.blank
	}
	return x + "." + f.name
}

// isByteArray reports whether t is an array that copy can handle.
func (t *binaryType) isByteArray() bool {
	return t.basic == "array" && (t.elem.name == "byte" || t.elem.name == "uint8")
}

// encode writes statements that encode x into derive_b and advance it.
func (t *binaryType) encode(b *strings.Builder, x, order string, depth int) {
	put := func(bits int, off int, v string) {
		fmt.Fprintf(b, "derive_binary.%s.PutUint%d(derive_b[%d:], %s)\n", order, bits, off, v)
	}
	size := 0
	switch t.basic {
	case "bool":
		fmt.Fprintf(b, "derive_b[0] = 0\nif %s {\nderive_b[0] = 1\n}\n", x)
		size = 1
	case "int8", "uint8", "byte":
		fmt.Fprintf(b, "derive_b[0] = byte(%s)\n", x)
		size = 1
	case "int16", "uint16":
		put(16, 0, "uint16("+x+")")
		size = 2
	case "int32", "rune", "uint32":
		put(32, 0, "uint32("+x+")")
		size = 4
	case "int64", "uint64":
		put(64, 0, "uint64("+x+")")
		size = 8
	case "float32":
		put(32, 0, "derive_math.Float32bits(float32("+x+"))")
		size = 4
	case "float64":
		put(64, 0, "derive_math.Float64bits(float64("+x+"))")
		size = 8
	case "complex64":
		put(32, 0, "derive_math.Float32bits(real(complex64("+x+")))")
		put(32, 4, "derive_math.Float32bits(imag(complex64("+x+")))")
		size = 8
	case "complex128":
		put(64, 0, "derive_math.Float64bits(real(complex128("+x+")))")
		put(64, 8, "derive_math.Float64bits(imag(complex128("+x+")))")
		size = 16
	case "array":
		if t.isByteArray() {
			fmt.Fprintf(b, "derive_b = derive_b[copy(derive_b, %s[:]):]\n", x)
			return
		}
		i := fmt.Sprintf("derive_i%d", depth)
		fmt.Fprintf(b, "for %s := range %s {\n", i, x)
		t.elem.encode(b, x+"["+i+"]", order, depth+1)
		b.WriteString("}\n")
		return
	case "struct":
		for _, f := range t.fields {
			if f.blank != "" {
				n := f.typ.size(f.blank)
				fmt.Fprintf(b, "clear(derive_b[:%s])\nderive_b = derive_b[%[1]s:]\n", n)
				continue
			}
			f.typ.encode(b, f.expr(x), order, depth)
		}
		return
	}
	fmt.Fprintf(b, "derive_b = derive_b[%d:]\n", size)
}

// decode writes statements that set x from derive_b and advance it.
func (t *binaryType) decode(b *strings.Builder, x, order string, depth int) {
	get := func(bits, off int) string {
		return fmt.Sprintf("derive_binary.%s.Uint%d(derive_b[%d:])", order, bits, off)
	}
	set := func(v string) {
		fmt.Fprintf(b, "%s = %s(%s)\n", x, t.name, v)
	}
	size := 0
	switch t.basic {
	case "bool":
		fmt.Fprintf(b, "%s = derive_b[0] != 0\n", x)
		size = 1
	case "int8", "uint8", "byte":
		set("derive_b[0]")
		size = 1
	case "int16", "uint16":
		set(get(16, 0))
		size = 2
	case "int32", "rune", "uint32":
		set(get(32, 0))
		size = 4
	case "int64", "uint64":
		set(get(64, 0))
		size = 8
	case "float32":
		set("derive_math.Float32frombits(" + get(32, 0) + ")")
		size = 4
	case "float64":
		set("derive_math.Float64frombits(" + get(64, 0) + ")")
		size = 8
	case "complex64":
		set("complex(derive_math.Float32frombits(" + get(32, 0) + "), derive_math.Float32frombits(" + get(32, 4) + "))")
		size = 8
	case "complex128":
		set("complex(derive_math.Float64frombits(" + get(64, 0) + "), derive_math.Float64frombits(" + get(64, 8) + "))")
		size = 16
	case "array":
		if t.isByteArray() {
			fmt.Fprintf(b, "derive_b = derive_b[copy(%s[:], derive_b):]\n", x)
			return
		}
		i := fmt.Sprintf("derive_i%d", depth)
		fmt.Fprintf(b, "for %s := range %s {\n", i, x)
		t.elem.decode(b, x+"["+i+"]", order, depth+1)
		b.WriteString("}\n")
		return
	case "struct":
		for _, f := range t.fields {
			if f.blank != "" {
				fmt.Fprintf(b, "derive_b = derive_b[%s:]\n", f.typ.size(f.blank))
				continue
			}
			f.typ.decode(b, f.expr(x), order, depth)
		}
		return
	}
	fmt.Fprintf(b, "derive_b = derive_b[%d:]\n", size)
}
