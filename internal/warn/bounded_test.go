package warn

import (
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core/clean"
)

// CleanBounded gives what clean.StringCounts gives for text that fits,
// and for text past the bound once cleaned the longest whole characters
// within it, with the counts of those alone.
func TestCleanBounded(t *testing.T) {
	for _, c := range []struct {
		name  string
		in    string
		flags clean.Flags
		limit int
		want  string
		c1    int
		over  int
	}{
		{"fits", "a\u0080b", clean.Prose, 5, "a\u20acb", 1, 0},
		{"longer once cleaned", strings.Repeat("\u0080", 4), clean.Prose, 8, strings.Repeat("\u20ac", 2), 2, 6},
		{"cut at a character", "ab\u00e9\u00e9", clean.Verbatim, 5, "ab\u00e9", 0, 2},
		{"a ligature is whole or not there", "a\ufb03\ufb03", clean.Prose, 5, "affi", 0, 3},
		{"what is removed before the cut is counted", "a\x01b\x01c\x01d", clean.Verbatim, 3, "abc", 0, 1},
		{"trimmed", "  ab cd  ", clean.Trim, 3, "ab", 0, 3},
		{"nothing fits", "\u0080", clean.Prose, 2, "", 0, 3},
	} {
		got, n, over := CleanBounded([]byte(c.in), c.flags, c.limit)
		if got != c.want || n.Mapped != c.c1 || over != c.over {
			t.Errorf("%s: %q, %d read as windows-1252, %d left out; want %q, %d, %d", c.name, got, n.Mapped, over, c.want, c.c1, c.over)
		}
		if len(got) > c.limit {
			t.Errorf("%s: %d bytes, past %d", c.name, len(got), c.limit)
		}
	}
	if _, n, _ := CleanBounded([]byte("a\x01b\x01c\x01d"), clean.Verbatim, 3); n.Removed != 2 {
		t.Errorf("%d control characters counted as removed, want the 2 before the cut", n.Removed)
	}
}
