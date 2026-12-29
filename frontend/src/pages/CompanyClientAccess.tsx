import { useEffect, useState } from 'react';
import { Link, useParams } from 'react-router-dom';
import { companiesService } from '../services/companies';
import type { Company } from '../types/dashboard';
import PageHeading from '../components/ui/PageHeading';
import Alert from '../components/ui/Alert';
import ClientAccessPanel from '../components/clientAccess/ClientAccessPanel';

/** Accesos de clientes (app «ZContable Clientes») de una empresa. La ruta exige el permiso estudio.client_access.manage. */
const CompanyClientAccess = () => {
  const params = useParams();
  const companyId = params.companyID ? Number(params.companyID) : NaN;
  const [company, setCompany] = useState<Company | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  useEffect(() => {
    if (!companyId || Number.isNaN(companyId)) {
      setLoading(false);
      setError('Empresa no válida.');
      return;
    }
    let cancelled = false;
    setLoading(true);
    setError('');
    companiesService
      .get(companyId)
      .then((c) => {
        if (!cancelled) setCompany(c);
      })
      .catch(() => {
        if (!cancelled) setError('No se pudo cargar la empresa.');
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [companyId]);

  if (loading) {
    return (
      <div className="rounded-lg border border-slate-200 bg-white px-4 py-6 text-sm text-slate-600">
        <i className="fas fa-spinner fa-spin mr-2" /> Cargando…
      </div>
    );
  }

  if (!company) {
    return (
      <div className="space-y-4">
        <Alert variant="error">{error || 'Empresa no encontrada.'}</Alert>
        <Link to="/companies" className="inline-flex items-center gap-2 rounded-lg border border-slate-300 px-3 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-50">
          <i className="fas fa-arrow-left text-xs" /> Volver a empresas
        </Link>
      </div>
    );
  }

  return (
    <div className="space-y-3">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <PageHeading hint="Usuarios que ingresan a la app Android «ZContable Clientes» y ven los datos de esta empresa.">
          Accesos de clientes · {company.business_name}
        </PageHeading>
        <Link
          to="/companies"
          className="inline-flex w-full items-center justify-center gap-2 rounded-lg border border-slate-300 px-3 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-50 sm:w-auto"
        >
          <i className="fas fa-arrow-left text-xs" /> Volver a empresas
        </Link>
      </div>
      {company.client_type === 'externo' ? (
        <Alert variant="warning">Esta empresa es un cliente externo: solo las empresas del estudio pueden tener acceso a la app.</Alert>
      ) : null}
      <ClientAccessPanel companyId={company.id} companyName={company.business_name} />
    </div>
  );
};

export default CompanyClientAccess;
