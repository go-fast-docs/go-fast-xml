// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

//go:build !unix

package gofastxml

import "testing"

// userCPU reports nothing where getrusage is not available.
func userCPU(b *testing.B) func() { return func() {} }
