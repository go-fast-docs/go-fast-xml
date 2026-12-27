// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastxml

import (
	"bytes"
	"embed"
	"fmt"
	"io"
	"slices"
	"sync"

	"github.com/go-fast-docs/go-fast-core/xmlscan"
	"github.com/go-fast-docs/go-fast-xml/internal/engine"
	"github.com/go-fast-docs/go-fast-xml/internal/generic"
	"github.com/go-fast-docs/go-fast-xml/internal/profile"
	"github.com/go-fast-docs/go-fast-xml/internal/xmlread"
)

// Profile maps the elements of one XML schema to the shared model. See
// PROFILE_FORMAT.md. A Profile is immutable and safe for concurrent use.
type Profile struct {
	p *profile.Profile
}

// Name returns the profile's name, as Metadata.Extra["xml.profile"] gives it.
func (p *Profile) Name() string { return p.p.Name }

// Title returns the profile's description.
func (p *Profile) Title() string { return p.p.Title }

// LoadProfile reads and validates a profile. An error names the rule it
// is about.
func LoadProfile(r io.Reader) (*Profile, error) {
	p, err := profile.Load(r, false)
	if err != nil {
		return nil, err
	}
	return &Profile{p}, nil
}

// ProfileNone is the name that forces generic reading.
const ProfileNone = "none"

// Warning codes of profile reading.
const (
	// WarnUnmappedElements (info): elements the profile has no rule for
	// were read generically; the message names them with counts.
	WarnUnmappedElements = engine.WarnUnmappedElements
	// WarnUnmappedAttributes (warning): attributes of elements the
	// profile maps that no rule reads; the message names them
	// (element@attribute) with counts. Their values are not in the output.
	WarnUnmappedAttributes = engine.WarnUnmappedAttributes
	// WarnSkippedElements (warning): elements a user profile's skip rules
	// left out.
	WarnSkippedElements = engine.WarnSkipped
)

// ExtraProfile is the Metadata.Extra key naming the profile used.
const ExtraProfile = "xml.profile"

// AttrAnchorParent is the Attrs key of the identifier of the nearest
// enclosing element a profile names with "anchor".
const AttrAnchorParent = engine.AttrAnchorParent

// AttrHeaderSource is "profile" on a table whose header row is the fixed
// text of the profile's "header", not text of the file.
const AttrHeaderSource = engine.AttrHeaderSource

//go:embed profiles/*.json
var profileFiles embed.FS

// builtinProfile is a built-in profile, compiled when it is first needed:
// all of them together take some 30 ms, which each run of a command that
// reads one file would pay.
type builtinProfile struct {
	name  string   // the file it is in, without .json
	roots []string // the names of the root elements its "match" gives
	once  sync.Once
	p     *Profile
}

// builtins are the built-in profiles in the order they are tried, by name.
// TestBuiltinRoots compares them with the files.
var builtins = [...]builtinProfile{
	{name: "akn", roots: []string{"akomaNtoso"}},
	{name: "boamp", roots: []string{"ann", "ANNONCE"}},
	{name: "canada-laws", roots: []string{"Statute", "Regulation", "Bill"}},
	{name: "cda", roots: []string{"ClinicalDocument"}},
	{name: "cii", roots: []string{"CrossIndustryInvoice"}},
	{name: "clml", roots: []string{"Legislation"}},
	{name: "dila-juri", roots: []string{"TEXTE_JURI_JUDI", "TEXTE_JURI_ADMIN", "TEXTE_JURI_CONSTIT"}},
	{name: "dita", roots: []string{"topic", "concept", "task", "reference", "glossentry", "glossgroup", "troubleshooting", "dita", "map", "bookmap", "subjectScheme", "learningContent"}},
	{name: "docbook", roots: []string{"set", "book", "part", "reference", "refentry", "article", "chapter", "appendix", "preface", "colophon", "dedication", "acknowledgements", "glossary", "bibliography", "index", "section", "sect1", "sect2", "sect3", "sect4", "sect5", "refsection", "simplesect", "topic", "partintro", "table", "informaltable", "figure", "example", "equation", "glossentry", "procedure", "sidebar", "note", "itemizedlist", "orderedlist", "variablelist", "para", "refsect1", "qandaset", "bibliodiv", "glossdiv"}},
	{name: "eforms", roots: []string{"ContractNotice", "ContractAwardNotice", "PriorInformationNotice"}},
	{name: "feed", roots: []string{"rss", "feed", "RDF"}},
	{name: "formex", roots: []string{"ACT", "ANNEX", "DOC", "PUBLICATION", "CONS.ACT", "CONS.ANNEX", "CONS.OTH", "GENERAL"}},
	{name: "jats", roots: []string{"article", "pmc-articleset"}},
	{name: "legifrance", roots: []string{"ARTICLE", "TEXTE_VERSION", "SECTION_TA", "TEXTELR", "JO", "CONTENEUR", "TEXTEKALI", "IDCC", "TEXTE_CNIL"}},
	{name: "newsml-g2", roots: []string{"newsItem", "packageItem", "newsMessage", "knowledgeItem", "conceptItem", "planningItem", "catalogItem", "catalog"}},
	{name: "nitf", roots: []string{"nitf"}},
	{name: "patent", roots: []string{"us-patent-grant", "us-patent-application", "patent-application-publication", "ep-patent-document", "wo-patent-document", "patent-document"}},
	{name: "pubmed", roots: []string{"PubmedArticleSet"}},
	{name: "s1000d", roots: []string{"dmodule", "pm", "dml"}},
	{name: "service-public", roots: []string{"Publication", "ServiceComplementaire", "Arborescence", "Menu", "Redirections", "DatesModImp", "CentresDeContact"}},
	{name: "ted", roots: []string{"TED_EXPORT"}},
	{name: "tei", roots: []string{"TEI", "teiCorpus"}},
	{name: "tmx", roots: []string{"tmx"}},
	{name: "ubl", roots: []string{"Invoice", "CreditNote"}},
	{name: "xliff", roots: []string{"xliff"}},
	{name: "xliff2", roots: []string{"xliff"}},
}

// load returns the profile, compiled.
func (b *builtinProfile) load() *Profile {
	b.once.Do(func() {
		data, err := profileFiles.ReadFile("profiles/" + b.name + ".json")
		if err != nil {
			panic(err)
		}
		p, err := profile.Load(bytes.NewReader(data), true)
		if err != nil {
			panic(fmt.Sprintf("gofastxml: built-in profile %s: %v", b.name, err))
		}
		b.p = &Profile{p}
	})
	return b.p
}

// BuiltinProfiles returns the built-in profiles in the order they are
// tried.
func BuiltinProfiles() []*Profile {
	ps := make([]*Profile, len(builtins))
	for i := range builtins {
		ps[i] = builtins[i].load()
	}
	return ps
}

// BuiltinProfile returns the built-in profile of that name, or nil.
func BuiltinProfile(name string) *Profile {
	for i := range builtins {
		if builtins[i].name == name {
			return builtins[i].load()
		}
	}
	return nil
}

// matching returns the first profile that applies to a document with the
// root element e, the caller's own before the built-in ones, or nil.
func (x *Extractor) matching(e *xmlread.Element, doctypePublic string) *Profile {
	root := rootPath{e}
	for _, p := range x.Profiles {
		if p != nil && p.p.MatchesRoot(root, doctypePublic) {
			return p
		}
	}
	for i := range builtins {
		if b := &builtins[i]; slices.Contains(b.roots, e.Local) {
			if p := b.load(); p.p.MatchesRoot(root, doctypePublic) {
				return p
			}
		}
	}
	return nil
}

// forced returns the profile Extractor.Profile names; none is (nil, true).
func (e *Extractor) forced() (*Profile, bool, error) {
	switch e.Profile {
	case "":
		return nil, false, nil
	case ProfileNone:
		return nil, true, nil
	}
	for _, p := range e.Profiles {
		if p != nil && p.Name() == e.Profile {
			return p, true, nil
		}
	}
	if p := BuiltinProfile(e.Profile); p != nil {
		return p, true, nil
	}
	return nil, false, fmt.Errorf("gofastxml: no profile named %q", e.Profile)
}

// rootPath is the path of the root element, for matching profiles.
type rootPath struct{ el *xmlread.Element }

func (p rootPath) Len() int { return 1 }
func (p rootPath) Name(int) profile.QName {
	return profile.QName{URI: p.el.URI, Local: p.el.Local}
}
func (p rootPath) Attr(_ int, q profile.QName) (string, bool) { return p.el.Attr(q.URI, q.Local) }

// Declares reports whether the root declares the namespace uri.
func (p rootPath) Declares(uri string) bool {
	for _, a := range p.el.Attrs {
		if a.URI == xmlscan.XMLNSNamespace && a.Value == uri {
			return true
		}
	}
	return false
}

// dispatch hands the events to the generic reader until the root element
// comes, then to the profile that matches it, if any.
type dispatch struct {
	x       *Extractor
	out     *generic.Out
	g       *generic.Generic
	eng     *engine.Engine
	h       xmlread.Handler
	opts    engine.Options
	forced  *Profile
	none    bool
	started bool
	used    *Profile
}

func (d *dispatch) StartElement(r *xmlread.Reader, e *xmlread.Element) {
	if !d.started {
		d.started = true
		p := d.forced
		if p == nil && !d.none {
			pub := ""
			if dt := r.Report.Doctype; dt != nil {
				pub = dt.PublicID
			}
			p = d.x.matching(e, pub)
		}
		if p != nil {
			d.g.Finish(e.Start)
			d.used = p
			if d.out.Part.Blocks == nil {
				// A profile makes fewer blocks of the same input
				// than generic reading, which the first room was
				// sized for.
				d.out.Hint = generic.ProfileBlocksHint(d.out.Size)
			}
			d.eng = engine.New(p.p, d.out, d.opts)
			d.h = d.eng
		}
	}
	d.h.StartElement(r, e)
}

func (d *dispatch) EndElement(r *xmlread.Reader, e *xmlread.Element, start, end int64) {
	d.h.EndElement(r, e, start, end)
}

func (d *dispatch) Text(r *xmlread.Reader, t []byte, start, end int64) { d.h.Text(r, t, start, end) }

func (d *dispatch) Comment(r *xmlread.Reader, t []byte, final bool, start, end int64) {
	d.h.Comment(r, t, final, start, end)
}

func (d *dispatch) Stop() bool { return d.h.Stop() }

func (d *dispatch) Finish(end int64) {
	if d.eng != nil {
		d.eng.Finish(end)
		return
	}
	d.g.Finish(end)
}
