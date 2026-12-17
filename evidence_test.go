// Reading the measured records is what makes this package checkable by itself, so every test that asks a
// reference question goes through these helpers rather than trusting a paraphrase of them.
package pypath

import (
	"bufio"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
)

// openMeasured reads one of the probe outputs in evidence/ and returns its lines as objects. A line that
// is not JSON is a probe bug worth stopping on, not something to walk past.
func openMeasured(t *testing.T, name string) []map[string]any {
	t.Helper()

	path := "evidence/" + name
	handle, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v (the measured records are what these tests ask; regenerate them with the "+
			"probe beside them, see README.md)", path, err)
	}
	defer handle.Close()

	var rows []map[string]any
	scanner := bufio.NewScanner(handle)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for line := 1; scanner.Scan(); line++ {
		text := strings.TrimSpace(scanner.Text())
		if text == "" {
			continue
		}
		var row map[string]any
		if err := json.Unmarshal([]byte(text), &row); err != nil {
			t.Fatalf("%s line %d is not JSON (%v): %.80s", path, line, err, text)
		}
		rows = append(rows, row)
	}
	if err := scanner.Err(); err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if len(rows) == 0 {
		t.Fatalf("%s holds nothing", path)
	}
	return rows
}

// field returns a row's value as text, or "" when it is absent. The probes write every answer as a string;
// a number appears only in their own summary lines, which are read by measuredField.
func field(row map[string]any, key string) string {
	value, ok := row[key]
	if !ok || value == nil {
		return ""
	}
	if text, ok := value.(string); ok {
		return text
	}
	return ""
}

// measuredNumber reads one of the numeric fields a probe prints about itself (-1 when absent).
func measuredNumber(t *testing.T, row map[string]any, key string) int {
	t.Helper()
	value, ok := row[key]
	if !ok {
		return -1
	}
	number, ok := value.(float64)
	if !ok {
		t.Fatalf("%s: %v is not a number", key, value)
	}
	return int(number)
}

// identityNames checks that an identity line says what this package's documentation says it says. A file
// produced by another interpreter is still data - but claiming it came from the reference would be wrong,
// so the check names the mismatch instead of quietly accepting it.
func identityNames(t *testing.T, rows []map[string]any, version, ucd string) {
	t.Helper()

	for _, row := range rows {
		if field(row, "kind") != "identity" {
			continue
		}
		gotVersion := field(row, "version")
		gotUCD := field(row, "ucd_version")
		if gotVersion != version || (ucd != "" && gotUCD != ucd) {
			t.Errorf("this record says interpreter %s / unidata %s, and this package is documented against "+
				"%s / unidata %s: update the docs with what actually answered, or replace the file",
				gotVersion, gotUCD, version, ucd)
		}
		return
	}
	t.Error("the measured file carries no identity line, so nothing says which interpreter answered")
}

// hexOf spells a string as UTF-8 bytes in hex, the way the probes write their answers.
func hexOf(text string) string {
	const digits = "0123456789abcdef"
	var out strings.Builder
	for _, b := range []byte(text) {
		out.WriteByte(digits[b>>4])
		out.WriteByte(digits[b&0x0f])
	}
	return out.String()
}

// fromHex decodes an answer the probes wrote as hex. Surrogates are kept rather than replaced: half of a
// supplementary pair is itself information about how the call was made.
func fromHex(t *testing.T, text string) string {
	t.Helper()
	if strings.HasPrefix(text, "error:") {
		return text
	}
	raw, err := decodeHex(text)
	if err != nil {
		t.Fatalf("%q is not hex the probes write: %v", text, err)
	}
	return string(decodeRunes(raw))
}

// decodeHex turns a run of hex digits into bytes.
func decodeHex(text string) ([]byte, error) {
	if len(text)%2 != 0 {
		return nil, errors.New("an odd number of hex digits")
	}
	raw := make([]byte, len(text)/2)
	for i := 0; i < len(raw); i++ {
		high, err := digit(text[i*2])
		if err != nil {
			return nil, err
		}
		low, err := digit(text[i*2+1])
		if err != nil {
			return nil, err
		}
		raw[i] = high<<4 | low
	}
	return raw, nil
}

func digit(c byte) (byte, error) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', nil
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, nil
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, nil
	}
	return 0, errors.New("not a hex digit")
}

// decodeRunes turns UTF-8 bytes into a Go string. A Go string cannot hold an unpaired surrogate, so one
// that appears in a recorded answer - which happens when a call was handed half of a supplementary pair -
// comes back as the replacement character rather than being dropped; the tests that care about those rows
// compare the hex they were recorded with.
func decodeRunes(raw []byte) string {
	var out []rune
	for i := 0; i < len(raw); {
		switch {
		case raw[i] < 0x80:
			out = append(out, rune(raw[i]))
			i++
		case raw[i]&0xE0 == 0xC0 && i+1 < len(raw):
			out = append(out, rune(raw[i]&0x1F)<<6|rune(raw[i+1]&0x3F))
			i += 2
		case raw[i]&0xF0 == 0xE0 && i+2 < len(raw):
			out = append(out, rune(raw[i]&0x0F)<<12|rune(raw[i+1]&0x3F)<<6|rune(raw[i+2]&0x3F))
			i += 3
		case raw[i]&0xF8 == 0xF0 && i+3 < len(raw):
			out = append(out, rune(raw[i]&0x07)<<18|rune(raw[i+1]&0x3F)<<12|
				rune(raw[i+2]&0x3F)<<6|rune(raw[i+3]&0x3F))
			i += 4
		default:
			out = append(out, rune(raw[i]))
			i++
		}
	}
	return string(out)
}
