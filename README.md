# pypath: Python's host path rules, as a Go package

Answers four questions the way the reference interpreter's `pathlib` / `os.path` modules answer them, so
a port of a Python application can keep its path answers from several packages without each one deciding
the rule on its own:

| file | the question | the reference answer it follows |
| --- | --- | --- |
| `normalize_windows.go` | how does `ntpath.normpath()` collapse a path? | On Windows that function is not the Python algorithm in `Lib/ntpath.py` but the accelerator `nt._path_normpath`, which runs `_Py_normpath_and_size` (`Python/fileutils.c`). This file ports that C routine. It keeps `C:.` and `C:a:b.txt` intact and prefixes nothing with `.\` - the Python fallback folds `C:.` to `C:`, so an implementation written from the source text rather than the measured answer is wrong on that row. |
| `normalize_posix.go` | how does `posixpath.normpath()` collapse a path? | The Python algorithm, verbatim including the exactly-two-leading-separators rule (one or two survive, three or more fold to one). Backslashes are ordinary characters here. |
| `case_windows.go` | do two names mean the same file on Windows? | `ntpath.normcase` asks the operating system: `LCMapStringEx(LOCALE_NAME_INVARIANT, LCMAP_LOWERCASE, s.replace("/", "\\"))`. That differs from Unicode lowercasing at 270 code points in the range walked - `U+0130` stays dotted, title-case digraphs such as `U+01C5` do not fall, a sigma at the end of a name stays `σ` - so this asks the system rather than lowering text. |
| `case_other.go` | and elsewhere? | `posixpath.normcase` is the identity. It is not comparable with the Windows answers; a path comparison must use whatever this function returns on the host running it. |
| `resolve.go` | where does a path really point? (`Resolve`, `RealPath`) | `pathlib.Path.resolve(strict=False)` refuses a symlink loop; `os.path.realpath(strict=False)` leaves it standing. They also differ by platform - see "the two hosts disagree" below. |

Nothing here is Go's own behaviour wearing a Python name: `filepath.Clean` and `strings.ToLower` were
each asked the same questions first, and where they differ the measured answer wins - which is how the
`C:.` deviation in the previous implementation of these rules got found. The application this exists for
is [github_backup-go](https://github.com/hglasswater-boop/github_backup-go); its `internal/audit`, `internal/uistate`,
`internal/statecache`, `internal/restore`, `internal/rebuild`, `internal/tasks`, `internal/storage`,
`internal/scoped`, `internal/preview` and `internal/manifest` ask these rules. Comments in these files
name those callers as `internal/<name>`.

## The reference, and why one interpreter is authority

The application runs on CPython 3.11.9 (`unicodedata.unidata_version` 14.0.0) on Windows, and that
interpreter is what the records here were measured on. WSL's system Python 3.12.3 (UCD 15.0.0) answers
some of the same questions differently and is kept only where it is the right authority:

| record | interpreter | what it is authority for |
| --- | --- | --- |
| `evidence/gb_probe_pypath_strings_app_py311.txt` | 3.11.9 on Windows | both the `nt_normpath`/`nt_normcase` columns (asked from `ntpath` directly) and their `posix_*` counterparts (asked from `posixpath` - a pure string function on either host). |
| `evidence/gb_probe_pypath_normcase_app_py311.txt` | 3.11.9 on Windows | the walk over the BMP plus supplementary blocks whose case mappings moved after Unicode 14: 65,628 asks, and its summary records `nt_matches_api=270 / nt_differs_from_api=0 / errors=0`. The rows are the 270 code points where the interpreter's own `str.lower()` disagreed with the answer `normcase` gave. |
| `evidence/gb_probe_pypath_resolve_app_py311.txt` | 3.11.9 on Windows | resolve/realpath answers for the fixture tree on nt. |
| `evidence/gb_probe_pypath_resolve_sys_py312.txt` | 3.12.3 in WSL | resolve/realpath answers for the same tree on posix - the Go tree is built and tested on Linux too, so both hosts' answers are kept. |
| `evidence/gb_fixture_pypath_resolve_layout.json` | shared | the tree (directories, files, nine links including a self-loop and a `..` link) and the 17 questions. The probe and `resolve_test.go` both build from this one file. |

### Which column a test reads is chosen by the host running it

`normalize_test.go` and `normcase_test.go` pick `nt_*` when `runtime.GOOS == "windows"` and `posix_*`
otherwise, and always refuse to read a record whose identity line names another interpreter
(`identityNames`). Two rules the tests follow so they stay honest across machines:

- **The two hosts disagree on purpose.** `ntpath.realpath` starts with `normpath`, so on Windows
  `filelink/../deeper/nested.txt` folds textually before any link is read and the reference answers
  `<ROOT>\deeper\nested.txt`; `posixpath.realpath` walks raw components and the same fixture on Linux
  answers `<ROOT>/real/deeper/nested.txt`. That difference lives in `resolve.go`, not in a test's
  tolerance - each half is checked against its own record.
- **Answers are compared relative to their measured root.** A temporary directory spells itself
  differently on every machine, so resolve answers replay as positions relative to the root the probe
  recorded (`kind=root`), using `os.path.relpath`-style component arithmetic on both sides. On nt the
  platform itself folds case for path comparisons, so the comparison follows it (`NormCase`) while
  structure, separators and every component still have to match exactly.
- **A Go string cannot hold an unpaired surrogate.** Where a probe was handed half of a supplementary
  pair, its hex answer decodes here to the replacement character; rows like those are compared by hex,
  not by decoded text.

## Re-measuring rather than trusting

Each record was produced by the script beside it; re-running one on the right interpreter is how a rule
gets checked when something moves:

```sh
# strings + normcase walk (run where the app interpreter runs)
python gb-probe-pypath-strings.py   > gb_probe_pypath_strings_app_py311.txt
python gb-probe-pypath-normcase.py  > gb_probe_pypath_normcase_app_py311.txt
# resolve tree, on either host
python gb-probe-pypath-resolve.py   > gb_probe_pypath_resolve_<host>.txt
```

The `*.txt` records spell every answer as UTF-8 in hex and mark the temporary root `<ROOT>`, so nothing
between the two machines can reshape them; the `-run.sh` files beside them are the shells that ran these
probes on the reference host. Two counting traps broke earlier revisions of the normcase probe and belong
to anyone calling `LCMapStringEx` directly: `cchSrc` counts UTF-16 code units, not characters (a
supplementary input needs 2, or `-1` to read to the null), and the returned length is in code units while
`len()` of the decoded string counts characters - slicing to `written-1` silently truncates a valid
answer.

## Mutation checks done when this package was written

Every assertion above was checked by breaking the implementation it guards, at this repository's first
commit (the same way the consumer repo checks its own rules):

| change | what noticed |
| --- | --- |
| `NormCase` made to lower text instead of asking the system | the walk replays wrong on all 270 rows, and the strings-record replay fails too |
| the drive segment treated as if it ended in a separator (`lastC = ':'` -> `SEP`) | `C:.` folds to `C:` where the reference keeps it, plus three more measured rows |
| the nt pre-normalize removed from `resolve` | `filelink/../deeper/nested.txt` follows the link first and answers under `real/`, where the nt record says `deeper/` |

The port itself was caught the same way before it landed: an implementation built on `filepath.Clean`
passed everything except two measured rows - `C:.` and `//../x` - which is what sent the port to the C
source of `_Py_normpath_and_size`.

## Duties of whoever maintains this

- **Version pairing.** An answer here is only as good as the interpreter it was measured against. If a
  row is re-measured, name both versions in the file produced (the probes write their identity line), and
  do not splice columns across interpreters: 3.12.3 has no Windows API for `nt_normcase` and falls back to
  Unicode lowering, so its nt column describes a different answer than the reference gives.
- **This names the Go toolchain it was verified with** (`go.mod` says `go 1.27.4`) so that "green here"
  and "green there" mean the same build; nothing about a Go upgrade changes these answers on its own,
  because they are read from records, but the syscall half (`case_windows.go`) is the kind of code a
  runtime does change under.
- **The consumer's gates still decide a merge.** This package can be checked alone, but its answers reach
  ten packages of github_backup-go; when this moves, that repository's full suite runs too.

## CI

`.github/workflows/ci.yml` runs gofmt, vet and tests on ubuntu and windows; `-race` runs where a C
toolchain exists. On a Windows host without symlink privilege the fixture cannot be rebuilt - the test
reports `links_made` against the record and skips with an explanation rather than passing vacuously.
