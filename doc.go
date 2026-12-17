// Package pypath holds the host path rules of the reference application's interpreter, which are not the
// rules Go's path/filepath has. Nothing here is Go's own behaviour wearing a Python name: each function
// follows one measured rule, and the measurements are in evidence/ so this package can be checked by
// itself rather than only through an application that calls it.
//
// The four answers:
//
//   - Normalize collapses a path the way ntpath.normpath does on Windows and posixpath.normpath does
//     elsewhere. That is more than filepath.Clean: on nt a newly exposed colon is not prefixed with
//     ".\", a trailing dot after a volume name is dropped, and an alternate data stream (C:a:b.txt) stays
//     one name; on posix exactly two leading separators are kept as a UNC-like root and three or more
//     collapse to one. Both columns were asked in one interpreter run (evidence/gb_probe_pypath_strings_*.txt),
//     because these two functions are pure string operations and neither one depends on the host that runs.
//   - NormCase decides whether two paths name the same thing on Windows. CPython asks the operating
//     system - LCMapStringEx with LOCALE_NAME_INVARIANT and LCMAP_LOWERCASE - and that answer differs from
//     Unicode lowercasing at 270 code points in the range that was walked: U+0130 stays dotted, title-case
//     digraphs such as U+01C5 do not fall, a sigma at the end of a name stays σ rather than ς, and several
//     supplementary blocks are left alone. The whole walk is recorded in evidence/gb_probe_pypath_normcase_app_py311.txt
//     along with the fact that the interpreter's own ntpath.normcase matched the API on every one of them
//     (nt_matches_api=270, nt_differs_from_api=0). On other hosts posixpath.normcase is the identity, so
//     this package is the identity there too, and those rows are not comparable across the two files.
//   - Resolve follows pathlib.Path.resolve(strict=False) and RealPath follows os.path.realpath(strict=False),
//     which differ from each other in one measured way: a symlink loop. Three rows of the measured tree show
//     it (hop1, selfloop, selfloop/anything.txt) - pathlib raises RuntimeError there while realpath leaves
//     the path standing - so this package returns an error for the first and the unresolved path for the
//     second. They also differ by host, because ntpath.realpath begins with normpath while posixpath.realpath
//     walks the raw components: on nt filelink/../deeper/nested.txt is folded textually before any link is
//     read and answers <ROOT>\deeper\nested.txt, where the POSIX record of the same fixture answers
//     <ROOT>/real/deeper/nested.txt after following the link. resolve.go keeps that difference rather than
//     picking one answer, and both columns are replayed against their own host's record.
//
// The tree behind the resolve answers is not prose: evidence/gb_fixture_pypath_resolve_layout.json holds
// the entries and the questions, the probe builds it and records answers with its temporary root spelled
// as <ROOT>, and the test builds the same entries in its own root and replays them. Both a Windows run
// and a Linux run are kept, because this Go tree is built and tested on both while the application lives
// on nt.
//
// The application this exists for is github_backup-go; its callers are internal/audit, internal/uistate,
// internal/statecache, internal/restore, internal/rebuild, internal/tasks, internal/storage,
// internal/scoped, internal/preview and internal/manifest. A change here reaches all of them, so that
// repository's gates run when this one moves.
//
// Two duties belong to whoever maintains this package:
//
//   - An answer is only as good as the interpreter it was measured on. The reference is CPython 3.11.9
//     with unicodedata.unidata_version 14.0.0 on Windows; WSL's system Python 3.12.3 (UCD 15.0.0) already
//     folds "C:." to "C:" where the reference keeps it, and it answers normcase questions through Unicode
//     lowering because it has no Windows API to ask. Re-measure before moving a rule, and name both
//     versions in the file you produce - evidence/gb-probe-pypath-*.py and their -run.sh beside them are
//     what produced these records.
//   - Calling LCMapStringEx yourself has two counting traps, both of which broke an earlier version of
//     the probe: cchSrc counts UTF-16 code units, not characters, so a supplementary input needs 2 (or -1,
//     read to the null), and the returned length is in code units while len() of the decoded string counts
//     characters. case_windows.go passes the units its own encoding produced, which is why it agrees.

package pypath
