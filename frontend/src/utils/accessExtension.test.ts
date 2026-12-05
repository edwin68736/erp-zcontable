import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { accessExtensionAvailable, openLoginViaExtension } from './accessExtension';

type Listener = (ev: { data: unknown; source: unknown; origin: string }) => void;

/** Un `window` mínimo: postMessage entrega el mensaje a los oyentes, como hace el navegador con la propia página. */
function fakeWindow(extension: ((msg: Record<string, unknown>) => Record<string, unknown> | null) | null) {
  const listeners = new Set<Listener>();
  const posted: Record<string, unknown>[] = [];
  const win: Record<string, unknown> = {
    location: { origin: 'https://zcontables.net' },
    addEventListener: (_: string, l: Listener) => listeners.add(l),
    removeEventListener: (_: string, l: Listener) => listeners.delete(l),
    postMessage: (msg: Record<string, unknown>) => {
      if (msg.source !== 'zcontable-erp') return; // lo que la extensión mandaría de vuelta ya no se vuelve a procesar
      posted.push(msg);
      const reply = extension ? extension(msg) : null;
      if (reply) queueMicrotask(() => listeners.forEach((l) => l({ data: { source: 'zcontable-ext', id: msg.id, ...reply }, source: win, origin: 'https://zcontables.net' })));
    },
  };
  vi.stubGlobal('window', win);
  return { posted, listeners };
}

beforeEach(() => vi.useFakeTimers());
afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

describe('accessExtensionAvailable', () => {
  it('con la extensión instalada responde pong', async () => {
    fakeWindow((m) => (m.type === 'ping' ? { type: 'pong', version: '1.0.0' } : null));
    await expect(accessExtensionAvailable()).resolves.toBe(true);
  });

  it('sin la extensión nadie contesta y se da por no instalada (sin dejar oyentes)', async () => {
    const { listeners } = fakeWindow(null);
    const p = accessExtensionAvailable();
    await vi.advanceTimersByTimeAsync(1000);
    await expect(p).resolves.toBe(false);
    expect(listeners.size).toBe(0);
  });

  it('ignora respuestas que no son de la extensión o de otro mensaje', async () => {
    const { listeners } = fakeWindow(null);
    const p = accessExtensionAvailable();
    listeners.forEach((l) => l({ data: { source: 'otro', id: 'x', type: 'pong' }, source: window, origin: 'https://zcontables.net' }));
    listeners.forEach((l) => l({ data: { source: 'zcontable-ext', id: 'otro-id', type: 'pong' }, source: window, origin: 'https://zcontables.net' }));
    await vi.advanceTimersByTimeAsync(1000);
    await expect(p).resolves.toBe(false);
  });
});

describe('openLoginViaExtension', () => {
  it('manda la orden con los datos solo a esta página y devuelve el resultado', async () => {
    const { posted } = fakeWindow((m) => (m.type === 'open-login' ? { type: 'result', ok: true } : null));
    const r = await openLoginViaExtension({ url: 'https://x.app.tukifac.pe/login', usuario: 'u@x.pe', clave: 'secreta' });
    expect(r).toEqual({ ok: true, reason: undefined });
    expect(posted[0]).toMatchObject({ source: 'zcontable-erp', type: 'open-login', url: 'https://x.app.tukifac.pe/login', usuario: 'u@x.pe', clave: 'secreta' });
  });

  it('propaga el motivo si la extensión lo rechaza', async () => {
    fakeWindow(() => ({ type: 'result', ok: false, reason: 'invalid_url' }));
    await expect(openLoginViaExtension({ url: 'x', usuario: 'u', clave: 'c' })).resolves.toEqual({ ok: false, reason: 'invalid_url' });
  });

  it('si no responde, no_response', async () => {
    fakeWindow(null);
    const p = openLoginViaExtension({ url: 'https://x.pe', usuario: 'u', clave: 'c' });
    await vi.advanceTimersByTimeAsync(6000);
    await expect(p).resolves.toEqual({ ok: false, reason: 'no_response' });
  });
});
