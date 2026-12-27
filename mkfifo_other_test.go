// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

//go:build !unix

package gofastxml

import "errors"

// mkfifo: this system has no named pipes in the file system.
func mkfifo(path string) error { return errors.ErrUnsupported }
