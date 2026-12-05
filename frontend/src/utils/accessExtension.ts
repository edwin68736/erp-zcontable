/**
 * Extensión «ZContable Accesos» (Chrome / Edge): abre el sitio de un facturador y rellena su usuario y contraseña en la página de
 * acceso. Un sitio web no puede escribir dentro de otro (son de dominios distintos), así que lo hace la extensión, que ve el
 * formulario real. Código fuente: tools/zcontable-extension.
 *
 * Se habla con ella por window.postMessage (la extensión inyecta un puente solo en las páginas del ERP). Los datos no viajan en
 * ninguna dirección web ni salen del navegador.
 */

/** Paquete para instalarla (ver tools/zcontable-extension/README.md). */
export const ACCESS_EXTENSION_DOWNLOAD = '/downloads/ZContableAccesos.zip';

const PING_TIMEOUT_MS = 700;
const OPEN_TIMEOUT_MS = 5_000;

type Reply = { source: 'zcontable-ext'; type: string; id: string; ok?: boolean; reason?: string; version?: string };

let seq = 0;

/** Manda un mensaje al puente y espera su respuesta; null si no contesta a tiempo (no hay extensión). */
function ask(message: Record<string, unknown>, timeoutMs: number): Promise<Reply | null> {
  return new Promise((resolve) => {
    if (typeof window === 'undefined') return resolve(null);
    const id = `zc${Date.now()}-${++seq}`;
    const done = (r: Reply | null) => {
      window.removeEventListener('message', onMessage);
      clearTimeout(timer);
      resolve(r);
    };
    const onMessage = (ev: MessageEvent) => {
      const d = ev.data as Reply | undefined;
      if (ev.source !== window || !d || d.source !== 'zcontable-ext' || d.id !== id) return;
      done(d);
    };
    const timer = setTimeout(() => done(null), timeoutMs);
    window.addEventListener('message', onMessage);
    window.postMessage({ source: 'zcontable-erp', id, ...message }, window.location.origin);
  });
}

/** ¿Está instalada la extensión en este navegador? */
export async function accessExtensionAvailable(): Promise<boolean> {
  const r = await ask({ type: 'ping' }, PING_TIMEOUT_MS);
  return r?.type === 'pong';
}

/**
 * Pide a la extensión abrir `url` en una pestaña nueva y entrar con el usuario y la contraseña. `ok` indica que la pestaña se abrió;
 * lo que pase en la página (captcha, clave rechazada) lo ve la persona allí.
 */
export async function openLoginViaExtension(p: { url: string; usuario: string; clave: string }): Promise<{ ok: boolean; reason?: string }> {
  const r = await ask({ type: 'open-login', url: p.url, usuario: p.usuario, clave: p.clave }, OPEN_TIMEOUT_MS);
  if (!r) return { ok: false, reason: 'no_response' };
  return { ok: Boolean(r.ok), reason: r.reason };
}
