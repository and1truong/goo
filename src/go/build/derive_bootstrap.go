// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build compiler_bootstrap

package build

// addDerivedImports does nothing while bootstrapping: this package is then
// built with the go/ast of an older toolchain, which does not know @derive.
// The Go tree itself does not use @derive.
func addDerivedImports(r *importReader, info *fileInfo) {}
