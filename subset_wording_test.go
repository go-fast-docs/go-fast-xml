// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastxml

import (
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/xmlscan"
)

// D14: a document type declaration with an internal subset out of place
// (inside the root element, after it, or after another) is passed over,
// not read. A reference to an entity it declares is kept as written and
// counted in xml.entity_undeclared, whose message must not say the file
// does not declare the entity: it does, in a declaration not read.
// input.repaired says the declaration was passed over, in core's words
// (xmlscan.InternalSubsetMessage), once for each, and does not count it
// again among the places read leniently.
func TestUnreadSubsetWording(t *testing.T) {
	const places = "where the markup is not well formed read leniently"
	one, two := xmlscan.InternalSubsetMessage(1), xmlscan.InternalSubsetMessage(2)
	for _, c := range []struct {
		name, src, text, undeclared, repaired string
	}{
		{"inside the root element",
			`<r><!DOCTYPE r [<!ENTITY e "E">]><p>&e; &nope;</p></r>`,
			"paragraph \"&e; &nope;\" (r/p)\n",
			"2 references to entities the declarations read do not declare kept in the text as written; declarations not read may declare them (1 document type declaration with an internal subset passed over)",
			one},
		{"after the root element",
			`<r><p>&e;</p></r><!DOCTYPE r [<!ENTITY e "E">]>`,
			"paragraph \"&e;\" (r/p)\n",
			"1 reference to entities the declarations read do not declare kept in the text as written; declarations not read may declare them (1 document type declaration with an internal subset passed over)",
			one},
		{"after another in the prolog",
			`<!DOCTYPE r><!DOCTYPE r [<!ENTITY e "E">]><r><p>&e;</p></r>`,
			"paragraph \"&e;\" (r/p)\n",
			"1 reference to entities the declarations read do not declare kept in the text as written; declarations not read may declare them (1 document type declaration with an internal subset passed over)",
			one},
		{"two, with other repairs",
			`<r><!DOCTYPE r [<!ENTITY e "E">]><p>&e;<b></p><!DOCTYPE r [<!ENTITY f "F">]></r>`,
			"paragraph \"&e;\" (r/p)\n",
			"1 reference to entities the declarations read do not declare kept in the text as written; declarations not read may declare them (2 document type declarations with an internal subset passed over)",
			"1 place " + places},
		// Without an internal subset a declaration out of place declares
		// nothing: the reference is to an entity the file does not
		// declare, and the declaration is a place read leniently.
		{"out of place, no internal subset",
			`<r><!DOCTYPE r SYSTEM "r.dtd"><p>&e;</p></r>`,
			"paragraph \"&e;\" (r/p)\n",
			"1 reference to entities the file does not declare kept in the text as written",
			"1 place " + places},
		// In the prolog, the declaration read refers to parameter
		// entities, which are not expanded: what they hold may declare
		// the entity.
		{"parameter entity in the prolog",
			`<!DOCTYPE r [<!ENTITY % d "<!ENTITY e 'E'>"> %d;]><r><p>&e;</p></r>`,
			"paragraph \"&e;\" (r/p)\n",
			"1 reference to entities the declarations read do not declare kept in the text as written; declarations not read may declare them (1 parameter entity reference in the internal subset not expanded)",
			""},
		{"read in the prolog",
			`<!DOCTYPE r [<!ENTITY e "E">]><r><p>&e; &nope;</p></r>`,
			"paragraph \"E &nope;\" (r/p)\n",
			"1 reference to entities the file does not declare kept in the text as written",
			""},
	} {
		doc := extract(t, c.src, nil)
		if got := lines(doc); got != c.text {
			t.Errorf("%s: text %s", c.name, got)
		}
		if got := warned(doc, WarnEntityUndeclared); got != c.undeclared {
			t.Errorf("%s: xml.entity_undeclared\n got %q\nwant %q", c.name, got, c.undeclared)
		}
		got := warned(doc, gofastcore.WarnInputRepaired)
		switch {
		case c.repaired == "":
			if got != "" {
				t.Errorf("%s: input.repaired %q", c.name, got)
			}
		case !strings.HasPrefix(got, c.repaired):
			t.Errorf("%s: input.repaired\n got %q\nwant it to start %q", c.name, got, c.repaired)
		}
		if c.name == "two, with other repairs" && !strings.Contains(got, "; "+two) {
			t.Errorf("%s: input.repaired %q: no %q", c.name, got, two)
		}
		if n := strings.Count(got, "document type declaration"); n > 1 {
			t.Errorf("%s: input.repaired says the declaration %d times: %q", c.name, n, got)
		}
	}
}

// D14 with an external subset: a name of HTML 4 is read as its character,
// and the message does not say the file does not declare it either.
func TestUnreadSubsetWordingAssumed(t *testing.T) {
	doc := extract(t, `<!DOCTYPE r SYSTEM "r.dtd"><r><!DOCTYPE r [<!ENTITY eacute "X">]><p>caf&eacute;</p></r>`, nil)
	if got := lines(doc); got != "paragraph \"café\" (r/p)\n" {
		t.Errorf("text %s", got)
	}
	want := "1 reference to entities the declarations read do not declare read as the HTML 4 character entities of those names; declarations not read may declare them (1 document type declaration with an internal subset passed over); the file's external DTD subset was not loaded"
	if got := warned(doc, WarnEntitiesAssumed); got != want {
		t.Errorf("xml.entities_assumed\n got %q\nwant %q", got, want)
	}
	if got := warned(doc, gofastcore.WarnInputRepaired); got != xmlscan.InternalSubsetMessage(1) {
		t.Errorf("input.repaired %q", got)
	}
}

// D14 for a declaration in the prolog cut at the token limit: what it
// declares past the bound is not read.
func TestUnreadSubsetWordingCut(t *testing.T) {
	lowTags(t, 4096)
	src := `<!DOCTYPE r [<!ENTITY a "AAA">` + strings.Repeat(" ", 5000) + `<!ENTITY b "BBB">]><r><p>&a;</p><p>&b;</p></r>`
	doc := extract(t, src, nil)
	if got, want := lines(doc), "paragraph \"AAA\" (r/p)\nparagraph \"&b;\" (r/p)\n"; got != want {
		t.Errorf("text %s", got)
	}
	want := "1 reference to entities the declarations read do not declare kept in the text as written; declarations not read may declare them (the document type declaration's text past the token limit)"
	if got := warned(doc, WarnEntityUndeclared); got != want {
		t.Errorf("xml.entity_undeclared\n got %q\nwant %q", got, want)
	}
}
