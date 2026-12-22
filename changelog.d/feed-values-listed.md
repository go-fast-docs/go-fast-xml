- **Feeds: dates, links and identifiers are in the text too.** The date,
  link and guid of an RSS item or Atom entry were in the attributes of its
  heading, and what the feed says of itself (link, language, dates,
  author, rights) in the metadata, so that Markdown and plain text gave
  neither. Each is now also a row of a table of names and values, under
  the file's own names (`pubDate`, `link`, `owner/email`) and cited at its
  element: one table for the feed before its first item, one at the end of
  each item. The attributes and the metadata are as they were. An item
  with only a link or a guid gives them as such a table, where it gave
  paragraphs.
  - Profiles: the key `listed` (PROFILE_FORMAT.md).
  - `TestFeedOracles` checks every row against the file; the feed tests
    have the new tables.
