// Package warn holds what the warnings of this library share: values held
// to a bound when they are cleaned, and what cleaning changed.
package warn

import (
	"unicode/utf8"

	"github.com/go-fast-docs/go-fast-core/charset"
	"github.com/go-fast-docs/go-fast-core/clean"
)

// CleanBounded is clean.StringCounts with the string held to limit
// bytes: the bound on what is given of a value, where cleaning can make
// text longer than it was read (a code point from U+0080 to U+009F, two
// bytes, read as a windows-1252 character of three). Text past the bound
// once cleaned is cut where a character starts, and over is the bytes of
// the cleaned text left out, 0 for text that fits. The counts are those
// of the text given: what is cut off is not counted, as text that is
// given nowhere raises no count.
func CleanBounded(b []byte, flags clean.Flags, limit int) (s string, n clean.Counts, over int) {
	s, n = clean.StringCounts(b, flags)
	if len(s) <= limit {
		return s, n, 0
	}
	// The bytes that gave the text up to the bound, cleaned again alone:
	// up to the end of the character that gave the last byte kept, so
	// that what is removed after it is not counted; or, where one
	// character gave bytes on both sides of the bound (a ligature
	// written as its letters), up to its start.
	whole := len(s)
	k := len(charset.CutUTF8(s, limit))
	if k == 0 {
		return "", clean.Counts{}, whole
	}
	// The map is made of a copy, as it keeps its input: b then stays the
	// caller's, which may hold it in a buffer on its stack. Text past its
	// bound is rare, and the copy is of that text only.
	_, _, m := clean.StringMapCounts(append([]byte(nil), b...), flags)
	last, from := m.Source(k-1), m.Source(k)
	if last != from {
		_, size := utf8.DecodeRune(b[last:])
		from = last + size
	}
	s, n = clean.StringCounts(b[:from], flags)
	return s, n, whole - len(s)
}
