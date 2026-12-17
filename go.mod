module github.com/hglasswater-boop/pypath

// The answers here come from one reference interpreter (CPython 3.11.9 on Windows, UCD 14.0.0) plus the
// Windows lowercasing API it uses, and the records of those measurements live in evidence/. Nothing about
// a Go upgrade changes those answers, but this names the toolchain the package was verified with - the
// same one github_backup-go builds with - so that "green here" and "green there" mean the same build.
go 1.27.4

require golang.org/x/sys v0.51.0
