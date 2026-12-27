# SPDX-License-Identifier: GPL-3.0-only
# Copyright (C) 2026 Sascha Pape
from pruef import *
def hp(q): return q-np.stack([cv2.GaussianBlur(c,(0,0),4) for c in q])
L=R.mean((0,1)); L=cv2.GaussianBlur(L,(0,0),10); him=(L<np.percentile(L,50))&~M; neb=(L>np.percentile(L,80))&~M
for ck in('v1/rauschen.pt','rauschen.pt'):
    n=Netz(); n.load_state_dict(torch.load(ck))
    for A in([0,2,4,6],[1]):
        B=[i for i in range(8) if i not in A]; a=R[A].mean(0); b=R[B].mean(0); s=1.4826*np.median(abs(hp(a)),(1,2))[:,None,None]; sk=np.median(a,(1,2))[:,None,None]; c0=sk-12*s; md=(sk-c0)/(1-c0); m=(.2-1)*md/((.4-1)*md-.2)
        x=mtf(m,(a-c0)/(1-c0)); y=mtf(m,(b-c0)/(1-c0))
        with torch.no_grad(): p=n(torch.from_numpy(x[None].astype('f4')))[0].numpy()
        for nm,k in(('Himmel',him),('Nebel',neb)):
            na,nb=len(A),len(B); d0=(hp(x-y)[:,k]**2).mean(); sig=d0/(1/na+1/nb); vorher=sig/na; nach=(hp(p-y)[:,k]**2).mean()-sig/nb
            print(ck,f'{na} Bild(er)',nm,f'Rauschen vorher {vorher**.5*1000:.1f} nachher {max(nach,0)**.5*1000:.1f} (Promille) -> {100*(1-(max(nach,0)/vorher)**.5):.0f} % entfernt')
