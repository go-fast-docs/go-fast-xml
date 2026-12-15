package gofastxml

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

// The characters go-fast-core writes for code points from U+0080 to
// U+009F, made from their code points so that the sources hold none of
// them literally.
var (
	euro     = string(rune(0x20AC)) // U+0080
	ellipsis = string(rune(0x2026)) // U+0085
	apos     = string(rune(0x2019)) // U+0092
	bullet   = string(rune(0x2022)) // U+0095
	enDash   = string(rune(0x2013)) // U+0096
	noChar   = string(rune(0xFFFD)) // U+0081, U+008D, U+008F, U+0090, U+009D
)

// inMetadata is what the warnings about the metadata say of where.
const inMetadata = "the document's metadata"

// cleanWarnings are the messages of code, of the parts and of the
// document, in their order.
func cleanWarnings(doc *gofastcore.Document, code string) []string {
	var out []string
	for _, w := range doc.AllWarnings() {
		if w.Code == code {
			out = append(out, w.Severity.String()+": "+w.Message)
		}
	}
	return out
}

func c1Warnings(doc *gofastcore.Document) []string {
	return cleanWarnings(doc, gofastcore.WarnTextC1ReadAsWindows1252)
}

func removedWarnings(doc *gofastcore.Document) []string {
	return cleanWarnings(doc, gofastcore.WarnTextControlCharactersRemoved)
}

func c1Said(mapped, replaced int, where string) string {
	return "warning: " + gofastcore.C1ReadAsWindows1252Message(mapped, replaced, where)
}

func removedSaid(n int, where string) string {
	return "info: " + gofastcore.ControlCharactersRemovedMessage(n, where)
}

// A code point from U+0080 to U+009F in the text is read as the
// windows-1252 character of its value, and one of the five with none as
// U+FFFD (go-fast-core's rule for every library), written as itself or as
// a reference; XML 1.0 makes both characters of the document. The part
// says how many, in core's words, and counts none of them as a control
// character removed.
func TestC1ReadAsWindows1252(t *testing.T) {
	doc := extract(t, "<r><p>Price 5\u0080, it\u0092s \u0081 here</p><p>5&#128;, it&#146;s &#x81; here&#133;</p></r>", nil)
	wantBrief(t, doc, "paragraph~:Price 5"+euro+", it"+apos+"s "+noChar+" here\nparagraph~:5"+euro+", it"+apos+"s "+noChar+" here"+ellipsis+"\n")
	if got, want := c1Warnings(doc), []string{"warning: 5 characters in the range U+0080 to U+009F in the text were read as the windows-1252 characters they stand for (U+0080, for example, as the euro sign); 2 more with no windows-1252 character were replaced by U+FFFD"}; !reflect.DeepEqual(got, want) {
		t.Errorf("warnings %q, want %q", got, want)
	}
	if got := removedWarnings(doc); got != nil {
		t.Errorf("counted as control characters removed: %q", got)
	}
	// A control character with no meaning as text is removed as before,
	// and said in core's words.
	doc = extract(t, "<r><p>a\x01b\u0096c</p></r>", nil)
	wantBrief(t, doc, "paragraph~:ab"+enDash+"c\n")
	if got, want := removedWarnings(doc), []string{"info: 1 control character with no meaning as text was removed from the text"}; !reflect.DeepEqual(got, want) {
		t.Errorf("removed %q, want %q", got, want)
	}
	if got, want := c1Warnings(doc), []string{c1Said(1, 0, "")}; !reflect.DeepEqual(got, want) {
		t.Errorf("warnings %q, want %q", got, want)
	}
}

// A document that declares windows-1252 has the characters, not the code
// points: nothing is read as anything else, and nothing is counted. So
// has one that declares ISO-8859-1, which charset reads as windows-1252.
// A reference names a code point whatever the encoding is.
func TestC1NotInADeclaredEncoding(t *testing.T) {
	for _, label := range []string{"windows-1252", "iso-8859-1"} {
		decl := `<?xml version="1.0" encoding="` + label + `"?>`
		doc := extract(t, decl+"<r><p>5\x80 it\x92s \x85</p></r>", nil)
		wantBrief(t, doc, "paragraph~:5"+euro+" it"+apos+"s "+ellipsis+"\n")
		if got := c1Warnings(doc); got != nil {
			t.Errorf("%s: counted: %q", label, got)
		}
		doc = extract(t, decl+"<r><p>5\x80 &#128;</p></r>", nil)
		wantBrief(t, doc, "paragraph~:5"+euro+" "+euro+"\n")
		if got, want := c1Warnings(doc), []string{c1Said(1, 0, "")}; !reflect.DeepEqual(got, want) {
			t.Errorf("%s, a reference: %q, want %q", label, got, want)
		}
	}
}

// U+0085 is the ellipsis, not white space and not a line end, in XML 1.0
// and in XML 1.1 alike, written as itself or as a reference. XML 1.1
// takes one written as itself as a line end: this library departs from
// it there, by go-fast-core's rule (its README, "U+0085 is the ellipsis").
// XML's own white space stays what it is: U+0085 between two attributes
// separates nothing.
func TestU0085IsNotWhiteSpace(t *testing.T) {
	for _, version := range []string{"1.0", "1.1"} {
		decl := `<?xml version="` + version + `"?>`
		for _, c := range []struct{ name, src, want string }{
			{"the ends of a paragraph", "<r><p>\u0085a\u0085</p></r>", "paragraph~:" + ellipsis + "a" + ellipsis + "\n"},
			{"inside one", "<r><p>a\u0085b &#133; c</p></r>", "paragraph~:a" + ellipsis + "b " + ellipsis + " c\n"},
			{"alone", "<r><p>\u0085</p></r>", "paragraph~:" + ellipsis + "\n"},
			{"white space kept", "<r><p xml:space=\"preserve\">a\n\u0085\nb</p></r>", "paragraph~:a\n" + ellipsis + "\nb\n"},
			{"an attribute", "<r><p t=\"\u0085a\u0085\">x</p></r>", "note~:" + ellipsis + "a" + ellipsis + "\nparagraph~:x\n"},
			{"a comment", "<r><!--\u0085--><p>x</p></r>", "note:" + ellipsis + "\nparagraph~:x\n"},
		} {
			t.Run(version+" "+c.name, func(t *testing.T) { wantBrief(t, extract(t, decl+c.src, nil), c.want) })
		}
	}
	// The values a profile's rules test and split are text too.
	prof := head("u", `{"root": "r"}`) + `"rules": [
		{"match": "p[@k~='b']", "as": "heading", "level": 1},
		{"match": "p", "as": "block", "kind": "paragraph"}]}`
	doc := extractWith(t, prof, "<r><p k='a b'>one</p><p k='a\u0085b'>two</p></r>", nil)
	wantBrief(t, doc, "heading1:one\nparagraph:two\n")
}

// c1Profile reads every place a profile can take a text from.
const c1Profile = `"rules": [
	{"match": "r", "as": "section", "heading": {"attr": "title"}},
	{"match": "t", "as": "metadata", "field": "title", "also_heading": 1},
	{"match": "au", "as": "metadata", "field": "author"},
	{"match": "x", "as": "metadata", "field": "extra", "key": "k", "join": "; "},
	{"match": "p", "as": "block", "kind": "paragraph", "anchor": {"attr": "id"}, "attrs": {"u.a": {"attr": "a"}, "u.k": {"child": "kid"}}, "with": [{"attr": "w"}]},
	{"match": "s", "as": "block", "kind": "paragraph", "attrs": {"u.s": {"structure": "o"}}},
	{"match": "a", "as": "inline", "link": {"attr": "h"}, "title": {"attr": "tip"}},
	{"match": "cp", "as": "inline", "value": {"attr": "c", "codepoint": "hex"}},
	{"match": "v", "as": "inline", "value": {"attr": "c"}},
	{"match": "m", "as": "transparent", "mark": {"u.m": {"attr": "a"}}},
	{"match": "n", "as": "label"},
	{"match": "l", "as": "list", "ordered": true},
	{"match": "i", "as": "item"},
	{"match": "img", "as": "image", "id": {"attr": "src"}, "alt": {"attr": "alt"}},
	{"match": "tb", "as": "table"},
	{"match": "tr", "as": "row"},
	{"match": "td", "as": "cell"},
	{"match": "kt", "as": "table", "pairs": "local"},
	{"match": "st", "as": "stored", "kind": "element_data"},
	{"match": "note", "as": "note", "type": "comment"},
	{"match": "q", "as": "part", "kind": "chapter", "name": {"attr": "nm"}}]}`

// gives reports whether the document gives want in a string of its own:
// a text, label, cell, detail, attribute, name or metadata value.
func gives(doc *gofastcore.Document, want string) bool {
	js, _ := json.Marshal(doc)
	in, _ := json.Marshal(want)
	return strings.Contains(string(js), string(in[1:len(in)-1]))
}

// The same in every text the library gives: each place holds such code
// points, and each is read and counted, once, those of the metadata
// apart from those of the text.
func TestC1EveryPlace(t *testing.T) {
	one, meta := []string{c1Said(1, 0, "")}, []string{c1Said(1, 0, inMetadata)}
	for _, p := range []struct {
		name, src string
		profile   bool
		opts      *gofastcore.Options
		want      string // the text given; "a" and an en dash and "b" if empty
		said      []string
	}{
		{name: "generic: a paragraph", src: "<r><p>a\u0096b</p></r>", said: one},
		{name: "generic: text taken into another element's", src: "<r><p><b>a\u0096b</b> c</p></r>", said: one},
		{name: "generic: an attribute's note", src: "<r><p t='a\u0096b'>x</p></r>", said: one},
		{name: "generic: an identifier, note and anchor", src: "<r><p id='a\u0096b'>x</p></r>", said: one},
		{name: "generic: a comment", src: "<r><!--a\u0096b--><p>x</p></r>", said: one},
		{name: "generic: CDATA", src: "<r><p><![CDATA[a\u0096b]]></p></r>", said: one},
		{name: "generic: an entity", src: "<!DOCTYPE r [<!ENTITY e 'a\u0096b'>]><r><p>&e;</p></r>", said: one},
		{name: "generic: the root's namespace", src: "<r xmlns='a\u0096b'><p>x</p></r>", said: meta},
		{name: "generic: a system identifier", src: "<!DOCTYPE r SYSTEM 'a\u0096b'><r><p>x</p></r>", said: meta},
		{name: "a section's heading", profile: true, src: "<r title='a\u0096b'><p>x</p></r>", said: one},
		{name: "a title that is a heading", profile: true, src: "<r><t>a\u0096b</t></r>", said: one},
		{name: "an author", profile: true, src: "<r><au>a\u0096b</au><p>x</p></r>", said: meta},
		{name: "extra values joined", profile: true, src: "<r><x>a\u0096</x><x>b</x><x>c\u0096</x><p>x</p></r>", want: "a" + enDash + "; b; c" + enDash, said: []string{c1Said(2, 0, inMetadata)}},
		{name: "a block", profile: true, src: "<r><p>a\u0096b</p></r>", said: one},
		{name: "a block's anchor", profile: true, src: "<r><p id='a\u0096b'>x</p></r>", said: one},
		{name: "a block's attribute", profile: true, src: "<r><p a='a\u0096b'>x</p></r>", said: one},
		{name: "a value after the text", profile: true, src: "<r><p w='a\u0096b'>x</p></r>", want: "x a" + enDash + "b", said: one},
		{name: "a child read as an attribute", profile: true, src: "<r><p>x<kid>a\u0096b</kid></p></r>", said: one},
		{name: "an outline", profile: true, src: "<r><s>x<o><i k='\u0095'>a\u0096b</i></o></s></r>", want: `i(k=` + bullet + `, "a` + enDash + `b")`, said: []string{c1Said(2, 0, "")}},
		{name: "a link's address", profile: true, opts: &gofastcore.Options{Spans: true}, src: "<r><p><a h='a\u0096b'>x</a></p></r>", said: one},
		{name: "the address of a link with no text", profile: true, src: "<r><p>x<a h='a\u0096b'/></p></r>", said: one},
		{name: "a link's title", profile: true, src: "<r><p><a h='h' tip='a\u0096b'>x</a></p></r>", said: one},
		{name: "a code point's value", profile: true, src: "<r><p>a<cp c='0096'/>b</p></r>", said: one},
		{name: "a value in the text", profile: true, src: "<r><p>x <v c='a\u0096b'/></p></r>", said: one},
		{name: "an attribute on many blocks", profile: true, src: "<r><m a='a\u0096b'><p>x</p><p>y</p></m></r>", said: one},
		{name: "a label", profile: true, src: "<r><p><n>a\u0096b</n>x</p></r>", said: one},
		{name: "an item", profile: true, src: "<r><l><i>a\u0096b</i></l></r>", said: one},
		{name: "a list in a paragraph", profile: true, src: "<r><p>x<l><i>a\u0096b</i></l></p></r>", said: one},
		{name: "an image", profile: true, src: "<r><img src='\u0095' alt='a\u0096b'/></r>", said: []string{c1Said(2, 0, "")}},
		{name: "an image's text without images", profile: true, opts: &gofastcore.Options{Images: gofastcore.ImagesNone}, src: "<r><img src='\u0095' alt='a\u0096b'/></r>", said: one},
		{name: "a cell", profile: true, src: "<r><tb><tr><td>a\u0096b</td></tr></tb></r>", said: one},
		{name: "a cell that is a link", profile: true, opts: &gofastcore.Options{Spans: true}, src: "<r><tb><tr><td><a h='a\u0096b'>x</a></td></tr></tb></r>", said: one},
		{name: "a table in a note", profile: true, src: "<r><note>x<tb><tr><td>a\u0096b</td></tr></tb></note></r>", said: one},
		{name: "a row of a name and a value", profile: true, src: "<r><kt><k a='a\u0096b'>\u0095</k></kt></r>", said: []string{c1Said(2, 0, "")}},
		{name: "stored text", profile: true, src: "<r><p>x</p><st>a\u0096b</st></r>", said: one},
		{name: "an attribute with no rule", profile: true, src: "<r><p>x</p><z y='a\u0096b'/></r>", said: one},
		{name: "a comment in a block", profile: true, src: "<r><p>x<!--a\u0096b--></p></r>", said: one},
		{name: "a part's name", profile: true, src: "<r><q nm='a\u0096b'><p>x</p></q></r>", said: one},
		{name: "two parts", profile: true, src: "<r><q nm='1'><p>a\u0096b</p></q><q nm='2'><p>\u0081</p></q></r>", said: []string{c1Said(1, 0, ""), c1Said(0, 1, "")}},
		{name: "a title and the text", profile: true, src: "<r><t>x</t><au>a\u0096b</au><p>\u0081</p></r>", said: []string{c1Said(0, 1, ""), c1Said(1, 0, inMetadata)}},
	} {
		t.Run(p.name, func(t *testing.T) {
			var doc *gofastcore.Document
			if p.profile {
				doc = extractNoCite(t, head("u", `{"root": "r"}`)+c1Profile, p.src, p.opts)
			} else {
				doc = extract(t, p.src, nil)
			}
			want := p.want
			if want == "" {
				want = "a" + enDash + "b"
			}
			if !gives(doc, want) {
				t.Errorf("the document does not give %q:\n%s", want, dump(doc))
			}
			got, said := c1Warnings(doc), slices.Clone(p.said)
			slices.Sort(got)
			slices.Sort(said)
			if !reflect.DeepEqual(got, said) {
				t.Errorf("warnings %q, want %q\n%s", got, said, dump(doc))
			}
			js, _ := json.Marshal(doc)
			if strings.ContainsAny(string(js), "\u0081\u0095\u0096") {
				t.Errorf("a code point from U+0080 to U+009F is in the document: %s", js)
			}
			if got := removedWarnings(doc); got != nil {
				t.Errorf("counted as control characters removed: %q", got)
			}
		})
	}
}

// The names of a document's children and the anchors they are under are
// cleaned and counted with the part they stand in.
func TestC1EmbeddedDocument(t *testing.T) {
	doc := extractNoCite(t, head("u", `{"root": "r"}`)+`"rules": [
		{"match": "p", "as": "block", "kind": "paragraph"},
		{"match": "d", "as": "document", "encoding": "base64", "media_type": {"attr": "m"}, "name": {"attr": "n"}}]}`,
		"<r><p>x</p><d m='application/pdf' n='a\u0096b.pdf'>AAAA</d></r>", nil)
	if len(doc.Children) != 1 || doc.Children[0].Source.Name != "a"+enDash+"b.pdf" {
		t.Fatalf("children: %s", dump(doc))
	}
	if got, want := c1Warnings(doc)[0], c1Said(1, 0, ""); got != want {
		t.Errorf("%q, want %q", got, want)
	}
}

// A bound of the library's own is on the text as given: a value that
// cleaning writes longer than it read is cut to the bound, and said to be
// cut, and what is counted is the part given.
func TestC1WithinBounds(t *testing.T) {
	// 400,000 code points U+0080: 800,000 bytes read, within the bound of
	// a value and of a cell, and 1,200,000 written.
	many := strings.Repeat("\u0080", 400000)
	first := func(d *gofastcore.Document) *gofastcore.Block { return &blocks(d)[0] }
	text := func(d *gofastcore.Document) string { return first(d).Text }
	for _, c := range []struct {
		name, src string
		profile   bool
		x         *Extractor
		value     func(*gofastcore.Document) string
		where     string
	}{
		{"generic: an attribute", "<r><p t='" + many + "'>x</p></r>", false, nil, text, ""},
		{"generic: an anchor", "<r><p id='" + many + "'>x</p></r>", false, &Extractor{Attributes: AttributesNone}, func(d *gofastcore.Document) string { return first(d).Loc.Anchor }, ""},
		{"generic: the root's namespace", "<r xmlns='" + many + "'><p>x</p></r>", false, nil, func(d *gofastcore.Document) string { return d.Metadata.Extra[ExtraRootNamespace] }, inMetadata},
		{"an attribute", "<r><p a='" + many + "'>x</p></r>", true, nil, func(d *gofastcore.Document) string { return first(d).Attrs["u.a"] }, ""},
		{"an author", "<r><au>" + many + "</au><p>x</p></r>", true, nil, func(d *gofastcore.Document) string { return d.Metadata.Authors[0] }, inMetadata},
		{"a label", "<r><p><n>" + many + "</n>x</p></r>", true, nil, func(d *gofastcore.Document) string { return first(d).Marker }, ""},
		{"a cell", "<r><tb><tr><td>" + many + "</td></tr></tb></r>", true, nil, func(d *gofastcore.Document) string { return first(d).Table.Rows[0][0] }, ""},
	} {
		var doc *gofastcore.Document
		if c.profile {
			doc = extractNoCite(t, head("u", `{"root": "r"}`)+c1Profile, c.src, nil)
		} else {
			doc = extract(t, c.src, c.x)
		}
		v := c.value(doc)
		if len(v) > MaxValueBytes || len(v) < MaxValueBytes-4 || strings.Trim(v, euro) != "" {
			t.Errorf("%s: %d bytes, want euro signs up to %d", c.name, len(v), MaxValueBytes)
		}
		if cleanWarnings(doc, gofastcore.WarnLimitExceeded) == nil {
			t.Errorf("%s: no limit.exceeded", c.name)
		}
		if got, want := c1Warnings(doc), []string{c1Said(len(v)/len(euro), 0, c.where)}; !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %q, want %q", c.name, got, want)
		}
	}
	// A block is never cut by size.
	if v := text(extract(t, "<r><p>"+many+"</p></r>", nil)); len(v) != 3*400000 {
		t.Errorf("a paragraph of %d bytes", len(v))
	}
}

// What a limit leaves out is not counted: a block there is no room for,
// a row that is dropped, the part of a text past its cut. The text
// budget is on the text as written: a block of such code points is cut
// where it is spent, and not lost for being longer than what was read.
func TestC1LeftOutByALimitNotCounted(t *testing.T) {
	long := strings.Repeat("x", 8000) + "\u0096\x01"
	euros := strings.Repeat("\u0080", 4000)
	for _, c := range []struct {
		name, src string
		profile   bool
	}{
		{"generic: a paragraph", "<r><p>a\u0096</p><p>" + long + "</p></r>", false},
		{"generic: a note", "<r><p>a\u0096</p><p t='" + long + "'>b</p></r>", false},
		{"generic: a comment", "<r><p>a\u0096</p><!--" + long + "--></r>", false},
		{"a paragraph", "<r><p>a\u0096</p><p>" + long + "</p></r>", true},
		{"a row", "<r><tb><tr><td>a\u0096</td></tr><tr><td>" + long + "</td></tr></tb></r>", true},
		{"an attribute", "<r><p>a\u0096</p><p a='" + long + "'>b</p></r>", true},
		{"stored text", "<r><p>a\u0096</p><st>" + long + "</st></r>", true},
	} {
		opts := &gofastcore.Options{Limits: gofastcore.Limits{MaxTextBytes: 6000}}
		read := func(src string) *gofastcore.Document {
			prof := ProfileNone
			if c.profile {
				prof = "u"
			}
			p, err := LoadProfile(strings.NewReader(head("u", `{"root": "r"}`) + c1Profile))
			if err != nil {
				t.Fatal(err)
			}
			doc, err := (&Extractor{Profiles: []*Profile{p}, Profile: prof}).Extract(t.Context(), strings.NewReader(src), int64(len(src)), opts)
			if err != nil {
				t.Fatal(err)
			}
			return doc
		}
		doc := read(c.src)
		if cleanWarnings(doc, gofastcore.WarnLimitExceeded) == nil {
			t.Fatalf("%s: not cut", c.name)
		}
		if got, want := c1Warnings(doc), []string{c1Said(1, 0, "")}; !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %q, want %q", c.name, got, want)
		}
		if got := removedWarnings(doc); got != nil {
			t.Errorf("%s: %q", c.name, got)
		}
		doc = read("<r><p>" + euros + "</p></r>")
		if bs := blocks(doc); len(bs) != 1 || strings.Trim(bs[0].Text, euro) != "" || len(bs[0].Text) < 1000 {
			t.Errorf("a block cut by the budget: %d blocks", len(bs))
		} else if got, want := c1Warnings(doc), []string{c1Said(len(bs[0].Text)/len(euro), 0, "")}; !reflect.DeepEqual(got, want) {
			t.Errorf("a block cut by the budget: %q, want %q", got, want)
		}
	}
	// Nor is a part that is not asked for.
	doc := extractNoCite(t, head("u", `{"root": "r"}`)+c1Profile, "<r><q nm='1'><p>a\u0096</p></q><q nm='2'><p>b</p></q></r>",
		&gofastcore.Options{Parts: gofastcore.PartRange{First: 2, Last: 2}})
	if got := c1Warnings(doc); got != nil {
		t.Errorf("a part not given: %q", got)
	}
}
