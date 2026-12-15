package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/go-fast-docs/go-fast-core"
)

// defaultTimeout is the longest one file may take when -timeout is not
// given, the same in every go-fast command. It comes from measurement: on
// a Raspberry Pi 4 with 2 GB the slowest legitimate file that fitted in
// its memory took 23.8 s beside other work.
const defaultTimeout = 30 * time.Second

// timeoutHelp is the help of -timeout, the same sentence in every go-fast
// command.
const timeoutHelp = "the longest one file may take, with the files embedded in it; one that takes longer fails, and the next is read (0: no limit)"

// timeoutError is the error of a file that took longer than -timeout. It
// is a limit of the command's, as the bounds on sizes are.
type timeoutError struct{ limit time.Duration }

func (e *timeoutError) Error() string {
	return fmt.Sprintf("not read within %v, the longest one file may take (-timeout)", e.limit)
}

func (e *timeoutError) Unwrap() error { return gofastcore.ErrLimitExceeded }

// withTimeout is context.WithTimeout. A test puts another in its place.
var withTimeout = context.WithTimeout

// startFile starts the clock of one file. It returns the context to read
// the file with, and a function to call once with the error the reading
// gave, which stops the clock and returns the file's error: a
// timeoutError if the limit passed, whatever the reading returned, so
// that a document the deadline cut short is never written as a whole one.
// A limit of 0 is none.
func startFile(ctx context.Context, limit time.Duration) (context.Context, func(error) error) {
	if limit == 0 {
		return ctx, func(err error) error { return err }
	}
	fctx, cancel := withTimeout(ctx, limit)
	return fctx, func(err error) error {
		defer cancel()
		// A library can see that the deadline has passed a moment before
		// the context's Err says so.
		if ctx.Err() == nil && (fctx.Err() != nil || errors.Is(err, context.DeadlineExceeded)) {
			return &timeoutError{limit}
		}
		return err
	}
}
