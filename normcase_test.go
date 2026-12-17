// NormCase is replayed from what the reference interpreter answered for the same input, on whichever host
// is running: ntpath.normcase on Windows (which asks the operating system) and posixpath.normcase
// elsewhere (which is the identity). The strings record carries both columns because neither of those two
// functions touches a filesystem; the deep walk over the range where the API and Unicode lower disagree is
// asked separately, in normcase_windows_test.go.
package pypath

import (
	"runtime"
	"strings"
	"testing"
)

func TestNormCaseAnswersWhatTheReferenceAnswered(t *testing.T) {
	rows := openMeasured(t, stringsRecord)
	identityNames(t, rows, "3.11.9", "14.0.0")

	column := "nt_normcase"
	if runtime.GOOS != "windows" {
		column = "posix_normcase"
	}

	var asked, failures int
	var listed []string
	for _, row := range rows {
		input := field(row, "in")
		want := field(row, column)
		if input == "" || want == "" {
			continue
		}
		text := fromHex(t, input)
		if strings.HasPrefix(want, "error:") {
			continue
		}
		expected := fromHex(t, want)
		asked++

		if got := NormCase(text); got != expected {
			failures++
			if len(listed) < 12 {
				listed = append(listed, "NormCase("+hexOf(text)+") gave "+hexOf(got)+
					", the reference answered "+hexOf(expected))
			}
		}
	}

	if asked < 20 {
		t.Fatalf("only %d rows asked a case rule; the record is truncated or changed shape", asked)
	}
	if failures != 0 {
		t.Errorf("NormCase differs from the reference on %d of %d measured paths:\n  %s",
			failures, asked, strings.Join(listed, "\n  "))
	}
}
