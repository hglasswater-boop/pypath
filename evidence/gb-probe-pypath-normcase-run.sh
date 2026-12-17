#!/bin/sh
# pypath normcase probe against the application's interpreter. Output goes under /mnt/c/Users/hglas so
# scp can carry it back as evidence; this prints only what the run says about itself.
set -eu

app_python=/mnt/d/code/github_backup/.venv/Scripts/python.exe
probe_windows='C:\Users\hglas\gb-probe-pypath-normcase.py'

echo "== version =="
"$app_python" -c 'import sys,os,unicodedata;print(sys.version.split()[0], os.name, sys.platform, unicodedata.unidata_version)'

echo "== run =="
"$app_python" -u "$probe_windows" > /mnt/c/Users/hglas/gb-pypath-normcase.txt
wc -l < /mnt/c/Users/hglas/gb-pypath-normcase.txt
grep -E '"kind": "(identity|sanity|summary|control_unassigned)"' /mnt/c/Users/hglas/gb-pypath-normcase.txt
