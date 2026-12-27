# SPDX-License-Identifier: GPL-3.0-only
# Copyright (C) 2026 Sascha Pape
# Netz fuer den Himmelshintergrund: sieht das ganze Bild verkleinert auf 128x128 Punkte und liefert den Himmel ohne Nebel und Galaxien
# Aufruf: python3 hintergrund.py Minuten [vorhandenes.pt]
import os; ORDNER=os.path.dirname(os.path.abspath(__file__))
import sys,time,math,copy,numpy as np,cv2,torch
from netz import Netz
S=128; Y,X=np.mgrid[0:S,0:S].astype(np.float32)/(S-1)*2-1
def norm(x):  # muss zu kiHintergrund in graxi.go passen
    m=np.median(x,(1,2))[:,None,None]; s=1.4826*np.median(abs(x-m),(1,2))[:,None,None]; return m,np.maximum(s,1e-6)
hin=lambda x,m,s:np.clip(.35+.15*np.arcsinh((x-m)/s),0,1).astype(np.float32)
def klein():  # Nebel einmal auf 320x320 verkleinern, damit das Training nicht auf Daten wartet
    p=ORDNER+'/nebel320.npy'
    if not os.path.exists(p):
        a=np.load(ORDNER+'/nebel.npy',mmap_mode='r'); o=np.empty((len(a),3,320,320),np.float32)
        for i in range(len(a)): q=np.asarray(a[i],np.float32); o[i]=(q[:,::2,::2]+q[:,1::2,::2]+q[:,::2,1::2]+q[:,1::2,1::2])/4
        np.save(p,o)
    return np.load(p,mmap_mode='r')
class Gen:
    def __init__(g,seed,lo=0,hi=None): g.r=np.random.default_rng(seed); g.neb=klein()[lo:hi]
    def himmel(g):
        r=g.r; U=r.uniform; lu=lambda a,b:np.exp(U(np.log(a),np.log(b))); z=np.zeros((3,S,S),np.float32); f=lambda a:np.array([lu(1/a,a),1,lu(1/a,a)],np.float32)[:,None,None]
        A=lu(.02,1.2)
        if r.random()<.9: t=U(0,6.283); z+=A*U(.3,1)*(np.cos(t)*X+np.sin(t)*Y)*f(1.8)
        if r.random()<.6: t=U(0,6.283); u=np.cos(t)*X+np.sin(t)*Y; z+=A*U(-.7,.7)*u*u*f(1.6)
        for _ in range(r.integers(0,3)): # Lampen am Rand, Mond, Verstaerkerleuchten
            t=U(0,6.283); d=U(.9,2.2); q=np.hypot(X-d*np.cos(t),Y-d*np.sin(t)); z+=A*U(.4,2)*np.exp(-q/U(.3,1.3))*f(2)
        if r.random()<.6: q=(X-U(-.25,.25))**2+(Y-U(-.25,.25))**2; z+=A*U(-.6,.6)*(q+U(0,.5)*q*q)*f(1.15)
        if r.random()<.35: k=cv2.resize(r.standard_normal((4,4)).astype(np.float32),(S,S),interpolation=cv2.INTER_CUBIC); z+=A*U(.05,.35)*k*f(1.4)
        return z,A
    def one(g):
        r=g.r; U=r.uniform; lu=lambda a,b:np.exp(U(np.log(a),np.log(b))); bg,A=g.himmel(); x=bg.copy()
        if r.random()<.85:
            k=int(U(130,320)) if r.random()<.85 else int(U(60,130)); h=int(k*U(.62,1)); i=r.integers(len(g.neb)); y0,x0=r.integers(0,321-h),r.integers(0,321-k)
            c=g.neb[i,:,y0:y0+h,x0:x0+k]; c=np.stack([cv2.resize(q,(S,S),interpolation=cv2.INTER_AREA) for q in c]); c=np.rot90(c,r.integers(4),(1,2)); c=c[:,:,::-1] if r.random()<.5 else c
            c=c[r.permutation(3)] if r.random()<.3 else c
            if r.random()<.45: t,p=U(0,6.283),U(-.3,.7); q=np.cos(t)*X+np.sin(t)*Y; c=c*(1/(1+np.exp(-(q-p)*U(4,14))))   # Nebel nur auf einer Seite
            c=np.maximum(c-np.percentile(c[:,::3,::3],U(2,12),(1,2))[:,None,None],0); x+=c*lu(.05,30)*max(A,.1)
        n=lu(.002,.06)*max(A,.1); e=r.standard_normal((3,S,S)).astype(np.float32); x+=e*n
        for _ in range(int(lu(1,40))-1): j,i=r.integers(0,S,2); x[:,j,i]+=lu(.05,6)*A*np.array([U(.6,1.2),1,U(.6,1.2)])
        if r.random()<.2: q=r.integers(3); x=np.repeat(x[q:q+1],3,0); bg=np.repeat(bg[q:q+1],3,0)
        m,s=norm(x); return hin(x,m,s),hin(bg,m,s)
    def batch(g,n): q=[g.one() for _ in range(n)]; return torch.from_numpy(np.stack([a for a,_ in q])),torch.from_numpy(np.stack([b for _,b in q]))
if __name__=='__main__':
    B=16; mins=float(sys.argv[1]); torch.manual_seed(1); torch.set_num_threads(2)
    class DS(torch.utils.data.IterableDataset):
        def __iter__(s):
            torch.set_num_threads(1); g=Gen(int(time.time())%100000+77*torch.utils.data.get_worker_info().id,0,560)
            while True: yield g.batch(B)
    VX,VY=Gen(777,560,600).batch(96); net=Netz().to(memory_format=torch.channels_last)
    if len(sys.argv)>2: net.load_state_dict(torch.load(sys.argv[2]))
    ema=copy.deepcopy(net); opt=torch.optim.AdamW(net.parameters(),1e-3,weight_decay=1e-4,betas=(.9,.99)); t0=time.time(); T=mins*60; i=0
    pruef=lambda n:torch.cat([n(q) for q in VX.split(16)]).sub(VY).abs().mean().item()
    print('Start',(VX-VY).abs().mean().item(),flush=True)
    for x,y in torch.utils.data.DataLoader(DS(),batch_size=None,num_workers=2,prefetch_factor=3):
        f=(time.time()-t0)/T
        if f>=1: break
        for q in opt.param_groups: q['lr']=1.5e-3*min(1,i/200+.02)*(.5+.5*math.cos(math.pi*f))+1e-6
        d=net(x.contiguous(memory_format=torch.channels_last))-y; l=torch.sqrt(d*d+1e-6).mean()+2*torch.nn.functional.avg_pool2d(d,8).abs().mean()
        opt.zero_grad(); l.backward(); torch.nn.utils.clip_grad_norm_(net.parameters(),1.); opt.step(); i+=1
        with torch.no_grad():
            k=min(.999,i/(i+20))
            for a,b in zip(ema.parameters(),net.parameters()): a.lerp_(b,1-k)
            if i%250==0: print(f'Schritt {i} {(time.time()-t0)/60:.1f} min Fehler {pruef(ema):.5f}',flush=True); torch.save(ema.state_dict(),'hintergrund.pt')
    with torch.no_grad(): print('FERTIG',i,pruef(ema),flush=True)
    torch.save(ema.state_dict(),'hintergrund.pt'); os._exit(0)
