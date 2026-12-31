// run

// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Test @derive(Binary) against the reflection-based code of encoding/binary.

package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"io"
	"math/rand/v2"
)

const size = 3

type Flag bool

type ID uint32

type Alias = ID

type MAC [6]byte

type Octet uint8

type Pair struct {
	X int16
	_ uint8
	Y int8
}

type Prefix struct{ Len uint16 }

@derive(Binary)
type Header struct {
	B      bool
	F      Flag
	I8     int8
	I16    int16
	I32    int32
	R      rune
	I64    int64
	U8     uint8
	By     byte
	U16    uint16
	U32    uint32
	U64    uint64
	F32    float32
	F64    float64
	C64    complex64
	C128   complex128
	ID     ID
	Al     Alias
	MAC    MAC
	Sum    [sha256.Size]byte
	Octets [size]Octet
	Flags  [2]Flag
	Grid   [2][size]uint16
	None   [0][size]uint16
	Pairs  [size]Pair
	Deep   [2]struct {
		P [2]Pair
		_ [size]byte
	}
	Anon struct{ A, B ID }
	Prefix
	_    [size]uint16
	_    Pair
	_    [2]struct{ A, B uint8 }
	_    uint32
	Last uint8
}

// Plain has the fields of Header but none of its methods.
type Plain Header

type Wrapper struct {
	Header
	Extra uint16
}

type generated interface {
	DeriveBinaryEncode([]byte, bool)
	DeriveBinaryDecode([]byte, bool)
}

type custom struct{ binary.ByteOrder }

func main() {
	var h Header
	gen, ok := any(&h).(generated)
	check(ok, "no generated methods")
	n := binary.Size((*Plain)(&h))
	check(binary.Size(h) == n && binary.Size(&h) == n && binary.Size([]Header{h, h}) == 2*n,
		"sizes: %d %d %d, want %d", binary.Size(h), binary.Size(&h), binary.Size([]Header{h, h}), n)
	check(binary.Size(Wrapper{}) == n+2, "size of a struct embedding Header")

	r := rand.NewChaCha8([32]byte{})
	for i := range 500 {
		order := []binary.ByteOrder{binary.BigEndian, binary.LittleEndian, binary.NativeEndian, custom{binary.BigEndian}}[i%4]
		random := make([]byte, n+1)
		r.Read(random)

		// Reflection quiets signaling NaNs and the generated code does
		// not, so take as input what reflection encodes.
		var p Plain
		m, err := binary.Decode(random, order, &p)
		check(err == nil && m == n, "Decode: %d %v", m, err)
		want, err := binary.Append(nil, order, &p)
		check(err == nil && len(want) == n, "Append: %d %v", len(want), err)

		same := func(what string, got []byte, err error) {
			check(err == nil && bytes.Equal(got, want), "%s with %v: error %v\n got %x\nwant %x", what, order, err, got, want)
		}

		var got Header
		m, err = binary.Decode(random, order, &got)
		check(err == nil && m == n, "Decode: %d %v", m, err)
		b, err := binary.Append(nil, order, (*Plain)(&got))
		same("Decode", b, err)

		got = Header{}
		err = binary.Read(bytes.NewReader(want), order, &got)
		check(err == nil, "Read: %v", err)
		b, err = binary.Append(nil, order, (*Plain)(&got))
		same("Read", b, err)

		for _, data := range []any{got, &got} {
			b, err = binary.Append([]byte("x"), order, data)
			same("Append", b[1:], err)
			b = bytes.Repeat([]byte{0xa5}, n+1)
			m, err = binary.Encode(b, order, data)
			check(m == n && b[n] == 0xa5, "Encode wrote %d bytes", m)
			same("Encode", b[:n], err)
			var w bytes.Buffer
			err = binary.Write(&w, order, data)
			same("Write", w.Bytes(), err)
		}

		// The generated code, without encoding/binary.
		if order == binary.BigEndian {
			b = bytes.Repeat([]byte{0xa5}, n)
			gen.DeriveBinaryDecode(want, true)
			gen.DeriveBinaryEncode(b, true)
			same("DeriveBinaryEncode", b, nil)
		}
	}

	// Errors are those of the reflection-based code.
	short := make([]byte, n-1)
	for _, data := range []any{&h, (*Plain)(&h)} {
		_, err := binary.Encode(short, binary.BigEndian, data)
		check(err != nil && err.Error() == "buffer too small", "Encode: %v", err)
		_, err = binary.Decode(short, binary.BigEndian, data)
		check(err != nil && err.Error() == "buffer too small", "Decode: %v", err)
		err = binary.Read(bytes.NewReader(short), binary.BigEndian, data)
		check(err == io.ErrUnexpectedEOF, "Read: %v", err)
		err = binary.Read(bytes.NewReader(nil), binary.BigEndian, data)
		check(err == io.EOF, "Read: %v", err)
	}
	err := binary.Write(io.Discard, binary.BigEndian, (*Header)(nil))
	check(err != nil, "Write of a nil pointer succeeded")
	err = binary.Read(bytes.NewReader(short), binary.BigEndian, h)
	check(err != nil && err.Error() == "binary.Read: invalid type main.Header", "Read of a value: %v", err)
}

func check(ok bool, format string, args ...any) {
	if !ok {
		panic(fmt.Sprintf(format, args...))
	}
}
