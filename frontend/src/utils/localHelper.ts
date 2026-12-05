/**
 * Auxiliar local de ZContable («ZContable Helper»): un programa pequeño que corre en la PC de la persona (solo escucha en
 * 127.0.0.1) y que puede hacer lo que un navegador no: abrir aplicaciones de escritorio y escribir en ellas. Hoy abre PLAME
 * (PDT 601) y escribe el RUC, el usuario y la clave SOL de la empresa. Código fuente: tools/zcontable-helper.
 *
 * Los datos viajan en el cuerpo de una petición a la propia PC, nunca en una dirección web.
 */

export const LOCAL_HELPER_URL = 'http://127.0.0.1:47831';

/** PLAME puede tardar ~10 s en abrirse en frío; el auxiliar corta a los 75 s. */
const OPEN_TIMEOUT_MS = 90_000;
/** Abrir el navegador, cargar el sitio y rellenar el formulario; el auxiliar corta a los 70 s. */
const LOGIN_TIMEOUT_MS = 80_000;
const HEALTH_TIMEOUT_MS = 3_000;

/** `unreachable`: el auxiliar no responde (no instalado, apagado o el navegador bloqueó el acceso a la red local). */
export type LocalHelperErrorCode = 'unreachable' | 'timeout' | string;

export class LocalHelperError extends Error {
  code: LocalHelperErrorCode;
  constructor(code: LocalHelperErrorCode, message: string) {
    super(message);
    this.name = 'LocalHelperError';
    this.code = code;
  }
}

export type PlameCredentials = { ruc: string; usuario: string; clave: string };

/** `loginSupported`: este auxiliar sabe entrar a sitios web (facturador, AFP); los de la primera versión solo abren PLAME. */
export type LocalHelperHealth = { version: string; plameInstalled: boolean; loginSupported: boolean; browser: string };

function isAbort(e: unknown): boolean {
  return e instanceof DOMException && (e.name === 'TimeoutError' || e.name === 'AbortError');
}

/** Si el auxiliar está en marcha y si PLAME está instalado. Lanza `LocalHelperError('unreachable')` si no responde. */
export async function localHelperHealth(): Promise<LocalHelperHealth> {
  try {
    const res = await fetch(`${LOCAL_HELPER_URL}/v1/health`, { signal: AbortSignal.timeout(HEALTH_TIMEOUT_MS), cache: 'no-store' });
    const body = (await res.json()) as { version?: string; plame?: { installed?: boolean }; login?: { supported?: boolean; browser?: string } };
    return { version: body.version ?? '', plameInstalled: Boolean(body.plame?.installed), loginSupported: Boolean(body.login?.supported), browser: body.login?.browser ?? '' };
  } catch {
    throw new LocalHelperError('unreachable', 'El auxiliar de ZContable no responde en esta PC.');
  }
}

/** POST al auxiliar local. Los errores traen el código del auxiliar y un mensaje ya redactado. */
async function postHelper<T extends { ok?: boolean; code?: string; message?: string }>(path: string, payload: unknown, timeoutMs: number, timeoutMessage: string, fallbackMessage: string): Promise<T> {
  let res: Response;
  try {
    res = await fetch(`${LOCAL_HELPER_URL}${path}`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
      signal: AbortSignal.timeout(timeoutMs),
    });
  } catch (e) {
    if (isAbort(e)) throw new LocalHelperError('timeout', timeoutMessage);
    throw new LocalHelperError('unreachable', 'El auxiliar de ZContable no responde en esta PC.');
  }
  let body = {} as T;
  try {
    body = await res.json();
  } catch {
    /* sin cuerpo: se usa el estado HTTP */
  }
  if (!res.ok || body.ok === false) {
    throw new LocalHelperError(body.code ?? `http_${res.status}`, body.message ?? fallbackMessage);
  }
  return body;
}

/**
 * Pide al auxiliar que abra PLAME y entre con la clave SOL. Termina cuando PLAME ya tiene los datos escritos y se pulsó «Acceder».
 * Los errores traen el código del auxiliar (`plame_not_installed`, `screen_unknown`, `interrupted`, `busy`…) y un mensaje ya redactado.
 */
export async function openPlame(c: PlameCredentials): Promise<void> {
  await postHelper('/v1/plame/open', c, OPEN_TIMEOUT_MS, 'PLAME tardó demasiado en responder.', 'No se pudo abrir PLAME.');
}

export type LoginCredentials = { url: string; usuario: string; clave: string; documento?: string };

/**
 * Pide al auxiliar que abra un sitio (facturador, AFP Net…) en el navegador de ZContable y entre con el usuario y la contraseña.
 * `submitted` indica si se envió el formulario; si no (captcha, otro campo), la persona lo completa en esa ventana.
 * Errores: `browser_not_installed`, `browser_failed`, `other_site` (el sitio redirigió a otro dominio), `no_form`, `busy`…
 */
export async function openLoginInBrowser(c: LoginCredentials): Promise<{ submitted: boolean; reason: string }> {
  const r = await postHelper<{ ok?: boolean; code?: string; message?: string; submitted?: boolean; reason?: string }>(
    '/v1/login/open',
    c,
    LOGIN_TIMEOUT_MS,
    'El sitio tardó demasiado en responder.',
    'No se pudo abrir el sitio.',
  );
  return { submitted: Boolean(r.submitted), reason: r.reason ?? '' };
}

type PlameRow = { ruc?: string | null; sol_usuario?: string | null; sol_clave?: string | null; sol_configurado?: boolean };

/**
 * Por qué no se puede abrir PLAME para esta empresa ('' si se puede). A diferencia de SUNAT (que el servidor abre con la clave
 * guardada), PLAME necesita que ESTA PC escriba la clave, así que hay que tenerla a la vista: sin permiso para verla no alcanza.
 */
export function plameBlockedReason(row: PlameRow): string {
  if (!(row.ruc ?? '').trim()) return 'Falta el RUC';
  const hasUser = Boolean((row.sol_usuario ?? '').trim());
  const hasPass = Boolean((row.sol_clave ?? '').trim());
  if (!hasUser && !hasPass && row.sol_configurado) return 'Su perfil no puede ver el usuario y la clave SOL, que PLAME necesita escribir';
  if (!hasUser) return 'Falta el usuario SOL';
  if (!hasPass) return 'Falta la clave SOL';
  return '';
}
