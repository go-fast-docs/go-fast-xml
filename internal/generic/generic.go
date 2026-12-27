// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

// Package generic builds blocks from XML with no knowledge of its schema
// (docs/generic.md), and holds the part writer every consumer of
// element events shares.
//
// An element that directly contains character data other than white
// space is a text element: one inferred paragraph with its own text and
// that of its descendants in document order. An element that holds only
// elements is a container and has no block of its own. A text element
// inside another is part of the outer one's block.
//
// Whether an element is a text element is known only when its direct
// text comes, which may follow child elements whose own blocks are
// already made. Those blocks wait in a queue while any ancestor is
// undecided, and are taken into the ancestor's block if it turns out to
// be a text element. The queue, as every block, is bounded by the text
// budget: what waits is text the document will hold. When the text that
// waits, or the block being built, would pass what the budget has left,
// the text is cut there and reading stops (Out.Full); no block is cut
// into pieces (go-fast is not a text splitter: go-fast-core's documentation,
// Series conventions).
package generic

import (
	"bytes"
	"math"
	"slices"
	"sync"
	"unsafe"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/charset"
	"github.com/go-fast-docs/go-fast-core/clean"
	"github.com/go-fast-docs/go-fast-core/xmlscan"
	"github.com/go-fast-docs/go-fast-xml/internal/xmlread"
)

// Fixed bounds. What they cut is reported with limit.exceeded.
const (
	// MaxNameBytes bounds an element or attribute name as it appears in
	// Attrs and Loc.Element.
	MaxNameBytes = 256
	// MaxPathBytes bounds Loc.Element, the path of names from the root:
	// MaxNameBytes times 16.
	MaxPathBytes = MaxNameBytes * 16
	// MaxValueBytes bounds the text of an attribute's note and an anchor.
	MaxValueBytes = 1 << 20
	// MaxCellBytes bounds a text that is not a block of its own: a table
	// cell, a value, a label, and an embedded document's fallback text
	// (its content handed over has the engine's MaxAttachmentBytes). A longer one is cut there (limit.exceeded). A block
	// is never cut: it is bounded only by the text budget.
	MaxCellBytes = 1 << 20
	// MaxPendingBlocks bounds the notes (attribute notes, comments) that
	// wait for the block they stand in, which follow it once it ends:
	// past it, further notes of that block are left out (Out.NotesCut).
	MaxPendingBlocks = 8192
	// MaxLangBytes bounds the root's xml:lang taken for the document's
	// language; a longer one is an attribute note.
	MaxLangBytes = 64
)

// Keys of Block.Attrs this library writes.
const (
	// AttrAttribute is the name of the attribute an attribute note holds,
	// as written.
	AttrAttribute = "attribute"
)

// Out writes blocks to a part within the text budget, and counts what
// the text conventions and the fixed bounds did.
type Out struct {
	Part   *gofastcore.Part
	Budget *gofastcore.TextBudget
	// Cleaned keeps what cleaning did to the strings made of the file's
	// text.
	Cleaned Cleaned
	// Stopped is set when the text budget is spent; StoppedAt is the
	// offset reading had reached.
	Stopped   bool
	StoppedAt int64
	// Full is set when text being read would pass what the budget has
	// left: it is cut there, reading stops, and what is open is written
	// out as far as the budget goes.
	Full bool
	// Counts of cuts by the fixed bounds.
	NamesCut, PathsCut, ValuesCut int
	// NotesCut counts the notes left out because MaxPendingBlocks notes
	// already waited for the block they stand in.
	NotesCut int
	// TableCuts has the first MaxTableCuts tables reading stopped in,
	// each given with the rows read whole before that. TablesCut counts
	// those known to have lost a row (TableCut.Dropped), TablesOpen the
	// others.
	TablesCut, TablesOpen int
	TableCuts             []TableCut
	// Hint is the room for blocks the part is given when its first block
	// is added (see BlocksHint); zero lets the part grow from nothing.
	Hint int
	// Size is the size of the input and Pos, when set, returns how far
	// reading is in it: a part that is full grows to what they say it
	// will hold (see Append).
	Size int64
	Pos  func() int64
	// grownAt is where reading was when the part last grew.
	grownAt int64
	// lent is the part whose blocks are built in a kept array, and most
	// the most blocks it has held (see Settle).
	lent *gofastcore.Part
	most int
	// Scanner, when set, is the scanner of the reading: Append counts in
	// EntityBlocks the blocks it appends while the scanner reads the
	// replacement of an entity reference, which the decode budget pays
	// for (docs/encodings.md, Entities).
	Scanner      *xmlscan.Scanner
	EntityBlocks int64
	// UTF8: the file is UTF-8, its bytes the text's (see WordMark).
	UTF8 bool
}

// Add appends b, taking BlockCost, its text and its element path from the
// budget. It reports false, and adds nothing, once the budget is spent.
func (o *Out) Add(b gofastcore.Block) bool {
	if !o.charge(&b) {
		return false
	}
	o.Append(b)
	return true
}

// charge takes b's cost from the budget, as Add does, and reports whether
// it was there.
func (o *Out) charge(b *gofastcore.Block) bool {
	if o.Stopped {
		return false
	}
	if !o.Budget.Take(gofastcore.BlockCost + len(b.Text) + len(b.Loc.Element)) {
		o.Stopped = true
		return false
	}
	return true
}

// MaxTableCuts bounds the tables TableCut keeps the rows of.
const MaxTableCuts = 8

// TableCut is a table reading stopped in. Dropped: a row of the file was
// left out of it, the row being read where reading stopped or rows the
// budget could not take. Else all that is known is that reading stopped
// before the table's element ended: every row read is there, and the
// file may have more.
type TableCut struct {
	Table   *gofastcore.Table
	Dropped bool
}

// TableCut records a table that reading stopped in, given with its
// first rows whole: limit.exceeded says up to which row.
func (o *Out) TableCut(t *gofastcore.Table, dropped bool) {
	if dropped {
		o.TablesCut++
	} else {
		o.TablesOpen++
	}
	if len(o.TableCuts) < MaxTableCuts {
		o.TableCuts = append(o.TableCuts, TableCut{t, dropped})
	}
}

// Spent reports whether reading is to stop: the budget is spent, or
// text being read would pass it (Full).
func (o *Out) Spent() bool { return o.Stopped || o.Full }

// NewOut returns an Out that writes blocks to part within budget.
func NewOut(part *gofastcore.Part, budget *gofastcore.TextBudget) *Out {
	return &Out{Part: part, Budget: budget,
		Cleaned: Cleaned{room: min(max(budget.Left(), minCleanedRoom), maxCleanedRoom)}}
}

// Write appends t to the text b of a block being built, or as much of it
// as the text may take, held more bytes waiting to be written besides,
// within what the budget has left (with a block's cost and its element
// path). When t is cut, Full is set: the text ends there and reading
// stops.
func (o *Out) Write(b *Builder, t []byte, preserve bool, held int) {
	if b.AppendWithin(t, preserve, o.Room(b, held)) {
		o.Full = true
	}
}

// Room is how many more bytes Write lets b take.
func (o *Out) Room(b *Builder, held int) int {
	room := o.Budget.Left() - int64(held) - gofastcore.BlockCost - MaxPathBytes - int64(b.Len())
	return int(min(max(room, 0), math.MaxInt))
}

// Text returns the text b holds, as its String does, with what cleaning
// counted in it noted (Cleaned).
func (o *Out) Text(b *Builder) string { return o.Cleaned.Note(b.String(), b.Counts()) }

// Append appends b to the part, its cost already taken. The first block
// of the document gives the part Hint blocks of room. A part that is full
// grows to the room growTo gives it.
func (o *Out) Append(b gofastcore.Block) {
	if o.Part.Blocks == nil && o.Part.Kind != gofastcore.PartStored {
		o.lend()
		if o.Hint > cap(o.Part.Blocks) {
			o.Part.Blocks = make([]gofastcore.Block, 0, o.Hint)
		}
		o.Hint = 0
	}
	if n := len(o.Part.Blocks); n > 0 && n == cap(o.Part.Blocks) && o.Pos != nil {
		blocks := make([]gofastcore.Block, n, o.growTo(n))
		copy(blocks, o.Part.Blocks)
		old := o.Part.Blocks
		o.Part.Blocks = blocks
		if o.Part == o.lent && cap(blocks) > maxKeptBlocks {
			keepBlocks(old, o.most) // the new one is not kept
		}
	}
	o.Part.Blocks = append(o.Part.Blocks, b)
	if o.Part == o.lent {
		o.most = max(o.most, len(o.Part.Blocks))
	}
	if o.Scanner != nil && o.Scanner.InEntity() {
		o.EntityBlocks++
	}
}

// maxKeptBlocks is the room of the largest array of blocks kept for the
// next document: 8 MiB.
const maxKeptBlocks = 8 << 20 / int(unsafe.Sizeof(gofastcore.Block{}))

// keptBlocks has arrays of blocks, empty and cleared, that documents are
// built in.
var keptBlocks sync.Pool

// lend gives the part a kept array to build its blocks in, where no part
// has one yet. How many blocks a part will have is known at its end: grown
// as they come, the arrays of a small document are many times its blocks.
func (o *Out) lend() {
	if o.lent != nil {
		return
	}
	o.lent = o.Part
	if kept, _ := keptBlocks.Get().(*[]gofastcore.Block); kept != nil {
		o.Part.Blocks = *kept
	}
}

// Settle ends the building of the parts: the one built in an array that
// is worth keeping gets an array of its own, as long as its blocks, and
// the other is kept for the next document. No block is added after it.
func (o *Out) Settle() {
	p := o.lent
	if p == nil {
		return
	}
	o.lent = nil
	blocks := p.Blocks
	if cap(blocks) == 0 || cap(blocks) > maxKeptBlocks {
		return
	}
	p.Blocks = nil
	if len(blocks) > 0 {
		p.Blocks = append(make([]gofastcore.Block, 0, len(blocks)), blocks...)
	}
	keepBlocks(blocks, max(o.most, len(blocks)))
}

// keepBlocks keeps an array that has held as many as most blocks, and
// that nothing refers to, for the next document.
func keepBlocks(blocks []gofastcore.Block, most int) {
	if cap(blocks) > maxKeptBlocks {
		return
	}
	clear(blocks[:min(most, cap(blocks))])
	blocks = blocks[:0]
	keptBlocks.Put(&blocks)
}

// growTo returns the room for blocks a full part of n blocks is given:
// what the input says the part will hold, n blocks for the bytes read so
// far, an eighth more, between a quarter more than n and twice n. Go's
// append adds only a quarter to a large array, so that the arrays a part
// of many blocks is given add up to about five times the last; the
// input's size gives that room in about one step, and doubling bounds
// what a part that ends before the input does (a part of a profile's
// document) is given beyond its blocks.
//
// The input says nothing when reading has not moved in it since the part
// last grew: the blocks come from the replacement of one entity
// reference, read in place of the reference's few bytes. The part then
// grows by a quarter, as append would, not by what those bytes would
// say: an entity of markup referred to from early in a file would
// otherwise double the part every time.
func (o *Out) growTo(n int) int {
	room := n + n/4
	if pos := o.Pos(); pos > 0 && pos < o.Size && pos != o.grownAt {
		o.grownAt = pos
		want := float64(n) * float64(o.Size) / float64(pos) * 9 / 8
		room = int(min(max(float64(room), want), float64(2*n)))
	}
	return room
}

// Reserve makes room for n more blocks in the part at once.
func (o *Out) Reserve(n int) {
	if len(o.Part.Blocks)+n <= cap(o.Part.Blocks) {
		return
	}
	if o.Part.Blocks == nil && o.Part.Kind != gofastcore.PartStored {
		n = max(n, o.Hint)
		o.Hint = 0
	}
	o.Part.Blocks = slices.Grow(o.Part.Blocks, n)
}

// BlocksHint is the room for blocks given to a document of size bytes
// before its first block: one block per BlockHintBytes of input, at most
// MaxBlocksHint.
func BlocksHint(size int64) int {
	return int(min(size/BlockHintBytes, MaxBlocksHint))
}

// ProfileBlocksHint is the room for blocks given to a document of size
// bytes that a profile reads, set when the profile is chosen: one block
// per ProfileBlockHintBytes of input, at most MaxBlocksHint.
func ProfileBlocksHint(size int64) int {
	return int(min(size/ProfileBlockHintBytes, MaxBlocksHint))
}

// BlockHintBytes, ProfileBlockHintBytes and MaxBlocksHint size the first
// room for blocks. Service-Public files read generically make a block for
// every 43 to 89 bytes of input (1st to 95th percentile). The corpus's
// files read with a profile make one for every 133 to 1,948 bytes (10th
// to 90th percentile), 265 for the middle file: with 128 for them too,
// 43% of the room given was never used, and the documents kept 5 to 7%
// more memory than with 256. A part that fills its room grows as growTo
// says.
const (
	BlockHintBytes        = 128
	ProfileBlockHintBytes = 256
	MaxBlocksHint         = 4096
)

// Options are the generic reader's settings.
type Options struct {
	// NoAttributes leaves attribute notes out.
	NoAttributes bool
}

type state uint8

const (
	undecided state = iota // no direct text yet; blocks of children wait
	textual                // a text element: its block is being built
	container              // taken for a container
	inline                 // inside a text element
)

type frame struct {
	el     *xmlread.Element
	state  state
	qStart int    // where the element's content starts in the queue
	path   string // computed when needed
	pathOK bool
	start  int64 // where its block starts
	anchor string
	id     string // the element's own identifier, read at its start
}

// item is what is queued: a block and its flags.
type item struct {
	block gofastcore.Block
	flags
}

// flags say what a queued block is, and what white space follows it
// before the next: white space between children is never a block, and
// waits with the block before it.
type flags struct {
	para        bool  // a paragraph a text-element ancestor takes in
	lead, trail bool  // the paragraph's text began or ended with white space
	space       bool  // white space follows the block
	text        int32 // white space kept as written: Generic.spaces[text-1]
	// elem says that the paragraph is an element's, path its
	// Loc.Element: the paragraph is given it when it is written out, not
	// while it waits, as an ancestor may take the paragraph in.
	elem bool
	path string
}

// Generic is the generic consumer. It implements xmlread.Handler.
type Generic struct {
	// notes is the room attrNotes makes the notes of one element in.
	notes []gofastcore.Block
	out   *Out
	opts  Options
	doc   frame // depth 0: text outside the root element
	stack []frame
	// The queue is the part's own blocks from qBase on, written there
	// as they come so that each is held once, each with its flags in
	// queue (and the white space after it there).
	qBase  int
	queue  []flags
	spaces []string // the white space kept as written that waits
	qSize  int

	owner     int // depth of the text element whose block is being built, or -1
	b         Builder
	after     []gofastcore.Block // notes and comments that follow the owner's block
	afterSize int                // their bytes, with BlockCost each
	blockAt   int64              // where the owner's block starts

	cb       Builder // a comment
	inCom    bool
	comStart int64
	comInner bool // the comment began inside a text element

	paths   map[string]string
	scratch []byte
	peak    int // the longest the queue has been, for tests
}

// cost is what a queued block will take from the text budget: its text
// and BlockCost. The white space after it, which is never a block, costs
// only its text (that an element taking it in would hold).
func (g *Generic) cost(b *gofastcore.Block, f flags) int {
	n := len(b.Text) + gofastcore.BlockCost
	if f.text > 0 {
		n += len(g.spaces[f.text-1])
	}
	return n
}

// queued returns the blocks of the queue.
func (g *Generic) queued() []gofastcore.Block { return g.out.Part.Blocks[g.qBase:] }

// New returns a generic consumer writing to out.
func New(out *Out, opts Options) *Generic {
	var queue []flags
	if kept, _ := keptQueues.Get().(*[]flags); kept != nil {
		queue = *kept
	}
	return &Generic{queue: queue, out: out, opts: opts, owner: -1, doc: frame{state: container}, paths: map[string]string{}}
}

// maxKeptFlags is the room of the largest queue kept for the next
// document: that of its blocks (maxKeptBlocks).
const maxKeptFlags = maxKeptBlocks

// keptQueues has queues, empty and cleared, for the next documents.
var keptQueues sync.Pool

// Release keeps the room of the queue for the next document. The reader
// is not used after it.
func (g *Generic) Release() {
	queue := g.queue
	g.queue = nil
	if cap(queue) == 0 || cap(queue) > maxKeptFlags {
		return
	}
	clear(queue[:min(g.peak, cap(queue))])
	queue = queue[:0]
	keptQueues.Put(&queue)
}

// Stop implements xmlread.Handler.
func (g *Generic) Stop() bool { return g.out.Spent() }

// held is the bytes that wait to be written: the queue, and the notes
// that follow the owner's block.
func (g *Generic) held() int { return g.qSize + g.afterSize }

// keepNotes takes the notes of after past n, those just made, as notes
// that follow the owner's block: at most MaxPendingBlocks, the rest left
// out and counted.
func (g *Generic) keepNotes(n int) {
	for _, b := range g.after[n:] {
		g.afterSize += len(b.Text) + gofastcore.BlockCost
	}
	if len(g.after) > MaxPendingBlocks {
		g.out.NotesCut += len(g.after) - MaxPendingBlocks
		for _, b := range g.after[MaxPendingBlocks:] {
			g.afterSize -= len(b.Text) + gofastcore.BlockCost
		}
		clear(g.after[MaxPendingBlocks:])
		g.after = g.after[:MaxPendingBlocks]
	}
	g.checkHeld()
}

// checkHeld stops reading when what waits passes what the budget has
// left: it could not all be written.
func (g *Generic) checkHeld() {
	if int64(g.held()+g.b.Len()) > g.out.Budget.Left() {
		g.out.Full = true
	}
}

func (g *Generic) frameAt(depth int) *frame {
	if depth == 0 {
		return &g.doc
	}
	return &g.stack[depth-1]
}

// StartElement implements xmlread.Handler.
func (g *Generic) StartElement(r *xmlread.Reader, e *xmlread.Element) {
	if g.owner == 0 {
		g.emitOwner(e.Start)
		g.flush(false)
	}
	// The element's attributes are readable only now: its identifier is
	// kept for when it becomes a text element.
	g.stack = append(g.stack, frame{el: e, id: g.anchorOf(e)})
	f := &g.stack[len(g.stack)-1]
	if g.owner > 0 {
		f.state = inline
		n := len(g.after)
		g.after = g.attrNotes(len(g.stack), g.after)
		g.keepNotes(n)
		if o := g.frameAt(g.owner); o.anchor == "" {
			o.anchor = f.id // the identifier of an element in the block
		}
		return
	}
	n := len(g.queue)
	notes := g.attrNotes(len(g.stack), g.notes[:0])
	for _, b := range notes {
		g.enqueue(item{block: b})
	}
	clear(notes)
	g.notes = notes[:0]
	f = &g.stack[len(g.stack)-1]
	f.qStart = n + len(notes)
	g.checkHeld()
}

// EndElement implements xmlread.Handler.
func (g *Generic) EndElement(r *xmlread.Reader, e *xmlread.Element, start, end int64) {
	d := len(g.stack)
	if d == 0 {
		return
	}
	if g.owner == d {
		g.emitOwner(end)
	}
	g.stack = g.stack[:d-1]
	g.flush(false)
}

// Text implements xmlread.Handler.
func (g *Generic) Text(r *xmlread.Reader, t []byte, start, end int64) {
	preserve := false
	if e := r.Top(); e != nil {
		preserve = e.Preserve
	}
	if g.owner < 0 {
		d := len(g.stack)
		f := g.frameAt(d)
		if spaceOnly(t) {
			if f.state == undecided && len(g.queue) > f.qStart {
				// White space waits with the block before it; kept as
				// written, as it is.
				last := &g.queue[len(g.queue)-1]
				last.space = true
				if preserve {
					if last.text == 0 {
						g.spaces = append(g.spaces, "")
						last.text = int32(len(g.spaces))
					}
					g.spaces[last.text-1] += string(t)
					g.qSize += len(t)
				}
				g.checkHeld()
			}
			return
		}
		g.becomeText(d, start)
	}
	// The block is whole however long, within the text budget.
	g.out.Write(&g.b, t, preserve, g.held())
}

func spaceOnly(t []byte) bool {
	for _, c := range t {
		if c != ' ' && c != '\t' && c != '\n' && c != '\r' {
			return false
		}
	}
	return true
}

// becomeText makes the element at depth d a text element. An undecided
// one takes in the blocks of its children that wait in the queue.
func (g *Generic) becomeText(d int, at int64) {
	f := g.frameAt(d)
	g.owner = d
	g.b.Reset()
	g.after, g.afterSize = g.after[:0], 0
	f.anchor = f.id
	if f.state != undecided {
		f.state, f.start = textual, at
		g.blockAt = at
		return
	}
	f.state, f.start = textual, f.el.Start
	g.blockAt = f.start
	// The waiting items leave the queue, the tail of the part's blocks,
	// taken into the block.
	q := g.queued()
	tail, fl := q[f.qStart:], g.queue[f.qStart:]
	for i := range tail {
		g.qSize -= g.cost(&tail[i], fl[i])
	}
	for i := range tail {
		it := &tail[i]
		switch {
		case fl[i].para:
			if fl[i].lead {
				g.b.Space()
			}
			g.b.Append([]byte(it.Text), true)
			g.b.Count(g.out.Cleaned.Take(it.Text))
			if fl[i].trail {
				g.b.Space()
			}
			if f.anchor == "" && it.Loc.Anchor != "" {
				f.anchor = it.Loc.Anchor
			}
		default:
			n := len(g.after)
			g.after = append(g.after, *it)
			g.keepNotes(n)
		}
		switch {
		case fl[i].text > 0:
			g.b.Append([]byte(g.spaces[fl[i].text-1]), true)
		case fl[i].space:
			g.b.Space()
		}
	}
	clear(tail)
	g.out.Part.Blocks = g.out.Part.Blocks[:g.qBase+f.qStart]
	g.queue = g.queue[:f.qStart]
	g.queueEmptied()
	g.release()
}

// release lets go of the room for blocks that an element taking in the
// blocks of its children left empty, when it is most of the part's room
// and more than a first room (MaxBlocksHint): the part keeps a quarter
// more than its blocks, and one for the block being built.
func (g *Generic) release() {
	blocks := g.out.Part.Blocks
	n := len(blocks)
	if free := cap(blocks) - n; free <= n || free <= MaxBlocksHint {
		return
	}
	g.out.Part.Blocks = append(make([]gofastcore.Block, 0, n+n/4+1), blocks...)
}

// queueEmptied lets go of the white space that waited, once nothing waits.
func (g *Generic) queueEmptied() {
	if len(g.queue) == 0 && len(g.spaces) > 0 {
		clear(g.spaces)
		g.spaces = g.spaces[:0]
	}
}

// emitOwner ends the owner's block at offset end and queues it with the
// notes and comments that follow it.
func (g *Generic) emitOwner(end int64) {
	f := g.frameAt(g.owner)
	lead, trail := g.b.Lead(), g.b.Trail()
	if text := g.out.Text(&g.b); text != "" {
		it := item{block: g.paragraph(f, text, end), flags: flags{para: true, lead: lead, trail: trail}}
		if f.el != nil {
			it.elem, it.path = true, g.path(g.owner)
		}
		g.enqueue(it)
	}
	for _, b := range g.after {
		g.enqueue(item{block: b})
	}
	clear(g.after)
	g.after, g.afterSize = g.after[:0], 0
	g.b.Reset()
	if g.owner == 0 {
		g.doc.state = container
	}
	g.owner = -1
}

// paragraph is the owner's block, without its Attrs: flush gives them.
func (g *Generic) paragraph(f *frame, text string, end int64) gofastcore.Block {
	return gofastcore.Block{Kind: gofastcore.KindParagraph, Origin: gofastcore.OriginInferred, Text: text,
		Loc: gofastcore.Location{Offset: g.blockAt, Length: max(end-g.blockAt, 0), Anchor: f.anchor}}
}

// Comment implements xmlread.Handler.
func (g *Generic) Comment(r *xmlread.Reader, t []byte, final bool, start, end int64) {
	if !g.inCom {
		g.inCom, g.comStart = true, start
		g.comInner = g.owner > 0
		if g.owner == 0 {
			g.emitOwner(start)
		}
		g.cb.Reset()
	}
	// The comment is whole however long, within the text budget.
	g.out.Write(&g.cb, t, true, g.held()+g.b.Len())
	if final {
		g.comment(g.out.Text(&g.cb), end)
		g.cb.Reset()
		g.inCom = false
	}
}

func (g *Generic) comment(text string, end int64) {
	if text == "" {
		return
	}
	b := gofastcore.Block{Kind: gofastcore.KindNote, Text: text,
		Attrs: map[string]string{gofastcore.AttrStored: gofastcore.StoredMarkupComment},
		Loc:   gofastcore.Location{Offset: g.comStart, Length: max(end-g.comStart, 0)}}
	if g.comInner && g.owner > 0 {
		n := len(g.after)
		g.after = append(g.after, b)
		g.keepNotes(n)
		return
	}
	g.enqueue(item{block: b})
	if g.owner < 0 {
		g.flush(false)
	}
}

// enqueue puts it at the end of the queue: in the part, its cost not yet
// taken from the budget (flush takes it). Once the budget is spent,
// nothing more is written.
func (g *Generic) enqueue(it item) {
	if g.out.Stopped {
		return
	}
	g.out.Append(it.block)
	if n := len(g.queue); n == cap(g.queue) && n <= maxKeptFlags && 2*n > maxKeptFlags {
		// The larger one is not kept: this one is.
		old := g.queue
		g.queue = append(make([]flags, 0, 2*n), old...)
		clear(old)
		old = old[:0]
		keptQueues.Put(&old)
	}
	g.queue = append(g.queue, it.flags)
	g.qSize += g.cost(&it.block, it.flags)
	g.peak = max(g.peak, len(g.queue))
	g.checkHeld()
}

// flush writes out the blocks no undecided element can still take in. It
// takes every undecided element for a container, and writes out all, when
// forced (at the end).
func (g *Generic) flush(force bool) {
	n := len(g.queue)
	if n == 0 {
		return
	}
	u := -1
	for i := range g.stack {
		if g.stack[i].state == undecided {
			u = i
			break
		}
	}
	if u >= 0 {
		if force {
			for i := u; i < len(g.stack); i++ {
				if g.stack[i].state == undecided {
					g.stack[i].state = container
				}
			}
		} else {
			n = g.stack[u].qStart
		}
	}
	if n == 0 {
		return
	}
	// The first n are written out where they stand: each block takes
	// its cost from the budget, and once the budget is spent the rest
	// are left out. The queue after them moves up.
	blocks := g.out.Part.Blocks
	w := g.qBase
	for i := range n {
		b := &blocks[g.qBase+i]
		g.qSize -= g.cost(b, g.queue[i])
		if g.queue[i].elem {
			b.Loc.Element = g.queue[i].path
		}
		if !g.out.charge(b) {
			continue
		}
		if w != g.qBase+i {
			blocks[w] = *b
		}
		w++
	}
	rest := copy(blocks[w:], blocks[g.qBase+n:])
	clear(blocks[w+rest:])
	g.out.Part.Blocks = blocks[:w+rest]
	g.qBase = w
	g.queue = g.queue[:copy(g.queue, g.queue[n:])]
	g.queueEmptied()
	for i := range g.stack {
		g.stack[i].qStart = max(g.stack[i].qStart-n, 0)
	}
}

// Finish ends the reading at offset end: what is still open is closed and
// everything is written out.
func (g *Generic) Finish(end int64) {
	if g.inCom {
		g.comment(g.out.Text(&g.cb), end)
		g.inCom = false
	}
	if g.owner >= 0 {
		g.emitOwner(end)
	}
	g.stack = g.stack[:0]
	g.flush(true)
}

// path returns Loc.Element for the element at depth d.
// The paths of the ancestors are made first, from the outermost one not
// yet made, in a loop: nesting does not recurse.
func (g *Generic) path(d int) string {
	from := d
	for from > 1 && !g.stack[from-2].pathOK {
		from--
	}
	for i := from; i < d; i++ {
		g.pathOf(i)
	}
	return g.pathOf(d)
}

// pathOf makes the path of the element at depth d, its parent's made.
func (g *Generic) pathOf(d int) string {
	f := &g.stack[d-1]
	if f.pathOK {
		return f.path
	}
	var parent string
	if d > 1 {
		parent = g.stack[d-2].path
	}
	name := f.el.Name
	if len(name) > MaxNameBytes {
		name = cutString(name, MaxNameBytes)
		g.out.NamesCut++
	}
	buf := append(g.scratch[:0], parent...)
	if len(buf) > 0 {
		buf = append(buf, '/')
	}
	buf = append(buf, name...)
	if len(buf) > MaxPathBytes {
		cut := bytes.LastIndexByte(buf[:MaxPathBytes], '/')
		if cut <= 0 {
			cut = len(cutString(string(buf), MaxPathBytes))
		}
		buf = buf[:cut]
		g.out.PathsCut++
	}
	g.scratch = buf
	p, ok := g.paths[string(buf)]
	if !ok {
		p = CleanName(string(buf))
		if len(g.paths) < 16384 {
			g.paths[string(buf)] = p
		}
	}
	f.path, f.pathOK = p, true
	return p
}

// CutString cuts s to at most n bytes at a character boundary.
func CutString(s string, n int) string { return cutString(s, n) }

func cutString(s string, n int) string { return charset.CutUTF8(s, n) }

// anchorOf returns the identifier that names a text element's block:
// xml:id, else id.
func (g *Generic) anchorOf(e *xmlread.Element) string {
	v, ok := e.Attr(xmlscan.XMLNamespace, "id")
	if !ok {
		v, ok = e.Attr("", "id")
	}
	if !ok {
		return ""
	}
	v, n, cut := CleanValue(clean.TrimSpace(v), MaxValueBytes)
	if cut {
		g.out.ValuesCut++
	}
	if !g.opts.NoAttributes {
		return v // the attribute's note has the same text, counted there
	}
	return g.out.Cleaned.Note(v, n)
}

// Skipped reports whether an attribute is not a note: a namespace
// declaration, xml:space, and on the root xml:lang and the schema
// location hints, which go to the metadata.
func Skipped(e *xmlread.Element, a *xmlread.Attr) bool {
	switch a.URI {
	case xmlscan.XMLNSNamespace:
		return true
	case xmlscan.XMLNamespace:
		return a.Local == "space" || a.Local == "lang" && e.Depth == 1 && len(clean.TrimSpace(a.Value)) <= MaxLangBytes
	case xmlread.NamespaceXSI:
		return e.Depth == 1 && (a.Local == "schemaLocation" || a.Local == "noNamespaceSchemaLocation")
	}
	return false
}

// attrNotes appends the attribute notes of the element at depth d.
func (g *Generic) attrNotes(d int, dst []gofastcore.Block) []gofastcore.Block {
	if g.opts.NoAttributes {
		return dst
	}
	f := &g.stack[d-1]
	e := f.el
	var tmp Builder
	for i := range e.Attrs {
		a := &e.Attrs[i]
		if a.Value == "" || Skipped(e, a) {
			continue
		}
		text, n, cut := Clean(a.Value, MaxValueBytes, &tmp)
		if cut {
			g.out.ValuesCut++
		}
		if text = g.out.Cleaned.Note(text, n); text == "" {
			continue
		}
		name := a.Name
		if len(name) > MaxNameBytes {
			name = cutString(name, MaxNameBytes)
			g.out.NamesCut++
		}
		dst = append(dst, gofastcore.Block{Kind: gofastcore.KindNote, Origin: gofastcore.OriginInferred, Text: text,
			Attrs: map[string]string{gofastcore.AttrNoteType: gofastcore.NoteAttribute,
				AttrAttribute: CleanName(name)},
			Loc: gofastcore.Location{Offset: e.Start, Length: e.End - e.Start, Element: g.path(d)}})
	}
	return dst
}
