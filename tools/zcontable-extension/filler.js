// Se ejecuta en todas las páginas, pero no hace nada salvo que el ERP haya pedido entrar a ESTE sitio en ESTA pestaña.
(async () => {
  const job = await chrome.runtime.sendMessage({ type: 'take' }).catch(() => null);
  if (!job || !job.fill) return;

  const form = await ZCFill.waitForLoginForm(document, 15_000);
  if (!form) return; // sin formulario (p. ej. ya había una sesión abierta): no se escribe nada

  const res = await ZCFill.fillLogin(form, job, () => chrome.runtime.sendMessage({ type: 'done' }));
  const msg =
    res.reason === 'captcha'
      ? 'ZContable llenó el usuario y la contraseña. Resuelva el captcha y pulse Ingresar.'
      : res.reason === 'extra_fields'
        ? 'ZContable llenó el usuario y la contraseña. Complete los demás campos y pulse Ingresar.'
        : res.submitted
          ? 'ZContable llenó el usuario y la contraseña y envió el formulario.'
          : 'ZContable llenó el usuario y la contraseña. Pulse Ingresar.';
  showNotice(msg);

  function showNotice(text) {
    const host = document.createElement('div');
    host.style.cssText = 'all:initial;position:fixed;z-index:2147483647;top:12px;right:12px;';
    const root = host.attachShadow({ mode: 'closed' });
    const box = document.createElement('div');
    box.textContent = text;
    box.style.cssText =
      'font:13px/1.4 system-ui,sans-serif;background:#0f766e;color:#fff;padding:9px 14px;border-radius:8px;box-shadow:0 4px 14px rgba(0,0,0,.25);max-width:320px;';
    root.appendChild(box);
    document.documentElement.appendChild(host);
    setTimeout(() => host.remove(), 4500);
  }
})();
