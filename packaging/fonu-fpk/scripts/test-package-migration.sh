#!/usr/bin/env bash
# Test a copy of the admin helper against isolated fixtures, never system paths.
set -euo pipefail
root="$(mktemp -d)"
trap 'rm -rf -- "$root"' EXIT
script="$(cd "$(dirname "$0")" && pwd)/migrate-package-id.sh"
python3 - "$script" "$root" <<'PY'
from pathlib import Path
import sys, os, pwd, grp, sqlite3
src=Path(sys.argv[1]).read_text()
root=Path(sys.argv[2])
user=pwd.getpwuid(os.getuid()).pw_name
group=grp.getgrgid(os.getgid()).gr_name
src=src.replace('[[ "$(id -u)" == 0 ]]','true').replace('old=/var/apps/fonu','old='+str(root/'fonu')).replace('new=/var/apps/com.muxui.fonu','new='+str(root/'com.muxui.fonu')).replace('id fonu_v3 >/dev/null','id >/dev/null').replace('--chown=fonu_v3:fonu_v3','--chown='+user+':'+group)
(root/'test.sh').write_text(src)
for app in ('fonu','com.muxui.fonu'):
    for sub in ('var','etc','target','shares'):
        (root/app/sub).mkdir(parents=True)
    with sqlite3.connect(root/app/'var/fonu.db') as db:
        db.execute('CREATE TABLE test (value TEXT)')
        db.execute('INSERT INTO test VALUES (?)',(app,))
    (root/app/'var/.secret_key').write_text(app+'-fixture')
    (root/app/'etc/fonu.env').write_text('FONU_ADMIN_PORT=16893\n')
    (root/app/'shares/keep.txt').write_text(app)
# Reproduce the rsync quick-check collision deterministically.
a=root/'fonu/var/fonu.db'; b=root/'com.muxui.fonu/var/fonu.db'
assert a.stat().st_size==b.stat().st_size
os.utime(b,ns=(a.stat().st_atime_ns,a.stat().st_mtime_ns))
(root/'fonu/var/geo').mkdir()
(root/'fonu/var/geo/db.xdb').write_bytes(b'geo-fixture')
(root/'backups').mkdir()
PY
bash "$root/test.sh" --apply "$root/backups"
python3 - "$root" <<'PY'
from pathlib import Path
import sqlite3, sys
r=Path(sys.argv[1])
old=r/'fonu'; new=r/'com.muxui.fonu'
with sqlite3.connect(new/'var/fonu.db') as db:
    assert db.execute('SELECT value FROM test').fetchone()==('fonu',)
assert (new/'var/.secret_key').read_text()=='fonu-fixture'
assert (new/'var/geo/db.xdb').read_bytes()==b'geo-fixture'
assert (new/'shares/keep.txt').read_text()=='com.muxui.fonu'
assert (old/'shares/keep.txt').read_text()=='fonu'
b=next((r/'backups').glob('fonu-id-migration.*'))
assert (b/'MIGRATION_COMPLETE').is_file()
with sqlite3.connect(b/'new-var/fonu.db') as db:
    assert db.execute('SELECT value FROM test').fetchone()==('com.muxui.fonu',)
PY
# Inject a failure after copying the first root; rollback must recover the
# exact pre-migration destination and keep the original source intact.
python3 - "$root" <<'PY'
from pathlib import Path
import sqlite3, sys
r=Path(sys.argv[1]); p=r/'com.muxui.fonu/var/fonu.db'
with sqlite3.connect(p) as db: db.execute("UPDATE test SET value='rollback-target'")
(r/'com.muxui.fonu/etc/fonu.env').write_text('FONU_ADMIN_PORT=19876\n')
s=(r/'test.sh').read_text()
needle='  verify_copy "$backup/old-$kind/" "${roots[new-$kind]}/"'
assert s.count(needle)==1
(r/'fail.sh').write_text(s.replace(needle,needle+'\n  [[ "$kind" != var ]]'))
PY
if bash "$root/fail.sh" --apply "$root/backups"; then echo "Injected migration failure accepted" >&2; exit 1; fi
python3 - "$root" <<'PY'
from pathlib import Path
import sqlite3, sys
r=Path(sys.argv[1]); new=r/'com.muxui.fonu'; old=r/'fonu'
with sqlite3.connect(new/'var/fonu.db') as db: assert db.execute('SELECT value FROM test').fetchone()==('rollback-target',)
with sqlite3.connect(old/'var/fonu.db') as db: assert db.execute('SELECT value FROM test').fetchone()==('fonu',)
assert (new/'etc/fonu.env').read_text()=='FONU_ADMIN_PORT=19876\n'
assert len(list((r/'backups').glob('*/MIGRATION_COMPLETE')))==1
PY
printf '%s\n' 'FONU_DATA_DIR=/external' >> "$root/fonu/etc/fonu.env"
if bash "$root/test.sh" --apply "$root/backups"; then echo "Custom data path accepted" >&2; exit 1; fi
echo "Offline identity migration fixture passed"
