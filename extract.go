// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

// Package gofastxml extracts text from XML documents of any schema into
// go-fast-core's shared document model.
//
// The document is read as a stream: besides the document returned,
// memory is bounded by fixed bounds (one tag, one block, the blocks
// waiting for an undecided element), not by the file. Nothing a file refers to is loaded or run: no
// external DTD, entity, schema, stylesheet or XInclude. See docs/generic.md and docs/profiles.md for
// how XML maps to the model.
package gofastxml

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/charset"
	"github.com/go-fast-docs/go-fast-core/clean"
	"github.com/go-fast-docs/go-fast-core/loss"
	"github.com/go-fast-docs/go-fast-core/xmlscan"
	"github.com/go-fast-docs/go-fast-xml/internal/engine"
	"github.com/go-fast-docs/go-fast-xml/internal/generic"
	"github.com/go-fast-docs/go-fast-xml/internal/xmlenc"
	"github.com/go-fast-docs/go-fast-xml/internal/xmlread"
)

// Defaults for the limits of gofastcore.Options.Limits, used where a limit
// is zero. A negative limit means no limit.
const (
	// DefaultMaxInputBytes bounds the size of the file.
	DefaultMaxInputBytes = 4 << 30
	// DefaultMaxDecodedBytes bounds the bytes entity expansion may
	// produce, with BlockCost for every block made from them, and the
	// documents handed on, with the documents a caller embeds this one
	// in.
	DefaultMaxDecodedBytes = 1 << 30
)

// Fixed bounds. What one cuts is reported with limit.exceeded.
const (
	// MaxDepth bounds element nesting. Elements deeper are read as part
	// of their ancestor: their text is kept, their tags and attributes
	// are not read.
	MaxDepth = xmlscan.DefaultMaxDepth
	// MaxAttributes bounds the attributes read from one element. A
	// namespace declaration past the bound is still bound, and counted
	// with the attributes cut, as it is not given as an attribute.
	MaxAttributes = xmlscan.DefaultMaxAttrs
	// MaxTagBytes bounds one tag, processing instruction, character
	// reference or document type declaration. A larger one is cut there
	// and reading goes on after it (go-fast-core's xmlscan.Stats.TagsCut,
	// PIsCut, RefsCut and DoctypesCut, said in limit.exceeded): a tag keeps
	// its name and the attributes the bound holds, a reference is kept as
	// written, and what a declaration declares past the bound is not read.
	MaxTagBytes = xmlscan.DefaultMaxTokenBytes
	// MaxEntityDepth bounds how deeply entity replacements nest.
	MaxEntityDepth = xmlscan.DefaultMaxEntityDepth
	// EntityExpansionBase and EntityExpansionRatio bound the bytes entity
	// expansion may produce in one document: EntityExpansionBase plus
	// EntityExpansionRatio times the size of the input, and never more
	// than the decode budget (Limits.MaxDecodedBytes) has left, which
	// also pays BlockCost for every block made from a replacement.
	EntityExpansionBase  = 1 << 20
	EntityExpansionRatio = 8
	// MaxCellBytes bounds a text that is not a block of its own: a table
	// cell, a value, a label, and the paragraph the body keeps of an
	// embedded document that is not handed over (the content handed over
	// is bounded at 64 MiB, as an attachment's base64 is). A longer one
	// is cut (limit.exceeded). A block is
	// never cut by size: it is bounded only by the text budget
	// (Limits.MaxTextBytes), which truncates it with limit.exceeded.
	MaxCellBytes = generic.MaxCellBytes
	// MaxNameBytes bounds an element or attribute name in Attrs and
	// Loc.Element.
	MaxNameBytes = generic.MaxNameBytes
	// MaxPathBytes bounds Loc.Element.
	MaxPathBytes = generic.MaxPathBytes
	// MaxValueBytes bounds an attribute note and an anchor.
	MaxValueBytes = generic.MaxValueBytes
)

// Warning codes of this library. Of the codes shared by all go-fast
// libraries it raises text.unmapped_glyphs, text.control_characters_removed,
// text.c1_read_as_windows_1252, text.encoding_detected, input.repaired, input.unread_content,
// input.external_reference, limit.exceeded, part.no_text and, with a
// profile, part.image_only (textWarnings) and
// structure.heading_level_clamped. Profile reading adds
// WarnUnmappedElements, WarnUnmappedAttributes and WarnSkippedElements.
const (
	// WarnCharsetUnsupported (warning): Extractor.Charset names no
	// encoding this library decodes, and it was ignored: the input was
	// read as its byte order mark, declaration or bytes say. The same
	// event as go-fast-html's html.charset_unsupported for its Charset.
	// Also: the XML declaration names no encoding this library decodes,
	// and nothing else decided the encoding (no byte order mark, no
	// Charset): the input was read as one that declares none, and the
	// message names the label and what the input was read as.
	WarnCharsetUnsupported = "xml.charset_unsupported"
	// WarnEntitiesAssumed (info): references to entities the file does
	// not declare, in a file with an external DTD subset, were read as
	// the characters HTML 4 gives those names (its 252 character
	// entities; other names stay as written).
	WarnEntitiesAssumed = "xml.entities_assumed"
	// WarnEntityUndeclared (warning): references to entities the file
	// does not declare were kept in the text as written.
	//
	// Of both, the message says the file does not declare the entities
	// only when every declaration it holds was read. Where some were not
	// (a document type declaration with an internal subset out of place,
	// passed over; parameter entity references in the internal subset,
	// not expanded; the declaration's text past the token limit), it says
	// the declarations read do not declare them and that those not read
	// may (unreadDeclarations).
	WarnEntityUndeclared = "xml.entity_undeclared"
)

// Keys of Block.Attrs and Metadata.Extra this library writes.
const (
	// AttrAttribute is the name of the attribute an attribute note holds.
	AttrAttribute = generic.AttrAttribute

	ExtraRoot                      = "root"
	ExtraRootNamespace             = "root_namespace"
	ExtraSchemaLocation            = "schema_location"
	ExtraNoNamespaceSchemaLocation = "no_namespace_schema_location"
	ExtraDoctype                   = "doctype"
	ExtraDoctypePublic             = "doctype_public"
	ExtraDoctypeSystem             = "doctype_system"
	ExtraEncoding                  = "encoding"
)

// Embedded documents: the content of an element a profile's "document"
// rule names (an RSS description holding HTML) is handed to
// gofastcore.Options.ExtractChild and the result appended to
// Document.Children, in file order.
const (
	// AttrChildren, on the heading of the section the element stands in
	// (else its first block), is the numbers of the documents that came
	// from that section, comma separated: their places in
	// Document.Children from 1, as go-fast-core's AttrChild numbers a
	// child ("1,3").
	AttrChildren = engine.AttrChildren
	// AttrMediaType is the media type of a document rule's content kept
	// in the body as a paragraph, when the child was not extracted.
	AttrMediaType = engine.AttrMediaType
	// Keys of each child's Metadata.Extra: the bytes of the element in
	// the file (start tag to end tag, as a block's Loc), the anchor of
	// the nearest enclosing identified element, and the element's path.
	ExtraParentOffset  = "xml.parent_offset"
	ExtraParentLength  = "xml.parent_length"
	ExtraParentAnchor  = "xml.parent_anchor"
	ExtraParentElement = "xml.parent_element"
	// MaxChildren bounds the documents handed over from one document;
	// past it the content stays in the body as a paragraph, with
	// limit.exceeded.
	MaxChildren = 10000
)

// maxChildren is MaxChildren; tests lower it.
var maxChildren = MaxChildren

// Attributes says what becomes of attributes.
type Attributes uint8

const (
	// AttributesNotes, the default, makes each attribute with a value a
	// note of type attribute at its element's place.
	AttributesNotes Attributes = iota
	// AttributesNone leaves attribute notes out, for data-style XML.
	AttributesNone
)

// Extractor extracts XML documents. The zero value is ready to use and
// safe for concurrent use.
type Extractor struct {
	// Attributes says what becomes of attributes in generic reading.
	Attributes Attributes
	// Profiles are tried, in order, before the built-in profiles: the
	// first whose "match" the root element meets is used.
	Profiles []*Profile
	// Profile forces the profile of that name, from Profiles or the
	// built-in ones, whatever the root element; ProfileNone ("none")
	// forces generic reading. Empty means choose by the root element.
	Profile string
	// Charset is the character encoding of the input, given from outside
	// it, as a label such as the charset parameter of a MIME Content-Type
	// gives it ("windows-1251", "shift_jis"). It is used whatever the XML
	// declaration names or the bytes suggest; a byte order mark still
	// overrides it, as with go-fast-html's Charset. A label that names no
	// encoding this library decodes is ignored, with the warning
	// xml.charset_unsupported, as go-fast-html ignores it. Empty means
	// none.
	Charset string
}

// charset returns the encoding Charset names; given is false when it is
// empty or names no encoding decoded here, and ignored is then the label
// that was ignored.
func (e *Extractor) charset() (enc charset.Encoding, given bool, ignored string) {
	if e.Charset == "" {
		return enc, false, ""
	}
	enc, ok := charset.Lookup(e.Charset)
	if !ok {
		return enc, false, generic.CleanName(generic.CutString(clean.TrimSpace(e.Charset), 64))
	}
	return enc, true, ""
}

var _ gofastcore.Extractor = (*Extractor)(nil)

// Formats lists the formats this library extracts.
func (e *Extractor) Formats() []string { return []string{"xml"} }

// Formats lists the formats this library extracts.
func Formats() []string { return (&Extractor{}).Formats() }

// Extract reads an XML document with default settings. It is
// (&Extractor{}).Extract.
func Extract(ctx context.Context, r io.ReaderAt, size int64, opts *gofastcore.Options) (*gofastcore.Document, error) {
	return (&Extractor{}).Extract(ctx, r, size, opts)
}

// ExtractBytes extracts a document held in memory with default settings.
func ExtractBytes(ctx context.Context, data []byte, opts *gofastcore.Options) (*gofastcore.Document, error) {
	return (&Extractor{}).extract(ctx, bytes.NewReader(data), int64(len(data)), opts, data)
}

// ExtractFile opens the named file and extracts it with default settings.
func ExtractFile(ctx context.Context, path string, opts *gofastcore.Options) (*gofastcore.Document, error) {
	return (&Extractor{}).ExtractFile(ctx, path, opts)
}

// ExtractFile opens the named file and extracts it. The file name is
// recorded as the document's source name unless opts.Name is set.
func (e *Extractor) ExtractFile(ctx context.Context, path string, opts *gofastcore.Options) (*gofastcore.Document, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	var o gofastcore.Options
	if opts != nil {
		o = *opts
	}
	if o.Name == "" {
		o.Name = path
	}
	return e.Extract(ctx, f, info.Size(), &o)
}

// Extract reads size bytes from r and returns the document: one part of
// kind body, number 1. An error wraps one of the gofastcore errors, but
// for the context's own and that of a Profile that names none:
//
//   - ErrMalformed: the input has no element, there is no input to read
//     or its size is negative, or reading it failed before an element was
//     read (the message has the reader's error; a failure after one is
//     part.failed, with what was read before it).
//   - ErrUnsupported: the input is in an encoding this library does not
//     read: UTF-32 or EBCDIC, or, with none declared or one declared that
//     is not decoded here, and the bytes not UTF-8, one that could not be
//     recognised.
//   - ErrLimitExceeded: the input is larger than Limits.MaxInputBytes.
//   - ErrNoPartsSelected: Options.Parts does not select part 1.
//
// When Extract fails because r could not be read, errors.Is finds both
// ErrMalformed and r's own error; when ctx is done, the error is the
// context's.
//
// With Options.Images set to ImagesNone a profile makes no image block,
// and an image's alternative text is kept as a note of type attribute
// where the image stood, with the image block's location and Display
// reason; its
// AttrAttribute is the name of the attribute or child element the
// format keeps the text in. The other blocks are those of a reading
// with images, in the same order (docs/profiles.md, "Without images").
func (e *Extractor) Extract(ctx context.Context, r io.ReaderAt, size int64, opts *gofastcore.Options) (*gofastcore.Document, error) {
	return e.extract(ctx, r, size, opts, nil)
}

// samples has the arrays the start of an input is read into, of at most
// xmlenc.SampleSize bytes.
var samples sync.Pool

// extract is Extract; mem, when not nil, is the input r reads, held in
// memory, which is read in place and never written.
func (e *Extractor) extract(ctx context.Context, r io.ReaderAt, size int64, opts *gofastcore.Options, mem []byte) (*gofastcore.Document, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var o gofastcore.Options
	if opts != nil {
		o = *opts
	}
	override, given, ignored := e.charset()
	if r == nil {
		return nil, fmt.Errorf("gofastxml: no input to read: %w", gofastcore.ErrMalformed)
	}
	if size < 0 {
		return nil, fmt.Errorf("gofastxml: input size %d is negative: %w", size, gofastcore.ErrMalformed)
	}
	if limit := gofastcore.ResolveLimit(o.Limits.MaxInputBytes, DefaultMaxInputBytes); size > limit {
		return nil, fmt.Errorf("gofastxml: input is %d bytes, limit is %d: %w", size, limit, gofastcore.ErrLimitExceeded)
	}
	forced, none, err := e.forced()
	if err != nil {
		return nil, err
	}
	var sample []byte
	if n := min(size, xmlenc.SampleSize); mem != nil {
		sample = mem[:n:n] // in memory: read in place, not copied
	} else {
		kept, _ := samples.Get().(*[]byte)
		if kept == nil || int64(cap(*kept)) < n {
			b := make([]byte, n)
			kept = &b
		}
		// What is read of it is copied, or read in place until the
		// document is made.
		defer samples.Put(kept)
		sample = (*kept)[:n]
		if n, err := r.ReadAt(sample, 0); n < len(sample) {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if err == nil {
				err = io.ErrUnexpectedEOF
			}
			return nil, fmt.Errorf("gofastxml: reading the input: %w: %w", err, gofastcore.ErrMalformed)
		}
	}
	var enc xmlenc.Result
	if given {
		enc, err = xmlenc.SniffAs(sample, override)
	} else {
		enc, err = xmlenc.Sniff(sample)
	}
	if err != nil {
		return nil, fmt.Errorf("gofastxml: %w: %w", err, gofastcore.ErrUnsupported)
	}
	// When the sample holds the whole input, it is UTF-8 and smaller than
	// the window, the scanner reads the sample in place: it would read
	// the same bytes into a window that holds them all, with the same
	// tokens, so no window is made and nothing is read twice.
	var whole []byte
	if enc.UTF8 && int64(len(sample)) == size && len(sample)-enc.Skip < min(xmlscan.DefaultBufferSize, tagBytes) {
		whole = sample[enc.Skip:]
	}
	sample = nil

	ctx, decode := gofastcore.WithDecodeBudget(ctx, o.Limits, DefaultMaxDecodedBytes)
	defer decode.Close()
	ctx, text := gofastcore.WithTextBudgetFor(ctx, o.Limits, size)
	defer text.Close()

	expansion := int64(EntityExpansionBase)
	if size < (1<<62)/EntityExpansionRatio {
		expansion += EntityExpansionRatio * size
	}
	expansion = min(expansion, max(decode.Left(), 0))

	// What entity expansion makes is taken from the decode budget as it
	// goes (settle): the bytes of the replacements read, and BlockCost for
	// every block made from them, for a replacement read as markup can
	// make a block of a few bytes over and over. A replacement the budget
	// has no room left for is refused (allow), and so is every one after
	// it, kept as written.
	var (
		rd                    *xmlread.Reader
		out                   *generic.Out
		expTaken, blocksTaken int64
	)
	settle := func() {
		exp := rd.Scanner().Stats.Expanded
		decode.Take(exp - expTaken)
		expTaken = exp
		decode.Take((out.EntityBlocks - blocksTaken) * gofastcore.BlockCost)
		blocksTaken = out.EntityBlocks
	}
	allow := func(n int) bool {
		settle()
		return decode.Left() >= int64(n)
	}

	dec := xmlenc.NewReader(io.NewSectionReader(r, int64(enc.Skip), size-int64(enc.Skip)), enc)
	scan := xmlscan.Options{ExpansionLimit: expansion, MaxTokenBytes: tagBytes, BufferSize: min(xmlscan.DefaultBufferSize, tagBytes)}
	if enc.UTF8 {
		scan.BaseOffset = int64(enc.Skip)
	}
	if whole != nil {
		rd = xmlread.NewBytes(ctx, whole, xmlread.Options{Scan: scan, Allow: allow})
	} else {
		rd = xmlread.New(ctx, dec, xmlread.Options{Scan: scan, Allow: allow})
	}

	doc := gofastcore.New("xml")
	doc.Source.Name, doc.Source.Size, doc.Source.MIME = o.Name, size, "application/xml"
	part := &gofastcore.Part{Kind: gofastcore.PartBody, Number: 1}
	out = generic.NewOut(part, text)
	out.Hint, out.UTF8, out.Size, out.Pos, out.Scanner = generic.BlocksHint(size), enc.UTF8, size, rd.Offset, rd.Scanner()
	g := generic.New(out, generic.Options{NoAttributes: e.Attributes == AttributesNone})
	d := &dispatch{x: e, out: out, g: g, h: g, forced: forced, none: none,
		opts: engineOptions(&o)}
	maxParts := gofastcore.ResolveLimit(int64(o.Limits.MaxParts), engine.MaxParts)
	childCut := 0 // children not read: the decode budget was spent
	d.opts.MaxChildren = maxChildren
	d.opts.PartWanted = func(n int) bool { return o.Parts.Contains(n) && int64(n) <= maxParts }
	d.opts.Child = func(name, mt string, data []byte, owned bool) (*gofastcore.Document, bool) {
		// The decode budget says what is left before the child reads.
		settle()
		var c *gofastcore.Document
		if decode.Take(int64(len(data))) {
			var src io.ReaderAt = bytes.NewReader(data)
			if owned {
				// A decoded attachment: go-fast-pdf reads it in place.
				src = gofastcore.OwnedBytes(data)
			}
			c = o.ExtractChild(ctx, name, mt, src, int64(len(data)))
		} else {
			childCut++
			c = o.ExtractChild(ctx, name, mt, nil, int64(len(data)))
		}
		return c, childExtracted(c)
	}
	if enc.UTF8 {
		d.opts.Raw = func(start, end int64) []byte {
			b := make([]byte, end-start)
			if mem != nil && end <= int64(len(mem)) {
				copy(b, mem[start:end])
				return b
			}
			n, _ := r.ReadAt(b, start)
			return b[:n]
		}
	}

	runErr := rd.Run(d)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	d.Finish(rd.Offset())
	stats := rd.Scanner().Stats
	settle()
	rep := &rd.Report
	if rep.Elements == 0 {
		if runErr != nil {
			return nil, fmt.Errorf("gofastxml: reading the input: %w: %w", runErr, gofastcore.ErrMalformed)
		}
		return nil, fmt.Errorf("gofastxml: the input has no XML element: %w", gofastcore.ErrMalformed)
	}

	parts := []*gofastcore.Part{part}
	if d.eng != nil {
		parts = d.eng.Parts()
		out.ValuesCut += d.eng.ValuesCut
		out.NotesCut += d.eng.NotesCut
	}
	metadata(doc, rep, enc, out)
	if d.used != nil {
		mergeMetadata(&doc.Metadata, &d.eng.Meta)
		doc.Metadata.Extra[ExtraProfile] = d.used.Name()
	}
	docWarnings(doc, rep, enc, stats)
	if d.eng != nil {
		for _, k := range d.eng.DatesKept {
			// As go-fast-ooxml, go-fast-odf and go-fast-pdf word it.
			doc.Warn(gofastcore.SeverityInfo, gofastcore.WarnInputRepaired,
				fmt.Sprintf("%s is not a date that can be read; it is kept as written in Metadata.Extra[%q]", "the date of the element "+k.Element, k.Key))
		}
	}
	if ignored != "" {
		// As go-fast-html words it for its Charset.
		doc.Warn(gofastcore.SeverityWarning, WarnCharsetUnsupported,
			fmt.Sprintf("the encoding %q was given with the input and is not decoded; it was ignored", ignored))
	}
	at := rd.Offset()
	last := parts[len(parts)-1]
	if last.Kind == gofastcore.PartStored {
		last = parts[len(parts)-2]
	}
	var locs []engine.ChildLoc
	if d.eng != nil {
		locs = d.eng.ChildLocs
	}
	if !enc.UTF8 {
		var err error
		if at, err = sourceOffsets(parts, locs, dec, r, enc.Skip, at); err != nil {
			last.Warn(gofastcore.SeverityError, gofastcore.WarnPartFailed,
				fmt.Sprintf("reading the input again to map locations to it failed (%v); locations are offsets in the text decoded to UTF-8", err))
		}
	}
	if d.eng != nil {
		d.eng.PartWarnings(last)
		engineWarnings(last, d.eng)
		if childCut > 0 {
			last.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
				gofastcore.DecodeLimitMessage(plural(childCut, "embedded document was", "embedded documents were")+" not handed to the child extractor and kept in the body"))
		}
	}
	partWarnings(last, out, rep, enc, dec, stats, runErr, at, size)
	textWarnings(parts, last, d.eng)
	g.Release()
	if d.eng != nil {
		d.eng.Release()
	}
	rd.Release()
	out.Settle()
	for _, p := range parts {
		if p.Kind == gofastcore.PartStored && o.Parts != (gofastcore.PartRange{}) {
			continue
		}
		if p.Kind != gofastcore.PartStored && !o.Parts.Contains(p.Number) {
			continue
		}
		if p.Kind != gofastcore.PartStored && int64(len(doc.Parts)) >= maxParts {
			doc.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded,
				fmt.Sprintf("the document has more parts than Limits.MaxParts (%d); the parts after part %d were left out", maxParts, doc.Parts[len(doc.Parts)-1].Number))
			continue
		}
		n := cleanedPart(p, &out.Cleaned, d.eng)
		if p == last {
			n.Add(out.Cleaned.Rest)
		}
		loss.Cleaned(p.Warn, n, "")
		p.Finish()
		doc.Parts = append(doc.Parts, *p)
	}
	if d.eng != nil {
		children(doc, d.eng)
	}
	loss.Cleaned(doc.Warn, cleanedMetadata(&doc.Metadata, &out.Cleaned, d.eng), "the document's metadata")
	if len(doc.Parts) == 0 {
		return nil, fmt.Errorf("gofastxml: the document has %d parts, none selected: %w", len(parts), gofastcore.ErrNoPartsSelected)
	}
	return doc, nil
}

func engineOptions(o *gofastcore.Options) engine.Options {
	return engine.Options{Spans: o.Spans, NoImages: o.Images == gofastcore.ImagesNone}
}

// mergeMetadata adds what a profile's rules gave to the metadata.
func mergeMetadata(dst, src *gofastcore.Metadata) {
	if src.Title != "" {
		dst.Title = src.Title
	}
	dst.Authors = append(dst.Authors, src.Authors...)
	dst.Keywords = append(dst.Keywords, src.Keywords...)
	if src.Subject != "" {
		dst.Subject = src.Subject
	}
	if src.Language != "" {
		dst.Language = src.Language
	}
	if src.Application != "" {
		dst.Application = src.Application
	}
	if !src.Created.IsZero() {
		dst.Created = src.Created
	}
	if !src.Modified.IsZero() {
		dst.Modified = src.Modified
	}
	maps.Copy(dst.Extra, src.Extra)
}

func engineWarnings(part *gofastcore.Part, e *engine.Engine) {
	limit := func(msg string) { part.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded, msg) }
	if e.ColumnsCut > 0 {
		limit(fmt.Sprintf("%s past %d columns cut", plural(e.ColumnsCut, "table", "tables"), engine.MaxTableColumns))
	}
	if e.TextCut > 0 {
		limit(fmt.Sprintf("%s (table cells, values, labels) longer than %d bytes cut", plural(e.TextCut, "text", "texts"), MaxCellBytes))
	}
	if e.RowSpanCut > 0 {
		limit(fmt.Sprintf("%s spanning more than %d rows cut to that span", plural(e.RowSpanCut, "cell", "cells"), engine.MaxRowSpan))
	}
	if e.SpansCut > 0 {
		limit(fmt.Sprintf("%s past 100000 in one block left out", plural(e.SpansCut, "span", "spans")))
	}
	if e.DocsCut > 0 {
		limit(fmt.Sprintf("%s of embedded documents longer than %d bytes cut", plural(e.DocsCut, "content", "contents"), engine.MaxAttachmentBytes))
	}
	if e.DocTextCut > 0 {
		limit(fmt.Sprintf("%s of embedded documents kept in the body longer than %d bytes cut", plural(e.DocTextCut, "text", "texts"), MaxCellBytes))
	}
	if e.ChildrenCut > 0 {
		limit(fmt.Sprintf("%s past %d not handed to the child extractor; their text is in the body", plural(e.ChildrenCut, "embedded document", "embedded documents"), maxChildren))
	}
	if e.AttachmentsCut > 0 {
		limit(fmt.Sprintf("%s longer than %d bytes of base64, or past %d embedded documents, not handed to the child extractor and not in the body", plural(e.AttachmentsCut, "attachment", "attachments"), engine.MaxAttachmentBytes, maxChildren))
	}
	if e.AttachmentsBad > 0 {
		part.Warn(gofastcore.SeverityWarning, gofastcore.WarnInputStreamDamaged,
			fmt.Sprintf("%s not valid base64: not handed to the child extractor; the text is in the body as written", plural(e.AttachmentsBad, "attachment", "attachments")))
	}
	if e.PartsCut > 0 {
		limit(fmt.Sprintf("%s past %d not started; their content is in the last part", plural(e.PartsCut, "part", "parts"), engine.MaxParts))
	}
}

// sourceOffsets turns the locations of the blocks, and at, from offsets
// in the decoded text into offsets in the file, for input not read as
// UTF-8. The offsets are mapped in increasing order, in one pass over the
// part of the input they reach.
func sourceOffsets(parts []*gofastcore.Part, locs []engine.ChildLoc, dec *xmlenc.Reader, r io.ReaderAt, skip int, at int64) (int64, error) {
	var offs []int64
	for _, part := range parts {
		for _, b := range part.Blocks {
			offs = append(offs, b.Loc.Offset, b.Loc.Offset+b.Loc.Length)
			if b.Table != nil {
				for _, l := range b.Table.RowLocs {
					offs = append(offs, l.Offset, l.Offset+l.Length)
				}
			}
		}
	}
	for _, l := range locs {
		offs = append(offs, l.Offset, l.Offset+l.Length)
	}
	offs = append(offs, at)
	slices.Sort(offs)
	offs = slices.Compact(offs)
	src := slices.Clone(offs)
	if err := dec.Map(r, int64(skip), src); err != nil {
		return at, err
	}
	get := func(o int64) int64 {
		i, _ := slices.BinarySearch(offs, o)
		return src[i] + int64(skip)
	}
	for _, part := range parts {
		for i := range part.Blocks {
			l := &part.Blocks[i].Loc
			start, end := get(l.Offset), get(l.Offset+l.Length)
			l.Offset, l.Length = start, end-start
			if t := part.Blocks[i].Table; t != nil {
				// A row's location is in the file as the block's is; a
				// row with none (a header row of the profile's) keeps
				// none.
				for j := range t.RowLocs {
					if r := &t.RowLocs[j]; r.Offset != 0 || r.Length != 0 {
						start, end := get(r.Offset), get(r.Offset+r.Length)
						r.Offset, r.Length = start, end-start
					}
				}
			}
		}
	}
	for i := range locs {
		l := &locs[i]
		start, end := get(l.Offset), get(l.Offset+l.Length)
		l.Offset, l.Length = start, end-start
	}
	return get(at), nil
}

// childExtracted reports whether ExtractChild extracted the document, or
// returned the stub of one it did not: a stub has no parts and says why,
// the depth limit with limit.exceeded (core v0.2.0).
func childExtracted(c *gofastcore.Document) bool {
	for _, w := range c.Warnings {
		switch w.Code {
		case gofastcore.WarnChildNotExtracted, gofastcore.WarnChildUnsupported,
			gofastcore.WarnChildEncrypted, gofastcore.WarnChildFailed:
			return false
		case gofastcore.WarnLimitExceeded:
			if len(c.Parts) == 0 {
				return false
			}
		}
	}
	return true
}

// children appends the documents the engine handed over, each with where
// it stands: its part, its element's bytes and the anchor it is under
// (Source.Origin), and in its Metadata.Extra.
func children(doc *gofastcore.Document, eng *engine.Engine) {
	for i, c := range eng.Children {
		l := eng.ChildLocs[i]
		if c.Source.Origin == nil {
			c.Source.Origin = &gofastcore.ChildPlace{Part: l.Part,
				Loc: gofastcore.Location{Offset: l.Offset, Length: l.Length, Anchor: l.Anchor}}
		}
		if c.Metadata.Extra == nil {
			c.Metadata.Extra = map[string]string{}
		}
		c.Metadata.Extra[ExtraParentOffset] = strconv.FormatInt(l.Offset, 10)
		c.Metadata.Extra[ExtraParentLength] = strconv.FormatInt(l.Length, 10)
		c.Metadata.Extra[ExtraParentElement] = l.Element
		if l.Anchor != "" {
			c.Metadata.Extra[ExtraParentAnchor] = l.Anchor
		}
		doc.Children = append(doc.Children, c)
	}
	eng.Children, eng.ChildLocs = nil, nil
}

// tagBytes is MaxTagBytes; tests lower it.
var tagBytes = MaxTagBytes

func metadata(doc *gofastcore.Document, rep *xmlread.Report, enc xmlenc.Result, out *generic.Out) {
	extra := map[string]string{}
	value := func(v string) string {
		v, n, cut := generic.CleanValue(clean.TrimSpace(v), MaxValueBytes)
		if cut {
			out.ValuesCut++
		}
		return out.Cleaned.Note(v, n)
	}
	set := func(k, v string) {
		if v = value(v); v != "" {
			extra[k] = v
		}
	}
	set(ExtraRoot, rep.RootName)
	set(ExtraRootNamespace, rep.RootURI)
	set(ExtraSchemaLocation, strings.Join(clean.Fields(rep.SchemaLocation), " "))
	set(ExtraNoNamespaceSchemaLocation, rep.NoNSSchemaLoc)
	if d := rep.Doctype; d != nil {
		set(ExtraDoctype, d.Name)
		set(ExtraDoctypePublic, d.PublicID)
		set(ExtraDoctypeSystem, d.SystemID)
	}
	set(ExtraEncoding, enc.Name())
	doc.Metadata.Extra = extra
	if lang := clean.TrimSpace(rep.RootLang); lang != "" && len(lang) <= generic.MaxLangBytes {
		doc.Metadata.Language = value(lang)
	}
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// encodingName names the encoding in a message: UTF-8, else the label
// Extra gives.
func encodingName(enc xmlenc.Result) string {
	if enc.UTF8 {
		return "UTF-8"
	}
	return enc.Name()
}

// invalidMessage is the text.unmapped_glyphs message for n byte sequences
// that are not valid in the encoding enc, each read as U+FFFD. The
// wording is the series'.
func invalidMessage(n int, enc string) string {
	if n == 1 {
		return "1 byte sequence is not valid " + enc + " and is read as U+FFFD"
	}
	return fmt.Sprintf("%d byte sequences are not valid %s and are read as U+FFFD", n, enc)
}

// replacedMessage is the text.unmapped_glyphs message for n character
// references to no character, each read as U+FFFD. The wording is the
// series', as go-fast-html has it.
func replacedMessage(n int) string {
	if n == 1 {
		return "1 character reference names no character (&#0;, a surrogate or a number past U+10FFFF) and is read as U+FFFD"
	}
	return fmt.Sprintf("%d character references name no character (&#0;, a surrogate or a number past U+10FFFF) and are read as U+FFFD", n)
}

func docWarnings(doc *gofastcore.Document, rep *xmlread.Report, enc xmlenc.Result, stats xmlscan.Stats) {
	if enc.Unsupported != "" {
		// As go-fast-html words it for the encoding its document declares.
		doc.Warn(gofastcore.SeverityWarning, WarnCharsetUnsupported,
			fmt.Sprintf("the document declares the encoding %q, which is not decoded; it was read as %s", enc.Unsupported, encodingName(enc)))
	}
	switch {
	case enc.Detected && enc.Unsupported != "":
		doc.Warn(gofastcore.SeverityWarning, gofastcore.WarnTextEncodingDetected,
			fmt.Sprintf("the encoding declared is not decoded and the text is not UTF-8; it was read as %s, recognised from its bytes", enc.Name()))
	case enc.Detected:
		doc.Warn(gofastcore.SeverityWarning, gofastcore.WarnTextEncodingDetected,
			fmt.Sprintf("no encoding is declared and the text is not UTF-8; it was read as %s, recognised from its bytes", enc.Name()))
	}
	// One input.repaired for the document (core's rule: a shared code
	// once per document): the places read leniently, and those that break
	// a rule of XML the scanner reads past, kept as written, in core's
	// words (xmlscan's Malformed.Message).
	// A document type declaration with an internal subset out of place
	// is said in core's words (xmlscan.InternalSubsetMessage), once, and
	// not counted again among the places read leniently.
	var repaired []string
	if n := rep.Repairs - rep.LateSubsets + stats.EntitiesRecursive; n > 0 {
		repaired = append(repaired, fmt.Sprintf("%s where the markup is not well formed read leniently (mismatched or unclosed tags, a stray < or &, attributes without quotes or values, references to an entity inside its own replacement)",
			plural(n, "place", "places")))
	}
	if msg := xmlscan.InternalSubsetMessage(rep.LateSubsets); msg != "" {
		repaired = append(repaired, msg)
	}
	if m := malformed(stats.Malformed, rep, enc); m.Total() > 0 {
		repaired = append(repaired, m.Message())
	}
	if len(repaired) > 0 {
		doc.Warn(gofastcore.SeverityWarning, gofastcore.WarnInputRepaired, strings.Join(repaired, "; "))
	}
	// One warning for the document, naming every kind, worded by core's
	// ExternalReferenceMessage as in every go-fast library: "3 references
	// to files or addresses outside the document (an external DTD subset,
	// external entity references); nothing was fetched".
	total, kinds := 0, make([]string, 0, len(rep.External))
	for kind, n := range rep.External {
		switch {
		case n == 1:
			kinds = append(kinds, xmlread.RefKindNames[kind][0])
		case n > 1:
			kinds = append(kinds, xmlread.RefKindNames[kind][1])
		}
		total += n
	}
	if total > 0 {
		doc.Warn(gofastcore.SeverityWarning, gofastcore.WarnInputExternalReference, gofastcore.ExternalReferenceMessage(total, strings.Join(kinds, ", ")))
	}
	// Worded by core's UnreadContentMessage, as in every go-fast library.
	if msg := gofastcore.UnreadContentMessage([]gofastcore.Unread{{N: rep.PIs,
		One: "processing instruction (not read as text)", Many: "processing instructions (not read as text)"}}); msg != "" {
		doc.Warn(gofastcore.SeverityWarning, gofastcore.WarnInputUnreadContent, msg)
	}
}

func partWarnings(part *gofastcore.Part, out *generic.Out, rep *xmlread.Report, enc xmlenc.Result, dec *xmlenc.Reader, stats xmlscan.Stats, runErr error, at, size int64) {
	declare, unread := "the file does not declare", ""
	if list := unreadDeclarations(rep); list != "" {
		declare, unread = "the declarations read do not declare", "; declarations not read may declare them ("+list+")"
	}
	if rep.Assumed > 0 {
		part.Warn(gofastcore.SeverityInfo, WarnEntitiesAssumed,
			fmt.Sprintf("%s to entities %s read as the HTML 4 character entities of those names%s; the file's external DTD subset was not loaded",
				plural(rep.Assumed, "reference", "references"), declare, unread))
	}
	if rep.Undeclared > 0 {
		part.Warn(gofastcore.SeverityWarning, WarnEntityUndeclared,
			fmt.Sprintf("%s to entities %s kept in the text as written%s", plural(rep.Undeclared, "reference", "references"), declare, unread))
	}
	// One text.unmapped_glyphs for the part, naming each kind (core
	// v0.2.0: a shared code once per part).
	var unmapped []string
	if n := stats.InvalidUTF8 + dec.Invalid(); n > 0 {
		unmapped = append(unmapped, invalidMessage(n, encodingName(enc)))
	}
	if n := rep.CharRefsReplaced; n > 0 {
		unmapped = append(unmapped, replacedMessage(n))
	}
	if len(unmapped) > 0 {
		part.Warn(gofastcore.SeverityWarning, gofastcore.WarnTextUnmappedGlyphs, strings.Join(unmapped, "; "))
	}
	limit := func(msg string) { part.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded, msg) }
	// The bounds of the scanner, in one message worded by core
	// (xmlscan.Stats.CutMessage), as in every go-fast library.
	if stats.Cuts() > 0 {
		limit(stats.CutMessage())
	}
	if out.NotesCut > 0 {
		limit(fmt.Sprintf("%s (attributes, comments) left out: more than %d waited for the block they stand in",
			plural(out.NotesCut, "note", "notes"), generic.MaxPendingBlocks))
	}
	if out.NamesCut > 0 {
		limit(fmt.Sprintf("%s longer than %d bytes cut", plural(out.NamesCut, "name", "names"), MaxNameBytes))
	}
	if out.PathsCut > 0 {
		limit(fmt.Sprintf("%s of element names longer than %d bytes cut", plural(out.PathsCut, "path", "paths"), MaxPathBytes))
	}
	if out.ValuesCut > 0 {
		limit(fmt.Sprintf("%s longer than %d bytes cut", plural(out.ValuesCut, "attribute value", "attribute values"), MaxValueBytes))
	}
	switch {
	case out.Stopped, out.Full:
		limit(gofastcore.TextLimitMessage(stopMessage(part, out, max(size-at, 0))))
	case runErr != nil:
		part.Warn(gofastcore.SeverityError, gofastcore.WarnPartFailed, fmt.Sprintf("reading stopped: %v", runErr))
	}
}

// cleanedPart returns what cleaning counted in the text a part given
// holds: in its blocks, its name, and the names and anchors of the
// documents that stand in it. Each text is counted once: of one given in
// the metadata too (a title that is a heading), or in two parts, what is
// counted is the first part's. Text that is not given (what a limit left
// out, a row that was dropped, a part not selected) is in no count.
func cleanedPart(p *gofastcore.Part, c *generic.Cleaned, eng *engine.Engine) clean.Counts {
	n := c.Part(p)
	if eng != nil && !c.Empty() {
		for i, l := range eng.ChildLocs {
			if l.Part == p.Number {
				n.Add(c.Take(eng.Children[i].Source.Name))
				n.Add(c.Take(l.Anchor))
			}
		}
	}
	return n
}

// cleanedMetadata returns what cleaning counted in the metadata, less
// what is counted on a part.
func cleanedMetadata(m *gofastcore.Metadata, c *generic.Cleaned, eng *engine.Engine) clean.Counts {
	if c.Empty() {
		return clean.Counts{}
	}
	n := c.Metadata(m)
	if eng != nil {
		for k := range m.Extra {
			n.Add(eng.ExtraCounts(k))
		}
	}
	return n
}

// stopMessage says, for limit.exceeded, where reading stopped at the
// text budget: which tables it stopped in, with unread bytes of input
// left. A table known to have lost a row (the row being read, or rows
// the budget could not take) "is cut off after its row N". Of a table
// whose rows read are all there, it is only known that reading stopped
// before its element ended: it "has its rows up to row N", and the file
// may or may not have more. A row is counted in the block's rows, header
// rows with it. Several tables are named in the order of their blocks
// in the part.
func stopMessage(part *gofastcore.Part, out *generic.Out, unread int64) string {
	var cut, open []string
	add := func(c generic.TableCut) {
		if n := strconv.Itoa(len(c.Table.Rows)); c.Dropped {
			cut = append(cut, n)
		} else {
			open = append(open, n)
		}
	}
	found := 0
	for i := range part.Blocks {
		if t := part.Blocks[i].Table; t != nil {
			if k := slices.IndexFunc(out.TableCuts, func(c generic.TableCut) bool { return c.Table == t }); k >= 0 {
				add(out.TableCuts[k])
				found++
			}
		}
	}
	if found < len(out.TableCuts) {
		// One stands in a part before this one: as they ended.
		cut, open = cut[:0], open[:0]
		for _, c := range out.TableCuts {
			add(c)
		}
	}
	first := func(named, all int) string {
		if all > named {
			return fmt.Sprintf(" (the first %d)", named)
		}
		return ""
	}
	var b strings.Builder
	switch n := out.TablesCut; {
	case n == 1 && len(cut) == 1:
		fmt.Fprintf(&b, "the table is cut off after its row %s; ", cut[0])
	case n > 0 && len(cut) == 0:
		// Past the tables named (MaxTableCuts).
		fmt.Fprintf(&b, "%d more tables are cut off; ", n)
	case n > 0:
		fmt.Fprintf(&b, "%d tables are cut off: after their rows %s, in the order of their blocks%s; ", n, strings.Join(cut, ", "), first(len(cut), n))
	}
	switch n := out.TablesOpen; {
	case n == 0:
		fmt.Fprintf(&b, "reading stopped with about %d bytes of input left unread", unread)
	case n == 1 && len(open) == 1:
		fmt.Fprintf(&b, "reading stopped inside a table, which has its rows up to row %s; rows after it, if the file has any, are not read; about %d bytes of input left unread", open[0], unread)
	case len(open) == 0:
		fmt.Fprintf(&b, "reading stopped inside %d more tables; rows after those they have, if the file has any, are not read; about %d bytes of input left unread", n, unread)
	default:
		fmt.Fprintf(&b, "reading stopped inside %d tables, which have their rows up to rows %s, in the order of their blocks%s; rows after those, if the file has any, are not read; about %d bytes of input left unread", n, strings.Join(open, ", "), first(len(open), n), unread)
	}
	return b.String()
}

// textWarnings says of each part with no text which it is: a part of
// pictures alone is part.image_only, and the document with no block is
// part.no_text, on its last part (last), as it always was.
//
// A part of pictures alone is one where the profile's image rules made
// at least one image block and nothing made a block of another kind: no
// paragraph, heading, caption, table or note, not a comment either. An
// image's alternative text is the image's, not text of the part: the
// warning is the same whether the images have alternative text or not,
// and whatever Options.Images is, with ImagesNone too, where the text
// stands as notes of type attribute and an image with none leaves no
// block (the engine decides it before it takes the image blocks out:
// Engine.ImageOnly). So a part whose only blocks are those notes is
// part.image_only, and a document left with no block because its
// images, all it has, have no alternative text is part.image_only, not
// part.no_text. A part whose reading failed (part.failed) has neither,
// as in go-fast-ooxml. Generic reading makes no image block, and gives
// no part.image_only.
func textWarnings(parts []*gofastcore.Part, last *gofastcore.Part, eng *engine.Engine) {
	for _, p := range parts {
		pictures := eng != nil && eng.ImageOnly(p)
		switch {
		case pictures && !p.Has(gofastcore.WarnPartFailed):
			p.Warn(gofastcore.SeverityWarning, gofastcore.WarnPartImageOnly, "")
		case p == last && len(p.Blocks) == 0 && !pictures:
			p.Warn(gofastcore.SeverityInfo, gofastcore.WarnPartNoText, "no text")
		}
	}
}

// unreadDeclarations lists the declarations of the file not read, which
// may declare an entity a reference names that the declarations read do
// not: document type declarations with an internal subset out of place,
// passed over (input.repaired says them); references to parameter
// entities in the internal subset, whose replacement text is not read;
// the text of the declaration read past the token limit (limit.exceeded
// says the cut). It is "" when every declaration was read, and the file
// can be said not to declare the entity.
func unreadDeclarations(rep *xmlread.Report) string {
	var list []string
	if n := rep.LateSubsets; n > 0 {
		list = append(list, plural(n, "document type declaration", "document type declarations")+" with an internal subset passed over")
	}
	if d := rep.Doctype; d != nil && d.ParamRefs > 0 {
		list = append(list, plural(d.ParamRefs, "parameter entity reference", "parameter entity references")+" in the internal subset not expanded")
	}
	if rep.DoctypeCut {
		list = append(list, "the document type declaration's text past the token limit")
	}
	return strings.Join(list, ", ")
}

// malformed is what the scanner counted that breaks a rule of XML, less
// what the reading counts already as places read leniently (Repairs): a
// "&" that starts no reference and a character reference cut short (the
// scanner's Stats.Repairs), text outside the root element, an element
// after it, and a document type declaration after the root element or
// after another. A reference to an entity not declared is the reader's to
// resolve, and xml.entity_undeclared says it. An XML declaration naming
// an encoding the input is not in (xmlscan.RuleEncoding) is counted from
// what the encoding was read as (xmlenc's Result.Contradicted): the
// scanner reads the input decoded, and does not.
func malformed(m xmlscan.Malformed, rep *xmlread.Report, enc xmlenc.Result) xmlscan.Malformed {
	m[xmlscan.RuleAmpersand], m[xmlscan.RuleCharRef], m[xmlscan.RuleEntity] = 0, 0, 0
	m[xmlscan.RuleTextOutside], m[xmlscan.RuleSecondRoot] = 0, 0
	m[xmlscan.RuleDoctype] = max(0, m[xmlscan.RuleDoctype]-rep.LateDoctypes)
	if enc.Contradicted() {
		m[xmlscan.RuleEncoding] = 1
	}
	return m
}
