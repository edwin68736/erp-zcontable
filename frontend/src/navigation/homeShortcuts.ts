import {
  OPERATIONAL_MODULES,
  type OperationalModuleId,
  STUDIO_SECTION,
  filterSidebarEntries,
  isOperationalModuleVisible,
  isSidebarLinkVisible,
  isStudioSectionVisible,
  type SidebarLinkItem,
} from './sidebarConfig';

export type HomeSection = {
  id: string;
  label: string;
  icon: string;
  items: SidebarLinkItem[];
};

/**
 * Secciones y accesos directos según permisos del usuario — misma regla que el menú lateral:
 * reusa `isOperationalModuleVisible`/`filterSidebarEntries` (en vez de reimplementar el filtro acá)
 * para que el gate adicional por módulo (`moduleGatePermission`, ej. "Supervisores" solo visible
 * para quien aprueba declaraciones) también aplique en el home, no solo en el sidebar.
 * Con `allowed`, solo los módulos del área indicada (Estudio, que es transversal, se ofrece siempre).
 */
export function getHomeSections(allowed?: readonly OperationalModuleId[]): HomeSection[] {
  const sections: HomeSection[] = [];

  // Con `allowed` el orden lo define el área.
  const mods = allowed
    ? allowed.map((id) => OPERATIONAL_MODULES.find((m) => m.id === id)).filter((m): m is (typeof OPERATIONAL_MODULES)[number] => !!m)
    : OPERATIONAL_MODULES;
  for (const mod of mods) {
    if (!isOperationalModuleVisible(mod)) continue;
    const items: SidebarLinkItem[] = [];
    for (const entry of filterSidebarEntries(mod.entries)) {
      if (entry.type === 'link') items.push(entry);
      else items.push(...entry.items);
    }
    if (items.length > 0) {
      sections.push({ id: mod.id, label: mod.label, icon: mod.icon, items });
    }
  }

  const studioItems = isStudioSectionVisible() ? STUDIO_SECTION.items.filter((l) => isSidebarLinkVisible(l)) : [];
  if (studioItems.length > 0) {
    sections.push({
      id: STUDIO_SECTION.id,
      label: STUDIO_SECTION.label,
      icon: STUDIO_SECTION.icon,
      items: studioItems,
    });
  }

  return sections;
}
