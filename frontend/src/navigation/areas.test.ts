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
import { OPERATIONAL_MODULES, filterSidebarEntries, getVisibleOperationalModules } from './sidebarConfig';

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
  it('hay tres áreas, con su ruta de Inicio y su permiso', () => {
    expect(AREAS.map((a) => a.id)).toEqual(['contabilidad', 'administracion', 'estudio']);
    expect(AREAS.map((a) => a.home)).toEqual(['/contabilidad', '/administracion', '/estudio']);
    expect(AREAS.map((a) => a.permission)).toEqual([P.accessAccounting, P.accessAdministration, P.accessStudioArea]);
    expect(AREAS.find((a) => a.id === 'administracion')?.ready).toBe(false);
  });

  it('cada módulo del menú pertenece a una sola área (ninguno se comparte)', () => {
    const deAdmin = ['adminResources', 'pos', 'incorporation', 'accountingFiles', 'adminFinance'];
    for (const m of OPERATIONAL_MODULES) {
      const owners = AREAS.filter((a) => (a.moduleIds as string[]).includes(m.id)).map((a) => a.id);
      const esperada = m.id === 'studio' ? 'estudio' : deAdmin.includes(m.id) ? 'administracion' : 'contabilidad';
      expect(owners, `módulo ${m.id}`).toEqual([esperada]);
    }
  });

  it('las rutas de Administración empiezan con /administracion y no repiten las de Contabilidad', () => {
    const admin = OPERATIONAL_MODULES.filter((m) => (AREAS.find((a) => a.id === 'administracion')!.moduleIds as string[]).includes(m.id));
    const links = admin.flatMap((m) => m.entries.flatMap((e) => (e.type === 'link' ? [e] : e.items)));
    expect(links.length).toBeGreaterThan(0);
    for (const l of links) expect(l.to.startsWith('/administracion/'), l.to).toBe(true);
    const contabilidad = OPERATIONAL_MODULES.filter((m) => !admin.includes(m) && m.id !== 'studio').flatMap((m) => m.entries.flatMap((e) => (e.type === 'link' ? [e] : e.items)));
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

  it('Estudio es un área propia: sus pantallas ya no cuelgan de Contabilidad ni de Administración', () => {
    expect(areaFromPathname('/estudio')).toBe('estudio');
    for (const p of [
      '/users',
      '/users/new',
      '/users/roles',
      '/settings/firm',
      '/settings/security',
      '/settings/client-app',
      '/settings/einvoice',
      '/settings/fiscal-series',
      '/settings/activity-configuration',
      '/settings/birthday-card',
      '/finance/activity-templates',
      '/subscription-plans',
      '/subscription-plans/new',
    ]) {
      expect(areaFromPathname(p), p).toBe('estudio');
    }
  });

  it('el perfil y el cierre de sesión no son de ningún área', () => {
    for (const p of ['/profile', '/logout']) {
      expect(areaFromPathname(p), p).toBeNull();
    }
  });

  it('el menú de Estudio trae solo ajustes generales y la configuración de cada área', () => {
    stubBrowser([
      P.accessStudioArea,
      P.settingsFirmView,
      P.usersView,
      P.rbacRolesView,
      P.securityEventsView,
      P.fiscalSeriesView,
      P.financeCalendarView,
      P.subscriptionPlansView,
    ]);
    const estudio = AREAS.find((a) => a.id === 'estudio')!;
    const mods = getVisibleOperationalModules(estudio.moduleIds);
    expect(mods.map((m) => m.label)).toEqual(['Estudio']);
    const links = mods[0].entries.flatMap((e) => (e.type === 'link' ? [e] : e.items)).map((l) => l.to);
    expect(links).toEqual([
      '/settings/firm',
      '/users',
      '/users/roles',
      '/settings/security',
      '/settings/client-app',
      '/settings/fiscal-series',
      '/settings/einvoice',
      '/settings/activity-configuration',
      '/finance/activity-templates',
      '/subscription-plans',
      '/settings/birthday-card',
    ]);
    // Contabilidad y Administración ya no traen el bloque Estudio.
    for (const id of ['contabilidad', 'administracion'] as const) {
      const area = AREAS.find((a) => a.id === id)!;
      expect(getVisibleOperationalModules(area.moduleIds).some((m) => m.id === 'studio'), id).toBe(false);
    }
  });

  it('«App de clientes» es un ítem del menú de Estudio y exige su permiso (también de Estudio)', () => {
    const estudio = AREAS.find((a) => a.id === 'estudio')!;
    const links = () =>
      getVisibleOperationalModules(estudio.moduleIds)
        .flatMap((m) => filterSidebarEntries(m.entries))
        .flatMap((e) => (e.type === 'link' ? [e] : e.items))
        .map((l) => l.to);
    stubBrowser([P.accessStudioArea, P.securityEventsView]);
    expect(links()).not.toContain('/settings/client-app');
    stubBrowser([P.accessStudioArea, P.clientAccessManage]);
    expect(links()).toEqual(['/settings/client-app']);
    expect(P.clientAccessManage.startsWith('estudio.')).toBe(true);
  });

  it('solo se ofrecen las áreas con permiso', () => {
    stubBrowser([P.accessAccounting]);
    expect(getAccessibleAreas().map((a) => a.id)).toEqual(['contabilidad']);
    stubBrowser([P.accessAccounting, P.accessAdministration]);
    expect(getAccessibleAreas().map((a) => a.id)).toEqual(['contabilidad', 'administracion']);
    stubBrowser([P.accessAccounting, P.accessAdministration, P.accessStudioArea]);
    expect(getAccessibleAreas().map((a) => a.id)).toEqual(['contabilidad', 'administracion', 'estudio']);
    stubBrowser([P.accessStudioArea]);
    expect(getAccessibleAreas().map((a) => a.id)).toEqual(['estudio']);
    stubBrowser([P.accessAdministration]);
    expect(getAccessibleAreas().map((a) => a.id)).toEqual(['administracion']);
    stubBrowser([]);
    expect(getAccessibleAreas()).toEqual([]);
    expect(permissionsLoaded()).toBe(false);
  });

  it('los permisos de Ventas de Contabilidad no abren el módulo Ventas de Administración (ni al revés)', () => {
    const admin = AREAS.find((a) => a.id === 'administracion')!;
    const accounting = AREAS.find((a) => a.id === 'contabilidad')!;
    const labels = (ids: typeof admin.moduleIds) => getVisibleOperationalModules(ids).map((m) => m.label);
    stubBrowser([P.accessAccounting, P.accessAdministration, P.salesEmit, P.salesHistory]);
    expect(labels(admin.moduleIds)).not.toContain('Ventas');
    expect(labels(accounting.moduleIds)).toContain('Ventas');
    stubBrowser([P.accessAccounting, P.accessAdministration, P.adminSalesEmit, P.adminSalesHistory]);
    expect(labels(admin.moduleIds)).toContain('Ventas');
    expect(labels(accounting.moduleIds)).not.toContain('Ventas');
  });

  it('el menú de Administración trae sus cinco módulos en este orden, sin los de Contabilidad', () => {
    stubBrowser([
      P.accessAccounting,
      P.accessAdministration,
      P.companiesView,
      P.usersView,
      P.salesEmit,
      P.salesHistory,
      P.adminSalesEmit,
      P.adminSalesHistory,
      P.adminCalendarView,
      P.adminBirthdaysView,
      P.booksView,
      P.incorporationView,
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

  it('en una pantalla transversal se mantiene el último área recordada, si aún puede entrar', () => {
    const local = stubBrowser([P.accessAccounting, P.accessAdministration]);
    expect(resolveCurrentArea('/profile')).toBe('contabilidad');
    rememberArea('administracion');
    expect(local[AREA_STORAGE_KEY]).toBe('administracion');
    expect(resolveCurrentArea('/profile')).toBe('administracion');
    expect(resolveCurrentArea('/companies')).toBe('contabilidad');
    expect(resolveCurrentArea('/users')).toBe('estudio');
    stubBrowser([P.accessAccounting], { [AREA_STORAGE_KEY]: 'administracion' });
    expect(resolveCurrentArea('/profile')).toBe('contabilidad');
  });
});
