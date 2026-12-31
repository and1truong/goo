// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package binary

import "reflect"

// The compiler generates the methods of these interfaces for struct types
// declared with @derive(Binary). They encode and decode the same bytes as the
// reflection-based code, which ignores all methods. The length of b is the
// encoded size of the type.
type derivedEncoder interface {
	DeriveBinaryEncode(b []byte, big bool)
}

type derivedDecoder interface {
	derivedEncoder
	DeriveBinaryDecode(b []byte, big bool)
}

// structInfo is what is cached about a struct type.
type structInfo struct {
	size    int  // as returned by sizeof
	derived bool // the type was declared with @derive(Binary)
}

func infoOf(t reflect.Type) structInfo {
	if info, ok := structSize.Load(t); ok {
		return info.(structInfo)
	}
	// A struct that embeds a derived type has its methods too, and they
	// would leave out the other fields. Their DeriveBinaryFor still
	// returns a pointer to the embedded type.
	m, ok := t.MethodByName("DeriveBinaryFor")
	info := structInfo{
		size:    sizeof(t),
		derived: ok && m.Type.NumOut() == 1 && m.Type.Out(0) == reflect.PointerTo(t),
	}
	structSize.Store(t, info)
	return info
}

// sizeAndDerived is dataSize(v), and whether v has generated code.
func sizeAndDerived(v reflect.Value) (size int, derived bool) {
	if v.Kind() == reflect.Struct {
		info := infoOf(v.Type())
		return info.size, info.derived
	}
	return dataSize(v), false
}

// derivedCodec returns the generated code that handles data, a T or *T where
// T is derived, in the given byte order. If data is a pointer, the result also
// implements derivedDecoder.
func derivedCodec(order ByteOrder, data any) (codec derivedEncoder, big, ok bool) {
	// The generated code only knows the byte orders of this package.
	switch order.(type) {
	case bigEndian:
		big = true
	case littleEndian:
	case nativeEndian:
		big = order.Uint16([]byte{0, 1}) == 1
	default:
		return nil, false, false
	}
	codec, ok = data.(derivedEncoder)
	return codec, big, ok
}
