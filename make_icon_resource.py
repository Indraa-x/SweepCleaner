# Generate a single-section AMD64 COFF resource object for Go's Windows linker.
import struct as s
from pathlib import Path
P=s.pack
ico=Path('SweepCleaner.ico').read_bytes()
reserved,kind,n=s.unpack_from('<HHH',ico)
assert (reserved,kind)==(0,1)
images=[]; group=bytearray(P('<HHH',0,1,n))
for i in range(n):
    w,h,c,r,planes,bpp,length,offset=s.unpack_from('<BBBBHHII',ico,6+16*i)
    images.append(ico[offset:offset+length])
    group+=P('<BBBBHHIH',w,h,c,r,planes,bpp,length,i+1)
resources={3:{i+1:data for i,data in enumerate(images)},14:{101:bytes(group)}}
b=bytearray(); rel=[]; leaves=[]
def reserve(n):
    pos=len(b); b.extend(bytes(n)); return pos
def directory(entries):
    pos=reserve(16+8*len(entries)); s.pack_into('<IIHHHH',b,pos,0,0,0,0,0,len(entries)); return pos
def entry(pos,i,id,offset,sub):
    s.pack_into('<II',b,pos+16+8*i,id,offset|(0x80000000 if sub else 0))
root=directory(resources)
for i,(typ,items) in enumerate(sorted(resources.items())):
    t=directory(items); entry(root,i,typ,t,True)
    for j,(id,data) in enumerate(sorted(items.items())):
        l=directory([1033]); entry(t,j,id,l,True)
        d=reserve(16); entry(l,0,1033,d,False); leaves.append((d,data))
for d,data in leaves:
    reserve((-len(b))%4); off=len(b); b.extend(data)
    s.pack_into('<IIII',b,d,off,len(data),0,0); rel.append(P('<IIH',d,0,3))
reserve((-len(b))%4)
raw=60; reloc=raw+len(b); sym=reloc+10*len(rel)
header=P('<HHIIIHH',0x8664,1,0,sym,1,0,0)
section=P('<8sIIIIIIHHI',b'.rsrc',0,0,len(b),raw,reloc,0,len(rel),0,0x40000040)
symbol=P('<8sIhHBB',b'.rsrc',0,1,0,3,0)
Path('icon_windows_amd64.syso').write_bytes(header+section+b+b''.join(rel)+symbol+P('<I',4))
