import { describe, expect, it } from 'vitest';
import { accessSiteUrl } from './accessLinks';

describe('enlace de un sitio de acceso (facturador)', () => {
  it('sin esquema se asume https', () => {
    expect(accessSiteUrl('facturador.empresa.com/login')).toBe('https://facturador.empresa.com/login');
    expect(accessSiteUrl('  mifacturador.pe  ')).toBe('https://mifacturador.pe/');
  });

  it('respeta http y https', () => {
    expect(accessSiteUrl('http://192.168.1.5:8080/app')).toBe('http://192.168.1.5:8080/app');
    expect(accessSiteUrl('https://x.pe')).toBe('https://x.pe/');
  });

  it('rechaza otros esquemas y los vacíos', () => {
    expect(accessSiteUrl('javascript:alert(1)')).toBe('');
    expect(accessSiteUrl('data:text/html,hola')).toBe('');
    expect(accessSiteUrl('file:///c:/x')).toBe('');
    expect(accessSiteUrl('')).toBe('');
    expect(accessSiteUrl(undefined)).toBe('');
  });
});
