package warn

import (
	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/blocktext"
	"github.com/go-fast-docs/go-fast-core/clean"
)

// Built is what a paragraph builder's cleaning has counted so far: the
// control characters it removed and the code points from U+0080 to
// U+009F it read as windows-1252 characters or replaced by U+FFFD.
func Built(bt *blocktext.Builder) clean.Counts {
	return clean.Counts{Removed: bt.Removed, Mapped: bt.Mapped, Replaced: bt.Replaced}
}

// Since is what the builder has counted since before was taken (Built).
func Since(bt *blocktext.Builder, before clean.Counts) clean.Counts {
	return clean.Counts{
		Removed:  bt.Removed - before.Removed,
		Mapped:   bt.Mapped - before.Mapped,
		Replaced: bt.Replaced - before.Replaced,
	}
}

// Cleaned raises what cleaning did to text, in the words every library
// of the series uses: gofastcore.WarnTextControlCharactersRemoved for
// the control characters removed, and
// gofastcore.WarnTextC1ReadAsWindows1252 for the code points from U+0080
// to U+009F read as windows-1252 characters or replaced by U+FFFD. where
// says what text ("the shared strings"); an empty where is "the text".
// It raises nothing for a count of zero.
func Cleaned(raise func(severity gofastcore.Severity, code, message string), n clean.Counts, where string) {
	if msg := gofastcore.ControlCharactersRemovedMessage(n.Removed, where); msg != "" {
		raise(gofastcore.SeverityInfo, gofastcore.WarnTextControlCharactersRemoved, msg)
	}
	if msg := gofastcore.C1ReadAsWindows1252Message(n.Mapped, n.Replaced, where); msg != "" {
		raise(gofastcore.SeverityWarning, gofastcore.WarnTextC1ReadAsWindows1252, msg)
	}
}
