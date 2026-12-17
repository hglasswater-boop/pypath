"""Measure path-string answers of the application's interpreter (pypath probe v4).

Everything here is a pure string operation: nothing is created on disk, so every row can be replayed in
the extracted package without touching a filesystem. Three questions per input, all as hex:

  nt_normcase      what the application's own ntpath.normcase answers - the authority, because that is
                   the function this app's code uses to decide whether two paths name the same thing.
  lower            what str.lower() answers. Where these two disagree, the difference is the reason a
                   port cannot just call strings.ToLower.
  api              what Windows' LCMapStringEx answers with LOCALE_INVARIANT / LCMAP_LOWERCASE - the call
                   the Go implementation makes. Where nt_normcase equals api and both differ from lower,
                   the mechanism is named; where they differ from each other, that is recorded too rather
                   than smoothed over.

Only rows where at least one pair differs are printed, plus the counts, so the file is a table of drift
and not a dump. A leading identity line names the interpreter, its Unicode release and the platform: a
future run against another release is compared against this one.
"""

import ctypes
import json
import ntpath
import os
import sys
import unicodedata

LCMAP_LOWERCASE = 0x100

# Names the hand cases carry on purpose: dotted I and dotless i, final sigma in the two shapes, an
# alternate data stream, a reserved device name, a trailing dot and space, and astral letters whose
# case mappings changed in a later Unicode release than the application's.
HAND = [
    "C:\\\u0130", "C:\\\u0130istanbul", "C:\\i\u0307", "C:\\\u0131", "C:\\I", "C:\\i",
    "\u03a3", "\u03c2", "\u03c3", "C:\\\u0391\u03a3", "C:\\\u03a3\u039f\u03a3", "C:\\\u03a31",
    "C:\\\u0399", "C:\\\u038a", "C:\\\uff21\uff22",
    "C:\\\U00010400", "C:\\\U000104b0", "C:\\\U0001e900", "C:\\\U0001f1a0",
    "C:\\\u00c9", "C\\\u00c9\\x", "C:\\AS", "C:\\as", "C:\\MiX",
]

_map_lower = None


def api_lower(text):
    """Windows LCMapStringEx, LOCALE_INVARIANT, LCMAP_LOWERCASE.

    cchSrc is a count of WCHAR units, not of Python characters: an astral input is two units, and
    passing 1 for it hands the API a lone high surrogate and gets half a character back (which is how
    the first version of this probe produced a thousand "mismatches" that were its own bug). Passing -1
    says "read to the null terminator", which is correct for any string marshalled as UTF-16.
    """
    global _map_lower
    if _map_lower is None:
        kernel32 = ctypes.WinDLL("kernel32")
        function = kernel32.LCMapStringEx
        function.argtypes = [ctypes.c_wchar_p, ctypes.c_uint32, ctypes.c_wchar_p, ctypes.c_int32,
                             ctypes.c_wchar_p, ctypes.c_int32, ctypes.c_void_p, ctypes.c_int32, ctypes.c_int32]
        function.restype = ctypes.c_int32
        _map_lower = function
    function = _map_lower

    needed = function("", LCMAP_LOWERCASE, text, -1, None, 0, None, 0, 0)
    if needed <= 0:
        raise OSError("LCMapStringEx sizing failed: %d (GetLastError %s)" % (needed, ctypes.GetLastError()))
    buffer = ctypes.create_unicode_buffer(needed)
    written = function("", LCMAP_LOWERCASE, text, -1, buffer, needed, None, 0, 0)
    if written < 0:
        raise OSError("LCMapStringEx mapping failed: %d (GetLastError %s)" % (written, ctypes.GetLastError()))
    result = buffer.value
    # written counts WCHAR units, which is not what len() counts for an astral answer: U+104A8 is one
    # Python character and two units. Compare in units, or every supplementary answer looks like a bug.
    units = len(result.encode("utf-16-le", "surrogatepass")) // 2
    if units not in (written, max(written - 1, 0)):
        raise OSError("LCMapStringEx length disagreement: said %d units, read %d" % (written, units))
    return result


def hexs(value):
    if isinstance(value, BaseException):
        return "error:" + value.__class__.__name__
    return value.encode("utf-8", "surrogatepass").hex()


def emit(kind, payload):
    print(json.dumps(dict(kind=kind, **payload), sort_keys=True))


emit("identity", {
    "implementation": sys.implementation.name,
    "version": ".".join(str(part) for part in sys.version_info[:3]),
    "os_name": os.name,
    "sys_platform": sys.platform,
    "ucd_version": unicodedata.unidata_version,
})

if os.name != "nt":
    emit("refused", {"why": "nt only: this asks what Windows answers for ntpath.normcase and LCMapStringEx"})
    raise SystemExit(0)

# A sanity check before any table: a broken handle must not look like thousands of disagreements.
emit("sanity", {"api_of_ABC": hexs(api_lower("ABC")), "lower_of_ABC": hexs("ABC".lower()),
                "nt_normcase_of_ABC": hexs(ntpath.normcase("ABC"))})

emit("section", {"name": "hand"})
for case in HAND:
    lowered = case.lower()
    try:
        api_answer = api_lower(case)
    except BaseException as exc:  # noqa: BLE001
        api_answer = "error:" + exc.__class__.__name__
    emit("hand", {"in": hexs(case), "nt_normcase": hexs(ntpath.normcase(case)),
                  "lower": hexs(lowered), "api_same_input": api_answer if api_answer.startswith("error:")
                  else hexs(api_answer)})

emit("section", {"name": "bmp", "range": "U+0080..U+FFFF, one code point at a time under a separator",
                 "separator": hexs("\\")})
counts = {"asked": 0, "all_three_agree": 0, "nt_differs_from_lower": 0, "nt_matches_api": 0,
          "nt_differs_from_api": 0, "errors": 0}
for code in range(0x80, 0x10000):
    character = chr(code)
    input_path = "\\" + character
    asked = ntpath.normcase(input_path)
    lowered = "\\" + character.lower()
    try:
        api_answer = "\\" + api_lower(character)
    except BaseException as exc:  # noqa: BLE001
        api_answer = "error:" + exc.__class__.__name__
        counts["errors"] += 1
    counts["asked"] += 1
    if asked == lowered and asked == api_answer:
        counts["all_three_agree"] += 1
        continue
    if asked != lowered:
        counts["nt_differs_from_lower"] += 1
    if asked == api_answer:
        counts["nt_matches_api"] += 1
    else:
        counts["nt_differs_from_api"] += 1
    emit("bmp_diff", {"cp": "U+%04X" % code, "category": unicodedata.category(character),
                      "nt_normcase": hexs(asked), "lower": hexs(lowered), "api": api_answer})

emit("section", {"name": "astral", "note": "sampled: every code point with a case mapping in the blocks "
                 "that Unicode changed after 14.0, plus one unassigned one as a control"})
astral_ranges = [(0x10400, 0x104FF), (0x10500, 0x1053F), (0x1E7E0, 0x1E943), (0x10F80, 0x10FDF),
                 (0x113B0, 0x113C1), (0x1C900, 0x1CBA7)]
seen_unassigned = 0
for start, end in astral_ranges:
    for code in range(start, end + 1):
        character = chr(code)
        if character == character.lower() and unicodedata.category(character) not in ("Lu", "Lt", "Ll"):
            continue
        input_path = "\\" + character
        asked = ntpath.normcase(input_path)
        lowered = "\\" + character.lower()
        try:
            api_answer = "\\" + api_lower(character)
        except BaseException as exc:  # noqa: BLE001
            api_answer = "error:" + exc.__class__.__name__
            counts["errors"] += 1
        counts["asked"] += 1
        if asked == lowered and asked == api_answer:
            counts["all_three_agree"] += 1
            continue
        if asked != lowered:
            counts["nt_differs_from_lower"] += 1
        if asked == api_answer:
            counts["nt_matches_api"] += 1
        else:
            counts["nt_differs_from_api"] += 1
        emit("astral_diff", {"cp": "U+%05X" % code, "category": unicodedata.category(character),
                             "nt_normcase": hexs(asked), "lower": hexs(lowered), "api": api_answer})

# One control: an unassigned astral code point must come back unchanged from all three.
control = "\U0001f1a0"
emit("control_unassigned", {"cp": "U+1F1A0", "nt_normcase": hexs(ntpath.normcase("\\" + control)),
                            "lower": hexs("\\" + control.lower()),
                            "api": "\\" + api_lower(control)})
emit("summary", counts)
emit("done", {})
