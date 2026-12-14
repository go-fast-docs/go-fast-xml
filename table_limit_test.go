package gofastxml

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/limittest"
	"github.com/go-fast-docs/go-fast-xml/internal/engine"
)

// rowsInput is a document of one table made as it is read: head, then
// row(i) for i from 1 to rows, then tail. size is its length in bytes.
type rowsInput struct {
	name, profile string
	head, tail    string
	row           func(i int64) string
	// own: rows of the block that are not rows of the file (a header
	// row the profile gives).
	own int
}

// tableInputs are tables of the built-in profiles whose rows all have
// the same length, so that the place of row i is known without reading.
// Each row names its number in every cell: a row kept in part, or out of
// order, shows.
var tableInputs = []rowsInput{
	{name: "TMX", profile: "tmx", own: 1,
		head: `<tmx version="1.4"><header creationtool="t" creationtoolversion="1" segtype="sentence" o-tmf="x" adminlang="en" srclang="en" datatype="plaintext"/><body>`,
		row: func(i int64) string {
			return fmt.Sprintf(`<tu tuid="t%010d"><tuv xml:lang="en"><seg>The weather of day %010d is cold.</seg></tuv><tuv xml:lang="fr"><seg>Le temps du jour %010d est froid.</seg></tuv></tu>`, i, i, i)
		},
		tail: `</body></tmx>`},
	{name: "XLIFF 1.2", profile: "xliff", own: 1,
		head: `<xliff version="1.2" xmlns="urn:oasis:names:tc:xliff:document:1.2"><file original="a.txt" source-language="en" target-language="fr" datatype="plaintext"><body>`,
		row: func(i int64) string {
			return fmt.Sprintf(`<trans-unit id="u%010d"><source>The weather of day %010d is cold.</source><target state="translated">Le temps du jour %010d est froid.</target></trans-unit>`, i, i, i)
		},
		tail: `</body></file></xliff>`},
	{name: "XLIFF 2", profile: "xliff2", own: 1,
		head: `<xliff xmlns="urn:oasis:names:tc:xliff:document:2.0" version="2.0" srcLang="en" trgLang="fr"><file id="f1">`,
		row: func(i int64) string {
			return fmt.Sprintf(`<unit id="u%010d"><segment id="s%010d"><source>The weather of day %010d is cold.</source><target>Le temps du jour %010d est froid.</target></segment></unit>`, i, i, i, i)
		},
		tail: `</file></xliff>`},
	{name: "a CALS table (DocBook)", profile: "docbook",
		head: `<article xmlns="http://docbook.org/ns/docbook" version="5.0"><title>T</title><informaltable><tgroup cols="2"><tbody>`,
		row: func(i int64) string {
			return fmt.Sprintf(`<row><entry>day %010d</entry><entry>The weather of day %010d is cold.</entry></row>`, i, i)
		},
		tail: `</tbody></tgroup></informaltable></article>`},
	{name: "an HTML table (JATS)", profile: "jats",
		head: `<article article-type="research-article" dtd-version="1.2"><front><article-meta><title-group><article-title>T</article-title></title-group></article-meta></front><body><table-wrap id="t1"><table><tbody>`,
		row: func(i int64) string {
			return fmt.Sprintf(`<tr><td>day %010d</td><td>The weather of day %010d is cold.</td></tr>`, i, i)
		},
		tail: `</tbody></table></table-wrap></body></article>`},
}

// firstRow returns the cells of the file's first row, joined by NUL, as
// a reading of two rows with no limit gives them.
func (in *rowsInput) firstRow() (string, error) {
	doc, err := Extract(context.Background(), in.reader(2), in.size(2), nil)
	if err != nil {
		return "", err
	}
	for _, b := range blocks(doc) {
		if b.Table != nil && len(b.Table.Rows) == in.own+2 {
			r := strings.Join(b.Table.Rows[in.own], "\x00")
			if strings.Count(r, "0000000001") < 2 || strings.Contains(r, "0000000002") {
				return "", fmt.Errorf("first row %q", r)
			}
			return r, nil
		}
	}
	return "", errors.New("no table of two rows in a reading with no limit")
}

func (in *rowsInput) rowLen() int64 { return int64(len(in.row(1))) }

func (in *rowsInput) size(rows int64) int64 {
	return int64(len(in.head)) + rows*in.rowLen() + int64(len(in.tail))
}

// reader returns the document with the given number of rows, each made
// when it is read.
func (in *rowsInput) reader(rows int64) io.ReaderAt {
	return &rowsReader{in: in, rows: rows, rowLen: in.rowLen()}
}

type rowsReader struct {
	in           *rowsInput
	rows, rowLen int64
}

func (r *rowsReader) ReadAt(p []byte, off int64) (int, error) {
	head, body := int64(len(r.in.head)), r.rows*r.rowLen
	n := 0
	for n < len(p) {
		var piece string
		switch at := off + int64(n); {
		case at < head:
			piece = r.in.head[at:]
		case at < head+body:
			i := (at - head) / r.rowLen
			piece = r.in.row(i + 1)[(at-head)-i*r.rowLen:]
		case at < head+body+int64(len(r.in.tail)):
			piece = r.in.tail[at-head-body:]
		default:
			return n, io.EOF
		}
		n += copy(p[n:], piece)
	}
	return n, nil
}

var tableCutRE = regexp.MustCompile(`^the limit on text \(Limits\.MaxTextBytes\) was reached; the table is cut off after its row (\d+); reading stopped with about (\d+) bytes of input left unread$`)

// readCutTable reads the input's document of the given rows under a text
// budget of limit and checks what a table the budget ends in must be:
// its first rows, each whole and in order, as many as limit.exceeded
// says; no part.no_text; no more taken than the budget. It returns the
// rows kept.
func readCutTable(in *rowsInput, rows, limit int64) (int, error) {
	size := in.size(rows)
	doc, err := Extract(context.Background(), in.reader(rows), size, &gofastcore.Options{Limits: gofastcore.Limits{MaxTextBytes: limit, MaxDecodedBytes: limit}})
	if err != nil {
		return 0, err
	}
	if err := doc.Validate(); err != nil {
		return 0, err
	}
	if got := doc.Metadata.Extra[ExtraProfile]; got != in.profile {
		return 0, fmt.Errorf("read with the profile %q, want %q", got, in.profile)
	}
	var said, unread int64 = -1, 0
	for _, w := range doc.AllWarnings() {
		switch w.Code {
		case gofastcore.WarnPartNoText:
			return 0, errors.New("part.no_text for a part that keeps rows")
		case gofastcore.WarnLimitExceeded:
			m := tableCutRE.FindStringSubmatch(w.Message)
			if m == nil || said >= 0 {
				return 0, fmt.Errorf("limit.exceeded: %q", w.Message)
			}
			said, _ = strconv.ParseInt(m[1], 10, 64)
			unread, _ = strconv.ParseInt(m[2], 10, 64)
		}
	}
	if said < 0 {
		return 0, errors.New("no limit.exceeded for the table")
	}
	var tb *gofastcore.Table
	var cost int64
	for _, b := range blocks(doc) {
		cost += gofastcore.BlockCost + int64(len(b.Text)+len(b.Marker))
		for k, v := range b.Attrs {
			cost += int64(len(k) + len(v))
		}
		if b.Table != nil {
			if tb != nil {
				return 0, errors.New("two tables")
			}
			tb = b.Table
			for _, r := range b.Table.Rows {
				for _, c := range r {
					cost += gofastcore.CellCost + int64(len(c))
				}
			}
		}
	}
	if tb == nil {
		return 0, errors.New("no table")
	}
	if cost > limit {
		return 0, fmt.Errorf("the blocks cost %d bytes of text under a limit of %d", cost, limit)
	}
	n := len(tb.Rows)
	if int64(n) != said {
		return 0, fmt.Errorf("the table has %d rows, limit.exceeded says it is cut off after row %d", n, said)
	}
	kept := int64(n - in.own)
	if kept < 1 || kept >= rows {
		return 0, fmt.Errorf("%d rows of the file's %d kept", kept, rows)
	}
	if len(tb.RowLocs) != 0 && len(tb.RowLocs) != n {
		return 0, fmt.Errorf("%d rows, %d row locations", n, len(tb.RowLocs))
	}
	// Each row of the file whole and in its order: what the row is in
	// a reading with no limit, where row 1 is read to its end.
	first, err := in.firstRow()
	if err != nil {
		return 0, err
	}
	for i := in.own; i < n; i++ {
		num := fmt.Sprintf("%010d", i-in.own+1)
		if got, want := strings.Join(tb.Rows[i], "\x00"), strings.ReplaceAll(first, "0000000001", num); got != want {
			return 0, fmt.Errorf("row %d is %q, want %q", i+1, got, want)
		}
		if len(tb.RowLocs) == n {
			l := tb.RowLocs[i]
			// The row's element, or one inside it (XLIFF 2's segment
			// in its unit).
			if at := int64(len(in.head)) + (int64(i-in.own))*in.rowLen(); l.Length <= 0 || l.Offset < at || l.Offset+l.Length > at+in.rowLen() {
				return 0, fmt.Errorf("row %d is cited at %d+%d, outside the file's row at %d+%d", i+1, l.Offset, l.Length, at, in.rowLen())
			}
		}
	}
	// What is said unread is no more than follows the last row kept.
	if most := size - (int64(len(in.head)) + kept*in.rowLen()); unread > most {
		return 0, fmt.Errorf("%d bytes said unread, more than follow the last row kept (%d)", unread, most)
	}
	return n, nil
}

// TestTableCutAtTextLimit: when the text budget ends inside a table of a
// profile, the table is given with the rows read whole before that, and
// limit.exceeded says after which row it is cut off. The table was left
// out whole, and the part had part.no_text.
func TestTableCutAtTextLimit(t *testing.T) {
	for _, in := range tableInputs {
		t.Run(in.name, func(t *testing.T) {
			last := 0
			for _, limit := range []int64{2_000, 2_100, 10_000, 100_000, 1_000_000} {
				n, err := readCutTable(&in, 20_000, limit)
				if err != nil {
					t.Fatalf("limit %d: %v", limit, err)
				}
				// The same reading again gives the same rows.
				if again, err := readCutTable(&in, 20_000, limit); err != nil || again != n {
					t.Errorf("limit %d: %d rows, then %d (%v)", limit, n, again, err)
				}
				if n < last {
					t.Errorf("limit %d keeps %d rows, a lower limit kept %d", limit, n, last)
				}
				last = n
				t.Logf("limit %d: %d rows", limit, n)
			}
			// With room for all of it the table is whole and nothing
			// is said.
			doc, err := Extract(context.Background(), in.reader(50), in.size(50), nil)
			if err != nil {
				t.Fatal(err)
			}
			if hasLimit(doc, "") {
				t.Errorf("warnings %+v", doc.AllWarnings())
			}
			for _, b := range blocks(doc) {
				if b.Table != nil && len(b.Table.Rows) != 50+in.own {
					t.Errorf("%d rows of 50", len(b.Table.Rows))
				}
			}
		})
	}
}

// TestTableCutMemory: a table that stands for 2 GiB of rows, read under
// a text budget, keeps the rows the budget takes and holds memory in
// proportion to the budget (go-fast-core's limittest), not to the table.
func TestTableCutMemory(t *testing.T) {
	for _, in := range []rowsInput{tableInputs[0], tableInputs[1], tableInputs[3]} {
		rows := (2 << 30) / in.rowLen()
		limittest.Check(t, limittest.Case{Name: in.name + ": a table of 2 GiB", Stands: in.size(rows), Run: func(limit int64) error {
			n, err := readCutTable(&in, rows, limit)
			if err == nil && int64(n)*in.rowLen() < limit/8 {
				err = fmt.Errorf("%d rows kept under a limit of %d", n, limit)
			}
			return err
		}})
	}
}

// TestTableCutBuiltInSamples reads each sample of the built-in profiles
// under every text budget that cuts it short somewhere: the document is
// valid, takes no more than the budget, and each of its tables has rows
// of the table that stands there in the reading with no limit, whole and
// in order, from the first on.
func TestTableCutBuiltInSamples(t *testing.T) {
	files, err := filepath.Glob("testdata/profiles/*/*")
	if err != nil {
		t.Fatal(err)
	}
	trim := func(r []string) string {
		for len(r) > 0 && r[len(r)-1] == "" {
			r = r[:len(r)-1]
		}
		return strings.Join(r, "\x00")
	}
	cut, tables := 0, 0
	inputs := map[string][]byte{}
	for _, name := range files {
		if strings.HasSuffix(name, ".want") || strings.HasSuffix(name, ".json") {
			continue
		}
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		inputs[name] = src
	}
	// Tables the samples have few rows of: invoice lines, each with rows
	// of the table of names and values beside it; cells that span, hold
	// links, a footnote and a table of their own.
	var b strings.Builder
	b.WriteString(`<Invoice xmlns="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2" xmlns:cac="urn:oasis:names:specification:ubl:schema:xsd:CommonAggregateComponents-2" xmlns:cbc="urn:oasis:names:specification:ubl:schema:xsd:CommonBasicComponents-2"><cbc:ID>A-1</cbc:ID>`)
	for i := range 60 {
		fmt.Fprintf(&b, `<cac:InvoiceLine><cbc:ID>%d</cbc:ID><cbc:InvoicedQuantity unitCode="HUR">4</cbc:InvoicedQuantity><cbc:LineExtensionAmount currencyID="EUR">100.00</cbc:LineExtensionAmount><cac:Item><cbc:Name>Item %d</cbc:Name><cac:OriginCountry><cbc:IdentificationCode>FR</cbc:IdentificationCode></cac:OriginCountry><cac:AdditionalItemProperty><cbc:Name>Colour</cbc:Name><cbc:Value>blue %d</cbc:Value></cac:AdditionalItemProperty></cac:Item><cac:Price><cbc:PriceAmount currencyID="EUR">25.00</cbc:PriceAmount></cac:Price></cac:InvoiceLine>`, i, i, i)
	}
	b.WriteString(`</Invoice>`)
	inputs["an invoice of 60 lines"] = []byte(b.String())
	b.Reset()
	b.WriteString(`<article xmlns="http://docbook.org/ns/docbook" xmlns:xlink="http://www.w3.org/1999/xlink" version="5.0"><title>T</title><para>Before.</para><table><title>Days</title><tgroup cols="3"><colspec colname="a"/><colspec colname="b"/><colspec colname="c"/><thead><row><entry>day</entry><entry namest="b" nameend="c">weather</entry></row></thead><tbody>`)
	for i := range 40 {
		fmt.Fprintf(&b, `<row><entry morerows="1">day %d</entry><entry namest="b" nameend="c">cold, see <link xlink:href="https://example.com/%d">the report</link><footnote><para>Note %d.</para></footnote></entry></row><row><entry>and</entry><entry><informaltable><tgroup cols="2"><tbody><row><entry>in %d</entry><entry>x</entry></row><row><entry>in %d</entry><entry>y</entry></row></tbody></tgroup></informaltable></entry></row>`, i, i, i, i, i)
	}
	b.WriteString(`</tbody></tgroup></table><para>After.</para></article>`)
	inputs["a CALS table with spans, links, notes and tables in its cells"] = []byte(b.String())
	b.Reset()
	b.WriteString(`<article article-type="research-article" dtd-version="1.2" xmlns:xlink="http://www.w3.org/1999/xlink"><front><article-meta><title-group><article-title>T</article-title></title-group></article-meta></front><body><p>Before.</p><table-wrap id="t1"><label>Table 1</label><caption><p>Days.</p></caption><table><thead><tr><th>day</th><th colspan="2">weather</th></tr></thead><tbody>`)
	for i := range 40 {
		fmt.Fprintf(&b, `<tr><td rowspan="2">day %d</td><td colspan="2">cold, see <ext-link xlink:href="https://example.com/%d">the report</ext-link></td></tr><tr><td>and</td><td><list list-type="order"><list-item><label>a)</label><p>one %d</p></list-item><list-item><p>two</p></list-item></list></td></tr>`, i, i, i)
	}
	b.WriteString(`</tbody></table><table-wrap-foot><fn id="f1"><p>Foot.</p></fn></table-wrap-foot></table-wrap><p>After.</p></body></article>`)
	inputs["an HTML table with spans, links and lists in its cells"] = []byte(b.String())
	names := slices.Sorted(maps.Keys(inputs))
	for _, name := range names {
		src := inputs[name]
		full, err := ExtractBytes(t.Context(), src, &gofastcore.Options{Spans: true})
		if err != nil {
			continue
		}
		whole := map[int64][]*gofastcore.Table{}
		total := int64(0)
		for _, b := range blocks(full) {
			total += blockCost(&b)
			if b.Table != nil {
				whole[b.Loc.Offset] = append(whole[b.Loc.Offset], b.Table)
			}
		}
		if len(whole) == 0 {
			continue
		}
		for limit := int64(300); limit < total; limit += 1 + limit/40 {
			doc, err := ExtractBytes(t.Context(), src, &gofastcore.Options{Spans: true, Limits: gofastcore.Limits{MaxTextBytes: limit}})
			if err != nil {
				t.Fatalf("%s, limit %d: %v", name, limit, err)
			}
			if err := doc.Validate(); err != nil {
				t.Fatalf("%s, limit %d: %v", name, limit, err)
			}
			cost, said := int64(0), ""
			for _, w := range doc.AllWarnings() {
				if w.Code == gofastcore.WarnLimitExceeded && strings.Contains(w.Message, "cut off") {
					said = w.Message
				}
			}
			var short, rowCounts []string
			bs := blocks(doc)
			for i, b := range bs {
				cost += blockCost(&b)
				if b.Table == nil {
					continue
				}
				tables++
				rowCounts = append(rowCounts, strconv.Itoa(len(b.Table.Rows)))
				keyed := strings.Contains(b.Attrs[engine.AttrHeaderSource], "attribute")
				ok := false
				for _, w := range whole[b.Loc.Offset] {
					if len(b.Table.Rows) > len(w.Rows) {
						continue
					}
					ok = true
					for r := range b.Table.Rows {
						if r < b.Table.HeaderRows && keyed {
							continue // the keys met so far
						}
						if trim(b.Table.Rows[r]) != trim(w.Rows[r]) {
							ok = false
						}
					}
					if ok {
						if len(b.Table.Rows) < len(w.Rows) {
							cut++
							short = append(short, strconv.Itoa(len(b.Table.Rows)))
						}
						break
					}
				}
				if !ok {
					t.Errorf("%s, limit %d: block %d is a table whose rows are not the first rows of the table at %d:\n%q", name, limit, i, b.Loc.Offset, b.Table.Rows)
				}
			}
			if cost > limit {
				t.Errorf("%s: the blocks cost %d under a limit of %d", name, cost, limit)
			}
			// limit.exceeded names the tables reading stopped in, by
			// their rows, in the order of their blocks: each table cut
			// short is one of them. (A table whose rows were all read
			// before reading stopped further on in its element is one
			// too: what follows it was not read.)
			var saidRows []string
			if m := regexp.MustCompile(`reached; (?:the table is cut off after its row (\d+)|\d+ tables are cut off: after their rows ([\d, ]+), in the order of their blocks); reading stopped`).FindStringSubmatch(said); m != nil {
				saidRows = strings.Split(m[1]+m[2], ", ")
			}
			if !subsequence(short, saidRows) || !subsequence(saidRows, rowCounts) {
				t.Errorf("%s, limit %d: tables of %v rows, those cut short of %v, limit.exceeded says %q", name, limit, rowCounts, short, said)
			}
		}
	}
	if cut < 200 {
		t.Errorf("%d tables cut short in %d read", cut, tables)
	}
	t.Logf("%d tables read, %d of them cut short", tables, cut)
}

// subsequence reports whether a's elements are in b, in a's order.
func subsequence(a, b []string) bool {
	for _, x := range b {
		if len(a) > 0 && a[0] == x {
			a = a[1:]
		}
	}
	return len(a) == 0
}

// blockCost is what a block takes from the text budget (README, Limits).
func blockCost(b *gofastcore.Block) int64 {
	cost := gofastcore.BlockCost + int64(len(b.Text)+len(b.Marker)+len(b.Language))
	for k, v := range b.Attrs {
		cost += int64(len(k) + len(v))
	}
	if b.Table != nil {
		for _, r := range b.Table.Rows {
			for _, c := range r {
				cost += gofastcore.CellCost + int64(len(c))
			}
		}
		for _, d := range b.Table.Cells {
			cost += int64(len(d.Href))
		}
	}
	for _, sp := range b.Spans {
		cost += int64(len(sp.Href))
	}
	return cost
}
