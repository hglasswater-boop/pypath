// The collapse rules are replayed from the interpreter's own answers, asked in one run against both
// modules on purpose (evidence/gb_probe_pypath_strings_app_py311.txt): normpath and normcase are pure
// string operations, so a single interpreter can be authority for what Windows does and what a POSIX host
// does, and each build of this package is checked against the column that belongs to its host.
package pypath

import (
	"runtime"
	"strings"
	"testing"
)

const stringsRecord = "gb_probe_pypath_strings_app_py311.txt"

func TestNormalizingPathsAnswersWhatTheReferenceAnswered(t *testing.T) {
	rows := openMeasured(t, stringsRecord)
	identityNames(t, rows, "3.11.9", "14.0.0")

	column := "nt_normpath"
	if runtime.GOOS != "windows" {
		column = "posix_normpath"
	}

	var asked, refused, failures int
	var listed []string
	for _, row := range rows {
		input := field(row, "in")
		want := field(row, column)
		if input == "" || want == "" {
			continue
		}
		text := fromHex(t, input)
		if strings.HasPrefix(want, "error:") {
			refused++
			t.Logf("the reference refused %s (%s); Normalize has no refusal of its own", hexOf(text), want)
			continue
		}
		expected := fromHex(t, want)
		asked++

		if got := Normalize(text); got != expected {
			failures++
			if len(listed) < 12 {
				listed = append(listed, "Normalize("+hexOf(text)+") gave "+hexOf(got)+
					", the reference answered "+hexOf(expected))
			}
		}
	}

	if asked < 80 {
		t.Fatalf("only %d rows asked a collapse rule, so the record is truncated or changed shape: "+
			"regenerate it with evidence/gb-probe-pypath-strings.py", asked)
	}
	if failures != 0 {
		t.Errorf("Normalize differs from %s.normpath on %d of %d measured paths:\n  %s",
			column, failures, asked, strings.Join(listed, "\n  "))
	}
	if refused > 0 {
		t.Logf("%d inputs were refused by the reference and are not compared", refused)
	}
}

// TestTheNamedCollapseRules states, as literals, the parts of the rule that a reader would otherwise
// assume Go's filepath already gets right. Each expectation is what the reference answered (the same file
// the test above replays); the comment says why the case exists rather than what it proves about this
// implementation.
func TestTheNamedCollapseRules(t *testing.T) {
	type rule struct {
		name      string
		input     string
		windows   string
		elsewhere string
	}

	rules := []rule{
		{"a trailing dot after a volume name is dropped", `C:\.`, `C:\`, `C:\.`},
		{"a lone dot after a drive letter is a path, not a fold", `C:.`, `C:.`, `C:.`},
		{"an alternate data stream stays one name", `C:a:b.txt`, `C:a:b.txt`, `C:a:b.txt`},
		{"mixed separators collapse to the host's own", `C:\a\/b`, `C:\a\b`, `C:\a\/b`},
		{"doubled separators inside a path collapse", `C:\\a\\b`, `C:\a\b`, `C:\\a\\b`},
		{"a trailing separator is removed", `C:\a\b\`, `C:\a\b`, `C:\a\b\`},
		{"dot-dot above a root stops at the root", `C:\a\..`, `C:\`, `C:\a\..`},
		{"two leading separators are kept as one root", `//`, `\\`, `//`},
		{"three leading separators collapse to one", `///`, `\\\`, `/`},
		{"a UNC-like root keeps exactly two separators and drops a trailing one",
			"//server/share/", `\\server\share\`, "//server/share"},
		{"a parent traversal under a UNC root keeps the pair", `//../x`, `\\..\x`, "//x"},
		{"backslashes are ordinary characters on POSIX", `\a\b`, `\a\b`, `\a\b`},
	}

	for _, one := range rules {
		want := one.elsewhere
		if runtime.GOOS == "windows" {
			want = one.windows
		}
		if got := Normalize(one.input); got != want {
			t.Errorf("%s: Normalize(%q) gave %q, the reference answers %q on this host",
				one.name, one.input, got, want)
		}
	}
}
