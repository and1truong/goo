// errorcheck

// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Test errors reported by @derive.

package p

@derive(Strin) // ERROR "unknown deriver Strin"
type A int

@derive(String) // ERROR "@derive\(String\) requires a defined integer type"
type B struct{}

@derive(String) // ERROR "@derive\(String\) requires a defined integer type"
type C = int

@derive(String, String) // ERROR "duplicate @derive\(String\)"
type D int

@derive(JSON) // ERROR "requires a non-generic struct type"
type E int

@derive(JSON) // ERROR "requires a non-generic struct type"
type F[T any] struct{ V T }

@derive(JSON) // ERROR "unknown or unsupported json tag option \x22omitemtpy\x22"
type G struct {
	Name string `json:"name,omitemtpy"`
}

@derive(JSON) // ERROR "malformed json tag"
type H struct {
	Name string `json:name`
}

@derive(JSON) // ERROR "fields A and B have the same JSON name"
type I struct {
	A int `json:"x"`
	B int `json:"x"`
}

@derive(JSON) // ERROR "channels and functions cannot be encoded"
type J struct{ C chan int }

@derive(JSON) // ERROR "embedded fields are not supported"
type K struct{ G }

@derive(JSON) // ERROR "unexported field a cannot have a json tag"
type L struct {
	a int `json:"a"`
}

@derive(JSON) // ERROR "struct has no exported fields"
type M struct{ a int }

@derive(JSON) // ERROR "omitempty is only supported for"
type N struct {
	V G `json:",omitempty"`
}

@derive(JSON) // ERROR "omitzero is only supported for"
type O struct {
	V G `json:",omitzero"`
}

@derive(JSON) // ERROR "P already has a MarshalJSON method"
type P struct{ V int }

func (P) MarshalJSON() ([]byte, error) { return nil, nil }

@derive(HTTPRequest) // ERROR "requires a non-generic struct type"
type Q int

@derive(HTTPRequest) // ERROR "field V has no path, query or header tag"
type R struct {
	V string `qeury:"v"`
}

@derive(HTTPRequest) // ERROR "field V has both a path and a query tag"
type S struct {
	V string `path:"v" query:"v"`
}

@derive(HTTPRequest) // ERROR "unknown query tag option \x22requird\x22"
type T struct {
	V string `query:"v,requird"`
}

@derive(HTTPRequest) // ERROR "fields A and B are both bound to header \x22x-a\x22"
type U struct {
	A string `header:"X-A"`
	B string `header:"x-a"`
}

@derive(HTTPRequest) // ERROR "field V: unsupported type"
type V struct {
	V map[string]string `query:"v"`
}

@derive(HTTPRequest) // ERROR "field V: unsupported type"
type W struct {
	V G `query:"v"`
}

@derive(HTTPRequest) // ERROR "cannot be bound to a slice or pointer"
type X struct {
	V []string `path:"v"`
}

@derive(HTTPRequest) // ERROR "embedded fields are not supported"
type Y struct{ G }

@derive(HTTPRequest) // ERROR "field V has an empty query name"
type Z struct {
	V string `query:""`
}

@derive(Binary) // ERROR "requires a non-generic struct type"
type BA [4]byte

@derive(Binary) // ERROR "field N: int has no fixed size"
type BB struct{ N int }

@derive(Binary) // ERROR "field S.T: string has no fixed size"
type BC struct{ S struct{ T string } }

@derive(Binary) // ERROR "field V: unsupported type"
type BD struct{ V []byte }

@derive(Binary) // ERROR "field V: unsupported type"
type BE struct{ V *uint8 }

@derive(Binary) // ERROR "unexported field v cannot be set by binary.Read"
type BF struct{ v uint8 }

@derive(Binary) // ERROR "field V: types of other packages are not supported"
type BG struct{ V time.Duration }

@derive(Binary) // ERROR "field Next: recursive type BH"
type BH struct{ Next [1]BH }

@derive(Binary) // ERROR "field V: generic types are not supported"
type BI struct{ V BJ[int] }

type BJ[T any] struct{ X uint8 }
