// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastxml

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/go-fast-docs/go-fast-core"
)

// failsAt reads r until offset at, and fails there and after: with err,
// or, where ctx is given, with the error of ctx, once stop has been
// called and ctx is done.
type failsAt struct {
	r    io.ReaderAt
	at   int64
	err  error
	ctx  context.Context
	stop func()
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
	if f.ctx != nil {
		f.stop()
		<-f.ctx.Done()
		return n, f.ctx.Err()
	}
	return n, f.err
}

// checkReadError checks what Extract returns where reading src, said to
// be of the given size, fails at offset at: no document, and an error in
// which errors.Is finds gofastcore.ErrMalformed and the reader's own, and
// whose message begins with prefix and has the reader's. Where the read
// fails because the context is done, the error is the context's, and not
// ErrMalformed.
func checkReadError(t *testing.T, name, src string, at, size int64, prefix string) {
	t.Helper()
	for _, cause := range []error{errDisk, io.ErrUnexpectedEOF} {
		doc, err := Extract(t.Context(), failsAt{r: strings.NewReader(src), at: at, err: cause}, size, nil)
		if doc != nil || !errors.Is(err, gofastcore.ErrMalformed) || !errors.Is(err, cause) ||
			!strings.HasPrefix(err.Error(), prefix) || !strings.Contains(err.Error(), cause.Error()) {
			t.Errorf("%s, a read that fails at %d of %d with %q: document %v, error %v", name, at, size, cause, doc != nil, err)
		}
	}
	for _, cause := range []error{context.Canceled, context.DeadlineExceeded} {
		ctx, stop := context.WithCancel(t.Context())
		f := failsAt{r: strings.NewReader(src), at: at, ctx: ctx, stop: stop}
		if cause == context.DeadlineExceeded {
			f.ctx, stop = context.WithTimeout(t.Context(), time.Millisecond)
			f.stop = func() {}
		}
		doc, err := Extract(f.ctx, f, size, nil)
		stop()
		if doc != nil || !errors.Is(err, cause) || errors.Is(err, gofastcore.ErrMalformed) {
			t.Errorf("%s, a read that fails at %d of %d, the context done: document %v, error %v; want %v", name, at, size, doc != nil, err, cause)
		}
	}
}

// checkFileReadError checks the same of a file that opens and cannot be
// read: a directory.
func checkFileReadError(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	if info, err := os.Stat(dir); err != nil || info.Size() < 512 || runtime.GOOS == "windows" {
		t.Log("a directory has no size to read here")
		return
	}
	doc, err := ExtractFile(t.Context(), dir, nil)
	var cause *fs.PathError
	if doc != nil || !errors.Is(err, gofastcore.ErrMalformed) || !errors.As(err, &cause) {
		t.Errorf("a directory: document %v, error %v", doc != nil, err)
	}
}

// An input that cannot be read is gofastcore.ErrMalformed and the
// reader's error: where the start cannot be read, where it ends before
// the size given, and where reading fails before an element. Once an
// element is read, a failure is part.failed, and what was read is given.
func TestReadError(t *testing.T) {
	src := "<r><p>one</p>" + strings.Repeat("<p>two</p>", 200000) + "</r>"
	const prefix = "gofastxml: reading the input: "
	checkReadError(t, "the start", src, 0, int64(len(src)), prefix)
	checkReadError(t, "the start", src, 100, int64(len(src)), prefix)
	checkReadError(t, "shorter than its size", "<r/>", 4, 10, prefix)
	comment := "<!--" + src + "--><r/>"
	checkReadError(t, "before an element", comment, 1500000, int64(len(comment)), prefix)
	checkFileReadError(t)

	doc, err := (&Extractor{}).Extract(t.Context(), failsAt{r: strings.NewReader(src), at: 1500000, err: errDisk}, int64(len(src)), nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := cleanWarnings(doc, gofastcore.WarnPartFailed); len(got) != 1 || !strings.Contains(got[0], errDisk.Error()) || len(blocks(doc)) < 1000 {
		t.Errorf("after an element: %q, %d blocks", got, len(blocks(doc)))
	}
}
