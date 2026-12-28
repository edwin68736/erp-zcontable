import { P } from '../rbac/codes';
import { auth } from '../services/auth';

/**
 * Accesos directos de la página de Inicio (los que giran alrededor del robot).
 *
 * `icon`: ilustración en `frontend/public/home/iconos/` (se sirve en `/home/iconos/…`). Para usar
 * otra imagen basta reemplazar el archivo conservando el nombre, o cambiar la extensión acá
 * (png/webp/svg).
 *
 * `resolve` devuelve la ruta destino según permisos del usuario, o `null` si no tiene acceso: el
 * acceso directo solo se muestra cuando hay a dónde llevar. Reusa los mismos permisos que el
 * sidebar y las rutas de App.tsx, así que no abre nada que el menú no abriera ya.
 */
export type HomeModule = {
  key: string;
  title: string;
  subtitle: string;
  icon: string;
  /** Trazado SVG (stroke) del icono pequeño de la tarjeta. */
  glyph: string;
  resolve: () => string | null;
};

const has = (code: string) => auth.hasPermission(code);

/** Los módulos de actividades viven bajo /supervisors (quien supervisa) o /assistant (quien carga). */
const activitiesBase = () => (has(P.supervisorsReportsView) ? '/supervisors/activities' : '/assistant/activities');

export const HOME_MODULES: HomeModule[] = [
  {
    key: 'clientes',
    title: 'Clientes',
    subtitle: 'Gestiona tu cartera',
    icon: '/home/iconos/clientes.svg',
    glyph: 'M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2M9 11a4 4 0 1 0 0-8 4 4 0 0 0 0 8M22 21v-2a4 4 0 0 0-3-3.9M16 3.1a4 4 0 0 1 0 7.8',
    resolve: () => {
      if (has(P.companiesView)) return '/companies';
      if (has(P.companyCredentialsView)) return has(P.supervisorsReportsView) ? '/supervisors/companies' : '/assistant/companies';
      return null;
    },
  },
  {
    key: 'contabilidad',
    title: 'Contabilidad',
    subtitle: 'PDT, Libros y EE.FF.',
    icon: '/home/iconos/contabilidad.svg',
    glyph: 'M7 2h10a2 2 0 0 1 2 2v16a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2zM8 6h8M8 11h.01M12 11h.01M16 11h.01M8 15h.01M12 15h.01M16 15h.01',
    resolve: () => (has(P.supervisorsControlsView) ? `${activitiesBase()}/pdt-621` : null),
  },
  {
    key: 'supervisores',
    title: 'Supervisores',
    subtitle: 'Seguimiento y control',
    icon: '/home/iconos/supervisores.svg',
    glyph: 'M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2M9 11a4 4 0 1 0 0-8 4 4 0 0 0 0 8M16 11l2 2 4-4',
    resolve: () => (has(P.supervisorsReportsView) && has(P.supervisorsDashboardView) ? '/supervisors/dashboard' : null),
  },
  {
    key: 'vencimientos',
    title: 'Vencimientos',
    subtitle: 'SUNAT y obligaciones',
    icon: '/home/iconos/vencimientos.svg',
    glyph: 'M3 6a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2zM16 2v4M8 2v4M3 10h18',
    resolve: () => {
      if (has(P.financeCalendarView)) return '/finance/calendar';
      if (has(P.financeSunatDueDatesView)) return '/finance/sunat-due-dates';
      return null;
    },
  },
  {
    key: 'recursos',
    title: 'Recursos',
    subtitle: 'Claves SOL y del estudio',
    icon: '/home/iconos/recursos.svg',
    glyph: 'M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z',
    resolve: () => (has(P.companyCredentialsView) ? '/finance/claves-sol' : null),
  },
  {
    key: 'reportes',
    title: 'Reportes',
    subtitle: 'Información para decisiones',
    icon: '/home/iconos/reportes.svg',
    glyph: 'M3 3v18h18M8 17v-5M13 17V8M18 17v-9',
    resolve: () => {
      if (has(P.reportsFinancialView)) return '/reports/financial';
      if (has(P.supervisorsReportsView)) return '/supervisors/reports';
      return null;
    },
  },
  {
    key: 'ventas',
    title: 'Ventas',
    subtitle: 'Preliminar de ventas',
    icon: '/home/iconos/ventas.svg',
    glyph: 'M4 20V11M10 20V4M16 20v-7M22 20H2',
    resolve: () => (has(P.supervisorsControlsView) ? `${activitiesBase()}/preliminar-ventas` : null),
  },
  {
    key: 'comprobantes',
    title: 'Comprobantes',
    subtitle: 'Emisión y control',
    icon: '/home/iconos/comprobantes.svg',
    glyph: 'M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8zM14 2v6h6M9 13h6M9 17h6',
    resolve: () => (has(P.fiscalReceiptsList) ? '/comprobantes' : null),
  },
];

export type ResolvedHomeModule = HomeModule & { to: string };

/** Accesos de la página de Inicio del área Estudio: ajustes generales y configuración de cada área. */
export const STUDIO_HOME_MODULES: HomeModule[] = [
  {
    key: 'estudio-configuracion',
    title: 'Configuración',
    subtitle: 'Datos del estudio',
    icon: '/home/iconos/estudio.svg',
    glyph: 'M12 15a3 3 0 1 0 0-6 3 3 0 0 0 0 6M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 1 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06A1.65 1.65 0 0 0 4.68 15a1.65 1.65 0 0 0-1.51-1H3a2 2 0 1 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06A1.65 1.65 0 0 0 9 4.68a1.65 1.65 0 0 0 1-1.51V3a2 2 0 1 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06A1.65 1.65 0 0 0 19.4 9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 1 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z',
    resolve: () => (has(P.settingsFirmView) ? '/settings/firm' : null),
  },
  {
    key: 'estudio-usuarios',
    title: 'Usuarios y roles',
    subtitle: 'Accesos y permisos',
    icon: '/home/iconos/clientes.svg',
    glyph: 'M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2M9 11a4 4 0 1 0 0-8 4 4 0 0 0 0 8M22 21v-2a4 4 0 0 0-3-3.9M16 3.1a4 4 0 0 1 0 7.8',
    resolve: () => (has(P.usersView) ? '/users' : has(P.rbacRolesView) ? '/users/roles' : null),
  },
  {
    key: 'estudio-seguridad',
    title: 'Seguridad',
    subtitle: 'Accesos y dispositivos',
    icon: '/home/iconos/supervisores.svg',
    glyph: 'M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z',
    resolve: () => (has(P.securityEventsView) || has(P.securityDevicesManage) ? '/settings/security' : null),
  },
  {
    key: 'estudio-facturacion',
    title: 'Facturación',
    subtitle: 'Series y comprobantes',
    icon: '/home/iconos/comprobantes.svg',
    glyph: 'M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8zM14 2v6h6M8 13h8M8 17h5',
    resolve: () => (has(P.settingsFirmView) ? '/settings/einvoice' : has(P.fiscalSeriesView) || has(P.seriesAdministracionView) ? '/settings/fiscal-series' : null),
  },
  {
    key: 'estudio-contabilidad',
    title: 'Contabilidad',
    subtitle: 'Actividades y planes',
    icon: '/home/iconos/contabilidad.svg',
    glyph: 'M7 2h10a2 2 0 0 1 2 2v16a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2zM8 6h8M8 11h.01M12 11h.01M16 11h.01M8 15h.01M12 15h.01M16 15h.01',
    resolve: () => (has(P.settingsFirmView) ? '/settings/activity-configuration' : has(P.subscriptionPlansView) ? '/subscription-plans' : null),
  },
  {
    key: 'estudio-administracion',
    title: 'Administración',
    subtitle: 'Tarjeta de cumpleaños',
    icon: '/home/iconos/administracion.svg',
    glyph: 'M4 21V10l8-6 8 6v11M9 21v-7h6v7',
    resolve: () => (has(P.settingsFirmView) ? '/settings/birthday-card' : null),
  },
];

/** Accesos que giran alrededor del robot en el Inicio de cada área (solo Contabilidad y Estudio los tienen por ahora). */
export function getAreaHomeModules(area: string): ResolvedHomeModule[] {
  const list = area === 'estudio' ? STUDIO_HOME_MODULES : area === 'contabilidad' ? HOME_MODULES : [];
  const out: ResolvedHomeModule[] = [];
  for (const m of list) {
    const to = m.resolve();
    if (to) out.push({ ...m, to });
  }
  return out;
}

export function getHomeModules(): ResolvedHomeModule[] {
  const out: ResolvedHomeModule[] = [];
  for (const m of HOME_MODULES) {
    const to = m.resolve();
    if (to) out.push({ ...m, to });
  }
  return out;
}
