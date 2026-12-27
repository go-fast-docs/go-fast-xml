// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"context"
	"encoding/xml"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestHTML: -format html writes a page for one file, and one page of all for
// several, in which a file that cannot be read has no part.
func TestHTML(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.xml"), filepath.Join(dir, "b.xml")
	for _, path := range []string{a, b} {
		if err := os.WriteFile(path, []byte("<a><b>Some &lt;text&gt;</b></a>"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	html := func(want int, args ...string) string {
		t.Helper()
		var out, errs bytes.Buffer
		if status := run(context.Background(), append([]string{"-quiet", "-format", "html"}, args...), &out, &errs); status != want {
			t.Fatalf("%v: status %d, %s", args, status, errs.String())
		}
		page := out.String()
		// Void elements have no end; what else is open is closed.
		d, open := xml.NewDecoder(strings.NewReader(page)), 0
		d.Strict, d.AutoClose, d.Entity = false, xml.HTMLAutoClose, xml.HTMLEntity
		for {
			tok, err := d.Token()
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatalf("%v: %v", args, err)
			}
			switch tok.(type) {
			case xml.StartElement:
				open++
			case xml.EndElement:
				open--
			}
		}
		if open != 0 || strings.Count(page, "<article") != strings.Count(page, "</article>") {
			t.Errorf("%v: %d elements are open", args, open)
		}
		return page
	}
	pages := func(page string, whole, articles int) {
		t.Helper()
		if strings.Count(page, "<!DOCTYPE html>") != whole || strings.Count(page, "</html>") != whole || articles >= 0 && strings.Count(page, "<article") != articles {
			t.Errorf("%d pages with %d articles, want %d with %d: %.300q", strings.Count(page, "<!DOCTYPE html>"), strings.Count(page, "<article"), whole, articles, page)
		}
	}
	one := html(0, a)
	pages(one, 1, -1)
	if strings.Contains(one, "Some <text>") {
		t.Errorf("not escaped: %q", one)
	}
	both := html(0, "-children=false", a, b)
	pages(both, 1, 2)
	if i, j := strings.Index(both, filepath.Base(a)), strings.Index(both, filepath.Base(b)); i < 0 || j < i {
		t.Errorf("the names of the files are at %d and %d", i, j)
	}
	pages(html(0, "-children=separate", a, b), 1, -1)
	pages(html(0, "-fragment", "-children=false", a, b), 0, 2)
	bad := filepath.Join(dir, "bad")
	if err := os.WriteFile(bad, []byte("\x00\x01 no document"), 0o644); err != nil {
		t.Fatal(err)
	}
	pages(html(1, "-children=false", a, bad, b), 1, 2)
	if got := html(1, "-children=false", bad, a, b); got != both {
		t.Errorf("after a file that cannot be read: %.300q, want %.300q", got, both)
	}
}
