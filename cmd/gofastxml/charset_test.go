// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCharsetFlag(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.xml")
	// "\xc4\xe0" is "Да" in windows-1251; the file says ISO-8859-1.
	os.WriteFile(a, []byte("<?xml version=\"1.0\" encoding=\"ISO-8859-1\"?><doc><p>\xc4\xe0</p></doc>"), 0o644)
	var out, errs bytes.Buffer
	if code := run(context.Background(), []string{"-charset", "windows-1251", "-format", "text", a}, &out, &errs); code != 0 {
		t.Fatalf("exit %d: %s", code, errs.String())
	}
	if got := strings.TrimSpace(out.String()); got != "Да" {
		t.Errorf("text %q", got)
	}
	out.Reset()
	errs.Reset()
	// An unknown label is ignored with a warning, as gofasthtml ignores
	// its own: the file is read as its declaration says.
	if code := run(context.Background(), []string{"-charset", "no-such-encoding", "-format", "text", a}, &out, &errs); code != 0 || strings.TrimSpace(out.String()) != "\u00c4\u00e0" {
		t.Errorf("exit %d, out %q, errors %q", code, out.String(), errs.String())
	}
	out.Reset()
	if code := run(context.Background(), []string{"-charset", "no-such-encoding", a}, &out, &errs); code != 0 || !strings.Contains(out.String(), "xml.charset_unsupported") {
		t.Errorf("JSON: exit %d, out %q", code, out.String())
	}
}

// The help of -charset says what the command does with a label it does
// not decode: it is ignored, with xml.charset_unsupported, not an error.
func TestCharsetFlagHelp(t *testing.T) {
	var out, errs bytes.Buffer
	if code := run(context.Background(), []string{"-h"}, &out, &errs); code != 0 {
		t.Fatalf("exit %d", code)
	}
	help := errs.String()
	i := strings.Index(help, "-charset")
	if i < 0 {
		t.Fatalf("no -charset in %q", help)
	}
	line := help[i:]
	if j := strings.Index(line, "\n  -"); j >= 0 {
		line = line[:j]
	}
	if strings.Contains(line, "is an error") || !strings.Contains(line, "xml.charset_unsupported") {
		t.Errorf("-charset help %q", line)
	}
}
