package gofastxml

import (
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

// failsAt reads r until offset at, and fails there and after.
type failsAt struct {
	r  io.ReaderAt
	at int64
}

var errDisk = errors.New("the disk is gone")

func (f failsAt) ReadAt(p []byte, off int64) (int, error) {
	if off+int64(len(p)) <= f.at {
		return f.r.ReadAt(p, off)
	}
	n := 0
	if off < f.at {
		n, _ = f.r.ReadAt(p[:f.at-off], off)
	}
	return n, errDisk
}

// An input that cannot be read is gofastcore.ErrMalformed, with the
// reader's error in the message, as in go-fast-html, go-fast-email and
// go-fast-rtf: where the start cannot be read, where it ends before the
// size given, and where reading fails before an element. Once an element is read, a failure
// is part.failed, and what was read is given.
func TestReadError(t *testing.T) {
	src := "<r><p>one</p>" + strings.Repeat("<p>two</p>", 200000) + "</r>"
	for _, c := range []struct {
		name, src string
		at, size  int64
		want      string
	}{
		{"the start", src, 100, int64(len(src)), errDisk.Error()},
		{"shorter than its size", "<r/>", 4, 10, "gofastxml: reading the input: "},
		{"before an element", "<!--" + src + "--><r/>", 1500000, int64(len(src)) + 11, errDisk.Error()},
	} {
		doc, err := (&Extractor{}).Extract(t.Context(), failsAt{strings.NewReader(c.src), c.at}, c.size, nil)
		if doc != nil || !errors.Is(err, gofastcore.ErrMalformed) || !strings.HasPrefix(err.Error(), "gofastxml: reading the input: ") || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: document %v, error %v", c.name, doc != nil, err)
		}
	}
	doc, err := (&Extractor{}).Extract(t.Context(), failsAt{strings.NewReader(src), 1500000}, int64(len(src)), nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := cleanWarnings(doc, gofastcore.WarnPartFailed); len(got) != 1 || !strings.Contains(got[0], errDisk.Error()) || len(blocks(doc)) < 1000 {
		t.Errorf("after an element: %q, %d blocks", got, len(blocks(doc)))
	}
}
