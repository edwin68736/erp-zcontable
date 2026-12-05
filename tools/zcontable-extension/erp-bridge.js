// Puente entre la página del ERP y la extensión. Solo se inyecta en las páginas del ERP (ver manifest.json).
//
// El ERP habla por window.postMessage; aquí se valida que el mensaje venga de la propia página y se reenvía al fondo.
//   ERP → ext:  { source: 'zcontable-erp', type: 'ping', id }                          → { source: 'zcontable-ext', type: 'pong', id, version }
//   ERP → ext:  { source: 'zcontable-erp', type: 'open-login', id, url, usuario, clave, documento? } → { source: 'zcontable-ext', type: 'result', id, ok, reason }
(() => {
  const VERSION = chrome.runtime.getManifest().version;

  const reply = (msg) => window.postMessage({ source: 'zcontable-ext', ...msg }, location.origin);

  window.addEventListener('message', (ev) => {
    // Solo mensajes de esta misma página (no de iframes ni de otras ventanas).
    if (ev.source !== window || ev.origin !== location.origin) return;
    const d = ev.data;
    if (!d || d.source !== 'zcontable-erp' || typeof d.id !== 'string') return;

    if (d.type === 'ping') {
      reply({ type: 'pong', id: d.id, version: VERSION });
      return;
    }
    if (d.type === 'open-login') {
      chrome.runtime
        .sendMessage({ type: 'open-login', url: d.url, usuario: d.usuario, clave: d.clave, documento: d.documento })
        .then((res) => reply({ type: 'result', id: d.id, ok: Boolean(res && res.ok), reason: res && res.reason }))
        .catch(() => reply({ type: 'result', id: d.id, ok: false, reason: 'extension_error' }));
    }
  });
})();
