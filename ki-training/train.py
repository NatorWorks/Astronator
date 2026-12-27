# SPDX-License-Identifier: GPL-3.0-only
# Copyright (C) 2026 Sascha Pape
import torch,sys,time,copy,math,os
from daten import Gen; from netz import Netz
task,mins=sys.argv[1],float(sys.argv[2]); B=10; torch.manual_seed(1)
class DS(torch.utils.data.IterableDataset):
    def __iter__(s):
        torch.set_num_threads(1); g=Gen(task,int(time.time())%100000,160,0,560)
        while True: yield g.batch(B)
va=Gen(task,777,192,560,600); va.R=None; VX,VY=va.batch(48)
net=Netz().to(memory_format=torch.channels_last); ck=f'{task}.pt'
if len(sys.argv)>3: net.load_state_dict(torch.load(sys.argv[3]))
ema=copy.deepcopy(net); opt=torch.optim.AdamW(net.parameters(),1e-3,weight_decay=1e-4,betas=(.9,.99))
psnr=lambda a,b:(-10*torch.log10(((a.clamp(0,1)-b)**2).mean((1,2,3))+1e-9)).mean().item()

with torch.no_grad(): print(task,'Start PSNR %.2f'%psnr(torch.cat([net(q) for q in VX.split(8)]),VY))
print('Parameter',sum(p.numel() for p in net.parameters()),'Eingang PSNR %.2f'%psnr(VX,VY),flush=True)
t0=time.time(); T=mins*60; i=0; al=0
for x,y in torch.utils.data.DataLoader(DS(),batch_size=None,num_workers=1,prefetch_factor=4):
    f=(time.time()-t0)/T
    if f>=1: break
    lr=float(os.environ.get('LR','1.2e-3'))*min(1,i/200+.02)*(.5+.5*math.cos(math.pi*f))+1e-6
    for g in opt.param_groups: g['lr']=lr
    x=x.contiguous(memory_format=torch.channels_last); o=net(x); d=o-y; l=torch.sqrt(d*d+1e-6).mean()
    gx=(d[...,1:]-d[...,:-1]).abs().mean()+(d[...,1:,:]-d[...,:-1,:]).abs().mean(); l=l+.3*gx
    if task=='sterne':
        w=((x-y).abs()>.02).float(); l=l+.5*(d.abs()*w).sum()/(w.sum()+1e3)
    opt.zero_grad(); l.backward(); torch.nn.utils.clip_grad_norm_(net.parameters(),1.); opt.step(); i+=1; al=.98*al+.02*l.item()
    with torch.no_grad():
        k=min(.999,i/(i+20)); 
        for a,b in zip(ema.parameters(),net.parameters()): a.lerp_(b,1-k)
    if i%500==0:
        with torch.no_grad(): p=psnr(torch.cat([ema(q) for q in VX.split(8)]),VY)
        print(f'{task} Schritt {i} {(time.time()-t0)/60:.1f} min Verlust {al:.5f} PSNR {p:.2f}',flush=True); torch.save(ema.state_dict(),ck)
with torch.no_grad(): p=psnr(torch.cat([ema(q) for q in VX.split(8)]),VY)
print(f'{task} FERTIG {i} PSNR {p:.2f}',flush=True); torch.save(ema.state_dict(),ck); os._exit(0)
