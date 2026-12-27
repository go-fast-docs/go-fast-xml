// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package generic

import (
	"context"
	"strconv"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-xml/internal/xmlread"
)

// run reads src with the generic consumer.
func run(t *testing.T, src string) (*Generic, *gofastcore.Part) {
	t.Helper()
	return runWith(t, src, gofastcore.Limits{})
}

// runWith reads src with the generic consumer under limits.
func runWith(t *testing.T, src string, limits gofastcore.Limits) (*Generic, *gofastcore.Part) {
	t.Helper()
	ctx, budget := gofastcore.WithTextBudgetFor(context.Background(), limits, 0)
	defer budget.Close()
	part := &gofastcore.Part{Kind: gofastcore.PartBody, Number: 1}
	g := New(&Out{Part: part, Budget: budget}, Options{})
	rd := xmlread.NewBytes(ctx, []byte(src), xmlread.Options{})
	if err := rd.Run(g); err != nil {
		t.Fatal(err)
	}
	g.Finish(rd.Offset())
	return g, part
}

// Review finding 1: attribute notes of nested elements, with no end tag
// yet, do not pile up past the queue's bound: the text budget, which
// they would all take from. Under a budget they do not fit in, the queue
// stays within it and reading stops; with room, every note is written.
func TestQueueBoundAtStart(t *testing.T) {
	var b strings.Builder
	for range 40 {
		b.WriteString("<e")
		for j := range 1000 {
			b.WriteString(" a" + strconv.Itoa(j) + `="x"`)
		}
		b.WriteString(">")
	}
	b.WriteString("t")
	b.WriteString(strings.Repeat("</e>", 40))
	_, part := run(t, b.String())
	if len(part.Blocks) != 40*1000+1 {
		t.Errorf("%d blocks", len(part.Blocks))
	}
	const budget = 1 << 20
	g, part := runWith(t, b.String(), gofastcore.Limits{MaxTextBytes: budget})
	if cost := g.peak * gofastcore.BlockCost; cost > budget+1000*gofastcore.BlockCost {
		t.Errorf("queue reached %d blocks under a budget of %d bytes", g.peak, budget)
	}
	if !g.out.Spent() || len(part.Blocks) >= 40*1000 {
		t.Errorf("%d blocks, spent %v", len(part.Blocks), g.out.Spent())
	}
}

// Review finding 16: a path is made without recursion at full depth.
func TestDeepPath(t *testing.T) {
	src := strings.Repeat("<a>", 500) + "t" + strings.Repeat("</a>", 500)
	_, part := run(t, src)
	if len(part.Blocks) != 1 || len(part.Blocks[0].Loc.Element) > MaxPathBytes {
		t.Errorf("%d blocks", len(part.Blocks))
	}
}

// TestGrowTo: a full part grows to what the input read so far says it
// will hold, an eighth more, never less than a quarter more than it holds
// nor more than twice; without a position inside the input, a quarter
// more. Append keeps every block when it grows the part.
func TestGrowTo(t *testing.T) {
	for _, c := range []struct {
		n         int
		pos, size int64
		want      int
	}{
		{1000, 500, 1000, 2000},  // half read: 2,000 and an eighth, at most twice
		{1000, 800, 1000, 1406},  // 1,250 and an eighth
		{1000, 950, 1000, 1250},  // 1,053 and an eighth: at least a quarter more
		{1000, 1, 1 << 40, 2000}, // the input says far more: twice
		{1000, 1000, 1000, 1250}, // all read
		{1000, 0, 1000, 1250},    // nothing read
		{4, 2, 3, 6},             // 6 and an eighth (6.75), cut to its integer
	} {
		pos := c.pos
		o := &Out{Size: c.size, Pos: func() int64 { return pos }}
		if got := o.growTo(c.n); got != c.want {
			t.Errorf("growTo(%d) at %d of %d = %d, want %d", c.n, c.pos, c.size, got, c.want)
		}
	}
	part := &gofastcore.Part{Kind: gofastcore.PartBody}
	var pos int64
	o := &Out{Part: part, Hint: 3, Size: 1000, Pos: func() int64 { return pos }}
	for i := range 100 {
		pos = int64(i * 10)
		o.Append(gofastcore.Block{Text: strconv.Itoa(i)})
		if len(part.Blocks) != i+1 || cap(part.Blocks) > 2*max(i, 3) {
			t.Fatalf("after %d blocks: len %d, cap %d", i+1, len(part.Blocks), cap(part.Blocks))
		}
	}
	for i, b := range part.Blocks {
		if b.Text != strconv.Itoa(i) {
			t.Fatalf("block %d is %q", i, b.Text)
		}
	}
}

// TestGrowToInPlace: a part that fills again before reading has moved in
// the input (its blocks come from one entity reference's replacement)
// grows by a quarter, not by what the position would say.
func TestGrowToInPlace(t *testing.T) {
	o := &Out{Size: 1 << 20, Pos: func() int64 { return 1000 }}
	if got := o.growTo(1000); got != 2000 {
		t.Errorf("first growTo(1000) = %d, want 2000", got)
	}
	if got := o.growTo(2000); got != 2500 {
		t.Errorf("growTo(2000) at the same position = %d, want 2500", got)
	}
}

// TestReleaseAfterTakingIn: an element that takes in the blocks of its
// children, waiting in the part, lets go of the room they had; the
// paragraphs taken in were given no Attrs, the one written has its
// element path.
func TestReleaseAfterTakingIn(t *testing.T) {
	src := "<r>" + strings.Repeat("<p>x</p>", 10000) + "t</r>"
	g, part := run(t, src)
	if len(part.Blocks) != 1 || cap(part.Blocks) > 2 {
		t.Fatalf("%d blocks, room for %d", len(part.Blocks), cap(part.Blocks))
	}
	if g.peak < 10000 {
		t.Errorf("the queue held %d blocks", g.peak)
	}
	b := part.Blocks[0]
	if b.Text != strings.Repeat("x", 10000)+"t" || len(b.Attrs) != 0 || b.Loc.Element != "r" {
		t.Errorf("block %q, attrs %v", b.Text[:min(len(b.Text), 20)], b.Attrs)
	}
}
