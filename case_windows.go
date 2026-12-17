//go:build windows

package pypath

import (
	"strings"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

var lcMapStringEx = windows.NewLazySystemDLL("kernel32.dll").NewProc("LCMapStringEx")

// NormCase mirrors CPython ntpath on Windows: invariant LCMapStringEx,
// rather than Unicode lower() (notably different for dotted I/final sigma).
func NormCase(path string) string {
	path = strings.ReplaceAll(path, "/", `\`)
	if path == "" {
		return ""
	}
	source := utf16.Encode([]rune(path))
	locale := []uint16{0}
	call := func(destination []uint16) (uintptr, error) {
		var pointer uintptr
		if len(destination) > 0 {
			pointer = uintptr(unsafe.Pointer(&destination[0]))
		}
		n, _, err := lcMapStringEx.Call(uintptr(unsafe.Pointer(&locale[0])), 0x100, uintptr(unsafe.Pointer(&source[0])), uintptr(len(source)), pointer, uintptr(len(destination)), 0, 0, 0)
		return n, err
	}
	n, err := call(nil)
	if n == 0 {
		panic(err)
	}
	destination := make([]uint16, n)
	n, err = call(destination)
	if n == 0 {
		panic(err)
	}
	return string(utf16.Decode(destination[:n]))
}
