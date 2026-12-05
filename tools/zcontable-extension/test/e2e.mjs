// Prueba de punta a punta de la extensión en un Chrome real (sin Playwright): carga la extensión, simula el ERP y varios
// «facturadores» y comprueba qué se rellena, qué se envía y, sobre todo, qué NO se rellena.
//
//   node tools/zcontable-extension/test/e2e.mjs            (Chrome en la ruta habitual de Windows, o CHROME_PATH)
import http from 'node:http';
import { spawn } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const here = path.dirname(fileURLToPath(import.meta.url));
const extSrc = path.resolve(here, '..');
const CHROME = process.env.CHROME_PATH || 'C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe';
const ERP_PORT = 5555; // «ERP» simulado
const FAC_PORT = 5556; // «facturador» simulado
const DEBUG_PORT = 9333;
const USER = 'usuario@empresa.pe';
const PASS = 'P@ss w&rd=1';

let failed = 0;
const ok = (cond, msg) => {
  console.log(`${cond ? '  ✓' : '  ✗'} ${msg}`);
  if (!cond) failed++;
};
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

// ───── extensión de prueba: igual a la real pero el «ERP» simulado también puede dar órdenes ─────
const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'zc-ext-'));
const extDir = path.join(tmp, 'ext');
fs.cpSync(extSrc, extDir, { recursive: true, filter: (s) => !s.includes(`${path.sep}test`) });
const manifest = JSON.parse(fs.readFileSync(path.join(extDir, 'manifest.json'), 'utf8'));
manifest.content_scripts[0].matches.push(`http://localhost:${ERP_PORT}/*`);
manifest.content_scripts[1].exclude_matches.push(`http://localhost:${ERP_PORT}/*`);
fs.writeFileSync(path.join(extDir, 'manifest.json'), JSON.stringify(manifest, null, 2));

// ───── servidores simulados ─────
const posts = [];
const loginForm = (extra = '', pw = '<input type="password" name="password" id="password">', err = '') => `<!doctype html><meta charset="utf-8"><title>Login</title>
${err}<form method="POST" action="/tuki" class="login-form"><input type="hidden" name="_token" value="abc">
<input type="email" name="email" id="email" autofocus>${extra}${pw}
<label><input type="checkbox" name="remember"> Recordarme</label><button type="submit">Iniciar sesión</button></form>`;

const facServer = http.createServer((req, res) => {
  const chunks = [];
  req.on('data', (c) => chunks.push(c));
  req.on('end', () => {
    const body = Buffer.concat(chunks).toString();
    if (req.method === 'POST') {
      posts.push({ url: req.url, body });
      // Acceso «rechazado»: vuelve a mostrar el formulario (si se reintentara solo, se vería un segundo envío).
      res.writeHead(200, { 'Content-Type': 'text/html' });
      return res.end(loginForm('', undefined, '<p>Credenciales incorrectas</p>'));
    }
    const html = (s) => (res.writeHead(200, { 'Content-Type': 'text/html' }), res.end(s));
    switch (req.url) {
      case '/tuki':
        return html(loginForm());
      case '/afp': // HTML del formulario público de AFP Net: RUC + usuario + clave + captcha de imagen
        return html(fs.readFileSync(path.join(here, 'fixtures', 'afpnet-login.html'), 'utf8'));
      case '/tuki-real': // HTML del formulario público de Tukifac (con su botón de «mostrar contraseña» antes del de entrar)
        return html(fs.readFileSync(path.join(here, 'fixtures', 'tukifac-login-form.html'), 'utf8'));
      case '/captcha':
        return html(loginForm('<div class="g-recaptcha" data-sitekey="x"></div>'));
      case '/ruc':
        return html(loginForm('').replace('<input type="email"', '<input type="text" name="ruc" placeholder="RUC"><input type="email"'));
      case '/two':
        return html(loginForm('', '<input type="password" name="p1"><input type="password" name="p2">'));
      case '/logged':
        return html('<!doctype html><title>Panel</title><h1>Bienvenido</h1><input type="text" name="buscar">');
      case '/spa':
        return html(`<!doctype html><title>SPA</title><div id="app"></div><script>
setTimeout(()=>{document.getElementById('app').innerHTML='<div><input name="u" placeholder="Usuario"><input type="password" name="c"><button id="go">Entrar</button></div>';
document.getElementById('go').onclick=()=>fetch('/spa-login',{method:'POST',body:JSON.stringify({u:document.querySelector('[name=u]').value,c:document.querySelector('[name=c]').value})});},1200)</script>`);
      case '/redir':
        res.writeHead(302, { Location: `http://127.0.0.1:${FAC_PORT}/tuki` });
        return res.end();
      default:
        res.writeHead(404);
        return res.end('no');
    }
  });
});
const erpServer = http.createServer((_, res) => {
  res.writeHead(200, { 'Content-Type': 'text/html' });
  res.end('<!doctype html><title>ERP simulado</title><h1>ERP</h1>');
});
await new Promise((r) => facServer.listen(FAC_PORT, r));
await new Promise((r) => erpServer.listen(ERP_PORT, r));

// ───── Chrome + protocolo de depuración ─────
const profile = path.join(tmp, 'profile');
const chrome = spawn(
  CHROME,
  [
    '--headless=new',
    `--remote-debugging-port=${DEBUG_PORT}`,
    `--user-data-dir=${profile}`,
    `--load-extension=${extDir}`,
    `--disable-extensions-except=${extDir}`,
    '--disable-sync',
    '--disable-features=DisableLoadExtensionCommandLineSwitch',
    '--no-first-run',
    '--no-default-browser-check',
    'about:blank',
  ],
  { stdio: 'ignore' },
);

const getJSON = async (p, method = 'GET') => (await fetch(`http://127.0.0.1:${DEBUG_PORT}${p}`, { method })).json();
for (let i = 0; i < 50; i++) {
  try {
    await getJSON('/json/version');
    break;
  } catch {
    await sleep(200);
  }
}

async function attach(wsUrl) {
  const ws = new WebSocket(wsUrl);
  await new Promise((r, j) => ((ws.onopen = r), (ws.onerror = j)));
  let id = 0;
  const waiting = new Map();
  ws.onmessage = (m) => {
    const d = JSON.parse(m.data);
    if (d.id && waiting.has(d.id)) (waiting.get(d.id)(d), waiting.delete(d.id));
  };
  return {
    eval: (expression) =>
      new Promise((resolve) => {
        waiting.set(++id, (d) => resolve(d.result?.result?.value));
        ws.send(JSON.stringify({ id, method: 'Runtime.evaluate', params: { expression, awaitPromise: true, returnByValue: true } }));
      }),
    close: () => ws.close(),
  };
}

const targets = async () => (await getJSON('/json/list')).filter((t) => t.type === 'page');
const newTab = async (url) => getJSON(`/json/new?${url}`, 'PUT');
const closeTab = (t) => fetch(`http://127.0.0.1:${DEBUG_PORT}/json/close/${t.id}`);

const erpTab = await newTab(`http://localhost:${ERP_PORT}/`);
await sleep(800);
const erp = await attach(erpTab.webSocketDebuggerUrl);

// El «ERP» manda la orden por postMessage, como hace el frontend real.
const erpCall = (msg) =>
  erp.eval(`new Promise((resolve) => {
    const id = 'm' + Math.random();
    const on = (e) => { if (e.data && e.data.source === 'zcontable-ext' && e.data.id === id) { window.removeEventListener('message', on); resolve(e.data); } };
    window.addEventListener('message', on);
    window.postMessage(Object.assign({ source: 'zcontable-erp', id }, ${JSON.stringify(msg)}), location.origin);
    setTimeout(() => { window.removeEventListener('message', on); resolve(null); }, 3000);
  })`);

const open = (route, documento) => erpCall({ type: 'open-login', url: `http://localhost:${FAC_PORT}${route}`, usuario: USER, clave: PASS, documento });

/** Abre el sitio con la extensión, espera y devuelve los valores de los campos de la pestaña nueva. */
async function scenario(route, readExpr, waitMs = 3500, documento) {
  const isFac = (t) => t.url.startsWith(`http://localhost:${FAC_PORT}`) || t.url.startsWith(`http://127.0.0.1:${FAC_PORT}`);
  const before = new Set((await targets()).map((t) => t.id));
  const r = await open(route, documento);
  await sleep(waitMs);
  const tab = (await targets()).find((t) => !before.has(t.id) && isFac(t));
  let state = null;
  let url = '';
  if (tab) {
    url = tab.url;
    const page = await attach(tab.webSocketDebuggerUrl);
    state = await page.eval(readExpr);
    page.close();
    await closeTab(tab);
  }
  return { r, state, url };
}
const fieldValues = `JSON.stringify([...document.querySelectorAll('input')].filter(i=>!['hidden','checkbox'].includes(i.type)).map(i=>[i.name||i.id,i.value]))`;
const val = (state, name) => (JSON.parse(state || '[]').find(([n]) => n === name) || [])[1];

try {
  console.log('Puente');
  const ping = await erpCall({ type: 'ping' });
  ok(ping && ping.type === 'pong' && ping.version === '1.0.0', 'el ERP detecta la extensión (ping → pong)');

  console.log('\nFormulario tipo Tukifac (usuario con autofocus, token CSRF, rechazo)');
  posts.length = 0;
  let s = await scenario('/tuki', fieldValues, 5000);
  ok(s.r && s.r.ok, 'la extensión abre la pestaña');
  ok(posts.length === 1, `se envía UNA sola vez (aunque el sitio rechace y vuelva a mostrar el formulario): ${posts.length} envío(s)`);
  const p = new URLSearchParams(posts[0]?.body || '');
  ok(p.get('email') === USER && p.get('password') === PASS, 'usuario y contraseña llegan exactos (con @, espacio, & y =)');
  ok(p.get('_token') === 'abc', 'el token de la página se conserva (se usa el formulario real)');

  console.log('\nFormulario REAL de Tukifac (55 de las 76 empresas con facturador)');
  posts.length = 0;
  s = await scenario('/tuki-real', fieldValues, 4500);
  ok(posts.length === 1 && posts[0].url === '/tuki-real', 'pulsa «entrar» y no el botón de mostrar contraseña');
  const pr = new URLSearchParams(posts[0]?.body || '');
  ok(pr.get('email') === USER && pr.get('password') === PASS, 'usuario y contraseña llegan exactos');

  console.log('\nFormulario REAL de AFP Net (RUC + usuario + clave + captcha de imagen)');
  posts.length = 0;
  const afpRead = `JSON.stringify([...document.querySelectorAll('input')].filter(i=>!['hidden','checkbox'].includes(i.type)).map(i=>[i.name||i.id,i.value]).concat([['_activo', document.activeElement && document.activeElement.id]]))`;
  s = await scenario('/afp', afpRead, 3500, '20610043098');
  ok(val(s.state, 'NumeroDocumento') === '20610043098', 'escribe el RUC en su campo');
  ok(val(s.state, 'NombreUsuario') === USER, 'el usuario va al campo de usuario (no al del RUC)');
  ok(val(s.state, 'Contrasenia') === PASS, 'escribe la clave');
  ok(val(s.state, 'Captcha') === '' && posts.length === 0, 'NO envía y no inventa el captcha');
  ok(val(s.state, '_activo') === 'Captcha', 'deja el cursor en el captcha para que la persona lo escriba');

  console.log('\nCon captcha');
  posts.length = 0;
  s = await scenario('/captcha', fieldValues);
  ok(posts.length === 0, 'no envía el formulario');
  ok(val(s.state, 'email') === USER && val(s.state, 'password') === PASS, 'pero deja usuario y contraseña escritos');

  console.log('\nCon otro campo vacío (RUC)');
  posts.length = 0;
  s = await scenario('/ruc', fieldValues);
  ok(posts.length === 0, 'no envía el formulario');
  ok(val(s.state, 'email') === USER && val(s.state, 'password') === PASS && val(s.state, 'ruc') === '', 'llena usuario y contraseña y no inventa el RUC');

  console.log('\nPágina que dibuja el formulario tarde, sin <form>');
  posts.length = 0;
  s = await scenario('/spa', fieldValues, 4500);
  ok(posts.length === 1 && posts[0].url === '/spa-login', 'espera a que aparezca y pulsa el botón');
  const j = JSON.parse(posts[0]?.body || '{}');
  ok(j.u === USER && j.c === PASS, 'los frameworks reciben los valores (eventos input/change)');

  console.log('\nSitio sin formulario de acceso (ya hay sesión)');
  posts.length = 0;
  s = await scenario('/logged', fieldValues, 4500);
  ok(posts.length === 0 && val(s.state, 'buscar') === '', 'no escribe nada en otros campos');

  console.log('\nDos campos de contraseña (registro / cambio de clave)');
  posts.length = 0;
  s = await scenario('/two', fieldValues);
  ok(posts.length === 0 && val(s.state, 'p1') === '' && val(s.state, 'p2') === '', 'no toca nada');

  console.log('\nRedirección a otro host');
  posts.length = 0;
  s = await scenario('/redir', fieldValues);
  ok(s.url.includes('127.0.0.1'), `el sitio terminó en otro host (${s.url})`);
  ok(posts.length === 0 && val(s.state, 'email') === '' && val(s.state, 'password') === '', 'NO le entrega la contraseña al otro host');

  console.log('\nQuién puede dar órdenes');
  await sleep(700); // que terminen de cerrarse las pestañas anteriores
  const knownIds = new Set((await targets()).map((t) => t.id));
  const other = await newTab(`http://localhost:${FAC_PORT}/logged`); // una página cualquiera, no el ERP
  knownIds.add(other.id);
  await sleep(800);
  const op = await attach(other.webSocketDebuggerUrl);
  ok((await op.eval('location.href')).startsWith(`http://localhost:${FAC_PORT}/logged`), 'la página de prueba es un sitio cualquiera, no el ERP');
  const reply = await op.eval(`new Promise((resolve) => {
    const on = (e) => { if (e.data && e.data.source === 'zcontable-ext') resolve(e.data); };
    window.addEventListener('message', on);
    window.postMessage({ source: 'zcontable-erp', id: 'x', type: 'open-login', url: 'http://localhost:${FAC_PORT}/tuki', usuario: 'a', clave: 'b' }, location.origin);
    window.postMessage({ source: 'zcontable-erp', id: 'y', type: 'ping' }, location.origin);
    setTimeout(() => resolve(null), 1500);
  })`);
  await sleep(1200);
  const extra = (await targets()).filter((t) => !knownIds.has(t.id) && t.url.includes('/tuki'));
  ok(reply === null, 'una página cualquiera no recibe respuesta de la extensión (ni ping)');
  ok(extra.length === 0, 'y no logra abrir pestañas del facturador');
  op.close();
  closeTab(other);

  console.log('\nDatos inválidos desde el ERP');
  const bad = await erpCall({ type: 'open-login', url: 'javascript:alert(1)', usuario: 'a', clave: 'b' });
  ok(bad && bad.ok === false, 'rechaza una dirección que no es http(s)');
  const bad2 = await erpCall({ type: 'open-login', url: `http://localhost:${FAC_PORT}/tuki`, usuario: '', clave: 'b' });
  ok(bad2 && bad2.ok === false, 'rechaza si falta el usuario');
} catch (e) {
  console.error('ERROR en la prueba:', e);
  failed++;
} finally {
  erp.close();
  chrome.kill();
  facServer.close();
  erpServer.close();
  await sleep(500);
  try {
    fs.rmSync(tmp, { recursive: true, force: true });
  } catch {
    /* el perfil de Chrome puede tardar en soltarse */
  }
}

console.log(failed === 0 ? '\nTodo bien.' : `\n${failed} comprobación(es) fallaron.`);
process.exit(failed === 0 ? 0 : 1);
