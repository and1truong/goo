// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build cmd_go_bootstrap

package modindex

// addDerivedImports does nothing while bootstrapping: go_bootstrap is built
// with the go/ast of an older toolchain, which does not know @derive, and it
// only builds the Go tree, which does not use @derive.
func addDerivedImports(r *importReader, info *fileInfo) {}
