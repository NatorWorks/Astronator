# SPDX-License-Identifier: GPL-3.0-only
# Copyright (C) 2026 Sascha Pape
import os; ORDNER=os.path.dirname(os.path.abspath(__file__))
import numpy as np,ctypes,cv2,torch
L=ctypes.CDLL(ORDNER+'/libstars.so'); fp=ctypes.POINTER(ctypes.c_float); P=lambda a:a.ctypes.data_as(fp)
def render(s,psf,S,eps):
    o=np.zeros((3,S,S),np.float32); s=np.ascontiguousarray(s,np.float32); psf=np.asarray(psf,np.float32); L.render(P(s),len(s),P(psf),S,S,P(o),ctypes.c_float(eps)); return o
def mtf(m,x): x=np.clip(x,0,1); return (m-1)*x/((2*m-1)*x-m)
class Gen:
    def __init__(g,task,seed,S=160,lo=0,hi=None):
        g.r=np.random.default_rng(seed); g.t=task; g.S=S; a=np.load(ORDNER+'/nebel.npy',mmap_mode='r'); g.neb=a[lo:hi]; import os; p=ORDNER+'/rauschfeld.npy'; g.rf=np.load(p,mmap_mode='r') if os.path.exists(p) else None; q=ORDNER+'/echt.npz'; g.R=None
        if task=='rauschen' and os.path.exists(q): z=np.load(q); h=z['R'].shape[2]//2; g.R=z['R'][:,:,h:]; g.M=z['stern'][h:]
    def crop(g):
        r=g.r; S=g.S; z=np.exp(r.uniform(np.log(.6),np.log(1.8))) if r.random()<.6 else 1.; k=int(S/z)+2; i=r.integers(len(g.neb)); y,x=r.integers(0,640-k,2)
        c=np.array(g.neb[i,:,y:y+k,x:x+k],np.float32)
        if z!=1: c=np.stack([cv2.resize(q,(S,S),interpolation=cv2.INTER_AREA if z<1 else cv2.INTER_CUBIC) for q in c])
        else: c=c[:,:S,:S]
        c=np.rot90(c,r.integers(4),(1,2)); c=c[:,:,::-1] if r.random()<.5 else c
        return np.maximum(c[r.permutation(3)],0).copy()
    def paar(g):  # Noise2Noise: Mittel einiger Bilder -> Mittel der uebrigen
        r=g.r; S=g.S; U=r.uniform; n=len(g.R); p=r.permutation(n); k=r.integers(1,5); y,x=r.integers(0,g.R.shape[2]-S),r.integers(0,g.R.shape[3]-S)
        a=g.R[p[:k],:,y:y+S,x:x+S].mean(0); b=g.R[p[k:],:,y:y+S,x:x+S].mean(0); w=1-g.M[y:y+S,x:x+S].astype(np.float32)
        hp=a-np.stack([cv2.GaussianBlur(c,(0,0),2) for c in a]); sg=1.4826*np.median(abs(hp),(1,2))[:,None,None]; sk=np.median(g.R[0],(1,2))[:,None,None]
        c0=sk-np.exp(U(np.log(4),np.log(30)))*sg; t=U(.08,.3); md=np.clip((sk-c0)/(1-c0),1e-7,.99); m=(t-1)*md/((2*t-1)*md-t); A=mtf(m,(a-c0)/(1-c0)); B=mtf(m,(b-c0)/(1-c0)); B=A*(1-w)+B*w
        q=r.integers(4); f=(lambda z:np.rot90(z,q,(1,2)).copy()); return f(A).astype(np.float32),f(B).astype(np.float32)
    def one(g):
        if g.R is not None and g.r.random()<.3: return g.paar()
        r=g.r; S=g.S; U=r.uniform; lu=lambda a,b:np.exp(U(np.log(a),np.log(b)))
        sky=lu(.001,.12); sig=sky*lu(.004,.25) if g.t!='schaerfen' else sky*lu(.0015,.04); sig=max(sig,2e-6)
        mono=r.random()<.22
        k0=lu(2.8,45); A=sig*lu(2,500); 
        if r.random()<.12: A=0
        A=min(A,.8); neb=g.crop()*A
        n=int(lu(3,260)*(S/160)**2) if r.random()<.95 else 0
        M=70; xy=U(-M,S+M,(int(n*((S+2*M)/S)**2),2)); k=len(xy)
        pk=sig*2*(1-r.random(k))**(-1/U(.55,1.1)); pk=np.minimum(pk,U(2,60)); T=U(-1,1,k)*U(.1,.55); col=np.stack([1+T,np.ones(k),1-T],1)*np.array([U(.25,1.4),1,U(.6,1.6)])
        F=lu(1.6,6.5) if r.random()<.93 else U(6,11); beta=U(2.3,6) if r.random()<.7 else 30.
        q=U(.75,1) if r.random()<.5 else U(.4,.9); hal=lu(2e-4,.02) if r.random()<.5 else 0; sp=r.choice([0,0,0,0,4,4,6])
        psf=[F,beta,q,U(0,3.1416),hal,F*U(5,16),sp,lu(.01,.15),U(0,3.1416),U(-.1,.1)]
        s=np.concatenate([xy,pk[:,None],col],1); eps=sig*.03
        st=render(s,psf,S,eps); sk=np.array([U(.6,1.3),1,U(.6,1.3)],np.float32)[:,None,None]*sky
        grad=(1+min(.3,.45*k0*sig/sky)*U(0,1)*.5*(np.linspace(-1,1,S,dtype=np.float32)*U(-1,1)+np.linspace(-1,1,S,dtype=np.float32)[:,None]*U(-1,1))); bg=sk*(1+(grad-1)*(r.random()<.5))
        if g.t=='schaerfen':
            f=U(.5,.68); F2=max(1.35,F*f); b1=np.sqrt(max(0,F*F-1.2))/2.3548; b2=np.sqrt(max(0,F2*F2-1.2))/2.3548
            n1=np.stack([cv2.GaussianBlur(c,(0,0),b1) for c in neb]) if b1>.2 else neb; n2=np.stack([cv2.GaussianBlur(c,(0,0),b2) for c in neb]) if b2>.2 else neb
            p2=list(psf); p2[0]=F2; p2[2]=1-(1-q)*.25; p2[9]*=.3; p2[4]*=.6; s2=s.copy(); s2[:,2]*=np.minimum((F*F*q)/(F2*F2*p2[2]),4)
            inp=bg+n1+st; tgt=bg+n2+render(s2,p2,S,eps)
        else:
            if U()<.5: neb=np.stack([cv2.GaussianBlur(c,(0,0),F/2.8) for c in neb])
            inp=bg+neb+st; tgt=bg+neb if g.t=='sterne' else inp
        ro=U(0,1); e=r.standard_normal((3,S,S)).astype(np.float32); echt=g.rf is not None and r.random()<.45; c=U(0,.95) if r.random()<.75 else 0
        if echt: # Rauschen aus echten Aufnahmen
            j=r.integers(len(g.rf)); y,x=r.integers(0,g.rf.shape[2]-S),r.integers(0,g.rf.shape[3]-S); e=np.array(g.rf[j,:,y:y+S,x:x+S],np.float32)
            e=e[:,::-1] if r.random()<.5 else e; e=e[:,:,::-1] if r.random()<.5 else e; e=e.copy()
            if r.random()<.5: e=.8*e+.6*r.standard_normal((3,S,S)).astype(np.float32)
        elif c>.25:
            e=np.stack([cv2.GaussianBlur(q,(0,0),c) for q in e]); e/=e.std()
        if not echt and r.random()<.3: e=.7*e+.7*e.mean(0)*1.3
        sd=lambda v:sig*np.sqrt(ro+(1-ro)*np.maximum(v,0)/bg)
        ni=np.minimum(inp,1)+e*sd(np.minimum(inp,1)); 
        nt=np.minimum(tgt,1)+(e*sd(np.minimum(tgt,1)) if g.t=='sterne' else 0)
        k=k0; c0=sk-k*sig; t=U(.06,.32); md=np.clip((sk-c0)/(1-c0),1e-7,.99); m=(t-1)*md/((2*t-1)*md-t)
        a=mtf(m,(ni-c0)/(1-c0)); b=mtf(m,(nt-c0)/(1-c0))
        if r.random()<.2: gm=U(.75,1.25); a=a**gm; b=b**gm
        if mono: i=r.integers(3); a=np.repeat(a[i:i+1],3,0); b=np.repeat(b[i:i+1],3,0)
        return a.astype(np.float32),b.astype(np.float32)
    def batch(g,n):
        q=[g.one() for _ in range(n)]; return torch.from_numpy(np.stack([a for a,_ in q])),torch.from_numpy(np.stack([b for _,b in q]))
if __name__=='__main__':
    import time
    R=[]
    for t in('rauschen','sterne','schaerfen'):
        g=Gen(t,3,192); t0=time.time(); a,b=g.batch(24); print(t,'ms je Kachel',(time.time()-t0)/24*1000,a.min().item(),a.max().item(),torch.isnan(a).any().item())
        for z in(a,b): R.append(np.concatenate([q.numpy().transpose(1,2,0) for q in z[:9]],1))
    cv2.imwrite('d.jpg',(np.concatenate(R)[...,::-1]*255).astype('u1'))
