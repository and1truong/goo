// run

// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Test @derive(HTTPRequest).

package main

import (
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
)

type ID uint64

type Name string

type Nick = Name

type Level int8

type Color int

func (c *Color) UnmarshalText(b []byte) error {
	switch string(b) {
	case "red":
		*c = 1
	case "blue":
		*c = 2
	default:
		return fmt.Errorf("unknown color %q", b)
	}
	return nil
}

type Shade = Color

@derive(HTTPRequest)
type All struct {
	ID    ID      `path:"id"`
	S     string  `query:"s"`
	N     Nick    `query:"n"`
	B     bool    `query:"b"`
	I     int     `query:"i"`
	I8    Level   `query:"i8"`
	I64   int64   `query:"i64"`
	U8    uint8   `query:"u8"`
	U32   uint32  `query:"u32"`
	F32   float32 `query:"f32"`
	F64   float64 `query:"100%"`
	C     Color   `query:"c"`
	Sh    Shade   `query:"sh"`
	PS    *string `query:"ps"`
	PI    *ID     `query:"pi"`
	PC    *Color  `query:"pc"`
	LS    []Name  `query:"ls"`
	LI    []int   `query:"li"`
	LC    []Color `query:"lc"`
	Token string  `header:"x-token"`
	Multi []int   `header:"X-Multi"`

	Body    struct{ A int } `bind:"-"`
	private int
}

@derive(HTTPRequest)
type Required struct {
	Q string   `query:"q,required"`
	H []string `header:"H,required"`
}

@derive(HTTPRequest)
type Empty struct{}

func request(target string, header ...string) *http.Request {
	r := httptest.NewRequest("GET", target, nil)
	for i := 0; i < len(header); i += 2 {
		r.Header.Add(header[i], header[i+1])
	}
	return r
}

func main() {
	r := request("/?s=a%20b&n=nick&b=true&i=-3&i8=-128&i64=9223372036854775807&u8=255&u32=7&f32=1.5&100%25=-2e3"+
		"&c=red&sh=blue&ps=&pi=8&pc=blue&ls=x&ls=y&li=1&li=2&lc=red&lc=blue&s=second",
		"X-Token", "secret", "x-multi", "4", "X-Multi", "5")
	r.SetPathValue("id", "42")
	var got All
	got.private = 1
	got.Body.A = 2
	check(got.Bind(r) == nil, "Bind: %v", got.Bind(r))

	empty, pi, pc := "", ID(8), Color(2)
	want := All{ID: 42, S: "a b", N: "nick", B: true, I: -3, I8: -128, I64: math.MaxInt64, U8: 255, U32: 7,
		F32: 1.5, F64: -2000, C: 1, Sh: 2, PS: &empty, PI: &pi, PC: &pc, LS: []Name{"x", "y"}, LI: []int{1, 2},
		LC: []Color{1, 2}, Token: "secret", Multi: []int{4, 5}, private: 1}
	want.Body.A = 2
	check(reflect.DeepEqual(got, want), "Bind:\n got %+v\nwant %+v", got, want)

	// Absent values leave fields unchanged, so they can hold defaults.
	def := All{I: 20, LI: []int{9}, Token: "none"}
	r = request("/")
	r.SetPathValue("id", "1")
	err := def.Bind(r)
	check(err == nil && reflect.DeepEqual(def, All{ID: 1, I: 20, LI: []int{9}, Token: "none"}), "defaults: %+v %v", def, err)

	// Errors.
	for _, c := range []struct{ id, query, want string }{
		{"", "", `bind path "id": missing value`},
		{"x", "", `bind path "id": strconv.ParseUint: parsing "x": invalid syntax`},
		{"1", "b=maybe", `bind query "b": strconv.ParseBool: parsing "maybe": invalid syntax`},
		{"1", "i=", `bind query "i": strconv.ParseInt: parsing "": invalid syntax`},
		{"1", "i8=128", `bind query "i8": strconv.ParseInt: parsing "128": value out of range`},
		{"1", "u8=256", `bind query "u8": strconv.ParseUint: parsing "256": value out of range`},
		{"1", "u32=-1", `bind query "u32": strconv.ParseUint: parsing "-1": invalid syntax`},
		{"1", "f32=1e99", `bind query "f32": strconv.ParseFloat: parsing "1e99": value out of range`},
		{"1", "100%25=x", `bind query "100%": strconv.ParseFloat: parsing "x": invalid syntax`},
		{"1", "c=green", `bind query "c": unknown color "green"`},
		{"1", "li=1&li=z", `bind query "li": strconv.ParseInt: parsing "z": invalid syntax`},
	} {
		r := request("/?" + c.query)
		r.SetPathValue("id", c.id)
		var v All
		err := v.Bind(r)
		check(err != nil && err.Error() == c.want, "%s: error %v, want %s", c.query, err, c.want)
		if c.id == "x" {
			check(errors.Is(err, strconv.ErrSyntax), "error does not wrap strconv.ErrSyntax")
		}
	}

	var req Required
	err = req.Bind(request("/", "H", "v"))
	check(err != nil && err.Error() == `bind query "q": missing value`, "required query: %v", err)
	err = req.Bind(request("/?q="))
	check(err != nil && err.Error() == `bind header "H": missing value`, "required header: %v", err)
	err = req.Bind(request("/?q=", "h", "v"))
	check(err == nil && req.Q == "" && len(req.H) == 1, "required: %+v %v", req, err)

	check(new(Empty).Bind(request("/")) == nil, "empty struct")

	// With the path values of a ServeMux pattern.
	mux := http.NewServeMux()
	mux.HandleFunc("GET /users/{id}", func(w http.ResponseWriter, r *http.Request) {
		var v All
		if err := v.Bind(r); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		fmt.Fprintf(w, "%d %s", v.ID, v.S)
	})
	for _, c := range []struct {
		url  string
		code int
		body string
	}{
		{"/users/7?s=hi", 200, "7 hi"},
		{"/users/bob", 400, `bind path "id"`},
	} {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, request(c.url))
		check(w.Code == c.code && strings.Contains(w.Body.String(), c.body), "%s: %d %s", c.url, w.Code, w.Body)
	}
}

func check(ok bool, format string, args ...any) {
	if !ok {
		panic(fmt.Sprintf(format, args...))
	}
}
