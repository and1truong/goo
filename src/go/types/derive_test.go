// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package types_test

import (
	"strings"
	"testing"
)

func TestDeriveString(t *testing.T) {
	const src = `package p

@derive(String)
type Color int

var s string = Color(0).String()

var _ interface{ String() string } = Color(0)
`
	if _, err := typecheck(src, nil, nil); err != nil {
		t.Fatal(err)
	}

	const redeclared = `package p

@derive(String)
type Color int

func (Color) String() string { return "" }
`
	_, err := typecheck(redeclared, nil, nil)
	if err == nil || !strings.Contains(err.Error(), "already declared") {
		t.Fatalf("got error %v, want redeclaration of String", err)
	}
}

func TestDeriveHTTPRequest(t *testing.T) {
	const src = `package p

import "net/http"

@derive(HTTPRequest)
type T struct{}

var _ interface{ Bind(*http.Request) error } = new(T)
`
	if _, err := typecheck(src, nil, nil); err != nil {
		t.Fatal(err)
	}
}
