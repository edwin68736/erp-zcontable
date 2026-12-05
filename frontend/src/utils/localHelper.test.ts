import { afterEach, describe, expect, it, vi } from 'vitest';
import { LocalHelperError, localHelperHealth, openLoginInBrowser, openPlame, plameBlockedReason } from './localHelper';

const creds = { ruc: '20123456789', usuario: 'ABC12345', clave: 'Secreta123' };

function mockFetch(impl: (url: string, init?: RequestInit) => Promise<Response> | Response) {
  vi.stubGlobal('fetch', vi.fn(async (url: string, init?: RequestInit) => impl(url, init)));
}

const json = (status: number, body: unknown) => new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });

afterEach(() => vi.unstubAllGlobals());

describe('openPlame', () => {
  it('manda los datos en el cuerpo (nunca en la dirección) al servicio local', async () => {
    let seen: { url: string; init?: RequestInit } | null = null;
    mockFetch((url, init) => {
      seen = { url, init };
      return json(200, { ok: true });
    });
    await openPlame(creds);
    expect(seen!.url).toBe('http://127.0.0.1:47831/v1/plame/open');
    expect(seen!.url).not.toContain('Secreta');
    expect(seen!.init?.method).toBe('POST');
    expect(JSON.parse(String(seen!.init?.body))).toEqual(creds);
    expect((seen!.init?.headers as Record<string, string>)['Content-Type']).toBe('application/json');
  });

  it('si el auxiliar no responde, el error es «unreachable»', async () => {
    mockFetch(() => {
      throw new TypeError('Failed to fetch');
    });
    await expect(openPlame(creds)).rejects.toMatchObject({ name: 'LocalHelperError', code: 'unreachable' });
  });

  it('si se agota el tiempo, el error es «timeout»', async () => {
    mockFetch(() => {
      throw new DOMException('timeout', 'TimeoutError');
    });
    await expect(openPlame(creds)).rejects.toMatchObject({ code: 'timeout' });
  });

  it('un error del auxiliar conserva su código y su mensaje', async () => {
    mockFetch(() => json(409, { ok: false, code: 'screen_unknown', message: 'PLAME ya está abierto pero no en la pantalla de acceso' }));
    const err = await openPlame(creds).catch((e) => e as LocalHelperError);
    expect(err).toBeInstanceOf(LocalHelperError);
    expect(err.code).toBe('screen_unknown');
    expect(err.message).toContain('pantalla de acceso');
  });

  it('una respuesta sin cuerpo se reporta con el estado HTTP', async () => {
    mockFetch(() => new Response('', { status: 502 }));
    await expect(openPlame(creds)).rejects.toMatchObject({ code: 'http_502' });
  });
});

describe('localHelperHealth', () => {
  it('lee la versión y si PLAME está instalado', async () => {
    mockFetch(() => json(200, { ok: true, version: '1.0.0', plame: { installed: true } }));
    await expect(localHelperHealth()).resolves.toEqual({ version: '1.0.0', plameInstalled: true, loginSupported: false, browser: '' });
  });

  it('un auxiliar nuevo anuncia que sabe entrar a sitios web y con qué navegador', async () => {
    mockFetch(() => json(200, { ok: true, version: '1.1.0', plame: { installed: false }, login: { supported: true, browser: 'Chrome' } }));
    await expect(localHelperHealth()).resolves.toMatchObject({ loginSupported: true, browser: 'Chrome', plameInstalled: false });
  });

  it('sin auxiliar: «unreachable»', async () => {
    mockFetch(() => {
      throw new TypeError('Failed to fetch');
    });
    await expect(localHelperHealth()).rejects.toMatchObject({ code: 'unreachable' });
  });
});

describe('plameBlockedReason', () => {
  it('con RUC, usuario y clave a la vista se puede', () => {
    expect(plameBlockedReason({ ruc: '20123456789', sol_usuario: 'U', sol_clave: 'C' })).toBe('');
  });
  it('dice qué falta', () => {
    expect(plameBlockedReason({ ruc: '', sol_usuario: 'U', sol_clave: 'C' })).toBe('Falta el RUC');
    expect(plameBlockedReason({ ruc: '1', sol_usuario: '', sol_clave: 'C' })).toBe('Falta el usuario SOL');
    expect(plameBlockedReason({ ruc: '1', sol_usuario: 'U', sol_clave: ' ' })).toBe('Falta la clave SOL');
  });
  it('sin permiso para ver la clave no alcanza aunque esté configurada', () => {
    expect(plameBlockedReason({ ruc: '1', sol_usuario: '', sol_clave: '', sol_configurado: true })).toContain('no puede ver');
  });
});

describe('openLoginInBrowser', () => {
  const login = { url: 'https://demo.tukifac.com/login', usuario: 'ana@empresa.pe', clave: 'Cl@ve 1&2', documento: '20123456786' };

  it('manda url, usuario y clave en el cuerpo (nunca en la dirección) y devuelve si se envió el formulario', async () => {
    let seen: { url: string; init?: RequestInit } | null = null;
    mockFetch((url, init) => {
      seen = { url, init };
      return json(200, { ok: true, submitted: false, reason: 'captcha' });
    });
    await expect(openLoginInBrowser(login)).resolves.toEqual({ submitted: false, reason: 'captcha' });
    expect(seen!.url).toBe('http://127.0.0.1:47831/v1/login/open');
    expect(seen!.url).not.toContain('Cl@ve');
    expect(JSON.parse(String(seen!.init?.body))).toEqual(login);
    expect((seen!.init?.headers as Record<string, string>)['Content-Type']).toBe('application/json');
  });

  it('un error del auxiliar conserva su código (p. ej. el sitio redirigió a otro dominio)', async () => {
    mockFetch(() => json(409, { ok: false, code: 'other_site', message: 'El sitio redirigió a otro dominio' }));
    await expect(openLoginInBrowser(login)).rejects.toMatchObject({ code: 'other_site', message: 'El sitio redirigió a otro dominio' });
  });

  it('sin auxiliar: «unreachable»', async () => {
    mockFetch(() => {
      throw new TypeError('Failed to fetch');
    });
    await expect(openLoginInBrowser(login)).rejects.toMatchObject({ code: 'unreachable' });
  });
});
