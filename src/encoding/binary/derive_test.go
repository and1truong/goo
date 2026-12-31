// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package binary

import (
	"bytes"
	"testing"
)

// counted has hand-written methods like those of @derive(Binary), which count
// their calls.
type counted struct{ A uint16 }

var encodes, decodes int

func (counted) DeriveBinaryFor() *counted { return nil }

func (c counted) DeriveBinaryEncode(b []byte, big bool) {
	encodes++
	if big {
		BigEndian.PutUint16(b, c.A)
	} else {
		LittleEndian.PutUint16(b, c.A)
	}
}
func (c *counted) DeriveBinaryDecode(b []byte, big bool) {
	decodes++
	if big {
		c.A = BigEndian.Uint16(b)
	} else {
		c.A = LittleEndian.Uint16(b)
	}
}

type otherOrder struct{ ByteOrder }

func TestDerivedDispatch(t *testing.T) {
	type embedsValue struct {
		counted
		B uint8
	}
	type embedsPointer struct{ *counted }

	check := func(name string, wantEncodes, wantDecodes int, f func() error) {
		t.Helper()
		encodes, decodes = 0, 0
		err := f()
		if encodes != wantEncodes || decodes != wantDecodes {
			t.Errorf("%s: %d encodes and %d decodes, want %d and %d (error %v)",
				name, encodes, decodes, wantEncodes, wantDecodes, err)
		}
	}
	buf := []byte{1, 2, 3}
	for _, order := range []ByteOrder{BigEndian, LittleEndian, NativeEndian} {
		var c counted
		check("Decode", 0, 1, func() error { _, err := Decode(buf, order, &c); return err })
		check("Read", 0, 1, func() error { return Read(bytes.NewReader(buf), order, &c) })
		for _, data := range []any{c, &c} {
			check("Encode", 1, 0, func() error { _, err := Encode(buf, order, data); return err })
			check("Append", 1, 0, func() error { _, err := Append(nil, order, data); return err })
			check("Write", 1, 0, func() error { return Write(new(bytes.Buffer), order, data) })
		}
		if got := order.Uint16(buf); got != c.A {
			t.Errorf("%v: decoded %#x, want %#x", order, c.A, got)
		}
	}
	if n := Size(&counted{}); n != 2 {
		t.Errorf("Size = %d, want 2", n)
	}

	// Cases that reflection has to handle.
	check("unknown byte order", 0, 0, func() error {
		if _, err := Append(nil, otherOrder{BigEndian}, counted{}); err != nil {
			return err
		}
		_, err := Decode(buf, otherOrder{BigEndian}, new(counted))
		return err
	})
	var nilCounted *counted
	for _, data := range []any{nilCounted, (*embedsValue)(nil)} {
		check("nil pointer", 0, 0, func() error {
			if _, err := Encode(buf, BigEndian, data); err == nil {
				t.Errorf("Encode(%T(nil)) succeeded", data)
			}
			if _, err := Decode(buf, BigEndian, data); err == nil {
				t.Errorf("Decode(%T(nil)) succeeded", data)
			}
			return nil
		})
	}
	check("Read of a value", 0, 0, func() error {
		if err := Read(bytes.NewReader(buf), BigEndian, counted{}); err == nil {
			t.Error("Read into a value succeeded")
		}
		return nil
	})
	check("embedded value", 0, 0, func() error {
		if n := Size(embedsValue{}); n != 3 {
			t.Errorf("Size(embedsValue{}) = %d, want 3", n)
		}
		_, err := Append(nil, BigEndian, &embedsValue{})
		return err
	})
	check("embedded pointer", 0, 0, func() error {
		if _, err := Append(nil, BigEndian, embedsPointer{}); err == nil {
			t.Error("Append(embedsPointer{}) succeeded")
		}
		return nil
	})
}
