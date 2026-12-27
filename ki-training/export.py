# SPDX-License-Identifier: GPL-3.0-only
# Copyright (C) 2026 Sascha Pape
import os; ORDNER=os.path.dirname(os.path.abspath(__file__))
import torch,sys,numpy as np
from netz import Netz
N='ein e1 d1 e2 d2 e3 d3 m1 m2 u3 f3 u2 f2 u1 f1 aus'.split()
def export(task):
    n=Netz(); n.load_state_dict(torch.load(f'{task}.pt')); b=[]
    for k in N:
        m=getattr(n,k)
        for c in ([m] if hasattr(m,'weight') else [m.a,m.b]): b+=[c.weight.detach().numpy().ravel(),c.bias.detach().numpy().ravel()]
    a=np.concatenate(b).astype(np.float16); assert np.isfinite(a).all(); a.tofile(ORDNER+f'/../ki/{task}.bin'); return n
if __name__=='__main__':
    import os; os.makedirs(ORDNER+'/../ki',exist_ok=True)
    for t in sys.argv[1:]: export(t); print(t)
