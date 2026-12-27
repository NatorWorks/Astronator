# SPDX-License-Identifier: GPL-3.0-only
# Copyright (C) 2026 Sascha Pape
# Pruefung an der oberen Haelfte der echten Aufnahmen (nicht im Training)
import torch,sys,numpy as np,cv2; from netz import Netz; from daten import mtf
z=np.load('echt.npz'); R=z['R'][:,:,:z['R'].shape[2]//2]; M=z['stern'][:R.shape[2]]>0; h,w=[v//16*16 for v in R.shape[2:]]; R=R[...,:h,:w]; M=M[:h,:w]
def lauf(ck):
    n=Netz(); n.load_state_dict(torch.load(ck)); o=[]
    for A in([0,2,4,6],[1,3,5,7],[0]):
        B=[i for i in range(8) if i not in A]; a=R[A].mean(0); b=R[B].mean(0); hp=a-np.stack([cv2.GaussianBlur(c,(0,0),2) for c in a]); sg=1.4826*np.median(abs(hp),(1,2))[:,None,None]; sk=np.median(a,(1,2))[:,None,None]
        c0=sk-12*sg; md=(sk-c0)/(1-c0); m=(.2-1)*md/((.4-1)*md-.2); x=mtf(m,(a-c0)/(1-c0)); y=mtf(m,(b-c0)/(1-c0))
        with torch.no_grad(): p=n(torch.from_numpy(x[None].astype('f4')))[0].numpy()
        e=lambda u:((u-y)**2)[:,~M].mean(); o.append((e(x)*1e6,e(p)*1e6))
    return o
for c in sys.argv[1:]: print(c,' '.join(f'{a:.1f}->{b:.1f}' for a,b in lauf(c)))
