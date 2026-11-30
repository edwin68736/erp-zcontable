import { describe, expect, it } from 'vitest';
import { canOfferEdge, isSunatDestination, parseSunatBridgeHash, sunatBridgeUrl } from './sunatBridge';

const URL_OK = 'https://e-menu.sunat.gob.pe/cl-ti-itmenu2/AutenticaMenuInternetPlataforma.htm?code=A1&state=x%3D%3D';

describe('abrir SUNAT en otro navegador', () => {
  it('el enlace intermedio conserva el destino y la dirección exacta, y no la manda al servidor', () => {
    const link = sunatBridgeUrl(URL_OK, 'pagos', 'https://zcontables.net');
    expect(link.startsWith('https://zcontables.net/abrir-sunat#')).toBe(true);
    expect(link.split('#')[0]).not.toContain('code');
    expect(parseSunatBridgeHash(`#${link.split('#')[1]}`)).toEqual({ target: 'pagos', url: URL_OK });
  });

  it('solo acepta SUNAT o SUNAFIL por https', () => {
    expect(isSunatDestination('https://casillaelectronica.sunafil.gob.pe/si.inbox/x')).toBe(true);
    for (const bad of [
      'http://e-menu.sunat.gob.pe/x',
      'https://sunat.gob.pe.evil.com/x',
      'https://evilsunat.gob.pe/x',
      'https://user:pass@e-menu.sunat.gob.pe/x',
      'javascript:alert(1)',
      '',
    ]) {
      expect(isSunatDestination(bad)).toBe(false);
    }
    expect(parseSunatBridgeHash('#t=pagos&u=https%3A%2F%2Fevil.com')).toBeNull();
    expect(parseSunatBridgeHash(`#t=otro&u=${encodeURIComponent(URL_OK)}`)).toBeNull();
    expect(parseSunatBridgeHash('')).toBeNull();
  });

  it('ofrece Edge solo en Windows y fuera de Edge', () => {
    expect(canOfferEdge('Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/140.0 Safari/537.36')).toBe(true);
    expect(canOfferEdge('Mozilla/5.0 (Windows NT 10.0; Win64; x64) Gecko/20100101 Firefox/140.0')).toBe(true);
    expect(canOfferEdge('Mozilla/5.0 (Windows NT 10.0) Chrome/140.0 Safari/537.36 Edg/140.0')).toBe(false);
    expect(canOfferEdge('Mozilla/5.0 (Linux; Android 14) Chrome/140.0 Mobile')).toBe(false);
  });
});
