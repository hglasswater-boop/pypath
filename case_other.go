//go:build !windows

// NormCase mirrors posixpath.normcase, which on non-Windows hosts is the identity: it does not lower
// text (that would fold names the filesystem keeps apart) and does not touch separators.

package pypath

func NormCase(path string) string { return path }
