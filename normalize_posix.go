//go:build !windows

// Normalize is a port of posixpath.normpath, which on the reference interpreter is the Python algorithm
// written in Lib/posixpath.py (there is no accelerator behind it). The measured column it follows is the
// posix one of evidence/gb_probe_pypath_strings_app_py311.txt - asked from the Windows interpreter too,
// because this function never touches the filesystem.

package pypath

import "strings"

const (
	posixSep    = "/"
	posixCurDir = "."
	posixUpDir  = ".."
)

// Normalize collapses a path the way posixpath.normpath does, without making it absolute.
func Normalize(path string) string {
	// normpath returns the joined components "or dot", so both an empty input and one that normalizes to
	// nothing ("" and ".") answer ".". Backslashes are ordinary characters here, which is what keeps
	// "\a\b" and "C:a:b.txt" intact - see the named cases in normalize_test.go.
	if path == "" {
		return posixCurDir
	}

	initial := 0
	if strings.HasPrefix(path, posixSep) {
		initial = 1
		// "POSIX allows one or two initial slashes, but treats three or more as single slash" (per the
		// comment in posixpath.normpath, citing the Single UNIX Specification), so exactly two leading
		// separators survive as a pair and any third one folds the whole run down to one.
		if strings.HasPrefix(path, posixSep+posixSep) && !strings.HasPrefix(path, posixSep+posixSep+posixSep) {
			initial = 2
		}
	}

	var comps []string
	for _, component := range strings.Split(path, posixSep) {
		if component == "" || component == posixCurDir {
			continue
		}
		// ".." is only absorbed when the path is rooted and the stack has something under it; a relative
		// path keeps its leading pair, and a pair above a pair keeps both (neither may absorb the other).
		atopEmptyRoot := initial == 0 && len(comps) == 0
		abovePair := len(comps) > 0 && comps[len(comps)-1] == posixUpDir
		if component != posixUpDir || atopEmptyRoot || abovePair {
			comps = append(comps, component)
		} else if len(comps) > 0 {
			comps = comps[:len(comps)-1]
		}
	}

	result := strings.Join(comps, posixSep)
	if initial > 0 {
		result = strings.Repeat(posixSep, initial) + result
	}
	if result == "" {
		return posixCurDir
	}
	return result
}
