import { describe, expect, it } from 'vitest';
import {
  accessStatus,
  announcementResultText,
  clientApiErrorCode,
  clientApiErrorMessage,
  companiesLabel,
  groupDigits,
  normalizeUsername,
  validateAnnouncement,
  validateCreateAccess,
  validateImageFile,
  validateOfficeHours,
  validatePaymentAccount,
  validateProfile,
  validateWhatsapp,
  whatsappCredentialsText,
  whatsappShareUrl,
  type PaymentAccountDraft,
} from './clientAccess';

const err = (status: number, data: unknown) => ({ response: { status, data } });

describe('errores de la API de la app de clientes', () => {
  it('lee el mensaje de la forma { code, message } y de la forma { error } del ERP', () => {
    expect(clientApiErrorMessage(err(409, { code: 'username_taken', message: 'Ese usuario ya existe. Elija otro.' }), 'x')).toBe(
      'Ese usuario ya existe. Elija otro.',
    );
    expect(clientApiErrorMessage(err(400, { error: 'Dato inválido' }), 'x')).toBe('Dato inválido');
    expect(clientApiErrorCode(err(409, { code: 'username_taken', message: 'm' }))).toBe('username_taken');
    expect(clientApiErrorCode(new Error('x'))).toBe('');
  });

  it('sin mensaje del servidor, explica 403, 404 y 503 y si no usa el texto de respaldo', () => {
    expect(clientApiErrorMessage(err(403, {}), 'x')).toMatch(/permiso/);
    expect(clientApiErrorMessage(err(404, null), 'x')).toMatch(/No se encontró/);
    expect(clientApiErrorMessage(err(503, {}), 'x')).toMatch(/no está configurada/);
    expect(clientApiErrorMessage(err(500, {}), 'Respaldo')).toBe('Respaldo');
    expect(clientApiErrorMessage(null, 'Respaldo')).toBe('Respaldo');
  });
});

describe('crear acceso', () => {
  it('normaliza el usuario como el servidor (minúsculas, sin espacios en los extremos)', () => {
    expect(normalizeUsername('  Juan.Perez ')).toBe('juan.perez');
  });

  it('acepta un usuario válido y rechaza los que el servidor rechazaría', () => {
    const ok = { username: 'Juan.Perez', name: 'Juan Pérez', phone: '' };
    expect(validateCreateAccess(ok)).toBe('');
    expect(validateCreateAccess({ ...ok, username: 'ab' })).toMatch(/3 a 60/);
    expect(validateCreateAccess({ ...ok, username: '.juan' })).toMatch(/3 a 60/);
    expect(validateCreateAccess({ ...ok, username: 'juan perez' })).toMatch(/3 a 60/);
    expect(validateCreateAccess({ ...ok, username: 'a'.repeat(61) })).toMatch(/3 a 60/);
    expect(validateCreateAccess({ ...ok, name: '  ' })).toMatch(/nombre/);
  });
});

describe('estado de una cuenta', () => {
  const now = new Date('2026-12-27T12:00:00Z');
  const base = { active: true, locked: false, must_change_password: false };

  it('de lo más grave a lo menos', () => {
    expect(accessStatus({ ...base, active: false, locked: true }, now).kind).toBe('inactive');
    expect(accessStatus({ ...base, locked: true, must_change_password: true }, now).kind).toBe('locked');
    expect(accessStatus({ ...base, must_change_password: true, temp_password_expires_at: '2026-12-26T00:00:00Z' }, now).kind).toBe('temp_expired');
    expect(accessStatus({ ...base, must_change_password: true, temp_password_expires_at: '2026-12-29T00:00:00Z' }, now).kind).toBe('pending_first_login');
    expect(accessStatus(base, now)).toMatchObject({ kind: 'ok', label: 'Activo', tone: 'emerald' });
  });

  it('una clave temporal sin fecha no se da por vencida', () => {
    expect(accessStatus({ ...base, must_change_password: true }, now).kind).toBe('pending_first_login');
  });
});

describe('WhatsApp con las credenciales', () => {
  it('arma el texto con usuario, clave y vencimiento', () => {
    const t = whatsappCredentialsText('juan', 'Ab3dEf6hJk9m', '30/12/2026 12:00');
    expect(t).toContain('Usuario: juan');
    expect(t).toContain('Clave temporal: Ab3dEf6hJk9m');
    expect(t).toContain('Vence: 30/12/2026 12:00');
  });

  it('el enlace no lleva número y codifica el texto', () => {
    const url = whatsappShareUrl('Hola & adiós\nusuario: a b');
    expect(url.startsWith('https://wa.me/?text=')).toBe(true);
    expect(url).not.toMatch(/wa\.me\/\d/);
    expect(decodeURIComponent(url.slice('https://wa.me/?text='.length))).toBe('Hola & adiós\nusuario: a b');
  });
});

describe('ajustes de la app', () => {
  it('el WhatsApp vacío se acepta (borra el número) y lo demás sigue la regla del servidor', () => {
    expect(validateWhatsapp('')).toBe('');
    expect(validateWhatsapp('+51 987 654 321')).toBe('');
    expect(validateWhatsapp('(054) 123-456')).toBe('');
    expect(validateWhatsapp('1234567')).toMatch(/entre 8 y 15/);
    expect(validateWhatsapp('1234567890123456')).toMatch(/entre 8 y 15/);
    expect(validateWhatsapp('987abc654')).toMatch(/solo admite/);
  });

  it('el horario admite hasta 255 caracteres y una sola línea', () => {
    expect(validateOfficeHours('Lun–vie 9:00–18:00 · Sáb 9:00–13:00')).toBe('');
    expect(validateOfficeHours('x'.repeat(256))).toMatch(/255/);
    expect(validateOfficeHours('línea 1\nlínea 2')).toMatch(/caracteres no válidos/);
  });
});

describe('equipo público', () => {
  const ok = { display_name: 'María Quispe', role_label: 'Contadora', work_phone: '987654321', work_email: 'maria@estudio.pe' };

  it('exige nombre público y valida el correo', () => {
    expect(validateProfile(ok)).toBe('');
    expect(validateProfile({ ...ok, work_email: '' })).toBe('');
    expect(validateProfile({ ...ok, display_name: ' ' })).toMatch(/nombre público/);
    expect(validateProfile({ ...ok, work_email: 'maria@' })).toMatch(/correo/);
    expect(validateProfile({ ...ok, role_label: 'x'.repeat(101) })).toMatch(/cargo/);
  });

  it('las imágenes: JPG o PNG de hasta 2 MB', () => {
    expect(validateImageFile({ name: 'foto.JPG', size: 1000, type: 'image/jpeg' })).toBe('');
    expect(validateImageFile({ name: 'qr.png', size: 2 * 1024 * 1024, type: 'image/png' })).toBe('');
    expect(validateImageFile({ name: 'qr.png', size: 2 * 1024 * 1024 + 1, type: 'image/png' })).toMatch(/2 MB/);
    expect(validateImageFile({ name: 'foto.gif', size: 10, type: 'image/gif' })).toMatch(/JPG o PNG/);
    expect(validateImageFile({ name: 'foto.png', size: 0, type: 'image/png' })).toMatch(/vacío/);
  });
});

describe('cuentas de pago', () => {
  const ok: PaymentAccountDraft = {
    document_type: 'rh',
    bank: 'BCP',
    holder: 'Estudio Contable SAC',
    account_type: 'Corriente',
    account_number: '191-12345678-0-12',
    cci: '00219100123456780123',
    sort_order: '1',
  };

  it('acepta una cuenta completa y una con solo CCI', () => {
    expect(validatePaymentAccount(ok)).toBe('');
    expect(validatePaymentAccount({ ...ok, account_number: '' })).toBe('');
    expect(validatePaymentAccount({ ...ok, sort_order: '' })).toBe('');
  });

  it('rechaza lo que el servidor rechaza', () => {
    expect(validatePaymentAccount({ ...ok, document_type: '' })).toMatch(/RH o Factura/);
    expect(validatePaymentAccount({ ...ok, bank: '' })).toMatch(/banco/);
    expect(validatePaymentAccount({ ...ok, account_number: '', cci: '' })).toMatch(/número de cuenta o el CCI/);
    expect(validatePaymentAccount({ ...ok, account_number: '12AB' })).toMatch(/solo lleva números/);
    expect(validatePaymentAccount({ ...ok, sort_order: '1001' })).toMatch(/0 a 1000/);
    expect(validatePaymentAccount({ ...ok, sort_order: '-1' })).toMatch(/0 a 1000/);
    expect(validatePaymentAccount({ ...ok, sort_order: '1.5' })).toMatch(/entero/);
  });

  it('agrupa los dígitos de a 4 solo para leerlos', () => {
    expect(groupDigits('00219100123456780123')).toBe('0021 9100 1234 5678 0123');
    expect(groupDigits('191-12345678-0-12')).toBe('1911 2345 6780 12');
    expect(groupDigits('abc')).toBe('abc');
  });
});

describe('comunicados', () => {
  it('pide título, texto dentro del límite y de 1 a 500 empresas', () => {
    expect(validateAnnouncement({ title: 'Feriado', body: 'No atendemos', companyCount: 3 })).toBe('');
    expect(validateAnnouncement({ title: ' ', body: '', companyCount: 3 })).toMatch(/título/);
    expect(validateAnnouncement({ title: 'x'.repeat(201), body: '', companyCount: 3 })).toMatch(/200/);
    expect(validateAnnouncement({ title: 'a', body: 'x'.repeat(1001), companyCount: 3 })).toMatch(/1000/);
    expect(validateAnnouncement({ title: 'a', body: '', companyCount: 0 })).toMatch(/al menos una empresa/);
    expect(validateAnnouncement({ title: 'a', body: '', companyCount: 501 })).toMatch(/500/);
  });

  it('cuenta caracteres, no bytes (tildes y emojis)', () => {
    expect(validateAnnouncement({ title: 'á'.repeat(200), body: '', companyCount: 1 })).toBe('');
  });

  it('resume el resultado de publicar', () => {
    expect(companiesLabel(1)).toBe('1 empresa');
    expect(companiesLabel(2)).toBe('2 empresas');
    expect(announcementResultText({ created: 3, skipped: 0 })).toEqual({ title: 'Comunicado publicado en 3 empresas', partial: false });
    expect(announcementResultText({ created: 1, skipped: 2 })).toMatchObject({ title: 'Comunicado publicado en 1 empresa', partial: false });
    expect(announcementResultText({ created: 1, skipped: 2 }).text).toMatch(/2 empresas/);
    expect(announcementResultText({ created: 0, skipped: 4 })).toMatchObject({ title: 'Comunicado ya publicado', partial: true });
  });
});
