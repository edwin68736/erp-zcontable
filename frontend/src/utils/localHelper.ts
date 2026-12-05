/**
 * Auxiliar local de ZContable («ZContable Helper»): un programa pequeño que corre en la PC de la persona (solo escucha en
 * 127.0.0.1) y que puede hacer lo que un navegador no: abrir aplicaciones de escritorio y escribir en ellas. Hoy abre PLAME
 * (PDT 601) y escribe el RUC, el usuario y la clave SOL de la empresa. Código fuente: tools/zcontable-helper.
 *
 * Los datos viajan en el cuerpo de una petición a la propia PC, nunca en una dirección web.
 */

export const LOCAL_HELPER_URL = 'http://127.0.0.1:47831';
/** Instalador (el mismo programa): al abrirlo se copia, se inicia con Windows y arranca. */
export const LOCAL_HELPER_DOWNLOAD = '/downloads/ZContableHelper.exe';

/** PLAME puede tardar ~10 s en abrirse en frío; el auxiliar corta a los 75 s. */
const OPEN_TIMEOUT_MS = 90_000;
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

export type LocalHelperHealth = { version: string; plameInstalled: boolean };

function isAbort(e: unknown): boolean {
  return e instanceof DOMException && (e.name === 'TimeoutError' || e.name === 'AbortError');
}

/** Si el auxiliar está en marcha y si PLAME está instalado. Lanza `LocalHelperError('unreachable')` si no responde. */
export async function localHelperHealth(): Promise<LocalHelperHealth> {
  try {
    const res = await fetch(`${LOCAL_HELPER_URL}/v1/health`, { signal: AbortSignal.timeout(HEALTH_TIMEOUT_MS), cache: 'no-store' });
    const body = (await res.json()) as { version?: string; plame?: { installed?: boolean } };
    return { version: body.version ?? '', plameInstalled: Boolean(body.plame?.installed) };
  } catch {
    throw new LocalHelperError('unreachable', 'El auxiliar de ZContable no responde en esta PC.');
  }
}

/**
 * Pide al auxiliar que abra PLAME y entre con la clave SOL. Termina cuando PLAME ya tiene los datos escritos y se pulsó «Acceder».
 * Los errores traen el código del auxiliar (`plame_not_installed`, `screen_unknown`, `interrupted`, `busy`…) y un mensaje ya redactado.
 */
export async function openPlame(c: PlameCredentials): Promise<void> {
  let res: Response;
  try {
    res = await fetch(`${LOCAL_HELPER_URL}/v1/plame/open`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(c),
      signal: AbortSignal.timeout(OPEN_TIMEOUT_MS),
    });
  } catch (e) {
    if (isAbort(e)) throw new LocalHelperError('timeout', 'PLAME tardó demasiado en responder.');
    throw new LocalHelperError('unreachable', 'El auxiliar de ZContable no responde en esta PC.');
  }
  let body: { ok?: boolean; code?: string; message?: string } = {};
  try {
    body = await res.json();
  } catch {
    /* sin cuerpo: se usa el estado HTTP */
  }
  if (!res.ok || body.ok === false) {
    throw new LocalHelperError(body.code ?? `http_${res.status}`, body.message ?? 'No se pudo abrir PLAME.');
  }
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
