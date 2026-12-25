"use strict";
/* Primer arranque, acceso con contraseña, cuenta, historial y administración. Usa lo que define app.js. */

const val=i=>$(i).value.trim(),el=(tag,cls,text)=>{const e=document.createElement(tag);if(cls)e.className=cls;if(text!==undefined)e.textContent=text;return e};
const when=ms=>ms?new Date(ms).toLocaleDateString("es",{day:"numeric",month:"short",year:"numeric"}):"nunca";
const SHORT="La contraseña tiene que tener al menos 8 caracteres.",OFF="No hay conexión con el servidor. Prueba otra vez.";
const why=(e,more={})=>({password:SHORT,login:"El nombre de acceso tiene que tener entre 3 y 32 letras, cifras, puntos o guiones, sin espacios.",name:"Ese nombre no vale. Prueba con otro.",
  exists:"Ese nombre de acceso ya existe.",slow_down:"Demasiados intentos. Espera un minuto.",last_admin:"Tiene que quedar al menos un administrador.",...more}[e.error]||(e.status?"No se ha podido hacer.":OFF));
// Un formulario que no se puede mandar dos veces y enseña lo que haya fallado
function form(id,send,more){
  $(id).onsubmit=async e=>{
    e.preventDefault();const b=$(id).querySelector("button.go");if(b.disabled)return;
    err(id);b.disabled=true;
    try{await send()}catch(x){if(x instanceof Error)console.error(x);err(id,typeof x=="string"?x:why(x,more))}
    b.disabled=false;
  };
}

/* ── Entrar ── */
form("setup",async()=>{
  if($("s-pass").value!==$("s-pass2").value)throw"Las dos contraseñas no son iguales.";
  await api("POST","setup",{code:val("s-code"),login:val("s-login"),name:val("s-name"),password:$("s-pass").value,guests:$("s-guests").checked});
  await boot();
},{code:"Ese código no es. Míralo en la ventana del programa.",done:"Ya hay un administrador. Recarga la página."});
form("login",async()=>{
  await api("POST","session",{login:val("l-login"),password:$("l-pass").value});
  store.set("edu-login",val("l-login"));$("l-pass").value="";await boot();
},{login:"El nombre o la contraseña no son correctos.",blocked:"Esta cuenta está bloqueada. Habla con quien administra el servidor."});
$("tologin").onclick=()=>{wantLogin=true;route()};
$("toguest").onclick=()=>{wantLogin=false;route()};
async function newPassword(o,a,b){
  if($(a).value!==$(b).value)throw"Las dos contraseñas nuevas no son iguales.";
  if($(a).value===$(o).value)throw"La contraseña nueva tiene que ser distinta.";
  await api("POST","me/password",{old:$(o).value,new:$(a).value});
  for(const i of[o,a,b])$(i).value="";
}
const OLD={old:"La contraseña actual no es esa."};
form("change",async()=>{await newPassword("c-old","c-new","c-new2");await boot()},OLD);

/* ── Cuenta ── */
function openAccount(code){
  if(code||$("account").hidden)$("d-code").value=code;   // si ya estaba aquí, no borrar lo escrito
  show("account");$("a-who").textContent=ME.name+" · "+ME.login;err("a-form");
  if(code){history.replaceState(null,"","#/cuenta");focus("d-name")}
  devices();
}
form("a-form",async()=>{await newPassword("a-old","a-new","a-new2");tell("Contraseña cambiada. Se han cerrado las demás sesiones.")},OLD);
async function devices(){
  const box=$("d-list");
  try{
    const d=(await api("GET","me/devices")).devices;
    box.replaceChildren(...d.map(x=>{
      const li=el("li"),w=el("div","w"),b=el("button","","Desvincular");
      w.append(el("b","",x.name),el("small","","Usada por última vez: "+when(x.seen)));
      b.onclick=()=>twice(b,async()=>{await api("DELETE","me/devices/"+x.id);devices()});
      li.append(w,b);return li;
    }));
  }catch(e){box.replaceChildren(el("li","",OFF))}
}
form("d-form",async()=>{
  await api("POST","me/devices",{code:val("d-code"),name:val("d-name")});
  $("d-code").value=$("d-name").value="";tell("Pantalla vinculada. Ya puede jugar con tu cuenta.");devices();
},{expired:"Ese código no es, o ha caducado. Pide otro en la pantalla."});
// Dos toques para lo que no tiene vuelta atrás
function twice(b,f){
  if(b.dataset.sure){clearTimeout(+b.dataset.sure);delete b.dataset.sure;b.textContent=b.dataset.text;b.disabled=true;
    return f().catch(e=>tell(why(e,{self:"No puedes borrarte a ti."}))).finally(()=>b.disabled=false)}
  b.dataset.text=b.textContent;b.textContent="¿Seguro?";b.dataset.sure=setTimeout(()=>{delete b.dataset.sure;b.textContent=b.dataset.text},3000);
}

/* ── Historial ── */
const ENDS={mate:"jaque mate",resign:"rendición",time:"tiempo",absence:"ausencia",stalemate:"rey ahogado",material:"faltan piezas",repetition:"posición repetida",fifty:"50 jugadas",agreed:"acuerdo",closed:"cerrada",cancelled:"anulada",abandoned:"abandonada"};
let last=0;
function openHistory(){show("history");last=0;$("h-list").replaceChildren();more()}
async function more(){
  $("h-more").hidden=true;
  try{
    const d=await api("GET","me/games"+(last?"?before="+last:""));
    $("h-empty").hidden=!!(last||d.games.length);
    for(const g of d.games){
      last=g.at;
      const li=el("li"),w=el("div","w"),see=el("button","","Ver"),a=el("a","button","PGN"),none=["closed","cancelled","abandoned"].includes(g.why);
      const res=none?"Sin resultado":g.win<0?"Tablas":g.win==g.me?"Ganaste":"Perdiste";
      li.className=res=="Ganaste"?"won":res=="Perdiste"?"lost":"";
      li.insertAdjacentHTML("beforeend",svg(g.me==0?"K":"k"));
      w.append(el("b","",res+" contra "+g.names[1-g.me]),el("small","",when(g.at)+" · "+ENDS[g.why]+" · "+g.n+(g.n==1?" jugada":" jugadas")));
      see.onclick=()=>goTo("#/p/"+g.id);see.setAttribute("aria-label","Ver la partida contra "+g.names[1-g.me]);
      a.href="api/v1/games/"+g.id+"/pgn";a.download="";a.setAttribute("aria-label","Descargar en PGN");
      li.append(w,a,see);$("h-list").append(li);
    }
    $("h-more").hidden=!d.more;
  }catch(e){$("h-more").hidden=false;tell(OFF)}
}
$("h-more").onclick=more;

/* ── Administración ── */
let AD=null,USER=null;
async function openAdmin(){show("admin");await refresh();}
async function refresh(){
  try{AD=await api("GET","admin")}catch(e){if(e.status==401||e.status==403)return boot();return tell(OFF)}
  const s=AD.settings;
  $("g-name").value=s.name;$("g-guests").checked=s.guests;
  for(const k of["grace","claim","void","limit"]){
    const box=$("g-"+k);if(![...box.options].some(o=>+o.value===s[k]))box.add(new Option(s[k]+(k=="grace"?" segundos":k=="limit"?".º":" días"),s[k]));
    box.value=s[k];
  }
  $("g-version").textContent="Versión "+AD.version;
  $("g-kick").textContent="Expulsar ya a los invitados ("+AD.guests+")";$("g-kick").disabled=!AD.guests;
  users();
  $("g-games").replaceChildren(...AD.games.map(g=>{
    const li=el("li"),w=el("div","w"),b=el("button","","Cerrar");
    w.append(el("b","",g.names.join(" – ")),el("small","",(g.ph==0?"Busca rival":g.hold?"Suspendida":"En curso")+" · "+g.n+(g.n==1?" jugada":" jugadas")+" · "+when(g.since)));
    b.setAttribute("aria-label","Cerrar la partida de "+g.names.join(" y "));b.onclick=()=>twice(b,async()=>{await api("DELETE","admin/games/"+g.id);refresh()});
    li.append(w,b);return li;
  }));
  $("g-nogames").hidden=!!AD.games.length;
}
function users(){
  const q=plain(val("u-find")),all=AD.users.filter(u=>!q||plain(u.login+" "+u.name).includes(q));
  $("u-list").replaceChildren(...all.map(u=>{
    const li=el("li"),w=el("div","w"),b=el("b","",u.login),go=el("button","","Cambiar");
    for(const[on,t]of[[u.admin,"administra"],[u.blocked,"bloqueado"],[u.change,"contraseña provisional"]])if(on)b.append(el("span","tag",t));
    w.append(b,el("small","","Juega como "+u.name+" · última visita: "+when(u.seen)));
    go.setAttribute("aria-label","Cambiar a "+u.login);go.onclick=()=>edit(u);li.append(w,go);return li;
  }));
  $("u-count").textContent=AD.users.length==1?"1 usuario":AD.users.length+" usuarios";
}
$("u-find").oninput=users;
form("g-form",async()=>{
  const n=i=>+$(i).value;
  await api("PUT","admin/settings",{name:val("g-name"),guests:$("g-guests").checked,grace:n("g-grace"),claim:n("g-claim"),void:n("g-void"),limit:n("g-limit")});
  tell("Guardado.");const d=await api("GET","me");meet(d);refresh();
});
$("g-kick").onclick=()=>twice($("g-kick"),async()=>{await api("DELETE","admin/guests");refresh()});

// Un usuario
function edit(u){
  USER=u;show("edituser");err("edituser");$("e-new").hidden=true;
  $("edituser").querySelector("h1").textContent=u?"Usuario "+u.login:"Nuevo usuario";
  $("e-login").value=u?u.login:"";$("e-name").value=u?u.name:"";$("e-admin").checked=!!(u&&u.admin);$("e-blocked").checked=!!(u&&u.blocked);
  for(const i of["e-more","e-blockedrow"])$(i).hidden=!u;
  $("e-logout").textContent="Cerrar sus sesiones"+(u&&u.devices?" y pantallas ("+u.devices+")":"");
  $("e-delete").hidden=!u||u.id===AD.me;focus("e-login");
}
$("u-new").onclick=()=>edit(null);
$("e-back").onclick=$("k-back").onclick=openAdmin;
form("edituser",async()=>{
  const d={login:val("e-login"),name:val("e-name")||val("e-login"),admin:$("e-admin").checked,blocked:$("e-blocked").checked};
  if(USER){await api("PUT","admin/users/"+USER.id,d);return openAdmin()}
  const u=(await api("POST","admin/users",{users:[d]})).users[0];
  await refresh();edit(AD.users.find(x=>x.login===u.login));secret(u.password);
});
function secret(p){$("e-new").hidden=false;$("e-new").querySelector("b").textContent=p}
$("e-pass").onclick=()=>twice($("e-pass"),async()=>secret((await api("POST","admin/users/"+USER.id+"/password")).password));
$("e-logout").onclick=()=>twice($("e-logout"),async()=>{await api("POST","admin/users/"+USER.id+"/logout");tell("Sesiones cerradas.")});
$("e-delete").onclick=()=>twice($("e-delete"),async()=>{await api("DELETE","admin/users/"+USER.id);openAdmin()});

// Una clase entera: un nombre por línea, o «usuario; nombre; contraseña»
const plain=s=>s.toLowerCase().replace(/ñ/g,"\u0001").normalize("NFD").replace(/[\u0300-\u036f]/g,"").replace(/\u0001/g,"ñ");
function parseClass(text,taken){
  const used=new Set(taken.map(plain)),out=[];
  for(const line of text.split(/\r?\n/)){
    if(!line.trim())continue;
    const c=line.split(/[;\t]|,(?=\s*\S)/).map(x=>x.trim().replace(/^"|"$/g,""));
    let login=c[0],name=c[1]||"";
    if(c.length==1){   // «Ana García López» → ana.garcía, y juega como Ana
      const w=c[0].split(/\s+/);name=w[0];login=plain(w.slice(0,2).join(".")).replace(/[^\p{L}\p{N}._-]/gu,"");
      while(login.length<3)login+="1";
      const base=login;for(let i=2;used.has(plain(login));i++)login=base+i;
    }
    used.add(plain(login));out.push({login,name:name||login,password:c[2]||""});
  }
  return out;
}
$("u-class").onclick=()=>{show("addclass");err("addclass");$("k-text").value="";$("k-done").hidden=true;$("k-form").hidden=false;preview();focus("k-text")};
function preview(){const n=parseClass($("k-text").value,AD.users.map(u=>u.login));$("k-count").textContent=n.length?n.length+(n.length==1?" usuario":" usuarios")+": "+n.slice(0,3).map(x=>x.login).join(", ")+(n.length>3?"…":""):"";return n}
$("k-text").oninput=preview;
form("addclass",async()=>{
  const list=preview();if(!list.length)throw"Escribe al menos un nombre.";if(list.length>200)throw"Como mucho, 200 de una vez.";
  let d;
  try{d=await api("POST","admin/users",{users:list})}
  catch(e){if(e.error=="exists")throw"El usuario "+e.login+" ya existe. No se ha dado de alta a nadie.";if(e.row>=0)throw"Línea de "+(e.login||"…")+": "+why(e)+" No se ha dado de alta a nadie.";throw e}
  $("k-form").hidden=true;$("k-done").hidden=false;
  $("k-table").replaceChildren(...d.users.map((u,i)=>{const r=el("tr");r.append(el("td","",u.login),el("td","",u.name),el("td","pass",u.password||list[i].password));return r}));
});
$("k-print").onclick=()=>print();

boot();   // ya está todo definido
