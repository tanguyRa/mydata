# Filter language

The filter language selects items by tags, system tags, links, event date,
CSV columns and row counts, and the words in their text. It is
what `mydata find` takes (its arguments are joined with single spaces and
read as one filter), and what saved filters, `pin`, `archive` and the web UI
will take. The parser is package `backend/internal/query`; the index
(`backend/internal/index`) runs the parsed tree.

```
mydata find tag:x type:pdf -tag:paid 'date:>2024-03'
mydata find invoice tag:work -tag:paid
mydata find '"quarterly report"' 'date:2024'
mydata find '(tag:a or tag:b) -tag:c'
mydata find @invoices date:2024
```

## Grammar

```
filter   = and
and      = or { or }                      (* side by side: AND *)
or       = unary { "or" unary }
unary    = "-" unary | primary            (* negation *)
primary  = "(" and ")" | term
term     = "@" name                       (* saved filter *)
         | key ":" value                  (* key:value term *)
         | word                           (* full-text word *)
         | quoted                         (* full-text phrase *)
value    = quoted | bare
quoted   = '"' { any character but '"' } '"'
bare     = 1*{ any character but space, "(", ")", '"' }
key      = 1*{ any character but space, ":", "(", ")", '"' }
word     = bare without ":"
name     = 1*{ letter | digit | "-" | "_" | "." }
```

- Terms side by side are ANDed.
- `or` binds tighter than the implicit AND, as in Gmail:
  `tag:c tag:a or tag:b` means `tag:c (tag:a or tag:b)`. Use parentheses to
  group otherwise: `(tag:a tag:b) or tag:c`.
- `-` negates the term or group right after it (no space): `-tag:paid`,
  `-(tag:a or tag:b)`.
- `or` is a keyword only as a whole unquoted word; `tag:or` and `orange` are
  ordinary terms.
- A value may be double-quoted, to hold spaces or parentheses; the quotes are
  not part of it: `client:"acme(old)"`. A closing quote must be followed by a
  space, `)` or the end.
- `@` starts a saved filter reference only at the start of a term; inside a
  value it is an ordinary character (`from:alice@x.com`). A lone `@` is an
  error.
- A parenthesis or a quote inside an unquoted word is an error: quote the
  value instead (`tag:(oops` fails at position 4).

## Terms

| Term | Matches |
| --- | --- |
| `tag:<path>` | a user, derived or system tag equal to `<path>` or below it: `tag:work` matches `work` and `work/clientA`, not `workshop` |
| `<key>:<value>` | the exact `key:value` tag, user, derived or system: `client:acme`, `type:pdf`, `ext:md`, `source:cli` |
| `date:<range>` | the item's event date (below) |
| `links-to:<id>[/<type>]` | items with a link to item `<id>` |
| `linked-from:<id>[/<type>]` | items item `<id>` links to |
| `linked:<id>[/<type>]` | items linked to or from `<id>` (either direction) |
| `column:<name>` | CSVs with a column named `<name>` in their header (below) |
| `rows:[op]<n>` | CSVs by data row count: `rows:3`, `rows:>1000`, `rows:<=10` (below) |
| `@<name>` | the saved filter `<name>` (below) |
| `word` | items whose text holds the word (full text, below) |
| `"a phrase"` | items whose text holds the words of the phrase, adjacent and in order |

Tag values are normalised like tags (surrounding `/` and whitespace removed)
and matched case-sensitively. Link terms match the item ID exactly; the
optional `/<type>` keeps only links of that type (`references`,
`attachment-of`, ...): `linked:01J.../attachment-of`. Like any term they can
be negated and grouped: `-linked:<id>`, `(links-to:<a> or links-to:<b>)`.

The keys `tag`, `date`, `linked`, `links-to`, `linked-from`, `column` and
`rows` have their own meaning here, so no tag can use them as its key
(`mydata tag` rejects `date:x`).

Derived tags are the tags a Markdown note's content declares: its front
matter `tags:` (a list or a comma-separated string), `key:value` for its
other scalar front matter keys when that makes a valid tag (`author:
alice` gives `author:alice`), and its body `#hashtags` (`#work/clientA`;
not headings, code, or a `#` glued to a word such as a URL fragment). They
follow the current version's content, are matched like any tag, and are
listed apart (`derived_tags`); `untag` refuses them (`derived_tag`): edit
the note instead. A front matter `date:` is the note's event date, above
its mtime and below a `set-date` override (source `content`).

## CSV tables

When a `.csv` file is put (content type `text/csv`), its header and data
row count are recorded on the version (`columns` and `rows` in
`show --json`). The delimiter is detected (`,` `;` or tab); quoted fields
may hold delimiters and newlines; a row with more or fewer fields than
the header still counts. A CSV that does not parse (say an unterminated
quote, a bare `"` in an unquoted field, or a header over 64 KiB) is stored
all the same and its cells are still full-text searched; `show` reports
the problem (`parse_error`) and it has no columns or rows.

- `column:<name>` matches CSVs whose header has that column, ignoring case
  and surrounding spaces: `column:email` matches `Email`. Quote a name
  with spaces: `column:"first name"`. The whole name must match.
- `rows:<n>` matches CSVs with exactly `<n>` data rows (the header not
  counted); `rows:>n`, `rows:>=n`, `rows:<n`, `rows:<=n` compare. `<n>` is
  a whole number; anything else is an `invalid_term`.
- Items that are not parsed CSVs have no columns and no row count: they
  match no `column:` or `rows:` term, so `-rows:>2` takes them in.

## Full text

A bare word (no `:`) or a double-quoted phrase is searched in the items'
text, as extracted by the Extractors (`backend/internal/extract`): for now
`text/plain` and `text/csv` items (a CSV's cells, even when it does not
parse) up to 1 MiB (UTF-8, UTF-16 with a byte order mark, else
read as Windows-1252) and `text/markdown` ones (the body, plus the values
of other scalar front matter keys; not the front matter keys). Other items (binary, images, bigger text) have no
text: they are found by their tags and dates only.

- Words are split on anything but letters and digits, and matched
  ignoring case and diacritics: `invoice` matches `INVOICE`, `creme`
  matches `crème`. A word matches whole words only (`invoice` does not match
  `invoices`).
- Several words side by side must all be in the text, anywhere:
  `quarterly report`. A phrase needs them adjacent and in order:
  `"quarterly report"`. `find` joins its arguments with spaces, so in a
  shell, quote the double quotes: `mydata find '"quarterly report"'`.
- Words and phrases combine with every other term, `or`, `-` and
  parentheses: `invoice tag:work -tag:paid`, `invoice or receipt`.
- They are always literal: `NEAR`, `AND`, `*`, `^` or `+` are not search
  operators (`c++` is the word `c`).
- An empty phrase (`""`) is an `invalid_term`.

`find` shows, for each item found by a word or phrase, a short snippet of
its text around the match (`snippet` in `--json`; absent for a filter
without words).

The full-text index is part of the index, derived from the items and their
content. `find` brings it up to date incrementally (only items changed since
are rewritten, and only items whose content changed are re-read);
`mydata reindex` drops and rebuilds it from scratch.

## Saved filters

`mydata filter save <name> <filter>...` saves a filter under a name (its
arguments after the name are joined with single spaces, like `find`; saving
an existing name replaces it), `mydata filter list` lists them and
`mydata filter rm <name>` deletes one. Names are letters, digits, `-`, `_`
and `.` (`invalid_filter_name` otherwise).

`@<name>` in a filter stands for the saved filter, as one operand: it is
parenthesised, so its own `or` does not leak into the terms around it, and it
combines with other terms like any term: `@invoices date:2024`,
`-@invoices`, `@a or @b`. A saved filter may refer to other saved filters,
but not to itself, directly or through others (`filter_cycle`); it must name
saved filters that exist when it is saved. An `@<name>` naming no saved
filter fails with `not_found`.

Saved filters are stored as operations in the operation log (`filter.save`,
`filter.remove`; the latest per name wins), so they replicate like items.

`mydata tag-rename <old> <new>` rewrites the saved filters that name `<old>`
or a tag below it (`tag:work/clientA`, `client:acme`) to use `<new>`, so they
keep matching the same items, and reports their names. A rewritten filter is
saved in canonical form (single spaces, minimal parentheses, dates as a
period or as day bounds such as `date:>=2024-04-01`). Filters on a parent of
the renamed tag are left as they are. An exact `key:value` term renamed to a
tag without a key becomes a `tag:` term, which also matches the tags below
it.

## Dates

`date:` filters on the item's **event date** (the date the item is about:
user override, then source-specific dates, then import mtime, then ingestion
time). Periods are UTC calendar years, months or days: `YYYY`, `YYYY-MM`,
`YYYY-MM-DD`, years 0001 to 9999.

| Form | Matches event dates |
| --- | --- |
| `date:2024`, `date:2024-03`, `date:2024-03-15` | within that period |
| `date:>2024-03` | after the period (from 2024-04-01) |
| `date:>=2024-03` | from the start of the period |
| `date:<2020` | before the period (up to 2019-12-31 23:59:59) |
| `date:<=2024` | up to the end of the period |
| `date:2024-01..2024-06` | from the start of the first period to the end of the last (both bounds inclusive) |

Quote the term in a shell, `>` and `<` being redirections: `'date:>2024-03'`
(likewise `'rows:>1000'`).

## Errors

A filter that does not parse fails with `error.code` `bad_filter` and
`error.position`, the 0-based byte offset in the filter (arguments joined
with single spaces) where parsing failed. A term that parses but cannot be
run (an invalid tag such as `tag:/`, or an empty phrase `""`) fails with
`invalid_term`.
