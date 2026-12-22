"""Pack a root-ready mobile site ZIP and separate Android ARM64 publisher kit. No repository uploads."""
import argparse
import hashlib
import json
import shutil
import zipfile
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
EDITION = '.'.join(json.loads((ROOT/'web/package.json').read_text())['version'].split('.')[:2])
SOURCES = '''docs/downloads.png README.md roto-mod-instructions.readme .firebaserc .gitignore firebase.json database.rules.json
functions/package.json functions/package-lock.json functions/index.js functions/policy.js functions/grant-buffer.js functions/test/policy.test.js
web/package.json web/package-lock.json web/build.mjs web/build-publisher.mjs web/serve.mjs web/page.html web/downloads.template.html
web/src/app.js web/src/account.js web/src/catalog.js web/src/dom.js web/test/catalog.test.mjs web/check/rules.mjs web/check/root.mjs web/check/board-browser.mjs web/public/downloads.html
web/public/public-config.js web/public/archive.css web/public/art/sigil.svg web/public/art/1989-transparent.svg web/public/art/1989-transparent.png
publisher.html publisher/app.mjs publisher/template.html publisher/START-HERE.txt
publisher/local/go.mod publisher/local/main.go publisher/local/server.go publisher/local/archive.go publisher/local/github.go
publisher/local/open_windows.go publisher/local/open_other.go publisher/local/open_android.go publisher/local/publisher_test.go publisher/local/publisher.html
compiler/go.mod compiler/main.go compiler/package.go compiler/package_test.go compiler/picker_windows.go compiler/picker_other.go
tools/compiler.py examples/field-clock/roto.json examples/field-clock/overlay/hud/clock.json ops/FIREBASE.md ops/pack.py'''.split()

def write_zip(path, files):
    with zipfile.ZipFile(path, 'w', allowZip64=False) as z:
        for name,p in sorted(files.items()):
            if not p.is_file() or p.is_symlink() or p.stat().st_size>16*1024**2: raise ValueError(f'Invalid release input: {p}')
            info = zipfile.ZipInfo(name, (1989,1,1,0,0,0)); info.create_system=3
            info.external_attr=(0o100700 if name=='1989-publisher' else 0o100644)<<16
            z.writestr(info,p.read_bytes(),compress_type=zipfile.ZIP_DEFLATED,compresslevel=9)

def sha(p):return hashlib.sha256(p.read_bytes()).hexdigest()

def main():
    ap=argparse.ArgumentParser(description=__doc__)
    for a in ['compiler','sample','helper','output']:ap.add_argument(a,type=Path)
    args=ap.parse_args();out=args.output.resolve();out.mkdir(parents=True,exist_ok=True)
    elf=args.helper.read_bytes()[:20]
    if elf[:6]!=b'\x7fELF\x02\x01' or elf[18:20]!=b'\xb7\x00':raise ValueError('Expected Android ARM64 ELF helper')
    with args.compiler.open('rb') as f:
        if f.read(2)!=b'MZ':raise ValueError('Not a Windows compiler executable')
        f.seek(0x3c);ofs=int.from_bytes(f.read(4),'little');f.seek(ofs)
        if f.read(6)!=b'PE\0\0\x64\x86':raise ValueError('Expected x64 compiler')
    with zipfile.ZipFile(args.sample) as z:
        m=json.loads(z.read('manifest.json'))
        if m['schema']!=1 or m['id']!='buffer.field-clock':raise ValueError('Bad sample')
        for r in m['files']:
            if hashlib.sha256(z.read(r['path'])).hexdigest()!=r['sha256']:raise ValueError('Bad sample digest')
    handout={'publisher.html':ROOT/'publisher.html','publisher.html.txt':ROOT/'publisher.html','START-HERE.txt':ROOT/'publisher/START-HERE.txt',
             '1989-transparent.svg':ROOT/'web/public/art/1989-transparent.svg','1989-transparent.png':ROOT/'web/public/art/1989-transparent.png'}
    for name,p in handout.items(): shutil.copyfile(p,out/name)
    kit='1989-publisher-android-arm64.zip'
    write_zip(out/kit,{'1989-publisher':args.helper,'publisher.html':ROOT/'publisher.html','START-HERE.txt':ROOT/'publisher/START-HERE.txt'})
    site=ROOT/'web/dist';payload={s:ROOT/s for s in SOURCES}
    for s in ['index.html','downloads.html','admin/index.html','app.js','archive.css','public-config.js','CNAME','.nojekyll','art/sigil.svg','art/1989-transparent.svg','art/1989-transparent.png']:
        payload[s]=site/s
    for p in (site/'assets').glob('*.js'):
        if not p.name.startswith(('account-','chunk-')):raise ValueError('Unexpected JS build output')
        payload['assets/'+p.name]=p
    payload.update({'field-clock.roto':args.sample,'roto-mod-compiler.exe':args.compiler,kit:out/kit})
    name=f'1989roto-{EDITION}.zip';write_zip(out/name,payload)
    # The ZIP is a repository tree, not a directory containing another site.
    with zipfile.ZipFile(out/name) as z:
        if z.testzip() is not None or z.read('index.html') != (ROOT/'index.html').read_bytes():
            raise ValueError('Site root does not match the tested build')
        if any(n.startswith(('dist/', 'root/', '1989roto/', '.git/', 'node_modules/')) for n in z.namelist()):
            raise ValueError('Unexpected wrapper or workspace data')
    names=[*handout,kit,name];(out/'SHA256SUMS.txt').write_text(''.join(f'{sha(out/n)}  {n}\n' for n in sorted(names)),encoding='ascii')
    print(f'{len(payload)} site files; {name} {sha(out/name)}; Android kit {sha(out/kit)}')

if __name__=='__main__':main()
