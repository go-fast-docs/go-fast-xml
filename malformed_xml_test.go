// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastxml

import (
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

// What breaks a rule of XML the scanner reads past, kept as written, is
// said in the document's one input.repaired warning, in core's words
// (xmlscan's Malformed.Message), after the places read leniently; what
// those count already (a "&" that starts no reference, text or an element
// outside the root element, a late document type declaration) is not
// said twice.
func TestMalformedXMLIsSaid(t *testing.T) {
	for _, c := range []struct{ name, src, want string }{
		{"both", `<doc><p a="1"b="2">x</p><p>y & z</p><!-- c -- d --></doc>`,
			`1 place where the markup is not well formed read leniently (mismatched or unclosed tags, a stray < or &, attributes without quotes or values, references to an entity inside its own replacement); ` +
				`2 places break the rules of XML, read as written: 1 attribute with no white space before it, 1 comment holding "--"`},
		{"read past only", `<!doctype doc><doc><p>x</p><?XML version="1.0"?></doc>`,
			`2 places break the rules of XML, read as written: 1 XML declaration ("<?xml") not at the start, ` +
				`1 document type declaration out of place or not written "<!DOCTYPE"`},
		{"said once", `<doc>x</doc><doc2/>tail<!DOCTYPE a>`,
			`3 places where the markup is not well formed read leniently (mismatched or unclosed tags, a stray < or &, attributes without quotes or values, references to an entity inside its own replacement)`},
		{"well-formed", `<?xml version="1.0"?><!DOCTYPE doc><doc a="1" b="2"><p>y &amp; z</p><!-- c - d --></doc>`, ``},
		{"the rules counted since", `<?xml version="1.0" standalone="maybe"?><!DOCTYPE doc [<!ELEMENT doc ANY]><doc a="1" a="2" xmlns:p=""><p>x ]]> y</p><a:b:c/></doc>`,
			// a:b:c: a name with two colons, and a prefix not declared.
			`7 places break the rules of XML, read as written: 2 prefixes not declared or namespace declarations not allowed, 1 "]]>" in text, ` +
				`1 XML declaration not written as one must be, 1 attribute given twice in one tag, 1 document type declaration not written as one must be, ` +
				`1 name with a colon out of place`},
		{"UTF-16 named, ASCII read", `<?xml version="1.0" encoding="UTF-16"?><doc>x</doc>`,
			`1 place breaks the rules of XML, read as written: 1 XML declaration naming an encoding the input is not in`},
		{"another named after the byte order mark of UTF-8", "\xef\xbb\xbf<?xml version=\"1.0\" encoding=\"ISO-8859-1\"?><doc>x</doc>",
			`1 place breaks the rules of XML, read as written: 1 XML declaration naming an encoding the input is not in`},
		{"UTF-8 after its byte order mark", "\xef\xbb\xbf<?xml version=\"1.0\" encoding=\"utf-8\"?><doc>x</doc>", ``},
		{"another named in UTF-16", utf16LE(`<?xml version="1.0" encoding="UTF-8"?><doc>x</doc>`),
			`1 place breaks the rules of XML, read as written: 1 XML declaration naming an encoding the input is not in`},
		{"UTF-16 named in UTF-16", utf16LE(`<?xml version="1.0" encoding="UTF-16"?><doc>x</doc>`), ``},
		// go-fast-core v0.6.2: an end tag's name is counted as its start
		// tag's is, and what the end of the input cuts short (a comment
		// ending in "-" there) is not counted.
		{"end tags' names", `<doc><a$b>y</a$b></doc>`,
			`2 places break the rules of XML, read as written: 2 names holding characters names may not hold`},
		{"a comment the end cuts short", `<doc><p>x</p><!-- a -`,
			`2 places where the markup is not well formed read leniently (mismatched or unclosed tags, a stray < or &, attributes without quotes or values, references to an entity inside its own replacement)`},
	} {
		doc := extract(t, c.src, nil)
		var got []string
		for _, w := range doc.AllWarnings() {
			if w.Code == gofastcore.WarnInputRepaired {
				got = append(got, w.Message)
				if w.Severity != gofastcore.SeverityWarning {
					t.Errorf("%s: severity %v", c.name, w.Severity)
				}
			}
		}
		if c.want == "" && len(got) != 0 || c.want != "" && (len(got) != 1 || got[0] != c.want) {
			t.Errorf("%s: input.repaired %q\nwant %q", c.name, got, c.want)
		}
	}
	if got := lines(extract(t, `<doc><p a="1"b="2">x &amp; y</p></doc>`, nil)); !strings.Contains(got, `"x & y"`) {
		t.Errorf("read as written: %s", got)
	}
}

// utf16LE is s in UTF-16, little-endian, after its byte order mark.
func utf16LE(s string) string {
	b := []byte{0xFF, 0xFE}
	for _, r := range s {
		b = append(b, byte(r), byte(r>>8))
	}
	return string(b)
}
