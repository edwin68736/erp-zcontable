import { useEffect, type ReactNode } from 'react';
import { Navigate, useLocation } from 'react-router-dom';
import { AREAS, areaFromPathname, getArea, permissionsLoaded, rememberArea } from '../navigation/areas';
import { usePermissionsVersion } from '../rbac/hooks';
import { auth } from '../services/auth';

/**
 * Guarda por área para TODAS las rutas del ERP, sin tocar cada una: si la ruta pertenece a un área (por su módulo del
 * menú) y la persona no tiene el permiso de esa área, la manda al selector. Recuerda además la última área visitada.
 * Las rutas transversales (Estudio, perfil…) no son de ningún área y quedan fuera. Mientras los permisos no han llegado
 * no bloquea nada (igual que RequirePermission); el backend valida de todos modos.
 */
const AreaAccessGuard = ({ children }: { children: ReactNode }) => {
  usePermissionsVersion();
  const { pathname } = useLocation();
  const areaId = areaFromPathname(pathname);
  const allowed = !areaId || !permissionsLoaded() || auth.hasPermission(getArea(areaId).permission);

  useEffect(() => {
    if (areaId && allowed && AREAS.some((a) => a.id === areaId)) rememberArea(areaId);
  }, [areaId, allowed]);

  if (!allowed) return <Navigate to="/" replace />;
  return <>{children}</>;
};

export default AreaAccessGuard;
