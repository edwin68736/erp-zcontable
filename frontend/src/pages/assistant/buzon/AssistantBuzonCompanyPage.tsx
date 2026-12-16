import { useParams, useSearchParams } from 'react-router-dom';
import { BuzonCompanyView } from '../../tools/buzon/BuzonCompany';
import { activityModulePath, buzonCompanyBasePath } from '../../../navigation/activityRoutes';

/**
 * Asistente → Buzón SOL → notificaciones de SUNAT de una empresa (/assistant/notificaciones-sunat/:companyId).
 * Página propia del módulo Asistente: usa el cuerpo común del buzón, pero cualquier función que solo corresponda al
 * asistente se agrega aquí sin tocar Supervisores ni Herramientas.
 */
const AssistantBuzonCompanyPage = () => {
  const { companyId: rawId } = useParams();
  const [params] = useSearchParams();
  const companyId = Number(rawId);
  if (!Number.isFinite(companyId) || companyId <= 0) return <p className="pt-4 text-sm text-red-700">Empresa no válida.</p>;
  const list = new URLSearchParams();
  for (const k of ['period_ym', 'week_start']) if (params.get(k)) list.set(k, params.get(k) as string);
  const q = list.toString();
  return (
    <BuzonCompanyView
      key={companyId}
      companyId={companyId}
      initialTipo={params.get('tipo') === '1' ? 1 : params.get('tipo') === '0' ? 0 : 2}
      initialNoLeidas={params.get('no_leidas') === '1'}
      backTo={`${activityModulePath('assistant', 'sunat-inbox')}${q ? `?${q}` : ''}`}
      basePath={buzonCompanyBasePath('assistant')}
    />
  );
};

export default AssistantBuzonCompanyPage;
