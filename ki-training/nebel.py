# SPDX-License-Identifier: GPL-3.0-only
# Copyright (C) 2026 Sascha Pape
import numpy as np,cv2,sys
from multiprocessing import Pool
N=640
fy=np.fft.fftfreq(N)[:,None];fx=np.fft.rfftfreq(N)[None];K=np.sqrt(fx*fx+fy*fy);K[0,0]=1
def fbm(r,b,lo=0):
    a=np.fft.rfft2(r.standard_normal((N,N)))*K**(-b/2); 
    if lo: a*=(K>lo)
    a[0,0]=0; v=np.fft.irfft2(a,(N,N)); return ((v-v.mean())/v.std()).astype(np.float32)
yy,xx=np.mgrid[0:N,0:N].astype(np.float32)
def warp(im,r,s): 
    b=r.uniform(3,4); return cv2.remap(im,xx+s*fbm(r,b),yy+s*fbm(r,b),cv2.INTER_LINEAR,borderMode=cv2.BORDER_REFLECT)
def comp(r):
    k=r.integers(0,5); b=r.uniform(2.5,3.7)
    if k<=1: v=np.exp(r.uniform(.6,1.5)*fbm(r,b))
    elif k==2: v=np.maximum(0,1-np.abs(fbm(r,b,r.choice([0,.004]))))**r.uniform(2,9)*np.exp(.6*fbm(r,3.2))
    elif k==3:
        cx,cy=r.uniform(.1,.9,2)*N; R=r.uniform(40,280); d=np.hypot(xx-cx,(yy-cy)*r.uniform(.6,1.6))+R*.25*fbm(r,3.5); w=R*r.uniform(.05,.4)
        v=(np.exp(-((d-R)/w)**2)+r.uniform(0,.5)*(d<R))*np.exp(r.uniform(.2,.8)*fbm(r,b))
    else: v=np.maximum(0,fbm(r,b)+r.uniform(-.5,1))**r.uniform(1,2.5)
    if r.random()<.6: v=warp(v,r,r.uniform(2,18))
    if r.random()<.5:
        cx,cy=r.uniform(0,1,2)*N; v=v*np.exp(-((xx-cx)**2+(yy-cy)**2)/(2*(r.uniform(.15,.7)*N)**2))
    return v/np.percentile(v,99.5)
def galaxy(r):
    cx,cy=r.uniform(0,N,2); Re=np.exp(r.uniform(np.log(4),np.log(110))); q=r.uniform(.2,1); t=r.uniform(0,np.pi); n=r.uniform(.8,3)
    dx,dy=xx-cx,yy-cy; u=np.cos(t)*dx+np.sin(t)*dy; v=(-np.sin(t)*dx+np.cos(t)*dy)/q; R=np.hypot(u,v)/Re+1e-3
    d=np.exp(-1.7*n*(R**(1/n)-1)); d/=d.max(); d=np.minimum(d,np.quantile(d,.9999))
    if Re>14 and r.random()<.7:
        a=np.arctan2(v,u); arm=np.cos(r.integers(1,4)*(a-r.uniform(1.5,4)*np.log(R+.1))+.7*fbm(r,3)); d=d*.5+np.exp(-R*.9)*np.clip(arm,0,1)**r.uniform(1,3)*r.uniform(.2,.9)*np.exp(.5*fbm(r,2.6))
        d*=np.exp(-r.uniform(0,1)*np.maximum(0,fbm(r,2.8)))
    return np.minimum(d/d.max()*r.uniform(1,4),1)
def one(seed):
    r=np.random.default_rng(seed); o=np.zeros((3,N,N),np.float32); m=r.random()
    if m<.82:
        for i in range(r.integers(1,4)):
            c=r.dirichlet(np.ones(3)*r.choice([.5,1.5,6])); c=c/c.max(); o+=comp(r)[None]*c[:,None,None]*r.uniform(.25,1)
        if r.random()<.6:
            dk=np.exp(-r.uniform(.3,2.5)*np.maximum(0,warp(fbm(r,r.uniform(2.6,3.4)),r,8)+r.uniform(-.8,.5))); o*=dk**np.array([1,1.15,1.35],np.float32)[:,None,None]
    if m>.72:
        for i in range(r.integers(1,14)):
            c=np.array([1,r.uniform(.7,1),r.uniform(.45,1.05)]); o+=galaxy(r)[None]*c[:,None,None]*np.exp(r.uniform(-3,0))
    if m>.97: o+=0
    o/=max(np.percentile(o,99.8),1e-6); return np.minimum(o,4).astype(np.float16)
if __name__=='__main__':
    n=int(sys.argv[1])
    with Pool(2) as p: a=np.stack(list(p.imap(one,range(n),chunksize=4)))
    np.save('nebel.npy',a); print(a.shape)
