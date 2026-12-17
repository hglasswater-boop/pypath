"""Measure path-string answers for the pypath package (clean version: string rules only).

Nothing here touches a filesystem, so every row can be replayed by the extracted package without creating
anything. Each input is answered by ntpath and posixpath - normpath and normcase - because the app runs
on nt while this Go tree is also built and tested on Linux, and the two modules must be asked in the same
run rather than inferred from whichever host happens to execute the probe.

Run it against the application's interpreter (Windows CPython 3.11.9) and against any other interpreter you
want to compare with: the identity line names what produced the rows. Where the answers of two releases
disagree, the difference belongs to the release named, not to "Python".
"""

import json
import ntpath
import os
import posixpath
import sys

# Structure rules first: volumes, alternate streams, UNC, dot-dot above a root, mixed separators,
# trailing dots and spaces, reserved device names, then the characters that make normcase differ.
CASES = [
    "", ".", "..", "/", "//", "///", "////", "//server", "//server/share", "//server/share/",
    "//server//share", "\\", "\\\\", "\\\\server\\share", "\\a\\b", "\\..\\a", "/..", "//../x",
    "C:", "C:.", "C:\\", "C:\\.", "C:\\..", "C:\\a\\..", "C:\\a\\b\\..\\c", "C:\\a\\..\\..\\b",
    "C:a", "C:a.txt", "C:a:b.txt", "D:\\foo:bar.txt", "C:\\Users\\x\\..\\y", "C:/a/b/../c",
    "C:\\a\\/b", "C:\\\\a\\\\b", "C:\\a\\.\\b", "C:\\a\\b\\", "C:\\a\\b\\.", "C:\\a\\b\\..",
    "C:\\a b\\c d", "C:\\A\\B", "con", "C:\\con.txt", "C:\\COM1", "C:\\nul/x", "a", "a/b", "a\\b",
    "./a", "../a", "a/./b", "a/../b", "a//b", "/a//b/../c/", "/a/../../b", "/tmp/../etc/passwd",
    "~/.config", "C:\\%USERPROFILE%", "C:\\'quoted'", "C:\\trail ", "C:\\trail.", "C:\\file.tar.gz",
    "C:\\a\tab", "\x00", "C:\\a\x00b",
    # Characters that decide normcase, written as themselves (an escape in the source is not a character).
    "C:\\\u0130", "C:\\i\u0307", "C:\\\u0131", "C:\\\u0130istanbul", "C:\\I", "C:\\i",
    "C:\\\u0391\u03a3", "C:\\\u03a3\u039f\u03a3", "C:\\\u03a3", "C:\\\u03a31", "C:\\\u0399", "C:\\\u038a",
    "C:\\\uff21\uff22", "C:\\\U00010400", "C:\\\U000104b0", "C:\\\U0001e900", "C:\\\U0001f1a0",
    "C\\\u00c9\\x", "C:\\MiX", "C:\\AS",
]


def hexs(value):
    if isinstance(value, BaseException):
        return "error:" + value.__class__.__name__
    return value.encode("utf-8", "surrogatepass").hex()


print(json.dumps({
    "kind": "identity",
    "implementation": sys.implementation.name,
    "version": ".".join(str(part) for part in sys.version_info[:3]),
    "os_name": os.name,
    "sys_platform": sys.platform,
    "ucd_version": __import__("unicodedata").unidata_version,
}, sort_keys=True))

for case in CASES:
    row = {"in": hexs(case)}
    for name, function in (("nt_normpath", ntpath.normpath), ("nt_normcase", ntpath.normcase),
                          ("posix_normpath", posixpath.normpath), ("posix_normcase", posixpath.normcase)):
        try:
            row[name] = hexs(function(case))
        except BaseException as exc:  # noqa: BLE001 - the refusal is an answer worth keeping
            row[name] = "error:" + exc.__class__.__name__
    print(json.dumps(row, sort_keys=True))
print(json.dumps({"kind": "done", "cases": len(CASES)}, sort_keys=True))
