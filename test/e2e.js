// Prueba con navegadores de verdad: Ana en un ordenador y Luis en un móvil. node test/e2e.js [carpeta de capturas]
// Necesita Go, Chrome y puppeteer (npm i -g puppeteer).
const { execSync, spawn } = require('child_process'), fs = require('fs'), os = require('os'), path = require('path');
const load = m => { try { return require(m); } catch { return require(path.join(execSync('npm root -g').toString().trim(), m)); } };
const pp = load('puppeteer'), ROOT = path.resolve(__dirname, '..'), OUT = process.argv[2] || '';
const TMP = fs.mkdtempSync(path.join(os.tmpdir(), 'edu-chess-')), PORT = 8190, URL = `http://localhost:${PORT}/`, BIN = path.join(TMP, 'edu-chess' + (process.platform === 'win32' ? '.exe' : ''));
const zz = ms => new Promise(r => setTimeout(r, ms));
const DESK = { width: 1100, height: 720 }, PHONE = { width: 360, height: 640, deviceScaleFactor: 2, isMobile: true, hasTouch: true };
let srv, br, n = 0, said = '';   // said: lo que enseña el programa en su ventana
const ok = (c, t) => { if (!c) throw new Error('FALLO: ' + t); n++; console.log('  ok', t); };

async function serve() {
  srv = spawn(BIN, ['-addr', `localhost:${PORT}`, '-data', path.join(TMP, 'datos')], { stdio: ['ignore', 'pipe', 'inherit'] });
  srv.stdout.on('data', d => said += d);
  for (let i = 0; i < 60; i++) { try { if ((await fetch(URL)).ok) return; } catch {} await zz(100); }
  throw new Error('el servidor no arranca');
}
const bad = [];
async function visit(name, vp) {
  const p = await (await br.createBrowserContext()).newPage();
  await p.setViewport(vp);
  p.on('pageerror', e => bad.push(name + ': ' + e.message));
  p.on('console', m => { if (m.type() === 'error' && !/ERR_|Failed to load|EventSource/.test(m.text())) bad.push(name + ': ' + m.text()); });
  await p.goto(URL);
  return p;
}
const seen = (p, s) => p.waitForSelector(s + ':not([hidden])', { timeout: 6000 }).catch(async () => { await shot(p, 'fallo'); throw new Error('no aparece ' + s + '. ' + await p.evaluate(() => [...document.querySelectorAll('.err')].map(e => e.textContent).join('|'))); });
async function fill(p, o) { for (const [k, v] of Object.entries(o)) { await p.$eval('#' + k, e => e.value = ''); await p.type('#' + k, v); } }
const full = (p, name) => OUT && p.screenshot({ path: path.join(OUT, name + '.png'), fullPage: true });

// Primer arranque, alta de una clase y primera entrada de un alumno
async function accounts() {
  const m = await visit('Marta', { width: 760, height: 720 });
  await seen(m, '#setup');
  await fill(m, { 's-code': 'nada', 's-login': 'marta', 's-name': 'Marta', 's-pass': 'contraseña1', 's-pass2': 'contraseña1' }); await m.click('#s-guests');
  await m.click('#setup .go'); await until(m, '#setup .err', 'Ese código no es');
  await fill(m, { 's-code': said.match(/Código: (\w+)/)[1] }); await shot(m, 'asistente');
  await m.click('#setup .go'); await seen(m, '#lobby'); ok(await m.$eval('#toadmin', e => !e.hidden), 'el asistente crea la administradora');
  await m.click('#toadmin'); await seen(m, '#admin'); await m.waitForSelector('#u-list li');
  await m.click('#u-class'); await m.type('#k-text', 'Leo Ñúñez\nAna García\nana garcía\nnora; Nora; ballena-azul\n');
  await until(m, '#k-count', '4 usuarios: leo\\.ñuñez, ana\\.garcia, ana\\.garcia2'); await shot(m, 'clase');
  await m.click('#addclass .go'); await seen(m, '#k-done'); await shot(m, 'clase-hecha');
  const pass = await m.$eval('#k-table .pass', e => e.textContent);
  await m.click('#k-back'); await until(m, '#u-count', '5 usuarios'); await zz(100); await full(m, 'administrar');
  await m.type('#u-find', 'nunez'); ok(await m.$$eval('#u-list li', l => l.length) === 0, 'la ñ no es una n');
  await fill(m, { 'u-find': 'LEO' }); await m.click('#u-list button'); await seen(m, '#edituser'); await shot(m, 'usuario');
  await m.click('#e-back'); await seen(m, '#admin'); await m.$eval('#u-find', e => e.value = '');
  await m.select('#g-grace', '15'); await m.click('#g-form .go'); await until(m, '#net', 'Guardado');

  const l = await visit('Leo', PHONE);
  await seen(l, '#gate'); await l.click('#tologin'); await seen(l, '#login');
  await fill(l, { 'l-login': 'Leo.Ñuñez', 'l-pass': 'no es' }); await l.click('#login .go'); await until(l, '#login .err', 'no son correctos');
  await fill(l, { 'l-pass': pass }); await shot(l, 'usuario-entrar'); await l.click('#login .go'); await seen(l, '#change');
  await fill(l, { 'c-old': pass, 'c-new': 'mi-clave-nueva', 'c-new2': 'mi-clave-nueva' }); await l.click('#change .go'); await seen(l, '#lobby');
  ok(await l.$eval('#toadmin', e => e.hidden), 'un alumno entra, cambia la contraseña y no ve la administración');

  // Una partida solo para usuarios, y el historial
  await m.click('#admin .bar a'); await seen(m, '#lobby'); await create(m, 1, 0, { play: 'users' }); await joinFirst(l, 'Marta');
  await move(m, 'f2f3'); await move(l, 'e7e5'); await move(m, 'g2g4'); await move(l, 'd8h4'); await until(m, '#status', 'mate! Gana Leo');
  await l.click('#leave'); await seen(l, '#lobby'); await l.click('#links a'); await until(l, '#h-list', 'Ganaste contra Marta'); await shot(l, 'historial'); ok(await fits(l), 'el historial cabe en el móvil');
  const pgn = await l.evaluate(async () => (await fetch(document.querySelector('#h-list a').href)).text());
  ok(/\[Event "edu-chess"\][^]*2\. g4 Qh4# 0-1/.test(pgn), 'historial y PGN');
  await l.click('#h-list button'); await until(l, '#status', 'mate! ¡Has ganado!');

  // Vincular una pantalla
  const d = await (await fetch(URL + 'api/v1/device', { method: 'POST', headers: { 'X-Edu-Chess': '1' } })).json();
  await l.goto(URL + '#/vincular/' + d.code); await seen(l, '#account'); await l.type('#d-name', 'Salón'); await shot(l, 'vincular'); ok(await fits(l), 'la cuenta cabe en el móvil'); await l.click('#d-form .go'); await until(l, '#d-list', 'Salón');
  ok(true, 'vincular una pantalla');

  // Borrarlo lo echa en el acto
  await m.goto(URL + '#/admin'); await m.reload(); await m.waitForSelector('#u-list li'); await m.type('#u-find', 'leo'); await m.click('#u-list button'); await seen(m, '#edituser');
  await l.goto(URL + '#/'); await seen(l, '#lobby');
  await m.click('#e-delete'); await m.click('#e-delete'); await seen(m, '#admin'); await seen(l, '#login'); ok(true, 'al borrar a alguien, se le cierra la página');
  await Promise.all([m, l].map(p => p.browserContext().close()));
}

async function person(name, vp) {
  const p = await visit(name, vp);
  await p.waitForSelector('#gate:not([hidden])');
  await p.type('#name', name);
  if (vp === PHONE) await shot(p, 'nombre');
  await p.click('#enter');
  await p.waitForSelector('#lobby:not([hidden])');
  return p;
}
const text = (p, s) => p.$eval(s, e => e.textContent);
const until = (p, s, rx, t = 8000) => p.waitForFunction((s, r) => new RegExp(r).test(document.querySelector(s).textContent), { timeout: t }, s, rx).catch(async () => { await shot(p, 'fallo'); throw new Error(`no llega «${rx}» a ${s}: «${await text(p, s)}» ` + await p.evaluate(() => [...document.querySelectorAll('.err,#net')].map(e => e.textContent).join('|'))); });
async function touch(p, sq) {
  await p.evaluate(() => scrollTo(0, 0));
  const b = await (await p.$('#board')).boundingBox(), flip = await p.evaluate(() => down());
  let x = sq.charCodeAt(0) - 97, y = 8 - sq[1];
  if (flip) { x = 7 - x; y = 7 - y; }
  await p.mouse.click(b.x + (x + .5) * b.width / 8, b.y + (y + .5) * b.height / 8);
}
async function move(p, u) {
  await until(p, '#status', 'Te toca');
  await touch(p, u.slice(0, 2)); await touch(p, u.slice(2, 4));
  if (u[4]) { await p.waitForSelector('#promo:not([hidden])'); await p.click(`#promo button[aria-label="${{ q: 'Dama', n: 'Caballo' }[u[4]]}"]`); }
  await p.waitForFunction(u => S.m && S.m.startsWith(u + ' ') && !pend, { timeout: 5000 }, u).catch(async () => { await shot(p, 'fallo'); throw new Error('no entra ' + u + ': ' + await p.evaluate(() => JSON.stringify({ S, sel, pend, view, promo: !document.getElementById('promo').hidden }))); });
}
// Del inicio solo interesa la parte con contenido
const shot = async (p, name) => {
  if (!OUT) return;
  if (name !== 'fallo') await p.evaluate(() => document.querySelectorAll('.err').forEach(e => e.textContent = ''));   // los errores provocados no van al manual
  const h = await p.evaluate(() => document.getElementById('lobby').hidden || !document.getElementById('new').hidden ? 0 : Math.ceil(document.getElementById('lobby').getBoundingClientRect().bottom));
  const v = p.viewport();
  await p.screenshot({ path: path.join(OUT, name + '.png'), ...(h ? { clip: { x: Math.max(0, (v.width - 700) / 2), y: 0, width: Math.min(700, v.width), height: Math.min(h, v.height) } } : {}) });
};
const fits = p => p.evaluate(() => document.documentElement.scrollWidth <= innerWidth);

async function create(p, color, min, more = {}) {
  await p.click('#create');
  for (const [k, v] of Object.entries({ color, min, ...more })) await p.click(`input[name=${k}][value="${v}"]`);
  await shot(p, 'nueva'); await p.click('#donew');
  await until(p, '#status', 'Esperando rival');
}
async function joinFirst(p, who) {
  await until(p, '#open', who);
  await zz(100); await shot(p, 'lobby');
  await p.locator('#open li button').click();
  await p.waitForSelector('#game:not([hidden])');
}

(async () => {
  execSync(`go build -o "${BIN}" ./cmd/edu-chess`, { cwd: ROOT, stdio: 'inherit' });
  await serve();
  br = await pp.launch({ headless: true, executablePath: process.env.CHROME || (process.platform === 'darwin' ? '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome' : undefined), args: process.env.CI ? ['--no-sandbox'] : [] });
  await accounts();
  const [ana, luis] = await Promise.all([person('Ana', DESK), person('Luis', PHONE)]);
  await shot(ana, 'vacio');

  // Una partida entera
  await create(ana, 1, 5); await zz(200); await shot(ana, 'esperando');
  await joinFirst(luis, 'Ana');
  for (const [i, u] of 'e2e4 e7e5 f1c4 b8c6 d1h5 g8f6'.split(' ').entries()) await move(i % 2 ? luis : ana, u);
  await until(ana, '#status', 'Te toca');
  await touch(ana, 'h5'); await zz(400); await shot(ana, 'jugando'); await touch(ana, 'h5');
  await zz(100); await shot(luis, 'jugando-movil');
  ok(await fits(ana) && await fits(luis), 'cabe a lo ancho en los dos');
  await move(ana, 'h5f7');
  await Promise.all([until(ana, '#status', 'mate! ¡Has ganado!'), until(luis, '#status', 'mate! Gana Ana')]);
  ok(await luis.$eval('#moves', e => e.textContent) === '1.e4e52.Ac4Cc63.Dh5Cf64.Dxf7#', 'mate, y la lista de jugadas en español');
  await zz(400); await shot(luis, 'final');
  await luis.click('#prev'); ok(/Repasando: jugada 6 de 7/.test(await text(luis, '#status')), 'se puede repasar'); await luis.click('#live');
  // Revancha, con los colores cambiados, y tablas
  await ana.click('#again'); await until(luis, '#note', 'quiere la revancha'); await luis.click('#again');
  await move(luis, 'e2e4'); await move(ana, 'e7e5');
  await luis.click('#draw'); await ana.waitForSelector('#ask:not([hidden])'); await zz(100); await shot(ana, 'tablas'); await ana.click('#askyes');
  await until(luis, '#status', 'mutuo acuerdo'); ok(true, 'revancha y tablas');
  await Promise.all([ana, luis].map(p => p.click('#leave')));
  await until(ana, '#open', 'nadie busca rival');

  // Privada: con código y con enlace. La mira una tercera persona
  await create(ana, 1, 0, { watch: 2, play: 'code' }); await zz(100); await shot(ana, 'codigo');
  const code = await ana.evaluate(() => S.code);
  ok(await luis.$eval('#open ul', e => e.children.length) === 0, 'la privada no sale en la lista');
  await luis.click('#havecode'); await luis.type('#codetext', 'zzzzzz'); await luis.click('#docode'); await until(luis, '#code .err', 'Ninguna partida');
  await luis.goto(URL + '#/c/' + code.toUpperCase()); await until(luis, '#status', 'Le toca a Ana'); ok(true, 'se entra con el enlace');
  await ana.click('#resign'); await zz(100); await ana.click('#resign'); await until(luis, '#status', 'cancelada');
  await Promise.all([ana, luis].map(p => p.click('#leave')));
  const eva = await person('Eva', DESK);
  await create(ana, 1, 0, { watch: 2 }); await joinFirst(luis, 'Ana'); await move(ana, 'd2d4');
  await until(eva, '#playing', 'Ana – Luis'); await zz(100); await shot(eva, 'en-curso');
  await eva.click('#playing button'); await until(eva, '#status', 'Le toca a Luis'); await until(ana, '#last', '1 mirando');
  await move(luis, 'd7d5'); await until(eva, '#status', 'Le toca a Ana'); await touch(eva, 'c2'); ok(await eva.evaluate(() => sel) === -1, 'quien mira no puede mover'); await shot(eva, 'mirando');
  await luis.click('#resign'); await zz(100); await luis.click('#resign'); await until(eva, '#status', 'Luis se rinde. Gana Ana'); await eva.click('#leave');
  await Promise.all([ana, luis].map(p => p.click('#leave')));

  // Otra, con el servidor cayéndose a medias (sin avisar) y volviendo
  await create(luis, 1, 10); await joinFirst(ana, 'Luis');
  await move(luis, 'e2e4'); await move(ana, 'd7d5'); await zz(1500);
  const before = await luis.evaluate(() => S.left[0]);
  srv.kill('SIGKILL'); await zz(300);
  await until(luis, '#net', 'Sin conexión', 12000);
  await shot(luis, 'sin-conexion');
  await zz(2000); await serve();
  await Promise.all([until(luis, '#status', 'Te toca', 15000), luis.waitForFunction(() => es && S.here[0] && S.here[1] && S.run && document.getElementById('net').hidden, { timeout: 15000 })]);
  ok(await luis.evaluate(() => S.n) === 2, 'tras matar el servidor, la partida sigue donde estaba');
  const after = await luis.evaluate(() => S.left[0]);
  ok(after > before - 1000, `sin gastar reloj (${before} -> ${after})`);
  await move(luis, 'e4d5'); await move(ana, 'c7c6');

  // Deshacer
  await ana.click('#undo'); await luis.waitForSelector('#ask:not([hidden])'); await zz(100); await shot(luis, 'deshacer');
  await luis.click('#askyes'); await until(ana, '#status', 'Te toca');
  ok(await ana.evaluate(() => S.n === 3 && M.length === 3), 'deshacer');
  await move(ana, 'c7c6');
  // Recargar y volver a entrar desde el lobby
  await ana.reload(); await until(ana, '#status', 'Le toca a Luis');
  await move(luis, 'd5c6'); await move(ana, 'a7a6'); await move(luis, 'c6b7'); await move(ana, 'a6a5');
  await move(luis, 'b7a8q'); ok(await ana.evaluate(() => S.b[0]) === 'Q' || await ana.waitForFunction(() => S.b[0] === 'Q'), 'coronar');
  await ana.click('#leave'); await until(ana, '#mine', 'Contra Luis'); await zz(100); await shot(ana, 'mis-partidas');
  await until(luis, '#note', 'Se ha cortado', 10000); await shot(luis, 'cortado');
  ok(await luis.evaluate(() => !S.run), 'si el rival se va, el reloj se para');
  await ana.click('#mine li button'); await until(luis, '#note', '^$');
  // Girado el móvil
  await luis.setViewport({ width: 740, height: 360, deviceScaleFactor: 2, isMobile: true, hasTouch: true }); await zz(400); await shot(luis, 'apaisado');
  ok(await fits(luis), 'cabe con el móvil apaisado');
  await luis.click('#resign'); await zz(150); ok(/Seguro/.test(await text(luis, '#resign')), 'rendirse pide confirmación'); await luis.click('#resign');
  await until(ana, '#status', 'Luis se rinde. ¡Has ganado!');
  ok(!bad.length, 'sin errores en la consola ' + bad.join(' | '));
  console.log(n, 'comprobaciones');
})().then(() => 0, e => { console.error(e.message, bad, (e.stack.match(/e2e\.js:\d+/g) || []).join(' ')); return 1; }).then(async c => { if (br) await br.close(); if (srv) srv.kill(); await zz(300); fs.rmSync(TMP, { recursive: true, force: true }); process.exit(c); });
