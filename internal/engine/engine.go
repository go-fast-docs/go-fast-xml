// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

// Package engine reads a document with a profile (PROFILE_FORMAT.md): it
// consumes the element events of package xmlread, as the generic reader
// does, and makes the blocks the profile's rules say. Elements with no
// rule are read generically and counted.
package engine

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/blocktext"
	"github.com/go-fast-docs/go-fast-core/clean"
	"github.com/go-fast-docs/go-fast-core/xmlscan"
	"github.com/go-fast-docs/go-fast-xml/internal/generic"
	"github.com/go-fast-docs/go-fast-xml/internal/profile"
	"github.com/go-fast-docs/go-fast-xml/internal/xmlread"
)

// Fixed bounds. What they cut is reported with limit.exceeded.
const (
	// MaxTableColumns bounds the columns of a table.
	MaxTableColumns = 1024
	// MaxRowSpan bounds how many rows one cell spans.
	MaxRowSpan = 65535
	// MaxNamesCounted bounds the distinct names counted in the
	// xml.unmapped_* warnings; the rest are counted together.
	MaxNamesCounted = 1000
	// MaxParts bounds the parts a profile's part rules start.
	MaxParts = 100000
)

// Keys of Block.Attrs the engine writes.
const (
	// AttrAnchorParent is the identifier of the nearest enclosing element
	// a rule names with "anchor", on a block with no identifier of its own.
	AttrAnchorParent = "anchor_parent"
	// AttrHeaderSource is "profile" on a table whose header row is the
	// profile's fixed text.
	AttrHeaderSource = "header_source"
)

// Options are the engine's settings.
type Options struct {
	Spans bool
	// NoImages: an image rule gives no image block, and the image's
	// alternative text (the rule's "alt") is a note of type attribute
	// where the image stood (altNotes): core's ImagesNone.
	NoImages bool
	// Child hands over the content of a "document" rule's element; it
	// returns the document to list in Children and whether it was
	// extracted. Without it the content is kept as a paragraph. owned
	// says data was made for the child alone and nothing writes into it
	// again (a decoded attachment), so that it can be handed over with
	// gofastcore.OwnedBytes.
	Child func(name, mediaType string, data []byte, owned bool) (*gofastcore.Document, bool)
	// Raw returns the bytes of the file from start to end, for XHTML
	// content; nil when the file is not UTF-8 (the content is then
	// written from the decoded text).
	Raw func(start, end int64) []byte
	// MaxChildren bounds the documents handed over.
	MaxChildren int
	// PartWanted reports whether the part of that number is in the
	// output; the content of document rules in other parts is not handed
	// over.
	PartWanted func(number int) bool
}

type role uint8

const (
	roleContainer role = iota
	roleSink
	roleInline
	roleSkip
	roleDoc // inside a "document" rule's element
)

type sinkKind uint8

const (
	skBlock   sinkKind = iota // paragraph-like: nested blocks are lines
	skHeading                 // heading or label: nested blocks unwrapped
	skItem
	skCell
	skCapture
	skStray
)

type structLevel struct{ open, items bool }

type sink struct {
	// gen counts the sink's uses: a frame holding a sink that has since
	// been finished and reused for another block sees another gen.
	gen  uint64
	kind sinkKind
	b    generic.Builder
	// id names this use of the sink, for the blocks that follow its
	// block (see follow).
	id      uint64
	opened  int // spans opened in the block's text, bounded
	after   []gofastcore.Block
	marker  string
	start   int64
	end     int64
	pieces  int
	pieceAt int64
	done    bool // an item has its text
	fresh   bool // a line was just started (an item's marker written)
	auto    bool // the marker is an ordered list's number, not from the file
	// owed: the number an ordered list generated for the item whose line
	// was just started in this text (an item read as a line of a
	// paragraph or a cell), with the space after it. It is written before
	// the first text of the line (flushOwed), unless that is the item's
	// own label: the file's label numbers the item, and the generated
	// number gives way to it, as it does for an item with a block of its
	// own (auto).
	owed     string
	verbatim bool // white space kept as written (code)
	restart  bool // a part broke the block: the next text starts a block
	// structure captures
	structure bool
	sb        []byte
	sbCounts  clean.Counts // what cleaning counted in sb's quoted text
	levels    []structLevel
	cut       bool
	href      string // a cell's first link
}

func (s *sink) reset(kind sinkKind, start int64) {
	s.gen++
	s.kind, s.start, s.end, s.pieces, s.pieceAt, s.done, s.restart = kind, start, start, 0, start, false, false
	s.b.Reset()
	s.opened, s.after, s.marker = 0, nil, ""
	s.structure, s.sb, s.sbCounts, s.levels, s.cut, s.href = false, s.sb[:0], clean.Counts{}, s.levels[:0], false, ""
	s.fresh, s.auto, s.verbatim, s.owed = false, false, false, ""
}

// flushOwed writes the generated number owed to the line just started in
// s, before what is written next.
func (e *Engine) flushOwed(s *sink) {
	if s != nil && s.owed != "" {
		m := s.owed
		s.owed = ""
		s.b.Append([]byte(m), false)
	}
}

type blockRef struct {
	part *gofastcore.Part
	i    int
}

func (r blockRef) ok() bool { return r.part != nil }

func (r blockRef) get() *gofastcore.Block { return &r.part.Blocks[r.i] }

// kv is a key and its value; src names the attribute the value was read
// from (the key when it was not read from one).
type kv struct{ k, v, src string }

// source names the attribute a value is read from, as an attribute note
// names it: the attribute's name (xml:lang with its prefix), or key when
// the value is a literal or read from a child.
func source(v *profile.Value, key string) string {
	if v == nil || v.IsLiteral || v.Child != nil || v.Structure != nil || v.AttrChild != nil || v.Codepoint || v.Attr.Local == "" {
		return key
	}
	if v.Attr.URI == xmlscan.XMLNamespace {
		return "xml:" + v.Attr.Local
	}
	return v.Attr.Local
}

type slot struct {
	v      *profile.Value
	key    string
	use    useKind
	filled bool
	col    int // useCell: the row's column
}

type useKind uint8

const (
	useAttr  useKind = iota // the element's own block
	useFirst                // the first block made inside a container
	useMark
	useExtra
	useMarker
	useAlt
	useID
	useName
	useValue
	useLink
	useTitle
	useAnchor
	useCell // a row's cell read from a child's attribute
)

type held struct {
	block gofastcore.Block
	dupOf string
	key   string
}

type frame struct {
	name  profile.QName
	qname string
	rule  *profile.Rule
	role  role
	start int64
	kept  []xmlread.Attr
	// keptClean: the values of kept that cleaning changed, cleaned: an
	// attribute read by rules of elements inside this one is one text.
	keptClean map[profile.QName]string
	sink      *sink
	prevCur   *sink
	// suspended: a part, table, image or "split" element met inside an
	// open block, which it ended; resume is that block's sink, resumed
	// when the element ends.
	suspended bool
	// outOfLine: an out_of_line rule's element read beside an open block,
	// whose waiting label it does not take; resume is that block's sink.
	outOfLine bool
	resume    *sink
	// inNote: a table read inside a note, whose text it joins as lines
	// (rule 8); resume is the note's sink.
	inNote bool
	// scoped: the element's blocks follow another block (see follow);
	// it pushed that block's id on Engine.scopes.
	scoped bool
	// labelFresh: a label read inline at the start of a line.
	labelFresh bool
	// named: an author was read in the element (profile.Rule.OneOf).
	named bool

	sections int
	quotes   int
	ld       int
	inItem   bool
	ordered  bool
	counter  int

	marks, anchors int
	display        gofastcore.Display

	slots      []slot
	capture    *slot // this element is captured for a slot of frame captureOf
	captureOf  int
	structRoot bool

	table *table
	owner *table // the table of a row or cell
	cell  bool
	col   int    // a column cell's column, 0-based (-1: past the bound)
	cals  string // the element of the CALS model this is

	partAt *gofastcore.Part
	idxAt  int

	first    blockRef
	firstSet []kv
	own      []kv
	// lits: the literal values an inline's rule gives (a profile's
	// marker such as "db.element": "xref"), given as element_data.
	lits []kv
	// textAt: where an inline's text starts in its sink's text.
	textAt    int
	anchor    string
	ref       blockRef
	held      *held
	dup       *held
	lastChild string
	lastRef   blockRef

	span    *sink
	spanGen uint64 // span.gen when the inline began
	// spanH is the span of the inline's style and link in span's text,
	// open while spanOn.
	spanH   blocktext.Span
	spanOn  bool
	href    string
	title   string
	valAttr string
	// spaced: the sink of an inline "space" rule's element. When the
	// element ends, a space is owed after it: written at once when the
	// rule says "always" (spaceAlways), else when an element starts next
	// (Engine.owe).
	spaced      *sink
	spaceAlways bool
	// broken: the sink a block, list or item was read into as lines; a
	// line break is owed after the element ends, written before the next
	// text (none at the block's end: white space there is dropped).
	broken *sink
	// tokens: the token sets of the element's values that rules tested.
	tokens map[profile.QName]map[string]bool

	val string
	// hasVal: val has been read. rest: a row's sink for its "rest" column.
	// isDoc: the element of a "document" rule. pair: see below. The four
	// are declared together so that they take one word of the frame, not
	// one each.
	hasVal, rest, isDoc, pair bool
	// with: the values of the rule's "with" attributes, written after the
	// element's text when it ends.
	with []string
	part *gofastcore.Part

	// kids: the children that came from this section; secFirst and
	// secHead: its first block and first heading.
	kids              []int
	secFirst, secHead blockRef
	// waiting: the values a section read for its first block or its
	// anchor, kept to be written as blocks of their own if it ends with
	// none (profiles with a "document" rule). capRule: the rule of an
	// element read for a value, for the block it would have been.
	waiting []waitVal
	capRule *profile.Rule

	// pair: the element is read as a name and value of the "pairs" table
	// or "rest_table" at frame index pairAt, named pairName; pairAttrs:
	// its attributes, rows after its value; tagEnd: the end of its start
	// tag. pt: on the frame of the scope itself, where its rows go.
	pairAt    int
	pairName  string
	pairAttrs []kv
	// pairMeta: the created or modified rule of a pair element whose
	// date is its text (pairDate).
	pairMeta *profile.Rule
	tagEnd   int64
	pt       *pairTarget
}

// waitVal is a value a section waits to place: read from the attribute
// attr of the element at start..end, or (attr empty) from the element
// whose rule is rule.
type waitVal struct {
	text, attr, path string
	rule             *profile.Rule
	start, end       int64
}

type mark struct {
	k, v  string
	depth int
}

type anchorAt struct {
	v     string
	depth int
}

type labelAt struct {
	text  string
	depth int
	start int64
	end   int64
	// id is the label's sink's: the notes in the label follow the block
	// the label marks.
	id uint64
}

// Engine is the profile consumer. It implements xmlread.Handler.
type Engine struct {
	// notes is the room attrNotes makes the notes of one element in.
	notes []gofastcore.Block
	p     *profile.Profile
	out   *generic.Out
	opts  Options
	// Blocks that follow another block (core's rule 8, and a note after
	// the paragraph it stands in): see follow and order.
	nextID  uint64
	scopes  []uint64
	follows []followRec
	waitFor map[uint64][]int
	// Meta collects the metadata the rules give.
	Meta gofastcore.Metadata
	// extra collects the values of each Metadata.Extra key, joined as
	// they come and written to Meta.Extra once, at Finish.
	extra map[string]*strings.Builder
	// extraFrom has the values of extra cleaning counted something in
	// (see ExtraCounts).
	extraFrom map[string][]string

	parts  []*gofastcore.Part
	stored *gofastcore.Part
	usedBy bool // the first part was started by a part rule

	frames []frame
	// listed: the table of the values "listed" rules have read since it
	// was last written (see list).
	listed *table
	attrs  []xmlread.Attr // the element being started
	// cleaned: the values of attrs that cleaning counted something in,
	// cleaned: an attribute several rules read is one text.
	cleaned map[*xmlread.Attr]string
	// The inline "space" rule sets an element off from an element next
	// to it, with no character data between the two. after is the sink an
	// element last ended in, and owe the sink a "space" element last
	// ended in, each with the sink's gen, while no character data has been
	// written since: a "space" element that starts in after is given a
	// space before it, and an element that starts in owe is given the
	// space owed after the one before it.
	after, owe       *sink
	afterGen, oweGen uint64
	cur              *sink
	// paying: the table whose block the next add gives (addTable).
	paying  *table
	stray   *sink
	strayAt int
	marks   []mark
	anchors []anchorAt
	label   *labelAt
	// within, when above zero, is the number of open frames a block
	// being added stands in: a label written as a paragraph of its own
	// belongs to its container, not to the element opened after it.
	within int
	// readAttrs: the attributes of the element being started that a
	// rule of an open element read ({"attr": ..., "child": ...}).
	readAttrs     []profile.QName
	hasChildAttrs bool

	cache  map[string]*profile.Rule
	keybuf []byte
	free   []*sink

	// Counts for the warnings of the current part.
	unmapped, unmappedAttrs, skipped map[string]int
	clamped, mathml                  int
	// Counts for the whole reading.
	ValuesCut, ColumnsCut, SpansCut, TextCut, PartsCut int
	// RowSpanCut counts cells whose row span was cut to MaxRowSpan.
	RowSpanCut int
	// NotesCut counts notes left out because MaxPendingBlocks notes
	// already waited for the block they stand in.
	NotesCut int
	// DatesKept lists the dates of "metadata" rules (created, modified)
	// that are not dates that can be read, kept as written in
	// Metadata.Extra: each element name and key once, in file order.
	DatesKept []KeptDate

	// Embedded documents ("document" rules): the documents and where each
	// came from, in file order. DocsCut counts contents handed over cut
	// to MaxAttachmentBytes, DocTextCut the texts kept in the body as a
	// paragraph cut to MaxCellBytes, ChildrenCut those not handed over
	// past MaxChildren, Plain those kept as a paragraph because they held
	// no markup.
	Children                    []*gofastcore.Document
	ChildLocs                   []ChildLoc
	DocsCut, ChildrenCut, Plain int
	DocTextCut                  int
	// AttachmentsCut counts attachments (base64) not handed over: past
	// MaxAttachmentBytes or MaxChildren; AttachmentsBad those whose text
	// is not base64.
	AttachmentsCut, AttachmentsBad int
	docs                           bool
	doc                            *docCap
	scratchTag                     []byte

	// images: the image blocks made with Options.NoImages (altNotes).
	images []imageAt
	// imageOnly: the parts of pictures alone (picturesAlone).
	imageOnly []*gofastcore.Part

	com      generic.Builder
	inCom    bool
	comStart int64
	scratch  generic.Builder
}

// New returns an engine reading with p into out, whose Part is the first
// part.
func New(p *profile.Profile, out *generic.Out, opts Options) *Engine {
	e := &Engine{p: p, out: out, opts: opts, parts: []*gofastcore.Part{out.Part},
		cache: map[string]*profile.Rule{}, hasChildAttrs: p.ReadsChildAttrs(), docs: hasDocuments(p)}
	if kept, _ := keptFrames.Get().(*[]frame); kept != nil {
		e.frames = *kept
	}
	e.resetCounts()
	return e
}

// keptFrames has stacks, empty and cleared, for the next documents.
var keptFrames sync.Pool

// maxKeptFrames is the room of the largest stack kept.
const maxKeptFrames = 64

// Release keeps the room of the stack for the next document. The engine
// is not used after it.
func (e *Engine) Release() {
	frames := e.frames
	e.frames = nil
	if cap(frames) == 0 || cap(frames) > maxKeptFrames {
		return
	}
	frames = frames[:cap(frames)]
	clear(frames)
	frames = frames[:0]
	keptFrames.Put(&frames)
}

func (e *Engine) resetCounts() {
	e.unmapped, e.unmappedAttrs, e.skipped = map[string]int{}, map[string]int{}, map[string]int{}
	e.clamped, e.mathml = 0, 0
}

// Parts returns the parts made, the stored part last if there is one.
func (e *Engine) Parts() []*gofastcore.Part {
	ps := slices.Clone(e.parts)
	if e.stored != nil {
		e.stored.Number = ps[len(ps)-1].Number + 1
		ps = append(ps, e.stored)
	}
	return ps
}

// Stop implements xmlread.Handler.
func (e *Engine) Stop() bool { return e.out.Spent() }

// Path, for the profile's matching: index 0 is the element being started.

func (e *Engine) Len() int { return len(e.frames) }

func (e *Engine) Name(i int) profile.QName { return e.frames[len(e.frames)-1-i].name }

func (e *Engine) Attr(i int, q profile.QName) (string, bool) {
	attrs := e.frames[len(e.frames)-1-i].kept
	if i == 0 {
		attrs = e.attrs
	}
	for k := range attrs {
		if attrs[k].Local == q.Local && attrs[k].URI == q.URI {
			return attrs[k].Value, true
		}
	}
	return "", false
}

// HasToken implements profile.TokenPath: an element's tested value is
// split into its tokens once, the first time a rule tests it.
func (e *Engine) HasToken(i int, q profile.QName, tok string) bool {
	f := &e.frames[len(e.frames)-1-i]
	set, ok := f.tokens[q]
	if !ok {
		v, _ := e.Attr(i, q)
		set = profile.Tokens(v)
		if f.tokens == nil {
			f.tokens = map[profile.QName]map[string]bool{}
		}
		f.tokens[q] = set
	}
	return set[tok]
}

func (e *Engine) getSink(kind sinkKind, start int64) *sink {
	var s *sink
	if n := len(e.free); n > 0 {
		s = e.free[n-1]
		e.free = e.free[:n-1]
	} else {
		s = &sink{}
	}
	s.reset(kind, start)
	e.nextID++
	s.id = e.nextID
	return s
}

func (e *Engine) putSink(s *sink) {
	if len(e.free) < 64 {
		e.free = append(e.free, s)
	}
}

// active returns the sink text goes to, or nil.
func (e *Engine) active() *sink {
	if e.cur != nil {
		return e.cur
	}
	return e.stray
}

// lookup returns the rule of the element on top of the stack.
func (e *Engine) lookup() *profile.Rule {
	// Most names have one rule wherever they stand: it is found by the
	// name alone, without the key of the path.
	if r, ok := e.p.Fixed(e.Name(0)); ok {
		return r
	}
	key := e.keybuf[:0]
	n := min(len(e.frames), e.p.MaxSteps())
	// The key holds tested attribute values of up to 128 bytes; a longer
	// one makes the element's rule be looked up afresh, without building
	// the rest of the key, so that the cost per element does not grow
	// with the values its ancestors hold.
	cacheable := true
keyLoop:
	for i := range n {
		q := e.Name(i)
		key = append(key, q.URI...)
		key = append(key, 0)
		key = append(key, q.Local...)
		key = append(key, 0)
		for _, t := range e.p.TestedAttrs() {
			if v, ok := e.Attr(i, t); ok {
				if len(v) > 128 {
					cacheable = false
					break keyLoop
				}
				key = append(key, t.Local...)
				key = append(key, 1)
				key = append(key, v...)
				key = append(key, 2)
			}
		}
		key = append(key, 3)
	}
	if e.p.Anchored() && len(e.frames) <= e.p.MaxSteps() {
		key = append(key, 4)
	}
	e.keybuf = key
	if cacheable {
		if r, ok := e.cache[string(key)]; ok {
			return r
		}
	}
	r := e.p.Lookup(e)
	if cacheable && len(e.cache) < 4096 {
		e.cache[string(key)] = r
	}
	return r
}

func (e *Engine) top() *frame { return &e.frames[len(e.frames)-1] }

func (e *Engine) parent() *frame {
	if len(e.frames) < 2 {
		return nil
	}
	return &e.frames[len(e.frames)-2]
}

// StartElement implements xmlread.Handler.
func (e *Engine) StartElement(r *xmlread.Reader, el *xmlread.Element) {
	e.attrs = el.Attrs
	clear(e.cleaned)
	e.frames = append(e.frames, frame{name: profile.QName{URI: e.p.ElementNamespace(el.URI), Local: el.Local}, qname: el.Name, start: el.Start})
	f := e.top()
	if e.owe != nil {
		// An element starts right after a "space" element ended: the
		// space owed between the two.
		if s := e.active(); s == e.owe && s.gen == e.oweGen {
			s.b.Space()
		}
		e.owe = nil
	}
	if kept := e.p.KeptAttrs(); len(kept) > 0 {
		for _, a := range el.Attrs {
			for _, q := range kept {
				if a.Local == q.Local && a.URI == q.URI {
					f.kept = append(f.kept, a)
				}
			}
		}
	}
	p := e.parent()
	if p != nil {
		f.sections, f.ld, f.inItem, f.display, f.quotes = p.sections, p.ld, p.inItem, p.display, p.quotes
		f.capture, f.captureOf = p.capture, p.captureOf
		if e.doc != nil {
			// Content of a document rule's element: handed over as it is.
			f.role = roleDoc
			e.docStart(el)
			return
		}
		if p.role == roleSkip {
			f.role = roleSkip
			return
		}
	}
	f.marks, f.anchors = len(e.marks), len(e.anchors)
	f.partAt, f.idxAt = e.out.Part, len(e.out.Part.Blocks)
	e.readAttrs = e.readAttrs[:0]
	if e.hasChildAttrs {
		e.readAttrs = e.childAttrs(el)
	}
	if f.capture != nil {
		// Inside an element read for a value: its text, or its outline.
		f.role = roleInline
		if s := e.cur; s != nil && s.structure {
			e.structStart(s, el)
		} else if rule := e.lookup(); rule == nil {
			e.count(e.unmapped, el.Name)
		} else if rule.As == profile.AsInline && s != nil {
			e.withValues(f, rule)
			e.spaceBefore(f, rule, s)
			if rule.Value != nil {
				e.inlineValue(r, rule, el)
			}
		} else if rule.As == profile.AsBreak && s != nil {
			// A value is one line: a break in it is a space.
			s.b.Space()
		}
		return
	}
	if p != nil && p.held != nil {
		h := p.held
		p.held = nil
		if el.Local == h.dupOf {
			f.dup = h
		} else {
			e.addHeld(h)
		}
	}
	if s, idx := e.claim(); s != nil {
		e.startCapture(f, s, idx, el)
		return
	}
	if t := e.calsTable(); t != nil && e.cur == nil {
		if e.calsStart(t, f, el) {
			return
		}
	}
	rule := e.lookup()
	if at := e.pairScope(); at >= 0 {
		// Inside a "pairs" table or a row's "rest_table": a name and
		// value, unless its rule is kept (an attachment, a column cell)
		// or it is inside a value with text (mixed content).
		if e.beforeChild(e.parent()) && !e.keepsRule(rule, at) {
			e.startPair(f, el, at)
			e.pairDate(f, rule)
			return
		}
	}
	f.rule = rule
	if rule == nil {
		e.startUnmapped(f, el)
		return
	}
	e.countAttrs(f, el)
	e.withValues(f, rule)
	if rule.As == profile.AsSkip {
		f.role = roleSkip
		e.count(e.skipped, el.Name)
		return
	}
	if rule.As == profile.AsInline {
		e.startInline(f, el)
		if rule.Value != nil {
			e.inlineValue(r, rule, el)
		}
		return
	}
	if rule.As == profile.AsDocument {
		if e.cur != nil {
			// Inside an open block its text stays in that block.
			f.role = roleContainer
			return
		}
		e.flushStray()
		e.startDocument(f, el)
		return
	}
	if rule.As == profile.AsBreak {
		// A line break inside a block is a "\n" (core's hard break); in
		// a value, a label or a metadata field, a space; between blocks,
		// nothing.
		f.role = roleInline
		if s := e.active(); s != nil && !s.structure {
			if s.kind == skCapture {
				s.b.Space()
			} else {
				e.flushOwed(s)
				e.lineBreak(s, false)
			}
		}
		return
	}
	if e.cur != nil && rule.Split && noteRule(rule) && (e.cur.kind == skBlock || e.headingSink(e.cur) || e.cur.kind == skItem) {
		// A footnote written in a block's text ("split") follows that
		// block and does not cut it (core's rule 9).
		id := e.cur.id
		f.resume, e.cur, f.outOfLine = e.cur, nil, true
		e.hold(f, id)
		e.startRule(f, el)
		return
	}
	if e.cur != nil && rule.As == profile.AsTable && e.cur.kind == skBlock && e.noteSink(e.cur) {
		// A table in a note is read as a table, then written into the
		// note's text as lines (rule 8): the note is not cut.
		f.resume, e.cur, f.suspended, f.inNote = e.cur, nil, true, true
		e.startRule(f, el)
		return
	}
	if e.cur != nil && rule.As == profile.AsImage && e.cur.kind == skBlock && e.noteSink(e.cur) {
		// An image in a note follows the note, whose text stays one
		// block (rule 8): read on its own, the note's text not cut.
		f.resume, e.cur, f.suspended = e.cur, nil, true
		e.hold(f, f.resume.id)
		e.startRule(f, el)
		return
	}
	if e.cur != nil && (rule.As == profile.AsPart ||
		(rule.As == profile.AsTable || rule.As == profile.AsImage || rule.Split) && e.cur.kind == skBlock) && e.breakOpen(el.Start) {
		// The open block is finished; the part (or a table, an image or
		// a "split" rule's element met inside a paragraph-like block) is
		// read on its own, and what follows it in the block starts a new
		// block.
		f.resume, e.cur, f.suspended = e.cur, nil, true
		e.flushStray()
		e.startRule(f, el)
		return
	}
	if rule.OutOfLine && e.cur != nil && (e.cur.kind == skBlock || e.headingSink(e.cur) || e.cur.kind == skItem || e.inLabel()) {
		// An out-of-line note: a block of its own, which follows the
		// block it stands in; the open block goes on after it.
		id := e.cur.id // in a label, the label's: see labelAt
		f.resume, e.cur, f.outOfLine = e.cur, nil, true
		e.hold(f, id)
		e.startRule(f, el)
		return
	}
	if e.cur != nil && noteRule(rule) && rule.As != profile.AsLabel &&
		(e.cur.kind == skCell || rule.As == profile.AsNote && (e.cur.kind == skBlock || e.headingSink(e.cur))) {
		// A note in a cell follows the table, and a note rule's element
		// in a paragraph or a heading follows that block (rule 8): a
		// block of its own, not text of the block it stands in.
		id := e.cur.id
		if e.cur.kind == skCell {
			id = e.cellTable(e.cur)
		}
		f.resume, e.cur, f.outOfLine = e.cur, nil, true
		e.hold(f, id)
		e.startRule(f, el)
		return
	}
	if e.cur != nil && e.cur.kind == skCell && rule.As == profile.AsImage {
		// An image in a cell follows the table (rule 8).
		e.hold(f, e.cellTable(e.cur))
	}
	if rule.As == profile.AsCell && rule.Column > 0 && e.cur != nil {
		if row := e.rowFrame(); row != nil && row.sink == e.cur {
			// A column cell inside its row's "rest" column has a cell of
			// its own.
			e.startRule(f, el)
			return
		}
	}
	if e.cur != nil {
		// An element taken into the open block's text makes no block
		// that could carry what its "display" declares; the attribute
		// notes of what it holds do (attrNotes, endInline).
		e.declared(f, rule)
		if e.nested(f) {
			return
		}
	} else {
		e.flushStray()
		if e.listed != nil && rule.As == profile.AsSection && rule.Listed {
			// What the feed says of itself goes before its first item.
			e.within = len(e.frames) - 1
			e.flushListed(p)
			e.within = 0
			f.partAt, f.idxAt = e.out.Part, len(e.out.Part.Blocks) // the table is not the item's
		}
	}
	e.startRule(f, el)
}

// headingSink reports whether s is the text of a heading: a heading
// rule's, or the document's title, a "metadata" rule of field title whose
// element's text is read as a value (and, with "also_heading", is a
// heading too). A footnote or a note written in either is a block of its
// own that follows the heading, not text of the title.
func (e *Engine) headingSink(s *sink) bool {
	if s.kind == skHeading {
		return true
	}
	if s.kind != skCapture {
		return false
	}
	f := e.sinkFrame(s)
	return f != nil && f.capture == nil && f.rule != nil && f.rule.As == profile.AsMetadata && f.rule.Field == "title"
}

// inLabel reports whether the open sink is a label's.
func (e *Engine) inLabel() bool {
	if e.cur == nil || e.cur.kind != skCapture {
		return false
	}
	for i := len(e.frames) - 2; i >= 0; i-- {
		if o := &e.frames[i]; o.sink == e.cur {
			return o.rule != nil && o.rule.As == profile.AsLabel && o.capture == nil
		}
	}
	return false
}

// labelInline reports whether a label met inside the open block s is read
// as text of the block: when the block has text or a marker already, or a
// label is waiting for it, the label's text cannot be its marker.
func (e *Engine) labelInline(s *sink) bool {
	// An ordered list's generated number (auto) gives way to the file's
	// label: a label first in such an item is its marker.
	return !s.b.Empty() || s.marker != "" && !s.auto || e.label != nil
}

// count adds one to name in m, within MaxNamesCounted names.
func (e *Engine) count(m map[string]int, name string) {
	if _, ok := m[name]; !ok && len(m) >= MaxNamesCounted {
		name = "(other names)"
	}
	m[name]++
}

// countAttrs counts the attributes of a mapped element no rule reads.
func (e *Engine) countAttrs(f *frame, el *xmlread.Element) {
	if f.rule.Pairs != "" || f.rule.As == profile.AsRow && f.rule.RestTable != nil {
		return // each attribute is a row of the table (or the row's rest table)
	}
	for i := range el.Attrs {
		a := &el.Attrs[i]
		if generic.Skipped(el, a) || a.URI == xmlscan.XMLNamespace && a.Local == "id" {
			continue
		}
		q := profile.QName{URI: a.URI, Local: a.Local}
		if slices.Contains(f.rule.Reads, q) || slices.Contains(e.p.OfReads(f.name), q) || slices.Contains(e.readAttrs, q) {
			continue
		}
		e.count(e.unmappedAttrs, el.Name+"@"+a.Name)
	}
}

// claim finds an open element whose rule reads the element on top of the
// stack as a value (A4), and returns its unfilled slot.
func (e *Engine) claim() (*slot, int) {
	n := len(e.frames)
	for k := 1; k < n && k < e.p.MaxSteps(); k++ {
		o := &e.frames[n-1-k]
		for i := range o.slots {
			s := &o.slots[i]
			if !s.filled && s.v.AttrChild == nil && s.v.Claims().MatchFrom(e, k) {
				return s, n - 1 - k
			}
		}
	}
	return nil, 0
}

// childAttrs fills the slots of open elements that read an attribute of
// the element on top of the stack ({"attr": ..., "child": ...}), which is
// then read by its own rule as usual. It returns the attributes read.
func (e *Engine) childAttrs(el *xmlread.Element) []profile.QName {
	var read []profile.QName
	n := len(e.frames)
	for k := 1; k < n && k < e.p.MaxSteps(); k++ {
		o := &e.frames[n-1-k]
		for i := range o.slots {
			s := &o.slots[i]
			if s.filled || s.v.AttrChild == nil || !s.v.AttrChild.MatchFrom(e, k) {
				continue
			}
			s.filled = true
			read = append(read, s.v.Attr)
			if v, ok := e.attr(s.v.Attr); ok {
				e.fill(o, s, v)
				if s.use == useFirst && !o.first.ok() {
					e.wait(o, s.v, v, el)
				}
			}
		}
	}
	return read
}

func (e *Engine) startCapture(f *frame, s *slot, owner int, el *xmlread.Element) {
	e.flushStray()
	s.filled = true
	f.role, f.capture, f.captureOf, f.structRoot = roleSink, s, owner, true
	if e.docs && (s.use == useFirst || s.use == useAnchor) {
		f.capRule = e.lookup()
	}
	// What the value gives its owner outlives this element.
	f.marks, f.anchors = math.MaxInt, math.MaxInt
	f.sink = e.getSink(skCapture, el.Start)
	f.prevCur, e.cur = e.cur, f.sink
	if s.v.Structure != nil {
		f.sink.structure = true
		f.sink.levels = append(f.sink.levels, structLevel{})
		return
	}
	// The attributes of a child read for its text are not read.
	for i := range el.Attrs {
		if a := &el.Attrs[i]; !generic.Skipped(el, a) && !e.readAttr(a) {
			e.count(e.unmappedAttrs, el.Name+"@"+a.Name)
		}
	}
}

// readAttr reports whether a rule of an open element read attribute a of
// the element being started.
func (e *Engine) readAttr(a *xmlread.Attr) bool {
	for _, q := range e.readAttrs {
		if q.Local == a.Local && q.URI == a.URI {
			return true
		}
	}
	return false
}

// structStart writes an element into an outline: name(attr=value, ...
func (e *Engine) structStart(s *sink, el *xmlread.Element) {
	lv := &s.levels[len(s.levels)-1]
	switch {
	case !lv.open && !lv.items && len(s.levels) > 1:
		s.sb = append(s.sb, '(')
		lv.open = true
	case lv.items:
		s.sb = append(s.sb, ", "...)
	}
	lv.items = true
	s.sb = append(s.sb, el.Name...)
	nl := structLevel{}
	for i := range el.Attrs {
		a := &el.Attrs[i]
		if generic.Skipped(el, a) {
			continue
		}
		if !nl.open {
			s.sb = append(s.sb, '(')
			nl.open = true
		} else {
			s.sb = append(s.sb, ", "...)
		}
		nl.items = true
		s.sb = append(s.sb, a.Name...)
		s.sb = append(s.sb, '=')
		s.sb = append(s.sb, a.Value...)
	}
	s.levels = append(s.levels, nl)
	e.boundStruct(s)
}

func (e *Engine) structEnd(s *sink) {
	if len(s.levels) <= 1 {
		return
	}
	if lv := s.levels[len(s.levels)-1]; lv.open {
		s.sb = append(s.sb, ')')
	}
	s.levels = s.levels[:len(s.levels)-1]
	e.boundStruct(s)
}

func (e *Engine) boundStruct(s *sink) {
	if len(s.sb) > generic.MaxValueBytes && !s.cut {
		s.cut = true
		e.ValuesCut++
	}
}

func (e *Engine) startUnmapped(f *frame, el *xmlread.Element) {
	e.count(e.unmapped, el.Name)
	if s := e.active(); s != nil {
		// Inside a block: its text stays in the block, its attributes
		// follow it as notes.
		f.role = roleInline
		s.after = e.attrNotes(el, s.after, f.display)
		if len(s.after) > generic.MaxPendingBlocks {
			// The notes waiting for the block are bounded, as in
			// generic reading: the ones past the bound are left out;
			// the block's text is never cut.
			e.NotesCut += len(s.after) - generic.MaxPendingBlocks
			clear(s.after[generic.MaxPendingBlocks:])
			s.after = s.after[:generic.MaxPendingBlocks]
		}
		return
	}
	f.role = roleContainer
	notes := e.attrNotes(el, e.notes[:0], 0)
	e.notes = nil // while its blocks are added
	for _, b := range notes {
		e.add(b, f, false)
	}
	clear(notes)
	e.notes = notes[:0]
}

// attrNotes makes the notes of the attributes of an element with no rule,
// as the generic reader does.
func (e *Engine) attrNotes(el *xmlread.Element, dst []gofastcore.Block, display gofastcore.Display) []gofastcore.Block {
	for i := range el.Attrs {
		a := &el.Attrs[i]
		if a.Value == "" || generic.Skipped(el, a) || e.readAttr(a) {
			continue
		}
		text := e.cleanAttr(a)
		if text == "" {
			continue
		}
		dst = append(dst, gofastcore.Block{Kind: gofastcore.KindNote, Origin: gofastcore.OriginInferred, Text: text, Display: display,
			Attrs: map[string]string{gofastcore.AttrNoteType: gofastcore.NoteAttribute,
				generic.AttrAttribute: generic.CleanName(generic.CutString(a.Name, generic.MaxNameBytes))},
			Loc: gofastcore.Location{Offset: el.Start, Length: el.End - el.Start, Element: e.path()}})
	}
	return dst
}

// path is the path of element names from the root, for blocks of
// generic reading.
func (e *Engine) path() string {
	var b strings.Builder
	for i := range e.frames {
		n := generic.CutString(e.frames[i].qname, generic.MaxNameBytes)
		if b.Len()+len(n)+1 > generic.MaxPathBytes {
			e.out.PathsCut++
			break
		}
		if i > 0 {
			b.WriteByte('/')
		}
		b.WriteString(n)
	}
	return generic.CleanName(b.String())
}

// clean applies the text conventions to a value, cut to MaxValueBytes.
func (e *Engine) clean(v string) string {
	s, n, cut := generic.Clean(v, generic.MaxValueBytes, &e.scratch)
	if cut {
		e.ValuesCut++
	}
	return e.out.Cleaned.Note(s, n)
}

// cleanAttr is clean for the value of an attribute of the element being
// started, which more than one rule may read: what cleaning counts in it
// is counted once.
func (e *Engine) cleanAttr(a *xmlread.Attr) string {
	if s, ok := e.cleaned[a]; ok {
		return s
	}
	s, n, cut := generic.Clean(a.Value, generic.MaxValueBytes, &e.scratch)
	if cut {
		e.ValuesCut++
	}
	if n == (clean.Counts{}) {
		return s
	}
	if e.cleaned == nil {
		e.cleaned = map[*xmlread.Attr]string{}
	}
	s = e.out.Cleaned.Note(s, n)
	e.cleaned[a] = s
	return s
}

// attr returns the value of the attribute q of the element being
// started, cleaned.
func (e *Engine) attr(q profile.QName) (string, bool) {
	for i := range e.attrs {
		if a := &e.attrs[i]; a.Local == q.Local && a.URI == q.URI {
			return e.cleanAttr(a), true
		}
	}
	return "", false
}

// cleanKept returns the value of the attribute a kept of the open
// element f, cleaned.
func (e *Engine) cleanKept(f *frame, a *xmlread.Attr) string {
	q := profile.QName{URI: a.URI, Local: a.Local}
	if s, ok := f.keptClean[q]; ok {
		return s
	}
	s, n, cut := generic.Clean(a.Value, generic.MaxValueBytes, &e.scratch)
	if cut {
		e.ValuesCut++
	}
	if n == (clean.Counts{}) {
		return s
	}
	if f.keptClean == nil {
		f.keptClean = map[profile.QName]string{}
	}
	s = e.out.Cleaned.Note(s, n)
	f.keptClean[q] = s
	return s
}

// absorb counts in b what cleaning counted in v, a string written into
// b's text and given nowhere else.
func (e *Engine) absorb(b *generic.Builder, v string) { b.Count(e.out.Cleaned.Take(v)) }

// value resolves a value source that does not read a child. ok is false
// for one that does: it is read when the child comes.
func (e *Engine) value(v *profile.Value) (string, bool) {
	switch {
	case v == nil:
		return "", true
	case v.IsLiteral:
		return v.Literal, true
	case v.Claims() != nil, v.AttrChild != nil:
		return "", false
	case v.AnchorOf != nil:
		for i := len(e.frames) - 2; i >= 0; i-- {
			if e.frames[i].name == *v.AnchorOf {
				return e.frames[i].anchor, true
			}
		}
		return "", true
	case v.Of != nil:
		for i := len(e.frames) - 2; i >= 0; i-- {
			if e.frames[i].name == *v.Of {
				f := &e.frames[i]
				for k := range f.kept {
					if a := &f.kept[k]; a.Local == v.Attr.Local && a.URI == v.Attr.URI {
						return e.cleanKept(f, a), true
					}
				}
				return "", true
			}
		}
		return "", true
	case v.Codepoint:
		s, ok := e.Attr(0, v.Attr)
		if !ok {
			return "", true
		}
		if c, ok := codepoint(s); ok {
			return e.clean(string(c)), true
		}
		// Not a character: nothing is written, and the attribute is
		// counted as not read.
		for _, a := range e.attrs {
			if a.Local == v.Attr.Local && a.URI == v.Attr.URI {
				e.count(e.unmappedAttrs, e.top().qname+"@"+a.Name)
				break
			}
		}
		return "", true
	default:
		s, _ := e.attr(v.Attr)
		return s, true
	}
}

// codepoint reads a code point written in hexadecimal (Formex
// QUOT.START@CODE="2018"): 1 to 6 digits, white space around them
// allowed. Surrogates, values past U+10FFFF, and control characters that
// have no meaning as text (below U+0020, and U+007F) are not characters
// to write. One from U+0080 to U+009F is written as any text is, as the
// windows-1252 character of that value.
func codepoint(s string) (rune, bool) {
	s = clean.TrimSpace(s)
	if s == "" || len(s) > 6 {
		return 0, false
	}
	n, err := strconv.ParseUint(s, 16, 32)
	if err != nil || n > unicode.MaxRune || n >= 0xD800 && n <= 0xDFFF || n < 0x20 || n == 0x7F {
		return 0, false
	}
	return rune(n), true
}

// resolve resolves v now, or registers a slot for it on f.
func (e *Engine) resolve(f *frame, v *profile.Value, key string, use useKind) (string, bool) {
	s, ok := e.value(v)
	if !ok {
		f.slots = append(f.slots, slot{v: v, key: key, use: use})
	}
	return s, ok
}

func (e *Engine) startInline(f *frame, el *xmlread.Element) {
	f.role = roleInline
	s := e.active()
	if s == nil {
		e.flushHeld()
		s = e.newStray(el.Start)
	}
	e.flushOwed(s)
	r := f.rule
	e.spaceBefore(f, r, s)
	f.span, f.spanGen, f.textAt = s, s.gen, len(s.b.Text())
	if r.Link != nil {
		f.href, _ = e.resolve(f, r.Link, "", useLink)
	}
	if r.Title != nil {
		f.title, _ = e.resolve(f, r.Title, "", useTitle)
	}
	for _, x := range r.Attrs {
		if v, ok := e.resolve(f, x.Value, x.Key, useAttr); ok && v != "" {
			if x.Value.IsLiteral {
				f.lits = append(f.lits, kv{x.Key, v, ""})
			} else {
				f.own = append(f.own, kv{x.Key, v, source(x.Value, x.Key)})
			}
		}
	}
	if e.opts.Spans && (r.Style != 0 || r.Link != nil) {
		e.openSpan(f, s)
	}
	e.extras(f, r)
}

// spaceBefore starts an inline element with a "space" rule in s: the
// space before it, held when the rule says "always" or when the element
// starts right after another element ended, with no character data
// between the two; the space after it is settled when it ends
// (EndElement).
func (e *Engine) spaceBefore(f *frame, r *profile.Rule, s *sink) {
	if r.Space == profile.SpaceNone {
		return
	}
	if r.Space == profile.SpaceAlways || e.after == s && e.afterGen == s.gen {
		s.b.Space()
	}
	f.spaced, f.spaceAlways = s, r.Space == profile.SpaceAlways
}

// maxSpans bounds the spans opened in a block's text.
const maxSpans = 100000

// openSpan opens the span of an inline element's style and link in s's
// text. A cell's link is in Table.Cells, not on a span.
func (e *Engine) openSpan(f *frame, s *sink) {
	sp := gofastcore.Span{Style: f.rule.Style, Href: f.href}
	if s.kind == skCell {
		sp.Href = ""
	}
	if s.opened >= maxSpans {
		if sp.Style != 0 || sp.Href != "" {
			e.SpansCut++
		}
		return
	}
	s.opened++
	f.spanH, f.spanOn = s.b.Open(sp), true
}

// relink gives an inline element still open the link read from a child of
// it (S1000D's dmRef, from its dmRefIdent): its span is closed, and one
// with the link is opened where the text now is. The schemas put such a
// child first, before any text, so the span covers all the element's text.
func (e *Engine) relink(f *frame) {
	s := f.span
	if !f.spanOn || s == nil || s.gen != f.spanGen || s.kind == skCell {
		return
	}
	s.b.Close(f.spanH)
	f.spanOn = false
	e.openSpan(f, s)
}

func (e *Engine) newStray(at int64) *sink {
	s := e.getSink(skStray, at)
	e.stray, e.strayAt = s, len(e.frames)-1
	if p := e.parent(); p != nil && e.top().role == roleInline {
		e.strayAt = len(e.frames) - 2
	}
	return s
}

// flushStray writes out the text that stood directly in a container.
func (e *Engine) flushStray() {
	s := e.stray
	if s == nil {
		return
	}
	e.stray = nil
	e.finishSink(s, &e.frames[min(e.strayAt, len(e.frames)-1)], gofastcore.KindParagraph, gofastcore.OriginInferred, s.end)
	e.putSink(s)
}

// nested handles a rule's element inside a block's text. It reports true
// when the element was taken into the text.
func (e *Engine) nested(f *frame) bool {
	s := e.cur
	r := f.rule
	switch s.kind {
	case skCapture:
		f.role = roleInline
		return true
	case skItem:
		if r.As == profile.AsLabel && e.labelInline(s) {
			f.role = roleInline
			s.b.Space()
			return true
		}
		switch r.As {
		case profile.AsSection, profile.AsTransparent, profile.AsLabel, profile.AsMetadata, profile.AsStored:
			return false
		case profile.AsBlock:
			if !s.done && s.b.Empty() && r.Value == nil {
				f.role = roleInline
				f.broken = s
				e.applyOwn(f)
				return true
			}
		}
		e.closeItem()
		return false
	case skHeading:
		switch r.As {
		case profile.AsBlock, profile.AsList, profile.AsItem, profile.AsSection, profile.AsTransparent,
			profile.AsTable, profile.AsRow, profile.AsCell, profile.AsHeading, profile.AsNote:
			f.role = roleInline
			s.b.Space()
			return true
		}
		return false
	default: // skBlock, skCell
		if r.As == profile.AsLabel && (s.kind == skCell || s.owed != "" || e.labelInline(s)) {
			f.role = roleInline
			// The item's own label, first on its line: it is the item's
			// marker, and the number generated for the item is not
			// written beside it.
			s.owed = ""
			if !s.fresh {
				s.b.Space()
			}
			f.labelFresh = s.fresh
			return true
		}
		switch r.As {
		case profile.AsBlock, profile.AsHeading, profile.AsNote, profile.AsRow:
			f.role = roleInline
			if !s.fresh {
				e.lineBreak(s, true)
			}
			s.fresh = false
			f.broken = s
			return true
		case profile.AsList:
			f.role = roleInline
			f.ordered = e.test(r.Ordered)
			f.counter = 0
			f.broken = s
			return true
		case profile.AsItem:
			f.role = roleInline
			f.broken = s
			e.flushOwed(s)
			e.lineBreak(s, true)
			if p := e.parent(); p != nil {
				if r.Marker != nil {
					if m, _ := e.value(r.Marker); m != "" {
						s.b.Append([]byte(m+" "), false)
						e.absorb(&s.b, m)
					}
				} else if p.ordered {
					// Written before the line's first text, unless that
					// is the item's own label (owed).
					p.counter++
					s.owed = strconv.Itoa(p.counter) + ". "
				}
			}
			s.fresh = true
			return true
		case profile.AsCell:
			f.role = roleInline
			e.flushOwed(s)
			if !s.b.Empty() {
				s.b.Append([]byte("\t"), true)
			}
			return true
		case profile.AsSection, profile.AsTransparent, profile.AsTable:
			f.role = roleInline
			return true
		}
		return false
	}
}

// closeItem gives the item being built its block; what follows in the
// item comes after it.
func (e *Engine) closeItem() {
	var f *frame
	for i := len(e.frames) - 1; i >= 0; i-- {
		if e.frames[i].sink == e.cur {
			f = &e.frames[i]
			break
		}
	}
	if f == nil {
		return
	}
	s := f.sink
	e.cur = f.prevCur
	f.sink = nil
	f.role = roleContainer
	f.ref = e.finishSink(s, f, gofastcore.KindListItem, gofastcore.OriginNative, s.end)
	e.putSink(s)
}

func (e *Engine) test(t *profile.Test) bool {
	if t == nil {
		return false
	}
	if t.Attr == nil {
		return t.Const
	}
	v, ok := e.Attr(0, *t.Attr)
	return ok && slices.Contains(t.In, clean.TrimSpace(v))
}

// startRule starts an element whose rule makes blocks or holds them.
func (e *Engine) startRule(f *frame, el *xmlread.Element) {
	r := f.rule
	f.role = roleContainer
	e.common(f, el)
	switch r.As {
	case profile.AsSection:
		f.sections++
		for _, v := range r.Heading {
			// The section's heading from its own attribute (XLIFF
			// file@original), located at its start tag.
			if s, _ := e.value(v); s != "" {
				e.flushStray()
				b := gofastcore.Block{Kind: gofastcore.KindHeading, Text: s, Level: uint8(min(max(e.p.HeadingBase+f.sections-1, 1), 255)),
					Loc:   gofastcore.Location{Offset: el.Start, Length: max(el.End-el.Start, 0)},
					Attrs: map[string]string{generic.AttrAttribute: v.Attr.Local}}
				e.add(b, f, true)
				break
			}
		}
		if r.SectionTable {
			// The section is also a table (XLIFF 2's file).
			f.table = newTable(e, "")
			e.headerRow(f.table, r.HeaderText)
		}
	case profile.AsHeading, profile.AsBlock, profile.AsNote:
		if r.Value != nil {
			f.val, f.hasVal = e.resolve(f, r.Value, "", useValue)
			if r.Value.Claims() == nil && !r.Value.IsLiteral && r.Value.Of == nil {
				f.valAttr = r.Value.Attr.Local
			}
			return
		}
		kind := skBlock
		if r.Kind == gofastcore.KindQuote {
			f.quotes++
		}
		if r.As == profile.AsHeading {
			kind = skHeading
			if r.Level.Attr != nil {
				f.counter = spanValue(e.Attr(0, *r.Level.Attr))
			}
		}
		e.openSink(f, kind, el.Start)
		f.sink.verbatim = r.Kind == gofastcore.KindCode // code is verbatim
		if r.Marker != nil {
			f.sink.marker, _ = e.resolve(f, r.Marker, "", useMarker)
		}
		if r.Kind == gofastcore.KindFormula && el.URI == "http://www.w3.org/1998/Math/MathML" {
			e.mathml++
		}
	case profile.AsLabel:
		e.openSink(f, skCapture, el.Start)
	case profile.AsItem:
		p := e.parent()
		lvl := max(f.ld, 1)
		if f.inItem {
			lvl = f.ld + 1
		}
		f.ld, f.inItem = lvl, true
		if r.Value != nil {
			// The item's text when its element gives none (DITA's
			// topicref@href).
			f.val, f.hasVal = e.resolve(f, r.Value, "", useValue)
			if r.Value.Claims() == nil && !r.Value.IsLiteral && r.Value.Of == nil {
				f.valAttr = r.Value.Attr.Local
			}
		}
		e.openSink(f, skItem, el.Start)
		if r.Marker != nil {
			f.sink.marker, _ = e.resolve(f, r.Marker, "", useMarker)
		} else if p != nil && p.ordered && p.rule != nil && p.rule.As == profile.AsList {
			p.counter++
			f.sink.marker, f.sink.auto = strconv.Itoa(p.counter)+".", true
		}
	case profile.AsList:
		f.ld++
		f.inItem = false
		f.ordered = e.test(r.Ordered)
	case profile.AsTable:
		f.table = newTable(e, r.Model)
		if len(r.HeaderText) > 0 {
			e.headerRow(f.table, r.HeaderText)
		}
		if r.OneRow {
			// The element is also the table's one row.
			f.owner = f.table
			f.table.startRow(false)
			if r.Rest > 0 {
				e.openSink(f, skCell, el.Start)
				f.rest = true
			}
			if r.RestTable != nil {
				e.startRest(f, f.table)
			}
		}
		if r.Pairs != "" {
			// Names and values: the element's own text, if any, is a
			// row named by its local name.
			f.pt = &pairTarget{t: f.table, local: r.Pairs == "local", parent: r.Pairs == "parent", empty: r.PairsEmpty}
			e.startPair(f, el, len(e.frames)-1)
		}
	case profile.AsRow:
		if t := e.tableOf(); t != nil {
			if r.Rest == 0 && len(r.Cells) > 0 && e.noCells(r.Cells) {
				// A row of attributes with none present (an XLIFF group
				// with no id or name) makes no row.
				break
			}
			f.owner = t
			t.startRow(e.test(r.Header))
			if len(r.Cells) > 0 {
				e.attrRow(f, t, r.Cells, r.Rest > 0)
				if r.Rest == 0 && el.End > el.Start {
					// The row is its start tag's attributes, ended there:
					// rows inside its element (an XLIFF group's units)
					// come after it, each with its own location.
					t.rowDone(el.Start, el.End, f.anchor)
				}
			}
			if r.RestTable != nil {
				e.startRest(f, t)
				// The row element's own attributes (an author's
				// ValidYN) are the rest table's first rows.
				f.pairAt = len(e.frames) - 1
				f.pairName = e.pairName(f.pairAt, true)
				e.pairAttrs(f, el)
				e.pairAttrRows(f, el.End)
			}
			if r.Rest > 0 {
				e.openSink(f, skCell, el.Start)
				f.rest = true
			}
		}
	case profile.AsCell:
		if r.Column > 0 {
			if row := e.rowFrame(); row != nil {
				f.owner = row.owner
				f.cell = true
				f.col = r.Column - 1
				if r.ColumnKey != nil && f.owner != nil {
					key, _ := e.value(r.ColumnKey)
					f.col = f.owner.keyColumn(e, r.Column-1, key)
				}
				e.openSink(f, skCell, el.Start)
			}
			break
		}
		if t := e.tableOf(); t != nil {
			f.owner = t
			cs, rs := 1, 1
			if r.Colspan != nil {
				cs = spanValue(e.Attr(0, *r.Colspan))
			}
			if r.Rowspan != nil {
				rs = spanValue(e.Attr(0, *r.Rowspan))
			}
			t.startCell(e, cs, rs, e.test(r.Header))
			f.cell = true
			e.openSink(f, skCell, el.Start)
		}
	case profile.AsImage:
		e.startImage(f, el)
	case profile.AsMetadata:
		if r.Value == nil {
			e.openSink(f, skCapture, el.Start)
		} else {
			f.val, f.hasVal = e.resolve(f, r.Value, "", useValue)
		}
	case profile.AsStored:
		e.openSink(f, skCapture, el.Start)
	case profile.AsPart:
		e.startPart(f)
	}
}

func spanValue(s string, ok bool) int {
	if !ok {
		return 1
	}
	n, err := strconv.Atoi(clean.TrimSpace(s))
	if err != nil || n < 1 {
		return 1
	}
	return n
}

func (e *Engine) openSink(f *frame, kind sinkKind, at int64) {
	f.role = roleSink
	f.sink = e.getSink(kind, at)
	f.prevCur, e.cur = e.cur, f.sink
}

// common applies the keys every block-making or container rule may carry.
func (e *Engine) common(f *frame, el *xmlread.Element) {
	r := f.rule
	if r.Anchor != nil {
		if v, ok := e.resolve(f, r.Anchor, "", useAnchor); ok && v != "" {
			f.anchor = v
			e.anchors = append(e.anchors, anchorAt{v, len(e.frames)})
			e.wait(f, r.Anchor, v, el)
		}
	} else if v, ok := e.attr(profile.QName{URI: xmlscan.XMLNamespace, Local: "id"}); ok {
		f.anchor = v
	}
	for _, x := range r.Mark {
		if v, ok := e.resolve(f, x.Value, x.Key, useMark); ok && v != "" {
			e.marks = append(e.marks, mark{x.Key, v, len(e.frames)})
		}
	}
	container := r.As == profile.AsSection || r.As == profile.AsTransparent || r.As == profile.AsList ||
		r.As == profile.AsPart
	for _, x := range r.Attrs {
		use := useAttr
		if container {
			use = useFirst
		}
		if v, ok := e.resolve(f, x.Value, x.Key, use); ok && v != "" {
			if container {
				f.firstSet = append(f.firstSet, kv{x.Key, v, ""})
				e.wait(f, x.Value, v, el)
			} else {
				f.own = append(f.own, kv{x.Key, v, ""})
			}
		}
	}
	e.declared(f, r)
	e.extras(f, r)
}

// declared gives frame f the Display reason its rule's "display" reads
// on its element, with those of the elements around it, which it has
// from its parent.
func (e *Engine) declared(f *frame, r *profile.Rule) {
	if d := r.Display; d != nil {
		if v, ok := e.Attr(0, d.Attr); ok && slices.Contains(d.In, clean.TrimSpace(v)) {
			f.display |= d.Reason
		}
	}
}

func (e *Engine) extras(f *frame, r *profile.Rule) {
	for _, x := range r.Extra {
		if v, ok := e.resolve(f, x.Value, x.Key, useExtra); ok {
			e.setExtra(x.Key, v, r.Join)
		}
	}
}

func (e *Engine) setExtra(k, v, join string) {
	if v == "" {
		return
	}
	if e.extra == nil {
		e.extra = map[string]*strings.Builder{}
	}
	b := e.extra[k]
	if b == nil {
		b = &strings.Builder{}
		e.extra[k] = b
	}
	if b.Len() > 0 {
		if join == "" {
			join = "\n"
		}
		if b.Len()+len(join)+len(v) > generic.MaxValueBytes {
			e.ValuesCut++
			return
		}
		b.WriteString(join)
	}
	b.WriteString(v)
	if e.out.Cleaned.Has(v) {
		if e.extraFrom == nil {
			e.extraFrom = map[string][]string{}
		}
		e.extraFrom[k] = append(e.extraFrom[k], v)
	}
}

// ExtraCounts returns what cleaning counted in the values joined in
// Meta.Extra[k].
func (e *Engine) ExtraCounts(k string) (n clean.Counts) {
	for _, v := range e.extraFrom[k] {
		n.Add(e.out.Cleaned.Take(v))
	}
	return n
}

// flushExtra writes the collected Metadata.Extra values, once each.
func (e *Engine) flushExtra() {
	for k, b := range e.extra {
		if e.Meta.Extra == nil {
			e.Meta.Extra = map[string]string{}
		}
		e.Meta.Extra[k] = b.String()
	}
	e.extra = nil
}

// applyOwn gives a nested element's own attrs to the block it joins.
func (e *Engine) applyOwn(f *frame) {
	e.common(f, &xmlread.Element{Attrs: e.attrs})
}

func (e *Engine) startImage(f *frame, el *xmlread.Element) {
	r := f.rule
	id, _ := e.resolve(f, r.ID, "", useID)
	alt := ""
	if r.Alt != nil {
		alt, _ = e.resolve(f, r.Alt, "", useAlt)
	}
	b := gofastcore.Block{Kind: gofastcore.KindImage, Text: alt, Image: &gofastcore.Image{ID: id, Href: e.linkHref(f)},
		Loc: gofastcore.Location{Offset: el.Start, Length: el.End - el.Start}}
	f.ref = e.add(b, f, true)
	if e.opts.NoImages && f.ref.ok() {
		// The image is read as it is with images, block and all, so that
		// everything its rule reads (below) is read and nothing around
		// it changes; when the reading is over the block gives way to the
		// note of its alternative text, or to nothing (altNotes).
		e.images = append(e.images, imageAt{f.ref, r})
	}
}

// picturesAlone ends a reading by noting the parts of pictures alone:
// those that have an image block and no block of another kind. It runs
// before altNotes, while an image is an image block whatever
// Options.NoImages says, so that it finds the same parts with images
// and without: an image's alternative text is the image's, not text of
// the part, whether it is the text of an image block or, with
// NoImages, a note, and a part whose images have none, which has no
// block left with NoImages, is still a part of pictures.
func (e *Engine) picturesAlone() {
	for _, p := range e.Parts() {
		if len(p.Blocks) == 0 {
			continue
		}
		alone := true
		for i := range p.Blocks {
			if p.Blocks[i].Kind != gofastcore.KindImage {
				alone = false
				break
			}
		}
		if alone {
			e.imageOnly = append(e.imageOnly, p)
		}
	}
}

// ImageOnly reports whether p is a part of pictures alone: every block
// the reading gave it is an image block (with Options.NoImages, would
// be one), and there is at least one. The caller gives it
// part.image_only. It is known when the reading is over (Finish).
func (e *Engine) ImageOnly(p *gofastcore.Part) bool {
	return slices.Contains(e.imageOnly, p)
}

// imageAt is an image block made with Options.NoImages, and its rule.
type imageAt struct {
	ref  blockRef
	rule *profile.Rule
}

// altNotes ends a reading with Options.NoImages (core's ImagesNone): each
// image block becomes the note that keeps its alternative text, where
// the image stood, or, with no alternative text (none read, an empty
// one, white space alone: a value is cleaned before it is a block's
// text), is taken out. before runs before the blocks are put in order
// (order), while the references to them hold, and after runs after it.
//
// The note is of type attribute, with the name the format has for the
// text in "attribute" (the attribute or the child element the rule's
// "alt" reads). It is the image block in all else that is not the
// image's own: its location, anchor and Display reason, its place among
// the blocks (after the table for an image in a cell, after the note
// for one in a note), and the Attrs every block has from the elements
// around it (anchor_parent, a rule's "mark", a container's "attrs" on
// its first block). What is the image's own goes with the image block:
// Image (the rule's "id", the address of a link it stands in) and the
// keys of the rule's own "attrs" (a key an element around the image
// also gives is taken out with them).
//
// So a reading without images gives the blocks a reading with images
// gives, each image block replaced by its note or left out, and
// nothing else: every value the image's rule reads from an attribute or
// from a child element ("id", "alt", "anchor", "attrs", "mark",
// "extra") is read by the rule in both, a child read for one is not
// read again as text, and the text budget is charged the same, so that
// a reading cut short stops at the same block.
func (e *Engine) altNotes(before bool) {
	if before {
		for _, x := range e.images {
			b := x.ref.get()
			b.Image = nil
			if b.Text == "" {
				continue // stays an image block, taken out below
			}
			b.Kind = gofastcore.KindNote
			for _, a := range x.rule.Attrs {
				delete(b.Attrs, a.Key)
			}
			if b.Attrs == nil {
				b.Attrs = map[string]string{}
			}
			b.Attrs[gofastcore.AttrNoteType] = gofastcore.NoteAttribute
			b.Attrs[generic.AttrAttribute] = altName(x.rule.Alt)
		}
		return
	}
	if len(e.images) == 0 {
		return
	}
	for _, p := range e.Parts() {
		p.Blocks = slices.DeleteFunc(p.Blocks, func(b gofastcore.Block) bool { return b.Kind == gofastcore.KindImage })
	}
	e.images = nil
}

// altName is the name the format has for an image's alternative text:
// the attribute the rule's "alt" reads, or the child element it reads,
// as the profile writes its local name; "alt" for a value that names
// neither (a literal, a child matched by any name).
func altName(v *profile.Value) string {
	if c := v.Claims(); c != nil {
		if name, any := c.LastName(); !any && name.Local != "" {
			return name.Local
		}
		return "alt"
	}
	return source(v, "alt")
}

// linkHref is where the image of frame f links to when it stands inside
// a link element (core's Image.Href): the address of the innermost open
// inline element with a link, in the block the image stands in. It is
// given whatever Options.Spans says.
func (e *Engine) linkHref(f *frame) string {
	for i := len(e.frames) - 1; i >= 0; i-- {
		fr := &e.frames[i]
		switch {
		case fr == f:
		case fr.role == roleInline && fr.href != "":
			return fr.href
		case fr.role == roleSink, fr.role == roleDoc:
			return "" // the block the image stands in ends the search
		}
	}
	return ""
}

func (e *Engine) startPart(f *frame) {
	e.flushStray()
	e.flushLabel()
	cur := e.out.Part
	if !e.usedBy && len(e.parts) == 1 && len(cur.Blocks) == 0 {
		e.usedBy = true
	} else if len(e.parts) >= MaxParts {
		e.PartsCut++
		return
	} else {
		e.endPart()
		np := &gofastcore.Part{Number: len(e.parts) + 1}
		e.parts = append(e.parts, np)
		e.out.Part = np
		f.partAt, f.idxAt = np, 0
	}
	e.out.Part.Kind = f.rule.PartKind
	f.part = e.out.Part
	if f.rule.Name != nil {
		if v, ok := e.resolve(f, f.rule.Name, "", useName); ok {
			e.out.Part.Name = v
		}
	}
}

// endPart writes the warnings of the part being left.
func (e *Engine) endPart() {
	e.PartWarnings(e.out.Part)
	e.resetCounts()
}

// add appends b to the current part with what its place gives it: the
// marks and display reasons of its containers, its anchor, a waiting
// label. own says the block is made by f's own element.
//
// An attribute note has no Display reason of its own and carries those
// the file declares for the element its attribute is on (go-fast-core's
// documentation, note types). One added with that element's frame gets them
// here. One a block holds until it ends (sink.after) is added with the
// block's frame, which may not have them all: an element with a
// "display" taken into the text of a cell or of a block (nested) makes
// no block, and its frame alone knows what it declares. Such a note is
// therefore given its element's reasons when it is made (attrNotes,
// endInline), and those of the block's frame are added here.
func (e *Engine) add(b gofastcore.Block, f *frame, own bool) blockRef {
	// paid: the table whose block this is (addTable), which has taken
	// the cost of its rows from the budget already and is given with
	// the rows read even where reading has stopped.
	paid := e.paying
	e.paying = nil
	if e.out.Stopped && paid == nil {
		return blockRef{}
	}
	var marked uint64 // the label this block takes, whose notes follow it
	if e.label != nil && b.Kind != gofastcore.KindNote && !(own && f != nil && f.outOfLine) {
		// A waiting label marks this block; one that cannot be its
		// marker (the block has one, or is a table or image) is a block
		// of its own before it, so that no label text is lost.
		if b.Marker != "" || b.Kind == gofastcore.KindTable || b.Kind == gofastcore.KindImage {
			e.flushLabel()
		} else {
			b.Marker, marked = e.label.text, e.label.id
			e.label = nil
		}
	}
	if b.Origin == 0 {
		b.Origin = gofastcore.OriginNative
	}
	if f != nil {
		b.Display |= f.display
	}
	attrs := b.Attrs
	set := func(k, v string) {
		if attrs == nil {
			attrs = map[string]string{}
		}
		attrs[k] = v
	}
	frames, marks := e.frames, e.marks
	if e.within > 0 && e.within < len(frames) {
		frames = frames[:e.within]
		marks = marks[:min(len(marks), max(e.frames[e.within].marks, 0))]
	}
	for _, m := range marks {
		set(m.k, m.v)
	}
	// A container's attrs go to the first block made inside it.
	for i := range frames {
		if b.Attrs[gofastcore.AttrStored] != "" || b.Origin == gofastcore.OriginInferred && b.Kind == gofastcore.KindNote {
			break
		}
		c := &frames[i]
		if len(c.firstSet) > 0 && !c.first.ok() {
			for _, x := range c.firstSet {
				set(x.k, x.v)
			}
			c.first = blockRef{e.out.Part, len(e.out.Part.Blocks)}
		} else if !c.first.ok() && c.rule != nil && hasUse(c.slots, useFirst) {
			c.first = blockRef{e.out.Part, len(e.out.Part.Blocks)}
		}
	}
	if own && f != nil {
		for _, x := range f.own {
			set(x.k, x.v)
		}
		if b.Loc.Anchor == "" {
			b.Loc.Anchor = f.anchor
		}
	}
	if b.Loc.Anchor == "" {
		depth := len(frames) + 1
		if own && f != nil {
			depth = e.depthOf(f)
		}
		for _, v := range slices.Backward(e.anchors) {
			if v.depth < depth {
				set(AttrAnchorParent, v.v)
				break
			}
		}
	}
	if b.Kind == gofastcore.KindHeading && b.Level > 6 {
		set("level", strconv.Itoa(int(b.Level)))
		b.Level = 6
		e.clamped++
	}
	if v, ok := attrs["language"]; ok && b.Kind == gofastcore.KindCode {
		// A code rule's "attrs" may name the language (the profile
		// checks no other rule does): core's Block.Language.
		b.Language = v
		delete(attrs, "language")
	}
	b.Attrs = attrs
	cost := gofastcore.BlockCost + len(b.Text) + len(b.Marker) + len(b.Language)
	for k, v := range b.Attrs {
		cost += len(k) + len(v)
	}
	if b.Table != nil {
		for _, row := range b.Table.Rows {
			cost += gofastcore.RowCost
			for _, c := range row {
				cost += gofastcore.CellCost + len(c)
			}
		}
		for _, d := range b.Table.Cells {
			cost += gofastcore.DetailCost + len(d.Href)
		}
	}
	for _, s := range b.Spans {
		cost += len(s.Href)
	}
	if b.Image != nil {
		cost += len(b.Image.Href) // a link target, as a span's
	}
	if paid != nil {
		if !e.payTable(paid, &b, cost) {
			return blockRef{}
		}
	} else if !e.out.Budget.Take(cost) {
		e.out.Stopped = true
		return blockRef{}
	}
	e.out.Append(b)
	ref := blockRef{e.out.Part, len(e.out.Part.Blocks) - 1}
	if n := len(e.scopes); n > 0 {
		e.follow(ref, e.scopes[n-1])
	}
	e.placed(marked, ref)
	if e.docs && b.Attrs[gofastcore.AttrStored] == "" {
		e.noteBlock(ref, b.Kind == gofastcore.KindHeading)
	}
	return ref
}

func hasUse(ss []slot, u useKind) bool {
	for i := range ss {
		if ss[i].use == u && !ss[i].filled {
			return true
		}
	}
	return false
}

func (e *Engine) depthOf(f *frame) int {
	for i := range e.frames {
		if &e.frames[i] == f {
			return i + 1
		}
	}
	return len(e.frames)
}

// patch sets an attribute on a block made already, from the budget.
func (e *Engine) patch(r blockRef, k, v string) {
	if !r.ok() || v == "" || e.out.Stopped {
		return
	}
	if !e.out.Budget.Take(len(k) + len(v)) {
		e.out.Stopped = true
		return
	}
	b := r.get()
	if b.Attrs == nil {
		b.Attrs = map[string]string{}
	}
	b.Attrs[k] = v
}

// finish ends the text of s: the text, with what cleaning counted in it
// noted, and its spans.
func (e *Engine) finish(s *sink) (string, []gofastcore.Span) {
	text, spans, _ := s.b.Finish()
	return e.out.Cleaned.Note(text, s.b.Counts()), spans
}

// finishSink makes the block of a sink, with the notes that follow it.
func (e *Engine) finishSink(s *sink, f *frame, kind gofastcore.Kind, origin gofastcore.Origin, end int64) blockRef {
	var ref blockRef
	if s.auto && e.label != nil {
		// The file's label numbers the item, not the list's count.
		s.marker, s.auto = "", false
	}
	fromValue := false
	if kind == gofastcore.KindListItem && s.b.Len() == 0 && f != nil && f.hasVal && f.val != "" && s.pieces == 0 && !s.done {
		s.b.Append([]byte(f.val), false)
		e.absorb(&s.b, f.val)
		fromValue = true
	}
	if text, spans := e.finish(s); text != "" || s.marker != "" && !s.auto {
		if text == "" {
			// A block whose only text is its label: the label is its text.
			text, s.marker = s.marker, ""
		}
		b := gofastcore.Block{Kind: kind, Origin: origin, Text: text, Marker: s.marker,
			Loc: gofastcore.Location{Offset: s.pieceAt, Length: max(end-s.pieceAt, 0)}, Spans: spans}
		if origin == gofastcore.OriginInferred {
			b.Loc.Element = e.pathTo(f)
		}
		if kind == gofastcore.KindListItem {
			b.Level = uint8(min(max(f.ld, 1), 255))
			b.Ordered = e.orderedItem(f)
			if fromValue && f.valAttr != "" {
				b.Attrs = map[string]string{generic.AttrAttribute: f.valAttr}
			}
		}
		if kind == gofastcore.KindHeading {
			b.Level = uint8(min(e.level(f), 255))
		}
		e.kindAttrs(&b, f)
		ref = e.add(b, f, origin == gofastcore.OriginNative)
		e.placed(s.id, ref)
	} else if n := len(e.scopes); n > 0 {
		// No block: what was to follow it follows what it would have.
		e.rekey(s.id, e.scopes[n-1])
	}
	for _, b := range s.after {
		e.add(b, f, false)
	}
	s.after = nil
	return ref
}

func (e *Engine) orderedItem(f *frame) bool {
	i := e.depthOf(f) - 2
	return i >= 0 && e.frames[i].ordered && e.frames[i].rule != nil && e.frames[i].rule.As == profile.AsList
}

func (e *Engine) kindAttrs(b *gofastcore.Block, f *frame) {
	if b.Kind == gofastcore.KindQuote {
		q := 1
		if f != nil {
			q = f.quotes
		}
		b.Level = uint8(min(max(q, 1), 255))
	}
	if f == nil || f.rule == nil {
		return
	}
	r := f.rule
	set := func(k, v string) {
		if b.Attrs == nil {
			b.Attrs = map[string]string{}
		}
		b.Attrs[k] = v
	}
	if r.Language != "" {
		b.Language = r.Language
	}
	if r.Notation != "" {
		set("notation", r.Notation)
	}
	if r.As == profile.AsNote {
		set(gofastcore.AttrNoteType, r.NoteType)
	}
}

func (e *Engine) pathTo(f *frame) string {
	n := e.depthOf(f)
	saved := e.frames
	e.frames = e.frames[:n]
	p := e.path()
	e.frames = saved
	return p
}

// level is the level of the heading made by f.
func (e *Engine) level(f *frame) int {
	r := f.rule
	switch {
	case r == nil:
		return 1
	case r.Level.Nesting:
		return max(e.p.HeadingBase+f.sections-1, 1)
	case r.Level.Attr != nil:
		return max(f.counter, 1) // read at the start into counter
	case r.Level.Fixed > 0:
		return r.Level.Fixed
	}
	return 1
}

// Text implements xmlread.Handler.
func (e *Engine) Text(r *xmlread.Reader, t []byte, start, end int64) {
	if len(e.frames) > 0 && e.top().role == roleSkip {
		return
	}
	s := e.active()
	if s == nil {
		if spaceOnly(t) || len(e.frames) == 0 {
			return
		}
		e.flushHeld()
		s = e.newStray(start)
	}
	if s.structure {
		if spaceOnly(t) {
			return
		}
		lv := &s.levels[len(s.levels)-1]
		if !lv.open && len(s.levels) > 1 {
			s.sb = append(s.sb, '(')
			lv.open = true
		} else if lv.items {
			s.sb = append(s.sb, ", "...)
		}
		lv.items = true
		// Cleaned before it is quoted: quoting writes a character that is
		// not printable as an escape.
		q, n := clean.StringCounts(t, clean.Trim)
		s.sb = strconv.AppendQuote(s.sb, q)
		e.boundStruct(s)
		if !s.cut {
			s.sbCounts.Add(n)
		}
		return
	}
	preserve := s.verbatim
	if el := r.Top(); el != nil {
		preserve = preserve || el.Preserve
	}
	if s.owed != "" {
		if spaceOnly(t) && !preserve {
			// White space after the number is one with the space the
			// number ends with.
			return
		}
		e.flushOwed(s)
	}
	if e.doc != nil && s == e.doc.sink {
		// A document rule's text: handed over (up to MaxAttachmentBytes),
		// and gathered as its fallback paragraph, cut at MaxCellBytes.
		e.docText(t)
		if s.cut {
			return
		}
	}
	if s.cut {
		return
	}
	if s.restart && !spaceOnly(t) {
		s.restart, s.pieceAt = false, start
	}
	// Character data: what comes next is not next to an element.
	e.after, e.owe = nil, nil
	switch within := generic.MaxCellBytes - s.b.Len(); {
	case e.doc != nil && s == e.doc.sink:
		// What is handed over has its own bound; only the fallback text
		// is cut here, or where the text budget ends.
		if within <= e.out.Room(&s.b, 0) {
			s.cut = s.b.AppendWithin(t, preserve, within)
		} else {
			e.out.Write(&s.b, t, preserve, 0)
		}
	case e.blockSink(s):
		// A block is whole however long, within the text budget.
		e.out.Write(&s.b, t, preserve, 0)
	case s.b.AppendWithin(t, preserve, within):
		// A cell, a value or a label is cut at its bound.
		s.cut = true
		e.TextCut++
	}
	s.end = max(s.end, end)
	if !spaceOnly(t) {
		s.fresh = false
	}
}

func spaceOnly(t []byte) bool {
	for _, c := range t {
		if c != ' ' && c != '\t' && c != '\n' && c != '\r' {
			return false
		}
	}
	return true
}

// sinkFrame returns the frame whose element opened s, or nil.
func (e *Engine) sinkFrame(s *sink) *frame {
	for i := len(e.frames) - 1; i >= 0; i-- {
		if e.frames[i].sink == s {
			return &e.frames[i]
		}
	}
	return nil
}

// blockSink reports whether s makes a block of its own, whose text is
// never cut, rather than a cell, a value or a label.
func (e *Engine) blockSink(s *sink) bool {
	if s.kind == skStray {
		return true
	}
	f := e.sinkFrame(s)
	return f != nil && (s.kind == skBlock || s.kind == skItem || s.kind == skHeading) && f.capture == nil && f.rule != nil &&
		f.rule.As != profile.AsLabel && f.rule.DuplicateOf == ""
}

// givePiece gives a block's text so far as a block of its own, when the
// sink is one that makes a block (a part starts inside it); it reports
// whether it did.
func (e *Engine) givePiece(s *sink, at int64) bool {
	f := e.sinkFrame(s)
	switch {
	case s.kind == skStray:
		f = &e.frames[min(e.strayAt, len(e.frames)-1)]
		e.piece(s, f, gofastcore.KindParagraph, gofastcore.OriginInferred, at)
	case e.blockSink(s):
		kind := gofastcore.KindParagraph
		switch f.rule.As {
		case profile.AsHeading:
			kind = gofastcore.KindHeading
		case profile.AsItem:
			kind = gofastcore.KindListItem
		case profile.AsBlock:
			kind = f.rule.Kind
		case profile.AsNote:
			kind = gofastcore.KindNote
		}
		e.piece(s, f, kind, gofastcore.OriginNative, at)
	default:
		return false
	}
	return true
}

// breakOpen finishes the open block before a part that starts inside it:
// its text so far is a block, and text after the part starts a new block
// (not a continued piece: it is in another part). It reports false for a
// sink that makes no block of its own (a cell, a value), which the part
// is then read into as before.
func (e *Engine) breakOpen(at int64) bool {
	s := e.cur
	e.flushOwed(s)
	if s.structure {
		return false
	}
	if s.b.Len() == 0 && s.marker != "" && !s.auto && s.kind != skCell && s.kind != skCapture && s.kind != skStray {
		// A label that marks a block with no text yet (the block's text
		// so far is empty, as after an earlier break) is its text: the
		// piece made here holds it, so it is not lost.
		s.b.Append([]byte(s.marker), false)
		e.absorb(&s.b, s.marker)
		s.marker = ""
	}
	if !e.givePiece(s, at) {
		return false
	}
	s.pieces, s.restart = 0, true
	return true
}

// piece gives the block's text so far as a block, when a part starts
// inside it (breakOpen): what follows is a block of the new part.
func (e *Engine) piece(s *sink, f *frame, kind gofastcore.Kind, origin gofastcore.Origin, at int64) {
	if s.b.Len() > 0 {
		text, spans := e.finish(s)
		s.opened = 0
		if text != "" {
			b := gofastcore.Block{Kind: kind, Origin: origin, Text: text, Marker: s.marker,
				Loc: gofastcore.Location{Offset: s.pieceAt, Length: max(at-s.pieceAt, 0)}, Spans: spans}
			if origin == gofastcore.OriginInferred {
				b.Loc.Element = e.pathTo(f)
			}
			if kind == gofastcore.KindListItem {
				b.Level = uint8(min(max(f.ld, 1), 255))
			}
			if kind == gofastcore.KindHeading {
				b.Level = uint8(min(e.level(f), 255))
			}
			e.kindAttrs(&b, f)
			r := e.add(b, f, s.pieces == 0)
			e.placed(s.id, r)
			if s.pieces == 0 && f != nil {
				f.ref = r
			}
			s.marker = ""
			s.pieces++
			s.pieceAt = at
		}
	}
	if s.kind == skItem {
		s.done = true
	}
}

// Comment implements xmlread.Handler: a comment is a note marked stored,
// at its place.
func (e *Engine) Comment(r *xmlread.Reader, t []byte, final bool, start, end int64) {
	if !e.inCom {
		e.inCom, e.comStart = true, start
		e.com.Reset()
		if e.doc != nil {
			e.doc.comment(nil, true, false)
		}
	}
	if e.doc != nil {
		e.doc.comment(t, false, final)
	}
	// The comment is whole however long, within the text budget.
	e.out.Write(&e.com, t, true, 0)
	if final {
		e.comment(e.out.Text(&e.com), end)
		e.com.Reset()
		e.inCom = false
	}
}

func (e *Engine) comment(text string, end int64) {
	if text == "" {
		return
	}
	b := gofastcore.Block{Kind: gofastcore.KindNote, Text: text,
		Attrs: map[string]string{gofastcore.AttrStored: gofastcore.StoredMarkupComment},
		Loc:   gofastcore.Location{Offset: e.comStart, Length: max(end-e.comStart, 0)}}
	if d := e.doc; d != nil && len(d.notes) < generic.MaxPendingBlocks {
		// Inside a document rule's element: the child's, unless its text
		// stays in the body (endDocument).
		d.notes = append(d.notes, b)
		return
	}
	if s := e.active(); s != nil {
		// It follows the block it stands in; past the bound on the notes
		// waiting for it, it is left out.
		if len(s.after) < generic.MaxPendingBlocks {
			s.after = append(s.after, b)
		} else {
			e.NotesCut++
		}
		return
	}
	var f *frame
	if len(e.frames) > 0 {
		f = e.top()
	}
	e.add(b, f, false)
}

// EndElement implements xmlread.Handler.
func (e *Engine) EndElement(r *xmlread.Reader, el *xmlread.Element, start, end int64) {
	n := len(e.frames)
	if n == 0 {
		return
	}
	f := &e.frames[n-1]
	if len(f.with) > 0 {
		e.writeWith(r, f, start)
	}
	var ref blockRef
	switch {
	case f.role == roleSkip:
	case f.role == roleDoc:
		e.docEnd(el)
	case f.isDoc:
		ref = e.endDocument(f, start, end)
	case f.capture != nil && f.structRoot:
		e.endCapture(f, end)
	case f.capture != nil:
		if s := e.cur; s != nil && s.structure {
			e.structEnd(s)
		}
	case f.role == roleInline:
		e.endInline(f, end)
		if f.rule != nil && f.rule.As == profile.AsLabel && e.cur != nil {
			// A label read inline is followed by a space; one that starts
			// a line (an item's) keeps the line open for what follows.
			e.cur.b.Space()
			e.cur.fresh = f.labelFresh
		}
	case f.cals != "":
		e.calsEnd(f, f.start, end)
	case f.pair && f.rule == nil:
		e.endPair(f, end)
	default:
		ref = e.endRule(f, end)
	}
	if f.spaced != nil && f.spaced == e.active() {
		if f.spaceAlways {
			f.spaced.b.Space()
		} else {
			e.owe, e.oweGen = f.spaced, f.spaced.gen
		}
	}
	if f.broken != nil && f.broken == e.active() {
		e.flushOwed(f.broken)
		e.lineBreak(f.broken, true)
	}
	if f.held != nil {
		e.addHeld(f.held)
		f.held = nil
	}
	if e.stray != nil && e.strayAt >= n-1 {
		e.flushStray()
	}
	if e.label != nil && e.label.depth >= n-1 {
		e.flushLabel() // a label whose container ends with no block after it
	}
	e.release(f)
	if f.suspended || f.outOfLine {
		e.cur = f.resume
	}
	if e.listed != nil && f.rule != nil && f.rule.As == profile.AsSection && f.rule.Listed {
		e.flushListed(f)
	}
	if len(f.waiting) > 0 && !f.secFirst.ok() && f.rule != nil && f.rule.As == profile.AsSection {
		e.flushWaiting(f)
	}
	if len(f.kids) > 0 {
		e.endSection(f)
	}
	e.marks = e.marks[:min(f.marks, len(e.marks))]
	e.anchors = e.anchors[:min(f.anchors, len(e.anchors))]
	if p := e.parent(); p != nil {
		p.lastChild, p.lastRef = el.Local, ref
	}
	e.frames = e.frames[:n-1]
	// An element ended in the sink text now goes to (see after).
	if s := e.active(); s != nil {
		e.after, e.afterGen = s, s.gen
	} else {
		e.after = nil
	}
}

// withValues reads the values of the rule's "with" attributes of the
// element being started; they are written when it ends.
func (e *Engine) withValues(f *frame, rule *profile.Rule) {
	for _, w := range rule.With {
		if v, _ := e.value(w); v != "" {
			f.with = append(f.with, v)
		}
	}
}

// writeWith writes the "with" values after the element's text, in the
// sink its text went to, each set off by a space (BilledQuantity@unitCode:
// "2 C62"). They are text of the file, read from attributes.
func (e *Engine) writeWith(r *xmlread.Reader, f *frame, at int64) {
	var s *sink
	switch {
	case f.role == roleSkip || f.role == roleDoc:
		return
	case f.sink != nil:
		s = f.sink
	case f.role == roleInline:
		s = e.active()
	}
	if s == nil || s.structure {
		return
	}
	for _, v := range f.with {
		s.b.Space()
		e.textTo(r, s, v, at)
	}
	if f.role == roleInline {
		s.b.Space()
	}
}

// textTo writes v into s, as Text writes into the active sink.
func (e *Engine) textTo(r *xmlread.Reader, s *sink, v string, at int64) {
	cur, stray := e.cur, e.stray
	if e.cur != s {
		e.cur = s
	}
	n := s.b.Len()
	e.Text(r, []byte(v), at, at)
	if s.b.Len() > n {
		e.absorb(&s.b, v)
	}
	e.cur, e.stray = cur, stray
}

// inlineValue writes an inline rule's "value", an attribute of its own
// element, in place in the open block's text, as the element's text
// would be (TEI p/pb@n, Formex QUOT.START@CODE).
func (e *Engine) inlineValue(r *xmlread.Reader, rule *profile.Rule, el *xmlread.Element) {
	if v, _ := e.value(rule.Value); v != "" {
		e.Text(r, []byte(v), el.Start, el.Start)
		if s := e.active(); s != nil {
			e.absorb(&s.b, v)
		}
	}
}

func (e *Engine) endInline(f *frame, end int64) {
	s := f.span
	if s == nil || f.rule == nil || s.gen != f.spanGen {
		// No sink, or the block the inline began in was finished (its
		// sink is now another block's).
		return
	}
	s.end = max(s.end, end)
	if f.spanOn {
		if s.kind == skCell && s.href == "" && f.href != "" && len(s.b.OpenText(f.spanH)) > 0 {
			// A cell's link is in Table.Cells: its first.
			s.href = f.href
		}
		s.b.Close(f.spanH)
		f.spanOn = false
	}
	// A link with no text of its own (DocBook's xref, whose text a
	// processor makes from its target) has its address nowhere else.
	t := s.b.Text()
	empty := f.href != "" && len(clean.TrimSpaceBytes(t[min(f.textAt, len(t)):])) == 0
	if f.title == "" && len(f.own) == 0 && len(f.lits) == 0 && !empty {
		return
	}
	// What an inline element says besides its text and its address
	// follows the block it stands in, as other attribute notes do. Text a
	// reader is shown (a link's title, its tooltip) is a note of type
	// attribute naming the attribute, the link's address a link span over
	// it with Options.Spans: the shape go-fast-html and go-fast-odf give an
	// image map's areas. Values for programs (the attributes the rule
	// keeps: a type, an audience, a language, a code; the literal labels
	// of the rule, such as which of two readings is the correction; the
	// address of a link with no text, which a reader does not see) are
	// stored data, element_data, with the attribute or label in name:
	// they stay at their place, after the block, and the renderers leave
	// them out as any stored data.
	loc := gofastcore.Location{Offset: f.start, Length: max(end-f.start, 0)}
	put := func(b gofastcore.Block) {
		if len(s.after) < generic.MaxPendingBlocks {
			s.after = append(s.after, b)
		} else {
			e.NotesCut++
		}
	}
	if f.title != "" {
		b := gofastcore.Block{Kind: gofastcore.KindNote, Text: f.title, Loc: loc, Display: f.display,
			Attrs: map[string]string{gofastcore.AttrNoteType: gofastcore.NoteAttribute, generic.AttrAttribute: source(f.rule.Title, "title")}}
		if f.href != "" && e.opts.Spans {
			b.Spans = []gofastcore.Span{{Start: 0, End: len(f.title), Href: f.href}}
		}
		put(b)
	}
	data := func(text, name string) {
		put(gofastcore.Block{Kind: gofastcore.KindNote, Text: text, Loc: loc,
			Attrs: map[string]string{gofastcore.AttrStored: gofastcore.StoredElementData, gofastcore.AttrName: name}})
	}
	if empty {
		data(f.href, source(f.rule.Link, "href"))
	}
	for _, x := range f.own {
		data(x.v, x.src)
	}
	for _, x := range f.lits {
		data(x.v, x.k)
	}
}

// lineBreak writes a line break into a sink's text: one the markup
// writes (LineBreak), or a hard one that replaces the white space held
// before it. The builder keeps the spans open true.
func (e *Engine) lineBreak(s *sink, hard bool) {
	if hard {
		s.b.Break()
	} else {
		s.b.LineBreak()
	}
}

func (e *Engine) storedPart() *gofastcore.Part {
	if e.stored == nil {
		e.stored = &gofastcore.Part{Kind: gofastcore.PartStored}
	}
	return e.stored
}

func (e *Engine) addStored(b gofastcore.Block) {
	if e.out.Stopped {
		return
	}
	saved := e.out.Part
	e.out.Part = e.storedPart()
	b.Origin = gofastcore.OriginNative
	cost := gofastcore.BlockCost + len(b.Text)
	for k, v := range b.Attrs {
		cost += len(k) + len(v)
	}
	if e.out.Budget.Take(cost) {
		e.out.Part.Blocks = append(e.out.Part.Blocks, b)
	} else {
		e.out.Stopped = true
	}
	e.out.Part = saved
}

// endCapture ends an element read for a value, and gives the value where
// it goes.
func (e *Engine) endCapture(f *frame, end int64) {
	s := f.sink
	e.cur = f.prevCur
	var v string
	if s.structure {
		// boundStruct has counted the cut where the outline passed the
		// bound as written; where cleaning made it longer, it is counted
		// here.
		var n clean.Counts
		var cut bool
		v, n, cut = generic.CleanValue(string(s.sb), generic.MaxValueBytes)
		if cut && !s.cut {
			e.ValuesCut++
		}
		n.Add(s.sbCounts)
		v = e.out.Cleaned.Note(v, n)
	} else {
		v = e.out.Text(&s.b)
	}
	for _, b := range s.after {
		e.add(b, f, false)
	}
	e.putSink(s)
	f.sink = nil
	if f.captureOf < len(e.frames) {
		o := &e.frames[f.captureOf]
		if f.capRule != nil && v != "" && !o.secFirst.ok() {
			o.waiting = append(o.waiting, waitVal{text: v, rule: f.capRule, start: f.start, end: end})
		}
		e.fill(o, f.capture, v)
		e.listCaptured(f, f.captureOf, v, end)
		if o.rule != nil && o.rule.HeadingAnchor && f.capture.use == useAnchor && v != "" {
			// The child the section's anchor is read from is its
			// heading too (a PubMed record's PMID), where it stands.
			e.flushStray()
			e.add(gofastcore.Block{Kind: gofastcore.KindHeading, Text: v, Level: uint8(min(max(e.p.HeadingBase+o.sections-1, 1), 255)),
				Loc: gofastcore.Location{Offset: f.start, Length: max(end-f.start, 0), Anchor: v}}, o, true)
		}
		// Other uses the owner has for the same child (dila-juri's root
		// reads META/META_COMMUN/ID as its anchor and as Extra) get the
		// same value: a child is read once.
		if c := f.capture.v.Child; c != nil {
			for i := range o.slots {
				t := &o.slots[i]
				if t != f.capture && !t.filled && t.v.Child != nil && t.v.Child.Source == c.Source {
					t.filled = true
					e.fill(o, t, v)
				}
			}
		}
	}
}

// fill gives a value read from a child to the use its owner has for it.
func (e *Engine) fill(o *frame, s *slot, v string) {
	if v == "" {
		return
	}
	switch s.use {
	case useAttr:
		if o.ref.ok() {
			e.patch(o.ref, s.key, v)
		} else {
			o.own = append(o.own, kv{s.key, v, source(s.v, s.key)})
		}
	case useFirst:
		if o.first.ok() {
			e.patch(o.first, s.key, v)
		} else {
			o.firstSet = append(o.firstSet, kv{s.key, v, ""})
		}
	case useMark:
		// Blocks made inside the owner already, then those to come.
		if o.partAt == e.out.Part {
			for i := o.idxAt; i < len(o.partAt.Blocks); i++ {
				e.patch(blockRef{o.partAt, i}, s.key, v)
			}
		}
		e.marks = append(e.marks, mark{s.key, v, e.depthOf(o)})
	case useExtra:
		join := ""
		if o.rule != nil {
			join = o.rule.Join
		}
		e.setExtra(s.key, v, join)
	case useMarker:
		if o.sink != nil {
			o.sink.marker = v
		} else if o.ref.ok() {
			o.ref.get().Marker = v
		}
	case useAlt:
		if o.ref.ok() && !e.out.Stopped {
			if e.out.Budget.Take(len(v)) {
				o.ref.get().Text = v
			} else {
				e.out.Stopped = true
			}
		}
	case useID:
		if o.ref.ok() && o.ref.get().Image != nil {
			o.ref.get().Image.ID = v
		}
	case useName:
		if o.part != nil {
			o.part.Name = v
		}
	case useValue:
		o.val, o.hasVal = v, true
	case useCell:
		if o.owner != nil && o.rest {
			o.owner.columnCell(s.col, v, "")
		}
	case useLink:
		o.href = v
		e.relink(o)
	case useTitle:
		o.title = v
	case useAnchor:
		o.anchor = v
		e.lateAnchor(v, e.depthOf(o))
		if o.partAt == e.out.Part {
			// Blocks made inside the owner before its identifier came
			// (an RSS item's title before its guid) are given it too.
			for i := o.idxAt; i < len(o.partAt.Blocks); i++ {
				if b := &o.partAt.Blocks[i]; b.Loc.Anchor == "" && b.Attrs[AttrAnchorParent] == "" && b.Attrs[gofastcore.AttrStored] == "" {
					e.patch(blockRef{o.partAt, i}, AttrAnchorParent, v)
				}
			}
		}
	}
}

// lateAnchor records an anchor read from a child of the element at depth,
// known only when the child ends. It goes after the anchors of elements
// no deeper than depth, so that it outlives the elements still open
// between that element and the child (META/META_COMMUN/ID of dila-juri's
// root), which drop what was recorded after they started when they end.
func (e *Engine) lateAnchor(v string, depth int) {
	i := len(e.anchors)
	for i > 0 && e.anchors[i-1].depth > depth {
		i--
	}
	e.anchors = slices.Insert(e.anchors, i, anchorAt{v, depth})
	for k := depth; k < len(e.frames); k++ {
		// A captured element keeps everything (math.MaxInt).
		if a := e.frames[k].anchors; a >= i && a < math.MaxInt {
			e.frames[k].anchors++
		}
	}
}

// endRule ends an element whose rule makes or holds blocks.
func (e *Engine) endRule(f *frame, end int64) blockRef {
	r := f.rule
	if r == nil {
		return blockRef{}
	}
	if f.dup != nil && f.sink == nil && !f.hasVal {
		defer func() {
			if f.dup != nil {
				e.addHeld(f.dup)
			}
		}()
	}
	switch r.As {
	case profile.AsHeading, profile.AsBlock, profile.AsNote:
		kind := r.Kind
		switch r.As {
		case profile.AsHeading:
			kind = gofastcore.KindHeading
		case profile.AsNote:
			kind = gofastcore.KindNote
		}
		if f.sink == nil {
			if f.hasVal && f.val != "" {
				b := gofastcore.Block{Kind: kind, Text: f.val, Loc: gofastcore.Location{Offset: f.start, Length: max(end-f.start, 0)}}
				if f.valAttr != "" {
					b.Attrs = map[string]string{generic.AttrAttribute: f.valAttr}
				}
				if kind == gofastcore.KindHeading {
					b.Level = uint8(min(e.level(f), 255))
				}
				e.kindAttrs(&b, f)
				f.ref = e.add(b, f, true)
			}
			return f.ref
		}
		s := e.closeSink(f)
		if r.DuplicateOf != "" && s.pieces == 0 {
			e.holdDuplicate(f, s, kind, end)
		} else {
			f.ref = e.finishSink(s, f, kind, gofastcore.OriginNative, end)
		}
		e.putSink(s)
		e.matchDuplicate(f)
	case profile.AsItem:
		if f.sink != nil {
			s := e.closeSink(f)
			f.ref = e.finishSink(s, f, gofastcore.KindListItem, gofastcore.OriginNative, end)
			e.putSink(s)
		} else if f.ref.ok() {
			l := f.ref.get()
			l.Loc.Length = max(end-l.Loc.Offset, 0)
		}
	case profile.AsLabel:
		s := e.closeSink(f)
		text, id := e.out.Text(&s.b), s.id
		e.keepAfter(s, f)
		e.putSink(s)
		if o := e.cur; o != nil && o.kind != skCapture && o.kind != skStray {
			e.rekey(id, o.id) // the label's notes follow the block it marks
		}
		if text == "" {
			break
		}
		if o := e.cur; o != nil && o.kind != skCapture && o.kind != skStray {
			if o.marker == "" || o.auto {
				// The file's label is the marker; an ordered list's
				// generated number gives way to it.
				o.marker, o.auto = text, false
			}
			break
		}
		e.flushLabel()
		e.label = &labelAt{text: text, depth: len(e.frames) - 2, start: f.start, end: end, id: id}
	case profile.AsCell:
		if f.sink != nil {
			s := e.closeSink(f)
			if t := f.owner; t != nil && r.Column > 0 {
				t.columnCell(f.col, e.out.Text(&s.b), s.href)
			} else if t != nil {
				t.endCell(e.out.Text(&s.b), s.href)
			}
			e.afterTable(s, f)
			e.putSink(s)
		}
	case profile.AsRow:
		e.endRest(f)
		if t := f.owner; t != nil {
			e.endRowOf(f, t)
			t.rowDone(f.start, end, f.anchor)
		}
	case profile.AsTable:
		if f.pair {
			e.endPair(f, end)
		}
		if r.OneRow {
			e.endRest(f)
			if t := f.owner; t != nil {
				e.endRowOf(f, t)
				t.rowDone(f.start, end, "")
			}
		}
		e.flushStray()
		if t := f.table; t != nil && f.inNote {
			e.tableInNote(f, t, end)
		} else if t != nil {
			if b, ok := t.block(f.start, end); ok {
				f.ref = e.addTable(t, b, f, true)
				e.placed(t.id, f.ref)
				if r.Pairs != "" {
					f.secFirst = f.ref // where its children are linked
				}
			}
			if t.rest != nil {
				if b, ok := e.restBlock(t.rest); ok {
					e.addTable(t.rest, b, f, false)
				}
			}
		}
	case profile.AsSection:
		if t := f.table; t != nil {
			e.flushStray()
			if b, ok := t.block(f.start, end); ok {
				e.placed(t.id, e.addTable(t, b, f, false))
			}
		}
	case profile.AsImage:
		if f.ref.ok() {
			l := f.ref.get()
			l.Loc.Length = max(end-l.Loc.Offset, 0)
		}
	case profile.AsMetadata:
		v := f.val
		var id uint64
		if f.sink != nil {
			s := e.closeSink(f)
			v, id = e.out.Text(&s.b), s.id
			e.keepAfter(s, f)
			e.putSink(s)
		}
		// A note written in the title follows the title's heading.
		e.placed(id, e.metadata(f, v, end))
	case profile.AsStored:
		s := e.closeSink(f)
		if text := e.out.Text(&s.b); text != "" {
			e.addStored(gofastcore.Block{Kind: gofastcore.KindNote, Text: text,
				Attrs: map[string]string{gofastcore.AttrStored: r.StoredKind},
				Loc:   gofastcore.Location{Offset: f.start, Length: max(end-f.start, 0)}})
		}
		e.keepAfter(s, f)
		e.putSink(s)
	}
	return f.ref
}

// endRest writes a row's "rest" column, the row's content no column cell
// took.
func (e *Engine) endRest(f *frame) {
	if !f.rest || f.sink == nil {
		return
	}
	s := e.closeSink(f)
	if t := f.owner; t != nil {
		t.columnCell(f.rule.Rest-1, e.out.Text(&s.b), s.href)
	}
	for _, b := range s.after {
		e.add(b, f, false)
	}
	e.putSink(s)
}

// keepAfter gives the notes that followed a value's text (the attributes
// of elements with no rule, comments) a place, so that they are not
// lost with the sink: after the open block, else where the element
// stood.
func (e *Engine) keepAfter(s *sink, f *frame) {
	for _, b := range s.after {
		if o := e.active(); o != nil && o != s && len(o.after) >= generic.MaxPendingBlocks {
			e.NotesCut++ // past the bound on the notes waiting for the block
		} else if o != nil && o != s {
			o.after = append(o.after, b)
		} else {
			e.add(b, f, false)
		}
	}
	s.after = nil
}

func (e *Engine) closeSink(f *frame) *sink {
	s := f.sink
	e.flushOwed(s)
	e.cur = f.prevCur
	f.sink = nil
	return s
}

// holdDuplicate keeps the block of an element that may repeat a sibling
// (duplicate_of) until that sibling is known.
func (e *Engine) holdDuplicate(f *frame, s *sink, kind gofastcore.Kind, end int64) {
	text, spans := e.finish(s)
	p := e.parent()
	if p != nil && p.lastChild == f.rule.DuplicateOf && p.lastRef.ok() {
		// The sibling came first.
		if b := p.lastRef.get(); b.Text != text && text != "" {
			e.patch(p.lastRef, f.rule.Key, text)
		}
		for _, b := range s.after {
			e.add(b, f, false)
		}
		return
	}
	b := gofastcore.Block{Kind: kind, Text: text, Marker: s.marker,
		Loc: gofastcore.Location{Offset: s.pieceAt, Length: max(end-s.pieceAt, 0)}, Spans: spans}
	if kind == gofastcore.KindHeading {
		b.Level = uint8(min(e.level(f), 255))
	}
	e.kindAttrs(&b, f)
	if p == nil || text == "" {
		if text != "" {
			f.ref = e.add(b, f, true)
			e.placed(s.id, f.ref)
		}
		return
	}
	for _, x := range f.own {
		if b.Attrs == nil {
			b.Attrs = map[string]string{}
		}
		b.Attrs[x.k] = x.v
	}
	if f.anchor != "" {
		b.Loc.Anchor = f.anchor
	}
	p.held = &held{block: b, dupOf: f.rule.DuplicateOf, key: f.rule.Key}
	for _, a := range s.after {
		e.add(a, f, false)
	}
}

// matchDuplicate compares a block with the sibling held before it.
func (e *Engine) matchDuplicate(f *frame) {
	h := f.dup
	if h == nil {
		return
	}
	f.dup = nil
	if !f.ref.ok() {
		e.addHeld(h)
		return
	}
	if b := f.ref.get(); b.Text != h.block.Text {
		e.patch(f.ref, h.key, h.block.Text)
	}
}

func (e *Engine) addHeld(h *held) {
	var f *frame
	if len(e.frames) > 0 {
		f = e.top()
	}
	e.add(h.block, f, false)
}

// flushHeld writes out a held block before text that follows it.
func (e *Engine) flushHeld() {
	if len(e.frames) == 0 {
		return
	}
	if f := e.top(); f.held != nil {
		h := f.held
		f.held = nil
		e.addHeld(h)
	}
}

// flushLabel writes a label no block took as a paragraph of its own.
func (e *Engine) flushLabel() {
	l := e.label
	if l == nil {
		return
	}
	e.label = nil
	var f *frame
	if l.depth >= 0 && l.depth < len(e.frames) {
		f = &e.frames[l.depth]
		e.within = l.depth + 1
		defer func() { e.within = 0 }()
	}
	e.placed(l.id, e.add(gofastcore.Block{Kind: gofastcore.KindParagraph, Text: l.text,
		Loc: gofastcore.Location{Offset: l.start, Length: max(l.end-l.start, 0)}}, f, false))
}

// around returns the innermost element of the given local name around the
// one that ends, nil for none or no name.
func (e *Engine) around(name string) *frame {
	if name == "" {
		return nil
	}
	for i := len(e.frames) - 2; i >= 0; i-- {
		if e.frames[i].name.Local == name {
			return &e.frames[i]
		}
	}
	return nil
}

// metadata sets a metadata field. It returns the heading a title rule
// with "also_heading" made, if any.
func (e *Engine) metadata(f *frame, v string, end int64) (heading blockRef) {
	r := f.rule
	if v == "" {
		return
	}
	if r.Listed {
		switch {
		case r.Value == nil:
			e.list("", v, f.start, end)
		case r.Value.Child == nil && r.Value.Attr.Local != "":
			e.list(r.Value.Attr.Local, v, f.start, end)
		}
	}
	m := &e.Meta
	switch r.Field {
	// A field that holds one value takes the first; the others go to
	// Extra under the field's name, so that none is lost.
	case "title":
		switch {
		case m.Title == "":
			m.Title = v
		case r.AlsoHeading == 0:
			e.setExtra("title", v, r.Join)
		}
		if r.AlsoHeading > 0 {
			heading = e.add(gofastcore.Block{Kind: gofastcore.KindHeading, Level: uint8(r.AlsoHeading), Text: v,
				Loc: gofastcore.Location{Offset: f.start, Length: max(end-f.start, 0)}}, f, true)
		}
	case "author":
		if of := e.around(r.OneOf); of != nil {
			if n := len(m.Authors); of.named && n > 0 {
				if first := m.Authors[n-1]; v != first {
					e.setExtra(r.Key, first+" / "+v, r.Join)
				}
				break
			}
			of.named = true
		} else if n := len(e.frames); n > 1 {
			e.frames[n-2].named = true
		}
		if len(m.Authors) < 1000 {
			m.Authors = append(m.Authors, v)
		} else {
			e.ValuesCut++
		}
	case "keyword":
		if len(m.Keywords) < 1000 {
			m.Keywords = append(m.Keywords, v)
		} else {
			e.ValuesCut++
		}
	case "subject":
		if m.Subject == "" {
			m.Subject = v
		} else {
			e.setExtra("subject", v, r.Join)
		}
	case "language":
		if m.Language == "" && len(v) <= generic.MaxLangBytes {
			m.Language = v
		} else {
			e.setExtra("language", v, r.Join)
		}
	case "created", "modified":
		t, ok := parseDate(v)
		switch {
		case r.Field == "created" && ok && m.Created.IsZero():
			m.Created = t
		case r.Field == "modified" && ok && m.Modified.IsZero():
			m.Modified = t
		default:
			e.setExtra(r.Field, v, r.Join)
			if !ok {
				e.keptDate(f.qname, r.Field)
			}
		}
	case "description":
		e.setExtra("description", v, r.Join)
	case "application":
		// The program that made the file is metadata only (core v0.2.0).
		if m.Application == "" {
			m.Application = v
		} else {
			e.setExtra("application", v, r.Join)
		}
	case "extra":
		e.setExtra(r.Key, v, r.Join)
	}
	return heading
}

// KeptDate is a date a "metadata" rule of field created or modified read
// that is not a date that can be read: Element is the name of its element
// as the file writes it, and Key its key in Metadata.Extra, where it is
// kept as written.
type KeptDate struct {
	Element, Key string
}

// MaxDatesKept bounds the dates listed in Engine.DatesKept: an element
// name and a key are listed once, and a profile's rules name few.
const MaxDatesKept = 64

// keptDate records that the date of the element named name was kept as
// written in Metadata.Extra under key.
func (e *Engine) keptDate(name, key string) {
	d := KeptDate{Element: generic.CleanName(generic.CutString(name, generic.MaxNameBytes)), Key: key}
	if len(e.DatesKept) < MaxDatesKept && !slices.Contains(e.DatesKept, d) {
		e.DatesKept = append(e.DatesKept, d)
	}
}

// parseDate reads a date as the formats the profiles read write it. A
// date with no time is the start of its day (00:00:00), in the zone it
// names (the xsd:date 2025-01-14+01:00 is 2025-01-14T00:00:00+01:00,
// 2025-01-14Z is 2025-01-14T00:00:00Z), in UTC when it names none.
func parseDate(s string) (time.Time, bool) {
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05", "2006-01-02", "2006-01-02Z07:00"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, true
		}
	}
	// The extended form with a space where ISO 8601 has the T (RFC 3339
	// allows it), with or without seconds and zone: 2022-07-11 18:33,
	// 2016-04-13 04:52:21+00:00 (as agencies write NITF's date.issue@norm).
	if len(s) >= 16 && s[10] == ' ' && s[4] == '-' {
		for _, layout := range []string{"2006-01-02 15:04:05Z07:00", "2006-01-02 15:04:05", "2006-01-02 15:04Z07:00", "2006-01-02 15:04"} {
			if t, err := time.Parse(layout, s); err == nil {
				return t, true
			}
		}
	}
	// ISO 8601 basic date and time, YYYYMMDDThhmmss with Z, a numeric
	// offset or no zone (NITF's date.issue@norm).
	if len(s) >= 15 && s[8] == 'T' && strings.Trim(s[:8], "0123456789") == "" {
		for _, layout := range []string{"20060102T150405Z0700", "20060102T150405"} {
			if t, err := time.Parse(layout, s); err == nil {
				return t, true
			}
		}
	}
	// ISO 8601 basic calendar date, YYYYMMDD (UN/CEFACT format 102, as CII
	// writes it): eight digits and nothing else.
	if len(s) == 8 && strings.Trim(s, "0123456789") == "" {
		if t, err := time.Parse("20060102", s); err == nil {
			return t, true
		}
	}
	// RFC 822 (RSS), with a numeric offset or GMT, UT or Z: a zone
	// abbreviation other than these does not say its offset.
	for _, z := range []string{" GMT", " UT", " Z"} {
		if strings.HasSuffix(s, z) {
			s = s[:len(s)-len(z)] + " +0000"
		}
	}
	for _, layout := range []string{"Mon, 2 Jan 2006 15:04:05 -0700", "2 Jan 2006 15:04:05 -0700", "Mon, 2 Jan 2006 15:04 -0700"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// Finish ends the reading at offset end.
func (e *Engine) Finish(end int64) {
	if e.inCom {
		e.comment(e.out.Text(&e.com), end)
		e.inCom = false
	}
	for len(e.frames) > 0 {
		e.EndElement(nil, &xmlread.Element{}, end, end)
	}
	e.flushStray()
	e.flushLabel()
	e.flushListed(nil)
	e.flushExtra()
	e.picturesAlone()
	e.altNotes(true)
	e.order()
	e.altNotes(false)
}

// PartWarnings writes the engine's warnings about part p.
func (e *Engine) PartWarnings(p *gofastcore.Part) {
	if len(e.unmapped) > 0 {
		p.Warn(gofastcore.SeverityInfo, WarnUnmappedElements, "elements with no rule in the profile, read generically: "+names(e.unmapped))
	}
	if len(e.unmappedAttrs) > 0 {
		// Their values are left out of the output: never info (core v0.2.0).
		p.Warn(gofastcore.SeverityWarning, WarnUnmappedAttributes, "attributes no rule of the profile reads: "+names(e.unmappedAttrs))
	}
	if len(e.skipped) > 0 {
		// Left out of the output: never info (core v0.2.0).
		p.Warn(gofastcore.SeverityWarning, WarnSkipped, "elements left out by the profile's skip rules: "+names(e.skipped))
	}
	if e.clamped > 0 {
		p.Warn(gofastcore.SeverityInfo, gofastcore.WarnHeadingLevelClamped,
			fmt.Sprintf("%d headings deeper than level 6 have level 6, their level in Attrs[\"level\"]", e.clamped))
	}
	// Worded by core's UnreadContentMessage, as in every go-fast library.
	if msg := gofastcore.UnreadContentMessage([]gofastcore.Unread{{N: e.mathml,
		One: "MathML formula (its text kept as plain text)", Many: "MathML formulas (their text kept as plain text)"}}); msg != "" {
		p.Warn(gofastcore.SeverityWarning, gofastcore.WarnInputUnreadContent, msg)
	}
}

// Warning codes of the engine.
const (
	WarnUnmappedElements   = "xml.unmapped_elements"
	WarnUnmappedAttributes = "xml.unmapped_attributes"
	WarnSkipped            = "xml.skipped_elements"
)

// MaxNamesListed bounds the names a warning lists.
const MaxNamesListed = 100

func names(m map[string]int) string {
	type nc struct {
		n string
		c int
	}
	var l []nc
	total := 0
	for k, v := range m {
		l = append(l, nc{k, v})
		total += v
	}
	sort.Slice(l, func(i, j int) bool {
		if l[i].c != l[j].c {
			return l[i].c > l[j].c
		}
		return l[i].n < l[j].n
	})
	var b strings.Builder
	fmt.Fprintf(&b, "%d in all", total)
	for i, x := range l {
		if i == MaxNamesListed {
			fmt.Fprintf(&b, "; and %d other names", len(l)-i)
			break
		}
		sep := "; "
		if i == 0 {
			sep = ": "
		}
		fmt.Fprintf(&b, "%s%s (%d)", sep, generic.CleanName(generic.CutString(x.n, generic.MaxNameBytes)), x.c)
	}
	return b.String()
}
