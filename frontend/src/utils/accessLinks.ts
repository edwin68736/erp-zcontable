/** Dirección de entrada de AFP Net (se abre en una pestaña nueva; las claves de la empresa se copian a mano). */
export const AFP_NET_URL = 'https://www.afpnet.com.pe/';

/**
 * Convierte lo que se guardó como enlace de un sitio en una dirección segura para abrir: sin esquema se asume https, y solo se
 * aceptan http y https (nunca `javascript:` ni otros). Devuelve '' si no hay enlace o no sirve.
 */
export function accessSiteUrl(raw?: string | null): string {
  const v = (raw ?? '').trim();
  if (!v) return '';
  const withScheme = /^[a-z][a-z0-9+.-]*:\/\//i.test(v) ? v : /^[a-z][a-z0-9+.-]*:/i.test(v) ? '' : `https://${v}`;
  if (!withScheme) return '';
  try {
    const u = new URL(withScheme);
    return u.protocol === 'http:' || u.protocol === 'https:' ? u.toString() : '';
  } catch {
    return '';
  }
}
