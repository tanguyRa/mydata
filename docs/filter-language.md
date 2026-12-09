# Filter language

The filter language selects items by tags, system tags, links and event date. It is
what `mydata find` takes (its arguments are joined with single spaces and
read as one filter), and what saved filters, `pin`, `archive` and the web UI
will take. The parser is package `backend/internal/query`; the index
(`backend/internal/index`) runs the parsed tree.

```
mydata find tag:x type:pdf -tag:paid 'date:>2024-03'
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
| `tag:<path>` | a user or system tag equal to `<path>` or below it: `tag:work` matches `work` and `work/clientA`, not `workshop` |
| `<key>:<value>` | the exact `key:value` tag, user or system: `client:acme`, `type:pdf`, `ext:md`, `source:cli` |
| `date:<range>` | the item's event date (below) |
| `links-to:<id>[/<type>]` | items with a link to item `<id>` |
| `linked-from:<id>[/<type>]` | items item `<id>` links to |
| `linked:<id>[/<type>]` | items linked to or from `<id>` (either direction) |
| `@<name>` | the saved filter `<name>` (below) |
| `word`, `"a phrase"` | full-text terms: parsed, but not run yet (an `invalid_term` error until full-text search lands) |

Tag values are normalised like tags (surrounding `/` and whitespace removed)
and matched case-sensitively. Link terms match the item ID exactly; the
optional `/<type>` keeps only links of that type (`references`,
`attachment-of`, ...): `linked:01J.../attachment-of`. Like any term they can
be negated and grouped: `-linked:<id>`, `(links-to:<a> or links-to:<b>)`.

The keys `tag`, `date`, `linked`, `links-to` and `linked-from` have their own
meaning here, so no tag can use them as its key (`mydata tag` rejects
`date:x`).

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

Quote the term in a shell, `>` and `<` being redirections: `'date:>2024-03'`.

## Errors

A filter that does not parse fails with `error.code` `bad_filter` and
`error.position`, the 0-based byte offset in the filter (arguments joined
with single spaces) where parsing failed. A term that parses but cannot be
run (an invalid tag such as `tag:/`, or a full-text term for now) fails with
`invalid_term`.
