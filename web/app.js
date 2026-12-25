"use strict";
/* edu-chess: entrada, lobby y partida. El tablero viene de esp32-chess (web/index.html). */
const $=i=>document.getElementById(i),INIT="rnbqkbnrpppppppp"+".".repeat(32)+"PPPPPPPPRNBQKBNR";
const calm=matchMedia("(prefers-reduced-motion:reduce)");
const store={get:k=>{try{return localStorage.getItem(k)||""}catch(e){return ""}},set:(k,v)=>{try{localStorage.setItem(k,v)}catch(e){}}};
const wait=ms=>new Promise(r=>setTimeout(r,ms)),limit=()=>AbortSignal.timeout?AbortSignal.timeout(8000):undefined;
let ME=null,build="";
let ID="",S=null,sAt=0,M=[],H=[2166136261],B=[INIT],view=null,turned=false,loading=false,seen="";
let pend=null,sel=-1,L={},armed="",armT=0,turnWas="";

/* ── Reglas mínimas para repasar jugadas ── */
const sq=s=>(8-s[1])*8+s.charCodeAt(0)-97;
const mv=u=>[sq(u),sq(u.slice(2)),u[4]||""];
function apply(b,u){
  const a=[...b],[f,t,p]=mv(u),c=a[f],l=c.toLowerCase();
  if(l=="p"&&(f-t)%8&&a[t]==".")a[t+(c=="P"?8:-8)]=".";
  if(l=="k"&&Math.abs(t-f)==2){const r=t>f?f+3:f-4;a[(f+t)/2]=a[r];a[r]="."}
  a[t]=p?(c=="P"?p.toUpperCase():p):c;a[f]=".";return a.join("");
}
function hash(h,u){const[f,t,p]=mv(u);for(const b of[f,t,p?p.charCodeAt(0):0])h=Math.imul(h^b,16777619)>>>0;return h}
function cut(n){M.length=n;H.length=n+1;B.length=n+1}
function add(e){const[u,s]=e.split(" ");M.push({u,s});H.push(hash(H[H.length-1],u));B.push(apply(B[B.length-1],u))}

/* ── Servidor ── */
async function api(method,path,body){   // lanza {status,error} si contesta que no
  const r=await fetch("api/v1/"+path,{method,headers:{"X-Edu-Chess":"1"},body:body&&JSON.stringify(body),cache:"no-store",signal:limit()});
  let d={};try{d=await r.json()}catch(e){}
  if(!r.ok)throw{status:r.status,...d};
  return d;
}
function net(t){$("net").hidden=!t;$("net").textContent=t||""}
const LOST="Sin conexión con el servidor. Reintentando…";

// Una sola conexión en directo a la vez: la del lobby o la de la partida. Si se cae, se reintenta cada vez más despacio.
let es=null,heard=0,tries=0,timer=0,line=null;
function follow(path,onData,onGone){line={path,onData,onGone};tries=0;dial()}
function hang(){clearTimeout(timer);if(es){es.close();es=null}}
function quit(){hang();line=null}
function dial(){
  hang();if(!line)return;
  const l=line,mine=es=new EventSource("api/v1/"+l.path),ok=()=>{heard=Date.now();if(tries){tries=0;net("")}};
  heard=Date.now();
  es.onmessage=e=>{if(es!==mine)return;ok();net("");l.onData(JSON.parse(e.data))};
  es.addEventListener("beat",ok);
  es.addEventListener("gone",()=>{if(es!==mine)return;quit();l.onGone()});
  es.onerror=()=>{if(es!==mine)return;hang();check(l)};
}
async function check(l){   // ¿es la conexión, o es que ya no se puede?
  if(tries++)net(LOST);
  try{
    const d=await api("GET","me");
    if(line!==l)return;
    if(d.build!==build)return location.reload();   // hay una página nueva
    if(!d.name||d.change){quit();meet(d);return route()}
    if(l.onGone&&ID)try{await api("GET","games/"+ID+"/moves")}catch(e){if(e.status==404&&line===l){quit();return l.onGone()}}
  }catch(e){}
  if(line===l)timer=setTimeout(dial,Math.min(8000,400*2**Math.min(tries,5)));
}
setInterval(()=>{if(es&&Date.now()-heard>25000){tries++;net(LOST);dial()}},3000);
addEventListener("online",()=>{if(line&&!es)dial()});

/* ── Dónde estamos ── */
const show=i=>{for(const x of["setup","gate","login","change","lobby","new","code","history","account","admin","edituser","addclass","game"])$(x).hidden=x!==i;scrollTo(0,0)};
const mouse=matchMedia("(hover:hover)"),focus=i=>{if(mouse.matches)$(i).focus()};   // en un móvil, que no salte el teclado
let INFO={},wantLogin=false;
function meet(d){INFO=d;ME=d.name?d:null;for(const e of document.querySelectorAll(".server"))e.textContent=d.server||"edu-chess"}
async function boot(){
  try{const d=await api("GET","me");build=d.build;meet(d);net("");route()}
  catch(e){net(LOST);setTimeout(boot,2000)}
}
function route(){
  quit();ID="";S=null;$("promo").hidden=true;document.title=INFO.server||"edu-chess";
  const h=location.hash;
  if(INFO.setup){
    show("setup");const c=h.match(/^#\/setup\/(\w+)$/);if(c){$("s-code").value=c[1];history.replaceState(null,"","#/")}
    return focus(c?"s-login":"s-code");
  }
  if(!ME){
    const guest=INFO.guests&&!wantLogin;show(guest?"gate":"login");$("toguest").hidden=!INFO.guests;
    if(guest)$("name").value=store.get("edu-nombre");else $("l-login").value=store.get("edu-login");
    return focus(guest?"name":"l-login");
  }
  if(ME.change){show("change");return focus("c-old")}
  const m=h.match(/^#\/p\/([a-z0-9]+)$/),c=h.match(/^#\/c\/([\w-]+)$/),v=h.match(/^#\/vincular\/(\w+)$/);
  if(m)return openGame(m[1]);
  if(!ME.guest&&(h=="#/cuenta"||v))return openAccount(v?v[1]:"");
  if(!ME.guest&&h=="#/historial")return openHistory();
  if(ME.admin&&h=="#/admin")return openAdmin();
  openLobby();
  if(c){history.replaceState(null,"","#/");enterCode(c[1])}
}
const goTo=h=>{if(location.hash===h)route();else location.hash=h};
addEventListener("hashchange",route);
const err=(f,t)=>$(f).querySelector(".err").textContent=t||"";

$("gate").onsubmit=async e=>{
  e.preventDefault();if($("enter").disabled)return;
  const n=$("name").value.trim();err("gate");
  if(!n){err("gate","Escribe un nombre.");return $("name").focus()}
  $("enter").disabled=true;
  try{await api("POST","guest",{name:n});store.set("edu-nombre",n);await boot()}
  catch(x){if(x.error=="no_guests"){await boot();return $("enter").disabled=false}
    err("gate",x.error=="name"?"Ese nombre no vale. Prueba con otro.":x.status==429?"Hay mucha gente entrando. Espera unos segundos.":"No hay conexión con el servidor. Prueba otra vez.")}
  $("enter").disabled=false;
};

/* ── Lobby ── */
let LS=null,joining=false;
function openLobby(){
  show("lobby");$("who").textContent=ME.name;$("links").hidden=ME.guest;$("toadmin").hidden=!ME.admin;armed="";exitText();follow("lobby/events",d=>{LS=d;lobby()})}
let showHeld=false;
const clockText=m=>m?m+" min cada uno":"sin reloj";
function row(g,mine){
  const li=document.createElement("li"),w=document.createElement("div"),b=document.createElement("b"),s=document.createElement("small"),go=document.createElement("button");
  const waiting=g.ph==0;
  if(g.color<0){const i=document.createElement("i");i.className="any";li.append(i)}else li.insertAdjacentHTML("beforeend",svg(g.color==0?"K":"k"));
  if(g.names){   // de otras personas
    b.textContent=g.names[0]+" – "+g.names[1];s.textContent=(g.n?g.n==1?"1 jugada":g.n+" jugadas":"Sin empezar")+" · "+clockText(g.min);
    w.className="w";w.append(b,s);li.replaceChildren(w);
    if(g.see){go.textContent="Mirar";go.setAttribute("aria-label","Mirar la partida de "+g.names.join(" y "));go.onclick=()=>goTo("#/p/"+g.id);li.append(go)}
    else{const k=document.createElement("span");k.textContent="🔒";k.title="No se puede mirar";k.setAttribute("role","img");k.setAttribute("aria-label","No se puede mirar");li.append(k)}
    return li;
  }
  w.className="w";b.textContent=mine&&waiting?"Esperando rival":mine?"Contra "+g.rival:g.rival;
  if(g.guest&&!(mine&&waiting)){const t=document.createElement("span");t.className="tag";t.textContent="invitado";b.append(t)}
  const col=mine&&waiting?{0:"Negras",1:"Blancas"}[g.color]||"Color al azar":{0:"Juegas con blancas",1:"Juegas con negras"}[g.color]||"Color al azar";
  s.textContent=mine&&!waiting?(g.here?g.hold?"¡"+g.rival+" te espera!":g.turn?"¡Te toca!":"Le toca a "+g.rival:g.hold?"Suspendida: "+g.rival+" no está":g.rival+" no está ahora")+" · "+clockText(g.min):(g.code?"Con código · ":"")+col+" · "+clockText(g.min);
  w.append(b,s);go.textContent=mine?waiting?"Abrir":"Continuar":"Jugar";go.className=mine&&waiting?"":"go";go.disabled=joining;
  go.setAttribute("aria-label",mine?go.textContent+": "+b.textContent:"Jugar contra "+g.rival);
  go.onclick=()=>mine?goTo("#/p/"+g.id):join(g);
  li.classList.toggle("turn",!!(mine&&g.turn));li.append(w,go);return li;
}
// Las filas que no cambian se quedan como están: si se rehicieran justo al pulsar un botón, se perdería la pulsación
let made=new Map();
function fillRows(ul,games,mine,keep){
  const want=games.map(g=>{const k=mine+"|"+joining+"|"+JSON.stringify(g),li=made.get(k)||row(g,mine);keep.set(k,li);return li});
  if(want.length!==ul.children.length||want.some((li,i)=>ul.children[i]!==li))ul.replaceChildren(...want);
}
function lobby(){
  if(!LS)return;
  const had=document.activeElement&&document.activeElement.getAttribute("aria-label"),keep=new Map();
  $("mine").hidden=!LS.mine.length;fillRows($("mine").querySelector("ul"),LS.mine,true,keep);
  fillRows($("open").querySelector("ul"),LS.open,false,keep);$("open").querySelector(".empty").hidden=!!LS.open.length;
  $("playing").hidden=!LS.live.length;fillRows($("playing").querySelector("ul"),LS.live,false,keep);
  $("held").hidden=!LS.held.length;$("showheld").textContent=(showHeld?"▾ Ocultar":"▸ Mostrar")+" suspendidas ("+LS.held.length+")";$("showheld").setAttribute("aria-expanded",showHeld);
  const h=$("held").querySelector("ul");h.hidden=!showHeld;fillRows(h,LS.held,false,keep);
  made=keep;
  if(had&&document.activeElement.getAttribute("aria-label")!==had){const b=[...$("lobby").querySelectorAll(".list button")].find(x=>x.getAttribute("aria-label")===had);if(b)b.focus()}   // no perder el sitio con el teclado
}
$("showheld").onclick=()=>{showHeld=!showHeld;lobby()};
let hint=0;
function tell(t){net(t);clearTimeout(hint);hint=setTimeout(()=>{if($("net").textContent===t)net("")},4000)}
const noJoin=e=>({taken:"Otra persona ha entrado antes.",not_found:"Esa partida ya no está.",busy:"Tienes otra partida a medias. Acábala antes.",own:"Esa partida es tuya.",users:"Solo pueden entrar usuarios.",no_guests:"Ahora mismo no se admiten invitados.",many:"Tienes demasiadas partidas suspendidas. Acaba alguna antes.",slow_down:"Demasiados intentos. Espera un poco."}[e.error]||"No se ha podido entrar. Prueba otra vez.");
async function enterCode(c){
  err("code");$("codetext").value=c;$("code").hidden=false;$("docode").disabled=true;
  try{const g=await api("GET","codes/"+encodeURIComponent(c));await api("POST","games/"+g.id+"/join");goTo("#/p/"+g.id)}
  catch(e){if(e.error=="own")return goTo("#/");err("code",e.status==404?"Ninguna partida espera con ese código.":noJoin(e))}
  finally{$("docode").disabled=false}
}
$("havecode").onclick=()=>{err("code");$("codetext").value="";$("code").hidden=false;$("codetext").focus()};
$("nocode").onclick=()=>{$("code").hidden=true;$("havecode").focus()};
$("code").onsubmit=e=>{e.preventDefault();const c=$("codetext").value.trim();if(c&&!$("docode").disabled)enterCode(c)};
async function join(g){
  if(joining)return;joining=true;lobby();
  try{await api("POST","games/"+g.id+"/join");joining=false;return goTo("#/p/"+g.id)}
  catch(e){tell(noJoin(e))}
  joining=false;lobby();
}
$("create").onclick=()=>{
  err("new");const c=store.get("edu-color")||"0",m=store.get("edu-min")||"0";
  $("onlyusers").hidden=ME.guest;
  for(const[n,v]of[["color",c],["min",m],["watch",store.get("edu-watch")||"0"],["play","all"]]){const r=document.querySelector(`input[name=${n}][value="${v}"]`);if(r)r.checked=true}
  $("new").hidden=false;$("new").querySelector("input:checked").focus();
};
$("nonew").onclick=()=>{$("new").hidden=true;$("create").focus()};
$("new").onsubmit=async e=>{
  e.preventDefault();if($("donew").disabled)return;
  const v=n=>document.querySelector(`input[name=${n}]:checked`).value;store.set("edu-color",v("color"));store.set("edu-min",v("min"));store.set("edu-watch",v("watch"));$("donew").disabled=true;
  try{const g=await api("POST","games",{color:+v("color"),minutes:+v("min"),watch:+v("watch"),users:v("play")=="users",private:v("play")=="code"});goTo("#/p/"+g.id)}
  catch(x){err("new",x.error=="busy"?"Ya tienes una partida a medias. Acábala o sal de ella antes.":x.error=="many"||x.error=="no_guests"?noJoin(x):x.error=="full"?"Hay demasiadas partidas. Prueba más tarde.":"No se ha podido crear. Prueba otra vez.")}
  $("donew").disabled=false;
};
function exitText(){$("logout").textContent=armed=="logout"?LS&&LS.mine.length&&ME&&ME.guest?"¿Y tus partidas?":"¿Seguro?":"Salir"}
$("logout").onclick=()=>sure("logout",async()=>{
  try{await api("DELETE","session");wantLogin=!ME.guest;ME=null;history.replaceState(null,"","#/");await boot()}catch(e){tell("No se ha podido salir. Prueba otra vez.")}
});

/* ── La partida ── */
function openGame(id){
  ID=id;S=null;M=[];H=[2166136261];B=[INIT];view=null;turned=false;pend=null;sel=-1;L={};armed="";turnWas="";
  $("status").textContent="Conectando…";$("last").textContent=$("note").textContent="";$("ask").hidden=true;list(0);show("game");
  follow("games/"+id+"/events",onState,()=>{goTo("#/");tell("Esa partida ya no está.")});
}
function fits(){   // ¿encaja la lista con el estado? Si solo falta la última jugada, se añade
  const n=S.n;
  if(H[n]===S.h){cut(n);return true}
  if(n&&S.m&&H.length>=n&&hash(H[n-1],S.m.split(" ")[0])===S.h){cut(n-1);add(S.m);return true}
  return false;
}
async function onState(d){
  const id=ID;if(d.id!==id)return;
  if(S&&d.v<S.v)return;
  if(d.next&&d.me>=0&&!(S&&S.next))return goTo("#/p/"+d.next);   // empieza la revancha
  S=d;sAt=performance.now();L={};
  d.l.split(" ").forEach(t=>{if(t)L[sq(t)]=t.slice(2).match(/../g).map(sq)});
  if(pend&&pend.v!==d.v)pend=null;
  if(sel>=0&&!L[sel])pick(-1);
  if(!fits()&&!loading){
    loading=true;
    try{for(let i=0;i<4&&ID===id&&!fits();i++){if(i)await wait(300);const r=await api("GET","games/"+id+"/moves");if(ID!==id)break;cut(0);if(r.m)r.m.split(",").forEach(add)}}catch(e){}
    loading=false;
    if(ID!==id)return;
  }
  if(view!==null&&view>=M.length)view=null;
  draw();
  const turn=d.l?d.id+"/"+d.v:"";
  if(turn&&turn!==turnWas&&navigator.vibrate)try{navigator.vibrate(60)}catch(e){}
  turnWas=turn;
}
// Señales de vida: sin ellas, el servidor para el reloj y espera. Con la pestaña oculta el navegador deja mandar muchas menos, y se avisa.
const alive=()=>{if(ID&&es&&S&&S.ph<2&&(S.me>=0||S.ph==0))fetch("api/v1/games/"+ID+"/ping",{method:"POST",headers:{"X-Edu-Chess":"1"},body:JSON.stringify({hidden:document.hidden}),keepalive:true}).catch(()=>{})};
setInterval(alive,4000);
setInterval(()=>{if(S&&S.run&&S.w==(S.me==0)&&S.left[S.me]<=performance.now()-sAt)alive()},700);   // a cero, solo espera a saber que seguimos aquí
document.addEventListener("visibilitychange",()=>{alive();if(!document.hidden&&line&&(!es||Date.now()-heard>11000)){tries=0;dial()}});

async function order(what,m){   // repetirla no hace nada: el servidor sabe si ya estaba hecha
  if(!S)return"closed";
  const id=ID,o={do:what,v:S.v,m};
  for(let i=0;i<4&&ID===id;i++){try{return(await api("POST","games/"+id+"/cmd",o)).r}catch(e){if(e.status==404||e.status==401)return"closed";await wait(400*(i+1))}}
  return"lost";
}
const free=()=>S&&S.ph==1&&view===null&&!pend&&es&&S.l;
function pick(s){sel=s;document.querySelectorAll(".sel,.dot,.ring").forEach(e=>e.remove());if(s<0||!L[s])return;
  const f=down(),put=(t,c,first)=>{const e=document.createElement("div");e.className=c;place(e,t,f);first?$("board").prepend(e):$("board").append(e)};
  put(s,"sel",true);const b=B[M.length];L[s].forEach(t=>put(t,b[t]=="."?"dot":"ring"));
}
async function play(u){
  pend={u,v:S.v};pick(-1);$("promo").hidden=true;draw();
  const mine=pend,r=await order("move",u);
  if(r!="ok"&&r!="repeated"&&pend===mine){pend=null;draw();if(r=="lost")tell("No ha llegado la jugada. Prueba otra vez.")}
}
const nm=s=>"abcdefgh"[s%8]+(8-(s>>3));
$("board").onclick=e=>{
  if(!free())return;
  const r=$("board").getBoundingClientRect(),x=Math.min(7,Math.max(0,(e.clientX-r.left)/r.width*8|0)),y=Math.min(7,Math.max(0,(e.clientY-r.top)/r.height*8|0)),s=down()?63-y*8-x:y*8+x;
  if(sel>=0&&L[sel]&&L[sel].includes(s)){
    const u=nm(sel)+nm(s),c=B[M.length][sel];
    if(c.toLowerCase()!="p"||(s>7&&s<56))return play(u);
    $("promo").querySelector("div").replaceChildren(...["q","r","b","n"].map((k,i)=>{const b=document.createElement("button");b.innerHTML=svg(c=="P"?k.toUpperCase():k);b.setAttribute("aria-label",["Dama","Torre","Alfil","Caballo"][i]);b.onclick=()=>play(u+k);return b}));
    $("promo").hidden=false;$("promo").querySelector("button").focus();return;
  }
  pick(L[s]&&s!==sel?s:-1);
};
$("nopromo").onclick=()=>{$("promo").hidden=true;pick(-1)};
function sure(b,f){   // dos toques para lo que no tiene vuelta atrás
  if(armed===b){armed="";clearTimeout(armT);f()}
  else{armed=b;clearTimeout(armT);armT=setTimeout(()=>{armed="";controls()},3000)}
  controls();
}
$("undo").onclick=()=>order("undo");
$("resign").onclick=()=>{
  if(S.ph==0)return sure("resign",async()=>{try{await api("DELETE","games/"+ID);goTo("#/")}catch(e){tell("No se ha podido cancelar.")}});
  sure("resign",()=>order("resign"));
};
$("leave").onclick=()=>goTo("#/");
$("askyes").onclick=()=>order(S.u==2?"yes":"drawyes");$("askno").onclick=()=>order(S.u==2?"no":"drawno");
$("draw").onclick=()=>order("draw");
$("again").onclick=async()=>{const x=await order("again");if(x=="lost")tell("No se puede empezar la revancha: alguno de los dos tiene otra partida a medias.")};
$("claim").onclick=()=>sure("claim",()=>order("claim"));$("void").onclick=()=>sure("void",()=>order("void"));
$("copy").onclick=async()=>{
  const u=location.origin+location.pathname+"#/c/"+S.code;
  try{await navigator.clipboard.writeText(u);tell("Enlace copiado. Mándaselo a tu rival.")}
  catch(e){prompt("Copia este enlace y mándaselo a tu rival:",u)}   // sin HTTPS, el navegador no deja copiar solo
};
function controls(){
  exitText();
  if(!S)return;
  const over=S.ph==2,mine=S.me>=0,his=mine?S.names[1-S.me]:"",hide=(i,h)=>$(i).hidden=h;
  $("board").classList.toggle("mine",S.ph==1&&mine);
  hide("ask",S.u!=2&&S.d!=2);$("ask").firstElementChild.textContent=S.u==2?his+" quiere deshacer su última jugada. ¿Le dejas?":his+" ofrece tablas: ni ganáis ni perdéis. ¿Aceptas?";
  hide("undo",S.ph!=1||!mine);$("undo").disabled=!S.cu;
  hide("draw",S.ph!=1||!mine);$("draw").disabled=!S.cd;
  hide("resign",over||S.ph==1&&!mine);$("resign").textContent=armed=="resign"?"¿Seguro?":S.ph==0||!S.n?"Cancelar":"Rendirse";
  hide("again",!over||!mine||S.why=="cancelled"||S.why=="abandoned");$("again").disabled=!!(S.r&1)||!!S.next;
  hide("gone",!S.claim);$("claim").textContent=armed=="claim"?"¿Seguro?":"Darla por ganada";$("void").textContent=armed=="void"?"¿Seguro?":"Anularla";
  hide("share",!S.code);$("share").firstElementChild.textContent=S.code||"";
  $("leave").textContent=S.ph==0?"Inicio":"Salir";
  const days=ms=>{const d=Math.ceil(ms/864e5);return d>1?d+" días":Math.ceil(ms/36e5)+" h"};
  const t=!mine?S.ph==1&&S.hold?"Partida suspendida: falta alguien.":""
    :S.u==1?"Le has pedido deshacer a "+his+"…":S.u==3?his+" prefiere no deshacer":S.d==1?"Le has ofrecido tablas a "+his+"…":S.d==3?his+" prefiere seguir jugando"
    :over?S.r==1?"Esperando a que "+his+" quiera la revancha…":S.r==2?"¡"+his+" quiere la revancha!":""
    :S.ph==1&&!S.here[1-S.me]?S.claim?his+" lleva demasiado tiempo sin venir. Tú decides:":S.hold?"Partida suspendida. Puedes salir y empezar otra: esta se queda guardada."+(S.due?" Si no vuelve en "+days(S.due)+", podrás darla por ganada.":"")
      :S.min&&S.n?S.spent[1-S.me]?"Se ha cortado otra vez, y su reloj ya no se para.":"Se ha cortado. El reloj está parado hasta que vuelva.":his+" no está ahora mismo."
    :S.spent[S.me]&&S.min&&!over?"Te has cortado varias veces: si vuelve a pasar, tu reloj no se parará.":"";
  if($("note").textContent!==t)$("note").textContent=t;
}

/* ── Textos ── */
const P={C:"Caballo",A:"Alfil",T:"Torre",D:"Dama",R:"Rey"};
function say(s){   // "Cxf3+" → "Caballo captura en f3, jaque"
  const end=s.endsWith("#")?", ¡jaque mate!":s.endsWith("+")?", ¡jaque!":"";
  s=s.replace(/[+#]/,"");
  if(s[0]=="O")return(s.length>3?"Enroque largo":"Enroque corto")+end;
  const[a,pr]=s.split("=");
  return(P[a[0]]||"Peón")+(a.includes("x")?" captura en ":" a ")+a.slice(-2)+(pr?" y se convierte en "+P[pr].toLowerCase():"")+end;
}
function status(){
  if(S.ph==0)return"Esperando rival…";
  const w=S.names,t=S.w==!pend?0:1,me=S.me,his=w[1-me],lose=S.win<0?"":w[1-S.win];
  if(S.ph==2&&me<0&&S.win>=0)return{mate:"¡Jaque mate!",time:"A "+lose+" se le acabó el tiempo.",resign:lose+" se rinde.",absence:lose+" no ha vuelto."}[S.why]+" Gana "+w[S.win]+".";
  if(S.ph==2){
    const won=S.win==me?"¡Has ganado!":"Gana "+his+".";
    switch(S.why){
      case"mate":return"¡Jaque mate! "+won;
      case"time":return(S.win==me?"A "+his+" se le acabó el tiempo. ":"Se te acabó el tiempo. ")+won;
      case"resign":return(S.win==me?his+" se rinde. ":"Te has rendido. ")+won;
      case"absence":return(S.win==me?his+" no ha vuelto. ":"No volviste a tiempo. ")+won;
      case"agreed":return"Tablas de mutuo acuerdo";
      case"abandoned":return"Partida anulada: no volvió nadie";
      case"stalemate":return"Tablas: rey ahogado";
      case"material":return"Tablas: faltan piezas para ganar";
      case"repetition":return"Tablas: posición repetida";
      case"fifty":return"Tablas: 50 jugadas sin avanzar";
      default:return"Partida cancelada";
    }
  }
  const c=S.k&&!pend?"¡Jaque! ":"";
  return c+(t==me?"¡Te toca!":"Le toca a "+w[t]);
}

/* ── Dibujo ── */
const svg=c=>`<svg viewBox="0 0 45 45"><use href="#${c<"a"?"w":"b"}${c.toUpperCase()}"/></svg>`;
let pcs=[],lastFlip=null;   // {s,c,el}
const down=()=>(S.ph==0?S.want==2:S.me==1)!=turned;
const place=(el,s,f)=>{const x=s%8,y=s>>3;el.style.transform=`translate(${(f?7-x:x)*100}%,${(f?7-y:y)*100}%)`};
function pieces(b,f){
  const need=[];
  let free=pcs.filter(p=>b[p.s]!==p.c);
  const kept=pcs.filter(p=>b[p.s]===p.c),has=new Set(kept.map(p=>p.s));
  for(let s=0;s<64;s++)if(b[s]!="."&&!has.has(s))need.push(s);
  for(const s of need){   // la pieza igual más cercana se desliza; si no hay, un peón que corona; si no, aparece
    const d=p=>Math.max(Math.abs(p.s%8-s%8),Math.abs((p.s>>3)-(s>>3)));
    const c=b[s],same=free.filter(p=>p.c===c).sort((x,y)=>d(x)-d(y))[0]||free.find(p=>p.c===(c<"a"?"P":"p")&&d(p)==1&&(s<8||s>55));
    let p=same;
    if(p)free=free.filter(x=>x!==p);
    else{p={el:document.createElement("div")};p.el.className="pc";$("board").append(p.el);place(p.el,s,f)}
    if(p.c!==c)p.el.innerHTML=svg(c);
    p.el.classList.add("up");setTimeout(()=>p.el.classList.remove("up"),300);
    p.s=s;p.c=c;kept.push(p);
  }
  free.forEach(p=>calm.matches?p.el.remove():setTimeout(()=>p.el.remove(),200));
  pcs=kept;pcs.forEach(p=>place(p.el,p.s,f));
}
function marks(u,k,f){
  document.querySelectorAll(".hl,.chk").forEach(e=>e.remove());
  const put=(s,c)=>{const e=document.createElement("div");e.className=c;place(e,s,f);$("board").prepend(e)};
  if(k>=0)put(k,"chk");
  if(u){const[a,b]=mv(u);put(a,"hl");put(b,"hl")}
}
function coords(f){
  if(lastFlip===f)return;lastFlip=f;
  document.querySelectorAll(".co").forEach(e=>e.remove());
  for(let i=0;i<8;i++)for(const file of[0,1]){
    const e=document.createElement("div"),s=file?56+i:i*8,v=f?63-s:s;
    e.className="co"+(file?" f":"");e.textContent=file?"abcdefgh"[v%8]:8-(v>>3);
    e.style.color=((s>>3)+s%8)%2?"var(--light)":"var(--dark)";place(e,s,false);$("board").append(e);
  }
}
const N0={p:8,n:2,b:2,r:2,q:1},VAL={p:1,n:3,b:3,r:5,q:9};
function taken(b){   // [comidas por las blancas, por las negras] y ventaja de las blancas
  const c={};for(const x of b)c[x]=(c[x]||0)+1;
  const o=[[],[]];let adv=0;
  [0,1].forEach(w=>{
    const k=p=>w?p.toUpperCase():p,n=p=>c[k(p)]||0;
    let pr=0;for(const p of"nbrq")pr+=Math.max(0,n(p)-N0[p]);   // las de más son peones coronados
    for(const p of"qrbnp"){const miss=N0[p]-n(p)-(p=="p"?pr:0);for(let i=0;i<miss;i++)o[w].push(k(p));adv+=(w?1:-1)*n(p)*VAL[p]}
  });
  return[o,adv];
}
const fmt=ms=>{const s=Math.max(0,Math.ceil(ms/1000));return(s/60|0)+":"+String(s%60).padStart(2,"0")};
function clocks(){
  if(!S)return;
  const f=down(),min=S.min,run=S.run;
  ["top","bot"].forEach((id,i)=>{
    const side=(i==0)!=f?1:0,e=$(id).querySelector(".clock"),on=run&&side==(S.w?0:1);
    e.hidden=!min;if(!min)return;
    const left=S.left[side]-(on?performance.now()-sAt:0),t=fmt(left);
    if(e.textContent!==t)e.textContent=t;
    e.className="clock"+(on?left<20000?" low":" run":"");
  });
}
setInterval(()=>{if(S&&S.run&&!document.hidden)clocks()},200);

function draw(){
  if(!S)return;
  const f=down(),n=view===null?S.n:view,mv1=view===null&&pend,b=mv1?apply(S.b,pend.u):view===null?S.b:B[view],m=mv1?[pend.u,""]:view===null?(S.m?S.m.split(" "):null):n?[M[n-1].u,M[n-1].s]:null;
  const white=mv1?!S.w:view===null?S.w:n%2==0,chk=mv1?false:!!m&&/[+#]$/.test(m[1]);
  coords(f);pieces(b,f);marks(m&&m[0],chk?b.indexOf(white?"K":"k"):-1,f);
  const[tk,adv]=taken(b);
  ["top","bot"].forEach((id,i)=>{
    const side=(i==0)!=f?1:0,e=$(id),a=side?-adv:adv,mineSide=S.ph==0?(S.want==2?1:0):S.me,name=S.ph==0?side==mineSide?S.names[0]:"¿Quién será?":S.names[side];
    e.classList.toggle("turn",view===null&&S.ph==1&&(side==0)==white);
    e.querySelector(".face").textContent=S.ph==1&&!S.here[side]&&side!=S.me?"💤":side==0?"🙂":"😎";
    e.querySelector(".name").textContent=name+(side==mineSide?" (tú)":"");
    e.querySelector(".caps").innerHTML=tk[side].map(svg).join("")+(a>0?`<b>+${a}</b>`:"");
  });
  const t=view===null?status():"Repasando: jugada "+n+" de "+M.length;
  if($("status").textContent!==t)$("status").textContent=t;
  const l=S.ph==0?S.code?"Dile este código a tu rival y deja la página abierta:":"Ya sale en la lista. Deja esta página abierta.":m&&m[1]?say(m[1]):"";
  const eye=S.eyes&&S.ph==1?(l?" · ":"")+"👁 "+S.eyes+" mirando":"";
  if($("last").textContent!==l+eye)$("last").textContent=l+eye;
  $("board").setAttribute("aria-label","Tablero. "+(m&&m[1]?"Última jugada: "+say(m[1]):"Posición inicial"));
  document.title=status().replace("…","")+" · edu-chess";
  $("live").hidden=view===null;
  $("first").disabled=$("prev").disabled=n<1||!M.length;$("next").disabled=$("end").disabled=view===null;
  clocks();list(n);controls();
}
let rows=[];
function list(n){
  const box=$("moves"),same=M.map(m=>m.s).join()
  if(same!==seen){
    let k=0;while(k<rows.length&&k<M.length&&rows[k].s===M[k].s)k++;
    while(rows.length>k){const r=rows.pop();r.el.remove();if(r.no)r.no.remove()}
    for(;k<M.length;k++){
      const r={s:M[k].s,el:document.createElement("button")},i=k+1;
      if(k%2==0){r.no=document.createElement("span");r.no.textContent=k/2+1+".";box.append(r.no)}
      r.el.textContent=r.s;r.el.setAttribute("aria-label",say(r.s));r.el.onclick=()=>go(i);box.append(r.el);rows.push(r);
    }
    seen=same;
  }
  const old=box.querySelector("[aria-current]"),cur=rows[n-1]&&rows[n-1].el;
  if(old!==cur){
    if(old)old.removeAttribute("aria-current");
    if(cur){cur.setAttribute("aria-current","true");const y=cur.offsetTop-box.offsetTop;   // solo se desplaza la lista, no la página
      if(y<box.scrollTop||y+cur.offsetHeight>box.scrollTop+box.clientHeight)box.scrollTop=y-box.clientHeight/2}
  }
}
function go(n){if(!S)return;pick(-1);view=n>=M.length?null:Math.max(0,n);draw()}
const pos=()=>view===null?M.length:view;
$("first").onclick=()=>go(0);$("prev").onclick=()=>go(pos()-1);$("next").onclick=()=>go(pos()+1);$("end").onclick=$("live").onclick=()=>go(1e9);
$("flip").onclick=()=>{pick(-1);turned=!turned;if(S)draw()};
addEventListener("keydown",e=>{
  if(e.key=="Escape"){if(!$("promo").hidden)return $("nopromo").click();if(!$("new").hidden)return $("nonew").click();if(!$("code").hidden)return $("nocode").click()}
  if($("game").hidden||!$("promo").hidden||e.ctrlKey||e.metaKey||e.altKey)return;
  const a={ArrowLeft:"prev",ArrowRight:"next",Home:"first",End:"end",f:"flip"}[e.key];if(a&&!$(a).disabled){e.preventDefault();$(a).click()}
});
addEventListener("pagehide",hang);
addEventListener("pageshow",e=>{if(e.persisted&&line)dial()});
