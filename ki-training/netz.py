# SPDX-License-Identifier: GPL-3.0-only
# Copyright (C) 2026 Sascha Pape
import torch,torch.nn as nn,torch.nn.functional as F
W=(32,64,96,128)
class RB(nn.Module):
    def __init__(s,c): super().__init__(); s.a=nn.Conv2d(c,c,3,padding=1); s.b=nn.Conv2d(c,c,3,padding=1); nn.init.zeros_(s.b.weight); nn.init.zeros_(s.b.bias)
    def forward(s,x): return x+s.b(F.relu(s.a(x)))
class Netz(nn.Module):
    def __init__(s):
        super().__init__(); a,b,c,d=W; C=lambda i,o,k=1:nn.Conv2d(i,o,k,padding=k//2)
        s.ein=C(12,a,3); s.e1=RB(a); s.d1=C(4*a,b); s.e2=RB(b); s.d2=C(4*b,c); s.e3=RB(c); s.d3=C(4*c,d); s.m1=RB(d); s.m2=RB(d)
        s.u3=C(d,4*c); s.f3=RB(c); s.u2=C(c,4*b); s.f2=RB(b); s.u1=C(b,4*a); s.f1=RB(a); s.aus=C(a,12,3); nn.init.zeros_(s.aus.weight); nn.init.zeros_(s.aus.bias)
    def forward(s,x):
        dn=lambda t:F.pixel_unshuffle(t,2); up=lambda t:F.pixel_shuffle(t,2)
        x1=s.e1(s.ein(dn(x))); x2=s.e2(s.d1(dn(x1))); x3=s.e3(s.d2(dn(x2))); y=s.m2(s.m1(s.d3(dn(x3))))
        y=s.f3(up(s.u3(y))+x3); y=s.f2(up(s.u2(y))+x2); y=s.f1(up(s.u1(y))+x1); return x+up(s.aus(y))
