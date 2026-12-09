# 06 — Saved filters, tag rename and merge

- **Type:** AFK
- **Blocked by:** 05
- **User stories:** 12, 14

## What to build

- `mydata filter save <name> <filter>`, `filter list`, `filter rm <name>`, and `find @<name>` to run one (a saved filter can be combined with more terms: `find @invoices date:2024`).
- `mydata tag-rename <old> <new>` renames a tag on every item, including its children (`work` → `job` turns `work/clientA` into `job/clientA`). If `<new>` already exists the tags merge.
- Renames are recorded as operations per item (add/remove), so they replicate correctly in M3.
- Saved filters that mention a renamed tag are updated, or reported; decide which and document it.
- System tags can't be renamed.

## Acceptance criteria

- [ ] Scenario: save `invoices` = `tag:invoice -tag:paid`; `find @invoices` matches `find tag:invoice -tag:paid`; `filter list --json` shows it.
- [ ] Scenario: `find @invoices date:2024` narrows it.
- [ ] Scenario: rename `work` → `job`; `find tag:job/clientA` returns what `tag:work/clientA` returned before; `find tag:work` returns nothing.
- [ ] Scenario: merge: items tagged `receipts` and `receipt`; rename `receipts` → `receipt`; `tags --json` shows only `receipt` with the combined count.
- [ ] Scenario: `tag-rename type:text foo` exits non-zero.
