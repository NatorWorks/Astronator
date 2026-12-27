// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Sascha Pape

'use strict';
const $=s=>document.querySelector(s);
/* ---------- Sprache ---------- */
let LG=(navigator.language||'de').toLowerCase().startsWith('de')?'de':'en';
const trC=new Map();
function tr(s){if(LG==='de'||typeof s!=='string'||!s||!/[A-Za-zÄÖÜäöü]/.test(s))return s;let r=trC.get(s);if(r!==undefined)return r;r=trX(s);if(trC.size>4000)trC.clear();trC.set(s,r);return r}
function trX(s){const m=s.match(/^(\s*)([\s\S]*?)(\s*)$/);if(m[1]||m[3])return m[1]+tr(m[2])+m[3];if(s in EN)return EN[s];for(const[re,o]of ENP){const q=s.match(re);if(q){let i=1;return o.replace(/§/g,()=>tr(q[i++]))}}if(window.OHNE)OHNE.add(s);return s}
const roh=new WeakMap();   // deutsche Vorlage fester Texte
function trDOM(w){const t=document.createTreeWalker(w,5),o=[w];while(t.nextNode())o.push(t.currentNode);for(const n of o){if(n.nodeType===3){if(!n.data.trim())continue;if(!roh.has(n))roh.set(n,n.data);n.data=tr(roh.get(n))}else for(const a of['title','aria-label'])if(n.hasAttribute(a)){const k=roh.get(n)||{};if(!(a in k)){k[a]=n.getAttribute(a);roh.set(n,k)}n.setAttribute(a,tr(k[a]))}}}
const TXT=new Set(['title','aria-label','placeholder']);
function el(t,a={},...k){const e=document.createElement(t);for(const[n,v]of Object.entries(a)){if(v==null||v===false)continue;if(n.startsWith('on'))e.addEventListener(n.slice(2),v);else if(n==='cls')e.className=v;else{const w=TXT.has(n)&&!a.roh?tr(v):v;if(n==='roh')continue;if(n in e&&n!=='list')e[n]=w;else e.setAttribute(n,w)}}for(const c of k.flat())if(c!=null&&c!==false)e.append(a.roh?c:tr(c));return e}
let S=null,step='files',sel=new Set(),anchor=null,src='doc',frameID=0,sortK='',sortD=1;
let V={x:0,y:0,z:0,W:0,H:0,key:''},mode='',rects=[],combo=[],lastErr='',dirs={img:'',out:''};
const ST0={auto:true,str:.2,blk:0,sat:0,con:0,link:false,mth:'mtf'};let ST={...ST0};
const de=(n,d=1)=>Number(n).toLocaleString(LG==='de'?'de-DE':'en-GB',{minimumFractionDigits:d,maximumFractionDigits:d});
const base=p=>p.split(/[\\/]/).pop();const join=(d,n)=>d.endsWith(S.Sep)?d+n:d+S.Sep+n;

let tT;function toast(m){const t=$('#toast');t.textContent=tr(m);t.classList.add('show');clearTimeout(tT);tT=setTimeout(()=>t.classList.remove('show'),6000)}
async function api(p,b){try{const r=await fetch('/api/'+p,b===undefined?{}:{method:'POST',body:JSON.stringify(b)});if(!r.ok){const m=(await r.text()).trim();if(r.status===409&&m==='exists')return{exists:true};toast(m);return null}return await r.json()}catch(e){toast('Das Programm antwortet nicht mehr.');return null}}
const stretchArg=()=>({Set:true,Auto:ST.auto,Strength:ST.str,Black:ST.blk,Sat:ST.sat,Contrast:ST.con,Linked:ST.link,Method:ST.mth});

/* ---------- Schritte ---------- */
const STEPS=[['files','Dateien'],['calib','Kalibrieren'],['reg','Registrieren'],['norm','Normalisieren'],['stack','Stapeln'],['combine','Kanäle'],['edit','Bearbeiten'],['save','Speichern']];
const L=()=>S.Frames?S.Frames.filter(f=>f.Type==='light'):[];
function done(k){const l=L().filter(f=>f.On);return{files:l.length>0,calib:l.length>0&&l.some(f=>f.Stars||f.FWHM),reg:l.some(f=>f.Reg==='ok'||f.Reg==='ref'),norm:!!(S.Results&&S.Results.length),stack:!!(S.Results&&S.Results.length)}[k]}
function geh(k){step=k;setMode('');drawSteps();drawPanel();$('#panel').scrollTop=0}
let stepSig='';
function drawSteps(){const sg=step+LG+STEPS.map(([k])=>done(k)?1:0).join('');if(sg===stepSig)return;stepSig=sg;const j=STEPS.findIndex(q=>q[0]===step),K=(i,t,c)=>i<0||i>=STEPS.length?el('button',{disabled:true,style:'visibility:hidden'},'–'):el('button',{cls:c,onclick:()=>geh(STEPS[i][0])},t[0]+tr(STEPS[i][1])+t[1]);$('#pnav').replaceChildren(K(j-1,['‹ ',''],''),K(j+1,['',' ›'],'primary'));const n=$('#steps');n.replaceChildren(...STEPS.map(([k,t],i)=>el('button',{cls:(k===step?'act ':'')+(done(k)?'done':''),title:t,onclick:()=>geh(k)},el('i',{},String(i+1)),el('span',{},t))))}

let setT;function setS(k,v){S.Set[k]=v;clearTimeout(setT);setT=setTimeout(async()=>{const r=await api('settings',S.Set);if(r)S.Set=r},150)}
async function flush(){if(setT){clearTimeout(setT);setT=null;await api('settings',S.Set)}}
function fSel(k,t,o,h,after){return el('label',{cls:'fld'},el('span',{},t),el('select',{onchange:e=>{setS(k,e.target.value);after&&drawPanel()}},o.map(([v,n])=>el('option',{value:v,selected:S.Set[k]===v},n))),h&&el('small',{},h))}
function fRng(k,t,a,b,st,d,u,h){const m=el('em',{},de(S.Set[k],d)+u);return el('label',{cls:'fld'},el('span',{},t,m),el('input',{type:'range',min:a,max:b,step:st,value:S.Set[k],oninput:e=>{m.textContent=de(e.target.value,d)+u;setS(k,+e.target.value)}}),h&&el('small',{},h))}
function fChk(k,t,h,after){return el('div',{cls:'fld'},el('label',{cls:'chk'},el('input',{type:'checkbox',checked:S.Set[k],onchange:e=>{setS(k,e.target.checked);after&&drawPanel()}}),t),h&&el('small',{},h))}
async function run(to){await flush();lastErr='';if(await api('run',{To:to})&&to==='integrate')src='doc'}
const go=(t,to)=>el('button',{cls:'primary go job',onclick:()=>run(to)},t);

const P={
files(){const add=(t,n)=>el('button',{cls:'job',onclick:()=>addFiles(t)},n);
 return[el('h2',{},'Dateien'),el('p',{},'RAW (CR2, CR3, NEF, ARW, RAF, DNG …), FITS, TIFF, PNG und JPEG. Nur Lights sind Pflicht.'),
 el('div',{cls:'adds'},add('light','Lights'),add('dark','Darks'),add('flat','Flats'),add('bias','Bias / Offset'),add('darkflat','Dark-Flats'),add('auto','Ordner erkennen')),
 el('p',{},'Du kannst Dateien und Ordner auch einfach in das Fenster ziehen.'),el('p',{},'„Ordner erkennen“ sortiert nach Ordner- und Dateinamen sowie FITS-Angaben.'),
 el('label',{cls:'fld'},el('span',{},'Session für neue Dateien'),el('input',{type:'number',id:'sess',min:0,max:99,value:sess,onchange:e=>sess=Math.max(0,+e.target.value||0)}),el('small',{},'0 = gilt für alle. Bei mehreren Nächten bekommen Lights und ihre Flats dieselbe Nummer.')),
 el('div',{cls:'fld'},el('span',{},'Ausgabeordner'),el('div',{cls:'path'},el('input',{type:'text',value:S.Set.OutDir,onchange:e=>setS('OutDir',e.target.value.trim())}),el('button',{onclick:async()=>{const d=await fileDlg({mode:'dir',title:'Ausgabeordner wählen',dir:S.Set.OutDir});if(d){setS('OutDir',d);drawPanel()}}},'Wählen'))),
 fRng('MemGB','Arbeitsspeicher',1,32,1,0,' GB','Mehr Speicher rechnet schneller. Höchstens etwa die Hälfte des eingebauten RAM einstellen.'),
 fSel('GPU','KI rechnet auf',[['auto','Grafikkarte, wenn sie schneller ist'],['aus','Nur Prozessor']],S.GPU?S.GPU.startsWith('–')?'Grafikkarte wird nicht benutzt: '+S.GPU.slice(2):'Gefunden: '+S.GPU:'Grafikkarte wird gesucht …')]},
calib(){return[el('h2',{},'Kalibrieren'),el('p',{},'Zieht Dark oder Bias ab, teilt durch das Flat, entfernt Hotpixel und misst die Sterne.'),
 fSel('Bayer','Farbmuster der Kamera',[['auto','Automatisch'],['RGGB','RGGB'],['BGGR','BGGR'],['GRBG','GRBG'],['GBRG','GBRG'],['mono','Monochrom']],'Nur ändern, wenn die Farben falsch sind.'),
 fSel('Debayer','Farbinterpolation',[['hq','Hohe Qualität'],['bilinear','Bilinear'],['hoo','Hα und OIII als Farbbild (Dualband-Filter)'],['ha','Nur Hα herausziehen'],['oiii','Nur OIII herausziehen']]),
 fChk('DarkOpt','Darks automatisch anpassen','Für Darks mit anderer Temperatur oder Belichtung. Braucht zusätzlich Bias-Bilder.'),
 fChk('Cosmetic','Einzelne Hotpixel in Lights entfernen'),fRng('HotK','Hotpixel-Schwelle im Dark',3,30,1,0,' σ'),fChk('SaveMasters','Master-Bilder im Ausgabeordner speichern'),
 el('h3',{},'Sternmessung'),fRng('StarK','Erkennungsschwelle',2,50,1,0,' σ','Kleiner findet mehr und schwächere Sterne.'),fRng('MaxStars','Höchstzahl Sterne',100,3000,100,0,''),go('Kalibrieren und messen','calibrate')]},
reg(){const c=S.Set.RegMode==='comet',ref=S.Frames&&S.Frames.find(f=>f.ID===S.Set.RefID);
 return[el('h2',{},'Registrieren'),el('p',{},'Richtet alle Lights an den Sternen aus, auch gedreht, nach Meridian-Flip oder als Mosaik.'),
 fSel('RegMode','Ausrichten nach',[['stars','Sternen'],['comet','Komet'],['none','Gar nicht (Strichspuren)']],null,true),
 c&&el('div',{cls:'fld'},el('p',{},'Markiere den Kometenkern in mindestens zwei Lights, am besten im ersten und letzten. Markiert: '+L().filter(f=>f.Mark).length),el('button',{cls:mode==='comet'?'on':'',onclick:()=>{if(!frameID){toast('Wähle zuerst ein Light in der Tabelle.');return}src='frame';setMode(mode==='comet'?'':'comet');showFrame(frameID);drawPanel()}},'Komet markieren')),
 S.Set.RegMode!=='none'&&fSel('Model','Abbildungsmodell',[['auto','Automatisch (empfohlen)'],['sim','Verschieben, drehen, skalieren'],['aff','Affin'],['hom','Projektiv'],['p2','Verzeichnung 2. Ordnung'],['p3','Verzeichnung 3. Ordnung']],'Verzeichnung hilft bei Weitwinkel und Objektiven.'),
 el('div',{cls:'fld'},el('span',{},'Referenzbild'),el('div',{cls:'path'},el('input',{type:'text',readOnly:true,value:ref?base(ref.Path):'Automatisch (bestes Bild)'}),ref&&el('button',{onclick:()=>api('frames',{IDs:[],Action:'noref'})},'Auto')),el('small',{},'Ein anderes Bild in der Tabelle auswählen und „Als Referenz“ klicken.')),
 fRng('KeepPct','Beste Bilder verwenden',10,100,5,0,' %','Sortiert nach Qualität aus Schärfe, Sternzahl, Rundheit und Rauschen.'),
 fChk('Clouds','Bewölkte Bilder auslassen','Erkennt Wolken und Dunst an der Helligkeit der Sterne und des Nebels.'),
 fSel('Canvas','Bildfeld',[['ref','Wie Referenzbild'],['union','Alles (Mosaik)'],['inter','Nur gemeinsamer Bereich']]),go('Registrieren','register')]},
norm(){return[el('h2',{},'Normalisieren'),el('p',{},'Gleicht Transparenz und Himmelshelligkeit der Einzelbilder an, bevor sie gemittelt werden.'),
 fSel('Norm','Verfahren',[['full','Transparenz und Hintergrund'],['add','Nur Hintergrund'],['none','Aus']]),
 fSel('LNCs','Örtliche Korrektur',[['0','Aus'],['1','1. Ordnung (Verlauf)'],['2','2. Ordnung'],['3','3. Ordnung'],['4','4. Ordnung']],'Gleicht wandernde Lichtverschmutzung und Nahtstellen in Mosaiken aus.'),
 S.Set.LNC>0&&fRng('LNCIter','Durchgänge',1,8,1,0,''),
 fRng('Feather','Weiche Bildkanten',0,30,1,0,' %','Blendet Ränder ineinander, damit keine Kanten sichtbar bleiben. Für Mosaike 10 bis 20 %.')]},
stack(){const d=S.Set.Drizzle,mm=S.Set.Combine==='max'||S.Set.Combine==='min';return[el('h2',{},'Stapeln'),
 fSel('Combine','Zusammenrechnen',[['mean','Gewichteter Mittelwert'],['median','Median'],['max','Maximum (Strichspuren)'],['min','Minimum']],null,true),
 !mm&&fSel('Weight','Gewichtung',[['quality','Qualität (Rauschen und Schärfe)'],['noise','Rauschen'],['fwhm','Schärfe'],['stars','Sternzahl'],['equal','Alle gleich']]),
 !mm&&fSel('Reject','Ausreißer entfernen',[['auto','Automatisch'],['mad','MAD (wenige Bilder)'],['sigma','Sigma-Clipping'],['winsor','Winsorisiertes Sigma-Clipping'],['linfit','Lineare Anpassung (viele Bilder)'],['none','Aus']],'Entfernt Satelliten, Flugzeuge und kosmische Strahlung.',true),
 !mm&&S.Set.Reject!=='none'&&[fRng('KLow','Schwelle dunkel',1,8,.1,1,' σ'),fRng('KHigh','Schwelle hell',1,8,.1,1,' σ'),fRng('Iter','Durchgänge',1,10,1,0,'')],
 el('h3',{},'Auflösung'),fChk('Drizzle','Drizzle','Rechnet bei Farbkameras ohne Farbinterpolation. Braucht viele, leicht versetzte Bilder (Dithering).',true),
 fRng('Scale','Skalierung',.5,3,.25,2,'×'),d?fRng('Pixfrac','Tropfengröße',.3,1,.05,2,''):fSel('Interp','Interpolation',[['lanczos','Lanczos-3'],['cubic','Bikubisch'],['linear','Bilinear'],['nearest','Nächster Pixel']]),
 fChk('HDR','Belichtungsreihe (HDR)','Ausgebrannte Stellen kommen aus den kürzer belichteten Lights.'),
 el('h3',{},'Ergebnisse'),fChk('SplitFilter','Filter getrennt stapeln','Jeder Filter ergibt ein eigenes, deckungsgleiches Bild.'),fChk('SplitSess','Sessions getrennt stapeln'),fChk('Maps','Karten speichern','Zeigt, wo Werte ausgeschlossen wurden und wie viele Bilder jeden Punkt abdecken.'),go('Stapeln','integrate'),
 el('button',{cls:'go',onclick:async()=>{await api('defaults',{});await refresh();drawPanel()}},'Alle Einstellungen zurücksetzen'),
 S.Results&&S.Results.length?[el('h3',{},'Fertige Stapel'),S.Results.slice().reverse().map(r=>el('button',{roh:1,cls:'res job',title:r.Path,onclick:()=>openDoc(r.Path)},r.Name))]:null]},
combine(){const R=[['R','Rot'],['G','Grün'],['B','Blau'],['GB','Grün+Blau'],['L','Luminanz'],['RGB','Farbe']];
 return[el('h2',{},'Kanäle kombinieren'),el('p',{},'Setzt Mono- oder Schmalbandstapel zu einem Farbbild zusammen und richtet sie dabei aneinander aus. HOO: Hα auf Rot, OIII auf Grün+Blau.'),
 combo.map((c,i)=>el('div',{cls:'combo'},el('span',{roh:1,title:c.p},base(c.p)),el('select',{onchange:e=>c.r=e.target.value},R.map(([v,n])=>el('option',{value:v,selected:c.r===v},n))),el('input',{type:'number',min:.1,max:10,step:.1,value:c.w||1,title:'Stärke','aria-label':'Stärke',onchange:e=>c.w=Math.min(10,Math.max(.1,+e.target.value||1))}),el('button',{title:'Entfernen',onclick:()=>{combo.splice(i,1);drawPanel()}},'×'))),
 el('div',{cls:'row'},el('button',{onclick:async()=>{const f=await fileDlg({mode:'multi',title:'Stapel auswählen',dir:S.Set.OutDir});if(f){for(const p of f)combo.push({p,r:guessRole(p)});drawPanel()}}},'Dateien wählen'),S.Results&&S.Results.length?el('button',{onclick:()=>{for(const r of S.Results)if(!combo.some(c=>c.p===r.Path))combo.push({p:r.Path,r:guessRole(r.Path)});drawPanel()}},'Alle Stapel'):null),
 combo.length>1&&el('div',{cls:'fld'},el('span',{},'Zuordnung nach Dateinamen'),el('div',{cls:'row'},[['HOO','HOO'],['SHO','SHO (Hubble)'],['HSO','HSO'],['RGB','(L)RGB']].map(([k,n])=>el('button',{onclick:()=>preset(k)},n)))),
 combo.length>1&&el('div',{cls:'fld'},el('label',{cls:'chk'},el('input',{type:'checkbox',checked:cMatch,onchange:e=>cMatch=e.target.checked}),'Signalstärke angleichen'),el('small',{},'Hebt schwache Kanäle wie OIII und SII auf die Stärke von Hα.')),
 el('button',{cls:'primary go job',disabled:!combo.length,onclick:async()=>{if(await api('tool',{Op:'combine',Files:combo.map(c=>c.p),Channels:combo.map(c=>c.r),Weights:combo.map(c=>c.w||1),N:{match:cMatch?1:0}}))src='doc'}},'Farbbild erstellen')]},
edit(){if(!S.Doc)return[el('h2',{},'Bearbeiten'),el('p',{},'Stapel zuerst deine Lights oder öffne ein vorhandenes Bild.'),el('button',{cls:'go job',onclick:pickDoc},'Bild öffnen')];
 const c=S.Doc.C===3;
 return[el('h2',{},'Bearbeiten'),el('p',{},'Jeder Schritt lässt sich rückgängig machen.'),el('button',{cls:'job',onclick:pickDoc},'Anderes Bild öffnen'),el('div',{style:'height:12px'}),
 el('div',{cls:'ki'},el('h3',{},'Astro-KI'),el('p',{},'Selbst trainierte Netze, rechnen nur auf deinem Computer.'),
  el('button',{cls:'primary go job',style:'margin:2px 0 6px',onclick:async()=>{src='doc';const lin=S.Doc.Linear;if(await api('tool',{Op:'kiauto',N:{},Rects:rects}))pend={id:'kiauto',after:()=>{if(lin){ST={...ST0,auto:false};syncStretch()}}}}},'Bild automatisch entwickeln'),
  el('p',{},'Untersucht das Bild und erledigt Hintergrund, Farbe, Entrauschen, Schärfen, Sterne und Strecken in einem Schritt.'),
  tool('kirausch','Entrauschen',[sl('amount','Helligkeit',.9,0,1,.05,2),c&&sl('color','Farbe',1,0,1,.05,2)]),
  tool('kischarf','Schärfen',[op('ziel','Was',[['','Alles'],['sterne','Nur Sterne'],['nebel','Nur Nebel und Galaxien']]),sl('amount','Stärke',.8,0,1.5,.05,2)],[el('p',{},'Macht Sterne feiner und runder und holt Nebeldetails heraus. Am besten nach dem Entrauschen.')]),
  tool('kisterne','Sterne trennen',[op('mode','Art',[['weg','Sterne entfernen'],['nur','Nur Sterne behalten'],['klein','Sterne verkleinern']]),sl('amount','Stärke beim Verkleinern',.5,0,1,.05,2)])),
 el('h3',{},'Von Hand'),el('p',{},'Am besten in dieser Reihenfolge.'),tool('crop','Zuschneiden',[],[rectBtn('Ausschnitt aufziehen')]),
 bgTool(),
 tool('banding','Streifen entfernen',[sl('amount','Stärke',1,0,1,.05,2),op('dir','Richtung',[['h','Waagerecht'],['v','Senkrecht']])],[el('p',{},'Entfernt zeilenweises Streifenrauschen, wie es bei manchen DSLRs auftritt.')]),
 c&&tool('neutral','Hintergrund neutralisieren'),c&&tool('starcolor','Sternfarben kalibrieren',[],[el('p',{},'Stellt den Weißabgleich so ein, dass das mittlere Sternlicht weiß ist.')]),
 c&&tool('scnr','Grünstich entfernen',[sl('amount','Stärke',.8,0,1,.05,2)]),
 tool('kerne','Sternkerne reparieren',[],[el('p',{},'Füllt dunkle Löcher in hellen Sternen wieder auf, auch in fertigen Bildern.')]),
 tool('deconv','Dekonvolution',[sl('iter','Durchgänge',15,1,60,1,0),sl('fwhm','Sterndurchmesser (0 = messen)',0,0,10,.1,1)],[el('p',{},'Schärft das lineare Bild. Vor dem Strecken anwenden.')]),
 tool('denoise','Entrauschen',[sl('amount','Helligkeit',1,0,3,.05,2),c&&sl('color','Farbe',1.5,0,4,.05,2),sl('levels','Strukturgrößen',4,1,6,1,0)]),
 tool('stretch','Strecken übernehmen',[],[el('p',{},'Rechnet die Streckung der Leiste unter dem Bild fest ein.')],()=>{ST={...ST0,auto:false};syncStretch()}),
 tool('levels','Tonwerte',[sl('black','Schwarz',0,0,.5,.01,2),sl('mid','Mitten',1,.3,3,.05,2),sl('white','Weiß',1,.3,1,.01,2)],[el('p',{},'Für das gestreckte Bild.')]),
 tool('local','Lokaler Kontrast',[sl('amount','Stärke',.6,0,2,.05,2),sl('size','Strukturgröße',4,1,15,.5,1),sl('core','Helle Kerne zurückholen',0,0,1,.05,2)],[el('p',{},'Betont Strukturen in Nebeln und Galaxien, ohne den Himmel anzuheben.')]),
 tool('sharpen','Schärfen',[sl('radius','Radius',1.5,.5,6,.1,1),sl('amount','Stärke',.8,0,3,.05,2)]),
 tool('stars','Sterne verkleinern',[sl('radius','Radius',2,1,10,1,0),sl('amount','Stärke',.5,0,1,.05,2),op('remove','Art',[['0','Verkleinern'],['1','Weitgehend entfernen'],['2','Nur Sterne behalten']])]),
 c&&tool('hsl','Farbbereich ändern',[op('hue','Farbe',[['0','Rot (Hα)'],['30','Orange'],['60','Gelb'],['120','Grün'],['180','Türkis (OIII)'],['220','Blau'],['300','Magenta']],1),sl('width','Breite',80,20,360,10,0),sl('shift','Farbton verschieben',0,-90,90,1,0),sl('sat','Sättigung',.3,-1,3,.05,2),sl('lum','Helligkeit',0,-.8,1,.05,2)]),
 tool('blend','Bild einrechnen',[op('mode','Art',[['max','Aufhellen'],['add','Addieren'],['screen','Negativ multiplizieren'],['mean','Überblenden']]),sl('amount','Stärke',1,0,2,.05,2)],[el('p',{},'Zum Beispiel Sterne in einen Kometenstapel oder Hα in ein Farbbild. Beide Bilder müssen linear oder beide gestreckt sein.'),el('button',{class:'res',cls:'res job',onclick:async()=>{const p=await fileDlg({mode:'one',title:'Zweites Bild wählen',dir:S.Set.OutDir});if(p){blendF=p;drawPanel()}}},blendF?base(blendF):'Zweites Bild wählen')]),
 tool('rotate','Drehen',[sl('angle','Winkel',90,-180,180,.5,1)]),tool('flip','Spiegeln',[op('dir','Richtung',[['h','Waagerecht'],['v','Senkrecht']])]),tool('resize','Größe ändern',[sl('scale','Faktor',.5,.1,3,.05,2)])]},
save(){if(!S.Doc)return[el('h2',{},'Speichern'),el('p',{},'Es ist noch kein Bild geöffnet.'),...progPanel()];
 const o=(v,n)=>el('option',{value:v,selected:saveF===v},n);const view=['png16','png8','jpg'].includes(saveF)||(saveF.startsWith('tiff')&&saveS);
 return[el('h2',{},'Speichern'),el('label',{cls:'fld'},el('span',{},'Format'),el('select',{onchange:e=>{saveF=e.target.value;saveS=['png16','png8','jpg'].includes(saveF);drawPanel()}},o('jpg','JPEG (zum Teilen)'),o('png8','PNG 8 Bit'),o('png16','PNG 16 Bit'),o('tiff16','TIFF 16 Bit (Photoshop, GIMP)'),o('tiff32','TIFF 32 Bit'),o('fits32','FITS 32 Bit (Astroprogramme)'),o('fits16','FITS 16 Bit'))),
 el('div',{cls:'fld'},el('label',{cls:'chk'},el('input',{type:'checkbox',checked:saveS,onchange:e=>saveS=e.target.checked}),'Gestreckt wie angezeigt'),el('small',{},'Ohne Haken werden die linearen Originalwerte gespeichert; das Bild wirkt dann in normalen Programmen dunkel.')),
 S.Doc.C===3&&el('div',{cls:'fld'},el('label',{cls:'chk'},el('input',{type:'checkbox',checked:saveP,onchange:e=>saveP=e.target.checked}),'Kanäle als drei Einzelbilder')),
 el('button',{cls:'primary go job',onclick:async()=>{const p=await fileDlg({mode:'save',title:'Bild speichern',dir:S.Set.OutDir,name:S.Doc.Name.replace(/\.[^.]+$/,'').trim()});if(!p)return;const q={Path:p,Format:saveF,View:stretchArg(),Stretched:saveS,Split:saveP};let r=await api('save',q);if(r&&r.exists&&await ask('Datei ersetzen?','Eine Datei mit diesem Namen gibt es schon.','Ersetzen'))await api('save',{...q,Force:true})}},'Speichern unter …'),...progPanel()]}
};
let cMatch=false,blendF='',pts=[],bgv={method:'ki',glatt:.2,n:12,tol:2,order:2,otol:2.5,mode:'sub'};
function bgTool(){const v=bgv,pk=['rbf','spline','kriging'].includes(v.method),R=(k,t,a,b,s,d)=>{const m=el('em',{},de(v[k],d));return el('label',{cls:'fld'},el('span',{},t,m),el('input',{type:'range',min:a,max:b,step:s,value:v[k],oninput:e=>{v[k]=+e.target.value;m.textContent=de(v[k],d)}}))},
 Q=(k,t,o)=>el('label',{cls:'fld'},el('span',{},t),el('select',{onchange:e=>{v[k]=e.target.value;if(k==='method'){setMode('');drawPanel();paint()}}},o.map(([a,n])=>el('option',{value:a,selected:v[k]===a},n)))),
 los=async z=>{src='doc';setMode('');const N=v.method==='poly'||v.method==='flaeche'?{order:v.order,tol:v.otol}:{glatt:v.glatt,n:v.n,tol:v.tol};if(await api('tool',{Op:'bg',N,S:{method:v.method,mode:v.mode,zeigen:z?'1':''},Rects:pk?[]:rects,Punkte:pk?pts:[]}))pend={id:'bg'}};
 return el('details',{open:openT.has('bg'),ontoggle:e=>{e.target.open?openT.add('bg'):openT.delete('bg');paint()}},el('summary',{},'Hintergrund entfernen'),el('div',{},
 el('p',{},'Entfernt Lichtverschmutzung, Mondlicht und Farbverläufe.'),
 Q('method','Verfahren',[['ki','KI (automatisch)'],['rbf','Messpunkte: RBF'],['spline','Messpunkte: Spline'],['kriging','Messpunkte: Kriging'],['poly','Glatte Fläche'],['flaeche','Fläche mit örtlicher Anpassung']]),
 pk?[R('n','Punkte je Zeile',4,30,1,0),R('tol','Nebelschutz (kleiner = stärker)',.5,8,.1,1),el('div',{cls:'row'},el('button',{cls:'job',onclick:async()=>{const p=await api('punkte',{N:v.n,Tol:v.tol});if(p){pts=p;src='doc';setMode('pts');show();drawPanel();paint()}}},'Punkte setzen'),pts.length?el('button',{onclick:()=>{pts=[];setMode('');drawPanel();paint()}},'Alle löschen'):null),
  el('p',{},pts.length?tr('Punkte: ')+pts.length+'. '+tr('Klicken fügt einen Punkt hinzu, Ziehen verschiebt, Klick auf einen Punkt entfernt ihn.'):'Ohne eigene Punkte setzt das Programm sie selbst.'),pts.length?el('button',{cls:mode==='pts'?'on':'',onclick:()=>{src='doc';setMode(mode==='pts'?'':'pts');show();drawPanel();paint()}},'Punkte bearbeiten'):null]:[el('p',{},'Ziehe Rahmen um Nebel und Galaxien, um sie auszunehmen.'),rectBtn('Bereich ausnehmen')],
 v.method==='poly'||v.method==='flaeche'?[R('order','Ordnung der Fläche',1,4,1,0),R('otol','Nebelschutz (kleiner = stärker)',.5,5,.1,1)]:R('glatt','Glättung',0,1,.05,2),
 Q('mode','Art',[['sub','Abziehen (Lichtverschmutzung)'],['div','Teilen (Vignettierung)']]),
 el('button',{cls:'go job',style:'margin-top:4px',onclick:()=>los(0)},'Anwenden'),el('button',{cls:'go job',style:'margin-top:6px',onclick:()=>los(1),title:'Zeigt das berechnete Modell statt des Bilds. Mit Rückgängig kommst du zurück.'},'Nur das Hintergrundmodell zeigen')))}
const lineOf=p=>{const n=base(p).toLowerCase();return/o3|oiii/.test(n)?'O':/s2|sii/.test(n)?'S':/h_?a|h-alpha|halpha/.test(n)?'H':/_l[_.]|lum/.test(n)?'L':/_r[_.]|_red|_rot/.test(n)?'R':/_g[_.]|green|grün/.test(n)?'G':/_b[_.]|blue|blau/.test(n)?'B':''};
function preset(k){const M={HOO:{H:'R',O:'GB'},SHO:{S:'R',H:'G',O:'B'},HSO:{H:'R',S:'G',O:'B'},RGB:{R:'R',G:'G',B:'B',L:'L'}}[k];const miss=combo.filter(c=>!M[lineOf(c.p)]);for(const c of combo){const r=M[lineOf(c.p)];if(r)c.r=r}cMatch=k!=='RGB';drawPanel();if(miss.length)toast('Bitte selbst zuordnen: '+miss.map(c=>base(c.p)).join(', '))}
/* ---------- Übergabe an andere Programme ---------- */
let PR=null;const FN=[['tiff16','TIFF 16 Bit'],['tiff32','TIFF 32 Bit'],['fits32','FITS 32 Bit'],['png16','PNG 16 Bit'],['jpg','JPEG']];
async function prSave(neu){const r=await api('programme',{Programme:PR.Programme||[],Auto:PR.Auto});if(r){PR.Programme=r.Programme||[]}if(neu)drawPanel()}
function progPanel(){if(!PR){PR={Programme:[],Auto:false};api('programme').then(r=>{if(r){PR=r;PR.Programme=PR.Programme||[];if(step==='save')drawPanel()}})}
 const L=PR.Programme,an=L.filter(p=>p.An);
 return[el('h3',{style:'margin-top:26px'},'An andere Programme übergeben'),el('p',{},'Öffnet das Bild direkt in deinem RAW-Konverter oder einer anderen Software. Du kannst mehrere ankreuzen.'),
 L.map((p,i)=>el('div',{cls:'prog'+(p.An?'':' aus')},el('label',{cls:'chk'},el('input',{type:'checkbox',checked:p.An,onchange:e=>{p.An=e.target.checked;prSave(1)}}),el('span',{roh:1,title:p.Befehl[0]},p.Name)),
  el('div',{cls:'row'},el('select',{'aria-label':'Format',onchange:e=>{p.Format=e.target.value;prSave(1)}},FN.map(([v,n])=>el('option',{value:v,selected:p.Format===v},n))),p.Format.startsWith('fits')?null:el('label',{cls:'chk',title:'Ohne Haken bekommt das Programm die linearen Originalwerte.'},el('input',{type:'checkbox',checked:p.Gestreckt,onchange:e=>{p.Gestreckt=e.target.checked;prSave()}}),'gestreckt'),el('button',{title:'Aus der Liste entfernen',onclick:()=>{L.splice(i,1);prSave(1)}},'×')))),
 el('div',{cls:'row'},el('button',{onclick:progDlg},'Programm hinzufügen')),
 L.length?el('div',{cls:'fld'},el('label',{cls:'chk'},el('input',{type:'checkbox',checked:PR.Auto,onchange:e=>{PR.Auto=e.target.checked;prSave()}}),'Nach dem Stapeln automatisch übergeben')):null,
 L.length?el('button',{cls:'primary go job',disabled:!an.length||!S.Doc,onclick:()=>api('uebergeben',{View:stretchArg()})},an.length>1?'Jetzt an '+an.length+' Programme übergeben':'Jetzt übergeben'):null]}
async function progDlg(){const d=$('#dlg');d.className='small';d.onclose=null;const li=el('div',{cls:'dbody',style:'max-height:52vh'},el('p',{style:'color:var(--dim)'},'Installierte Programme werden gesucht …'));const dazu=p=>{p.An=true;PR.Programme=PR.Programme.filter(q=>q.Befehl[0]!==p.Befehl[0]||q.Name!==p.Name).concat(p);prSave(1)};
 d.replaceChildren(el('header',{},'Programm hinzufügen'),li,el('div',{cls:'dbar'},el('button',{onclick:async()=>{d.close();const p=await fileDlg({mode:'one',kind:'programm',title:'Programmdatei wählen',dir:S.OS==='windows'?'C:\\Program Files':'/usr/bin'});if(!p)return;const r=await api('programm-neu',{Path:p});if(r)dazu(r)}},'Selbst suchen …'),el('div',{cls:'grow'}),el('button',{cls:'primary',onclick:()=>d.close()},'Fertig')));d.showModal();
 const r=await api('programme?suche=1');const G=(r&&r.Gefunden)||[];li.replaceChildren(...(G.length?G.map(p=>{const hat=()=>PR.Programme.some(q=>q.Name===p.Name);return el('label',{cls:'chk',style:'padding:6px 0'},el('input',{type:'checkbox',checked:hat(),onchange:e=>{if(e.target.checked)dazu(p);else{PR.Programme=PR.Programme.filter(q=>q.Name!==p.Name);prSave(1)}}}),el('span',{roh:1,title:p.Befehl.join(' ')},p.Name))}):[el('p',{},'Es wurden keine passenden Programme gefunden. Mit „Selbst suchen“ kannst du jedes Programm auswählen.')]))}
let sess=0,saveF='jpg',saveS=true,saveP=false;
const guessRole=p=>{const n=base(p).toLowerCase();return/o3|oiii/.test(n)?'GB':/s2|sii/.test(n)?'R':/_ha|h-alpha|halpha|_red|_r[_.]|_rot/.test(n)?'R':/_g[_.]|green|grün/.test(n)?'G':/_b[_.]|blue|blau/.test(n)?'B':/_l[_.]|lum/.test(n)?'L':'RGB'};
const tv={};
const sl=(k,t,d,a,b,s,f)=>({k,t,d,a,b,s,f}),op=(k,t,o,num)=>({k,t,o,num,d:o[0][0]});
function rectBtn(t){return el('div',{cls:'row'},el('button',{cls:mode==='rect'?'on':'',onclick:()=>{src='doc';setMode(mode==='rect'?'':'rect');drawPanel();show()}},t),rects.length?el('button',{onclick:()=>{rects=[];drawPanel();paint()}},'Rahmen löschen ('+rects.length+')'):null)}
const openT=new Set();
function tool(id,name,fields=[],extra=[],after){const v=tv[id]=tv[id]||{};
 const d=el('details',{open:openT.has(id),ontoggle:e=>e.target.open?openT.add(id):openT.delete(id)},el('summary',{},name),el('div',{},extra,fields.filter(Boolean).map(f=>{if(!(f.k in v))v[f.k]=f.d;if(f.o)return el('label',{cls:'fld'},el('span',{},f.t),el('select',{onchange:e=>v[f.k]=e.target.value},f.o.map(([a,n])=>el('option',{value:a,selected:v[f.k]===a},n))));const m=el('em',{},de(v[f.k],f.f));return el('label',{cls:'fld'},el('span',{},f.t,m),el('input',{type:'range',min:f.a,max:f.b,step:f.s,value:v[f.k],oninput:e=>{v[f.k]=+e.target.value;m.textContent=de(v[f.k],f.f)}}))}),
 el('button',{cls:'go job',style:'margin-top:4px',onclick:async()=>{const N={},T={};for(const f of fields)if(f){if(f.o&&!f.num)T[f.k]=v[f.k];else N[f.k]=+v[f.k]}src='doc';const r=await api('tool',{Op:id,N,S:T,Files:id==='blend'?[blendF]:[],View:stretchArg(),Rects:['crop','bg'].includes(id)?rects:[]});if(r){pend={id,after}}}},'Anwenden')));return d}
let pend=null;
function drawPanel(){const p=$('#panel'),y=p.scrollTop;S.Set.LNCs=String(S.Set.LNC);p.replaceChildren(...P[step]().flat(3).filter(Boolean));p.scrollTop=y;lock()}
const oldSet=setS;setS=function(k,v){if(k==='LNCs'){oldSet('LNC',+v);drawPanel()}else oldSet(k,v)};

/* ---------- Dialoge ---------- */
function eingabe(t,v=''){return new Promise(res=>{const d=$('#dlg2');d.className='small';let r=null;const i=el('input',{type:'text',value:v,'aria-label':t,onkeydown:e=>{if(e.key==='Enter'){e.preventDefault();ok()}}});const ok=()=>{r=i.value;d.close()};d.replaceChildren(el('header',{},t),el('div',{cls:'dbody',style:'padding-top:10px'},i),el('div',{cls:'dbar'},el('div',{cls:'grow'}),el('button',{onclick:()=>d.close()},'Abbrechen'),el('button',{cls:'primary',onclick:ok},'OK')));d.onclose=()=>res(r);d.showModal();i.select()})}
async function lizenzen(){const d=$('#dlg2');d.className='';d.onclose=null;const t=await(await fetch('/lizenzen')).text();d.replaceChildren(el('header',{},'Lizenzen'),el('div',{cls:'dbody'},el('pre',{id:'lic'},t)),el('div',{cls:'dbar'},el('div',{cls:'grow'}),el('button',{cls:'primary',onclick:()=>d.close()},'Schließen')));d.showModal()}
function ask(t,m,ok){return new Promise(res=>{const d=$('#dlg');d.className='small';let r=false;d.replaceChildren(el('header',{},t),el('div',{cls:'dbody'},m),el('div',{cls:'dbar'},el('div',{cls:'grow'}),el('button',{onclick:()=>d.close()},'Abbrechen'),el('button',{cls:'primary',onclick:()=>{r=true;d.close()}},ok)));d.onclose=()=>res(r);d.showModal()})}
function fileDlg({mode:m,title,dir,name,kind}){return new Promise(res=>{const d=$('#dlg');d.className='';let cur='',pick=new Set(),an=-1,out=null,ents=[];const mem=kind==='programm'?'prog':m==='multi'||m==='one'?'img':'out';
 const pi=el('input',{type:'text','aria-label':'Ordner',onkeydown:e=>{if(e.key==='Enter')load(pi.value)}}),li=el('div',{cls:'list'}),as=el('aside'),cnt=el('span',{style:'color:var(--dim)'}),nm=el('input',{type:'text',value:name||'','aria-label':'Dateiname',onkeydown:e=>{if(e.key==='Enter')okf()}});
 const okb=el('button',{cls:'primary',onclick:()=>okf()},m==='save'?'Speichern':m==='dir'?'Diesen Ordner wählen':'Hinzufügen');if(m==='one')okb.textContent='Öffnen';
 function okf(){if(m==='dir')out=cur;else if(m==='save'){const n=nm.value.trim();if(!n||/[\\/]/.test(n)){toast('Bitte einen gültigen Dateinamen eingeben.');return}out=join(cur,n)}else{if(!pick.size){toast('Wähle mindestens eine Datei aus.');return}out=[...pick].map(i=>join(cur,ents[i].Name));if(m==='one')out=out[0]}dirs[mem]=cur;d.close()}
 function mark(){li.querySelectorAll('.ent').forEach(b=>b.classList.toggle('sel',pick.has(+b.dataset.i)));cnt.textContent=m==='multi'?pick.size+' ausgewählt':''}
 async function load(p){const r=await api('browse?dir='+encodeURIComponent(p)+(kind==='programm'?'&prog=1':''));if(!r)return;cur=r.Dir;pi.value=cur;pick.clear();ents=r.Entries.filter(e=>e.Dir||(kind?e.Kind===kind:e.Kind&&e.Kind!=='projekt'));
  as.replaceChildren(...r.Roots.map(x=>el('button',{title:x.Kind,onclick:()=>load(x.Kind)},x.Name)));
  li.replaceChildren(el('button',{cls:'ent dir',onclick:()=>load(r.Parent)},el('span',{},'↑ Übergeordneter Ordner')),...ents.map((e,i)=>{const b=el('button',{cls:'ent'+(e.Dir?' dir':''),onclick:v=>{if(e.Dir){load(join(cur,e.Name));return}if(m==='save'){nm.value=e.Name.replace(/\.[^.]+$/,'');return}if(m==='dir')return;if(m==='one'){pick=new Set([i])}else if(v.shiftKey&&an>=0){for(let k=Math.min(an,i);k<=Math.max(an,i);k++)if(!ents[k].Dir)pick.add(k)}else{pick.has(i)?pick.delete(i):pick.add(i);an=i}mark()},ondblclick:()=>{if(!e.Dir&&(m==='one'||m==='multi')){pick.add(i);okf()}}},el('span',{roh:1},(e.Dir?'▸ ':'')+e.Name),el('span',{},e.Dir?'':de(e.Size/1e6)+' MB'));b.dataset.i=i;return b}));if(!ents.length)li.append(el('p',{style:'padding:8px;color:var(--dim)'},'Hier gibt es keine passenden Dateien.'));mark()}
 d.replaceChildren(...[el('header',{},title),el('div',{cls:'dbar'},pi,m==='dir'||m==='save'?el('button',{onclick:async()=>{const n=await eingabe('Name des neuen Ordners');if(n&&await api('mkdir',{Path:join(cur,n)}))load(join(cur,n))}},'Neuer Ordner'):null),el('div',{cls:'fb'},as,li),
  m==='save'?el('div',{cls:'dbar'},el('span',{},'Dateiname'),nm):null,
  el('div',{cls:'dbar'},m==='multi'?el('button',{onclick:()=>{ents.forEach((e,i)=>e.Dir||pick.add(i));mark()}},'Alle im Ordner auswählen'):null,cnt,el('div',{cls:'grow'}),el('button',{onclick:()=>d.close()},'Abbrechen'),okb)].filter(Boolean));
 d.onclose=()=>res(out);d.showModal();load(dir||dirs[mem]||dirs.img||'')})}
const TN={light:'Light',dark:'Dark',flat:'Flat',bias:'Bias',darkflat:'Dark-Flat'};
async function addFiles(t){await flush();const p=t==='auto'?await fileDlg({mode:'dir',title:'Ordner mit Aufnahmen wählen',dir:dirs.img}):await fileDlg({mode:'multi',title:TN[t]+'s hinzufügen',dir:dirs.img});if(!p)return;if(t==='auto')dirs.img=p;await api('add',{Paths:[].concat(p),Type:t,Session:sess})}
async function openDoc(p){if(await api('open',{Path:p})){src='doc'}}
async function pickDoc(){const p=await fileDlg({mode:'one',title:'Bild öffnen',dir:dirs.img||S.Set.OutDir});if(p)openDoc(p)}

/* ---------- Tabelle ---------- */
const COL=[['On',''],['Path','Datei'],['Type','Art'],['Filter','Filter'],['Session','Session'],['Exp','Belichtung'],['ISO','ISO/Gain'],['W','Größe'],['Stars','Sterne'],['FWHM','FWHM'],['Ecc','Rundheit'],['Score','Qualität'],['Reg','Registrierung']];
let zeilen=new Map(),zF=[];
function rows(){const f=(S.Frames||[]).slice();if(sortK){f.sort((a,b)=>{const x=a[sortK],y=b[sortK];return(typeof x==='string'?x.localeCompare(y,'de',{numeric:true}):x-y)*sortD})}else{const o=['light','dark','flat','darkflat','bias'];f.sort((a,b)=>o.indexOf(a.Type)-o.indexOf(b.Type)||a.ID-b.ID)}return f}
function drawTable(){const F=rows();for(const i of[...sel])if(!F.some(f=>f.ID===i))sel.delete(i);
 $('#files thead').replaceChildren(el('tr',{},COL.map(([k,n])=>el('th',{onclick:()=>{if(k==='On')return;sortD=sortK===k?-sortD:1;sortK=k;drawTable()}},n+(sortK===k?(sortD>0?' ▲':' ▼'):'')))));
 const neu=new Map();zF=F;$('#files tbody').replaceChildren(...F.map((f,i)=>{const sg=JSON.stringify(f)+LG+(sel.has(f.ID)?1:0),al=zeilen.get(f.ID);if(al&&al.sg===sg){neu.set(f.ID,al);return al.z}const z=el('tr',{cls:(sel.has(f.ID)?'sel ':'')+(f.On?'':'off'),onclick:e=>{if(e.target.type==='checkbox')return;const F=zF,i=F.findIndex(x=>x.ID===f.ID);if(e.shiftKey&&anchor!=null){const a=F.findIndex(x=>x.ID===anchor);for(let k=Math.min(a,i);k<=Math.max(a,i);k++)if(k>=0)sel.add(F[k].ID)}else if(e.ctrlKey||e.metaKey){sel.has(f.ID)?sel.delete(f.ID):sel.add(f.ID);anchor=f.ID}else{sel=new Set([f.ID]);anchor=f.ID;showFrame(f.ID)}drawTable()}},
  el('td',{},el('input',{type:'checkbox',checked:f.On,title:'Verwenden',onchange:e=>api('frames',{IDs:sel.has(f.ID)?[...sel]:[f.ID],Action:'on',Value:e.target.checked?'1':'0'})})),el('td',{roh:1,title:f.Path+(f.Err?'\n'+tr(f.Err):'')},base(f.Path)),el('td',{cls:'t-'+f.Type},TN[f.Type]),el('td',{},f.Filter||(f.Bayer?'Farbe':'–')),el('td',{},f.Session||'alle'),el('td',{},f.Exp?de(f.Exp,f.Exp<1?4:0)+' s':'–'),el('td',{},f.ISO?String(Math.round(f.ISO)):'–'),el('td',{},f.W+'×'+f.H),el('td',{},f.Stars||'–'),el('td',{},f.FWHM?de(f.FWHM,2):'–'),el('td',{},f.FWHM?de(Math.sqrt(1-f.Ecc*f.Ecc),2):'–'),el('td',{},f.Score?de(f.Score,0):'–'),
  el('td',{cls:f.Err||f.Cloud||f.Reg==='fehler'?'bad':f.Reg?'good':''},f.Err?'nicht lesbar':f.Cloud?'Wolken ('+de(f.Transp,0)+' %)':f.Reg==='ref'?'Referenz':f.Reg==='ok'?(f.RMS?'ok, '+de(f.RMS,2)+' px':'ok'):f.Reg==='fehler'?'fehlgeschlagen':'–',f.Mark?' ☄':''));neu.set(f.ID,{sg,z});return z}));zeilen=neu;
 const n={};for(const f of F)if(f.On)n[f.Type]=(n[f.Type]||0)+1;const ids=()=>[...sel],A=(a,v)=>api('frames',{IDs:ids(),Action:a,Value:v});
 const tot=F.filter(f=>f.On&&f.Type==='light').reduce((s,f)=>s+f.Exp,0);
 const b=$('#fbar');if(b.contains(document.activeElement)&&document.activeElement.type==='number')return;
 drawChart();
 b.replaceChildren(el('div',{cls:'seg'},el('button',{cls:chart?'':'on',onclick:()=>{chart=false;drawTable()}},'Tabelle'),el('button',{cls:chart?'on':'',onclick:()=>{chart=true;drawTable()}},'Diagramm')),el('span',{},F.length?Object.entries(n).map(([k,v])=>v+' '+TN[k]+(v>1&&k!=='bias'?'s':'')).join(', ')+(tot?' · '+(tot<7200?de(tot/60,0)+' min':de(tot/3600)+' h')+' Belichtung':''):'Noch keine Dateien'),el('div',{cls:'grow'}),
  ...(sel.size?[el('span',{style:'color:var(--dim)'},sel.size+' ausgewählt:'),el('select',{cls:'job','aria-label':'Art ändern',onchange:e=>A('type',e.target.value)},el('option',{value:''},'Art ändern'),Object.entries(TN).map(([k,v])=>el('option',{value:k},v))),el('label',{},'Session',el('input',{type:'number',min:0,max:99,cls:'job',value:F.find(f=>sel.has(f.ID))?.Session??0,onchange:e=>{A('session',e.target.value);e.target.blur()}})),el('button',{cls:'job',onclick:async()=>{const v=await eingabe('Filtername (z. B. Ha, OIII, L, R)',F.find(f=>sel.has(f.ID))?.Filter||'');if(v!==null)A('filter',v)}},'Filter'),sel.size===1&&F.find(f=>sel.has(f.ID))?.Type==='light'?el('button',{cls:'job',onclick:()=>A('ref')},'Als Referenz'):'',el('button',{cls:'job',onclick:()=>{A('remove')}},'Entfernen')]:[]));lock()}

/* ---------- Diagramm ---------- */
let chart=false,cM='FWHM',cLim=null,cUser=false;
const MET={FWHM:['Schärfe (FWHM in Pixel, kleiner ist besser)',1,2,f=>f.FWHM],Stars:['Anzahl Sterne',-1,0,f=>f.Stars],Rund:['Rundheit der Sterne (1 = rund)',-1,2,f=>Math.sqrt(1-f.Ecc*f.Ecc)],BG:['Himmelshelligkeit (‰ der Sättigung)',1,2,f=>f.BG*1000],Noise:['Rauschen (‰ der Sättigung)',1,3,f=>f.Noise*1000],Transp:['Durchsicht (% des klarsten Himmels)',-1,0,f=>f.Transp],Score:['Qualität (0 bis 100)',-1,0,f=>f.Score]};
const sv=(t,a,...k)=>{const e=document.createElementNS('http://www.w3.org/2000/svg',t);for(const n in a)n.startsWith('on')?e.addEventListener(n.slice(2),a[n]):e.setAttribute(n,a[n]);e.append(...k);return e};
function tip(e,t){let b=$('#tip');if(!t){b&&b.remove();return}if(!b){b=el('div',{id:'tip'});document.body.append(b)}b.textContent=t;b.style.left=Math.min(innerWidth-b.offsetWidth-8,e.clientX+12)+'px';b.style.top=(e.clientY-34)+'px'}
function drawChart(){const C=$('#chart');C.hidden=!chart;$('#ftab').hidden=chart;tip();if(!chart)return;
 const F=L().filter(f=>f.FWHM||f.Stars).sort((a,b)=>a.TimeMS-b.TimeMS||a.ID-b.ID);if(!F.length){C.replaceChildren(el('p',{style:'color:var(--dim)'},'Das Diagramm erscheint, sobald die Lights kalibriert und gemessen sind.'));return}
 const[name,dir,dg,val]=MET[cM],v=F.map(val);let a=Math.min(...v),b=Math.max(...v);const pad=(b-a)*.08||Math.abs(b)*.1||1;a-=pad;b+=pad;if(a<0&&Math.min(...v)>=0)a=0;
 if(!cUser||cLim<a||cLim>b)cLim=dir>0?b:a;const worse=()=>F.filter(f=>f.On&&(dir>0?val(f)>cLim:val(f)<cLim));
 const btn=el('button',{cls:'job'}),lab=el('span',{style:'min-width:64px'}),svg=sv('svg',{role:'img','aria-label':name});let ln,ly;
 const upd=()=>{const n=worse().length;btn.textContent=n?n+(n===1?' schlechteres Light':' schlechtere Lights')+' abwählen':'Keins schlechter';btn.disabled=!n||!!S.Job;btn.dataset.off=n?'':'1';lab.textContent=de(cLim,dg);if(ln){const y=ly(cLim);ln.setAttribute('y1',y);ln.setAttribute('y2',y)}};
 btn.onclick=()=>api('frames',{IDs:worse().map(f=>f.ID),Action:'on',Value:'0'});
 C.replaceChildren(el('div',{cls:'cbar'},el('select',{'aria-label':'Messwert',onchange:e=>{cM=e.target.value;cUser=false;drawChart()}},Object.entries(MET).map(([k,m])=>el('option',{value:k,selected:k===cM},m[0]))),el('label',{style:'display:flex;gap:7px;align-items:center'},'Grenze',el('input',{type:'range',min:a,max:b,step:(b-a)/200,value:cLim,oninput:e=>{cLim=+e.target.value;cUser=true;upd()}})),lab,btn,F.some(f=>!f.On)?el('button',{cls:'job',onclick:()=>api('frames',{IDs:F.filter(f=>!f.On).map(f=>f.ID),Action:'on',Value:'1'})},'Alle wieder verwenden'):null),svg);
 upd();const W=Math.max(200,svg.clientWidth),H=Math.max(60,svg.clientHeight),x0=52,x1=W-14,y0=8,y1=H-18;svg.setAttribute('viewBox',`0 0 ${W} ${H}`);ly=q=>y1-(q-a)/(b-a)*(y1-y0);const lx=i=>F.length<2?(x0+x1)/2:x0+10+i*(x1-x0-20)/(F.length-1);
 const st=Math.pow(10,Math.floor(Math.log10((b-a)/3))),s=[1,2,5,10].map(k=>k*st).find(k=>(b-a)/k<=5);for(let q=Math.ceil(a/s)*s;q<=b;q+=s){const y=ly(q);svg.append(sv('line',{class:'g',x1:x0,x2:x1,y1:y,y2:y}),sv('text',{x:x0-7,y:y+4,'text-anchor':'end'},de(q,Math.max(0,Math.min(4,-Math.floor(Math.log10(s)+1e-9))))))}
 const hm=t=>new Date(t).toLocaleString('de-DE',{day:'2-digit',month:'2-digit',hour:'2-digit',minute:'2-digit',timeZone:'UTC'});svg.append(sv('text',{x:x0,y:H-3},hm(F[0].TimeMS)));if(F.length>1)svg.append(sv('text',{x:x1,y:H-3,'text-anchor':'end'},hm(F.at(-1).TimeMS)));
 ln=sv('line',{class:'lim',x1:x0,x2:x1,y1:0,y2:0});svg.append(ln);const R=F.length>150?3:F.length>60?4:5;
 F.forEach((f,i)=>{const x=lx(i),y=ly(v[i]),t=base(f.Path)+': '+de(v[i],dg)+(f.On?'':' (abgewählt)');svg.append(sv('circle',{class:'hit',cx:x,cy:y,r:R+7,onpointermove:e=>tip(e,t),onpointerleave:()=>tip(),onclick:()=>{sel=new Set([f.ID]);anchor=f.ID;showFrame(f.ID);drawTable()}}),sv('circle',{class:'d'+(f.On?'':' x')+(sel.has(f.ID)?' s':''),cx:x,cy:y,r:R,'pointer-events':'none'}))});upd()}

/* ---------- Anzeige ---------- */
let blink=false;const slp=t=>new Promise(r=>setTimeout(r,t));
async function doBlink(){if(blink){blink=false;return}let F=L().filter(f=>sel.has(f.ID));if(F.length<2)F=L().filter(f=>f.On&&f.Reg!=='fehler');if(F.length<2){toast('Zum Abspielen werden mindestens zwei Lights gebraucht.');return}
 F.sort((a,b)=>a.TimeMS-b.TimeMS);src='frame';frameID=F[0].ID;show();blink=true;$('#blink').classList.add('on');$('#blink').textContent=tr('■ Anhalten');for(let i=0;blink;i=(i+1)%F.length){const t=Date.now();frameID=F[i].ID;$('#vname').textContent=(i+1)+'/'+F.length+'  '+base(F[i].Path);while(busy)await slp(10);await fetchV();await slp(Math.max(60,450-(Date.now()-t)))}$('#blink').classList.remove('on');$('#blink').textContent=tr('▶ Bilder abspielen');V.key='';show()}
$('#blink').onclick=doBlink;
{const b=$('#cmp');let on=false;const go=async v=>{if(v===on)return;on=v;if(v&&(src!=='doc'||!S.Doc||!S.Doc.Hist))return;prev=v;b.classList.toggle('on',v);while(busy)await slp(10);fetchV()};b.onpointerdown=()=>go(true);b.onpointerup=b.onpointerleave=()=>go(false);b.onkeydown=e=>{if(e.key===' '||e.key==='Enter'){e.preventDefault();go(true)}};b.onkeyup=b.onblur=()=>go(false)}
const cv=$('#cv'),cx=cv.getContext('2d');let prev=false,img=null,imgV=null,reqN=0,busy=false,again=false,vT;
const fr=()=>((S&&S.Frames)||[]).find(f=>f.ID===frameID);
function setMode(m){mode=m;cv.classList.toggle('draw',!!m);const h=$('#hint');h.hidden=!m;h.textContent=tr(m==='pts'?'Klicken: Punkt setzen. Ziehen: verschieben. Klick auf einen Punkt: entfernen.':m==='rect'?'Rahmen mit gedrückter Maustaste aufziehen':'Auf den Kometenkern klicken')}
function showFrame(id){blink=false;frameID=id;src='frame';show()}
function show(){if(blink)return;const f=fr();if(src==='live'&&!S.Live)src='doc';if(src==='frame'&&!f)src='doc';if(src==='doc'&&!S.Doc&&f)src='frame';const has=src==='live'?S.Live:src==='doc'?S.Doc:f;const lb=$('#srcSeg [data-s=live]');lb.hidden=!S.Live;const li=$('#live');li.hidden=!(src==='live'&&S.Live);if(!li.hidden)li.replaceChildren(el('b',{},S.Live.Text==='kal'?'Kalibrieren':'Livestack'),': '+tr('Bild')+' '+S.Live.N+' '+tr('von')+' '+S.Live.Total+(S.Live.Ruhe?' · '+tr('Rauschen')+' −'+S.Live.Ruhe+' %':''));
 document.querySelectorAll('#srcSeg button').forEach(b=>{b.classList.toggle('on',b.dataset.s===src&&!!has);b.disabled=b.dataset.s==='live'?!S.Live:b.dataset.s==='doc'?!S.Doc:!f});
 $('#empty').hidden=!!has;$('#empty').style.display=has?'none':'';$('#vname').textContent=src==='live'?'':src==='doc'?(S.Doc?S.Doc.Name+' · '+S.Doc.W+'×'+S.Doc.H+tr(S.Doc.Linear?' · linear':' · gestreckt'):''):f?base(f.Path)+' · '+f.W+'×'+f.H:'';
 if(!has){img=null;V.key='';paint();drawEmpty();return}
 const k=src==='live'?'l'+S.Live.Rev:src==='doc'?'d'+S.Doc.Rev:'f'+f.ID+f.Stars+f.FWHM;const W=has.W,H=has.H;if(W!==V.W||H!==V.H||!V.z){V.W=W;V.H=H;fit(true);img=null}if(k!==V.key){V.key=k;ask4()}else paint()}
function fit(q){const r=cv.getBoundingClientRect();V.x=V.W/2;V.y=V.H/2;V.z=Math.min(r.width/V.W,r.height/V.H)*.97;V.fit=true;if(!q)ask4()}
let rafP=0,zieht=false,ruhT;function paint2(){if(!rafP)rafP=requestAnimationFrame(()=>{rafP=0;paint()})}
function ask4(){paint2();clearTimeout(vT);vT=setTimeout(fetchV,zieht?0:30)}
function bewegt(){zieht=true;clearTimeout(ruhT);ruhT=setTimeout(()=>{zieht=false;ask4()},180);ask4()}
async function fetchV(){if(!V.key)return;if(busy){again=true;return}busy=true;again=false;const r=cv.getBoundingClientRect(),dp=zieht?1:Math.min(devicePixelRatio||1,2),ue=V.fit||blink?1:1.25,w=Math.min(4096,Math.round(r.width*dp*ue)),h=Math.min(4096,Math.round(r.height*dp*ue));const v={x:V.x,y:V.y,z:V.z,w,h,dp,k:V.key};
 try{const u=new URLSearchParams({src:src==='live'?'live':src==='doc'?(prev?'prev':'doc'):frameID,x:v.x,y:v.y,z:v.z*dp,w,h,auto:ST.auto||(prev&&S.Doc.Hist.at(-1)==='Strecken')?1:0,str:ST.str,blk:ST.blk,sat:ST.sat,con:ST.con,link:ST.link?1:0,mth:ST.mth,...(blink?{blink:1}:{}),...(zieht?{schnell:1}:{})});const q=await fetch('/api/view?'+u);if(q.ok){const b=await createImageBitmap(await q.blob());img=b;imgV=v;paint();blink||src==='live'||zieht||histo()}else toast((await q.text()).trim())}catch(e){}busy=false;if(again)fetchV()}
function toScr(x,y){const r=cv.getBoundingClientRect();return[(x-V.x)*V.z+r.width/2,(y-V.y)*V.z+r.height/2]}
function toImg(e){const r=cv.getBoundingClientRect();return[(e.clientX-r.left-r.width/2)/V.z+V.x,(e.clientY-r.top-r.height/2)/V.z+V.y]}
function paint(){if(gone)return;const r=cv.getBoundingClientRect(),dp=Math.min(devicePixelRatio||1,2);const w=Math.round(r.width*dp),h=Math.round(r.height*dp);if(cv.width!==w||cv.height!==h){cv.width=w;cv.height=h}cx.setTransform(dp,0,0,dp,0,0);cx.fillStyle='#0b0d12';cx.fillRect(0,0,r.width,r.height);
 if(img&&V.key){const s=V.z/imgV.z,iw=imgV.w/imgV.dp*s,ih=imgV.h/imgV.dp*s;const X=(imgV.x-V.x)*V.z+r.width/2-iw/2,Y=(imgV.y-V.y)*V.z+r.height/2-ih/2;cx.imageSmoothingEnabled=s<4;cx.drawImage(img,X,Y,iw,ih)}
 $('#zoom').textContent=V.key?de(V.z*100,0)+' %':'';
 if(src==='doc'&&V.key){cx.lineWidth=1.5;cx.strokeStyle='#58c4b4';const all=drag&&drag.r?[...rects,drag.r]:rects;if(step==='edit'&&openT.has('bg')&&['rbf','spline','kriging'].includes(bgv.method)){cx.fillStyle='#58c4b433';for(const q of pts){const[a,b]=toScr(q[0]+.5,q[1]+.5);cx.beginPath();cx.arc(a,b,5,0,7);cx.fill();cx.stroke()}}if(step==='edit')for(const q of all){const[a,b]=toScr(q[0],q[1]),[c,d]=toScr(q[2],q[3]);cx.strokeRect(Math.min(a,c),Math.min(b,d),Math.abs(c-a),Math.abs(d-b))}}
 const f=fr();if(src==='frame'&&f&&f.Mark){const[a,b]=toScr(f.Mark[0]+.5,f.Mark[1]+.5);cx.strokeStyle='#d9576a';cx.lineWidth=2;cx.beginPath();cx.arc(a,b,12,0,7);cx.moveTo(a-20,b);cx.lineTo(a-6,b);cx.moveTo(a+6,b);cx.lineTo(a+20,b);cx.stroke()}}
let hT;function histo(){clearTimeout(hT);hT=setTimeout(async()=>{if(gone)return;const h=await api('hist');if(gone)return;const c=$('#hist'),g=c.getContext('2d');g.clearRect(0,0,c.width,c.height);if(!h)return;g.globalCompositeOperation='lighter';const col=h.length===3?['#b0404a','#3f9a55','#3f66c0']:['#8b95a1'];let m=1;for(const q of h)for(let i=1;i<127;i++)m=Math.max(m,q[i]);h.forEach((q,k)=>{g.fillStyle=col[k];q.forEach((v,i)=>{const y=Math.sqrt(Math.min(1,v/m))*c.height;g.fillRect(i*2,c.height-y,2,y)})});g.globalCompositeOperation='source-over'},120)}
let drag=null;
cv.addEventListener('pointerdown',e=>{if(!V.key)return;cv.focus();const p=toImg(e);if(mode==='comet'&&e.button===0){api('frames',{IDs:[frameID],Action:'mark',X:p[0]-.5,Y:p[1]-.5}).then(()=>{setMode('');drawPanel()});return}cv.setPointerCapture(e.pointerId);if(mode==='pts'&&e.button===0){let i=pts.findIndex(q=>Math.hypot(q[0]-p[0],q[1]-p[1])*V.z<9);const neu=i<0;if(neu){if(p[0]<0||p[1]<0||p[0]>=V.W||p[1]>=V.H)return;pts.push([p[0],p[1]]);i=pts.length-1}drag={pt:i,neu,px:e.clientX,py:e.clientY};paint();return}drag=mode==='rect'&&e.button===0?{r:[...p,...p]}:{px:e.clientX,py:e.clientY,x:V.x,y:V.y}});
cv.addEventListener('pointermove',e=>{if(!drag)return;if(drag.pt!=null){if(Math.hypot(e.clientX-drag.px,e.clientY-drag.py)>4)drag.zog=1;if(drag.zog){const p=toImg(e);pts[drag.pt]=[Math.min(V.W-1,Math.max(0,p[0])),Math.min(V.H-1,Math.max(0,p[1]))];paint2()}return}if(drag.r){const p=toImg(e);drag.r[2]=p[0];drag.r[3]=p[1];paint()}else{V.fit=false;V.x=drag.x-(e.clientX-drag.px)/V.z;V.y=drag.y-(e.clientY-drag.py)/V.z;bewegt()}});
cv.addEventListener('pointerup',()=>{if(drag&&drag.pt!=null){if(!drag.neu&&!drag.zog)pts.splice(drag.pt,1);drag=null;drawPanel();paint();return}if(drag&&drag.r){const r=drag.r;if(Math.abs(r[2]-r[0])*V.z>6&&Math.abs(r[3]-r[1])*V.z>6)rects.push(r);drag=null;setMode('');drawPanel();paint()}drag=null});
cv.addEventListener('pointercancel',()=>drag=null);
cv.addEventListener('wheel',e=>{if(!V.key)return;e.preventDefault();const p=toImg(e),r=cv.getBoundingClientRect();V.fit=false;V.z=Math.min(32,Math.max(.01,V.z*Math.exp(-Math.max(-120,Math.min(120,e.deltaY))*.0022)));V.x=p[0]-(e.clientX-r.left-r.width/2)/V.z;V.y=p[1]-(e.clientY-r.top-r.height/2)/V.z;bewegt()},{passive:false});
new ResizeObserver(()=>{if(chart)drawChart();if(!V.key){paint();return}V.fit?fit():ask4()}).observe($('#view'));
function one(){V.fit=false;V.z=1/Math.min(devicePixelRatio||1,2);ask4()}
$('#zFit').onclick=()=>V.key&&fit();$('#z1').onclick=()=>V.key&&one();
document.querySelectorAll('#srcSeg button').forEach(b=>b.onclick=async()=>{if(S.Live)liveAus=b.dataset.s!=='live';const w=blink;blink=false;while(w&&$('#blink').classList.contains('on'))await slp(20);src=b.dataset.s;show()});
function drawEmpty(){$('#empty').replaceChildren(el('div',{},el('h1',{},'Lights laden und stapeln'),el('p',{},'Wähle deine Aufnahmen. Darks, Flats und Bias sind optional. Mit „Alles stapeln“ läuft der Rest von allein.'),el('div',{cls:'row'},el('button',{cls:'primary job',onclick:()=>addFiles('light')},'Lights hinzufügen'),el('button',{cls:'job',onclick:()=>addFiles('auto')},'Ordner erkennen'),S.HasLast&&!(S.Frames||[]).length?el('button',{cls:'job',onclick:()=>loadProj('')},'Letzte Sitzung'):null)));lock()}
function syncStretch(){$('#sAuto').checked=ST.auto;$('#sStr').value=ST.str;$('#sBlk').value=ST.blk;$('#sSat').value=ST.sat;$('#sCon').value=ST.con;$('#sLink').checked=ST.link;$('#sMth').value=ST.mth;$('#sMth').disabled=!ST.auto;$('#sStr').disabled=$('#sBlk').disabled=!ST.auto;$('#sLink').disabled=!ST.auto||ST.mth!=='mtf';if(V.key)ask4()}
for(const[i,k]of[['sStr','str'],['sBlk','blk'],['sSat','sat'],['sCon','con']])$('#'+i).oninput=e=>{ST[k]=+e.target.value;ask4()};
$('#sAuto').onchange=e=>{ST.auto=e.target.checked;syncStretch()};$('#sMth').onchange=e=>{ST.mth=e.target.value;syncStretch()};$('#sLink').onchange=e=>{ST.link=e.target.checked;syncStretch()};$('#sReset').onclick=()=>{ST={...ST0,auto:!(src==='doc'&&S.Doc&&!S.Doc.Linear)};syncStretch()};

/* ---------- Kopf- und Fußzeile ---------- */
async function loadProj(p){if(await api('project/load',{Path:p})){sel.clear();await refresh();drawPanel()}}
$('#runAll').onclick=()=>run('integrate');$('#cancel').onclick=()=>api('cancel',{});
$('#undo').onclick=()=>{pend={id:'undo'};api('undo',{})};$('#redo').onclick=()=>api('redo',{});
$('#pNew').onclick=async()=>{if((S.Frames||[]).length&&await ask('Neues Projekt?','Die Dateiliste wird geleert. Deine Bilddateien bleiben unverändert.','Liste leeren')){await api('frames',{IDs:S.Frames.map(f=>f.ID),Action:'remove'});setS('OutDir','');drawPanel()}};
$('#pOpen').onclick=async()=>{const p=await fileDlg({mode:'one',kind:'projekt',title:'Projekt öffnen',dir:S.Set.OutDir});if(p)loadProj(p)};
$('#pSave').onclick=async()=>{await flush();const p=await fileDlg({mode:'save',kind:'projekt',title:'Projekt speichern',dir:S.Set.OutDir,name:'Projekt'});if(!p)return;const r=await api('project/save',{Path:p});if(r&&r.exists&&await ask('Projekt ersetzen?','Eine Datei mit diesem Namen gibt es schon.','Ersetzen'))await api('project/save',{Path:p,Force:true})};
async function sprache(l,merken){LG=l;trC.clear();document.documentElement.lang=l;stepSig='';sigT='';zeilen=new Map();const b=$('#lang');b.textContent=l==='de'?'EN':'DE';b.title=l==='de'?'Switch to English':'Auf Deutsch umschalten';b.setAttribute('aria-label',b.title);for(const w of['header','#vbar','#stretch','footer'])trDOM($(w));b.textContent=l==='de'?'EN':'DE';b.title=l==='de'?'Switch to English':'Auf Deutsch umschalten';if(S){drawSteps();drawPanel();drawTable();logSig='';drawLog();V.key||drawEmpty();show();statTxt()}if(merken)await api('sprache',{Sprache:l})}
$('#lang').onclick=()=>sprache(LG==='de'?'en':'de',true);
let gone=false;$('#cup').onclick=()=>api('extern',{});
// wird auch vom Schließen-Knopf des Programmfensters aufgerufen
async function fensterZu(){for(const d of['#dlg','#dlg2'])if($(d)&&$(d).open)$(d).close();const w=S&&S.Job?'Die laufende Berechnung „'+S.Job+'“ wird abgebrochen.':S&&S.Doc&&S.Doc.Hist?'Nicht gespeicherte Änderungen am Bild gehen verloren.':'';if(!w||await ask('Programm beenden?',w,'Beenden')){await flush();gone=true;es.close();await api('quit',{});document.body.replaceChildren(el('p',{style:'margin:auto'},'Das Programm wurde beendet. '));window.close()}}
window.fensterZu=fensterZu;$('#quit').onclick=fensterZu;
addEventListener('contextmenu',e=>{if(e.target.tagName!=='INPUT')e.preventDefault()});addEventListener('keydown',e=>{if(e.key==='F5'||(e.ctrlKey||e.metaKey)&&/^[rpuf]$/i.test(e.key))e.preventDefault()},true);
$('#about').onclick=()=>{const d=$('#dlg');d.className='small';d.onclose=null;d.replaceChildren(el('header',{},'Astronator '+S.Version),el('div',{cls:'dbody'},el('p',{},'Astroaufnahmen stapeln und bearbeiten.'),el('p',{},'Ein Projekt von Sascha Pape, © 2026'),el('p',{style:'color:var(--dim)'},'Freie Software unter der GNU GPL 3, ohne Lizenzschlüssel und ohne jede Gewährleistung. Du darfst sie nach den Regeln dieser Lizenz weitergeben. RAW-Dateien liest die freie Bibliothek LibRaw. Die KI ist fest eingebaut und rechnet ohne Internet auf deinem Computer.'),el('p',{style:'color:var(--dim)'},tr('Prozessor')+': '+S.CPU+' '+tr('Kerne')+', '+S.KI+'. '+tr('Grafikkarte')+': '+(S.GPU?tr(S.GPU):'–')),el('p',{},el('button',{onclick:lizenzen},'Lizenztexte anzeigen'))),el('div',{cls:'dbar'},el('div',{cls:'grow'}),el('button',{cls:'primary',onclick:()=>d.close()},'Schließen')));d.showModal()};
$('#logBtn').onclick=()=>{$('#log').hidden=!$('#log').hidden;logSig='';drawLog()};
let logSig='';function drawLog(){const l=$('#log');if(l.hidden||logSig===S.LK)return;logSig=S.LK;const b=l.scrollHeight-l.scrollTop-l.clientHeight<40||!l.childElementCount;l.replaceChildren(...(S.Log||[]).map(x=>el('div',{cls:'l-'+x.L},el('time',{},x.T),x.S)));if(b)l.scrollTop=l.scrollHeight}
$('#split').addEventListener('pointerdown',e=>{const f=$('#files'),h=f.offsetHeight,y=e.clientY;e.target.setPointerCapture(e.pointerId);e.target.onpointermove=v=>f.style.height=Math.max(60,Math.min(innerHeight-330,h+y-v.clientY))+'px';e.target.onpointerup=()=>{e.target.onpointermove=null;drawChart()}});
addEventListener('keydown',e=>{if($('#dlg').open||$('#dlg2').open||/INPUT|SELECT/.test(e.target.tagName)&&e.target.type!=='checkbox'&&e.target.type!=='range')return;if((e.ctrlKey||e.metaKey)&&e.key==='z'){e.preventDefault();$('#undo').click()}else if((e.ctrlKey||e.metaKey)&&e.key==='y'){e.preventDefault();$('#redo').click()}else if(e.key==='0'&&V.key)fit();else if(e.key==='1'&&V.key)one();else if(e.key==='Escape'){blink=false;setMode('');drawPanel()}else if(e.key==='Delete'&&sel.size&&!S.Job)api('frames',{IDs:[...sel],Action:'remove'})});
function lock(){const j=!!S.Job;document.querySelectorAll('.job').forEach(b=>{if(b.dataset.off===undefined)b.dataset.off=b.disabled?'1':'';b.disabled=j||b.dataset.off==='1'});document.querySelectorAll('#panel input,#panel select').forEach(b=>b.disabled=j);$('#runAll').disabled=j||!L().some(f=>f.On);$('#undo').disabled=j||!(S.Doc&&S.Doc.Hist);$('#redo').disabled=j||!(S.Doc&&S.Doc.Redo);$('#pNew').disabled=$('#pOpen').disabled=j;$('#cmp').disabled=j||src!=='doc'||!(S.Doc&&S.Doc.Hist);$('#blink').disabled=j||L().length<2;$('#undo').title=S.Doc&&S.Doc.Hist?tr('Rückgängig')+': '+tr(S.Doc.Hist.at(-1)):tr('Rückgängig')}
let liveAus=false,jobAlt='';function statTxt(){const last=(S.Log||[]).at(-1);$('#stat').textContent=tr(S.Job?S.ProgTxt:last?last.S:'Bereit')}
let sigT='',sigP='',wasJob='',wasN=0;
async function refresh(){if(gone)return;const keep=S&&setT?S.Set:null;const s=await api('state'+(S?'?f='+S.FK+'&l='+S.LK:''));if(!s)return;const first=!S;if(!first){if(s.FK===S.FK)s.Frames=S.Frames;if(s.LK===S.LK)s.Log=S.Log}if(keep)s.Set=keep;S=s;if(first&&s.Sprache?s.Sprache!==LG:first&&LG==='en')await sprache(s.Sprache||LG);if(s.Job&&!jobAlt)liveAus=false;jobAlt=s.Job;if(s.Live&&!liveAus&&src!=='live'&&!blink)src='live';
 const b=$('#bar');b.classList.toggle('ind',!!s.Job&&s.Prog<0);b.firstChild.style.width=s.Job?Math.max(0,s.Prog)*100+'%':'0';statTxt();$('#cancel').hidden=!s.Job;
 if(!first&&s.JobN!==wasN){wasJob=s.LastJob;if(s.JobErr){toast(s.JobErr);pend=null}else{if(pend){if(pend.after)pend.after();if(['crop','rotate','flip','resize'].includes(pend.id)){rects=[];pts=[]}if(pend.id==='undo'&&s.Doc&&s.Doc.Linear&&!ST.auto){ST={...ST,auto:true};syncStretch()}pend=null}if(wasJob==='Stapeln'){src='doc';ST={...ST0};syncStretch();if(step!=='edit')step='edit'}if(wasJob==='Kanäle kombinieren'){src='doc';step='edit'}}sigP=''}
 wasN=s.JobN;
 const t=s.FK;if(t!==sigT){sigT=t;drawTable()}
 const p=JSON.stringify([s.Doc&&[s.Doc.C,1],s.Results,L().filter(f=>f.Mark).length,s.Set.RefID,s.Set.OutDir,!!s.Doc,s.GPU]);if(p!==sigP||first){sigP=p;if(!$('#panel').contains(document.activeElement)||document.activeElement.tagName==='BUTTON'||first)drawPanel()}
 drawSteps();drawLog();lock();show()}
let rB=false,rA=false;async function pump(){if(rB){rA=true;return}rB=true;do{rA=false;await refresh()}while(rA);rB=false}
syncStretch();const es=new EventSource('/api/events');es.onmessage=pump;es.onerror=()=>{if(!gone&&$('#stat'))$('#stat').textContent=tr('Verbindung zum Programm unterbrochen')};

/* ---------- Ziehen und Ablegen ---------- */
let abP=null,abT=null,abZ=null;
const hatD=e=>e.dataTransfer&&[...e.dataTransfer.types].some(t=>t==='Files'||t==='text/uri-list');
function abZonen(){const Z=[];if(step==='edit'||step==='save')Z.push(['open','Bild öffnen','zum Bearbeiten',1]);if(step==='combine')Z.push(['combo','Zu den Kanälen','einzelne Stapel',1]);Z.push(['auto','Automatisch erkennen','nach Ordner- und Dateinamen',!Z.length],['light','Lights'],['dark','Darks'],['flat','Flats'],['bias','Bias / Offset'],['darkflat','Dark-Flats']);
 $('#drop').replaceChildren(S.Job?el('div',{},el('h1',{},'Gerade läuft eine Berechnung'),el('p',{},'Danach kannst du Dateien ablegen.')):el('div',{},el('h1',{},'Hier ablegen'),el('p',{},'Dateien und ganze Ordner'),el('div',{cls:'z'},Z.map(([t,n,k,w])=>el('div',{cls:w?'w':'','data-t':t},n,k?el('small',{},k):null)))))}
function abEnde(){$('#drop').hidden=true;abZ=null}
addEventListener('dragenter',e=>{if(!hatD(e))return;e.preventDefault();if($('#drop').hidden&&!$('#dlg').open&&!$('#dlg2').open){abT=null;abZonen();$('#drop').hidden=false}});
addEventListener('dragover',e=>{if(!hatD(e))return;e.preventDefault();e.dataTransfer.dropEffect=S.Job?'none':'copy';const z=e.target.closest?e.target.closest('[data-t]'):null;if(z!==abZ){abZ&&abZ.classList.remove('on');z&&z.classList.add('on');abZ=z}});
addEventListener('dragleave',e=>{if(!e.relatedTarget&&(e.clientX<=0||e.clientY<=0||e.clientX>=innerWidth||e.clientY>=innerHeight||e.target===document.documentElement||e.target.id==='drop'))abEnde()});
addEventListener('drop',async e=>{if(!hatD(e))return;e.preventDefault();const t=abZ?abZ.dataset.t:step==='edit'||step==='save'?'open':step==='combine'?'combo':'auto';abEnde();if(S.Job)return;abT=t;
 const wv=window.chrome&&window.chrome.webview;
 if(wv){abP=null;const it=[...e.dataTransfer.items].filter(i=>i.kind==='file'),fs=it.map(i=>i.getAsFile()).filter(Boolean),hs=it.map(i=>i.getAsFileSystemHandle?i.getAsFileSystemHandle().catch(()=>null):null);let o=(await Promise.all(hs)).filter(h=>h&&h.kind==='directory');try{wv.postMessageWithAdditionalObjects('ablage',[...fs,...o])}catch(x){try{wv.postMessageWithAdditionalObjects('ablage',fs)}catch(y){toast('Ablegen klappt mit dieser WebView2-Version nicht. Bitte aktualisiere Microsoft Edge WebView2 oder nimm die Knöpfe.')}}}
 else if(abP)abLos();setTimeout(()=>{if(abT!==null){abT=null;toast('Das Ablegen hat nicht geklappt. Bitte nimm die Knöpfe unter „Dateien“.')}},4000)});
// wird vom Programmfenster mit den vollstaendigen Pfaden aufgerufen
window.ablage=p=>{abP=[...new Set(p)];if(abT!==null)abLos()};
async function abLos(){const p=abP,t=abT;abP=null;abT=null;if(!p||!p.length)return;const pj=p.find(x=>/\.(astronator|fapp)$/i.test(x));if(pj)return loadProj(pj);
 if(t==='open')return p.length===1&&/\.[a-z0-9]{2,5}$/i.test(p[0])?openDoc(p[0]):toast('Zum Öffnen bitte genau ein Bild ablegen.');
 if(t==='combo'){for(const q of p)if(!combo.some(c=>c.p===q))combo.push({p:q,r:guessRole(q)});return drawPanel()}
 await flush();if(await api('add',{Paths:p,Type:t,Session:sess})&&step!=='files')geh('files')}
