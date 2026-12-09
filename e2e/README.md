# E2E acceptance scenarios

Language-agnostic acceptance tests (ADR-0001). Scenarios are YAML data files
under `scenarios/`; the harness in `harness/` runs them against a `mydata`
binary through its public interface only: arguments, stdin, environment,
stdout, stderr, exit code and files.

## Running

```sh
make e2e                                  # whole suite
cd e2e && go test -run 'TestScenarios/m1/01-init-status/init-twice' .   # one scenario
make test                                 # Go dev tests, incl. the harness self-tests
```

### Pointing the harness at another binary

Set `MYDATA_BIN` to the executable under test (a path, or a name on `PATH`;
with `make e2e` a relative path is taken from the repository root):

```sh
MYDATA_BIN=/path/to/other-mydata make e2e
```

Unset, the harness builds `backend/cmd/mydata` into a temporary directory.
Any implementation that honours the CLI contract below can be checked.

## What the binary sees

- Each scenario declares its **devices**. Each device gets its own empty data
  directory, passed as `MYDATA_HOME`, and its own `HOME`.
- Commands run in the scenario's **working directory**, which starts empty
  or as a copy of the scenario's fixtures.
- Inherited `MYDATA_*`, `HOME`, `EDITOR` and `VISUAL` variables are removed; only what
  the scenario sets is visible (`MYDATA_FAKE_NOW`, `EDITOR`, `VISUAL`, ...).

## Scenario format

```yaml
name: init twice fails with already_initialised   # required
description: free text                            # optional
pending: needs M1-08 hashtags   # optional; the suite skips the scenario with this reason
devices: [a, b]           # required; each gets its own data dir
fixtures: fixtures/mail   # optional; dir relative to this file, copied into the working dir
env:                      # optional; environment for every step (a step's env overrides it)
  MYDATA_FAKE_NOW: "2026-01-01T00:00:00Z"
generate:                 # optional; deterministic files written into the working dir (see below)
  - {path: big.bin, size: 20MiB, seed: 1}
steps:
  - name: second init fails   # optional label for reports
    device: a                 # required when there are several devices
    args: [--json, init]      # CLI arguments, without the program name
    stdin: "text"             # optional
    env:                      # optional extra environment
      MYDATA_FAKE_NOW: "2026-01-01T00:00:00Z"
      EDITOR: "sh -c 'echo hi > \"$1\"' --"
    timeout: 10s              # optional, default 30s
    expect:
      exit: nonzero           # integer or "nonzero"; default 0
      stdout: "exact text"    # exact match
      stdout_contains: [a, b]
      stdout_regex: ['^id: \w+']
      stdout_file: fixtures-copy.bin   # stdout must equal this file's bytes exactly
      stderr: "..."           # stderr, stderr_contains, stderr_regex likewise
      json:                   # stdout must be exactly one JSON document
        error.code: already_initialised   # dotted path; numeric segments index arrays
        items.0.tags: [a, b]              # any JSON value
      json_present: [error.message]       # path exists, any value
      json_regex:                         # value matches (non-strings in compact JSON)
        id: '^[0-9A-Z]{26}$'
      json_len:                           # array length (or object key count); "." is the root
        .: 2
      json_contains:                      # the array holds a match for each value, in any order
        .: [{id: "${a}"}, {id: "${b}"}]   #   an object matches an element with at least its keys
        0.tags: [work]
      json_excludes:                      # no element of the array matches any of these
        .: [{id: "${c}"}]
      json_num:                           # integer comparison: "<op> <expr>"
        stored_bytes: "<= ${before} + 3MiB"
      files:                  # relative to the working dir, or absolute via ${home.a}
        - path: out/report.md
          exists: true        # default true
          content: "exact"
          contains: [part]
        - path: out/copy.bin
          same_as: photo.bin  # byte-for-byte equal to another file (same path rules)
    capture:                  # save JSON values for later steps
      item_id: id
  - device: a
    args: [show, "${item_id}"]
  - device: a
    remove: ["${home.a}/index"]   # file step: delete files/dirs, run no command
```

### File steps

A step with `remove` runs no command: it deletes each listed file or
directory (recursively), with the same path rules as `files`. A path that
does not exist fails the step, so a typo cannot pass silently. A remove step
takes no `args`, `stdin`, `env`, `expect` or `capture`.

### Arrays

Results whose order is not part of the contract (search results, tag sets)
are checked with `json_len`, `json_contains` and `json_excludes`. A wanted
object in `json_contains`/`json_excludes` matches an element that holds at
least its keys with equal values (each value compared exactly, so a nested
array must match in full and in order); any other wanted value must equal an
element. Unordered equality of a set is `json_len` plus `json_contains`.
The root document is the path `.`.

### Generated files

Large inputs are generated rather than committed. Each `generate` entry is
written, in order, after the fixtures are copied:

```yaml
generate:
  - path: a.bin          # relative to the working dir
    size: 5MiB           # bytes; integer with optional KiB, MiB or GiB suffix
    pattern: random      # random (default) or text
    seed: 1              # for random
  - path: b.bin
    copy_of: a.bin       # an earlier generated file (no size/pattern then)
    patch: {offset: 2MiB, size: 1KiB, seed: 2}   # overwrite a range with random bytes
  - path: old.pdf
    content: "%PDF-1.4\n"   # exact text (no size/pattern/copy_of then)
    mtime: "2019-05-01T12:00:00Z"   # any entry: set the file's mtime (RFC 3339)
```

- `random`: SplitMix64 started at `seed`; each 64-bit output is written as
  8 little-endian bytes, the last one truncated to the size.
- `text`: the lines `00000000 the quick brown fox jumps over the lazy dog\n`,
  `00000001 ...` (line number as 8 decimal digits), truncated to the size;
  highly compressible but without long exact repeats.

### Numeric comparisons

`json_num` maps a JSON path to `<op> <expr>`, `<op>` one of `== != < <= > >=`.
`<expr>` is integers (optionally with a KiB/MiB/GiB suffix) and `${vars}`
combined with `+`, `-` and `*` (usual precedence, no parentheses), for
example `"== 2 * ${logical}"` or `"<= ${stored} + 3MiB"`. The JSON value must
be an integer.

### Variables

`${name}` is replaced in `args`, `stdin`, scenario and step `env` values and every expected
string (including JSON values and file paths). Unknown names fail the step.

| Variable      | Value                                   |
|---------------|-----------------------------------------|
| `${workdir}`  | the scenario's working directory        |
| `${home.<d>}` | device `<d>`'s data directory           |
| `${<name>}`   | a value captured by an earlier step (not `workdir` or `home.*`) |

Steps run in order; a scenario stops at its first failing step and reports
every failed assertion of that step with the command's exit code, stdout and
stderr.

### Layout

- `scenarios/<milestone>/<ticket>/<case>.yaml`; every `*.yaml`/`*.yml` file is
  a scenario, except under directories named `fixtures`.
- Fixture files live next to scenarios, in a `fixtures/` directory.

### Room to grow

Every step names its `device`, so device processes (daemons), cutting and
restoring links between devices (M3) and a fake Gmail server (M2) can be
added as new step kinds without changing existing scenarios.
