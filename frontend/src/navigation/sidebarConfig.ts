/**
 * Configuración única del menú lateral.
 * - 5 módulos operativos (slots fijos): el primero es Finanzas (implementado); 2–5 son placeholders enlazables.
 * - Área "Estudio": ajustes generales del estudio (datos, usuarios, roles, seguridad) y la configuración de cada área.
 *
 * Al añadir pantallas a un módulo nuevo, editar solo este archivo (y rutas en App.tsx).
 */

import { auth } from '../services/auth';
import { P } from '../rbac/codes';
import { TOOLS, toolPath } from './toolsConfig';

export type SidebarLinkItem = {
  to: string;
  icon: string;
  label: string;
  /** NavLink `end`: solo activo en coincidencia exacta */
  exact?: boolean;
  /** Permiso module.action requerido para mostrar el enlace (auth.hasPermission). */
  permission?: string;
  /** Alternativa a `permission`: basta con uno de estos permisos. */
  anyPermission?: string[];
  /** Visible para cualquier usuario autenticado (sin permiso). */
  public?: boolean;
};

/** Inicio: accesible para todos los usuarios logueados. */
export const HOME_LINK: SidebarLinkItem = {
  to: '/',
  icon: 'fas fa-home',
  label: 'Inicio',
  exact: true,
  public: true,
};

export type SidebarGroup = {
  type: 'group';
  /** Texto de subsección dentro del módulo (ej. Operación, Catálogo) */
  label: string;
  items: SidebarLinkItem[];
};

export type SidebarFlatLink = {
  type: 'link';
} & SidebarLinkItem;

export type SidebarModuleEntry = SidebarGroup | SidebarFlatLink;

/** IDs estables para permisos / telemetría futura */
export type OperationalModuleId =
  | 'global'
  | 'finance'
  | 'supervisors'
  | 'assistant'
  | 'pos'
  | 'accountingSales'
  | 'tools'
  | 'module4'
  | 'module5'
  | 'adminResources'
  | 'incorporation'
  | 'accountingFiles'
  | 'adminFinance'
  | 'studio';

export type OperationalModuleConfig = {
  id: OperationalModuleId;
  /** Título visible del bloque en el sidebar */
  label: string;
  icon: string;
  entries: SidebarModuleEntry[];
  /**
   * Permiso adicional que debe tener el usuario para que el módulo entero sea visible, más allá
   * del permiso de cada link individual. Necesario porque varios links de "Supervisores" y
   * "Asistente" reutilizan el MISMO código de permiso (p. ej. supervisorsControlsView,
   * supervisorsDashboardView) — ese permiso compartido es el que de verdad gatea la página en el
   * backend (el alcance real se resuelve ahí por empresa asignada), pero sin este gate adicional
   * cualquier usuario con permisos de Asistente ve también el bloque completo de "Supervisores"
   * en el sidebar/home, aunque nunca apruebe ni revise nada. Se usa un permiso que tiene quien de
   * verdad opera en Supervisores (ver reportes), no quien solo registra como
   * asistente.
   */
  moduleGatePermission?: string;
};

/** Rutas bajo `/m/:slug` para módulos aún sin implementar */
export const COMING_SOON_MODULE_SLUGS = ['module-4', 'module-5'] as const;
export type ComingSoonModuleSlug = (typeof COMING_SOON_MODULE_SLUGS)[number];

/** Textos de la vista "próximamente" por ruta `/m/:slug` */
export const PLACEHOLDER_PAGE_COPY: Record<ComingSoonModuleSlug, { title: string; subtitle: string }> = {
  'module-4': {
    title: 'Módulo 4',
    subtitle: 'Reservado para expansión del ERP.',
  },
  'module-5': {
    title: 'Módulo 5',
    subtitle: 'Reservado para expansión del ERP.',
  },
};

/** Mapeo estable id operativo → slug URL (p. ej. permisos o analytics) */
export const COMING_SOON_BY_OPERATIONAL_ID: Record<
  Exclude<
    OperationalModuleId,
    | 'finance'
    | 'supervisors'
    | 'assistant'
    | 'pos'
    | 'accountingSales'
    | 'tools'
    | 'global'
    | 'adminResources'
    | 'incorporation'
    | 'accountingFiles'
    | 'adminFinance'
    | 'studio'
  >,
  { slug: ComingSoonModuleSlug }
> = {
  module4: { slug: 'module-4' },
  module5: { slug: 'module-5' },
};

/** Pantallas «En construcción» de Administración: /administracion/:slug (ver pages/AdminSectionPlaceholder.tsx). */
export const ADMIN_SECTIONS: Record<string, { title: string; moduleId: OperationalModuleId }> = {
  finanzas: { title: 'Finanzas', moduleId: 'adminFinance' },
};

function adminPlaceholderModule(id: OperationalModuleId, label: string, icon: string): OperationalModuleConfig {
  const slug = Object.keys(ADMIN_SECTIONS).find((k) => ADMIN_SECTIONS[k].moduleId === id) ?? id;
  return {
    id,
    label,
    icon,
    entries: [{ type: 'group', label, items: [{ to: `/administracion/${slug}`, icon, label, public: true }] }],
  };
}

export const OPERATIONAL_MODULES: OperationalModuleConfig[] = [
  {
    id: 'global',
    label: 'Recursos',
    icon: 'fas fa-globe',
    entries: [
      {
        type: 'group',
        label: 'Recursos',
        items: [
          { to: '/finance/calendar', icon: 'fas fa-calendar-days', label: 'Calendario', public: true },
          { to: '/finance/claves-sol', icon: 'fas fa-key', label: 'Claves sol', public: true },
          { to: '/finance/tipo-de-cambio', icon: 'fas fa-dollar-sign', label: 'Tipo de cambio', public: true },
          {
            to: '/finance/sunat-due-dates',
            icon: 'fas fa-calendar-check',
            label: 'Vencimientos',
            permission: P.financeSunatDueDatesView,
          },
        ],
      },
    ],
  },
  {
    id: 'finance',
    label: 'Finanzas del estudio',
    icon: 'fas fa-coins',
    entries: [
      {
        type: 'group',
        label: 'Operación',
        items: [
          { to: '/dashboard', icon: 'fas fa-th-large', label: 'Dashboard', exact: true, permission: P.dashboardView },
          { to: '/companies', icon: 'fas fa-building', label: 'Empresas', permission: P.companiesView },
          {
            to: '/companies/external',
            icon: 'fas fa-user-tag',
            label: 'Clientes externos',
            permission: P.companiesExternalView,
          },
          { to: '/documents', icon: 'fas fa-file-invoice-dollar', label: 'Deudas', permission: P.documentsView },
          { to: '/tax-settlements', icon: 'fas fa-file-signature', label: 'Liquidaciones', permission: P.taxSettlementsList },
          { to: '/comprobantes', icon: 'fas fa-file-invoice', label: 'Comprobantes', permission: P.fiscalReceiptsList },
          { to: '/payments', icon: 'fas fa-wallet', label: 'Pagos', permission: P.paymentsView },
        ],
      },
      {
        type: 'group',
        label: 'Informes',
        items: [{ to: '/reports/financial', icon: 'fas fa-chart-line', label: 'Reportes', permission: P.reportsFinancialView }],
      },
      {
        type: 'group',
        label: 'Catálogo',
        items: [{ to: '/products', icon: 'fas fa-box-open', label: 'Productos y servicios', permission: P.productsView }],
      },
    ],
  },
  {
    // Ventas de Contabilidad: punto de venta propio, con sus series y su catálogo (el de Administración es el módulo «pos»).
    id: 'accountingSales',
    label: 'Ventas',
    icon: 'fas fa-cash-register',
    entries: [
      {
        type: 'group',
        label: 'Punto de venta',
        items: [
          { to: '/ventas', icon: 'fas fa-bolt', label: 'Nueva venta', exact: true, permission: P.salesEmit },
          { to: '/ventas/historial', icon: 'fas fa-receipt', label: 'Mis comprobantes', permission: P.salesHistory },
        ],
      },
    ],
  },
  {
    id: 'supervisors',
    label: 'Supervisores',
    icon: 'fas fa-user-check',
    // Solo quien tiene alcance real de supervisión (Supervisor y superiores, también Analista) ve
    // este bloque — un rol Asistente con los permisos compartidos (supervisorsControlsView, etc.)
    // que necesita para SU PROPIO módulo no debe ver también el de Supervisores. Se usa
    // "Reportes supervisores" (no "Aprobar declaración") porque Analista tiene acceso de solo
    // lectura a Supervisores sin poder aprobar nada — gatear por aprobación también lo hubiera
    // excluido a él.
    moduleGatePermission: P.supervisorsReportsView,
    entries: [
      {
        type: 'group',
        label: 'Operación',
        items: [
          {
            to: '/supervisors/dashboard',
            icon: 'fas fa-chart-pie',
            label: 'Dashboard',
            exact: true,
            permission: P.supervisorsDashboardView,
          },
          {
            to: '/supervisors/companies',
            icon: 'fas fa-building',
            label: 'Empresas',
            permission: P.companyCredentialsView,
          },
          {
            to: '/supervisors/liquidaciones',
            icon: 'fas fa-file-invoice-dollar',
            label: 'Liquidaciones',
            permission: P.supervisorsLiquidationsView,
          },
        ],
      },
      {
        type: 'group',
        label: 'Control de actividades',
        items: [
          {
            to: '/supervisors/activities/sunat-inbox',
            icon: 'fas fa-inbox',
            label: 'Buzón SOL SUNAT – SUNAFIL',
            permission: P.supervisorsControlsView,
          },
          {
            to: '/supervisors/activities/detracciones',
            icon: 'fas fa-landmark',
            label: 'Estado cta. detracciones SUNAT',
            permission: P.supervisorsControlsView,
          },
          {
            to: '/supervisors/activities/pdt-601',
            icon: 'fas fa-file-invoice',
            label: 'Control Planillas PDT 601',
            permission: P.supervisorsControlsView,
          },
          {
            to: '/supervisors/activities/pdt-621',
            icon: 'fas fa-file-signature',
            label: 'Control Vencimientos PDT 621',
            permission: P.supervisorsControlsView,
          },
          {
            to: '/supervisors/activities/preliminar-ventas',
            icon: 'fas fa-chart-line',
            label: 'Preliminar de ventas',
            permission: P.supervisorsControlsView,
          },
          {
            to: '/supervisors/activities/informe-detracciones',
            icon: 'fas fa-file-invoice-dollar',
            label: 'Informe detracciones',
            permission: P.supervisorsControlsView,
          },
          {
            to: '/supervisors/activities/siscont-balances',
            icon: 'fas fa-balance-scale',
            label: 'Siscont balances',
            permission: P.supervisorsControlsView,
          },
        ],
      },
      {
        type: 'group',
        label: 'Informes',
        items: [
          {
            to: '/supervisors/reports',
            icon: 'fas fa-file-alt',
            label: 'Reportes',
            permission: P.supervisorsReportsView,
          },
          {
            to: '/supervisors/notifications',
            icon: 'fas fa-bell',
            label: 'Notificaciones',
            permission: P.supervisorsNotificationsView,
          },
        ],
      },
    ],
  },
  {
    id: 'assistant',
    label: 'Asistente',
    icon: 'fas fa-user-pen',
    entries: [
      {
        type: 'group',
        label: 'Operación',
        items: [
          {
            to: '/assistant',
            icon: 'fas fa-th-large',
            label: 'Mi panel',
            exact: true,
            permission: P.supervisorsControlsView,
          },
          {
            to: '/assistant/companies',
            icon: 'fas fa-building',
            label: 'Empresas',
            permission: P.companyCredentialsView,
          },
        ],
      },
      {
        type: 'group',
        label: 'Control de actividades',
        items: [
          {
            to: '/assistant/activities/sunat-inbox',
            icon: 'fas fa-inbox',
            label: 'Buzón SOL SUNAT – SUNAFIL',
            permission: P.supervisorsControlsView,
          },
          {
            to: '/assistant/activities/detracciones',
            icon: 'fas fa-landmark',
            label: 'Estado cta. detracciones SUNAT',
            permission: P.supervisorsControlsView,
          },
          {
            to: '/assistant/activities/pdt-601',
            icon: 'fas fa-file-invoice',
            label: 'Control Planillas PDT 601',
            permission: P.supervisorsControlsView,
          },
          {
            to: '/assistant/activities/pdt-621',
            icon: 'fas fa-file-signature',
            label: 'Control Vencimientos PDT 621',
            permission: P.supervisorsControlsView,
          },
          {
            to: '/assistant/activities/preliminar-ventas',
            icon: 'fas fa-chart-line',
            label: 'Preliminar de ventas',
            permission: P.supervisorsControlsView,
          },
          {
            to: '/assistant/activities/informe-detracciones',
            icon: 'fas fa-file-invoice-dollar',
            label: 'Informe detracciones',
            permission: P.supervisorsControlsView,
          },
          {
            to: '/assistant/activities/siscont-balances',
            icon: 'fas fa-balance-scale',
            label: 'Siscont balances',
            permission: P.supervisorsControlsView,
          },
          {
            to: '/assistant/activities/informe-deudas',
            icon: 'fas fa-hand-holding-usd',
            label: 'Informe deudas',
            permission: P.supervisorsControlsView,
          },
        ],
      },
      {
        type: 'group',
        label: 'Alertas',
        items: [
          {
            to: '/assistant/notifications',
            icon: 'fas fa-bell',
            label: 'Notificaciones',
            permission: P.supervisorsNotificationsView,
          },
        ],
      },
    ],
  },
  {
    // Ventas (punto de venta): pertenece al área Administración.
    id: 'pos',
    label: 'Ventas',
    icon: 'fas fa-cash-register',
    entries: [
      {
        type: 'group',
        label: 'Punto de venta',
        items: [
          { to: '/administracion/ventas', icon: 'fas fa-bolt', label: 'Nueva venta', exact: true, permission: P.adminSalesEmit },
          { to: '/administracion/ventas/historial', icon: 'fas fa-receipt', label: 'Mis comprobantes', permission: P.adminSalesHistory },
        ],
      },
      {
        type: 'group',
        label: 'Catálogo',
        items: [{ to: '/administracion/productos', icon: 'fas fa-box-open', label: 'Productos y servicios', permission: P.adminProductsView }],
      },
    ],
  },
  // ---- Módulos del área Administración. Todas sus rutas empiezan con /administracion y sus pantallas son propias ----
  {
    // Recursos de Administración: NO es el de Contabilidad (otras pantallas, otros datos, otros permisos).
    id: 'adminResources',
    label: 'Recursos',
    icon: 'fas fa-globe',
    entries: [
      {
        type: 'group',
        label: 'Recursos',
        items: [
          { to: '/administracion/recursos/calendario', icon: 'fas fa-calendar-days', label: 'Calendario', permission: P.adminCalendarView },
          { to: '/administracion/recursos/cumpleanos', icon: 'fas fa-cake-candles', label: 'Cumpleaños', permission: P.adminBirthdaysView },
        ],
      },
    ],
  },
  {
    // Constitución de empresas: expedientes por plan en una grilla tipo Excel (reemplaza el Excel de control del estudio).
    id: 'incorporation',
    label: 'Constitución de empresas',
    icon: 'fas fa-landmark',
    entries: [
      {
        type: 'group',
        label: 'Constitución de empresas',
        items: [
          { to: '/administracion/constitucion-empresas', icon: 'fas fa-table-list', label: 'Expedientes', permission: P.incorporationView },
          { to: '/administracion/constitucion-control', icon: 'fas fa-gauge-high', label: 'Control', permission: P.incorporationView },
          { to: '/administracion/constitucion-cobranzas', icon: 'fas fa-hand-holding-dollar', label: 'Cobranzas', permission: P.incorporationView },
          { to: '/administracion/constitucion-certificados', icon: 'fas fa-id-card', label: 'Certificados', permission: P.incorporationView },
          { to: '/administracion/constitucion-sunarp', icon: 'fas fa-landmark', label: 'Títulos SUNARP', permission: P.incorporationView },
          { to: '/administracion/constitucion-comprobantes', icon: 'fas fa-receipt', label: 'Comprobantes', permission: P.incorporationView },
          { to: '/administracion/constitucion-tarifario', icon: 'fas fa-tags', label: 'Tarifario', permission: P.incorporationView },
          { to: '/administracion/constitucion-carga', icon: 'fas fa-file-import', label: 'Carga inicial', permission: P.incorporationCatalog },
          { to: '/administracion/constitucion-plantillas', icon: 'fas fa-file-word', label: 'Plantillas', permission: P.incorporationView },
        ],
      },
    ],
  },
  // Aún sin funciones: abre una pantalla «En construcción».
  {
    // Archivos contables: inventario de libros de las empresas, con código de barras, entregas y devoluciones.
    id: 'accountingFiles',
    label: 'Archivos contables',
    icon: 'fas fa-folder-open',
    entries: [
      {
        type: 'group',
        label: 'Archivos contables',
        items: [
          { to: '/administracion/archivos-contables', icon: 'fas fa-book', label: 'Libros', exact: true, permission: P.booksView },
          { to: '/administracion/archivos-contables/entregas', icon: 'fas fa-hand-holding', label: 'Entregas y devoluciones', permission: P.booksView },
          { to: '/administracion/archivos-contables/tipos', icon: 'fas fa-tags', label: 'Tipos de libro', permission: P.booksCatalog },
        ],
      },
    ],
  },
  adminPlaceholderModule('adminFinance', 'Finanzas', 'fas fa-piggy-bank'),
  {
    // Herramientas: consultas y utilidades (SIRE, RH, ITF, tipo de cambio…). Por ahora sin permisos: las ve
    // cualquier usuario autenticado y cada una muestra "En construcción" (ver toolsConfig.ts).
    id: 'tools',
    label: 'Herramientas',
    icon: 'fas fa-screwdriver-wrench',
    entries: [
      {
        type: 'group',
        label: 'Herramientas',
        items: TOOLS.map((t) => ({
          to: toolPath(t.slug),
          icon: t.icon,
          label: t.label,
          ...(t.permission ? { permission: t.permission } : { public: true }),
        })),
      },
    ],
  },
  {
    id: 'module4',
    label: 'Módulo 4',
    icon: 'fas fa-cubes',
    entries: [],
  },
  {
    id: 'module5',
    label: 'Módulo 5',
    icon: 'fas fa-puzzle-piece',
    entries: [],
  },
  {
    // Área Estudio: ajustes generales del estudio y la configuración de cada área. Es un área independiente
    // (ver navigation/areas.ts); las URLs de sus pantallas no cambian.
    id: 'studio',
    label: 'Estudio',
    icon: 'fas fa-building-columns',
    entries: [
      {
        type: 'group',
        label: 'General',
        items: [
          { to: '/settings/firm', icon: 'fas fa-gear', label: 'Configuración', permission: P.settingsFirmView },
          { to: '/users', icon: 'fas fa-users-cog', label: 'Usuarios', permission: P.usersView },
          { to: '/users/roles', icon: 'fas fa-user-shield', label: 'Roles y permisos', permission: P.rbacRolesView },
          { to: '/settings/security', icon: 'fas fa-shield-halved', label: 'Seguridad', permission: P.securityEventsView },
          { to: '/settings/client-app', icon: 'fas fa-mobile-screen-button', label: 'App de clientes', permission: P.clientAccessManage },
        ],
      },
      {
        type: 'group',
        label: 'Facturación',
        items: [
          { to: '/settings/fiscal-series', icon: 'fas fa-list-ol', label: 'Series y correlativos', anyPermission: [P.fiscalSeriesView, P.seriesAdministracionView] },
          { to: '/settings/einvoice', icon: 'fas fa-file-invoice', label: 'Facturación electrónica', permission: P.settingsFirmView },
        ],
      },
      {
        type: 'group',
        label: 'Configuración de Contabilidad',
        items: [
          { to: '/settings/activity-configuration', icon: 'fas fa-sliders', label: 'Parametrización de actividades', permission: P.settingsFirmView },
          { to: '/finance/activity-templates', icon: 'fas fa-list-check', label: 'Catálogo de actividades', permission: P.financeCalendarView },
          { to: '/subscription-plans', icon: 'fas fa-layer-group', label: 'Planes', permission: P.subscriptionPlansView },
        ],
      },
      {
        type: 'group',
        label: 'Configuración de Administración',
        items: [
          { to: '/settings/birthday-card', icon: 'fas fa-cake-candles', label: 'Tarjeta de cumpleaños', permission: P.settingsFirmView },
        ],
      },
    ],
  },
];

export function isComingSoonSlug(value: string): value is ComingSoonModuleSlug {
  return (COMING_SOON_MODULE_SLUGS as readonly string[]).includes(value);
}

/** Enlace visible: público (logueado) o con el permiso del ítem. */
export function isSidebarLinkVisible(link: SidebarLinkItem): boolean {
  if (link.public) return true;
  if (link.anyPermission?.length) return auth.hasAnyPermission(...link.anyPermission);
  const code = link.permission?.trim();
  if (!code) return false;
  return auth.hasPermission(code);
}

export function filterSidebarEntries(entries: SidebarModuleEntry[]): SidebarModuleEntry[] {
  const out: SidebarModuleEntry[] = [];
  for (const entry of entries) {
    if (entry.type === 'link') {
      if (isSidebarLinkVisible(entry)) out.push(entry);
      continue;
    }
    const items = entry.items.filter((l) => isSidebarLinkVisible(l));
    if (items.length > 0) out.push({ type: 'group', label: entry.label, items });
  }
  return out;
}

export function isOperationalModuleVisible(mod: OperationalModuleConfig): boolean {
  if (mod.moduleGatePermission && !auth.hasPermission(mod.moduleGatePermission)) return false;
  return filterSidebarEntries(mod.entries).length > 0;
}

/** Módulos visibles para el usuario; con `allowed` solo los del área indicada (ver navigation/areas.ts). */
export function getVisibleOperationalModules(allowed?: readonly OperationalModuleId[]): OperationalModuleConfig[] {
  // Con `allowed` el orden del menú lo define el área (el de la lista), no el de OPERATIONAL_MODULES.
  const mods = allowed
    ? allowed.map((id) => OPERATIONAL_MODULES.find((m) => m.id === id)).filter((m): m is OperationalModuleConfig => !!m)
    : OPERATIONAL_MODULES;
  return mods.filter((m) => isOperationalModuleVisible(m));
}

/** Id usado en el acordeón del sidebar (un bloque por módulo del área, incluido Estudio) */
export type SidebarAccordionId = OperationalModuleId;

type NavPathRow = {
  moduleId: SidebarAccordionId;
  path: string;
  exact?: boolean;
};

function normalizeNavPath(p: string): string {
  const t = (p ?? '').trim();
  if (!t || t === '/') return '/';
  return t.replace(/\/+$/, '') || '/';
}

function collectNavPaths(): NavPathRow[] {
  // '/' es HOME_LINK (Inicio), independiente de todo módulo — no debe mapearse a ninguno.
  const rows: NavPathRow[] = [];
  for (const mod of OPERATIONAL_MODULES) {
    for (const e of mod.entries) {
      if (e.type === 'link') {
        rows.push({ moduleId: mod.id, path: normalizeNavPath(e.to), exact: e.exact });
      } else {
        for (const l of e.items) {
          rows.push({ moduleId: mod.id, path: normalizeNavPath(l.to), exact: l.exact });
        }
      }
    }
  }
  return rows.sort((a, b) => b.path.length - a.path.length);
}

const NAV_PATH_ROWS = collectNavPaths();

const SLUG_PREFIX_TO_MODULE: Record<string, OperationalModuleId> = {
  'module-4': 'module4',
  'module-5': 'module5',
};

/**
 * Determina qué bloque del acordeón corresponde a la ruta actual.
 * Rutas desconocidas devuelven null (el sidebar no fuerza cambio de acordeón).
 */
export function resolveSidebarModuleIdFromPathname(pathname: string): SidebarAccordionId | null {
  const p = normalizeNavPath(pathname);

  if (p.startsWith('/m/')) {
    const segment = p.slice(3).split('/')[0] ?? '';
    const mod = SLUG_PREFIX_TO_MODULE[segment];
    if (mod) return mod;
  }

  for (const row of NAV_PATH_ROWS) {
    const { path, exact, moduleId } = row;
    if (exact) {
      if (p === path) return moduleId;
      continue;
    }
    if (p === path || (path !== '/' && p.startsWith(`${path}/`))) return moduleId;
  }

  return null;
}
