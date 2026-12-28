import { Navigate, useParams } from 'react-router-dom';
import PageHeading from '../components/ui/PageHeading';
import { ADMIN_SECTIONS } from '../navigation/sidebarConfig';

/**
 * Pantalla «En construcción» de los módulos nuevos del área Administración (/administracion/:slug).
 * Se reemplaza por la pantalla real de cada módulo cuando se desarrolle.
 */
const AdminSectionPlaceholder = () => {
  const { slug } = useParams();
  const section = slug ? ADMIN_SECTIONS[slug] : undefined;
  if (!section) return <Navigate to="/administracion" replace />;

  return (
    <div className="space-y-3">
      <div>
        <p className="text-xs font-semibold uppercase tracking-wider text-primary-700/90">Administración</p>
        <PageHeading hint="Este módulo está en desarrollo.">{section.title}</PageHeading>
      </div>
      <div className="flex min-h-[14rem] items-center justify-center rounded-[2rem] border border-slate-100 bg-white p-8 shadow-sm">
        <div className="max-w-md text-center text-slate-400">
          <i className="fas fa-hammer mb-4 text-4xl text-slate-300" aria-hidden />
          <p className="text-sm font-medium text-slate-600">En construcción</p>
          <p className="mt-2 text-xs text-slate-500">Aquí se irán sumando las pantallas de {section.title.toLowerCase()}.</p>
        </div>
      </div>
    </div>
  );
};

export default AdminSectionPlaceholder;
