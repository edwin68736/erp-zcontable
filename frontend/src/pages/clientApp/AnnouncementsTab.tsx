import { useCallback, useEffect, useState, type FormEvent } from 'react';
import Alert from '../../components/ui/Alert';
import CompanyPicker, { type PickedCompany } from '../../components/clientAccess/CompanyPicker';
import Pagination from '../../components/Pagination';
import { clientAppAdminService, type ClientAnnouncement, type ClientApiPagination } from '../../services/clientAccess';
import { formatDateTime } from '../../utils/format';
import { notify } from '../../utils/notify';
import {
  ANNOUNCEMENT_BODY_MAX,
  ANNOUNCEMENT_COMPANIES_MAX,
  ANNOUNCEMENT_TITLE_MAX,
  announcementAuthor,
  announcementResultText,
  clientApiErrorMessage,
  companiesLabel,
  snippet,
  validateAnnouncement,
} from '../../utils/clientAccess';
import AppNote from './AppNote';

const HISTORY_PER_PAGE_OPTIONS = [10, 20, 50];

/**
 * Comunicados: un aviso que llega a la bandeja de notificaciones de las empresas elegidas. Abajo, el historial real que guarda
 * el servidor (uno por publicación, paginado), desde donde también se puede retirar un comunicado de las bandejas.
 */
const AnnouncementsTab = () => {
  const [title, setTitle] = useState('');
  const [body, setBody] = useState('');
  const [companies, setCompanies] = useState<PickedCompany[]>([]);
  const [sending, setSending] = useState(false);

  const [history, setHistory] = useState<ClientAnnouncement[]>([]);
  const [pagination, setPagination] = useState<ClientApiPagination | null>(null);
  const [historyPage, setHistoryPage] = useState(1);
  const [historyPerPage, setHistoryPerPage] = useState(10);
  const [historyLoading, setHistoryLoading] = useState(true);
  const [historyError, setHistoryError] = useState('');
  const [retiringId, setRetiringId] = useState<number | null>(null);

  const loadHistory = useCallback(async () => {
    setHistoryLoading(true);
    setHistoryError('');
    try {
      const r = await clientAppAdminService.listAnnouncements(historyPage, historyPerPage);
      // Si la página quedó vacía (se retiró el último de ella), se vuelve a la anterior.
      if (r.rows.length === 0 && r.pagination.total > 0 && historyPage > 1) {
        setHistoryPage(Math.max(1, r.pagination.total_pages));
        return;
      }
      setHistory(r.rows);
      setPagination(r.pagination);
    } catch (e) {
      setHistoryError(clientApiErrorMessage(e, 'No se pudo cargar el historial de comunicados.'));
    } finally {
      setHistoryLoading(false);
    }
  }, [historyPage, historyPerPage]);

  useEffect(() => {
    void loadHistory();
  }, [loadHistory]);

  const retire = async (a: ClientAnnouncement) => {
    const ok = await notify.confirm({
      title: '¿Retirar el comunicado?',
      message: `«${a.title}» desaparecerá de la bandeja de notificaciones de ${companiesLabel(a.company_count)}, aunque ya lo hayan visto. Esta acción no se puede deshacer; si fue un error, tendrá que publicarlo de nuevo.`,
      confirmLabel: 'Retirar',
      danger: true,
    });
    if (!ok) return;
    setRetiringId(a.id);
    try {
      await clientAppAdminService.retireAnnouncement(a.id);
      void notify.success('Comunicado retirado');
      await loadHistory();
    } catch (e) {
      void notify.error('No se pudo retirar el comunicado', clientApiErrorMessage(e, 'Revise su conexión y vuelva a intentarlo.'));
    } finally {
      setRetiringId(null);
    }
  };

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
      message: `«${title.trim()}»\n\nLo recibirán: ${names}${more}.\n\nAparecerá en la bandeja de notificaciones de la app. Podrá retirarlo después desde el historial.`,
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
      if (r.created > 0) {
        setTitle('');
        setBody('');
        setCompanies([]);
        if (historyPage === 1) void loadHistory();
        else setHistoryPage(1);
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
        <h2 className="m-0 border-b border-slate-100 px-4 py-3 text-sm font-semibold text-slate-800">Comunicados publicados</h2>
        {historyError ? (
          <div className="p-4">
            <Alert variant="error" className="m-0">
              {historyError}{' '}
              <button type="button" onClick={() => void loadHistory()} className="font-medium underline">
                Reintentar
              </button>
            </Alert>
          </div>
        ) : null}
        {historyLoading && history.length === 0 ? (
          <p className="m-0 p-4 text-sm text-slate-500">
            <i className="fas fa-spinner fa-spin mr-2" /> Cargando historial…
          </p>
        ) : history.length === 0 ? (
          !historyError ? <p className="m-0 p-4 text-sm text-slate-500">Aún no hay comunicados publicados (o ya se retiraron todos).</p> : null
        ) : (
          <ul className="m-0 list-none divide-y divide-slate-100 p-0">
            {history.map((a) => (
              <li key={a.id} className="flex flex-col gap-2 px-4 py-3 text-sm sm:flex-row sm:items-start sm:justify-between">
                <div className="min-w-0">
                  <div className="font-medium text-slate-800">{a.title}</div>
                  {a.body ? <div className="mt-0.5 text-slate-600">{snippet(a.body)}</div> : null}
                  <div className="mt-1 text-xs text-slate-500">
                    {formatDateTime(a.created_at)} · {companiesLabel(a.company_count)} · {announcementAuthor(a.published_by)}
                  </div>
                </div>
                <button
                  type="button"
                  disabled={retiringId !== null}
                  onClick={() => void retire(a)}
                  className="inline-flex shrink-0 items-center gap-1 self-start rounded-lg border border-red-200 px-3 py-1.5 text-xs font-medium text-red-700 hover:bg-red-50 disabled:pointer-events-none disabled:opacity-50"
                >
                  <i className={retiringId === a.id ? 'fas fa-spinner fa-spin' : 'fas fa-eye-slash'} /> Retirar
                </button>
              </li>
            ))}
          </ul>
        )}
        {pagination && pagination.total > 0 ? (
          <div className="border-t border-slate-100 px-4 py-3">
            <Pagination
              page={pagination.page}
              perPage={pagination.per_page}
              total={pagination.total}
              perPageOptions={HISTORY_PER_PAGE_OPTIONS}
              onPageChange={setHistoryPage}
              onPerPageChange={(n) => {
                setHistoryPerPage(n);
                setHistoryPage(1);
              }}
            />
          </div>
        ) : null}
      </section>
    </div>
  );
};

export default AnnouncementsTab;
