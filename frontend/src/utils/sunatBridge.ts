/**
 * Abrir un acceso a SUNAT en OTRO navegador.
 *
 * SUNAT guarda una sola sesión del Menú SOL por navegador, así que para tener dos accesos a la vez hace falta otro. El enlace
 * de un solo uso no se lleva directo allá: pasa por una página nuestra (sin inicio de sesión) que, ya en el navegador destino,
 * cierra la sesión anterior de SUNAT y entra. Los datos viajan en el «#» de la dirección: no llegan a ningún servidor.
 */
import { SUNAT_TARGETS, type SunatAccessTarget } from './sunatSol';

export const SUNAT_BRIDGE_PATH = '/abrir-sunat';

/** Solo direcciones de SUNAT o SUNAFIL por HTTPS: la página intermedia no debe servir para mandar a otro sitio. */
export function isSunatDestination(url: string): boolean {
  try {
    const u = new URL(url);
    if (u.protocol !== 'https:' || u.username || u.password) return false;
    return ['sunat.gob.pe', 'sunafil.gob.pe'].some((d) => u.hostname === d || u.hostname.endsWith(`.${d}`));
  } catch {
    return false;
  }
}

export function sunatBridgeUrl(url: string, target: SunatAccessTarget, origin: string = window.location.origin): string {
  return `${origin}${SUNAT_BRIDGE_PATH}#${new URLSearchParams({ t: target, u: url }).toString()}`;
}

export function parseSunatBridgeHash(hash: string): { target: SunatAccessTarget; url: string } | null {
  const params = new URLSearchParams(hash.replace(/^#/, ''));
  const target = params.get('t') ?? '';
  const url = params.get('u') ?? '';
  if (!Object.prototype.hasOwnProperty.call(SUNAT_TARGETS, target) || !isSunatDestination(url)) return null;
  return { target: target as SunatAccessTarget, url };
}

/** Desde una página solo se puede pedir Edge, en Windows (y no tiene sentido si ya se está en Edge). */
export function canOfferEdge(userAgent: string = navigator.userAgent): boolean {
  return /Windows/i.test(userAgent) && !/Edg(e|A|iOS)?\//.test(userAgent);
}

export const edgeProtocolUrl = (url: string) => `microsoft-edge:${url}`;
