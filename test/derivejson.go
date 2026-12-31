// run

// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Test that @derive(JSON) behaves like the reflection-based encoding.
// Each derived type T is compared with a type "plain" that has the same
// fields and tags but no methods.

package main

import (
	"bytes"
	jsonv1 "encoding/json"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"math"
	"reflect"
	"runtime"
	"strings"
	"testing/iotest"
)

type Color int

// The methods of Color record whether derived code called encoding/json,
// to check that the derived codec is really the one in use.
var derived struct{ marshal, unmarshal bool }

func calledFrom(method string) bool {
	pc := make([]uintptr, 64)
	frames := runtime.CallersFrames(pc[:runtime.Callers(1, pc)])
	for {
		f, more := frames.Next()
		if strings.HasSuffix(f.Function, method) {
			return true
		}
		if !more {
			return false
		}
	}
}

func (c Color) MarshalText() ([]byte, error) {
	derived.marshal = calledFrom(".(*All).DeriveMarshalJSONTo")
	return fmt.Appendf(nil, "color%d", int(c)), nil
}

func (c *Color) UnmarshalText(b []byte) error {
	derived.unmarshal = calledFrom(".(*All).DeriveUnmarshalJSONFrom")
	_, err := fmt.Sscanf(string(b), "color%d", (*int)(c))
	return err
}

@derive(JSON)
type Inner struct {
	A int    `json:"a"`
	B string `json:"b,omitempty"`
}

@derive(JSON)
type All struct {
	Name    string            `json:"name"`
	Plain   string
	OK      bool              `json:"ok"`
	Int     int               `json:"int"`
	Int8    int8              `json:"int8"`
	Uint64  uint64            `json:"u64"`
	Byte    byte              `json:"byte"`
	F32     float32           `json:"f32"`
	F64     float64           `json:"f64,omitzero"`
	Color   Color             `json:"color"`
	Inner   Inner             `json:"inner"`
	List    []Inner           `json:"list"`
	Bytes   []byte            `json:"bytes,omitempty"`
	Tags    []string          `json:"tags,omitempty"`
	Nil     []int             `json:"nil,omitzero"`
	Map     map[string]int    `json:"map,omitempty"`
	Ptr     *Inner            `json:"ptr"`
	PStr    *string           `json:"pstr,omitempty"`
	PInt    *int              `json:"pint,omitempty"`
	Any     any               `json:"any"`
	ZS      string            `json:"zs,omitzero"`
	ZB      bool              `json:"zb,omitzero"`
	ZI      int               `json:"zi,omitzero"`
	EI      int               `json:"ei,omitempty"` // numbers are never empty
	Weird   string            `json:"<é&>"`
	Skip    string            `json:"-"`
	private int
}

type plain struct {
	Name    string            `json:"name"`
	Plain   string
	OK      bool              `json:"ok"`
	Int     int               `json:"int"`
	Int8    int8              `json:"int8"`
	Uint64  uint64            `json:"u64"`
	Byte    byte              `json:"byte"`
	F32     float32           `json:"f32"`
	F64     float64           `json:"f64,omitzero"`
	Color   Color             `json:"color"`
	Inner   Inner             `json:"inner"`
	List    []Inner           `json:"list"`
	Bytes   []byte            `json:"bytes,omitempty"`
	Tags    []string          `json:"tags,omitempty"`
	Nil     []int             `json:"nil,omitzero"`
	Map     map[string]int    `json:"map,omitempty"`
	Ptr     *Inner            `json:"ptr"`
	PStr    *string           `json:"pstr,omitempty"`
	PInt    *int              `json:"pint,omitempty"`
	Any     any               `json:"any"`
	ZS      string            `json:"zs,omitzero"`
	ZB      bool              `json:"zb,omitzero"`
	ZI      int               `json:"zi,omitzero"`
	EI      int               `json:"ei,omitempty"`
	Weird   string            `json:"<é&>"`
	Skip    string            `json:"-"`
	private int
}

// Outer embeds a derived type. Its other field must not disappear.
type Outer struct {
	Inner
	C int
}

@derive(JSON)
type Empty struct{}

var options = map[string]json.Options{
	"default":   json.JoinOptions(),
	"indent":    jsontext.Multiline(true),
	"stringify": json.StringifyNumbers(true),
	"omitzero":  json.OmitZeroStructFields(true),
	"nilnull":   json.FormatNilSliceAsNull(true),
	"v1":        jsonv1.DefaultOptionsV1(),
	// Options of jsontext alone do not turn derived code off.
	"html":    jsontext.EscapeForHTML(true),
	"js":      jsontext.EscapeForJS(true),
	"dup":     jsontext.AllowDuplicateNames(true),
	"badutf8": jsontext.AllowInvalidUTF8(true),
	"spaces":  json.JoinOptions(jsontext.SpaceAfterColon(true), jsontext.SpaceAfterComma(true)),
}

func main() {
	// Derived code runs with default options, and only then.
	for name, opts := range options {
		use := true
		switch name {
		case "stringify", "omitzero", "nilnull", "v1":
			use = false
		}
		// Color is not zero, so that no option omits it.
		derived.marshal, derived.unmarshal = false, false
		b, err := json.Marshal(All{Color: 1}, opts)
		check(err == nil && derived.marshal == use, "%s: derived marshal = %v, err %v", name, derived.marshal, err)
		var v All
		err = json.Unmarshal(b, &v, opts)
		check(err == nil && derived.unmarshal == use, "%s: derived unmarshal = %v, err %v", name, derived.unmarshal, err)
	}

	empty, zero, s := "", 0, "s"
	values := []All{
		{},
		{Name: "n\"<>\u2028é", Plain: "p", OK: true, Int: -5, Int8: -128,
			Uint64: math.MaxUint64, Byte: 255, F32: 0.1, F64: 1e300, Color: 3,
			Inner: Inner{1, "x"}, List: []Inner{{}, {2, "y"}}, Bytes: []byte("hi"),
			Tags: []string{"t"}, Nil: []int{}, Map: map[string]int{"k": 1},
			Ptr: &Inner{A: 7}, PStr: &s, PInt: &zero, Any: []any{1.5, "z"},
			ZS: "z", ZB: true, ZI: 1, EI: 1, Weird: "w", Skip: "no", private: 1},
		{F64: math.Copysign(0, -1), Tags: []string{}, Map: map[string]int{}, Bytes: []byte{}, PStr: &empty},
		{Name: "\xff"}, // invalid UTF-8
		{F64: math.NaN()},
	}
	for name, opts := range options {
		for i, v := range values {
			compareMarshal(fmt.Sprintf("%s value %d", name, i), v, (plain)(v), opts)
		}
	}

	inputs := []string{
		`{}`, `null`, `[]`, `3`, `"s"`, ``, `{`, `{"name"`, `{"name":}`, `{1:2}`, `{"name":"a",}`,
		`{"name":"a","Plain":"b","ok":true,"int":1,"int8":2,"u64":3,"byte":4,"f32":1.5,"f64":2}`,
		`{"name":null,"ok":null,"int":null,"inner":null,"ptr":null,"list":null,"map":null}`,
		`{"name":1}`, `{"ok":"true"}`, `{"int":"1"}`, `{"int":1.5}`, `{"int8":128}`, `{"u64":-1}`,
		`{"n\u0061me":"escaped","unknown":{"deep":[1,2]},"NAME":"case"}`,
		`{"name":"a","name":"b"}`, `{"name":"a","n\u0061me":"b"}`, `{"zzz":1,"zzz":2}`,
		"{\"name\":\"\xff\"}", `{"color":"color9","inner":{"a":1},"list":[{"b":"q"}]}`,
		`{"tags":["a"],"map":{"a":1},"ptr":{"a":2},"any":{"x":1},"-":"v","Skip":"v","private":1}`,
		`{"<é&>":"w"} `, strings.Repeat(`{"ptr":`, 3) + `{}` + strings.Repeat(`}`, 3),
	}
	for name, opts := range options {
		for _, in := range inputs {
			compareUnmarshal(name+" "+in, in, opts)
		}
	}

	// Streams, where buffers are flushed and refilled.
	big := All{Name: strings.Repeat("<name>", 2000), Plain: strings.Repeat("p", 9000), Int: 1}
	for i := range 2000 {
		big.List = append(big.List, Inner{A: i, B: "b"})
	}
	for name, opts := range options {
		var got, want bytes.Buffer
		err1 := json.MarshalWrite(&got, big, opts, json.Deterministic(true))
		err2 := json.MarshalWrite(&want, (plain)(big), opts, json.Deterministic(true))
		check(err1 == nil && err2 == nil && got.String() == want.String(), "%s: stream marshal differs: %v %v", name, err1, err2)
		var v All
		var w plain
		err1 = json.UnmarshalRead(iotest.OneByteReader(bytes.NewReader(got.Bytes())), &v, opts)
		err2 = json.UnmarshalRead(bytes.NewReader(want.Bytes()), &w, opts)
		check(err1 == nil && err2 == nil && reflect.DeepEqual((plain)(v), w), "%s: stream unmarshal differs: %v %v", name, err1, err2)
	}

	// Embedding a derived type behaves like embedding any struct.
	b, err := json.Marshal(Outer{Inner{A: 1}, 2})
	check(err == nil && string(b) == `{"a":1,"C":2}`, "embed marshal: %s %v", b, err)
	var o Outer
	err = json.Unmarshal(b, &o)
	check(err == nil && o.A == 1 && o.C == 2, "embed unmarshal: %+v %v", o, err)

	b, err = json.Marshal(map[string]*Empty{"e": {}, "n": nil}, json.Deterministic(true))
	check(err == nil && string(b) == `{"e":{},"n":null}`, "empty: %s %v", b, err)
}

func compareMarshal(what string, derived, reflected any, opts json.Options) {
	got, gotErr := json.Marshal(derived, opts, json.Deterministic(true))
	want, wantErr := json.Marshal(reflected, opts, json.Deterministic(true))
	check((gotErr == nil) == (wantErr == nil), "marshal %s: error %v, want %v", what, gotErr, wantErr)
	check(wantErr != nil || string(got) == string(want), "marshal %s:\n got %s\nwant %s", what, got, want)
}

func compareUnmarshal(what, in string, opts json.Options) {
	// Start from non-zero values to check merging.
	got := All{Name: "old", Int: 9, Ptr: &Inner{B: "old"}, Map: map[string]int{"old": 1}}
	want := plain{Name: "old", Int: 9, Ptr: &Inner{B: "old"}, Map: map[string]int{"old": 1}}
	gotErr := json.Unmarshal([]byte(in), &got, opts)
	wantErr := json.Unmarshal([]byte(in), &want, opts)
	check((gotErr == nil) == (wantErr == nil), "unmarshal %s: error %v, want %v", what, gotErr, wantErr)
	// The partial result after an error is unspecified.
	check(wantErr != nil || reflect.DeepEqual((plain)(got), want), "unmarshal %s:\n got %+v\nwant %+v", what, got, want)
}

func check(ok bool, format string, args ...any) {
	if !ok {
		panic(fmt.Sprintf(format, args...))
	}
}
