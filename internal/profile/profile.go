// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

// Package profile loads and validates profiles (PROFILE_FORMAT.md): JSON
// files that map the elements of one XML schema to the shared model. A
// loaded profile is immutable and safe for concurrent use.
package profile

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/clean"
)

// MaxProfileBytes bounds the size of a profile file; MaxRules its rules.
// MaxCells bounds the entries of a row's "cells" and a table's "header";
// MaxHeaderBytes the text of one header cell.
const (
	MaxProfileBytes = 4 << 20
	MaxRules        = 10000
	MaxCells        = 64
	MaxHeaderBytes  = 256
)

// As is a rule kind.
type As uint8

// Rule kinds.
const (
	AsSection As = iota + 1
	AsHeading
	AsBlock
	AsList
	AsItem
	AsTable
	AsRow
	AsCell
	AsInline
	AsLabel
	AsImage
	AsNote
	AsMetadata
	AsPart
	AsStored
	AsTransparent
	AsSkip
	AsBreak
	AsDocument
)

// Media types a "document" rule may hand over.
const (
	MediaHTML  = "text/html"
	MediaXHTML = "application/xhtml+xml"
	// MediaOctetStream is the media type of an attachment that says none.
	MediaOctetStream = "application/octet-stream"
)

var asNames = map[string]As{
	"section": AsSection, "heading": AsHeading, "block": AsBlock, "list": AsList, "item": AsItem,
	"table": AsTable, "row": AsRow, "cell": AsCell, "inline": AsInline, "label": AsLabel,
	"image": AsImage, "note": AsNote, "metadata": AsMetadata, "part": AsPart, "stored": AsStored,
	"transparent": AsTransparent, "skip": AsSkip, "break": AsBreak, "document": AsDocument,
}

func (a As) String() string {
	for k, v := range asNames {
		if v == a {
			return k
		}
	}
	return "?"
}

// Keys allowed by rule kind.
var (
	common  = []string{"match", "as", "anchor", "attrs", "mark", "display", "extra"}
	allowed = map[As][]string{
		AsSection:     append(slices.Clone(common), "heading", "table_header", "listed"),
		AsHeading:     append(slices.Clone(common), "level", "marker", "duplicate_of", "key"),
		AsBlock:       append(slices.Clone(common), "kind", "language", "notation", "marker", "value", "duplicate_of", "key", "out_of_line", "split", "with", "listed"),
		AsList:        append(slices.Clone(common), "ordered", "split"),
		AsItem:        append(slices.Clone(common), "marker", "value"),
		AsTable:       append(slices.Clone(common), "model", "header", "one_row", "rest", "pairs", "pairs_empty", "rest_table"),
		AsRow:         append(slices.Clone(common), "header", "cells", "rest", "rest_table"),
		AsCell:        append(slices.Clone(common), "header", "colspan", "rowspan", "column", "column_key", "with"),
		AsInline:      {"match", "as", "style", "link", "title", "attrs", "extra", "space", "value", "with"},
		AsLabel:       {"match", "as"},
		AsImage:       append(slices.Clone(common), "id", "alt"),
		AsNote:        append(slices.Clone(common), "type", "value", "out_of_line", "split"),
		AsMetadata:    {"match", "as", "field", "key", "value", "also_heading", "join", "extra", "listed", "one_of"},
		AsPart:        append(slices.Clone(common), "kind", "name"),
		AsStored:      {"match", "as", "kind", "extra"},
		AsTransparent: append(slices.Clone(common), "split", "listed"),
		AsSkip:        {"match", "as"},
		AsBreak:       {"match", "as"},
		AsDocument:    append(slices.Clone(common), "media_type", "when", "encoding", "name"),
	}
	allKeys = map[string]bool{}
)

func init() {
	for _, ks := range allowed {
		for _, k := range ks {
			allKeys[k] = true
		}
	}
}

// Value is a value source (A4).
type Value struct {
	Literal   string
	IsLiteral bool
	Attr      QName  // {"attr": ...}
	Of        *QName // {"attr": ..., "of": ...}
	Child     *Selector
	Structure *Selector
	// AttrChild: {"attr": ..., "child": ...}, the attribute Attr of the
	// first matching child, which is still read by its own rule.
	AttrChild *Selector
	// Codepoint: {"attr": ..., "codepoint": "hex"}, the character whose
	// code point the attribute holds in hexadecimal (Formex QUOT.START).
	Codepoint bool
	// AnchorOf: {"anchor_of": ...}, in "anchor" only: the anchor of the
	// nearest enclosing element of that name, as its rule's "anchor" gave
	// it (PubMed: a record's heading takes the record's PMID).
	AnchorOf *QName
}

// Claims reports whether the value is read from a child element.
func (v *Value) Claims() *Selector {
	if v.Child != nil {
		return v.Child
	}
	return v.Structure
}

// KV is a key and its value source.
type KV struct {
	Key   string
	Value *Value
}

// Test is a boolean that is constant or an attribute test.
type Test struct {
	Const bool
	Attr  *QName
	In    []string
}

// Level of a heading.
type Level struct {
	Fixed   int
	Nesting bool
	Attr    *QName
}

// Display is a declared switch.
type Display struct {
	Attr   QName
	In     []string
	Reason gofastcore.Display
}

// SpaceMode is what an inline rule's "space" says.
type SpaceMode uint8

const (
	// SpaceNone: the element's text is written as the file has it.
	SpaceNone SpaceMode = iota
	// SpaceElement ("space": true): the element is set off from an
	// element next to it. A space is held before it when it starts right
	// after another element's end tag, and after it when another element
	// starts right after its end tag, with no character data between the
	// two in the text being built. Text next to it stays as written: the
	// file's own white space, or none ("<year>1862</year>." is "1862.").
	SpaceElement
	// SpaceAlways ("space": "always"): a space is held before and after
	// the element whatever is next to it, text included.
	SpaceAlways
)

// Rule is a compiled rule.
type Rule struct {
	Index    int
	Selector *Selector
	As       As

	Kind        gofastcore.Kind // block
	PartKind    gofastcore.PartKind
	StoredKind  string
	Language    string
	Notation    string
	NoteType    string
	Style       gofastcore.Style
	Model       string // rows or cals
	Field       string
	Key         string
	Join        string
	AlsoHeading int
	// OneOf: the element of this name around the rule's holds several
	// forms of one author's name: the first is the author, and the others
	// go to Extra under Key, each beside the first.
	OneOf string
	// Listed: what the rule reads for metadata, or from child elements
	// for a block's attributes and anchor, is also a row of a table of
	// names and values ("listed").
	Listed      bool
	DuplicateOf string
	OutOfLine   bool // a block or note met inside an open block is a block of its own
	// Split: met inside an open paragraph-like block, the element ends
	// that block, is read on its own, and text after it starts a new
	// block ("split"), as a table or image does.
	Split bool
	// Space: the element's text is set off by white space ("space",
	// inline), where the source has none: from an element next to it
	// (SpaceElement, "space": true), as between the fields of a name or a
	// citation, or from whatever is next to it (SpaceAlways, "space":
	// "always").
	Space SpaceMode

	Level   Level
	Ordered *Test
	Header  *Test
	Colspan *QName
	Rowspan *QName
	Display *Display

	Marker, Link, Title, ID, Alt, Name, Value, Anchor *Value
	Attrs, Mark, Extra                                []KV

	// Cells are the cells of a row made from its element's attributes
	// ("cells", row). HeaderText is a header row of fixed text ("header",
	// table).
	Cells      []*Value
	HeaderText []string
	// Heading: a section's heading from its own attributes, the first
	// present and not empty ("heading", section: XLIFF file@original).
	Heading []*Value
	// HeadingAnchor: the child the section's anchor is read from is also
	// its heading, where the child stands ("heading": "anchor": a PubMed
	// record's PMID).
	HeadingAnchor bool
	// SectionTable: the section is also a table whose header row is
	// HeaderText ("table_header", section: an XLIFF 2 file, whose rows
	// have no table element of their own); its table block comes where
	// the section ends.
	SectionTable bool
	// Column: a cell placed in this column (1-based) of the row it stands
	// in, at any depth inside the row element ("column", cell). Rest: the
	// column that takes the row's content no column cell takes ("rest",
	// row). With: attributes of the element's own written after its text,
	// each set off by a space ("with": unitCode, currencyID, schemeID).
	// OneRow: the table's element is also its one row, filled by column
	// cells ("one_row", table: CII's monetary summation).
	Column int
	Rest   int
	// ColumnKey: the cell's column is chosen by this attribute's value
	// ("column_key", cell with "column"): each value as written has a
	// column of its own, from Column on, in order of first appearance in
	// the table, and its header cell is the value (TMX tuv@xml:lang).
	ColumnKey *Value
	With      []*Value
	OneRow    bool
	// Pairs: the table's element is read as names and values, a row for
	// each element with text inside it and each of their attributes
	// ("pairs", table: "path", "parent" (the path with the name of the
	// table's parent element before it) or "local"). RestTable: what a row (or a
	// one_row table) holds that no column cell takes is a table of names
	// and values after the table ("rest_table", row and table).
	Pairs string
	// PairsEmpty: in a "pairs" table an element with no content and no
	// attributes is a row of its name and an empty value ("pairs_empty").
	PairsEmpty bool
	RestTable  *RestTable

	// A "document" rule: the media type handed over, a constant
	// (MediaType) or chosen by an attribute (MediaAttr, MediaMap: a value
	// not in the map, or no attribute, and the rule does not apply).
	// WhenMarkup: the rule applies only when the element's text holds
	// markup; otherwise its fallback paragraph is made.
	MediaType  string
	MediaAttr  *QName
	MediaMap   map[string]string
	WhenMarkup bool
	// Base64: "encoding": "base64", the element's text is base64, decoded
	// before it is handed over (an attachment); with it, MediaAttr may
	// have no map: the attribute's value is the media type as written.
	// NameAttr: "name": {"attr": ...}, the attribute that names the
	// child (a file name).
	Base64   bool
	NameAttr *QName

	// Reads lists the attributes of the element the rule reads.
	Reads []QName
	// Claims lists the value sources read from children.
	Claims []*Value
}

// Match is one entry of "match".
type Match struct {
	Root          QName
	DoctypePublic string
	Attr          []AttrTest
	// Declares: the root element declares this namespace URI, with any
	// prefix or as the default ("declares").
	Declares string
}

// Declarer is a root path that can tell which namespaces its element
// declares.
type Declarer interface {
	Declares(uri string) bool
}

// Profile is a loaded profile.
type Profile struct {
	Name        string
	Title       string
	HeadingBase int
	Matches     []Match
	Rules       []*Rule

	byName map[QName][]*Rule
	wild   []*Rule
	// fixed holds the rule of each name whose rule does not depend on
	// where the element stands (Fixed); wildFixed that of the names no
	// rule names, when the wildcards' does not either.
	fixed     map[QName]*Rule
	wildFixed *Rule
	wildOK    bool
	maxSteps  int
	anchored  bool
	kept      []QName
	tested    []QName
	ofReads   map[QName][]QName
	aliases   map[string]string
	// childAttrs: some value reads an attribute of a child.
	childAttrs bool
}

// ReadsChildAttrs reports whether a rule reads an attribute of a child
// element ({"attr": ..., "child": ...}).
func (p *Profile) ReadsChildAttrs() bool { return p.childAttrs }

// ElementNamespace returns the namespace an element of namespace uri is
// matched in: the target of "namespace_aliases", or uri itself.
func (p *Profile) ElementNamespace(uri string) string {
	if t, ok := p.aliases[uri]; ok {
		return t
	}
	return uri
}

// MaxSteps returns the most steps of any selector.
func (p *Profile) MaxSteps() int { return p.maxSteps }

// Anchored reports whether any selector is anchored at the root.
func (p *Profile) Anchored() bool { return p.anchored }

// KeptAttrs lists the attributes whose values a reader keeps on open
// elements: those that selectors test and those read from ancestors.
func (p *Profile) KeptAttrs() []QName { return p.kept }

// TestedAttrs lists every attribute a selector tests.
func (p *Profile) TestedAttrs() []QName { return p.tested }

// OfReads lists the attributes rules read from an ancestor of this name.
func (p *Profile) OfReads(name QName) []QName { return p.ofReads[name] }

// Lookup returns the rule for the element at index 0 of path, or nil.
func (p *Profile) Lookup(path Path) *Rule {
	cands := p.byName[path.Name(0)]
	i, j := 0, 0
	for i < len(cands) || j < len(p.wild) {
		var r *Rule
		if j >= len(p.wild) || i < len(cands) && before(cands[i], p.wild[j]) {
			r = cands[i]
			i++
		} else {
			r = p.wild[j]
			j++
		}
		if r.Selector.Match(path) && r.applies(path) {
			return r
		}
	}
	return nil
}

// applies reports whether a rule that matched applies: a "document" rule
// whose media type an attribute chooses applies only when the attribute
// has a value in its map.
func (r *Rule) applies(path Path) bool {
	_, ok := r.Media(path)
	return ok
}

// Media returns the media type a "document" rule hands over for the
// element at index 0 of path, and whether the rule applies; other rules
// give ("", true).
func (r *Rule) Media(path Path) (string, bool) {
	if r.MediaAttr == nil {
		return r.MediaType, true
	}
	v, ok := path.Attr(0, *r.MediaAttr)
	if r.MediaMap == nil {
		// An attachment's own media type, as written; none said.
		if v = clean.TrimSpace(v); !ok || v == "" {
			return MediaOctetStream, true
		}
		return v, true
	}
	if !ok {
		return "", false
	}
	t, ok := r.MediaMap[v]
	return t, ok
}

func (r *Rule) mediaTests() int {
	if r.MediaAttr != nil && r.MediaMap != nil {
		return 1
	}
	return 0
}

// before orders rules by precedence: more steps, more tests, later rule.
func before(a, b *Rule) bool {
	if x, y := len(a.Selector.Steps), len(b.Selector.Steps); x != y {
		return x > y
	}
	// A media type chosen by an attribute counts as a test of it.
	if x, y := a.Selector.Tests()+a.mediaTests(), b.Selector.Tests()+b.mediaTests(); x != y {
		return x > y
	}
	return a.Index > b.Index
}

// MatchesRoot reports whether the profile applies to a document whose
// root is root with attributes attrs (index 0 of path) and DOCTYPE public
// identifier doctypePublic.
func (p *Profile) MatchesRoot(path Path, doctypePublic string) bool {
	for _, m := range p.Matches {
		if path.Name(0) != m.Root {
			continue
		}
		if m.DoctypePublic != "" && !strings.HasPrefix(doctypePublic, m.DoctypePublic) {
			continue
		}
		if m.Declares != "" {
			if d, ok := path.(Declarer); !ok || !d.Declares(m.Declares) {
				continue
			}
		}
		st := Step{Name: m.Root, Tests: m.Attr}
		if st.matches(path, 0) {
			return true
		}
	}
	return false
}

// Error is a profile that does not load.
type Error struct {
	Rule int // 1-based, 0 for the profile as a whole
	Msg  string
}

func (e *Error) Error() string {
	if e.Rule > 0 {
		return fmt.Sprintf("profile: rule %d %s", e.Rule, e.Msg)
	}
	return "profile: " + e.Msg
}

var nameRE = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)

type fileJSON struct {
	Profile          string            `json:"profile"`
	Title            string            `json:"title"`
	Format           int               `json:"format"`
	Namespaces       map[string]string `json:"namespaces"`
	DefaultNamespace string            `json:"default_namespace"`
	NamespaceAliases map[string]string `json:"namespace_aliases"`
	Match            []matchJSON       `json:"match"`
	HeadingBase      int               `json:"heading_base"`
	Rules            []json.RawMessage `json:"rules"`
	// Notes are for people (a draft's account of its schema); not read.
	Notes json.RawMessage `json:"notes"`
}

type matchJSON struct {
	Root          string `json:"root"`
	Namespace     string `json:"namespace"`
	DoctypePublic string `json:"doctype_public"`
	Declares      string `json:"declares"`
	Attr          string `json:"attr"`
}

func strict(data []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return err
	}
	if d.More() {
		return errors.New("data after the JSON value")
	}
	return nil
}

// Load reads and validates a profile. builtin refuses "skip" rules.
func Load(r io.Reader, builtin bool) (*Profile, error) {
	data, err := io.ReadAll(io.LimitReader(r, MaxProfileBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > MaxProfileBytes {
		return nil, &Error{Msg: fmt.Sprintf("larger than %d bytes", MaxProfileBytes)}
	}
	var f fileJSON
	if err := strict(data, &f); err != nil {
		return nil, &Error{Msg: err.Error()}
	}
	if f.Format != 1 {
		return nil, &Error{Msg: fmt.Sprintf("\"format\" is %d; this library reads format 1", f.Format)}
	}
	if !nameRE.MatchString(f.Profile) || f.Profile == "none" {
		return nil, &Error{Msg: fmt.Sprintf("\"profile\" %q is not a name of lower-case letters, digits, '.', '_' and '-' (and not \"none\")", f.Profile)}
	}
	for prefix, uri := range f.Namespaces {
		if prefix == "" || prefix == "xml" || prefix == "xmlns" || strings.ContainsAny(prefix, ":/[]@ ") || uri == "" {
			return nil, &Error{Msg: fmt.Sprintf("namespace prefix %q (%q) cannot be declared", prefix, uri)}
		}
	}
	p := &Profile{Name: f.Profile, Title: f.Title, HeadingBase: f.HeadingBase,
		byName: map[QName][]*Rule{}, ofReads: map[QName][]QName{}}
	if len(f.NamespaceAliases) > 64 {
		return nil, &Error{Msg: "more than 64 \"namespace_aliases\""}
	}
	for from, to := range f.NamespaceAliases {
		if from == "" || from == to || from == "http://www.w3.org/XML/1998/namespace" {
			return nil, &Error{Msg: fmt.Sprintf("namespace alias %q -> %q cannot be declared", from, to)}
		}
		if _, chained := f.NamespaceAliases[to]; chained {
			return nil, &Error{Msg: fmt.Sprintf("namespace alias %q -> %q: the target is itself an alias", from, to)}
		}
		if p.aliases == nil {
			p.aliases = map[string]string{}
		}
		p.aliases[from] = to
	}
	if p.HeadingBase == 0 {
		p.HeadingBase = 1
	}
	if p.HeadingBase < 1 || p.HeadingBase > 6 {
		return nil, &Error{Msg: fmt.Sprintf("\"heading_base\" %d is not 1 to 6", f.HeadingBase)}
	}
	if len(f.Match) == 0 {
		return nil, &Error{Msg: "\"match\" is empty"}
	}
	for i, m := range f.Match {
		if m.Root == "" || strings.ContainsAny(m.Root, ":/[]@ ") {
			return nil, &Error{Msg: fmt.Sprintf("match %d: \"root\" %q is not a local name", i+1, m.Root)}
		}
		mm := Match{Root: QName{URI: m.Namespace, Local: m.Root}, DoctypePublic: m.DoctypePublic, Declares: m.Declares}
		if m.Attr != "" {
			st, rest, err := parseStep("*"+m.Attr, f.Namespaces, "")
			if err != nil || rest != "" {
				return nil, &Error{Msg: fmt.Sprintf("match %d: \"attr\" %q: %v", i+1, m.Attr, err)}
			}
			mm.Attr = st.Tests
		}
		p.Matches = append(p.Matches, mm)
	}
	if len(f.Rules) > MaxRules {
		return nil, &Error{Msg: fmt.Sprintf("more than %d rules", MaxRules)}
	}
	kept := map[QName]bool{}
	for i, raw := range f.Rules {
		r, err := compileRule(raw, i, &f, builtin)
		if err != nil {
			return nil, &Error{Rule: i + 1, Msg: err.Error()}
		}
		p.Rules = append(p.Rules, r)
		name, any := r.Selector.LastName()
		if any {
			p.wild = append(p.wild, r)
		} else {
			p.byName[name] = append(p.byName[name], r)
		}
		p.maxSteps = max(p.maxSteps, len(r.Selector.Steps))
		p.anchored = p.anchored || r.Selector.Anchored
		for k, st := range r.Selector.Steps {
			for _, t := range st.Tests {
				p.tested = appendNew(p.tested, t.Name)
				if k < len(r.Selector.Steps)-1 {
					kept[t.Name] = true
				}
			}
		}
		if r.MediaAttr != nil {
			// The lookup's cache tells elements apart by this value.
			p.tested = appendNew(p.tested, *r.MediaAttr)
		}
		for _, v := range r.values() {
			if v.Of != nil {
				kept[v.Attr] = true
				p.ofReads[*v.Of] = appendNew(p.ofReads[*v.Of], v.Attr)
			}
			s := v.Claims()
			if s == nil && v.AttrChild != nil {
				s, p.childAttrs = v.AttrChild, true
			}
			if s != nil {
				p.maxSteps = max(p.maxSteps, len(s.Steps)+1)
				for _, st := range s.Steps[:len(s.Steps)-1] {
					for _, t := range st.Tests {
						kept[t.Name] = true
					}
				}
			}
		}
	}
	for q := range kept {
		p.kept = append(p.kept, q)
	}
	sort.Slice(p.kept, func(i, j int) bool { return p.kept[i].String() < p.kept[j].String() })
	order := func(rs []*Rule) { sort.SliceStable(rs, func(i, j int) bool { return before(rs[i], rs[j]) }) }
	for _, rs := range p.byName {
		order(rs)
	}
	order(p.wild)
	p.fixed = map[QName]*Rule{}
	for name, rs := range p.byName {
		if r, ok := firstFree(rs, p.wild); ok {
			p.fixed[name] = r
		}
	}
	p.wildFixed, p.wildOK = firstFree(nil, p.wild)
	return p, nil
}

// firstFree returns the rule Lookup gives for an element whose candidates
// are cands and wild whatever its ancestors and attributes, when there is
// one: the first in Lookup's order is a rule of one step with no test,
// not anchored, whose media type no attribute chooses, which matches every
// element of its name. With no candidate at all, the answer is nil.
func firstFree(cands, wild []*Rule) (*Rule, bool) {
	var r *Rule
	switch {
	case len(cands) == 0 && len(wild) == 0:
		return nil, true
	case len(wild) == 0 || len(cands) > 0 && before(cands[0], wild[0]):
		r = cands[0]
	default:
		r = wild[0]
	}
	s := r.Selector
	if s.Anchored || len(s.Steps) != 1 || len(s.Steps[0].Tests) != 0 || r.MediaAttr != nil {
		return nil, false
	}
	return r, true
}

// Fixed returns the rule of an element named name, and true, when that
// rule does not depend on where the element stands or on its attributes
// (Lookup would give it for any path whose element has that name); false
// when it may.
func (p *Profile) Fixed(name QName) (*Rule, bool) {
	if r, ok := p.fixed[name]; ok {
		return r, true
	}
	if _, named := p.byName[name]; named {
		return nil, false
	}
	return p.wildFixed, p.wildOK
}

func appendNew(qs []QName, q QName) []QName {
	if slices.Contains(qs, q) {
		return qs
	}
	return append(qs, q)
}

func (r *Rule) values() []*Value {
	var vs []*Value
	for _, v := range []*Value{r.Marker, r.Link, r.Title, r.ID, r.Alt, r.Name, r.Value, r.Anchor} {
		if v != nil {
			vs = append(vs, v)
		}
	}
	for _, kvs := range [][]KV{r.Attrs, r.Mark, r.Extra} {
		for _, kv := range kvs {
			vs = append(vs, kv.Value)
		}
	}
	vs = append(vs, r.With...)
	if r.ColumnKey != nil {
		vs = append(vs, r.ColumnKey)
	}
	vs = append(vs, r.Heading...)
	return append(vs, r.Cells...)
}

var blockKinds = map[string]gofastcore.Kind{
	"paragraph": gofastcore.KindParagraph, "quote": gofastcore.KindQuote, "code": gofastcore.KindCode,
	"caption": gofastcore.KindCaption, "footnote": gofastcore.KindFootnote, "formula": gofastcore.KindFormula,
}

var noteTypes = []string{gofastcore.NoteComment, gofastcore.NoteDeletion, gofastcore.NoteSpeaker, gofastcore.NoteField,
	gofastcore.NoteChoices, gofastcore.NoteAttribute, gofastcore.NoteHeaders, gofastcore.NoteMIMEPreamble, gofastcore.NoteMIMEEpilogue}

var styles = map[string]gofastcore.Style{
	"bold": gofastcore.StyleBold, "italic": gofastcore.StyleItalic, "superscript": gofastcore.StyleSuper,
	"subscript": gofastcore.StyleSub, "code": gofastcore.StyleCode,
}

var fields = []string{"title", "author", "created", "modified", "language", "keyword", "subject", "description", "application", "extra"}

func compileRule(raw json.RawMessage, i int, f *fileJSON, builtin bool) (*Rule, error) {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("not a JSON object: %v", err)
	}
	str := func(key string) (string, error) {
		v, ok := m[key]
		if !ok {
			return "", nil
		}
		var s string
		if err := json.Unmarshal(v, &s); err != nil {
			return "", fmt.Errorf("%q must be a string", key)
		}
		return s, nil
	}
	sel, err := str("match")
	if err != nil {
		return nil, err
	}
	if sel == "" {
		return nil, fmt.Errorf("\"match\" is missing")
	}
	as, err := str("as")
	if err != nil {
		return nil, err
	}
	r := &Rule{Index: i}
	where := fmt.Sprintf("(%q)", sel)
	var ok bool
	if r.As, ok = asNames[as]; !ok {
		return nil, fmt.Errorf("%s: unknown \"as\" %q", where, as)
	}
	if r.Selector, err = ParseSelector(sel, f.Namespaces, f.DefaultNamespace); err != nil {
		return nil, fmt.Errorf("%s: %v", where, err)
	}
	if v, ok := m["review"]; ok {
		var b bool
		if err := json.Unmarshal(v, &b); err != nil {
			return nil, fmt.Errorf("%s: \"review\" must be true or false", where)
		}
		if b {
			return nil, fmt.Errorf("%s: \"review\": true: this is a draft from -draft-profile, not a profile; review each rule and remove its \"review\" mark", where)
		}
		delete(m, "review")
	}
	if v, ok := m["note"]; ok {
		var s string
		if err := json.Unmarshal(v, &s); err != nil {
			return nil, fmt.Errorf("%s: \"note\" must be a string", where)
		}
		delete(m, "note")
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if !allKeys[k] {
			return nil, fmt.Errorf("%s: unknown key %q", where, k)
		}
		if !slices.Contains(allowed[r.As], k) {
			return nil, fmt.Errorf("%s: key %q is not allowed on a %q rule", where, k, as)
		}
	}
	if r.As == AsSkip && builtin {
		return nil, fmt.Errorf("%s: \"skip\" is refused in a built-in profile", where)
	}
	c := compiler{m: m, f: f, where: where}
	kind, err := str("kind")
	if err != nil {
		return nil, err
	}
	switch r.As {
	case AsBlock:
		if r.Kind, ok = blockKinds[kind]; !ok {
			return nil, fmt.Errorf("%s: \"kind\" %q is not one of paragraph, quote, code, caption, footnote, formula", where, kind)
		}
	case AsPart:
		switch kind {
		case "body", "":
			r.PartKind = gofastcore.PartBody
		case "chapter":
			r.PartKind = gofastcore.PartChapter
		default:
			return nil, fmt.Errorf("%s: part \"kind\" %q is not body or chapter", where, kind)
		}
	case AsStored:
		if !slices.Contains(gofastcore.StoredKindNames(), kind) {
			return nil, fmt.Errorf("%s: stored \"kind\" %q is not one of core's stored kinds", where, kind)
		}
		r.StoredKind = kind
	}
	if r.Language, err = str("language"); err != nil {
		return nil, err
	}
	if r.Language != "" && r.Kind != gofastcore.KindCode {
		return nil, fmt.Errorf("%s: \"language\" is for code blocks", where)
	}
	if r.Notation, err = str("notation"); err != nil {
		return nil, err
	}
	if r.Notation != "" {
		if r.Kind != gofastcore.KindFormula {
			return nil, fmt.Errorf("%s: \"notation\" is for formula blocks", where)
		}
		if !slices.Contains([]string{gofastcore.NotationLaTeX, gofastcore.NotationUnicodeMath, gofastcore.NotationPlain}, r.Notation) {
			return nil, fmt.Errorf("%s: \"notation\" %q is not latex, unicodemath or plain", where, r.Notation)
		}
	}
	if r.NoteType, err = str("type"); err != nil {
		return nil, err
	}
	if r.As == AsNote && !slices.Contains(noteTypes, r.NoteType) {
		return nil, fmt.Errorf("%s: note \"type\" %q is not one of core's note types", where, r.NoteType)
	}
	style, err := str("style")
	if err != nil {
		return nil, err
	}
	if style != "" {
		if r.Style, ok = styles[style]; !ok {
			return nil, fmt.Errorf("%s: \"style\" %q is not bold, italic, superscript, subscript or code", where, style)
		}
	}
	if r.Model, err = str("model"); err != nil {
		return nil, err
	}
	switch r.Model {
	case "":
		r.Model = "rows"
	case "rows", "cals":
	default:
		return nil, fmt.Errorf("%s: \"model\" %q is not rows or cals", where, r.Model)
	}
	if r.Field, err = str("field"); err != nil {
		return nil, err
	}
	if r.Key, err = str("key"); err != nil {
		return nil, err
	}
	if r.Join, err = str("join"); err != nil {
		return nil, err
	}
	if v, ok := m["space"]; ok {
		var on bool
		var mode string
		switch {
		case json.Unmarshal(v, &on) == nil:
			if on {
				r.Space = SpaceElement
			}
		case json.Unmarshal(v, &mode) == nil && mode == "always":
			r.Space = SpaceAlways
		default:
			return nil, fmt.Errorf("%s: \"space\" must be true, false or \"always\"", where)
		}
	}
	if r.As == AsMetadata {
		if !slices.Contains(fields, r.Field) {
			return nil, fmt.Errorf("%s: \"field\" %q is not one of %s", where, r.Field, strings.Join(fields, ", "))
		}
		if _, one := m["one_of"]; !one && (r.Field == "extra") != (r.Key != "") {
			return nil, fmt.Errorf("%s: \"key\" goes with \"field\": \"extra\", and only with it", where)
		}
	}
	if r.DuplicateOf, err = str("duplicate_of"); err != nil {
		return nil, err
	}
	if r.DuplicateOf != "" && r.Key == "" {
		return nil, fmt.Errorf("%s: \"duplicate_of\" needs \"key\"", where)
	}
	if r.As != AsMetadata && r.Key != "" && r.DuplicateOf == "" {
		return nil, fmt.Errorf("%s: \"key\" without \"duplicate_of\"", where)
	}
	if r.Key != "" && !validKey(r.Key) {
		return nil, fmt.Errorf("%s: \"key\" %q is empty, too long or has white space", where, r.Key)
	}
	if v, ok := m["out_of_line"]; ok {
		if err := json.Unmarshal(v, &r.OutOfLine); err != nil {
			return nil, fmt.Errorf("%s: \"out_of_line\" must be true or false", where)
		}
	}
	if v, ok := m["split"]; ok {
		if err := json.Unmarshal(v, &r.Split); err != nil {
			return nil, fmt.Errorf("%s: \"split\" must be true or false", where)
		}
		if r.Split && r.OutOfLine {
			return nil, fmt.Errorf("%s: \"split\" and \"out_of_line\" are two ways to read one element; a rule has one", where)
		}
	}
	if v, ok := m["listed"]; ok {
		if err := json.Unmarshal(v, &r.Listed); err != nil {
			return nil, fmt.Errorf("%s: \"listed\" must be true or false", where)
		}
	}
	if r.OneOf, err = str("one_of"); err != nil {
		return nil, err
	}
	if r.OneOf != "" && (r.Field != "author" || r.Key == "") {
		return nil, fmt.Errorf("%s: \"one_of\" is for an author, with a \"key\" for the other forms of the name", where)
	}
	if v, ok := m["also_heading"]; ok {
		if err := json.Unmarshal(v, &r.AlsoHeading); err != nil || r.AlsoHeading < 1 || r.AlsoHeading > 6 {
			return nil, fmt.Errorf("%s: \"also_heading\" must be a level 1 to 6", where)
		}
		if r.Field != "title" {
			return nil, fmt.Errorf("%s: \"also_heading\" is for the title", where)
		}
	}
	if v, ok := m["level"]; ok {
		if err := c.level(v, &r.Level); err != nil {
			return nil, err
		}
	} else if r.As == AsHeading {
		return nil, fmt.Errorf("%s: a heading needs \"level\"", where)
	}
	if r.Ordered, err = c.test("ordered"); err != nil {
		return nil, err
	}
	if r.As == AsTable || r.As == AsSection {
		key := "header"
		if r.As == AsSection {
			// "table_header": the section is also a table (XLIFF 2's
			// file, whose units have no body element around them).
			key = "table_header"
		}
		if v, ok := m[key]; ok {
			r.SectionTable = r.As == AsSection
			if err := json.Unmarshal(v, &r.HeaderText); err != nil || len(r.HeaderText) == 0 || len(r.HeaderText) > MaxCells {
				return nil, fmt.Errorf("%s: a table's \"header\" is a list of 1 to %d strings", where, MaxCells)
			}
			for _, h := range r.HeaderText {
				if len(h) > MaxHeaderBytes || !utf8.ValidString(h) {
					return nil, fmt.Errorf("%s: \"header\" text %q is longer than %d bytes or not UTF-8", where, h, MaxHeaderBytes)
				}
			}
		}
	} else if r.Header, err = c.test("header"); err != nil {
		return nil, err
	}
	if v, ok := m["cells"]; ok {
		var raws []json.RawMessage
		if err := json.Unmarshal(v, &raws); err != nil || len(raws) == 0 || len(raws) > MaxCells {
			return nil, fmt.Errorf("%s: \"cells\" is a list of 1 to %d value sources", where, MaxCells)
		}
		for _, raw := range raws {
			cv, err := c.value("cells", raw)
			if err != nil {
				return nil, err
			}
			if cv.IsLiteral || cv.Claims() != nil || cv.Codepoint || cv.Of != nil && cv.AttrChild != nil {
				return nil, fmt.Errorf("%s: a cell of \"cells\" is an attribute of the row's element, {\"attr\": \"name\"}, of a child, {\"attr\": \"name\", \"child\": \"selector\"}, or of an ancestor, {\"attr\": \"name\", \"of\": \"name\"}", where)
			}
			r.Cells = append(r.Cells, cv)
		}
	}
	if slices.ContainsFunc(r.Cells, func(v *Value) bool { return v.AttrChild != nil }) {
		if _, ok := m["rest"]; !ok {
			return nil, fmt.Errorf("%s: a cell read from a child's attribute needs \"rest\": the row stays open for its children", where)
		}
	}
	for _, x := range []struct {
		key string
		dst **QName
	}{{"colspan", &r.Colspan}, {"rowspan", &r.Rowspan}} {
		s, err := str(x.key)
		if err != nil {
			return nil, err
		}
		if s != "" {
			q, err := ResolveName(s, f.Namespaces, "")
			if err != nil {
				return nil, fmt.Errorf("%s: %q: %v", where, x.key, err)
			}
			*x.dst = &q
		}
	}
	for _, x := range []struct {
		key string
		dst *int
	}{{"column", &r.Column}, {"rest", &r.Rest}} {
		if v, ok := m[x.key]; ok {
			if err := json.Unmarshal(v, x.dst); err != nil || *x.dst < 1 || *x.dst > MaxCells {
				return nil, fmt.Errorf("%s: %q is a column number, 1 to %d", where, x.key, MaxCells)
			}
		}
	}
	if v, ok := m["column_key"]; ok {
		kv, err := c.value("column_key", v)
		if err != nil {
			return nil, err
		}
		if kv.IsLiteral || kv.Attr.Local == "" || kv.Of != nil || kv.Claims() != nil || kv.AttrChild != nil || kv.Codepoint {
			return nil, fmt.Errorf("%s: \"column_key\" is an attribute of the element's own, {\"attr\": \"name\"}", where)
		}
		if r.Column == 0 {
			return nil, fmt.Errorf("%s: \"column_key\" goes with \"column\", the first keyed column", where)
		}
		r.ColumnKey = kv
	}
	if r.Column > 0 && (r.Colspan != nil || r.Rowspan != nil) {
		return nil, fmt.Errorf("%s: a cell with \"column\" has no span", where)
	}
	if v, ok := m["one_row"]; ok {
		if err := json.Unmarshal(v, &r.OneRow); err != nil {
			return nil, fmt.Errorf("%s: \"one_row\" must be true or false", where)
		}
		if r.OneRow && r.Model == "cals" {
			return nil, fmt.Errorf("%s: \"one_row\" is for the rows model", where)
		}
	}
	if r.As == AsTable && r.Rest > 0 && !r.OneRow {
		return nil, fmt.Errorf("%s: a table's \"rest\" goes with \"one_row\"", where)
	}
	if v, ok := m["pairs_empty"]; ok {
		if err := json.Unmarshal(v, &r.PairsEmpty); err != nil {
			return nil, fmt.Errorf("%s: \"pairs_empty\" is true or false", where)
		}
		if _, ok := m["pairs"]; !ok {
			return nil, fmt.Errorf("%s: \"pairs_empty\" goes with \"pairs\"", where)
		}
	}
	if v, ok := m["pairs"]; ok {
		if err := json.Unmarshal(v, &r.Pairs); err != nil || r.Pairs != "path" && r.Pairs != "local" && r.Pairs != "parent" {
			return nil, fmt.Errorf("%s: \"pairs\" is \"path\", \"parent\" or \"local\"", where)
		}
		if r.OneRow || r.Rest > 0 || r.Model == "cals" {
			return nil, fmt.Errorf("%s: a \"pairs\" table has no \"one_row\", \"rest\" or \"cals\" model", where)
		}
	}
	if v, ok := m["rest_table"]; ok {
		rt := &RestTable{}
		if err := strict(v, rt); err != nil || rt.Names != "path" && rt.Names != "local" {
			return nil, fmt.Errorf("%s: \"rest_table\" is {\"names\": \"path\" or \"local\", \"id\": column, \"header\": [...]}", where)
		}
		if rt.ID < 0 || rt.ID > MaxCells || len(rt.Header) > MaxCells {
			return nil, fmt.Errorf("%s: \"rest_table\": \"id\" is a column number, 1 to %d; \"header\" at most %d strings", where, MaxCells, MaxCells)
		}
		for _, h := range rt.Header {
			if len(h) > MaxHeaderBytes || !utf8.ValidString(h) {
				return nil, fmt.Errorf("%s: \"header\" text %q is longer than %d bytes or not UTF-8", where, h, MaxHeaderBytes)
			}
		}
		if r.Rest > 0 || r.As == AsTable && !r.OneRow {
			return nil, fmt.Errorf("%s: \"rest_table\" is on a row or a \"one_row\" table, without \"rest\"", where)
		}
		r.RestTable = rt
	}
	if v, ok := m["with"]; ok {
		var raws []json.RawMessage
		if err := json.Unmarshal(v, &raws); err != nil || len(raws) == 0 || len(raws) > 8 {
			return nil, fmt.Errorf("%s: \"with\" is a list of 1 to 8 value sources", where)
		}
		for _, raw := range raws {
			wv, err := c.value("with", raw)
			if err != nil {
				return nil, err
			}
			if wv.IsLiteral || wv.Attr.Local == "" || wv.Of != nil || wv.Claims() != nil || wv.AttrChild != nil || wv.Codepoint {
				return nil, fmt.Errorf("%s: an entry of \"with\" is an attribute of the element's own, {\"attr\": \"name\"}", where)
			}
			r.With = append(r.With, wv)
		}
	}
	if v, ok := m["display"]; ok {
		var d struct {
			Attr   string   `json:"attr"`
			In     []string `json:"in"`
			Reason string   `json:"reason"`
		}
		if err := strict(v, &d); err != nil {
			return nil, fmt.Errorf("%s: \"display\": %v", where, err)
		}
		q, err := ResolveName(d.Attr, f.Namespaces, "")
		if err != nil || len(d.In) == 0 {
			return nil, fmt.Errorf("%s: \"display\" needs \"attr\" and \"in\"", where)
		}
		r.Display = &Display{Attr: q, In: d.In}
		switch d.Reason {
		case "hidden":
			r.Display.Reason = gofastcore.DisplayHidden
		case "no_ink":
			r.Display.Reason = gofastcore.DisplayNoInk
		default:
			return nil, fmt.Errorf("%s: \"display\" reason %q is not hidden or no_ink", where, d.Reason)
		}
	}
	for _, x := range []struct {
		key string
		dst **Value
	}{{"marker", &r.Marker}, {"link", &r.Link}, {"title", &r.Title}, {"id", &r.ID}, {"alt", &r.Alt},
		{"name", &r.Name}, {"value", &r.Value}, {"anchor", &r.Anchor}} {
		if v, ok := m[x.key]; ok {
			if *x.dst, err = c.value(x.key, v); err != nil {
				return nil, err
			}
		}
	}
	if v, ok := m["heading"]; ok {
		if string(v) == `"anchor"` {
			// The section's anchor, read from a child, is its heading.
			if r.Anchor == nil || r.Anchor.Child == nil {
				return nil, fmt.Errorf("%s: \"heading\": \"anchor\" needs an \"anchor\" read from a child", where)
			}
			r.HeadingAnchor = true
		} else if r.Heading, err = c.sectionHeading(where, v); err != nil {
			return nil, err
		}
	}
	if r.As == AsInline && r.Value != nil && (r.Value.IsLiteral || r.Value.Attr.Local == "" || r.Value.Of != nil || r.Value.AttrChild != nil) {
		return nil, fmt.Errorf("%s: an inline's \"value\" is an attribute of its own element", where)
	}
	if r.Title != nil && r.Link == nil {
		return nil, fmt.Errorf("%s: \"title\" is the title of a link and needs \"link\"", where)
	}
	if r.Value != nil && r.As == AsNote && r.NoteType != gofastcore.NoteAttribute && r.Value.Attr.Local != "" {
		return nil, fmt.Errorf("%s: a note whose text is an attribute is of type attribute", where)
	}
	for _, x := range []struct {
		key string
		dst *[]KV
	}{{"attrs", &r.Attrs}, {"mark", &r.Mark}, {"extra", &r.Extra}} {
		if v, ok := m[x.key]; ok {
			if *x.dst, err = c.kvs(x.key, v); err != nil {
				return nil, err
			}
		}
	}
	// A code block's language is core's Block.Language: "language", or
	// "attrs" {"language": ...} on the code rule itself, and nowhere else.
	if slices.ContainsFunc(r.Mark, func(kv KV) bool { return kv.Key == "language" }) {
		return nil, fmt.Errorf("%s: \"mark\": key \"language\" is a code block's own (\"language\" or \"attrs\" on a code rule)", where)
	}
	if slices.ContainsFunc(r.Attrs, func(kv KV) bool { return kv.Key == "language" }) && (r.As != AsBlock || r.Kind != gofastcore.KindCode) {
		return nil, fmt.Errorf("%s: \"attrs\": key \"language\" is for code blocks", where)
	}
	if r.As == AsDocument {
		if err := c.document(r); err != nil {
			return nil, err
		}
	}
	r.reads()
	return r, nil
}

// document reads the keys of a "document" rule: "media_type", a media
// type or {"attr": name, "map": {value: media type}}, and "when".
func (c *compiler) document(r *Rule) error {
	media := func(s string) error {
		if s != MediaHTML && s != MediaXHTML {
			return fmt.Errorf("%s: \"media_type\" %q is not %s or %s", c.where, s, MediaHTML, MediaXHTML)
		}
		return nil
	}
	if e, ok := c.m["encoding"]; ok {
		var s string
		if json.Unmarshal(e, &s) != nil || s != "base64" {
			return fmt.Errorf("%s: \"encoding\" must be \"base64\"", c.where)
		}
		r.Base64 = true
		if _, ok := c.m["when"]; ok {
			return fmt.Errorf("%s: \"when\" is not for \"encoding\"", c.where)
		}
	}
	if n, ok := c.m["name"]; ok {
		var a struct {
			Attr string `json:"attr"`
		}
		if err := strict(n, &a); err != nil || a.Attr == "" {
			return fmt.Errorf("%s: \"name\" must be {\"attr\": name}", c.where)
		}
		q, err := ResolveName(a.Attr, c.f.Namespaces, "")
		if err != nil {
			return fmt.Errorf("%s: \"name\": %v", c.where, err)
		}
		r.NameAttr = &q
	}
	v, ok := c.m["media_type"]
	if !ok {
		return fmt.Errorf("%s: a \"document\" rule needs \"media_type\"", c.where)
	}
	if r.Base64 {
		// An attachment: its media type as the file writes it.
		var a struct {
			Attr string `json:"attr"`
		}
		if err := strict(v, &a); err != nil || a.Attr == "" {
			return fmt.Errorf("%s: with \"encoding\", \"media_type\" must be {\"attr\": name}", c.where)
		}
		q, err := ResolveName(a.Attr, c.f.Namespaces, "")
		if err != nil {
			return fmt.Errorf("%s: \"media_type\": %v", c.where, err)
		}
		r.MediaAttr = &q
		return nil
	}
	if json.Unmarshal(v, &r.MediaType) == nil {
		if err := media(r.MediaType); err != nil {
			return err
		}
	} else {
		var a struct {
			Attr string            `json:"attr"`
			Map  map[string]string `json:"map"`
		}
		if err := strict(v, &a); err != nil {
			return fmt.Errorf("%s: \"media_type\" must be a media type or {\"attr\", \"map\"}: %v", c.where, err)
		}
		q, err := ResolveName(a.Attr, c.f.Namespaces, "")
		if err != nil || len(a.Map) == 0 || len(a.Map) > 64 {
			return fmt.Errorf("%s: \"media_type\" needs \"attr\" and a \"map\" of 1 to 64 entries", c.where)
		}
		for _, t := range a.Map {
			if err := media(t); err != nil {
				return err
			}
		}
		r.MediaAttr, r.MediaMap = &q, a.Map
	}
	if w, ok := c.m["when"]; ok {
		var s string
		if json.Unmarshal(w, &s) != nil || s != "markup" {
			return fmt.Errorf("%s: \"when\" must be \"markup\"", c.where)
		}
		r.WhenMarkup = true
	}
	return nil
}

func validKey(k string) bool {
	return k != "" && len(k) <= 64 && !strings.ContainsAny(k, " \t\n\r")
}

// reads lists what the rule reads of its own element.
func (r *Rule) reads() {
	add := func(q QName) { r.Reads = appendNew(r.Reads, q) }
	for _, t := range r.Selector.Steps[len(r.Selector.Steps)-1].Tests {
		add(t.Name)
	}
	for _, v := range r.values() {
		if v.Attr.Local != "" && v.Of == nil && v.AttrChild == nil {
			add(v.Attr)
		}
		if v.Claims() != nil {
			r.Claims = append(r.Claims, v)
		}
	}
	for _, t := range []*Test{r.Ordered, r.Header} {
		if t != nil && t.Attr != nil {
			add(*t.Attr)
		}
	}
	for _, q := range []*QName{r.Colspan, r.Rowspan} {
		if q != nil {
			add(*q)
		}
	}
	if r.Display != nil {
		add(r.Display.Attr)
	}
	if r.MediaAttr != nil {
		add(*r.MediaAttr)
	}
	if r.NameAttr != nil {
		add(*r.NameAttr)
	}
	if r.Level.Attr != nil {
		add(*r.Level.Attr)
	}
}

type compiler struct {
	m     map[string]json.RawMessage
	f     *fileJSON
	where string
}

func (c *compiler) level(v json.RawMessage, l *Level) error {
	var n int
	if json.Unmarshal(v, &n) == nil {
		if n < 1 || n > 99 {
			return fmt.Errorf("%s: \"level\" %d is not 1 to 99", c.where, n)
		}
		l.Fixed = n
		return nil
	}
	var s string
	if json.Unmarshal(v, &s) == nil {
		if s != "nesting" {
			return fmt.Errorf("%s: \"level\" %q is not a number, \"nesting\" or an attribute", c.where, s)
		}
		l.Nesting = true
		return nil
	}
	var a struct {
		Attr string `json:"attr"`
	}
	if err := strict(v, &a); err != nil {
		return fmt.Errorf("%s: \"level\": %v", c.where, err)
	}
	q, err := ResolveName(a.Attr, c.f.Namespaces, "")
	if err != nil {
		return fmt.Errorf("%s: \"level\": %v", c.where, err)
	}
	l.Attr = &q
	return nil
}

func (c *compiler) test(key string) (*Test, error) {
	v, ok := c.m[key]
	if !ok {
		return nil, nil
	}
	var b bool
	if json.Unmarshal(v, &b) == nil {
		return &Test{Const: b}, nil
	}
	var a struct {
		Attr string   `json:"attr"`
		In   []string `json:"in"`
	}
	if err := strict(v, &a); err != nil {
		return nil, fmt.Errorf("%s: %q must be true, false or {\"attr\", \"in\"}: %v", c.where, key, err)
	}
	q, err := ResolveName(a.Attr, c.f.Namespaces, "")
	if err != nil || len(a.In) == 0 {
		return nil, fmt.Errorf("%s: %q needs \"attr\" and \"in\"", c.where, key)
	}
	return &Test{Attr: &q, In: a.In}, nil
}

func (c *compiler) value(key string, v json.RawMessage) (*Value, error) {
	var s string
	if json.Unmarshal(v, &s) == nil {
		return &Value{Literal: s, IsLiteral: true}, nil
	}
	var o struct {
		Attr      string `json:"attr"`
		Of        string `json:"of"`
		Child     string `json:"child"`
		Structure string `json:"structure"`
		Codepoint string `json:"codepoint"`
		AnchorOf  string `json:"anchor_of"`
	}
	if err := strict(v, &o); err != nil {
		return nil, fmt.Errorf("%s: %q is not a value source: %v", c.where, key, err)
	}
	if o.AnchorOf != "" {
		if key != "anchor" || o.Attr != "" || o.Of != "" || o.Child != "" || o.Structure != "" || o.Codepoint != "" {
			return nil, fmt.Errorf("%s: %q: \"anchor_of\" stands alone, in \"anchor\" only", c.where, key)
		}
		q, err := ResolveName(o.AnchorOf, c.f.Namespaces, c.f.DefaultNamespace)
		if err != nil {
			return nil, fmt.Errorf("%s: %q: \"anchor_of\": %v", c.where, key, err)
		}
		return &Value{AnchorOf: &q}, nil
	}
	if o.Codepoint != "" {
		// The character a code point names: of the element's own
		// attribute only.
		if o.Codepoint != "hex" || o.Attr == "" || o.Of != "" || o.Child != "" || o.Structure != "" {
			return nil, fmt.Errorf("%s: %q: \"codepoint\" is \"hex\", with \"attr\" alone", c.where, key)
		}
		q, err := ResolveName(o.Attr, c.f.Namespaces, "")
		if err != nil {
			return nil, fmt.Errorf("%s: %q: %v", c.where, key, err)
		}
		return &Value{Attr: q, Codepoint: true}, nil
	}
	n := 0
	for _, s := range []string{o.Attr, o.Child, o.Structure} {
		if s != "" {
			n++
		}
	}
	val := &Value{}
	var err error
	if o.Attr != "" && o.Child != "" && o.Of == "" && o.Structure == "" {
		// The attribute of a child.
		if val.Attr, err = ResolveName(o.Attr, c.f.Namespaces, ""); err != nil {
			return nil, fmt.Errorf("%s: %q: %v", c.where, key, err)
		}
		if val.AttrChild, err = c.relative(key, o.Child); err != nil {
			return nil, err
		}
		return val, nil
	}
	if n != 1 || o.Of != "" && o.Attr == "" {
		return nil, fmt.Errorf("%s: %q needs exactly one of \"attr\" (with \"of\" or \"child\" optionally), \"child\", \"structure\"", c.where, key)
	}
	switch {
	case o.Attr != "":
		if val.Attr, err = ResolveName(o.Attr, c.f.Namespaces, ""); err != nil {
			return nil, fmt.Errorf("%s: %q: %v", c.where, key, err)
		}
		if o.Of != "" {
			q, err := ResolveName(o.Of, c.f.Namespaces, c.f.DefaultNamespace)
			if err != nil {
				return nil, fmt.Errorf("%s: %q: \"of\": %v", c.where, key, err)
			}
			val.Of = &q
		}
	case o.Child != "":
		if val.Child, err = c.relative(key, o.Child); err != nil {
			return nil, err
		}
	default:
		if val.Structure, err = c.relative(key, o.Structure); err != nil {
			return nil, err
		}
	}
	return val, nil
}

func (c *compiler) relative(key, s string) (*Selector, error) {
	sel, err := ParseSelector(s, c.f.Namespaces, c.f.DefaultNamespace)
	if err != nil {
		return nil, fmt.Errorf("%s: %q: %v", c.where, key, err)
	}
	if sel.Anchored {
		return nil, fmt.Errorf("%s: %q: a child selector cannot start with /", c.where, key)
	}
	return sel, nil
}

func (c *compiler) kvs(key string, v json.RawMessage) ([]KV, error) {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(v, &m); err != nil {
		return nil, fmt.Errorf("%s: %q must be an object of keys and value sources", c.where, key)
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var out []KV
	for _, k := range keys {
		if !validKey(k) {
			return nil, fmt.Errorf("%s: %q: key %q is empty, too long or has white space", c.where, key, k)
		}
		if key != "extra" && (k == gofastcore.AttrStored || k == gofastcore.AttrNoteType || k == gofastcore.AttrRole) {
			return nil, fmt.Errorf("%s: %q: key %q is core's, with a closed set of values", c.where, key, k)
		}
		val, err := c.value(key+"."+k, m[k])
		if err != nil {
			return nil, err
		}
		out = append(out, KV{Key: k, Value: val})
	}
	return out, nil
}

// sectionHeading reads a section's "heading": one value source, or a list
// of 1 to 4, each an attribute of the section's own element; the first
// that is present and not empty gives the heading.
func (c *compiler) sectionHeading(where string, raw json.RawMessage) ([]*Value, error) {
	var raws []json.RawMessage
	if len(raw) > 0 && raw[0] == '[' {
		if err := json.Unmarshal(raw, &raws); err != nil || len(raws) == 0 || len(raws) > 4 {
			return nil, fmt.Errorf("%s: a section's \"heading\" is a value source or a list of 1 to 4", where)
		}
	} else {
		raws = []json.RawMessage{raw}
	}
	var vs []*Value
	for _, x := range raws {
		v, err := c.value("heading", x)
		if err != nil {
			return nil, err
		}
		if v.IsLiteral || v.Attr.Local == "" || v.Of != nil || v.Claims() != nil || v.AttrChild != nil || v.Codepoint {
			return nil, fmt.Errorf("%s: a section's \"heading\" is an attribute of its own element, {\"attr\": \"name\"}", where)
		}
		vs = append(vs, v)
	}
	return vs, nil
}

// RestTable is a "rest_table": the rows of names and values a row holds
// beyond its column cells, written as a table after the table. Names:
// "path" (relative to the row's element) or "local". ID: a column of the
// row whose text is the first cell of each of its rows (the line's id),
// 0 for none. Header: the table's header row, the profile's text.
type RestTable struct {
	Names  string   `json:"names"`
	ID     int      `json:"id"`
	Header []string `json:"header"`
}
