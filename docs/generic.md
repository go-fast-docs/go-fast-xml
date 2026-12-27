# XML without a profile

## How XML maps without a profile

One part of kind `body`, number 1.

- **Text elements.** An element that directly contains character data other than white space is a text element. It gives one `paragraph` block, `Origin: inferred`, whose text is its own character data with that of all its descendants, in document order. CDATA sections and entity replacements are character data.
- **Containers.** An element that holds only elements (and white space) is a container and gives no block of its own.
- **Inline elements.** A text element inside another text element is part of the outer block: `<p>Hello <b>world</b></p>` is one paragraph, `Hello world`. This holds also when the outer element's own text comes after its children (`<p><b>Bold</b> tail</p>`): the children's blocks are taken into it. The blocks wait for such a decision within the text budget, which they would take from once written: an element is one block however much its children hold. When what waits would pass what the budget has left, reading stops there, the open elements still undecided are taken for containers and what waits is written out as far as the budget goes, with `limit.exceeded`.
- **White space.** The text of a block is built by go-fast-core's `blocktext`, with the rules every library on it shares. Runs of white space (space, tab, line feed, carriage return, and the line ends form feed, line tabulation, line and paragraph separators U+2028 and U+2029) collapse to one space, and the text is trimmed. Under `xml:space="preserve"` the white space is kept as written, every line end as `\n` and tabs included, and only the ends are trimmed; `xml:space="default"` turns it off again for a subtree. A line break drops the spaces before it. Other space characters (a no-break space) are content and kept, though not at the ends of a block or of a span.
- **U+0085 is the ellipsis, in XML 1.0 and in XML 1.1.** It is text, not white space and not a line end, written as the character itself or as a reference (`&#x85;`), by the rule for the code points from U+0080 to U+009F ([Encodings](encodings.md#encodings)). This departs from XML 1.1, which reads a U+0085 written as the character itself as a line end (section 2.11); XML 1.0 makes it an ordinary character. The rule and its reason are go-fast-core's, the same in every library: its documentation, "U+0085 is the ellipsis, not a line end or white space".
- **Spans** (`Options.Spans`) cover the text written while their element was open, with no white space at their ends, a no-break space included: `a<b> x</b>` gives a bold span over `x`. Spans that say the same (style, link), touching or only white space apart, are one span.
- **`Loc.Element`** (JSON `loc.element`) on each block made from an element is the path of element names from the root as written in the file, prefixes included, joined with `/` (`Publication/Texte/Paragraphe`), so a consumer can tell `<name>` from `<address>`.
- **Nothing is guessed from names.** No headings, lists, tables or titles are inferred from element names; a profile says what names mean.
- **Text outside the root element** (which a well-formed file does not have) is a paragraph of its own with no `element` path.
- **Locations.** Every block has `Loc.Offset` and `Loc.Length`: for a paragraph the element's span from its start tag to its end tag, for an attribute note its element's start tag, for a comment the comment. Offsets are bytes of the file, in every encoding (a byte order mark included): for a file not in UTF-8 the decoder keeps a checkpoint per 32 KiB and the offsets are mapped back after reading, re-reading only the stretches they fall in. A block read from an entity's replacement has the location of the reference. No paragraph or comment is split by size: each is one block with its element's or comment's span. `Loc.Anchor` is the block's element's `xml:id`, else its `id`, else that of an element inside it.
- **Ligatures** U+FB00 to U+FB06 are written as their letters; other characters are kept as the file has them, invisible ones included.

### Attributes

Each attribute with a value that is not empty (after white space is collapsed) is a `note` block of type `attribute` (core's `NoteAttribute`), `Origin: inferred`, with the attribute's name as written under `Attrs["attribute"]` and its element's path in `Loc.Element`. It stands where the element starts: an element's attribute notes come before the element's own paragraph. Notes of an inline element's attributes come right after the paragraph they are inside. With `AttributesNone` there are none.

These attributes are not notes:

| Attribute | Goes to |
|---|---|
| `xmlns`, `xmlns:*` | nowhere: they declare namespaces, which are resolved |
| `xml:space` | how white space is read |
| `xml:lang` on the root element | `Metadata.Language` (elsewhere, or when longer than 64 bytes, it is a note) |
| `xsi:schemaLocation`, `xsi:noNamespaceSchemaLocation` on the root | `Metadata.Extra` (elsewhere they are notes); never loaded |

### Comments

A comment is a `note` block marked `Attrs["stored"] = "markup_comment"`, as go-fast-html writes HTML comments, at its place. A comment inside a text element follows that element's paragraph, and one in a table cell follows the table. Line breaks in a comment are kept; its ends are trimmed. The renderers leave comments out unless `RenderOptions.Stored` (or `StoredKinds` with `markup_comment`) asks for them.

### Metadata

| Field | From |
|---|---|
| `Language` | `xml:lang` on the root element, up to 64 bytes |
| `Extra["root"]`, `Extra["root_namespace"]` | the root element's name as written and its namespace URI |
| `Extra["schema_location"]`, `Extra["no_namespace_schema_location"]` | `xsi:schemaLocation` (white space collapsed), `xsi:noNamespaceSchemaLocation` on the root |
| `Extra["doctype"]`, `Extra["doctype_public"]`, `Extra["doctype_system"]` | the document type declaration's name and external identifiers |
| `Extra["encoding"]` | the encoding the file was read in |
