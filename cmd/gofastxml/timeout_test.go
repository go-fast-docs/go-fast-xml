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

// -timeout: a file that takes longer fails with a line that names it and
// the limit, and writes nothing; the next is read; 0 is no limit.
func TestTimeout(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.xml"), filepath.Join(dir, "b.xml")
	for _, path := range []string{a, b} {
		if err := os.WriteFile(path, []byte("<a><b>Some text</b></a>"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	command := func(args ...string) (string, string, int) {
		var out, errs bytes.Buffer
		code := run(context.Background(), args, &out, &errs)
		return out.String(), errs.String(), code
	}
	for _, format := range []string{"json", "markdown", "html", "text"} {
		out, errs, code := command("-quiet", "-timeout", "1ns", "-format", format, a, b)
		want := ""
		for _, path := range []string{a, b} {
			want += path + ": not read within 1ns, the longest one file may take (-timeout)\n"
		}
		if out != "" || errs != want || code != 1 {
			t.Errorf("%s: status %d\nstandard output %q\nstandard error %q\nwant %q", format, code, out, errs, want)
		}
		whole, errs, code := command("-quiet", "-format", format, a, b)
		if whole == "" || errs != "" || code != 0 {
			t.Fatalf("%s with the default: status %d, %d bytes, %q", format, code, len(whole), errs)
		}
		if out, errs, code := command("-quiet", "-timeout", "0", "-format", format, a, b); out != whole || errs != "" || code != 0 {
			t.Errorf("%s with no limit: status %d, %q, not the output with the default", format, code, errs)
		}
	}
	if out, errs, code := command("-timeout", "-1s", a); code != 2 || out != "" || !strings.Contains(errs, "-timeout") {
		t.Errorf("a limit below 0: status %d, %q", code, errs)
	}
}
