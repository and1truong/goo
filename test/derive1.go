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
