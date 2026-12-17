"""Record what the reference interpreter answers about a tree of links (pypath resolve probe).

The tree and the questions come from one JSON fixture, so this script and the Go test build the same
thing rather than two descriptions of it. Answers are printed with the temporary root replaced by <ROOT>,
which is the only part of a real machine that changes between runs; everything else in the string is the
answer, including which separators and prefixes the platform chooses.

Two questions per query, because the package carries both and they differ on purpose:
  resolve   pathlib.Path(p).resolve(strict=False) - raises on a symlink loop
  realpath  os.path.realpath(p, strict=False)     - leaves an unresolved loop standing

Run it on the host whose answers you want, and keep the output as data. A Windows run and a Linux run are
both expected here: the app lives on nt while the Go tree is also built and tested on Linux.
"""

import json
import os
import pathlib
import sys
import tempfile

LAYOUT = "gb_fixture_pypath_resolve_layout.json"


def emit(record):
    print(json.dumps(record, sort_keys=True))


def load_layout():
    with open(os.path.join(os.path.dirname(os.path.abspath(__file__)), LAYOUT), encoding="utf-8") as handle:
        return json.load(handle)


def hide_root(root, value):
    root = str(root)
    text = str(value)
    if text == root:
        return "<ROOT>"
    if text.startswith(root + os.sep) or text.startswith(root + "/"):
        return "<ROOT>" + text[len(root):]
    if text.lower().startswith(root.lower() + os.sep.lower()):  # nt case-insensitivity, spelled anyway
        return "<ROOT>" + text[len(root):]
    return text


def build(root, entries):
    built = []
    for entry in entries:
        if "mkdir" in entry:
            target = os.path.join(root, entry["mkdir"])
            try:
                os.makedirs(target, exist_ok=True)
                built.append({"mkdir": entry["mkdir"]})
            except OSError as exc:
                built.append({"mkdir": entry["mkdir"], "error": exc.__class__.__name__})
            continue
        if "file" in entry:
            target = os.path.join(root, entry["file"])
            os.makedirs(os.path.dirname(target), exist_ok=True)
            with open(target, "wb") as handle:
                handle.write(entry.get("text", "").encode("utf-8"))
            built.append({"file": entry["file"]})
            continue
        if "symlink" in entry:
            link = os.path.join(root, entry["symlink"])
            os.makedirs(os.path.dirname(link), exist_ok=True)
            try:
                os.symlink(entry["to"], link)
                built.append({"symlink": entry["symlink"], "to": entry["to"]})
            except OSError as exc:
                # On nt this needs a privilege or developer mode; a refusal is worth recording rather than
                # pretending the tree was built, because every answer below would be about something else.
                built.append({"symlink": entry["symlink"], "to": entry["to"],
                              "error": exc.__class__.__name__, "errno": getattr(exc, "errno", None)})
            continue
        built.append({"unknown_entry": json.dumps(entry, sort_keys=True)})
    return built


def ask(root, query):
    resolved = None
    try:
        resolved = hide_root(root, pathlib.Path(os.path.join(root, query)).resolve(strict=False))
    except BaseException as exc:  # noqa: BLE001 - a refusal is the answer for these rows
        resolved = "error:" + type(exc).__name__ + ":" + str(getattr(exc, "strerror", "") or exc)
    real = None
    try:
        real = hide_root(root, os.path.realpath(os.path.join(root, query), strict=False))
    except BaseException as exc:  # noqa: BLE001
        real = "error:" + type(exc).__name__ + ":" + str(getattr(exc, "strerror", "") or exc)
    return resolved, real


def main():
    emit({
        "kind": "identity",
        "implementation": sys.implementation.name,
        "version": ".".join(str(part) for part in sys.version_info[:3]),
        "os_name": os.name,
        "sys_platform": sys.platform,
        "separator": os.sep,
        "linesep_is_crlf": os.linesep == "\r\n",
    })

    layout = load_layout()
    root = pathlib.Path(tempfile.mkdtemp(prefix="gb-pypath-resolve-")).resolve()
    emit({"kind": "root", "spelling": str(root), "is_absolute": os.path.isabs(str(root))})
    built = build(str(root), layout["entries"])
    links_made = sum(1 for item in built if "symlink" in item and "error" not in item)
    links_refused = [item for item in built if "symlink" in item and "error" in item]
    emit({"kind": "built", "entries": len(built), "links_made": links_made,
          "links_refused": links_refused})

    # The root itself and its parent: any prefix the platform adds shows up here first.
    emit({"kind": "control", "query": "<ROOT>", "resolve": hide_root(root, str(root)),
          "realpath": hide_root(root, str(root))})
    parent = root.parent
    emit({"kind": "control_parent", "query": "<PARENT>", "resolve": str(parent),
          "realpath": os.path.realpath(str(parent))})

    for entry in layout["queries"]:
        query = entry["path"]
        os.chdir(str(root))
        resolved_rel, real_rel = ask(str(root), query)
        # The same question from a different working directory, to show the answer does not depend on it.
        os.chdir(str(parent))
        resolved_other, real_other = ask(str(root), query)
        emit({"kind": "answer", "query": query, "note": entry.get("note", ""),
              "resolve": resolved_rel, "realpath": real_rel,
              "resolve_from_elsewhere": resolved_other, "realpath_from_elsewhere": real_other})

    emit({"kind": "done", "queries": len(layout["queries"])})


if __name__ == "__main__":
    main()
