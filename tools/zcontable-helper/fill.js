// Reconocer y rellenar un formulario de acceso (usuario + contraseña) de cualquier sitio.
//
// No depende de cómo se llamen los campos: busca la contraseña visible y, antes de ella, el campo de usuario. Es conservadora:
//  - si hay más de un campo de contraseña visible (registro, cambio de clave) o ninguno, no toca nada;
//  - solo envía el formulario si no quedan otros campos vacíos por llenar (p. ej. un RUC aparte) ni hay captcha.
(() => {
  const TEXT_TYPES = new Set(['', 'text', 'email', 'tel', 'number', 'url']);
  const USER_HINT = /user|usuario|email|correo|mail|login|logon|ruc|dni|cuenta|account|identif/i;
  const NOT_USER = /captcha|verif|otp|token|search|buscar/i;
  const DOC_HINT = /ruc|documento|document|dni|empresa|identif/i;
  const CAPTCHA_SELECTOR =
    'iframe[src*="recaptcha"], iframe[src*="hcaptcha"], iframe[src*="turnstile"], .g-recaptcha, .h-captcha, .cf-turnstile, [data-sitekey]';

  function isVisible(el) {
    if (!el || !el.isConnected) return false;
    if (el.getClientRects().length === 0) return false;
    const st = getComputedStyle(el);
    return st.visibility !== 'hidden' && st.display !== 'none';
  }

  function isUsable(el) {
    return isVisible(el) && !el.disabled && !el.readOnly;
  }

  function isTextLike(el) {
    return el.tagName === 'INPUT' && TEXT_TYPES.has((el.getAttribute('type') || '').toLowerCase());
  }

  function visiblePasswords(root) {
    return [...root.querySelectorAll('input[type="password"]')].filter(isUsable);
  }

  function hintOf(el) {
    return [el.name, el.id, el.autocomplete, el.placeholder, el.getAttribute('aria-label')].filter(Boolean).join(' ');
  }

  /**
   * Busca el formulario de acceso. Devuelve { password, user, scope, extras, captcha } o null si no hay uno claro.
   * `extras` son otros campos de texto visibles y vacíos (algo más que usuario y contraseña).
   */
  function findLoginForm(doc) {
    // Un solo campo de contraseña visible por formulario: es un acceso, no un registro ni un cambio de clave.
    const candidates = visiblePasswords(doc).filter((p) => visiblePasswords(p.form || doc).length === 1);
    if (candidates.length !== 1) return null; // ninguno, o dos accesos a la vez: no se adivina
    const password = candidates[0];

    const scope = password.form || doc;
    const before = [...scope.querySelectorAll('input')].filter(
      (el) =>
        el !== password &&
        isTextLike(el) &&
        isUsable(el) &&
        !NOT_USER.test(hintOf(el)) &&
        el.compareDocumentPosition(password) & Node.DOCUMENT_POSITION_FOLLOWING,
    );
    if (before.length === 0) return null;
    // El usuario es el campo pegado a la contraseña (lo que venga antes, como un RUC o una empresa, es otro dato): el último
    // anterior a ella que se llame como un usuario; si ninguno lo parece, el último anterior sin más.
    const hinted = before.filter((el) => USER_HINT.test(hintOf(el)));
    const user = (hinted.length ? hinted : before)[(hinted.length ? hinted : before).length - 1];

    const extras = [...scope.querySelectorAll('input')].filter(
      (el) => el !== user && el !== password && isTextLike(el) && isUsable(el) && el.value.trim() === '',
    );
    const captcha = Boolean(scope.querySelector(CAPTCHA_SELECTOR) || doc.querySelector(CAPTCHA_SELECTOR));
    return { password, user, scope, extras, captcha };
  }

  /** Escribe un valor como lo haría una persona, para que los frameworks (React, Vue, Angular) lo noten. */
  function setValue(el, value) {
    el.focus();
    const setter = Object.getOwnPropertyDescriptor(Object.getPrototypeOf(el), 'value')?.set;
    if (setter) setter.call(el, value);
    else el.value = value;
    el.dispatchEvent(new Event('input', { bubbles: true }));
    el.dispatchEvent(new Event('change', { bubbles: true }));
  }

  function findSubmit(form) {
    const root = form.scope;
    const buttons = [...root.querySelectorAll('button, input[type="submit"], input[type="button"]')].filter(isUsable);
    return (
      buttons.find((b) => (b.getAttribute('type') || '').toLowerCase() === 'submit') ||
      buttons.find((b) => !b.getAttribute('type') && b.tagName === 'BUTTON') ||
      null
    );
  }

  /**
   * Rellena y, si no hay nada que lo impida, envía el formulario. `beforeSubmit` se espera antes de enviar (el fondo borra ahí los
   * datos para que un acceso rechazado no se reintente). Devuelve { filled, submitted, reason }.
   */
  async function fillLogin(form, creds, beforeSubmit) {
    setValue(form.user, creds.usuario);
    setValue(form.password, creds.clave);

    // Documento/RUC aparte (AFP Net): se escribe en el campo que se llama así; lo que quede vacío lo completa la persona.
    let extras = form.extras;
    if (creds.documento) {
      const target = extras.find((el) => DOC_HINT.test(hintOf(el))) || extras.find((el) => !NOT_USER.test(hintOf(el)));
      if (target) {
        setValue(target, creds.documento);
        extras = extras.filter((el) => el !== target);
      }
    }

    if (beforeSubmit) await beforeSubmit();

    if (extras.length > 0) {
      // Lo que falta (casi siempre el texto de un captcha de imagen) lo escribe la persona: se le deja el cursor ahí.
      const pending = extras.find((el) => /captcha/i.test(hintOf(el))) || extras[0];
      pending.focus();
      return { filled: true, submitted: false, reason: /captcha/i.test(hintOf(pending)) ? 'captcha' : 'extra_fields' };
    }
    if (form.captcha) return { filled: true, submitted: false, reason: 'captcha' };

    await new Promise((r) => setTimeout(r, 150)); // deja que la página reaccione a lo escrito
    const btn = findSubmit(form);
    if (btn) {
      btn.click();
      return { filled: true, submitted: true };
    }
    if (form.scope.requestSubmit) {
      form.scope.requestSubmit();
      return { filled: true, submitted: true };
    }
    return { filled: true, submitted: false, reason: 'no_submit' };
  }

  /** Espera a que aparezca un formulario de acceso (hay páginas que lo dibujan tarde). */
  function waitForLoginForm(doc, timeoutMs) {
    return new Promise((resolve) => {
      const first = findLoginForm(doc);
      if (first) return resolve(first);
      let done = false;
      const finish = (v) => {
        if (done) return;
        done = true;
        obs.disconnect();
        clearInterval(timer);
        clearTimeout(limit);
        resolve(v);
      };
      const check = () => {
        const f = findLoginForm(doc);
        if (f) finish(f);
      };
      const obs = new MutationObserver(check);
      obs.observe(doc.documentElement, { childList: true, subtree: true, attributes: true });
      const timer = setInterval(check, 400);
      const limit = setTimeout(() => finish(null), timeoutMs);
    });
  }

  globalThis.ZCFill = { findLoginForm, fillLogin, waitForLoginForm };
})();
