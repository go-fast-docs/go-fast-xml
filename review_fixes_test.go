package gofastxml

// The review of 2026-12-14: one test per finding. Each failed before the
// change it names.

import (
	"testing"
	"time"

	"github.com/go-fast-docs/go-fast-core"
)

const rfDateProf = `{"profile":"rfdate","format":1,"match":[{"root":"r"}],"rules":[
 {"match":"r","as":"transparent"},
 {"match":"p","as":"block","kind":"paragraph"},
 {"match":"issued","as":"metadata","field":"created"},
 {"match":"changed","as":"metadata","field":"modified"}
]}`

// A date with a zone and no time (xsd:date, as eForms writes
// cbc:IssueDate) fills the field: it is the start of its day in the zone
// it names. A date that cannot be read is kept as written in
// Metadata.Extra and flagged, in the words of go-fast-ooxml, go-fast-odf
// and go-fast-pdf.
func TestDateWithZone(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"2025-01-14+01:00", "2025-01-14T00:00:00+01:00"},
		{"2025-01-14Z", "2025-01-14T00:00:00Z"},
		{"2025-01-14-05:30", "2025-01-14T00:00:00-05:30"},
		{"2025-01-14", "2025-01-14T00:00:00Z"},
	} {
		doc := extractWith(t, rfDateProf, `<r><issued>`+c.in+`</issued><changed>`+c.in+`</changed><p>x</p></r>`, nil)
		if got := doc.Metadata.Created.Format(time.RFC3339); got != c.want {
			t.Errorf("%s: Created = %s, want %s", c.in, got, c.want)
		}
		if got := doc.Metadata.Modified.Format(time.RFC3339); got != c.want {
			t.Errorf("%s: Modified = %s, want %s", c.in, got, c.want)
		}
		if v, ok := doc.Metadata.Extra["created"]; ok {
			t.Errorf("%s: Extra[created] = %q, want none: the date was read", c.in, v)
		}
		if w := warned(doc, gofastcore.WarnInputRepaired); w != "" {
			t.Errorf("%s: input.repaired %q, want none", c.in, w)
		}
	}
}

func TestDateKeptAsWrittenIsFlagged(t *testing.T) {
	doc := extractWith(t, rfDateProf, `<r><issued>Tue, 14 Jan 2025 10:00:00 EST</issued><issued>14 janvier 2025</issued><changed>2025-01-15+01:00</changed><p>x</p></r>`, nil)
	if !doc.Metadata.Created.IsZero() {
		t.Errorf("Created = %v, want zero", doc.Metadata.Created)
	}
	if got, want := doc.Metadata.Extra["created"], "Tue, 14 Jan 2025 10:00:00 EST\n14 janvier 2025"; got != want {
		t.Errorf("Extra[created] = %q, want %q", got, want)
	}
	var got []gofastcore.Warning
	for _, w := range doc.AllWarnings() {
		if w.Code == gofastcore.WarnInputRepaired {
			got = append(got, w)
		}
	}
	// One warning for the element and key, however many dates it holds.
	want := `the date of the element issued is not a date that can be read; it is kept as written in Metadata.Extra["created"]`
	if len(got) != 1 || got[0].Message != want || got[0].Severity != gofastcore.SeverityInfo {
		t.Errorf("input.repaired = %+v, want one info warning %q", got, want)
	}
	// A date that was read and found the field filled is in Extra, as
	// before, and is not flagged: it is a date that can be read.
	doc = extractWith(t, rfDateProf, `<r><issued>2025-01-14</issued><issued>2025-01-15</issued><p>x</p></r>`, nil)
	if got := doc.Metadata.Extra["created"]; got != "2025-01-15" {
		t.Errorf("Extra[created] = %q, want the second date", got)
	}
	if w := warned(doc, gofastcore.WarnInputRepaired); w != "" {
		t.Errorf("input.repaired %q, want none", w)
	}
}
