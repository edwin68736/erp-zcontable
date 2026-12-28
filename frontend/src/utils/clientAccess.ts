/**
 * Reglas y utilidades puras de la administración de la app Android de clientes («ZContable Clientes»).
 * Reflejan las validaciones del servidor (backend/clientapi/access y manage): el servidor es quien manda; aquí solo se
 * avisa antes de enviar para ahorrar la ida y vuelta. No dependen de React ni de la red, por eso se prueban solas.
 */

// ───────────────────────────── Errores de la API ─────────────────────────────

/**
 * Mensaje legible de un error de /api/client-access/*. Esta API responde `{ code, message }` (el resto del ERP usa
 * `{ error }`), así que se leen las dos formas. 403 = falta el permiso; 503 = módulo sin configurar.
 */
export function clientApiErrorMessage(err: unknown, fallback: string): string {
  const res = (err as { response?: { status?: number; data?: { message?: unknown; error?: unknown } } } | null)?.response;
  const msg = res?.data?.message ?? res?.data?.error;
  if (typeof msg === 'string' && msg.trim()) return msg.trim();
  if (res?.status === 403) return 'No tiene permiso para administrar la app de clientes.';
  if (res?.status === 404) return 'No se encontró lo que busca. Puede que ya no exista.';
  if (res?.status === 503) return 'La app de clientes no está configurada en el servidor.';
  return fallback;
}

/** Código de error de la API (`username_taken`, `invalid_whatsapp`…), si lo hay. */
export function clientApiErrorCode(err: unknown): string {
  const code = (err as { response?: { data?: { code?: unknown } } } | null)?.response?.data?.code;
  return typeof code === 'string' ? code : '';
}

// ───────────────────────────── Accesos (usuarios de la app) ─────────────────────────────

/** Igual que el servidor: 3 a 60 caracteres, minúsculas/números, y . _ - después del primero. */
export const USERNAME_RE = /^[a-z0-9][a-z0-9._-]{2,59}$/;

/** El servidor guarda el usuario en minúsculas y sin espacios en los extremos. */
export const normalizeUsername = (v: string): string => v.trim().toLowerCase();

export interface CreateAccessDraft {
  username: string;
  name: string;
  phone: string;
}

/** Devuelve el primer problema del formulario «Crear acceso», o '' si está bien. */
export function validateCreateAccess(d: CreateAccessDraft): string {
  if (!USERNAME_RE.test(normalizeUsername(d.username))) {
    return 'El usuario debe tener de 3 a 60 caracteres: letras, números, punto, guion o guion bajo.';
  }
  const name = d.name.trim();
  if (!name) return 'Escriba el nombre de la persona.';
  if (name.length > 255) return 'El nombre es demasiado largo (máximo 255 caracteres).';
  if (d.phone.trim().length > 50) return 'El teléfono es demasiado largo.';
  return '';
}

export interface AccessStatusInput {
  active: boolean;
  locked: boolean;
  must_change_password: boolean;
  temp_password_expires_at?: string | null;
  last_login_at?: string | null;
}

export type AccessStatusKind = 'inactive' | 'locked' | 'temp_expired' | 'pending_first_login' | 'ok';

export interface AccessStatus {
  kind: AccessStatusKind;
  label: string;
  /** Color del distintivo: coincide con las clases de Tailwind que usa la pantalla. */
  tone: 'slate' | 'red' | 'amber' | 'sky' | 'emerald';
  /** Explicación corta para el título (tooltip). */
  hint: string;
}

/**
 * Estado de una cuenta para el personal, de lo más grave a lo menos:
 * desactivada → bloqueada por intentos → clave temporal vencida → aún no entró → activa.
 */
export function accessStatus(a: AccessStatusInput, now: Date = new Date()): AccessStatus {
  if (!a.active) {
    return { kind: 'inactive', label: 'Sin acceso', tone: 'slate', hint: 'Cuenta desactivada o sin vínculo con esta empresa.' };
  }
  if (a.locked) {
    return { kind: 'locked', label: 'Bloqueado', tone: 'red', hint: 'Demasiados intentos fallidos. Use «Desbloquear».' };
  }
  if (a.must_change_password) {
    const exp = a.temp_password_expires_at ? new Date(a.temp_password_expires_at) : null;
    if (exp && !Number.isNaN(exp.getTime()) && exp.getTime() < now.getTime()) {
      return { kind: 'temp_expired', label: 'Clave vencida', tone: 'amber', hint: 'La clave temporal venció. Use «Restablecer contraseña».' };
    }
    return { kind: 'pending_first_login', label: 'Pendiente de ingresar', tone: 'sky', hint: 'Aún no cambia la clave temporal.' };
  }
  return { kind: 'ok', label: 'Activo', tone: 'emerald', hint: 'Puede usar la app.' };
}

/** Texto de WhatsApp con el usuario y la clave temporal. Va sin número: la persona elige el contacto. */
export function whatsappCredentialsText(username: string, tempPassword: string, expiresLabel: string): string {
  return [
    'Hola, este es su acceso a la app ZContable Clientes:',
    `Usuario: ${username}`,
    `Clave temporal: ${tempPassword}`,
    expiresLabel ? `Vence: ${expiresLabel}. Al ingresar por primera vez la app le pedirá crear su propia contraseña.` : 'Al ingresar por primera vez la app le pedirá crear su propia contraseña.',
  ].join('\n');
}

/** Enlace de WhatsApp sin número (`wa.me/?text=`): se abre y la persona elige a quién enviarlo. */
export function whatsappShareUrl(text: string): string {
  return `https://wa.me/?text=${encodeURIComponent(text)}`;
}

// ───────────────────────────── Ajustes de la app ─────────────────────────────

/** Como el servidor: vacío borra el número; si no, 8 a 15 dígitos con solo + espacios - ( ). */
export function validateWhatsapp(v: string): string {
  const s = v.trim();
  if (!s) return '';
  if (s.length > 30) return 'El número de WhatsApp es demasiado largo.';
  if (!/^[0-9+\s\-()]+$/.test(s)) return 'El WhatsApp solo admite números, +, espacios, guiones y paréntesis.';
  const digits = s.replace(/\D/g, '').length;
  if (digits < 8 || digits > 15) return 'El WhatsApp debe tener entre 8 y 15 dígitos.';
  return '';
}

export const OFFICE_HOURS_MAX = 255;

export function validateOfficeHours(v: string): string {
  const s = v.trim();
  if ([...s].length > OFFICE_HOURS_MAX) return `El horario admite hasta ${OFFICE_HOURS_MAX} caracteres.`;
  if (/[\u0000-\u001f\u007f]/.test(s)) return 'El horario tiene caracteres no válidos (use una sola línea).';
  return '';
}

// ───────────────────────────── Equipo público ─────────────────────────────

export interface ProfileDraft {
  display_name: string;
  role_label: string;
  work_phone: string;
  work_email: string;
}

const EMAIL_RE = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

export function validateProfile(d: ProfileDraft): string {
  const name = d.display_name.trim();
  if (!name) return 'Escriba el nombre público.';
  if ([...name].length > 150) return 'El nombre público admite hasta 150 caracteres.';
  if ([...d.role_label.trim()].length > 100) return 'El cargo admite hasta 100 caracteres.';
  if ([...d.work_phone.trim()].length > 50) return 'El teléfono de trabajo admite hasta 50 caracteres.';
  const email = d.work_email.trim();
  if (email && (email.length > 255 || !EMAIL_RE.test(email))) return 'El correo de trabajo no es válido.';
  return '';
}

/** Tope de fotos y QR que acepta el servidor (2 MB, JPG o PNG). */
export const MAX_IMAGE_BYTES = 2 * 1024 * 1024;

/** Revisa la imagen elegida antes de subirla. El servidor la vuelve a revisar mirando el contenido real. */
export function validateImageFile(f: { name: string; size: number; type: string }): string {
  if (f.size <= 0) return 'El archivo está vacío.';
  if (f.size > MAX_IMAGE_BYTES) return 'La imagen no puede pesar más de 2 MB.';
  const okType = f.type === 'image/jpeg' || f.type === 'image/png';
  const okName = /\.(jpe?g|png)$/i.test(f.name);
  if (!okType && !okName) return 'Solo se aceptan imágenes JPG o PNG.';
  return '';
}

// ───────────────────────────── Cuentas de pago ─────────────────────────────

/** `rh` = recibo por honorarios; `factura` = el estudio emite factura. Cada juego se muestra según el comprobante. */
export type PaymentDocumentType = 'rh' | 'factura';

export const DOCUMENT_TYPE_LABEL: Record<PaymentDocumentType, string> = {
  rh: 'Recibo por honorarios (RH)',
  factura: 'Factura',
};

export interface PaymentAccountDraft {
  document_type: string;
  bank: string;
  holder: string;
  account_type: string;
  account_number: string;
  cci: string;
  sort_order: string;
}

export const SORT_ORDER_MAX = 1000;

export function validatePaymentAccount(d: PaymentAccountDraft): string {
  if (d.document_type !== 'rh' && d.document_type !== 'factura') return 'Elija el juego de datos: RH o Factura.';
  const bank = d.bank.trim();
  if (!bank) return 'Escriba el banco.';
  if ([...bank].length > 100) return 'El banco admite hasta 100 caracteres.';
  if ([...d.holder.trim()].length > 150) return 'El titular admite hasta 150 caracteres.';
  if ([...d.account_type.trim()].length > 40) return 'El tipo de cuenta admite hasta 40 caracteres.';
  const number = d.account_number.trim();
  const cci = d.cci.trim();
  if (!number && !cci) return 'Indique el número de cuenta o el CCI.';
  for (const [label, v] of [['El número de cuenta', number], ['El CCI', cci]] as const) {
    if ([...v].length > 40) return `${label} admite hasta 40 caracteres.`;
    if (!/^[0-9\- ]*$/.test(v)) return `${label} solo lleva números, espacios o guiones.`;
  }
  const order = Number(d.sort_order === '' ? 0 : d.sort_order);
  if (!Number.isInteger(order) || order < 0 || order > SORT_ORDER_MAX) return `El orden debe ser un número entero de 0 a ${SORT_ORDER_MAX}.`;
  return '';
}

/** Número de cuenta con espacios cada 4 dígitos para leerlo mejor (no cambia lo que se guarda). */
export function groupDigits(v: string): string {
  const s = v.replace(/[\s-]/g, '');
  if (!/^\d+$/.test(s)) return v;
  return s.replace(/(\d{4})(?=\d)/g, '$1 ');
}

// ───────────────────────────── Comunicados ─────────────────────────────

export const ANNOUNCEMENT_TITLE_MAX = 200;
export const ANNOUNCEMENT_BODY_MAX = 1000;
export const ANNOUNCEMENT_COMPANIES_MAX = 500;

export function validateAnnouncement(d: { title: string; body: string; companyCount: number }): string {
  const title = d.title.trim();
  if (!title) return 'Escriba el título del comunicado.';
  if ([...title].length > ANNOUNCEMENT_TITLE_MAX) return `El título admite hasta ${ANNOUNCEMENT_TITLE_MAX} caracteres.`;
  if ([...d.body.trim()].length > ANNOUNCEMENT_BODY_MAX) return `El texto admite hasta ${ANNOUNCEMENT_BODY_MAX} caracteres.`;
  if (d.companyCount < 1) return 'Elija al menos una empresa.';
  if (d.companyCount > ANNOUNCEMENT_COMPANIES_MAX) return `Puede elegir hasta ${ANNOUNCEMENT_COMPANIES_MAX} empresas por comunicado.`;
  return '';
}

/** «1 empresa» / «5 empresas». */
export const companiesLabel = (n: number): string => `${n} ${n === 1 ? 'empresa' : 'empresas'}`;

/** Resumen del resultado de publicar: cuántas se crearon y cuántas se omitieron por repetidas. */
export function announcementResultText(r: { created: number; skipped: number }): { title: string; text?: string; partial: boolean } {
  if (r.created === 0) {
    return {
      title: 'Comunicado ya publicado',
      text: 'El mismo texto ya se había enviado hoy a esas empresas, así que no se repitió.',
      partial: true,
    };
  }
  const title = `Comunicado publicado en ${companiesLabel(r.created)}`;
  if (r.skipped > 0) {
    return { title, text: `Se omitió ${companiesLabel(r.skipped)} por repetido (mismo texto, mismo día).`, partial: false };
  }
  return { title, partial: false };
}

// ───────────────────────────── Vincular usuario existente ─────────────────────────────

/** Tope del texto de búsqueda de cuentas (igual que el servidor). */
export const ACCOUNT_SEARCH_MAX = 100;

/** Texto que se envía al buscador: recortado y sin pasar del tope del servidor. */
export const normalizeSearchQuery = (q: string): string => [...q.trim()].slice(0, ACCOUNT_SEARCH_MAX).join('');

/** «Empresa A, Empresa B y 2 más»: las primeras empresas de la cuenta, solo las que tienen el vínculo activo. */
export function linkedCompaniesText(companies: { business_name: string; active: boolean }[], max = 2): string {
  const names = companies.filter((c) => c.active).map((c) => c.business_name);
  if (names.length === 0) return 'Sin empresas activas';
  if (names.length <= max) return names.join(', ');
  return `${names.slice(0, max).join(', ')} y ${names.length - max} más`;
}

/** Si una cuenta del buscador se puede vincular a la empresa destino, y si no, por qué. */
export function linkAvailability(a: { active: boolean; linked_to_company?: boolean }): { canLink: boolean; reason: string } {
  if (a.linked_to_company) return { canLink: false, reason: 'Ya tiene acceso a esta empresa' };
  if (!a.active) return { canLink: true, reason: 'La cuenta está desactivada: al vincularla seguirá sin poder ingresar hasta que la active' };
  return { canLink: true, reason: '' };
}

// ───────────────────────────── Dispositivos ─────────────────────────────

export interface DeviceView {
  label: string;
  platform: string;
  app_version: string;
  os_version: string;
  revoked: boolean;
  active_sessions: number;
}

/** Nombre para mostrar: la etiqueta que mandó la app o, si no hay, la plataforma. */
export function deviceName(d: Pick<DeviceView, 'label' | 'platform'>): string {
  const label = d.label.trim();
  if (label) return label;
  return d.platform.trim() ? `Teléfono ${d.platform.trim()}` : 'Teléfono sin nombre';
}

/** «Android 14 · app 1.2.0»; omite lo que no vino. */
export function deviceSoftware(d: Pick<DeviceView, 'platform' | 'app_version' | 'os_version'>): string {
  const os = d.platform.trim().toLowerCase() === 'android' ? 'Android' : d.platform.trim();
  const parts = [[os, d.os_version.trim()].filter(Boolean).join(' '), d.app_version.trim() ? `app ${d.app_version.trim()}` : ''].filter(Boolean);
  return parts.length ? parts.join(' · ') : '—';
}

export interface DeviceStatus {
  label: string;
  tone: 'slate' | 'red' | 'emerald';
  /** Se puede revocar: no está revocado. */
  canRevoke: boolean;
}

/** Revocado → «Revocado»; con sesiones abiertas → «Con sesión»; si no, «Sin sesión». */
export function deviceStatus(d: Pick<DeviceView, 'revoked' | 'active_sessions'>): DeviceStatus {
  if (d.revoked) return { label: 'Revocado', tone: 'red', canRevoke: false };
  if (d.active_sessions > 0) return { label: d.active_sessions === 1 ? '1 sesión abierta' : `${d.active_sessions} sesiones abiertas`, tone: 'emerald', canRevoke: true };
  return { label: 'Sin sesión abierta', tone: 'slate', canRevoke: true };
}

// ───────────────────────────── Historial de comunicados y personal elegible ─────────────────────────────

/** Quién publicó el comunicado; los anteriores al historial no tienen autor. */
export const announcementAuthor = (publishedBy: string): string => publishedBy.trim() || 'Sin registro (anterior al historial)';

/** Resumen de un texto largo para la lista (sin cortar a mitad de palabra cuando se puede). */
export function snippet(text: string, max = 140): string {
  const t = text.replace(/\s+/g, ' ').trim();
  const chars = [...t];
  if (chars.length <= max) return t;
  const cut = chars.slice(0, max).join('');
  const lastSpace = cut.lastIndexOf(' ');
  return `${(lastSpace > max * 0.6 ? cut.slice(0, lastSpace) : cut).trimEnd()}…`;
}

/** «Ana Pérez — Contador»: nombre y roles de una persona elegible; solo el nombre si no tiene rol. */
export function eligibleStaffLabel(s: { name: string; role: string }): string {
  return s.role.trim() ? `${s.name} — ${s.role.trim()}` : s.name;
}
