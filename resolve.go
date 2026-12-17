package pypath

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// Resolve mirrors Path.resolve(strict=False), including symlink traversal before dot-dot.
func Resolve(path string) (string, error) {
	return resolve(path, true)
}

// RealPath matches os.path.realpath(strict=False), which leaves a symlink
// loop unresolved. pathlib.Path.resolve instead reports the loop.
func RealPath(path string) (string, error) { return resolve(path, false) }

func resolve(path string, failOnLoop bool) (string, error) {
	if strings.ContainsRune(path, 0) {
		return "", errors.New("path: embedded null byte")
	}
	// ntpath.realpath begins with `path = normpath(path)`, so on nt a component pair like
	// "filelink\.." collapses textually before any link is looked at - which is how the measured Windows
	// tree answers filelink/../deeper/nested.txt at <ROOT>\deeper\nested.txt while the POSIX record of the
	// same fixture says <ROOT>/real/deeper/nested.txt. posixpath.realpath does not normalize first and
	// walks the raw components, so this difference belongs to the platform and is kept deliberately:
	// Normalize here is exactly the routine ntpath itself calls.
	if os.PathSeparator == '\\' {
		path = Normalize(path) // also converts the alternate separator, as ntpath.normpath does
	}
	if !filepath.IsAbs(path) {
		cwd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		if os.PathSeparator == '\\' && strings.HasPrefix(path, `\`) && filepath.VolumeName(path) == "" {
			path = filepath.VolumeName(cwd) + path
		} else if filepath.VolumeName(path) != "" {
			path, err = filepath.Abs(path)
			if err != nil {
				return "", err
			}
		} else {
			path = cwd + string(os.PathSeparator) + path
		}
	}
	active := map[string]bool{}
	var resolve func(string, string) (string, error)
	resolve = func(current, raw string) (string, error) {
		if filepath.IsAbs(raw) {
			volume := filepath.VolumeName(raw)
			current = volume + string(os.PathSeparator)
			raw = strings.TrimPrefix(raw, volume)
		}
		for _, component := range strings.Split(raw, string(os.PathSeparator)) {
			if component == "" || component == "." {
				continue
			}
			if component == ".." {
				current = filepath.Dir(current)
				continue
			}
			candidate := current
			if !strings.HasSuffix(candidate, string(os.PathSeparator)) {
				candidate += string(os.PathSeparator)
			}
			candidate += component
			info, err := os.Lstat(candidate)
			if err == nil && info.Mode()&os.ModeSymlink != 0 {
				if active[candidate] {
					if !failOnLoop {
						current = candidate
						continue
					}
					return "", errors.New("path: symlink loop")
				}
				active[candidate] = true
				target, err := os.Readlink(candidate)
				if err != nil {
					if !failOnLoop {
						current = candidate
						delete(active, candidate)
						continue
					}
					return "", err
				}
				current, err = resolve(current, target)
				delete(active, candidate)
				if err != nil {
					return "", err
				}
			} else {
				current = candidate
			}
		}
		return current, nil
	}
	return resolve("", path)
}
