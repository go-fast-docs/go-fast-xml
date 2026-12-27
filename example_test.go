// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastxml_test

import (
	"context"
	"fmt"
	"log"
	"strings"

	"github.com/go-fast-docs/go-fast-xml"
)

// A document no profile fits: its text in file order, each block with the
// path of its element.
func ExampleExtract() {
	const file = `<order><customer>Ada</customer><note>Leave at the door.</note></order>`
	doc, err := gofastxml.Extract(context.Background(), strings.NewReader(file), int64(len(file)), nil)
	if err != nil {
		log.Fatal(err)
	}
	for _, b := range doc.Parts[0].Blocks {
		fmt.Printf("%s: %s\n", b.Loc.Element, b.Text)
	}
	// Output:
	// order/customer: Ada
	// order/note: Leave at the door.
}
