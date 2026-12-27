// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastxml

import (
	"context"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/limittest"
)

// rowsFormat writes a table of many rows for one of the ways this library
// reads a table.
type rowsFormat struct {
	name string
	// profile is the profile's text, "" for a built-in one the root names.
	profile string
	// head is what comes before the rows, tail after them.
	head, tail string
	// row is one row of n cells of text.
	row func(n int, text string) string
	// first is a row with text, written before the others where they have
	// none, when a row with no text is no row of the table.
	first string
}

// rowsProfile reads tables in each way a profile can: rows and cells, a
// row's attributes, cells by column and by key, names and values, and a
// row whose other values are the rows of a second table.
const rowsProfile = `{"profile": "rows", "format": 1, "match": [{"root": "r"}], "rules": [
	{"match": "t", "as": "table"},
	{"match": "tr", "as": "row"},
	{"match": "td", "as": "cell"},
	{"match": "a", "as": "inline", "link": {"attr": "h"}},
	{"match": "at", "as": "table"},
	{"match": "ar", "as": "row", "cells": [{"attr": "a"}]},
	{"match": "ct", "as": "table", "header": ["h"]},
	{"match": "cr", "as": "row"},
	{"match": "cr/c", "as": "cell", "column": 1},
	{"match": "kt", "as": "table"},
	{"match": "kr", "as": "row"},
	{"match": "kr/k", "as": "cell", "column": 1, "column_key": {"attr": "n"}},
	{"match": "pt", "as": "table", "pairs": "local"},
	{"match": "rt", "as": "table"},
	{"match": "rr", "as": "row", "rest_table": {"names": "path", "id": 1, "header": ["id", "name", "value"]}},
	{"match": "rr/c", "as": "cell", "column": 1}]}`

func rowsFormats() []rowsFormat {
	tag := func(open, cell, end string) func(int, string) string {
		return func(n int, text string) string {
			return open + strings.Repeat(strings.Replace(cell, "$", text, 1), n) + end
		}
	}
	// A row of one value, which the element has or not.
	value := func(none, open, end string) func(int, string) string {
		return func(n int, text string) string {
			if n == 0 {
				return none
			}
			return open + text + end
		}
	}
	return []rowsFormat{
		{name: "rows", profile: rowsProfile, head: "<r><t>", tail: "</t></r>", row: tag("<tr>", "<td>$</td>", "</tr>")},
		{name: "cals", head: `<article xmlns="http://docbook.org/ns/docbook" version="5.0"><informaltable><tgroup cols="1"><tbody>`,
			tail: "</tbody></tgroup></informaltable></article>", row: tag("<row>", "<entry>$</entry>", "</row>")},
		{name: "a row's attributes", profile: rowsProfile, head: "<r><at>", tail: "</at></r>", row: value(`<ar/>`, `<ar a="`, `"/>`), first: `<ar a="x"/>`},
		{name: "cells by column", profile: rowsProfile, head: "<r><ct>", tail: "</ct></r>", row: tag("<cr>", "<c>$</c>", "</cr>")},
		{name: "cells by key", profile: rowsProfile, head: "<r><kt>", tail: "</kt></r>", row: tag("<kr>", `<k n="k">$</k>`, "</kr>")},
		{name: "names and values", profile: rowsProfile, head: "<r><pt>", tail: "</pt></r>", row: value("<n/>", "<n>", "</n>"), first: "<n>x</n>"},
		{name: "a row and its names and values", profile: rowsProfile, head: "<r><rt>", tail: "</rt></r>", row: value("<rr/>", "<rr><c>i</c><n>", "</n></rr>")},
	}
}

// file writes count rows of n cells of text.
func (f rowsFormat) file(count, n int, text string) []byte {
	row, first := f.row(n, text), f.first
	if text != "" {
		first = ""
	}
	b := make([]byte, 0, len(f.head)+len(first)+count*len(row)+len(f.tail))
	b = append(append(b, f.head...), first...)
	for range count {
		b = append(b, row...)
	}
	return append(b, f.tail...)
}

// tablesKept reads b under a text limit and a decode limit of the same,
// with the spans that give a link in a cell its detail, and returns the
// tables kept. The document is not checked here (Validate): what that
// holds is not the reader's.
func tablesKept(profile string, b []byte, limit int64) ([]*gofastcore.Table, error) {
	x := &Extractor{}
	if profile != "" {
		p, err := LoadProfile(strings.NewReader(profile))
		if err != nil {
			return nil, err
		}
		x.Profiles = []*Profile{p}
	}
	doc, err := x.Extract(context.Background(), gofastcore.OwnedBytes(b), int64(len(b)),
		&gofastcore.Options{Spans: true, Limits: gofastcore.Limits{MaxTextBytes: limit, MaxDecodedBytes: limit}})
	if err != nil {
		return nil, err
	}
	var tables []*gofastcore.Table
	for _, p := range doc.Parts {
		for _, b := range p.Blocks {
			if b.Table != nil {
				tables = append(tables, b.Table)
			}
		}
	}
	return tables, nil
}

// skipRows skips the tests of tables of millions of rows with -short, and
// under the race detector: it makes them ten times slower, and has
// nothing to find in them, each table being read on one goroutine. CI
// runs them in the step "Test, worst cases", which has neither.
func skipRows(t *testing.T) {
	t.Helper()
	if testing.Short() {
		t.Skip("reads tables of two million rows")
	}
	if limittest.Race {
		t.Skip("reads tables of two million rows on one goroutine: run without -race")
	}
}

// A table of many small rows takes its rows from the text budget, in each
// way this library reads a table: go-fast-core's limittest.CheckRows
// reads two million rows of one empty cell, of one cell of one byte and
// of no cell under a limit of 4 and of 16 MiB, and fails where the
// document keeps more rows than the limit holds at gofastcore.RowCost a
// row, or holds more memory than the limit allows. As every case about
// the text limit of this library, it sets the decode limit to the same
// value (TestAmplification).
//
// A row made from an empty attribute, or from an empty element read as a
// name and value, is no row of the table: those rows follow one with
// text, and are read and measured all the same. It is not run under the
// race detector (skipRows).
func TestTextLimitRows(tt *testing.T) {
	skipRows(tt)
	for _, f := range rowsFormats() {
		inputs := map[string][]byte{} // written before what reading holds is measured
		for _, r := range limittest.SmallRows {
			inputs[r.Name] = f.file(r.Count, r.Cells, r.Text)
		}
		limittest.CheckRows(tt, f.name, func(r limittest.Rows, limit int64) (int, error) {
			tables, err := tablesKept(f.profile, inputs[r.Name], limit)
			kept := 0
			for _, t := range tables {
				kept += len(t.Rows)
			}
			return kept, err
		})
	}
}

// A cell that is a link has a detail with Options.Spans, its address
// (Table.Cells), which takes gofastcore.DetailCost from the text budget
// beyond the cell and the address. It is not run under the race detector
// (skipRows).
func TestTextLimitDetails(tt *testing.T) {
	skipRows(tt)
	const cell = `<a h="h">1</a>`
	for _, f := range rowsFormats() {
		switch f.name {
		case "rows":
		case "cals":
			f.head = strings.Replace(f.head, " version", ` xmlns:l="http://www.w3.org/1999/xlink" version`, 1)
		default:
			continue
		}
		c := cell
		if f.name == "cals" {
			c = `<link l:href="h">1</link>`
		}
		inputs := map[string][]byte{}
		for _, r := range limittest.DetailRows {
			inputs[r.Name] = f.file(r.Count, r.Cells, c)
		}
		limittest.CheckDetails(tt, f.name, func(r limittest.Rows, limit int64) ([]*gofastcore.Table, error) {
			return tablesKept(f.profile, inputs[r.Name], limit)
		})
	}
}

// A table takes from the text budget what go-fast-core's rule says: a
// document whose blocks cost what they do (limittest.TableCost for a
// table, and its attributes) is whole under that limit and cut under one
// byte less. The cases: rows and cells with a
// link, cells that span and rows of one, two and three cells; a CALS
// table; rows of attributes; the profile's header row; cells by key,
// whose header row is the keys, with and without one of the profile's;
// names and values; and a row with a table of its other values.
func TestTableCostExact(t *testing.T) {
	const keyed = `"rules": [
		{"match": "kt", "as": "table", "header": ["h"]},
		{"match": "kr", "as": "row"},
		{"match": "kr/c", "as": "cell", "column": 1},
		{"match": "kr/k", "as": "cell", "column": 2, "column_key": {"attr": "n"}}]}`
	const keys = `<r><kt><kr><c>i</c><k n="aa">1</k></kr><kr><c>j</c><k n="bb">2</k><k n="aa">3</k></kr></kt></r>`
	for _, c := range []struct {
		name, profile, src string
		tables             int
	}{
		{"rows", head("c", `{"root": "r"}`) + `"rules": [
			{"match": "t", "as": "table"}, {"match": "tr", "as": "row"}, {"match": "td", "as": "cell", "colspan": "cs", "rowspan": "rs"},
			{"match": "a", "as": "inline", "link": {"attr": "h"}}]}`,
			`<r><t><tr><td rs="2">a</td><td><a h="http://e/">bb</a></td></tr><tr><td>c</td></tr><tr><td>d</td><td>e</td><td>f</td></tr><tr><td cs="2">g</td></tr><tr/></t></r>`, 1},
		{"cals", "", `<article xmlns="http://docbook.org/ns/docbook" version="5.0"><informaltable><tgroup cols="2"><thead><row><entry>a</entry></row></thead>` +
			`<tbody><row><entry>b</entry><entry morerows="1">cc</entry></row><row><entry>d</entry></row></tbody></tgroup></informaltable></article>`, 1},
		{"attributes", rowsProfile, `<r><at><ar a="x"/><ar a="yy"/></at></r>`, 1},
		{"the profile's header", rowsProfile, `<r><ct><cr><c>x</c></cr><cr/></ct></r>`, 1},
		{"keys", strings.Replace(head("c", `{"root": "r"}`)+keyed, `, "header": ["h"]`, "", 1), keys, 1},
		{"keys after the profile's header", head("c", `{"root": "r"}`) + keyed, keys, 1},
		{"names and values", rowsProfile, `<r><pt><n>x</n><m k="v">yy</m></pt></r>`, 1},
		{"a row and its names and values", rowsProfile, `<r><rt><rr><c>i</c><n>x</n><m>yy</m></rr><rr><c>jj</c><n>z</n></rr></rt></r>`, 2},
	} {
		read := func(limit int64) *gofastcore.Document {
			opts := &gofastcore.Options{Spans: true, Limits: gofastcore.Limits{MaxTextBytes: limit}}
			if c.profile != "" {
				return extractNoCite(t, c.profile, c.src, opts)
			}
			doc, err := ExtractBytes(t.Context(), []byte(c.src), opts)
			if err != nil {
				t.Fatal(err)
			}
			return doc
		}
		doc := read(0)
		want, tables := int64(0), 0
		for _, b := range blocks(doc) {
			for k, v := range b.Attrs {
				want += int64(len(k) + len(v))
			}
			if b.Table == nil {
				t.Fatalf("%s: not a table: %s", c.name, dump(doc))
			}
			tables++
			want += limittest.TableCost(b.Table)
		}
		if tables != c.tables {
			t.Fatalf("%s: %d tables: %s", c.name, tables, dump(doc))
		}
		cut := func(limit int64) bool { return cleanWarnings(read(limit), gofastcore.WarnLimitExceeded) != nil }
		// What is taken beyond the rule.
		more := int64(0)
		for more < 4096 && cut(want+more) {
			more++
		}
		if more != 0 || !cut(want-1) {
			t.Errorf("%s: its blocks cost %d; whole from %d on, cut a byte below: %v\n%s", c.name, want, want+more, cut(want-1), dump(doc))
		}
	}
}
