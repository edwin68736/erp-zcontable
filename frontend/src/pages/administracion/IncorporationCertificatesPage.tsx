import { useCallback, useEffect, useState } from 'react';
import { createPortal } from 'react-dom';
import { Link } from 'react-router-dom';
import CertificateDialog from '../../components/incorporation/CertificateDialog';
import ReasonDialog from '../../components/incorporation/ReasonDialog';
import { certExpiryText } from '../../components/incorporation/certUi';
import Pagination from '../../components/Pagination';
import Alert from '../../components/ui/Alert';
import Button from '../../components/ui/Button';
import PageHeading from '../../components/ui/PageHeading';
import { P } from '../../rbac/codes';
import { auth } from '../../services/auth';
import {
  CERT_STATE_BADGE,
  incorporationCertService as api,
  type CertAlerts,
  type CertPackage,
  type CertPackageState,
  type Certificate,
} from '../../services/incorporation';
import { extractApiErrorMessage } from '../../utils/apiError';
import { todayInLima } from '../../utils/birthdays';
import { fmtDay } from '../../utils/bookFormat';
import { notify } from '../../utils/notify';

const FIELD = 'rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-primary-400 focus:outline-none focus:ring-2 focus:ring-primary-500/30';
const FIELD_FULL = `w-full ${FIELD}`;
const LABEL = 'mb-1 block text-xs font-semibold uppercase tracking-wide text-slate-500';
const CARD = 'rounded-2xl border border-slate-200 bg-white p-3 shadow-sm';

const PKG_BADGE: Record<CertPackageState, string> = {
  vigente: 'bg-emerald-100 text-emerald-800',
  por_vencer: 'bg-amber-100 text-amber-800',
  agotado: 'bg-slate-200 text-slate-700',
  vencido: 'bg-red-100 text-red-700',
};
const PKG_LABEL: Record<CertPackageState, string> = { vigente: 'Vigente', por_vencer: 'Por vencer', agotado: 'Agotado', vencido: 'Vencido' };

const STATE_FILTERS: [string, string][] = [
  ['', 'Todos los vigentes'], ['por_vencer', 'Por vencer'], ['vencido', 'Vencidos sin descargar'], ['vigente', 'Validados, por descargar'],
  ['pendiente', 'Pendientes de validar'], ['no_realizado', 'Validación no realizada'], ['descargado', 'Descargados'], ['anulado', 'Anulados'],
];

/** Compra de un paquete de certificados (o corrección de uno ya registrado). */
function PackageDialog({ initial, onCancel, onSaved }: { initial: CertPackage | null; onCancel: () => void; onSaved: () => void }) {
  const [number, setNumber] = useState(initial ? String(initial.number) : '');
  const [startedAt, setStartedAt] = useState(initial?.started_at ?? todayInLima());
  const [validDays, setValidDays] = useState(String(initial?.valid_days ?? 90));
  const [total, setTotal] = useState(initial ? String(initial.total) : '');
  const [notes, setNotes] = useState(initial?.notes ?? '');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  const submit = async () => {
    const t = Number(total);
    const v = Number(validDays);
    if (!Number.isInteger(t) || t < 1) return setError('Escriba cuántos certificados trae el paquete.');
    if (!Number.isInteger(v) || v < 1) return setError('La vigencia debe ser un número de días.');
    setBusy(true);
    try {
      await api.savePackage(initial?.id ?? null, { number: initial ? initial.number : Number(number) || 0, started_at: startedAt, valid_days: v, total: t, notes: notes.trim() });
      onSaved();
    } catch (err) {
      setError(extractApiErrorMessage(err, 'No se pudo guardar el paquete.'));
      setBusy(false);
    }
  };

  return createPortal(
    <div className="fixed inset-0 z-dialog flex items-end justify-center p-0 sm:items-center sm:p-4">
      <button type="button" className="absolute inset-0 bg-slate-900/50 backdrop-blur-sm" onClick={() => !busy && onCancel()} aria-label="Cerrar" />
      <div role="dialog" aria-modal="true" aria-label={initial ? 'Editar paquete' : 'Nuevo paquete'} className="relative w-full max-w-md rounded-t-2xl border border-slate-200 bg-white p-5 shadow-2xl sm:rounded-2xl">
        <h2 className="text-lg font-semibold text-slate-900">{initial ? `Paquete ${initial.number}` : 'Nuevo paquete de certificados'}</h2>
        <p className="mt-1 text-sm text-slate-600">El paquete vence a los 90 días de la compra; los certificados deben pedirse dentro de ese plazo.</p>
        <div className="mt-3 grid gap-3 sm:grid-cols-2">
          {error ? <div className="sm:col-span-2"><Alert variant="error">{error}</Alert></div> : null}
          {initial ? null : (
            <div>
              <label htmlFor="pk-num" className={LABEL}>N.º de paquete</label>
              <input id="pk-num" inputMode="numeric" className={FIELD_FULL} value={number} onChange={(e) => setNumber(e.target.value)} placeholder="Siguiente" />
            </div>
          )}
          <div>
            <label htmlFor="pk-total" className={LABEL}>Total de certificados</label>
            <input id="pk-total" inputMode="numeric" className={FIELD_FULL} value={total} onChange={(e) => setTotal(e.target.value)} autoFocus />
          </div>
          <div>
            <label htmlFor="pk-date" className={LABEL}>Fecha de compra</label>
            <input id="pk-date" type="date" max={todayInLima()} className={FIELD_FULL} value={startedAt} onChange={(e) => setStartedAt(e.target.value)} />
          </div>
          <div>
            <label htmlFor="pk-days" className={LABEL}>Vigencia (días)</label>
            <input id="pk-days" inputMode="numeric" className={FIELD_FULL} value={validDays} onChange={(e) => setValidDays(e.target.value)} />
          </div>
          <div className="sm:col-span-2">
            <label htmlFor="pk-notes" className={LABEL}>Nota (opcional)</label>
            <input id="pk-notes" className={FIELD_FULL} value={notes} maxLength={255} onChange={(e) => setNotes(e.target.value)} />
          </div>
        </div>
        <div className="mt-4 flex justify-end gap-2">
          <Button variant="secondary" onClick={onCancel} disabled={busy}>Cancelar</Button>
          <Button onClick={() => void submit()} disabled={busy}>{busy ? 'Guardando…' : 'Guardar'}</Button>
        </div>
      </div>
    </div>,
    document.body,
  );
}

/** Certificados digitales: paquetes comprados, cupo restante y certificados por vencer. Los vencidos sin descargar se pierden. */
const IncorporationCertificatesPage = () => {
  const canManage = auth.hasPermission(P.incorporationManage);
  const canCatalog = auth.hasPermission(P.incorporationCatalog);
  const [alerts, setAlerts] = useState<CertAlerts | null>(null);
  const [pkgs, setPkgs] = useState<CertPackage[]>([]);
  const [pkgPage, setPkgPage] = useState(1);
  const [pkgPerPage, setPkgPerPage] = useState(10);
  const [pkgTotal, setPkgTotal] = useState(0);
  const [certs, setCerts] = useState<Certificate[]>([]);
  const [page, setPage] = useState(1);
  const [perPage, setPerPage] = useState(25);
  const [total, setTotal] = useState(0);
  const [state, setState] = useState('');
  const [packageId, setPackageId] = useState<CertPackage | null>(null);
  const [q, setQ] = useState('');
  const [qDebounced, setQDebounced] = useState('');
  const [error, setError] = useState('');
  const [pkgDlg, setPkgDlg] = useState<{ pkg: CertPackage | null } | null>(null);
  const [certDlg, setCertDlg] = useState<{ cert: Certificate | null } | null>(null);
  const [voidDlg, setVoidDlg] = useState<Certificate | null>(null);

  useEffect(() => {
    const t = window.setTimeout(() => {
      setQDebounced(q);
      setPage(1);
    }, 350);
    return () => window.clearTimeout(t);
  }, [q]);

  const loadAlerts = useCallback(() => {
    api.alerts().then(setAlerts).catch(() => undefined);
  }, []);

  const loadPkgs = useCallback(async () => {
    try {
      const r = await api.packages({ page: pkgPage, per_page: pkgPerPage });
      setPkgs(r.data);
      setPkgTotal(r.total);
    } catch (err) {
      setError(extractApiErrorMessage(err, 'No se pudieron cargar los paquetes.'));
    }
  }, [pkgPage, pkgPerPage]);

  const loadCerts = useCallback(async () => {
    try {
      const r = await api.list({ package_id: packageId?.id, state: state || undefined, q: qDebounced || undefined, page, per_page: perPage });
      setCerts(r.data);
      setTotal(r.total);
      setError('');
    } catch (err) {
      setError(extractApiErrorMessage(err, 'No se pudieron cargar los certificados.'));
    }
  }, [packageId, state, qDebounced, page, perPage]);

  useEffect(() => {
    loadAlerts();
  }, [loadAlerts]);
  useEffect(() => {
    void loadPkgs();
  }, [loadPkgs]);
  useEffect(() => {
    void loadCerts();
  }, [loadCerts]);

  const refresh = () => {
    loadAlerts();
    void loadPkgs();
    void loadCerts();
  };
  const pickState = (s: string) => {
    setState(s);
    setPage(1);
  };

  const card = (label: string, value: number | undefined, tone: string, onClick?: () => void) => {
    const body = (
      <>
        <span className="block text-xs font-semibold uppercase tracking-wide text-slate-500">{label}</span>
        <span className={`mt-1 block text-2xl font-semibold tabular-nums ${tone}`}>{value ?? '—'}</span>
      </>
    );
    return onClick ? (
      <button type="button" onClick={onClick} className={`${CARD} text-left hover:border-primary-300`}>{body}</button>
    ) : (
      <div className={CARD}>{body}</div>
    );
  };

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <p className="text-xs font-semibold uppercase tracking-wider text-primary-700/90">Administración · Constitución de empresas</p>
          <PageHeading hint="Cada socio de una SAC-S necesita un certificado digital. Se compran por paquetes de 90 días; un certificado validado vence a los 15 días si no se descarga.">
            Certificados digitales
          </PageHeading>
        </div>
        <div className="flex gap-2">
          {canCatalog ? <Button variant="secondary" onClick={() => setPkgDlg({ pkg: null })}><i className="fas fa-box mr-1.5" aria-hidden />Nuevo paquete</Button> : null}
          {canManage ? <Button onClick={() => setCertDlg({ cert: null })}><i className="fas fa-id-card mr-1.5" aria-hidden />Agregar certificado</Button> : null}
        </div>
      </div>

      {error ? <Alert variant="error">{error}</Alert> : null}

      <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        {card('Por vencer (≤ 5 días)', alerts?.expiring, (alerts?.expiring ?? 0) > 0 ? 'text-amber-700' : 'text-slate-800', () => pickState('por_vencer'))}
        {card('Vencidos sin descargar', alerts?.expired, (alerts?.expired ?? 0) > 0 ? 'text-red-700' : 'text-slate-800', () => pickState('vencido'))}
        {card('Sin validar', alerts?.pending, 'text-slate-800', () => pickState('pendiente'))}
        {card('Cupos libres en paquetes', alerts?.available, (alerts?.packages_expiring ?? 0) > 0 ? 'text-amber-700' : 'text-emerald-700')}
      </div>
      {alerts && alerts.packages_expiring > 0 ? (
        <Alert variant="warning">{alerts.packages_expiring === 1 ? 'Hay un paquete' : `Hay ${alerts.packages_expiring} paquetes`} por vencer con certificados sin usar.</Alert>
      ) : null}

      <section className={CARD} aria-label="Paquetes">
        <h2 className="mb-2 text-sm font-semibold text-slate-800">Paquetes</h2>
        <div className="overflow-x-auto">
          <table className="min-w-full text-sm">
            <thead>
              <tr className="border-b border-slate-200 text-left text-xs font-semibold uppercase tracking-wide text-slate-500">
                <th className="py-2 pr-3">N.º</th>
                <th className="py-2 pr-3">Compra</th>
                <th className="py-2 pr-3">Vence</th>
                <th className="py-2 pr-3 text-right">Total</th>
                <th className="py-2 pr-3 text-right">Usados</th>
                <th className="py-2 pr-3 text-right">Quedan</th>
                <th className="py-2 pr-3">Estado</th>
                <th className="py-2">Acciones</th>
              </tr>
            </thead>
            <tbody>
              {pkgs.map((p) => (
                <tr key={p.id} className="border-b border-slate-100 hover:bg-slate-50">
                  <td className="py-2 pr-3 font-mono font-semibold">{p.number}</td>
                  <td className="py-2 pr-3">{fmtDay(p.started_at)}</td>
                  <td className="py-2 pr-3">{fmtDay(p.ends_at)}{p.state !== 'vencido' ? <span className="ml-1 text-xs text-slate-400">({p.days_left} d)</span> : null}</td>
                  <td className="py-2 pr-3 text-right tabular-nums">{p.total}</td>
                  <td className="py-2 pr-3 text-right tabular-nums">{p.used}</td>
                  <td className="py-2 pr-3 text-right font-semibold tabular-nums">{p.remaining}</td>
                  <td className="py-2 pr-3"><span className={`rounded-full px-2 py-0.5 text-xs font-semibold ${PKG_BADGE[p.state]}`}>{PKG_LABEL[p.state]}</span></td>
                  <td className="py-2 text-xs font-medium">
                    <button type="button" className="mr-3 text-primary-700 hover:underline" onClick={() => { setPackageId(p); setPage(1); }}>Ver certificados</button>
                    {canCatalog ? <button type="button" className="text-primary-700 hover:underline" onClick={() => setPkgDlg({ pkg: p })}>Editar</button> : null}
                  </td>
                </tr>
              ))}
              {pkgs.length === 0 ? <tr><td colSpan={8} className="py-6 text-center text-slate-500">Todavía no se registró ningún paquete.</td></tr> : null}
            </tbody>
          </table>
        </div>
        <Pagination page={pkgPage} perPage={pkgPerPage} total={pkgTotal} onPageChange={setPkgPage} onPerPageChange={(n) => { setPkgPerPage(n); setPkgPage(1); }} perPageOptions={[10, 25, 50]} />
      </section>

      <section className={CARD} aria-label="Certificados">
        <div className="mb-2 flex flex-wrap items-center gap-2">
          <h2 className="mr-2 text-sm font-semibold text-slate-800">Certificados</h2>
          <input className={`${FIELD} min-w-[14rem] flex-1`} value={q} onChange={(e) => setQ(e.target.value)} placeholder="Buscar pedido, razón social o N.º" aria-label="Buscar certificados" />
          <select className={FIELD} value={state} onChange={(e) => pickState(e.target.value)} aria-label="Estado del certificado">
            {STATE_FILTERS.map(([k, label]) => <option key={k} value={k}>{label}</option>)}
          </select>
          {packageId ? (
            <button type="button" className="rounded-full bg-primary-50 px-3 py-1 text-xs font-semibold text-primary-800 hover:bg-primary-100" onClick={() => { setPackageId(null); setPage(1); }}>
              Paquete {packageId.number} <i className="fas fa-xmark ml-1" aria-hidden />
            </button>
          ) : null}
        </div>
        <div className="overflow-x-auto">
          <table className="min-w-full text-sm">
            <thead>
              <tr className="border-b border-slate-200 text-left text-xs font-semibold uppercase tracking-wide text-slate-500">
                <th className="py-2 pr-3">Expediente</th>
                <th className="py-2 pr-3">Socio</th>
                <th className="py-2 pr-3">Pedido</th>
                <th className="py-2 pr-3">Paquete</th>
                <th className="py-2 pr-3">Solicitud</th>
                <th className="py-2 pr-3">Estado</th>
                <th className="py-2 pr-3">Vencimiento</th>
                <th className="py-2">Acciones</th>
              </tr>
            </thead>
            <tbody>
              {certs.map((c) => (
                <tr key={c.id} className="border-b border-slate-100 hover:bg-slate-50">
                  <td className="py-2 pr-3">
                    <Link to={`/administracion/constitucion-empresas/${c.file_id}?tab=docs`} className="font-mono font-semibold text-primary-700 hover:underline">{c.file_code}</Link>
                    <span className="block text-xs text-slate-500">{c.business_name}</span>
                  </td>
                  <td className="py-2 pr-3">{c.partner_name || <span className="text-slate-400">—</span>}</td>
                  <td className="py-2 pr-3 font-mono text-xs">{c.order_number || '—'}{c.extra ? <span className="ml-1 rounded bg-slate-100 px-1 text-[10px] font-semibold text-slate-600">ADIC.</span> : null}</td>
                  <td className="py-2 pr-3 tabular-nums">{c.package_number}</td>
                  <td className="py-2 pr-3">{fmtDay(c.requested_at)}</td>
                  <td className="py-2 pr-3"><span className={`rounded-full px-2 py-0.5 text-xs font-semibold ${CERT_STATE_BADGE[c.state]}`}>{c.state_label}</span></td>
                  <td className={`py-2 pr-3 text-xs ${c.state === 'vencido' || c.state === 'por_vencer' ? 'font-medium text-red-700' : 'text-slate-500'}`}>{certExpiryText(c) || (c.state === 'anulado' ? c.void_reason : '—')}</td>
                  <td className="py-2 text-xs font-medium">
                    {canManage && c.state !== 'anulado' ? (
                      <>
                        <button type="button" className="mr-3 text-primary-700 hover:underline" onClick={() => setCertDlg({ cert: c })}>Editar</button>
                        <button type="button" className="text-red-700 hover:underline" onClick={() => setVoidDlg(c)}>Anular</button>
                      </>
                    ) : null}
                  </td>
                </tr>
              ))}
              {certs.length === 0 ? <tr><td colSpan={8} className="py-6 text-center text-slate-500">No hay certificados con esos filtros.</td></tr> : null}
            </tbody>
          </table>
        </div>
        <Pagination page={page} perPage={perPage} total={total} onPageChange={setPage} onPerPageChange={(n) => { setPerPage(n); setPage(1); }} perPageOptions={[25, 50, 100]} />
      </section>

      {pkgDlg ? (
        <PackageDialog
          initial={pkgDlg.pkg}
          onCancel={() => setPkgDlg(null)}
          onSaved={() => {
            const edited = !!pkgDlg.pkg;
            setPkgDlg(null);
            refresh();
            void notify.success(edited ? 'Paquete actualizado' : 'Paquete registrado');
          }}
        />
      ) : null}
      {certDlg ? (
        <CertificateDialog
          fileId={certDlg.cert?.file_id}
          initial={certDlg.cert}
          onCancel={() => setCertDlg(null)}
          onSaved={() => {
            const edited = !!certDlg.cert;
            setCertDlg(null);
            refresh();
            void notify.success(edited ? 'Certificado actualizado' : 'Certificado registrado');
          }}
        />
      ) : null}
      {voidDlg ? (
        <ReasonDialog
          title={`Anular el certificado ${voidDlg.order_number || ''}`.trim()}
          hint="Úselo si el pedido está duplicado, se revocó o salió observado. Libera el cupo del paquete y queda en el historial."
          onCancel={() => setVoidDlg(null)}
          onConfirm={async (reason) => {
            await api.void(voidDlg.file_id, voidDlg.id, reason);
            setVoidDlg(null);
            refresh();
            void notify.success('Certificado anulado');
          }}
        />
      ) : null}
    </div>
  );
};

export default IncorporationCertificatesPage;
