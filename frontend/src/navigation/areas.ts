/**
 * Áreas del ERP: la primera división de todo el sistema. Cada área agrupa módulos del menú lateral y tiene su
 * propio Home. Hoy hay dos: Contabilidad (todo lo desarrollado hasta ahora) y Administración (en construcción).
 *
 * Las URLs de las pantallas existentes NO cambian: el área de una ruta se deduce de a qué módulo del menú pertenece
 * (ver `areaFromPathname`). Las pantallas nuevas de Administración irán bajo `/administracion/…`.
 *
 * «Estudio» (usuarios, roles, configuración…) no es de ningún área: se ofrece en las dos.
 */

import { P } from '../rbac/codes';
import { auth } from '../services/auth';
import { resolveSidebarModuleIdFromPathname, type OperationalModuleId } from './sidebarConfig';

export type AreaId = 'contabilidad' | 'administracion';

export type AreaConfig = {
  id: AreaId;
  /** Nombre corto (conmutador del menú). */
  label: string;
  /** Texto de la tarjeta del selector. */
  description: string;
  /** Icono Font Awesome (menú) y ruta del Home del área. */
  icon: string;
  home: string;
  /** Permiso para entrar al área. */
  permission: string;
  /** false = el área existe pero aún no tiene funciones ("Próximamente"). */
  ready: boolean;
  /** Módulos del menú lateral que pertenecen al área. */
  moduleIds: OperationalModuleId[];
};

export const AREAS: AreaConfig[] = [
  {
    id: 'contabilidad',
    label: 'Contabilidad',
    description: 'Control de actividades, supervisores, asistentes, SUNAT y finanzas del estudio.',
    icon: 'fas fa-calculator',
    home: '/contabilidad',
    permission: P.accessAccounting,
    ready: true,
    moduleIds: ['global', 'finance', 'accountingSales', 'supervisors', 'assistant', 'tools', 'module4', 'module5'],
  },
  {
    id: 'administracion',
    label: 'Administración',
    description: 'Gestión interna del estudio. Aquí se irán sumando nuevas funciones.',
    icon: 'fas fa-briefcase',
    home: '/administracion',
    permission: P.accessAdministration,
    ready: false,
    // Orden del menú de Administración. Cada módulo es de una sola área (el «Recursos» de Administración es otro módulo).
    moduleIds: ['adminResources', 'incorporation', 'pos', 'accountingFiles', 'adminFinance'],
  },
];

/** Primer tramo de las rutas de Contabilidad (todo lo que existía antes de separar áreas, salvo Estudio). */
const ACCOUNTING_ROUTE_ROOTS = [
  'dashboard', 'companies', 'documents', 'tax-settlements', 'comprobantes', 'fiscal-receipts', 'payments', 'ventas', 'reports',
  'supervisors', 'assistant', 'finance', 'tools', 'm', 'tukifac',
];

/** Primer tramo de las rutas de Administración que no cuelgan de un enlace del menú (detalle de una venta, etc.). */
const ADMIN_ROUTE_ROOTS = ['pos'];

export const AREA_STORAGE_KEY = 'zc.area';

export function getArea(id: AreaId): AreaConfig {
  return AREAS.find((a) => a.id === id) ?? AREAS[0];
}

export function isAreaId(value: unknown): value is AreaId {
  return AREAS.some((a) => a.id === value);
}

/** Áreas a las que el usuario puede entrar, en el orden del selector. */
export function getAccessibleAreas(): AreaConfig[] {
  return AREAS.filter((a) => auth.hasPermission(a.permission));
}

/**
 * Área dueña de un módulo del menú. null para «Estudio» (transversal) y para los módulos que comparten varias áreas
 * (Recursos): en esas pantallas se mantiene el área en la que la persona ya estaba.
 */
export function areaOfModule(moduleId: string | null): AreaId | null {
  if (!moduleId) return null;
  const owners = AREAS.filter((a) => (a.moduleIds as string[]).includes(moduleId));
  return owners.length === 1 ? owners[0].id : null;
}

/**
 * Área a la que pertenece una ruta, o null si es transversal (Estudio, perfil…) o desconocida.
 * `/contabilidad` y `/administracion` (y lo que cuelga de ellas) son de su área; el resto se deduce del módulo
 * del menú que la contiene.
 */
export function areaFromPathname(pathname: string): AreaId | null {
  const p = (pathname ?? '').replace(/\/+$/, '') || '/';
  for (const a of AREAS) {
    if (p === a.home || p.startsWith(`${a.home}/`)) return a.id;
  }
  if (p === '/') return null;
  const moduleId = resolveSidebarModuleIdFromPathname(p);
  if (moduleId === 'studio') return null;
  if (moduleId) return areaOfModule(moduleId);
  // Rutas que no cuelgan de ningún enlace del menú (detalles, formularios…): se deduce por su primer tramo.
  const root = p.split('/')[1] ?? '';
  if (ADMIN_ROUTE_ROOTS.includes(root)) return 'administracion';
  return ACCOUNTING_ROUTE_ROOTS.includes(root) ? 'contabilidad' : null;
}

/** Última área en la que estuvo la persona (para las pantallas que no son de ninguna área, como Usuarios). */
export function readRememberedArea(): AreaId | null {
  try {
    const v = window.localStorage.getItem(AREA_STORAGE_KEY);
    return isAreaId(v) ? v : null;
  } catch {
    return null;
  }
}

export function rememberArea(id: AreaId): void {
  try {
    window.localStorage.setItem(AREA_STORAGE_KEY, id);
  } catch {
    /* sin almacenamiento: no se recuerda */
  }
}

/**
 * Área vigente para el menú: la de la ruta; si la ruta es transversal, la última recordada (si aún puede entrar);
 * si no, la primera a la que tiene acceso.
 */
export function resolveCurrentArea(pathname: string): AreaId | null {
  const accessible = getAccessibleAreas();
  const fromPath = areaFromPathname(pathname);
  if (fromPath) return fromPath;
  const remembered = readRememberedArea();
  if (remembered && accessible.some((a) => a.id === remembered)) return remembered;
  return accessible[0]?.id ?? null;
}

/** true cuando los permisos ya llegaron del servidor (mientras tanto no se bloquea nada, igual que RequirePermission). */
export function permissionsLoaded(): boolean {
  return auth.getPermissionCodes().length > 0;
}
