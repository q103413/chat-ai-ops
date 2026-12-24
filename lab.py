"""Operate this workstation's three Forrest VMware guests. No network discovery."""
import os
from pathlib import Path
import subprocess as sp
import sys
import time
import urllib.request

ROOT = Path(__file__).resolve().parent
os.chdir(ROOT)
VMRUN = Path('C:/Program Files (x86)/VMware/VMware Workstation/vmrun.exe')
KEYS = Path.home() / '.ssh' / 'forrest-lab'
LAB = ROOT / '.tools' / 'lab'


def node(i):
    assert i in (1, 2, 3)
    name = f'forrest-0{i}'
    return name, f'192.168.15.{30+i}', LAB/name/(name+'.vmx')


def manage(action):
    running = sp.check_output([VMRUN, '-T', 'ws', 'list']).decode(errors='replace').lower().splitlines()
    for i in (1,2,3):
        name,ip,path = node(i)
        if not path.is_file():
            raise RuntimeError(f'{name} not found')
        if action == 'up' and str(path).lower() not in running:
            if 'installer.iso' in path.read_text(encoding='utf8'):
                raise RuntimeError('Installation media still connected')
            sp.run([VMRUN,'-T','ws','start',path,'nogui'],check=True)
        print(name,ip)
    endpoint = 'http://127.0.0.1:17890'
    try:
        urllib.request.urlopen(endpoint+'/api/state',timeout=4).close()
    except OSError:
        if action != 'up':
            raise
        with open(ROOT/'.tools'/'app.log','ab') as log:
            p=sp.Popen([ROOT/'forrest.exe'],stdout=log,stderr=log,stdin=sp.DEVNULL,
                       creationflags=sp.CREATE_NO_WINDOW|sp.CREATE_NEW_PROCESS_GROUP)
        time.sleep(1)
        if p.poll() is not None:
            raise RuntimeError('Forrest failed to start. Check .tools/app.log')
        urllib.request.urlopen(endpoint+'/api/state',timeout=5).close()
    print(endpoint)


def login(i):
    name,ip,_=node(i)
    sp.run(['ssh','-F','NUL','-o','IdentitiesOnly=yes','-o','StrictHostKeyChecking=yes',
            '-o','UserKnownHostsFile='+str(KEYS/'known_hosts'),'-i',KEYS/name,'ops@'+ip],check=True)


def console(i):
    # Only reveal a single local console password on explicit interactive request.
    if not sys.stdout.isatty() or not sys.stdin.isatty():
        raise RuntimeError('Interactive terminal required')
    import ctypes as c
    class Blob(c.Structure):
        _fields_=[('size',c.c_ulong),('data',c.c_void_p)]
    name,_,_=node(i)
    if input(f'Type {name} to reveal its ops password on screen: ') != name:
        return
    b=bytes.fromhex((KEYS/(name+'.dpapi')).read_text())
    buf=c.create_string_buffer(b)
    out=Blob()
    src=Blob(len(b),c.addressof(buf))
    if not c.windll.crypt32.CryptUnprotectData(c.byref(src),None,None,None,None,1,c.byref(out)):
        raise c.WinError()
    try:
        print(c.string_at(out.data,out.size).decode('utf-16-le'))
    finally:
        c.windll.kernel32.LocalFree(c.c_void_p(out.data))


if __name__=='__main__':
    if len(sys.argv)==2 and sys.argv[1] in ('up','status'):
        manage(sys.argv[1])
    elif len(sys.argv)==3 and sys.argv[2] in ('1','2','3') and sys.argv[1] in ('ssh','password'):
        (login if sys.argv[1]=='ssh' else console)(int(sys.argv[2]))
    else:
        print('python lab.py up | status | ssh 1 | password 1')
