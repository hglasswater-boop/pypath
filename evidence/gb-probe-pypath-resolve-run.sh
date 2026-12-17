#!/bin/sh
# Build the same tree on both interpreters and record their answers. Outputs land under
# /mnt/c/Users/hglas so scp can carry them back; the Windows binary is given a C:/ path because that is
# how a Windows process reads this checkout through WSL interop.
set -eu

app_python=/mnt/d/code/github_backup/.venv/Scripts/python.exe
probe_windows='C:\Users\hglas\gb-probe-pypath-resolve.py'
probe_unix=/mnt/c/Users/hglas/gb-probe-pypath-resolve.py

echo "== versions =="
"$app_python" -c 'import sys,os;print(sys.version.split()[0], os.name, sys.platform)'
/usr/bin/python3 -c 'import sys,os;print(sys.version.split()[0], os.name, sys.platform)'

echo "== application interpreter (nt) =="
"$app_python" -u "$probe_windows" > /mnt/c/Users/hglas/gb-pypath-resolve-app.txt
wc -l < /mnt/c/Users/hglas/gb-pypath-resolve-app.txt
grep '"kind": "built"' /mnt/c/Users/hglas/gb-pypath-resolve-app.txt

echo "== system interpreter (posix) =="
/usr/bin/python3 -u "$probe_unix" > /mnt/c/Users/hglas/gb-pypath-resolve-sys.txt
wc -l < /mnt/c/Users/hglas/gb-pypath-resolve-sys.txt
grep '"kind": "built"' /mnt/c/Users/hglas/gb-pypath-resolve-sys.txt

echo "== rows where the two questions disagree (per interpreter) =="
python3 - <<'PY'
import json

for label, path in (("app", "/mnt/c/Users/hglas/gb-pypath-resolve-app.txt"),
                    ("sys", "/mnt/c/Users/hglas/gb-pypath-resolve-sys.txt")):
    disagreements = 0
    for line in open(path, encoding="utf-8"):
        record = json.loads(line)
        if record.get("kind") != "answer":
            continue
        if record["resolve"] != record["realpath"]:
            disagreements += 1
            print("%s %-34s resolve=%s realpath=%s" % (label, record["query"], record["resolve"],
                                                       record["realpath"]))
    print("%s_disagreeing_rows=%d" % (label, disagreements))
PY
