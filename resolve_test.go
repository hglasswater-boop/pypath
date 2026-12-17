// The resolve answers are replayed against a tree this test builds itself from the same fixture the probe
// used (evidence/gb_fixture_pypath_resolve_layout.json), so what is being checked is behaviour rather than
// someone's description of it. A machine cannot be expected to spell its temporary directory the same way
// twice, and the two records live on different ones: the probe records the root it resolved (kind=root)
// and answers are compared as positions relative to that root, using the record's own root for it and this
// host's for ours. Structure - which components survive, where links were followed, when dot-dot applies,
// whether a loop is refused - is what has to agree.
package pypath

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type layout struct {
	Entries []layoutEntry `json:"entries"`
	Queries []struct {
		Path string `json:"path"`
		Note string `json:"note"`
	} `json:"queries"`
}

type layoutEntry struct {
	Mkdir string `json:"mkdir"`
	File  string `json:"file"`
	Text  string `json:"text"`
	Link  string `json:"symlink"`
	To    string `json:"to"`
}

const (
	resolveRecordOnWindows = "gb_probe_pypath_resolve_app_py311.txt" // CPython 3.11.9, os.name=nt
	resolveRecordOnPosix   = "gb_probe_pypath_resolve_sys_py312.txt" // CPython 3.12.3, os.name=posix
)

func TestResolveAndRealPathReplayTheMeasuredTree(t *testing.T) {
	record, wantVersion := resolveRecordOnWindows, "3.11.9"
	if runtime.GOOS == "linux" || runtime.GOOS == "darwin" {
		record, wantVersion = resolveRecordOnPosix, "3.12.3"
	} else if runtime.GOOS != "windows" {
		t.Skipf("no measured tree for %s; run the probe there to get one", runtime.GOOS)
	}

	rows := openMeasured(t, record)
	identityNames(t, rows, wantVersion, "")
	measuredRoot := recordedRoot(t, rows)

	layoutData := readLayout(t)
	root, linksMade := buildTree(t, layoutData)
	for _, row := range rows {
		if field(row, "kind") == "built" {
			if theirs := measuredNumber(t, row, "links_made"); theirs != linksMade {
				t.Fatalf("this host made %d of the fixture's links while the measurement made %d: the "+
					"answers below belong to a different tree than the one being built here (on Windows, "+
					"os.symlink needs developer mode or the SeCreateSymbolicLink privilege)",
					linksMade, theirs)
			}
			break
		}
	}
	if linksMade == 0 {
		t.Skip("this host refused every symlink, so the measured tree cannot be rebuilt here")
	}

	// Resolve both functions' own spelling of the root first: t.TempDir may be spelled through a link or a
	// short name, and the answer compared below should not carry that difference either.
	base, err := RealPath(root)
	if err != nil {
		t.Fatalf("RealPath(%s): %v", root, err)
	}

	var asked int
	for _, row := range rows {
		if field(row, "kind") != "answer" {
			continue
		}
		query := field(row, "query")
		if query == "" {
			continue
		}
		target := rawJoin(base, query)

		checkAnswer(t, base, measuredRoot, "Resolve", query, target, field(row, "resolve"), true)
		checkAnswer(t, base, measuredRoot, "RealPath", query, target, field(row, "realpath"), false)
		asked++

		// The record answers the same path twice, once from inside the root and once from outside it.
		// Nothing in these functions may depend on the working directory, so ask it both ways here too,
		// comparing the two answers to each other rather than to the file (which only shows they agreed).
		fromRoot, firstErr := Resolve(target)
		other := filepath.Dir(base)
		t.Chdir(other)
		again, secondErr := Resolve(target)
		t.Chdir(base)
		if (firstErr == nil) != (secondErr == nil) || fromRoot != again {
			t.Errorf("Resolve(%s) answered differently when the working directory changed: %q (%v) vs %q (%v)",
				query, fromRoot, firstErr, again, secondErr)
		}

		// A recorded answer is the reference's own; if it spelled the answer differently from elsewhere,
		// that belongs to the record rather than this host, but it should still be self-consistent.
		for _, key := range []string{"resolve_from_elsewhere", "realpath_from_elsewhere"} {
			otherAnswer := field(row, key)
			if otherAnswer == "" {
				continue
			}
			primary := field(row, "resolve")
			if key == "realpath_from_elsewhere" {
				primary = field(row, "realpath")
			}
			if sameSpellings(otherAnswer, primary) {
				continue
			}
			t.Errorf("%s: the record answers %q from elsewhere and %q from inside; the probe was supposed "+
				"to show these functions do not depend on the working directory", query, otherAnswer, primary)
		}
	}

	if asked < len(layoutData.Queries) {
		t.Fatalf("the fixture asks %d paths and only %d were replayed", len(layoutData.Queries), asked)
	}
	t.Logf("replayed %d measured paths against a tree built here", asked)
}

// recordedRoot returns the absolute spelling the probe gave its temporary root. Every answer with a
// <ROOT> marker stands for this path, and answers without it are absolute on the same machine, so all of
// them can be turned into positions relative to it.
func recordedRoot(t *testing.T, rows []map[string]any) string {
	t.Helper()

	for _, row := range rows {
		if field(row, "kind") == "root" {
			if spelling := field(row, "spelling"); spelling != "" {
				return strings.TrimRight(spelling, string(os.PathSeparator))
			}
		}
	}
	t.Fatal("the record carries no kind=root line naming its temporary directory; regenerate it with " +
		"evidence/gb-probe-pypath-resolve.py (it has emitted one since the first version)")
	return ""
}

// checkAnswer replays one recorded answer. Refusals are compared by shape: the reference raised for a
// symlink loop, which this package signals by returning an error rather than carrying the interpreter's
// text across.
func checkAnswer(t *testing.T, base, measuredRoot, function, query, target, recorded string, mayRefuse bool) {
	t.Helper()

	if recorded == "" {
		return
	}
	if strings.HasPrefix(recorded, "error:") {
		var got string
		var err error
		switch function {
		case "Resolve":
			got, err = Resolve(target)
		case "RealPath":
			got, err = RealPath(target)
		}
		if err == nil {
			t.Errorf("%s(%s): the reference refused (%s) and this answered %q", function, query, recorded, got)
		} else if !mayRefuse {
			t.Errorf("%s(%s): refused with %v where the reference answered without refusing", function, query, err)
		}
		return
	}

	var got string
	var err error
	switch function {
	case "Resolve":
		got, err = Resolve(target)
	case "RealPath":
		got, err = RealPath(target)
	}
	if err != nil {
		t.Errorf("%s(%s): %v, the reference answered %s", function, query, err, recorded)
		return
	}

	wantWhere := relativeTo(measuredRoot, expandRecorded(measuredRoot, recorded))
	gotWhere, relErr := filepath.Rel(base, got)
	if relErr != nil {
		t.Errorf("%s(%s): answered %q which cannot be placed relative to the tree root %q (%v)",
			function, query, got, base, relErr)
		return
	}
	if !sameAfterRoot(gotWhere, wantWhere) {
		t.Errorf("%s(%s): gave %q (%s), the reference answers it at %q (relative to its own root)",
			function, query, got, gotWhere, wantWhere)
	}
}

// expandRecorded replaces the marker with the root the probe resolved. Answers that never had one are
// absolute paths on the measuring machine and stand as they are.
func expandRecorded(measuredRoot, recorded string) string {
	return strings.Replace(recorded, "<ROOT>", measuredRoot, 1)
}

// relativeTo places an absolute path relative to a root using names only: neither may have been walked
// through a link here, so this is component arithmetic rather than a filesystem question. It follows the
// same rule as os.path.relpath for canonical inputs - components shared from the left are dropped and
// each remaining root component becomes "..".
func relativeTo(root, path string) string {
	rootParts := splitComponents(root)
	pathParts := splitComponents(path)

	var common int
	for common < len(rootParts) && common < len(pathParts) &&
		sameSpellings(rootParts[common], pathParts[common]) {
		common++
	}
	if common == 0 {
		// Different volumes: there is no position relative to the root, and returning the path unchanged
		// lets the failure message show both full answers.
		return path
	}

	var parts []string
	for i := common; i < len(rootParts); i++ {
		parts = append(parts, "..")
	}
	parts = append(parts, pathParts[common:]...)
	if len(parts) == 0 {
		return "."
	}
	return strings.Join(parts, string(os.PathSeparator))
}

// splitComponents splits an absolute path into volume and components the way this host reads them.
func splitComponents(path string) []string {
	volume := filepath.VolumeName(path)
	rest := path[len(volume):]
	parts := strings.Split(filepath.ToSlash(rest), "/")
	var out []string
	if volume != "" {
		out = append(out, volume)
	}
	for _, part := range parts {
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

// sameSpellings compares one component of a path. On nt the platform itself folds case, so two spellings
// that name the same directory are the same position here; on other hosts bytes decide. Everything else -
// separators, structure - is already identical by construction because both sides went through the same
// splitting above.
func sameSpellings(a, b string) bool {
	if runtime.GOOS == "windows" {
		return NormCase(a) == NormCase(b)
	}
	return a == b
}

// sameAfterRoot is the same rule for whole relative answers.
func sameAfterRoot(got, want string) bool {
	if runtime.GOOS == "windows" {
		return NormCase(got) == NormCase(want)
	}
	return got == want
}

// rawJoin puts a query under the root without collapsing anything on the way there. The probe handed the
// reference an os.path.join result, which leaves components like "filelink/.." standing; filepath.Join
// would resolve those textually before the function under test ever saw them, and whether such a pair
// collapses before or after the link is followed is precisely what the two records differ on.
func rawJoin(root, query string) string {
	return strings.TrimRight(root, string(os.PathSeparator)) + string(os.PathSeparator) +
		strings.ReplaceAll(query, "/", string(os.PathSeparator))
}

func readLayout(t *testing.T) *layout {
	t.Helper()

	raw, err := os.ReadFile(filepath.Join("evidence", "gb_fixture_pypath_resolve_layout.json"))
	if err != nil {
		t.Fatalf("read the fixture: %v", err)
	}
	var data layout
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatalf("the fixture is not the shape this test reads: %v", err)
	}
	if len(data.Entries) == 0 || len(data.Queries) == 0 {
		t.Fatal("the fixture holds no entries or no questions")
	}
	return &data
}

// buildTree makes exactly the entries the fixture lists, in its order, and reports how many links actually
// came into being: a refused one would change every answer below it.
func buildTree(t *testing.T, data *layout) (string, int) {
	t.Helper()

	root := t.TempDir()
	// A temporary directory spelled through a link would put a different spelling in every answer, so ask
	// the host for its own. On an error, keep t.TempDir: a peculiar host should not look like a wrong
	// answer here.
	if evaluated, err := filepath.EvalSymlinks(root); err == nil {
		root = evaluated
	}
	links := 0
	for _, entry := range data.Entries {
		switch {
		case entry.Mkdir != "":
			if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(entry.Mkdir)), 0o755); err != nil {
				t.Fatalf("mkdir %s: %v", entry.Mkdir, err)
			}
		case entry.File != "":
			target := filepath.Join(root, filepath.FromSlash(entry.File))
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				t.Fatalf("mkdir for %s: %v", entry.File, err)
			}
			if err := os.WriteFile(target, []byte(entry.Text), 0o644); err != nil {
				t.Fatalf("write %s: %v", entry.File, err)
			}
		case entry.Link != "":
			link := filepath.Join(root, filepath.FromSlash(entry.Link))
			if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
				t.Fatalf("mkdir for %s: %v", entry.Link, err)
			}
			if err := os.Symlink(entry.To, link); err != nil {
				t.Logf("this host refused the link %s -> %s (%v)", entry.Link, entry.To, err)
				continue
			}
			links++
		default:
			return root, links
		}
	}
	return root, links
}
