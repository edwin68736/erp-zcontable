import { useState, type FormEvent } from 'react';
import Alert from '../../components/ui/Alert';
import CompanyPicker, { type PickedCompany } from '../../components/clientAccess/CompanyPicker';
import { clientAppAdminService } from '../../services/clientAccess';
import { formatDateTime } from '../../utils/format';
import { notify } from '../../utils/notify';
import {
  ANNOUNCEMENT_BODY_MAX,
  ANNOUNCEMENT_COMPANIES_MAX,
  ANNOUNCEMENT_TITLE_MAX,
  announcementResultText,
  clientApiErrorMessage,
  companiesLabel,
  validateAnnouncement,
} from '../../utils/clientAccess';
import AppNote from './AppNote';

interface PublishedItem {
  at: string;
  title: string;
  companies: number;
  created: number;
  skipped: number;
}

/**
 * Comunicados: un aviso que llega a la bandeja de notificaciones de las empresas elegidas. El servidor no ofrece (todavía)
 * una lista de lo publicado, así que abajo solo se muestra lo publicado desde esta pantalla en esta sesión.
 */
const AnnouncementsTab = () => {
  const [title, setTitle] = useState('');
  const [body, setBody] = useState('');
  const [companies, setCompanies] = useState<PickedCompany[]>([]);
  const [sending, setSending] = useState(false);
  const [published, setPublished] = useState<PublishedItem[]>([]);

  const publish = async (e: FormEvent) => {
    e.preventDefault();
    const problem = validateAnnouncement({ title, body, companyCount: companies.length });
    if (problem) {
      void notify.warning('Revise los datos', problem);
      return;
    }
    const names = companies.slice(0, 3).map((c) => c.business_name).join(', ');
    const more = companies.length > 3 ? ` y ${companies.length - 3} más` : '';
    const ok = await notify.confirm({
      title: `¿Publicar en ${companiesLabel(companies.length)}?`,
      message: `«${title.trim()}»\n\nLo recibirán: ${names}${more}.\n\nAparecerá en la bandeja de notificaciones de la app y no se puede retirar desde aquí.`,
      confirmLabel: 'Publicar',
    });
    if (!ok) return;
    setSending(true);
    try {
      const r = await clientAppAdminService.announce({
        company_ids: companies.map((c) => c.id),
        title: title.trim(),
        body: body.trim(),
      });
      const msg = announcementResultText(r);
      if (msg.partial) void notify.warning(msg.title, msg.text);
      else void notify.success(msg.title, msg.text);
      setPublished((prev) => [{ at: new Date().toISOString(), title: title.trim(), companies: companies.length, created: r.created, skipped: r.skipped }, ...prev]);
      if (r.created > 0) {
        setTitle('');
        setBody('');
        setCompanies([]);
      }
    } catch (err) {
      void notify.error('No se pudo publicar el comunicado', clientApiErrorMessage(err, 'Revise su conexión y vuelva a intentarlo.'));
    } finally {
      setSending(false);
    }
  };

  const titleLeft = ANNOUNCEMENT_TITLE_MAX - [...title].length;
  const bodyLeft = ANNOUNCEMENT_BODY_MAX - [...body].length;

  return (
    <div className="space-y-4">
      <AppNote>
        en «Notificaciones», una entrada de tipo «Comunicado» con el título y el texto que escriba, para cada empresa elegida. Si publica el mismo texto a la misma
        empresa el mismo día, no se repite.
      </AppNote>

      <form onSubmit={(e) => void publish(e)} className="space-y-4 rounded-xl border border-slate-200 bg-white p-4 shadow-sm" noValidate>
        <label className="block text-sm">
          <span className="mb-1 flex justify-between text-xs font-medium text-slate-500">
            <span>Título</span>
            <span className={titleLeft < 0 ? 'text-red-600' : ''}>{titleLeft}</span>
          </span>
          <input
            value={title}
            onChange={(e) => setTitle(e.target.value)}
            disabled={sending}
            placeholder="Feriado del 28 de julio"
            className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm outline-none focus:ring-2 focus:ring-primary-500 disabled:opacity-60"
          />
        </label>
        <label className="block text-sm">
          <span className="mb-1 flex justify-between text-xs font-medium text-slate-500">
            <span>Texto (opcional)</span>
            <span className={bodyLeft < 0 ? 'text-red-600' : ''}>{bodyLeft}</span>
          </span>
          <textarea
            value={body}
            onChange={(e) => setBody(e.target.value)}
            disabled={sending}
            rows={4}
            className="w-full resize-y rounded-lg border border-slate-300 px-3 py-2 text-sm outline-none focus:ring-2 focus:ring-primary-500 disabled:opacity-60"
          />
        </label>

        <div>
          <div className="mb-1 text-xs font-medium text-slate-500">
            Empresas que lo recibirán (hasta {ANNOUNCEMENT_COMPANIES_MAX}; solo empresas activas del estudio)
          </div>
          <CompanyPicker selected={companies} onChange={setCompanies} disabled={sending} />
        </div>

        <div className="flex justify-end">
          <button
            type="submit"
            disabled={sending}
            className="inline-flex items-center gap-2 rounded-lg bg-primary-600 px-5 py-2.5 text-sm font-medium text-white shadow-sm hover:bg-primary-700 disabled:opacity-60"
          >
            <i className="fas fa-bullhorn text-xs" /> {sending ? 'Publicando…' : 'Publicar comunicado'}
          </button>
        </div>
      </form>

      <section className="rounded-xl border border-slate-200 bg-white shadow-sm">
        <h2 className="m-0 border-b border-slate-100 px-4 py-3 text-sm font-semibold text-slate-800">Publicados desde esta pantalla</h2>
        {published.length === 0 ? (
          <div className="space-y-2 p-4">
            <p className="m-0 text-sm text-slate-500">Aún no publicó ninguno en esta sesión.</p>
            <Alert variant="info" className="m-0">El historial completo de comunicados todavía no se puede consultar desde el ERP: solo se muestran los de esta sesión.</Alert>
          </div>
        ) : (
          <ul className="m-0 list-none divide-y divide-slate-100 p-0">
            {published.map((p, i) => (
              <li key={`${p.at}-${i}`} className="px-4 py-3 text-sm">
                <div className="font-medium text-slate-800">{p.title}</div>
                <div className="text-xs text-slate-500">
                  {formatDateTime(p.at)} · enviado a {companiesLabel(p.created)}
                  {p.skipped > 0 ? ` · omitido en ${companiesLabel(p.skipped)} (repetido)` : ''}
                </div>
              </li>
            ))}
          </ul>
        )}
      </section>
    </div>
  );
};

export default AnnouncementsTab;
