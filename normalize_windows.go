//go:build windows

// Normalize is a port of ntpath.normpath as it answers on Windows. On the reference interpreter that
// function is not the Python algorithm written in Lib/ntpath.py but the accelerator nt._path_normpath,
// which calls _Py_normpath_and_size from Python/fileutils.c. The distinction matters: the Python fallback
// folds "C:." to "C:" (which is what WSL's 3.12.3 answered in the posix-hosted column of
// evidence/gb_probe_pypath_strings_app_py311.txt) while the Windows answer keeps it. This file ports the
// C routine - the one the measured nt column actually came from - with its two separators ('\' as SEP and
// '/' as ALTSEP) spelled out.

package pypath

const (
	ntPathSep    = '\\' // SEP in the C source
	ntPathAltSep = '/'  // ALTSEP in the C source
	ntPathCurDir = '.'
)

// Normalize collapses a path the way ntpath.normpath does, without making it absolute.
func Normalize(path string) string {
	// normpath returns `_path_normpath(path) or "."`, so an input that normalizes to nothing - "" and
	// ".\" are the two - answers ".". An embedded NUL is content, not an end: the C routine is given the
	// length explicitly, and evidence rows like "C:\a\x00b" show it standing (see normalize_test replay).
	if path == "" {
		return "." // normpath's `or "."`
	}

	// The C routine rewrites in place through a buffer that always has room for a terminating NUL one
	// past the input; every cursor below is an index into that buffer, and end marks where the input
	// stops. Reading at end reads the NUL slot, which the code treats as ordinary content unless it
	// compares for the end itself, exactly as the C pointer comparison would.
	buf := make([]rune, len(path)+1)
	for i, c := range []rune(path) {
		buf[i] = c
	}
	src := []rune(path)
	end := len(src)

	// p1 scans the input, p2 writes the result, minP2 is the earliest position ".." may not go behind,
	// and lastC is the last written character (the names follow the C source's comments). start marks
	// where the answer begins: the '.\' case moves it forward rather than rewriting what came before it,
	// exactly as the C routine returns a pointer into the middle of its buffer.
	var p1, p2, minP2, start int
	var lastC rune

	isSep := func(i int) bool { return i < end && (buf[i] == ntPathSep || buf[i] == ntPathAltSep) }
	sepOrEnd := func(i int) bool { return i >= end || isSep(i) }

	switch {
	// "Skip leading '.\':" - a leading ./ or .\ is dropped along with separators after it, and what
	// follows is treated as starting at a separator, so a leading ".." is kept rather than absorbed.
	case src[0] == ntPathCurDir && isSep(1):
		p1 = 2
		for p1 < end && isSep(p1) {
			p1++
		}
		p2, minP2, start = p1, p1, p1
		lastC = ntPathSep

	// "Skip past drive segment and update minP2:" - anything shaped like X: is kept verbatim, which is
	// why C:a:b.txt stays one name and C:. keeps its dot.
	case src[0] != 0 && len(src) > 1 && src[1] == ':':
		buf[p2] = src[p1]
		p2++
		p1++
		buf[p2] = src[p1]
		p2++
		p1++
		minP2 = p2
		lastC = ':'

	// "Skip past all \\-prefixed paths, including \\?\, \\.\, and network paths, including the first
	// segment." - the two leading separators are rewritten as SEP, then one segment is consumed so that a
	// UNC root becomes part of the immovable prefix. This consumes up to two further separators; a path
	// like //../x therefore ends its prefix right after the pair's first separator, which is what leaves
	// the doubled leading backslash in that answer.
	case isSep(0) && isSep(1):
		buf[p2] = ntPathSep
		p2++
		buf[p2] = ntPathSep
		p2++
		p1 = 2
		sepCount := 2
		for p1 < end && sepCount != 0 {
			if isSep(p1) {
				sepCount--
				buf[p2] = ntPathSep
				p2++
				lastC = ntPathSep
			} else {
				buf[p2] = src[p1]
				p2++
				lastC = src[p1]
			}
			p1++
		}
		minP2 = p2 - 1
	}

	for ; p1 < end; p1++ {
		c := buf[p1]
		if c == ntPathAltSep {
			c = ntPathSep
		}
		if lastC != ntPathSep {
			buf[p2] = c
			p2++
			lastC = c
			continue
		}
		switch c {
		case ntPathCurDir:
			// A component is only special when it is exactly "." or "..": ".bashrc" is an ordinary name,
			// so the checks are for a separator (or the end) directly after the dots.
			sepAt1 := sepOrEnd(p1 + 1)
			sepAt2 := !sepAt1 && sepOrEnd(p1+2)
			if sepAt2 && buf[p1+1] == ntPathCurDir {
				// Walk back over the segment before this one to decide what ".." absorbs. Segments are
				// found by stepping back across separators and then to their start, never past minP2.
				p3 := p2
				for p3 != minP2 {
					p3--
					if buf[p3] != ntPathSep {
						break
					}
				}
				for p3 != minP2 && buf[p3-1] != ntPathSep {
					p3--
				}
				switch {
				case p2 == minP2 || (buf[p3] == ntPathCurDir && buf[p3+1] == ntPathCurDir && isSep(p3+2)):
					// "Previous segment is also ../, so append instead. Relative path does not absorb
					// ../ at minP2 as well." - a..b stays visible as the pair it was.
					buf[p2] = ntPathCurDir
					p2++
					buf[p2] = ntPathCurDir
					p2++
					lastC = ntPathCurDir
				case buf[p3] == ntPathSep:
					// "Absolute path, so absorb segment": drop back to that separator and keep it, which
					// is why C:\a\.. stops at C:\ while still holding the root.
					p2 = p3 + 1
				default:
					p2 = p3
				}
				p1++ // the second dot of the pair is consumed with the first
			} else if !sepAt1 {
				buf[p2] = c
				p2++
				lastC = c
			}
		case ntPathSep:
			// Double separators collapse because nothing is written while lastC already is one.
		default:
			buf[p2] = c
			p2++
			lastC = c
		}
	}

	buf[p2] = 0
	if p2 != minP2 {
		// One decrement happens before the check, so a result not ending in a separator only steps back
		// onto its last character. Trailing separators are overwritten with NUL until a non-separator or
		// minP2 stops the walk - stopping at minP2 is what leaves C:\ (and the tail of a UNC root) intact.
		for {
			p2--
			if p2 == minP2 || buf[p2] != ntPathSep {
				break
			}
			buf[p2] = 0
		}
	} else {
		p2--
	}

	length := p2 - start + 1
	if length <= 0 {
		return "." // the same `or "."`, for inputs that write nothing, such as ".\"
	}
	return string(buf[start : p2+1])
}
