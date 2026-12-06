"""Create the icon assets from a 1024 px transparent rendering of icon.svg."""
from pathlib import Path
from PIL import Image
from struct import pack
import io,sys
im=Image.open(sys.argv[1]).convert('RGBA')
def png(w):
    b=io.BytesIO()
    im.resize((w,w),Image.Resampling.LANCZOS).save(b,format='PNG')
    return b.getvalue()
mac=b''.join(code+pack('>I',len(p)+8)+p for code,n in [
    (b'icp4',16),(b'icp5',32),(b'icp6',64),(b'ic07',128),(b'ic08',256),(b'ic09',512),(b'ic10',1024)] for p in [png(n)])
Path('Artwork/FolderFinder.icns').write_bytes(b'icns'+pack('>I',8+len(mac))+mac)
sizes=[16,24,32,48,64,128,256]
imgs=[png(n) for n in sizes]
grp=pack('<HHH',0,1,len(imgs))
ico=grp
for i,(n,p) in enumerate(zip(sizes,imgs),1):
    ent=pack('<BBBBHHI',n%256,n%256,0,0,1,32,len(p))
    grp+=ent+pack('<H',i)
    ico+=ent+pack('<I',6+16*len(imgs)+sum(len(x) for x in imgs[:i-1]))
Path('Artwork/FolderFinder.ico').write_bytes(ico+b''.join(imgs))

# Standard IMAGE_RESOURCE_DIRECTORY with one en-US language per icon.
resource=bytearray()
rel=[]
def reserve(n):
    x=len(resource);resource.extend(bytes(n));return x
def write(i,b):resource[i:i+len(b)]=b
def tree(nodes):
    at=reserve(16+8*len(nodes))
    write(at,pack('<IIHHHH',0,0,0,0,0,len(nodes)))
    for i,(k,d) in enumerate(nodes):
        if isinstance(d,list):
            ref=tree(d)|0x80000000
        else:
            ref=reserve(16)
            loc=reserve(len(d)+(4-len(d)%4)%4)
            write(loc,d);write(ref,pack('<IIII',loc,len(d),0,0));rel.append(ref)
        write(at+16+i*8,pack('<II',k,ref))
    return at
tree([(3,[(i,[(1033,p)]) for i,p in enumerate(imgs,1)]),(14,[(1,[(1033,grp)])])])
pointers=b''.join(pack('<IIH',r,0,3) for r in rel)
coff=pack('<HHIIIHH',0x8664,1,0,60+len(resource)+len(pointers),1,0,0)
sec=pack('<8sIIIIIIHHI',b'.rsrc',0,0,len(resource),60,60+len(resource),0,len(rel),0,0x40300040)
symbol=pack('<8sIhHBB',b'.rsrc',0,1,0,3,0)
Path('icon_windows_amd64.syso').write_bytes(coff+sec+resource+pointers+symbol+pack('<I',4))
