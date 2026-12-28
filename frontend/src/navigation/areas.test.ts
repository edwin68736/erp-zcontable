import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { P } from '../rbac/codes';
import {
  AREAS,
  AREA_STORAGE_KEY,
  areaFromPathname,
  getAccessibleAreas,
  permissionsLoaded,
  rememberArea,
  resolveCurrentArea,
} from './areas';
import { OPERATIONAL_MODULES, getVisibleOperationalModules, isStudioSectionVisible } from './sidebarConfig';

/** Almacenamiento mínimo para correr en el entorno de pruebas sin navegador. */
function stubBrowser(permissions: string[], local: Record<string, string> = {}) {
  const session: Record<string, string> = { permissions: JSON.stringify(permissions) };
  const mk = (data: Record<string, string>) => ({
    getItem: (k: string) => (k in data ? data[k] : null),
    setItem: (k: string, v: string) => {
      data[k] = v;
    },
    removeItem: (k: string) => {
      delete data[k];
    },
  });
  vi.stubGlobal('window', { sessionStorage: mk(session), localStorage: mk(local) });
  return local;
}

beforeEach(() => stubBrowser([]));
afterEach(() => vi.unstubAllGlobals());

describe('áreas del ERP', () => {
  it('hay dos áreas, con su ruta de Inicio y su permiso', () => {
    expect(AREAS.map((a) => a.id)).toEqual(['contabilidad', 'administracion']);
    expect(AREAS.map((a) => a.home)).toEqual(['/contabilidad', '/administracion']);
    expect(AREAS.map((a) => a.permission)).toEqual([P.accessAccounting, P.accessAdministration]);
    expect(AREAS.find((a) => a.id === 'administracion')?.ready).toBe(false);
  });

  it('cada módulo del menú pertenece a una sola área (ninguno se comparte)', () => {
    const deAdmin = ['adminResources', 'pos', 'incorporation', 'accountingFiles', 'adminFinance'];
    for (const m of OPERATIONAL_MODULES) {
      const owners = AREAS.filter((a) => (a.moduleIds as string[]).includes(m.id)).map((a) => a.id);
      expect(owners, `módulo ${m.id}`).toEqual([deAdmin.includes(m.id) ? 'administracion' : 'contabilidad']);
    }
  });

  it('las rutas de Administración empiezan con /administracion y no repiten las de Contabilidad', () => {
    const admin = OPERATIONAL_MODULES.filter((m) => (AREAS.find((a) => a.id === 'administracion')!.moduleIds as string[]).includes(m.id));
    const links = admin.flatMap((m) => m.entries.flatMap((e) => (e.type === 'link' ? [e] : e.items)));
    expect(links.length).toBeGreaterThan(0);
    for (const l of links) expect(l.to.startsWith('/administracion/'), l.to).toBe(true);
    const contabilidad = OPERATIONAL_MODULES.filter((m) => !admin.includes(m)).flatMap((m) => m.entries.flatMap((e) => (e.type === 'link' ? [e] : e.items)));
    const used = new Set(contabilidad.map((l) => l.to));
    for (const l of links) expect(used.has(l.to), `ruta compartida: ${l.to}`).toBe(false);
  });

  it('el área de una ruta sale de su módulo del menú, sin cambiar las URLs existentes', () => {
    expect(areaFromPathname('/')).toBeNull();
    expect(areaFromPathname('/contabilidad')).toBe('contabilidad');
    expect(areaFromPathname('/administracion')).toBe('administracion');
    expect(areaFromPathname('/administracion/proveedores/')).toBe('administracion');
    for (const p of [
      '/companies',
      '/companies/12/edit',
      '/payments',
      '/supervisors/activities/pdt-621',
      '/assistant/notificaciones-sunat/213',
      '/tools/notificaciones-sunat/213',
      '/dashboard',
      '/comprobantes',
      '/finance/claves-sol',
      '/finance/calendar',
      '/finance/tipo-de-cambio',
    ]) {
      expect(areaFromPathname(p), p).toBe('contabilidad');
    }
    for (const p of [
      '/pos',
      '/administracion/ventas',
      '/administracion/ventas/historial',
      '/administracion/recursos/calendario',
      '/administracion/recursos/cumpleanos',
      '/administracion/finanzas',
      '/administracion/archivos-contables',
    ]) {
      expect(areaFromPathname(p), p).toBe('administracion');
    }
  });

  it('el Recursos de Administración es propio: calendario y cumpleaños, sin las pantallas de Contabilidad', () => {
    stubBrowser([P.accessAccounting, P.accessAdministration, P.adminCalendarView, P.adminBirthdaysView, P.financeCalendarView]);
    const admin = AREAS.find((a) => a.id === 'administracion')!;
    const res = getVisibleOperationalModules(admin.moduleIds).find((m) => m.id === 'adminResources')!;
    const items = res.entries.flatMap((e) => (e.type === 'link' ? [e] : e.items)).map((l) => [l.label, l.to]);
    expect(items).toEqual([
      ['Calendario', '/administracion/recursos/calendario'],
      ['Cumpleaños', '/administracion/recursos/cumpleanos'],
    ]);
    // Sin los permisos propios de Administración el módulo no aparece (aunque tenga el calendario contable).
    stubBrowser([P.accessAdministration, P.financeCalendarView]);
    expect(getVisibleOperationalModules(admin.moduleIds).some((m) => m.id === 'adminResources')).toBe(false);
  });

  it('Estudio, perfil y cierre de sesión no son de ningún área', () => {
    for (const p of ['/users', '/users/roles', '/settings/firm', '/settings/security', '/profile', '/logout']) {
      expect(areaFromPathname(p), p).toBeNull();
    }
  });

  it('solo se ofrecen las áreas con permiso', () => {
    stubBrowser([P.accessAccounting]);
    expect(getAccessibleAreas().map((a) => a.id)).toEqual(['contabilidad']);
    stubBrowser([P.accessAccounting, P.accessAdministration]);
    expect(getAccessibleAreas().map((a) => a.id)).toEqual(['contabilidad', 'administracion']);
    stubBrowser([P.accessAdministration]);
    expect(getAccessibleAreas().map((a) => a.id)).toEqual(['administracion']);
    stubBrowser([]);
    expect(getAccessibleAreas()).toEqual([]);
    expect(permissionsLoaded()).toBe(false);
  });

  it('el menú de Administración trae sus cinco módulos en este orden, sin los de Contabilidad', () => {
    stubBrowser([
      P.accessAccounting,
      P.accessAdministration,
      P.companiesView,
      P.usersView,
      P.salesEmit,
      P.salesHistory,
      P.adminCalendarView,
      P.adminBirthdaysView,
      P.booksView,
      P.financeCalendarView,
    ]);
    const accounting = AREAS.find((a) => a.id === 'contabilidad')!;
    const admin = AREAS.find((a) => a.id === 'administracion')!;
    const labels = (ids: typeof admin.moduleIds) => getVisibleOperationalModules(ids).map((m) => m.label);
    expect(labels(admin.moduleIds)).toEqual([
      'Recursos',
      'Constitución de empresas',
      'Ventas',
      'Archivos contables',
      'Finanzas',
    ]);
    expect(labels(accounting.moduleIds)).toContain('Recursos');
    // Cada área tiene su propio módulo «Ventas» (rutas distintas): el de Contabilidad cuelga de /ventas.
    expect(labels(accounting.moduleIds)).toContain('Ventas');
    expect(accounting.moduleIds).toContain('accountingSales');
    expect(accounting.moduleIds).not.toContain('pos');
    expect(labels(accounting.moduleIds)).not.toContain('Finanzas');
    expect(labels(accounting.moduleIds).length).toBeGreaterThan(1);
  });

  it('quien administra ve «Estudio» aunque no tenga Finanzas ni Supervisores', () => {
    stubBrowser([P.accessAdministration, P.usersView]);
    expect(isStudioSectionVisible()).toBe(true);
    stubBrowser([P.usersView]);
    expect(isStudioSectionVisible()).toBe(false);
  });

  it('en una pantalla transversal se mantiene el último área recordada, si aún puede entrar', () => {
    const local = stubBrowser([P.accessAccounting, P.accessAdministration]);
    expect(resolveCurrentArea('/users')).toBe('contabilidad');
    rememberArea('administracion');
    expect(local[AREA_STORAGE_KEY]).toBe('administracion');
    expect(resolveCurrentArea('/users')).toBe('administracion');
    expect(resolveCurrentArea('/companies')).toBe('contabilidad');
    stubBrowser([P.accessAccounting], { [AREA_STORAGE_KEY]: 'administracion' });
    expect(resolveCurrentArea('/users')).toBe('contabilidad');
  });
});
