// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastxml

import (
	"context"
	"flag"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/go-fast-docs/go-fast-core"
)

func TestNitfCensus(t *testing.T) { jatsCensus(t, "xml-nitf") }

// nitfCase: pubmedPrep removes the name column and attribute rows of the
// name and value tables (the head), which are not character data.
var nitfCase = &jatsOracleCase{profile: "nitf", format: "xml-nitf", prep: pubmedPrep,
	// A footnote follows the paragraph it stands in (core's rule 9).
	follows: map[string]string{"fn": "footnote"}}

func TestNitfCorpus(t *testing.T) { nitfCase.run(t) }

func TestNitfOracles(t *testing.T) { newsOracles(t, nitfCase, 0) }

// latin1RE finds an XML declaration naming ISO-8859-1.
var latin1RE = regexp.MustCompile(`^(?:\xef\xbb\xbf)?<\?xml[^>]*encoding=["'](?i:iso-8859-1|latin1)["']`)

// latin1ToUTF8 decodes ISO-8859-1 bytes.
func latin1ToUTF8(b []byte) string {
	u := make([]rune, len(b))
	for i, c := range b {
		u[i] = rune(c)
	}
	return string(u)
}

// newsCite is the case's cite (oracle b); for a file declared ISO-8859-1,
// whose spans are not UTF-8, each block is looked for in its span decoded
// from ISO-8859-1.
func newsCite(c *jatsOracleCase, src []byte, doc *gofastcore.Document) string {
	if !latin1RE.Match(src) {
		return c.cite(src, doc)
	}
	for pi := range doc.Parts {
		for bi := range doc.Parts[pi].Blocks {
			b := &doc.Parts[pi].Blocks[bi]
			if !citable(b) {
				continue
			}
			l := b.Loc
			if l.Offset < 0 || l.Length <= 0 || l.Offset+l.Length > int64(len(src)) {
				return "block " + strconv.Itoa(bi) + " has no span in the source"
			}
			span := latin1ToUTF8(src[l.Offset : l.Offset+l.Length])
			text := noSpace(gofastcore.ExpandLigatures(b.Text))
			s, _ := c.sourceText([]byte(span), map[string]bool{})
			if !strings.Contains(noSpace(stripMarkup(span)), text) && !strings.Contains(s, text) {
				return "block " + strconv.Itoa(bi) + " text " + strconv.Quote(b.Text) + " not in its span " + strconv.Quote(span)
			}
		}
	}
	return ""
}

// newsOracles is jatsOracleCase.oracles with newsCite for oracle (b).
// wantReordered is the number of dev files met by its one exception.
func newsOracles(t *testing.T, c *jatsOracleCase, wantReordered int) {
	dir := jatsCorpusDir("dev", c.format)
	if dir == "" {
		t.Skip("no dev corpus")
	}
	var reordered []string
	used := map[string]bool{}
	fails := 0
	for _, path := range jatsCorpusFiles(dir) {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		doc, err := ExtractBytes(context.Background(), data, nil)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		// encoding/xml knows "utf8" (a label of the WHATWG Encoding
		// standard, which the extractor accepts) only as "UTF-8".
		src, notes, err := c.sourceNotes(utf8LabelRE.ReplaceAll(data, []byte(`${1}UTF-8`)), used)
		if err != nil {
			t.Fatalf("%s: encoding/xml: %v", path, err)
		}
		if c.prep != nil {
			c.prep(doc)
		}
		got, missing := withoutNotes(jatsDocText(doc), notes)
		if len(missing) > 0 && fails < 10 {
			fails++
			t.Errorf("%s: (a) notes not in the document: %q", filepath.Base(path), missing)
		}
		if got != src {
			got, src = jatsNumberRE.ReplaceAllString(got, ""), jatsNumberRE.ReplaceAllString(src, "")
		}
		if got != src && jatsEntityRE.MatchString(src) && jatsInOrder(got, jatsEntityRE.Split(src, -1)) {
			got = src
		}
		if got != src && sameRunes(got, src) {
			// The one tested exception: a value of a name and value table
			// that starts with inline markup (NewsML-G2 copyrightNotice
			// holding an a) is read as values of the inline elements, in
			// another order (the engine's known limit, profiles/pubmed.md).
			reordered = append(reordered, filepath.Base(path))
			got = src
		}
		if got != src && fails < 10 {
			fails++
			i := 0
			for i < len(got) && i < len(src) && got[i] == src[i] {
				i++
			}
			t.Errorf("%s: (a) text differs at byte %d:\n doc:  %q\n file: %q", filepath.Base(path), i, around(got, i), around(src, i))
		}
		if bad := newsCite(c, data, doc); bad != "" && fails < 10 {
			fails++
			t.Errorf("%s: (b) %s", filepath.Base(path), around(bad, 0))
		}
	}
	for k := range c.skip {
		if !used[k] {
			t.Errorf("exception %q is met nowhere in the dev set", k)
		}
	}
	if len(reordered) != wantReordered {
		t.Errorf("(a) same text in another order in %d files, want %d: %v", len(reordered), wantReordered, reordered)
	}
}

var utf8LabelRE = regexp.MustCompile(`^(<\?xml[^>]*encoding=["'])(?i:utf8)`)

// sameRunes reports whether a and b hold the same characters, in any
// order.
func sameRunes(a, b string) bool {
	ra, rb := []rune(a), []rune(b)
	if len(ra) != len(rb) {
		return false
	}
	n := map[rune]int{}
	for i := range ra {
		n[ra[i]]++
		n[rb[i]]--
	}
	for _, v := range n {
		if v != 0 {
			return false
		}
	}
	return true
}

var nitfUpdate = flag.Bool("nitf.update", false, "rewrite testdata/profiles/nitf/*.want")

// newsFixture reads a fixture with the built-in profiles and compares
// its dump (pubmedDump), its warnings and its title with the .want file
// beside it, written by hand from the fixture and checked line by line
// (-nitf.update writes it from the output, to be reviewed before it is
// committed).
func newsFixture(t *testing.T, c *jatsOracleCase, name string) *gofastcore.Document {
	t.Helper()
	doc, data := jatsExtractFixture(t, c.profile+"/"+name+".xml", c.profile)
	got := "title: " + doc.Metadata.Title + "\n" + pubmedDump(doc, data)
	for _, w := range doc.AllWarnings() {
		got += "warning " + w.Code + ": " + w.Message + "\n"
	}
	wantPath := filepath.Join("testdata", "profiles", c.profile, name+".want")
	if *nitfUpdate {
		if err := os.WriteFile(wantPath, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(wantPath)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	if bad := newsCite(c, data, doc); bad != "" {
		t.Errorf("cite: %s", bad)
	}
	return doc
}

// The story's date.issue@norm (20121001T120000Z, ISO 8601 basic) is a row
// of the head table as written and is also Metadata.Created.
func TestNitfFixtureStory(t *testing.T) {
	doc := newsFixture(t, nitfCase, "story")
	if got := doc.Metadata.Created.Format(time.RFC3339); got != "2012-10-01T12:00:00Z" {
		t.Errorf("Created: %s", got)
	}
}

func TestNitfFixtureNamespace(t *testing.T) { newsFixture(t, nitfCase, "namespace") }

// The profile is chosen by the root nitf in no namespace or in the NITF
// namespace NewsML-G2 embeds; in another namespace the file stays
// generic, as does a fragment of NITF without its root.
func TestNitfSelection(t *testing.T) {
	for _, c := range []struct{ src, want string }{
		{`<nitf><body><body.content><p>x</p></body.content></body></nitf>`, "nitf"},
		{`<nitf xmlns="http://iptc.org/std/NITF/2006-10-18/"><body/></nitf>`, "nitf"},
		{`<n:nitf xmlns:n="http://iptc.org/std/NITF/2006-10-18/"><n:body/></n:nitf>`, "nitf"},
		{`<nitf xmlns="urn:example"><body/></nitf>`, ""},
		{`<nitf xmlns="http://iptc.org/std/NITF/2006-10-18"><body/></nitf>`, ""},
		{`<body><body.content><p>x</p></body.content></body>`, ""},
	} {
		doc, err := ExtractBytes(context.Background(), []byte(c.src), nil)
		if err != nil {
			t.Fatal(err)
		}
		if got := doc.Metadata.Extra[ExtraProfile]; got != c.want {
			t.Errorf("%s: profile %q, want %q", c.src, got, c.want)
		}
	}
}

// The attributes of a media-reference are kept in the image block's
// Attrs under the profile's prefix (nitf.*), as every other key of the
// profile, both in NITF and in NITF inside a NewsML-G2 item.
func TestNitfMediaReferenceKeys(t *testing.T) {
	const ref = `<media media-type="image"><media-reference source="a.jpg" alternate-text="A" mime-type="image/jpeg" height="10" width="20" source-credit="AP" time-unit-of-measure="s"/></media>`
	for _, src := range []string{
		`<nitf><body><body.content>` + ref + `</body.content></body></nitf>`,
		`<newsItem xmlns="http://iptc.org/std/nar/2006-10-01/" guid="g"><contentSet><inlineXML contenttype="application/nitf+xml"><nitf xmlns="http://iptc.org/std/NITF/2006-10-18/"><body><body.content>` +
			ref + `</body.content></body></nitf></inlineXML></contentSet></newsItem>`,
	} {
		doc, err := ExtractBytes(context.Background(), []byte(src), nil)
		if err != nil {
			t.Fatal(err)
		}
		want := map[string]string{"nitf.mime_type": "image/jpeg", "nitf.height": "10", "nitf.width": "20",
			"nitf.source_credit": "AP", "nitf.time_unit_of_measure": "s"}
		found := false
		for _, p := range doc.Parts {
			for _, b := range p.Blocks {
				if b.Kind != gofastcore.KindImage {
					continue
				}
				found = true
				for k, v := range want {
					if b.Attrs[k] != v {
						t.Errorf("%s: Attrs[%q] = %q, want %q (Attrs %v)", doc.Metadata.Extra[ExtraProfile], k, b.Attrs[k], v, b.Attrs)
					}
				}
				for _, k := range []string{"mime-type", "height", "width", "source-credit", "time-unit-of-measure"} {
					if _, ok := b.Attrs[k]; ok {
						t.Errorf("%s: unprefixed key %q", doc.Metadata.Extra[ExtraProfile], k)
					}
				}
			}
		}
		if !found {
			t.Errorf("%s: no image block", doc.Metadata.Extra[ExtraProfile])
		}
	}
}
