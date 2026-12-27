# SPDX-License-Identifier: GPL-3.0-only
# Copyright (C) 2026 Sascha Pape
# echte Aufnahmen: Rauschfelder und Noise2Noise-Paare. Trainiert wird nur mit der unteren Bildhaelfte, geprueft mit der oberen.
# Aufruf: python3 echt.py Ordner   (registrierte, auf gleiche Helligkeit gebrachte Einzelbilder als FITS 32 Bit)
import sys
import numpy as np,cv2,glob
def rd(p):
    d=open(p,'rb').read(); h={}; i=0
    while True:
        c=d[i:i+80].decode('latin1'); i+=80
        if c[8:10]=='= ': h[c[:8].strip()]=c[10:].split('/')[0].strip()
        if c.startswith('END'): break
    i=-(-i//2880)*2880; s=[int(h[f'NAXIS{k}']) for k in range(int(h['NAXIS']),0,-1)]
    return np.frombuffer(d,'>f4',int(np.prod(s)),i).reshape(s).astype('f4')
R=np.stack([rd(f) for f in sorted(glob.glob(sys.argv[1]+'/*.fits'))]); N,_,H,W=R.shape; print(R.shape)
m=np.isfinite(R).all((0,1)); ys,xs=np.where(cv2.erode(m.astype(np.uint8),np.ones((25,25)))); y0,y1,x0,x1=ys.min(),ys.max(),xs.min(),xs.max(); 
while not m[y0:y1,x0:x1].all(): y0+=4;y1-=4;x0+=4;x1-=4
R=R[:,:,y0:y1,x0:x1]; S=np.median(R,0); lum=S.mean(0); bl=cv2.medianBlur(lum.astype('f4'),5); 
hp=lum-cv2.GaussianBlur(cv2.erode(cv2.dilate(cv2.erode(lum,np.ones((9,9))),np.ones((9,9))),None),(0,0),4); s=1.48*np.median(abs(hp-np.median(hp))); st=cv2.dilate((hp>np.median(hp)+7*s).astype(np.uint8),np.ones((9,9))); print('Bereich',R.shape,'Sternmaske',st.mean())
np.savez('echt.npz',R=R.astype(np.float32),stern=st)
sky=(~(cv2.dilate(st,np.ones((5,5)))>0))&(cv2.GaussianBlur(lum,(0,0),8)<np.percentile(lum,60)); D=[]; r=np.random.default_rng(1); hh=R.shape[2]//2
for i in range(N):
    for j in range(i+1,N):
        d=(R[i]-R[j])[:,hh:]; k=sky[hh:]
        d=np.stack([(c-cv2.GaussianBlur(c,(0,0),25)) for c in d]); sg=np.array([1.4826*np.median(abs(c[k]-np.median(c[k]))) for c in d]); d/=sg[:,None,None]
        g=np.stack([cv2.GaussianBlur(q,(0,0),.6) for q in r.standard_normal(d.shape).astype('f4')]); g/=g.std(); d=np.where(k[None],d,g); D.append(np.clip(d,-6,6).astype(np.float16))
D=np.stack(D); np.save('rauschfeld.npy',D); c=D[:,:, :,1:].astype('f4')*D[:,:,:,:-1].astype('f4'); print('Rauschfelder',D.shape,'Nachbarkorrelation',c.mean((0,2,3)).round(3),'Kanalkorrelation',(D[:,0].astype('f4')*D[:,1]).mean().round(3))
