#!/bin/sh
# Ask both interpreters the same string-rule questions and show where their answers differ.
# Outputs land under /mnt/c/Users/hglas so scp can carry them back; the Windows binary is given a C:/
# path because a Windows process reads Windows paths through WSL interop.
set -eu

app_python=/mnt/d/code/github_backup/.venv/Scripts/python.exe
probe_windows='C:\Users\hglas\gb-probe-pypath-strings.py'
probe_unix=/mnt/c/Users/hglas/gb-probe-pypath-strings.py

echo "== versions =="
"$app_python" -c 'import sys,os,unicodedata;print(sys.version.split()[0], os.name, sys.platform, unicodedata.unidata_version)'
/usr/bin/python3 -c 'import sys,os,unicodedata;print(sys.version.split()[0], os.name, sys.platform, unicodedata.unidata_version)'

echo "== application interpreter =="
"$app_python" -u "$probe_windows" > /mnt/c/Users/hglas/gb-pypath-strings-app.txt
wc -l < /mnt/c/Users/hglas/gb-pypath-strings-app.txt

echo "== system interpreter =="
/usr/bin/python3 -u "$probe_unix" > /mnt/c/Users/hglas/gb-pypath-sys-strings.txt
wc -l < /mnt/c/Users/hglas/gb-pypath-sys-strings.txt

echo "== field-level differences between the two =="
python3 - <<'PY'
import json

def load(path):
    rows = {}
    for line in open(path, encoding="utf-8"):
        record = json.loads(line)
        if "in" in record:
            rows[record["in"]] = record
    return rows

app = load("/mnt/c/Users/hglas/gb-pypath-strings-app.txt")
sys_rows = load("/mnt/c/Users/hglas/gb-pypath-sys-strings.txt")
count = 0
for key, first in app.items():
    other = sys_rows.get(key, {})
    for field in sorted(first):
        if field == "in":
            continue
        if first[field] != other.get(field):
            count += 1
            text = bytes.fromhex(key).decode("utf-8", "surrogatepass")
            print("%-28r %s: app=%s sys=%s" % (text, field, first[field], other.get(field)))
print("field_differences=%d over inputs=%d" % (count, len(app)))
PY
