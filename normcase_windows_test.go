//go:build windows

// The range walk is Windows-only data: it records what LCMapStringEx answered under
// LOCALE_INVARIANT / LCMAP_LOWERCASE next to what str.lower() answered, on the interpreter the
// application runs. It is the reason this package calls the system rather than lowering text itself.
package pypath

import (
	"fmt"
	"strings"
	"testing"
)

const normcaseRecord = "gb_probe_pypath_normcase_app_py311.txt"

// cpName spells a code point the way the record does, so a failure names the same thing the file names.
func cpName(code rune) string { return fmt.Sprintf("U+%04X", code) }

// walkedRows returns the rows of the walk, each with its code point and the reference's own answer.
func walkedRows(t *testing.T) ([]codePointAnswer, map[string]any) {
	t.Helper()

	rows := openMeasured(t, normcaseRecord)
	identityNames(t, rows, "3.11.9", "14.0.0")

	var summary map[string]any
	var answers []codePointAnswer
	for _, row := range rows {
		switch field(row, "kind") {
		case "summary":
			summary = row
		case "bmp_diff", "astral_diff":
			code, err := parseCodePoint(field(row, "cp"))
			if err != nil {
				t.Fatalf("%s: %v", field(row, "cp"), err)
			}
			answers = append(answers, codePointAnswer{
				code:     code,
				want:     fromHex(t, field(row, "nt_normcase")),
				pyLower:  fromHex(t, field(row, "lower")),
				category: field(row, "category"),
			})
		}
	}
	if summary == nil {
		t.Fatal("the walk recorded no summary line, so nothing says how many were asked")
	}
	return answers, summary
}

type codePointAnswer struct {
	code     rune
	want     string
	pyLower  string
	category string
}

func parseCodePoint(text string) (rune, error) {
	if !strings.HasPrefix(text, "U+") {
		return 0, &badCode{text: text}
	}
	var code int
	for _, c := range text[2:] {
		switch {
		case c >= '0' && c <= '9':
			code = code*16 + int(c-'0')
		case c >= 'a' && c <= 'f':
			code = code*16 + int(c-'a') + 10
		case c >= 'A' && c <= 'F':
			code = code*16 + int(c-'A') + 10
		default:
			return 0, &badCode{text: text}
		}
	}
	if code <= 0 || code > 0x10FFFF {
		return 0, &badCode{text: text}
	}
	return rune(code), nil
}

type badCode struct{ text string }

func (e *badCode) Error() string { return "not a code point: " + e.text }

func TestNormCaseFollowsTheSystemOnEveryWalkedDifference(t *testing.T) {
	answers, summary := walkedRows(t)

	if refused := measuredNumber(t, summary, "errors"); refused != 0 {
		t.Errorf("the walk itself failed %d times, so its rows are not a table of answers", refused)
	}
	if differs := measuredNumber(t, summary, "nt_differs_from_api"); differs != 0 {
		t.Fatalf("this record says ntpath.normcase disagreed with the API on %d rows: this implementation "+
			"calls the API, so either the record is from something else or the rule has moved - re-measure "+
			"with evidence/gb-probe-pypath-normcase.py and update README.md and doc.go", differs)
	}
	if asked := measuredNumber(t, summary, "asked"); asked < 60000 {
		t.Errorf("the summary says only %d were asked; the shipped walk covers the BMP plus supplementary "+
			"blocks whose case mappings changed after Unicode 14", asked)
	}
	if len(answers) < 200 {
		t.Fatalf("only %d difference rows are in the record (its own summary counts %d differing from lower)",
			len(answers), measuredNumber(t, summary, "nt_differs_from_lower"))
	}

	var failures int
	var listed []string
	for _, one := range answers {
		input := `\` + string(one.code)
		if got := NormCase(input); got != one.want {
			failures++
			if len(listed) < 12 {
				listed = append(listed, cpName(one.code)+" ("+one.category+"): "+
					"NormCase("+hexOf(input)+") gave "+hexOf(got)+", the reference answered "+hexOf(one.want))
			}
		}
	}
	if failures != 0 {
		t.Errorf("NormCase differs from what the interpreter answered on %d of %d walked code points:\n  %s",
			failures, len(answers), strings.Join(listed, "\n  "))
	}
}

// TestLoweringTextInsteadOfAskingWouldBeWrongHere is the teeth this package exists for. The walked rows
// are exactly the code points where the interpreter's own str.lower() disagreed with ntpath.normcase, so
// answering them through Go's Unicode lowering instead of the system call must reproduce every one of
// those disagreements; the count says whether it does. Without this, a contributor replacing the syscall
// with strings.ToLower would watch the walk replay pass anyway: the two agree on everything outside these
// rows, which is why the difference never surfaces in ordinary names.
func TestLoweringTextInsteadOfAskingWouldBeWrongHere(t *testing.T) {
	answers, _ := walkedRows(t)

	var wrong int
	var examples []string
	for _, one := range answers {
		input := `\` + string(one.code)
		if strings.ToLower(input) != one.want {
			wrong++
			if len(examples) < 5 {
				examples = append(examples, cpName(one.code)+": lower gave "+
					hexOf(strings.ToLower(input))+", the reference answers "+hexOf(one.want))
			}
		}
	}

	if wrong != len(answers) {
		t.Errorf("Go's Unicode lowering matched %d of the %d rows that exist because its equivalent refused "+
			"them; either the tables moved or this record no longer says what its summary claims",
			len(answers)-wrong, len(answers))
	}
	t.Logf("Go's Unicode lowering would answer all %d walked rows wrongly: %s", wrong,
		strings.Join(examples, "; "))
}
