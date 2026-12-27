// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-xml/internal/generic"
	"github.com/go-fast-docs/go-fast-xml/internal/profile"
	"github.com/go-fast-docs/go-fast-xml/internal/xmlread"
)

// splits is an Engine that counts the token sets made for the values of
// open elements, by looking at what they keep after each start tag.
type splits struct {
	*Engine
	// sets: the sets seen, kept so that no address is used again.
	sets map[uintptr]map[string]bool
}

func (s *splits) StartElement(r *xmlread.Reader, el *xmlread.Element) {
	s.Engine.StartElement(r, el)
	for i := range s.frames {
		for _, set := range s.frames[i].tokens {
			s.sets[reflect.ValueOf(set).Pointer()] = set
		}
	}
}

// A token test splits an element's value once, however many rules test it
// and however many children they test it for: splitting it for each of N
// children costs N times the value's length. The count is of the sets
// made, not of the time they take.
func TestTokenTestOnce(t *testing.T) {
	const rules = 50
	var b strings.Builder
	for i := range rules {
		fmt.Fprintf(&b, `{"match":"d[@c~='t%d']/p","as":"heading","level":2},`, i)
	}
	p, err := profile.Load(strings.NewReader(`{"profile":"tokens","format":1,"match":[{"root":"r"}],"rules":[`+b.String()+`
 {"match":"r","as":"transparent"},{"match":"d","as":"transparent"},
 {"match":"p","as":"block","kind":"paragraph"}]}`), false)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []int{1, 100, 400} {
		src := `<r><d c="` + strings.Repeat("v ", 16*n) + ` t49">` + strings.Repeat("<p>x</p>", n) + `</d></r>`
		part := &gofastcore.Part{Kind: gofastcore.PartBody, Number: 1}
		rd := xmlread.NewBytes(t.Context(), []byte(src), xmlread.Options{})
		out := generic.NewOut(part, nil)
		out.Pos, out.Scanner = rd.Offset, rd.Scanner()
		s := &splits{New(p, out, Options{}), map[uintptr]map[string]bool{}}
		if err := rd.Run(s); err != nil {
			t.Fatal(err)
		}
		if len(s.sets) != 1 {
			t.Errorf("%d children, %d rules: the value was split %d times, want once", n, rules, len(s.sets))
		}
		headings := 0
		for _, b := range part.Blocks {
			if b.Kind == gofastcore.KindHeading {
				headings++
			}
		}
		if headings != n {
			t.Errorf("%d children: %d headings", n, headings)
		}
	}
}
