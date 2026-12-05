// Fondo de la extensión: abre la pestaña del facturador y entrega, UNA sola vez y solo a esa pestaña, el usuario y la contraseña.
//
// Los datos se guardan en chrome.storage.session (memoria; se borra al cerrar el navegador y no la ve ningún script de página),
// con vencimiento corto, y se entregan solo si la página que los pide es del mismo sitio (host) que se abrió. Así una redirección
// a otro dominio no recibe la contraseña.

const TTL_MS = 90_000;
const KEY = (tabId) => `pending:${tabId}`;

// Páginas del ERP autorizadas a dar órdenes: las mismas en las que manifest.json inyecta el puente.
function erpOrigins() {
  const cs = chrome.runtime.getManifest().content_scripts || [];
  const bridge = cs.find((c) => (c.js || []).includes('erp-bridge.js'));
  return (bridge ? bridge.matches : []).map((m) => m.replace(/\/\*$/, ''));
}

function originOf(url) {
  try {
    return new URL(url).origin;
  } catch {
    return '';
  }
}

function safeUrl(raw) {
  try {
    const u = new URL(String(raw));
    return u.protocol === 'http:' || u.protocol === 'https:' ? u : null;
  } catch {
    return null;
  }
}

async function openLogin(msg, sender) {
  if (!sender.tab || !erpOrigins().includes(originOf(sender.url))) return { ok: false, reason: 'origin_not_allowed' };
  const url = safeUrl(msg.url);
  if (!url) return { ok: false, reason: 'invalid_url' };
  const usuario = typeof msg.usuario === 'string' ? msg.usuario : '';
  const clave = typeof msg.clave === 'string' ? msg.clave : '';
  // Algunos sitios (AFP Net) piden además un documento/RUC en el mismo formulario.
  const documento = typeof msg.documento === 'string' ? msg.documento : '';
  if (!usuario || !clave) return { ok: false, reason: 'missing_data' };

  const tab = await chrome.tabs.create({ url: url.toString(), active: true });
  await chrome.storage.session.set({ [KEY(tab.id)]: { host: url.host, usuario, clave, documento, exp: Date.now() + TTL_MS } });
  return { ok: true };
}

async function take(sender) {
  if (!sender.tab) return { fill: false };
  const key = KEY(sender.tab.id);
  const stored = (await chrome.storage.session.get(key))[key];
  if (!stored) return { fill: false };
  if (Date.now() > stored.exp) {
    await chrome.storage.session.remove(key);
    return { fill: false };
  }
  // Otro sitio (p. ej. una redirección): no se entrega nada y se conserva por si la navegación vuelve al sitio esperado.
  if (safeUrl(sender.url)?.host !== stored.host) return { fill: false };
  return { fill: true, usuario: stored.usuario, clave: stored.clave, documento: stored.documento || '' };
}

chrome.runtime.onMessage.addListener((msg, sender, sendResponse) => {
  (async () => {
    switch (msg && msg.type) {
      case 'open-login':
        return openLogin(msg, sender);
      case 'take':
        return take(sender);
      case 'done':
        // Ya se rellenó: se borra ANTES de enviar el formulario, así un acceso rechazado no se reintenta solo.
        if (sender.tab) await chrome.storage.session.remove(KEY(sender.tab.id));
        return { ok: true };
      default:
        return { ok: false, reason: 'unknown' };
    }
  })()
    .then(sendResponse)
    .catch(() => sendResponse({ ok: false, reason: 'error' }));
  return true; // respuesta asíncrona
});

chrome.tabs.onRemoved.addListener((tabId) => chrome.storage.session.remove(KEY(tabId)));
