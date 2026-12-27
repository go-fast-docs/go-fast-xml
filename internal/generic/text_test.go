// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package generic

import (
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core/clean"
)

// Characters written by their numbers, to keep them visible in the source.
var (
	nbsp = string(rune(0xA0))
	nel  = string(rune(0x85))
	c1   = string(rune(0x90))
	dots = string(rune(0x2026))
	ffi  = string(rune(0xFB03))
	repl = string(rune(0xFFFD))
	eAc  = string(rune(0xE9))
)

func TestBuilder(t *testing.T) {
	for _, c := range []struct {
		in       []string
		preserve bool
		want     string
		lead     bool
		trail    bool
	}{
		{[]string{"  a \n\t b  ", " c "}, false, "a b c", true, true},
		{[]string{nbsp + "x" + nbsp + " y" + nbsp}, false, "x" + nbsp + " y", true, true},
		{[]string{"\n  line 1\n\tline 2  \n"}, true, "line 1\n\tline 2", true, true},
		{[]string{"a\x00b\x1bc" + nel + "d" + c1 + "e"}, false, "abc" + dots + "d" + repl + "e", false, false},
		{[]string{nel + "a" + nel}, false, dots + "a" + dots, false, false},
		{[]string{ffi + "x", repl + "y"}, false, "ffix" + repl + "y", false, false},
	} {
		var b Builder
		for _, s := range c.in {
			b.Append([]byte(s), c.preserve)
		}
		if got := b.String(); got != c.want || b.Lead() != c.lead || b.Trail() != c.trail {
			t.Errorf("%q: %q lead %v trail %v", c.in, got, b.Lead(), b.Trail())
		}
	}
}

// CleanName and CleanValue remove control characters, read code points
// from U+0080 to U+009F as windows-1252 characters and keep a U+FFFD; a
// line end or a tab in a value is a space.
func TestCleanName(t *testing.T) {
	if got := CleanName("a" + repl + "b\x01" + nel + eAc); got != "a"+repl+"b"+dots+eAc {
		t.Errorf("%q", got)
	}
	v, n, cut := CleanValue("a\r\nb\tc\x01"+nel+c1+eAc, 100)
	if v != "a b c"+dots+repl+eAc || n != (clean.Counts{Removed: 1, Mapped: 1, Replaced: 1}) || cut {
		t.Errorf("%q %+v cut %v", v, n, cut)
	}
	v, n, cut = CleanValue(strings.Repeat(nel, 10), 20)
	if v != strings.Repeat(dots, 6) || n != (clean.Counts{Mapped: 6}) || !cut {
		t.Errorf("%q %+v cut %v", v, n, cut)
	}
}

// AppendWithin keeps the text within its room as it is written, whatever
// cleaning makes of it, cuts text that needs no cleaning where its bytes
// are, and counts what it wrote.
func TestAppendWithin(t *testing.T) {
	for _, c := range []struct {
		in       string
		preserve bool
		room     int
		want     string
		cut      bool
		mapped   int
	}{
		{"abcdef", false, 6, "abcdef", false, 0},
		{"abcdef", false, 5, "abcde", true, 0},
		{"ab" + eAc, false, 3, "ab", true, 0},
		{nel + nel, false, 6, dots + dots, false, 2},
		{nel + nel, false, 5, dots, true, 1},
		{nel + nel, false, 4, dots, true, 1},
		{nel, false, 2, "", true, 0},
		{"a" + nel + "b", false, 4, "a" + dots, true, 1},
		{strings.Repeat(nel, 100), false, 200, strings.Repeat(dots, 66), true, 66},
		{strings.Repeat("a"+nel, 100), false, 300, strings.Repeat("a"+dots, 75), true, 75},
		{nel + "\r\n" + nel, true, 7, dots + "\n" + dots, false, 2},
		{nel, false, -1, "", true, 0},
	} {
		var b Builder
		b.Append([]byte("x"), false)
		if cut := b.AppendWithin([]byte(c.in), c.preserve, c.room); cut != c.cut {
			t.Errorf("%q in %d: cut %v", c.in, c.room, cut)
		}
		if got := b.String(); got != "x"+c.want {
			t.Errorf("%q in %d: %q, want %q", c.in, c.room, got, "x"+c.want)
		}
		if n := b.Counts(); n != (clean.Counts{Mapped: c.mapped}) {
			t.Errorf("%q in %d: counted %+v, want %d", c.in, c.room, n, c.mapped)
		}
	}
}

// Cleaned finds the counts of a string again by the string itself, once,
// and not by another that says the same.
func TestCleaned(t *testing.T) {
	c := Cleaned{room: 1000}
	one := clean.Counts{Mapped: 1}
	a, b := c.Note("x", one), c.Note("x", one)
	plain := c.Note("x", clean.Counts{})
	if n := c.Take(plain); n != (clean.Counts{}) {
		t.Errorf("a string nothing was counted in: %+v", n)
	}
	if !c.Has(a) || !c.Has(b) || c.Take(a) != one || c.Take(a) != (clean.Counts{}) || c.Take(b) != one || !c.Empty() {
		t.Errorf("not each once: %+v", c)
	}
	if c.room != 1000 || c.Rest != (clean.Counts{}) {
		t.Errorf("room %d, rest %+v", c.room, c.Rest)
	}
	// No text left, and no room left: counted at once.
	c.Note("", one)
	if s := c.Note(strings.Repeat("y", 1000), one); c.Has(s) || c.Rest != (clean.Counts{Mapped: 2}) {
		t.Errorf("rest %+v", c.Rest)
	}
}
