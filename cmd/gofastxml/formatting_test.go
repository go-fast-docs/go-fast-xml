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

// -spans and -emphasis, as every go-fast command has them, for what a
// profile reads and for the HTML of a feed; and a picture in Markdown,
// which is a link where its address is one of the web.
func TestFormatting(t *testing.T) {
	dir := t.TempDir()
	article := filepath.Join(dir, "a.xml")
	feed := filepath.Join(dir, "b.xml")
	for path, text := range map[string]string{
		article: `<book xmlns="http://docbook.org/ns/docbook" xmlns:xlink="http://www.w3.org/1999/xlink" version="5.0"><title>T</title><chapter><title>C</title>` +
			`<para>Un <emphasis role="bold">mot</emphasis> <link xlink:href="https://example.org">lié</link></para>` +
			`<mediaobject><imageobject><imagedata fileref="img/a.png"/></imageobject></mediaobject>` +
			`<mediaobject><imageobject><imagedata fileref="https://example.org/b.png"/></imageobject></mediaobject></chapter></book>`,
		feed: `<rss version="2.0"><channel><title>T</title><item><title>I</title><description>&lt;p&gt;Un &lt;b&gt;mot&lt;/b&gt; &lt;a href="https://example.org"&gt;lié&lt;/a&gt;&lt;/p&gt;</description></item></channel></rss>`,
	} {
		if err := os.WriteFile(path, []byte(text), 0o666); err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range []string{article, feed} {
		for _, c := range []struct{ arg, want string }{
			{"-quiet", "Un **mot** [lié](<https://example.org>)\n"},
			{"-emphasis=false", "Un mot [lié](<https://example.org>)\n"},
			{"-spans=false", "Un mot lié\n"},
		} {
			var out, errs bytes.Buffer
			code := run(context.Background(), []string{"-format", "markdown", c.arg, path}, &out, &errs)
			if code != 0 || !strings.Contains(out.String(), c.want) {
				t.Errorf("%s %s: status %d, %q, %s", filepath.Base(path), c.arg, code, out.String(), errs.String())
			}
			if path == article && (!strings.Contains(out.String(), "<!-- image -->") || !strings.Contains(out.String(), "![](https://example.org/b.png)") || strings.Contains(out.String(), "(img/a.png)")) {
				t.Errorf("%s: pictures: %q", c.arg, out.String())
			}
		}
		var out, errs bytes.Buffer
		if code := run(context.Background(), []string{path}, &out, &errs); code != 0 || strings.Contains(out.String(), `"spans"`) {
			t.Errorf("%s: JSON has spans without -spans (status %d, %s)", filepath.Base(path), code, errs.String())
		}
	}
}
