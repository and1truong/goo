// run

// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Test @derive(String) on integer types.

package main

import "fmt"

// Color has iota constants, a duplicate value and a blank.
@derive(String)
type Color int

const (
	Red Color = iota
	Green
	_
	Blue
	Crimson Color = 0 // same value as Red: Red wins
)

@derive(String)
type Level int8

const Low = Level(-128)

@derive(String)
type Big uint64

const Zero Big = 0

// Untyped is not a Color.
const Untyped = 7

func main() {
	for _, c := range []struct {
		got, want string
	}{
		{Red.String(), "Red"},
		{Green.String(), "Green"},
		{Color(2).String(), "Color(2)"},
		{Blue.String(), "Blue"},
		{Crimson.String(), "Red"},
		{Color(7).String(), "Color(7)"},
		{Color(-42).String(), "Color(-42)"},
		{Low.String(), "Low"},
		{Level(0).String(), "Level(0)"},
		{Level(127).String(), "Level(127)"},
		{Zero.String(), "Zero"},
		{Big(1<<64 - 1).String(), "Big(18446744073709551615)"},
		{fmt.Sprint(Green), "Green"},
	} {
		if c.got != c.want {
			panic(fmt.Sprintf("got %q, want %q", c.got, c.want))
		}
	}
}
