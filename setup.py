import json, hashlib, pathlib, subprocess, zipfile
base=pathlib.Path('.tools')
base.mkdir(exist_ok=True)
def get(url,path):
    subprocess.run(['curl.exe','--proto','=https','--proto-redir','=https','-fsSL','--retry','2','--max-time','240',url,'-o',str(path)],check=True)
get('https://go.dev/dl/?mode=json',base/'versions.json')
item=next(f for v in json.loads((base/'versions.json').read_text()) if v['stable'] for f in v['files'] if f['filename'].endswith('windows-amd64.zip'))
archive=base/item['filename']
print(archive,flush=True)
get('https://go.dev/dl/'+archive.name,archive)
if hashlib.sha256(archive.read_bytes()).hexdigest()!=item['sha256']: raise ValueError('checksum mismatch')
with zipfile.ZipFile(archive) as z:z.extractall(base/item['version'])
(base/'version.txt').write_text(item['version']+'\n')
