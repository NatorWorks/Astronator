// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Sascha Pape
// gcc -O3 -march=native -ffast-math -shared -fPIC
#include <math.h>
#include <string.h>
// s: n x 6 (x,y,peak,r,g,b); psf: fwhm, beta(>20=gauss), q, theta, halo, halofwhm, spikes(0/4/6), spikeamp, spiketheta, chroma
void render(const float*s,int n,const float*p,int W,int H,float*out,float eps){
 for(int c=0;c<3;c++){
  float f=p[0]*(1+p[9]*(c-1)),beta=p[1],ct=cosf(p[3]),st=sinf(p[3]),q=p[2];
  int ga=beta>20; float a=ga? f/2.3548f : f/2/sqrtf(powf(2,1/beta)-1); float ia=1/(a*a),hf=p[5]/2,ih=1/(hf*hf);
  for(int i=0;i<n;i++){const float*t=s+i*6; float pk=t[2]*t[3+c]; if(pk<=eps)continue;
   float rr=pk/eps,R; R=ga? a*sqrtf(2*logf(rr)) : a*sqrtf(fmaxf(0,powf(rr,1/beta)-1));
   if(p[4]>0&&pk*p[4]>eps){float r2=hf*sqrtf(sqrtf(pk*p[4]/eps));if(r2>R)R=r2;} if(R>120)R=120; R+=1;
   int x0=(int)floorf(t[0]-R),x1=(int)ceilf(t[0]+R),y0=(int)floorf(t[1]-R),y1=(int)ceilf(t[1]+R);
   if(x0<0)x0=0;if(y0<0)y0=0;if(x1>W-1)x1=W-1;if(y1>H-1)y1=H-1;
   for(int y=y0;y<=y1;y++){float*o=out+(size_t)c*W*H+y*W;float dy=y-t[1];
    for(int x=x0;x<=x1;x++){float dx=x-t[0];float u=ct*dx+st*dy,v=(-st*dx+ct*dy)/q;float r2=(u*u+v*v)*ia;
     float g=ga?expf(-.5f*r2):expf(-beta*logf(1+r2));
     float d2=(dx*dx+dy*dy)*ih; if(p[4]>0)g+=p[4]/((1+d2)*(1+d2));
     float e=(1-(dx*dx+dy*dy)/(R*R))*2.5f; if(e<=0)continue; if(e<1)g*=e; o[x]+=pk*g;}}
   if(p[6]>0){int k=(int)p[6]/2;float L=f*3*sqrtf(sqrtf(pk*p[7]/eps)); if(L>140)L=140;
    for(int j=0;j<k;j++){float th=p[8]+j*3.14159265f/k,cx=cosf(th),sy=sinf(th);
     int X0=fmaxf(0,t[0]-L),X1=fminf(W-1,t[0]+L),Y0=fmaxf(0,t[1]-L),Y1=fminf(H-1,t[1]+L);
     for(int y=Y0;y<=Y1;y++)for(int x=X0;x<=X1;x++){float dx=x-t[0],dy=y-t[1];float al=fabsf(dx*cx+dy*sy),ac=-dx*sy+dy*cx;
      if(al>L)continue; out[(size_t)c*W*H+y*W+x]+=pk*p[7]*expf(-ac*ac/(.18f*f*f))*expf(-al*4/L);}}}
  }}}
