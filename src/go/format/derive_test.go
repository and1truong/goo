// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package format

import "testing"

func TestDerive(t *testing.T) {
	const want = `package p

// Color is a color.
@derive(String)
type Color int

@derive(A, B)
type T int
`
	for _, src := range []string{
		want,
		"package p\n\n// Color is a color.\n@derive( String, )   type   Color   int\n\n@derive(A,B)\ntype T int\n",
	} {
		got, err := Source([]byte(src))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != want {
			t.Errorf("Source(%q) =\n%s\nwant:\n%s", src, got, want)
		}
	}
}
