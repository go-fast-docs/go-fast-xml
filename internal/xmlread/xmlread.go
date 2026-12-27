// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

// Package xmlread turns the scanner's tokens into element events for a
// consumer that builds blocks, and keeps what every consumer needs: the
// stack of open elements with their names, namespaces, attributes,
// xml:space and offsets; the document type declaration and its entities;
// and the counts of what the file holds that is reported rather than read
// (external references, processing instructions, repairs, cuts).
//
// The generic reader is one consumer (package generic); a profile-driven
// one implements the same Handler and hands the elements it has no rule
// for to the generic builder.
package xmlread

import (
	"bytes"
	"context"
	"io"
	"sync"

	"github.com/go-fast-docs/go-fast-core/charset"
	"github.com/go-fast-docs/go-fast-core/entity"
	"github.com/go-fast-docs/go-fast-core/xmlscan"
	"github.com/go-fast-docs/go-fast-xml/internal/dtd"
)

// Namespaces the reader recognises.
const (
	NamespaceXSI      = "http://www.w3.org/2001/XMLSchema-instance"
	NamespaceXInclude = "http://www.w3.org/2001/XInclude"
	// NamespaceXInclude2003 is the namespace of the 2003 draft that some
	// files still use.
	NamespaceXInclude2003 = "http://www.w3.org/2003/XInclude"
)

// Attr is an attribute of an element, as strings that stay valid.
type Attr struct {
	Name  string // qualified, as written
	URI   string // namespace; empty for none
	Local string
	Value string // decoded and normalized as XML requires
}

// Element is an open element.
type Element struct {
	Name  string // qualified, as written, prefix included
	Local string
	URI   string // namespace; empty for none
	// Attrs are the element's attributes, valid during the handler's
	// StartElement only: they are released when it returns, so that
	// open elements hold little whatever the file. Names are cut to
	// xmlscan.MaxNameKept bytes, values to xmlscan's MaxValueBytes.
	// Name and Local are cut to xmlscan.MaxNameKept bytes too.
	Attrs []Attr
	// Depth is 1 for the root.
	Depth int
	// Preserve reports that xml:space="preserve" is in effect.
	Preserve bool
	// Start and End are the offsets of the start tag in the decoded text.
	Start, End int64
	// Data is for the consumer: anything it keeps per element.
	Data any
}

// Attr returns the value of the attribute with the given namespace and
// local name.
func (e *Element) Attr(uri, local string) (string, bool) {
	for i := range e.Attrs {
		if e.Attrs[i].Local == local && e.Attrs[i].URI == uri {
			return e.Attrs[i].Value, true
		}
	}
	return "", false
}

// Handler consumes the events of one reading.
type Handler interface {
	// StartElement is called when e opens; e is the top of the stack.
	StartElement(r *Reader, e *Element)
	// EndElement is called when e closes, before it leaves the stack;
	// start and end are the offsets of its end tag (equal when it has
	// none).
	EndElement(r *Reader, e *Element, start, end int64)
	// Text is character data, CDATA and entity replacements, in pieces.
	Text(r *Reader, text []byte, start, end int64)
	// Comment is a piece of a comment; final marks its last piece.
	Comment(r *Reader, text []byte, final bool, start, end int64)
	// Stop reports that the consumer wants no more events.
	Stop() bool
}

// Kinds of external reference, in the order they are reported.
const (
	RefExternalSubset = iota
	RefExternalEntity
	RefStylesheet
	RefXInclude
	refKinds
)

// RefKindNames names the kinds for messages: one, and several.
var RefKindNames = [refKinds][2]string{
	{"an external DTD subset", "external DTD subsets"},
	{"an external entity reference", "external entity references"},
	{"an xml-stylesheet instruction", "xml-stylesheet instructions"},
	{"an XInclude element", "XInclude elements"},
}

// Report counts what the reading found besides the events.
type Report struct {
	// External counts references a conforming processor would load, by
	// kind (Ref*). Nothing is loaded.
	External [refKinds]int
	// PIs counts processing instructions other than the XML declaration
	// and xml-stylesheet.
	PIs int
	// Assumed counts references to undeclared entities read as the
	// character HTML 4 gives that name, in a file with an
	// external DTD subset; Undeclared those kept as written.
	Assumed, Undeclared int
	// Repairs counts places where damaged markup was read leniently. It
	// leaves out what CharRefsReplaced counts.
	Repairs int
	// LateDoctypes counts the document type declarations after the root
	// element has begun or after another, not read: Repairs counts them
	// too. LateSubsets counts those of them with an internal subset
	// (xmlscan.InternalSubset): a reference to an entity one declares is
	// counted in Undeclared or Assumed, as one to an entity not declared.
	LateDoctypes, LateSubsets int
	// DoctypeCut reports that the declaration read (Doctype) was cut at
	// the token limit (the scanner's Stats.DoctypesCut): what it declares
	// past the bound is not read.
	DoctypeCut bool
	// CharRefsReplaced counts character references to no character XML
	// allows (&#0;, a surrogate, a number past U+10FFFF), each read as
	// U+FFFD: those of the document, and those in the values of the entity
	// declarations read, whether or not the document uses the entity.
	CharRefsReplaced int
	// Elements counts elements read.
	Elements int
	// Root is the root element, Doctype the declaration, if any.
	RootName, RootURI string
	RootLang          string
	SchemaLocation    string
	NoNSSchemaLoc     string
	Doctype           *dtd.Doctype
}

// Options configures a reading.
type Options struct {
	Scan xmlscan.Options
	// Allow, when set, is asked before the replacement of an internal
	// entity, of n bytes, is read in place of a reference. Once it
	// reports false, that reference and every expanding one after it
	// are kept as written and counted in the scanner's
	// Stats.EntitiesCut, as the scanner does when its own bounds refuse
	// one (Options.Scan.ExpansionLimit, MaxEntityDepth).
	Allow func(n int) bool
}

// Reader reads one document.
type Reader struct {
	s      *xmlscan.Scanner
	stack  []*Element
	free   []*Element
	names  map[string]string
	recent [16]string // the names interned last (intern)
	ents   map[string][]byte
	Report Report
	ctx    context.Context
	allow  func(n int) bool
	// refused is set once allow has refused an expansion.
	refused bool
}

// New returns a Reader of the decoded text r. ExpansionLimit in opts
// bounds entity expansion.
func New(ctx context.Context, r io.Reader, opts Options) *Reader {
	rd := newReader(ctx, opts.Allow)
	so := opts.Scan
	scanOptions(&so)
	so.Resolve, so.Interrupt = rd.resolve, ctx.Err
	rd.s = xmlscan.New(r, &so)
	return rd
}

// scanOptions sets what this library asks of core's scanner, whatever
// the caller's options: damaged markup is read on through (Recover),
// comments, processing instructions and the document type declaration
// are tokens (Markup), every token has its offsets (Spans), and the
// input is already UTF-8, decoded by xmlenc (Decoded). A value's bound
// keeps this library's default where the caller sets none.
func scanOptions(so *xmlscan.Options) {
	so.Recover, so.Markup, so.Spans, so.Decoded = true, true, true, true
	if so.MaxValueBytes == 0 {
		so.MaxValueBytes = xmlscan.DefaultMaxValueBytes
	}
}

// NewBytes is New for text in memory.
func NewBytes(ctx context.Context, data []byte, opts Options) *Reader {
	rd := newReader(ctx, opts.Allow)
	so := opts.Scan
	scanOptions(&so)
	so.Resolve, so.Interrupt = rd.resolve, ctx.Err
	rd.s = xmlscan.NewBytes(data, &so)
	return rd
}

// room is what a Reader gives back for the next document: its table of
// names, empty, and elements with nothing in them.
type room struct {
	names map[string]string
	stack []*Element
	free  []*Element
}

// The most of each that is kept: clearing a table takes as long as it is
// large, and most documents have a few dozen names.
const (
	maxKeptNames    = 256
	maxKeptElements = 64
	maxKeptAttrs    = 16
)

var rooms sync.Pool

func newReader(ctx context.Context, allow func(n int) bool) *Reader {
	r := &Reader{ctx: ctx, allow: allow}
	if k, _ := rooms.Get().(*room); k != nil {
		r.names, r.stack, r.free = k.names, k.stack, k.free
	} else {
		r.names = map[string]string{}
	}
	return r
}

// Release keeps the Reader's room for the next document. Neither the
// Reader nor an Element it gave is used after it.
func (r *Reader) Release() {
	r.s.Release()
	k := room{names: r.names}
	if len(r.names) > maxKeptNames {
		k.names = map[string]string{}
	}
	clear(k.names)
	if free := append(r.free, r.stack...); len(free) <= maxKeptElements {
		for _, e := range free {
			attrs := e.Attrs[:0]
			if cap(attrs) > maxKeptAttrs {
				attrs = nil
			}
			clear(attrs[:cap(attrs)])
			*e = Element{Attrs: attrs}
		}
		clear(r.stack)
		k.stack, k.free = r.stack[:0], free
	}
	r.names, r.stack, r.free, r.recent = nil, nil, nil, [16]string{}
	rooms.Put(&k)
}

// Scanner returns the scanner, for its Stats and Err.
func (r *Reader) Scanner() *xmlscan.Scanner { return r.s }

// Stack returns the open elements, the root first.
func (r *Reader) Stack() []*Element { return r.stack }

// Top returns the innermost open element, or nil.
func (r *Reader) Top() *Element {
	if len(r.stack) == 0 {
		return nil
	}
	return r.stack[len(r.stack)-1]
}

// Offset returns the offset in the decoded text the reading has reached.
func (r *Reader) Offset() int64 { return r.s.Offset() }

// intern returns b as a string, shared between equal names. The names
// met last are looked at first, one slot for each length and first byte:
// a document repeats a few names most of the time.
func (r *Reader) intern(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	slot := &r.recent[(len(b)*31+int(b[0]))%len(r.recent)]
	if *slot == string(b) {
		return *slot
	}
	s, ok := r.names[string(b)]
	if !ok {
		s = string(b)
		if len(r.names) < 4096 && len(b) <= 256 {
			r.names[s] = s
		}
	}
	*slot = s
	return s
}

// resolve decides a general entity reference (decision D3 of the plan).
func (r *Reader) resolve(name []byte) ([]byte, xmlscan.Resolution) {
	if d := r.Report.Doctype; d != nil {
		if e, ok := d.Entities[string(name)]; ok {
			if e.External {
				r.Report.External[RefExternalEntity]++
				return nil, xmlscan.Keep
			}
			if r.refused || r.allow != nil && !r.allow(len(e.Value)) {
				r.refused = true
				r.s.Stats.EntitiesCut++
				return nil, xmlscan.Keep
			}
			return e.Value, xmlscan.Expand
		}
		if d.HasExternal {
			if v, ok := r.ents[string(name)]; ok {
				r.Report.Assumed++
				return v, xmlscan.Insert
			}
			if v, ok := entity.Classic(string(name)); ok {
				if r.ents == nil {
					r.ents = map[string][]byte{}
				}
				r.ents[string(name)] = []byte(v)
				r.Report.Assumed++
				return r.ents[string(name)], xmlscan.Insert
			}
		}
	}
	r.Report.Undeclared++
	return nil, xmlscan.Keep
}

func isSpaceOnly(b []byte) bool {
	for _, c := range b {
		if c != ' ' && c != '\t' && c != '\n' && c != '\r' {
			return false
		}
	}
	return true
}

// Run reads the document to its end, or until the handler stops or the
// context is done, and returns the scanner's error or the context's.
func (r *Reader) Run(h Handler) error {
	s := r.s
	rootDone := false
	defer func() {
		r.Report.Repairs += s.Stats.Repairs - s.Stats.CharRefsReplaced
		r.Report.CharRefsReplaced += s.Stats.CharRefsReplaced
	}()
	for n := 0; ; n++ {
		if n&1023 == 0 {
			if err := r.ctx.Err(); err != nil {
				return err
			}
		}
		if h.Stop() {
			return nil
		}
		switch s.Next() {
		case xmlscan.EOF:
			return s.Err()
		case xmlscan.Doctype:
			if r.Report.Doctype != nil || r.Report.Elements > 0 {
				r.Report.Repairs++ // a second or late declaration is not read
				r.Report.LateDoctypes++
				if xmlscan.InternalSubset(s.Text()) {
					r.Report.LateSubsets++
				}
				continue
			}
			// The first Doctype token: a cut counted is its own.
			r.Report.DoctypeCut = s.Stats.DoctypesCut > 0
			r.Report.Doctype = dtd.Parse(s.Text())
			r.Report.CharRefsReplaced += r.Report.Doctype.CharRefsReplaced
			if r.Report.Doctype.HasExternal {
				r.Report.External[RefExternalSubset]++
			}
			r.Report.External[RefExternalEntity] += r.Report.Doctype.ExternalParamRefs
		case xmlscan.PI:
			switch t := s.Target(); {
			case bytes.EqualFold(t, []byte("xml")):
			case string(t) == "xml-stylesheet":
				r.Report.External[RefStylesheet]++
			default:
				r.Report.PIs++
			}
		case xmlscan.Start:
			if len(r.stack) == 0 && rootDone {
				r.Report.Repairs++ // a second root element
			}
			e := r.open()
			r.Report.Elements++
			if e.Depth == 1 && !rootDone {
				r.root(e)
			}
			if e.Local == "include" && (e.URI == NamespaceXInclude || e.URI == NamespaceXInclude2003) {
				r.Report.External[RefXInclude]++
			}
			h.StartElement(r, e)
			// What an open element holds is bounded: its attributes are
			// the handler's to read during StartElement only.
			clear(e.Attrs)
			e.Attrs = e.Attrs[:0]
		case xmlscan.End:
			e := r.Top()
			if e == nil {
				continue
			}
			start, end := s.Span()
			h.EndElement(r, e, start, end)
			r.close()
			if len(r.stack) == 0 {
				rootDone = true
			}
		case xmlscan.Text:
			t := s.Text()
			if len(r.stack) == 0 && !isSpaceOnly(t) {
				r.Report.Repairs++ // text outside the root element
			}
			start, end := s.Span()
			h.Text(r, t, start, end)
		case xmlscan.Comment:
			start, end := s.Span()
			h.Comment(r, s.Text(), s.Final(), start, end)
		}
	}
}

// open makes the Element of the current Start token and pushes it.
func (r *Reader) open() *Element {
	s := r.s
	var e *Element
	if n := len(r.free); n > 0 {
		e = r.free[n-1]
		r.free = r.free[:n-1]
		attrs := e.Attrs[:0]
		*e = Element{Attrs: attrs}
	} else {
		e = &Element{}
	}
	// The scanner gives the whole name at a Start token, as long as a tag
	// may be: an open element keeps the cut part, as an attribute does,
	// so that a stack of open elements holds little whatever the file.
	e.Name = r.intern(kept(s.Name()))
	e.Local = r.intern(kept(s.Local()))
	e.URI = r.intern(s.URI())
	e.Depth = len(r.stack) + 1
	e.Start, e.End = s.Span()
	if p := r.Top(); p != nil {
		e.Preserve = p.Preserve
	}
	for i := range s.NumAttr() {
		uri, local, value := s.AttrURIAt(i)
		a := Attr{Name: r.intern(kept(s.AttrNameAt(i))), URI: r.intern(uri), Local: r.intern(kept(local)), Value: string(value)}
		if a.URI == xmlscan.XMLNamespace && a.Local == "space" {
			switch a.Value {
			case "preserve":
				e.Preserve = true
			case "default":
				e.Preserve = false
			}
		}
		e.Attrs = append(e.Attrs, a)
	}
	r.stack = append(r.stack, e)
	return e
}

// kept cuts an attribute name as the scanner cuts element names, to
// xmlscan.MaxNameKept bytes at a character boundary.
func kept(b []byte) []byte {
	return charset.CutUTF8(b, xmlscan.MaxNameKept)
}

func (r *Reader) close() {
	n := len(r.stack)
	e := r.stack[n-1]
	r.stack = r.stack[:n-1]
	e.Data = nil
	r.free = append(r.free, e)
}

// root records what the root element says about the document.
func (r *Reader) root(e *Element) {
	r.Report.RootName, r.Report.RootURI = e.Name, e.URI
	if v, ok := e.Attr(xmlscan.XMLNamespace, "lang"); ok {
		r.Report.RootLang = v
	}
	if v, ok := e.Attr(NamespaceXSI, "schemaLocation"); ok {
		r.Report.SchemaLocation = v
	}
	if v, ok := e.Attr(NamespaceXSI, "noNamespaceSchemaLocation"); ok {
		r.Report.NoNSSchemaLoc = v
	}
}
