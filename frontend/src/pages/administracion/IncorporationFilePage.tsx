import { useCallback, useEffect, useMemo, useState } from 'react';
import { createPortal } from 'react-dom';
import { Link, useNavigate, useParams, useSearchParams } from 'react-router-dom';
import Alert from '../../components/ui/Alert';
import Button from '../../components/ui/Button';
import PageHeading from '../../components/ui/PageHeading';
import IncorporationCompanyInput from '../../components/incorporation/IncorporationCompanyInput';
import IncorporationDocsPanel from '../../components/incorporation/IncorporationDocsPanel';
import IncorporationMoneyPanel from '../../components/incorporation/IncorporationMoneyPanel';
import IncorporationSunarpPanel from '../../components/incorporation/IncorporationSunarpPanel';
import PauseDialog from '../../components/incorporation/PauseDialog';
import PlanChangeDialog from '../../components/incorporation/PlanChangeDialog';
import { P } from '../../rbac/codes';
import { auth } from '../../services/auth';
import {
  IncorporationConflict,
  STATUS_LABEL,
  incorporationControlService,
  incorporationService,
  type IncorporationFile,
  type IncorporationFileDetail,
  type IncorporationStatus,
  type PauseEntry,
  type Responsible,
  type StageDef,
} from '../../services/incorporation';
import { extractApiErrorMessage } from '../../utils/apiError';
import { fmtDay } from '../../utils/bookFormat';
import { formatAmount, formatDateTime } from '../../utils/format';
import { notify } from '../../utils/notify';

const FIELD = 'w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-primary-400 focus:outline-none focus:ring-2 focus:ring-primary-500/30 disabled:bg-slate-50 disabled:text-slate-500';
const LABEL = 'mb-1 block text-xs font-semibold uppercase tracking-wide text-slate-500';
const CARD = 'rounded-2xl border border-slate-200 bg-white p-4 shadow-sm';

const STATUS_BADGE: Record<IncorporationStatus, string> = {
  en_curso: 'bg-amber-100 text-amber-800',
  terminado: 'bg-emerald-100 text-emerald-800',
  abandonado: 'bg-slate-200 text-slate-700',
  anulado: 'bg-red-100 text-red-700',
};

const SOCIETY = ['SACS', 'SAC', 'SRL', 'EIRL', 'SA'];

interface Draft {
  business_name: string;
  province: string;
  opened_at: string;
  capital: string;
  ruc: string;
  finished_at: string;
  responsible_id: string;
  society_type: string;
  notes: string;
}

/** Valor del historial como lo lee una persona: fechas en dd/mm/aaaa y estados con su nombre. */
function historyValue(field: string, v: string): string {
  if (!v) return '—';
  if (field === 'opened_at' || field === 'finished_at') return fmtDay(v);
  if (field === 'status') {
    const [code, ...rest] = v.split(': ');
    const label = STATUS_LABEL[code as IncorporationStatus] ?? code;
    return rest.length ? `${label}: ${rest.join(': ')}` : label;
  }
  return v;
}

const toDraft = (f: IncorporationFile): Draft => ({
  business_name: f.business_name,
  province: f.province,
  opened_at: f.opened_at,
  capital: f.capital != null ? String(f.capital) : '',
  ruc: f.ruc,
  finished_at: f.finished_at,
  responsible_id: String(f.responsible_id),
  society_type: f.society_type,
  notes: f.notes,
});

/** Motivo (y etapa) al abandonar o anular un expediente. */
function StatusDialog({ kind, stages, onCancel, onConfirm }: { kind: 'abandonado' | 'anulado'; stages: StageDef[]; onCancel: () => void; onConfirm: (stage: string, reason: string) => Promise<void> }) {
  const [stage, setStage] = useState('');
  const [reason, setReason] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const submit = async () => {
    if (!reason.trim()) return setError('Escriba el motivo.');
    setBusy(true);
    try {
      await onConfirm(stage, reason.trim());
    } catch (err) {
      setError(extractApiErrorMessage(err, 'No se pudo cambiar el estado.'));
      setBusy(false);
    }
  };
  const title = kind === 'abandonado' ? 'Marcar como abandonado' : 'Anular expediente';
  return createPortal(
    <div className="fixed inset-0 z-dialog flex items-end justify-center p-0 sm:items-center sm:p-4">
      <button type="button" className="absolute inset-0 bg-slate-900/50 backdrop-blur-sm" onClick={() => !busy && onCancel()} aria-label="Cerrar" />
      <div role="dialog" aria-modal="true" aria-label={title} className="relative w-full max-w-md rounded-t-2xl border border-slate-200 bg-white p-5 shadow-2xl sm:rounded-2xl">
        <h2 className="text-lg font-semibold text-slate-900">{title}</h2>
        <p className="mt-1 text-sm text-slate-600">
          {kind === 'abandonado' ? 'El cliente dejó el trámite. Sale de «en curso» y no cuenta como pendiente. Se puede reabrir después.' : 'Úselo solo si el expediente se registró por error. No se podrá editar.'}
        </p>
        <div className="mt-3 space-y-3">
          {error ? <Alert variant="error">{error}</Alert> : null}
          {kind === 'abandonado' ? (
            <div>
              <label htmlFor="st-stage" className={LABEL}>Etapa donde se detuvo</label>
              <select id="st-stage" className={FIELD} value={stage} onChange={(e) => setStage(e.target.value)}>
                <option value="">No se sabe</option>
                {stages.filter((s) => !s.field).map((s) => (
                  <option key={s.key} value={s.key}>{s.name}</option>
                ))}
              </select>
            </div>
          ) : null}
          <div>
            <label htmlFor="st-reason" className={LABEL}>Motivo</label>
            <textarea id="st-reason" className={FIELD} rows={3} maxLength={255} value={reason} onChange={(e) => setReason(e.target.value)} placeholder="Ej. No volvió a responder en más de un mes" autoFocus />
          </div>
        </div>
        <div className="mt-4 flex justify-end gap-2">
          <Button variant="secondary" onClick={onCancel} disabled={busy}>Cancelar</Button>
          <Button variant={kind === 'anulado' ? 'danger' : 'primary'} onClick={() => void submit()} disabled={busy}>{busy ? 'Guardando…' : 'Confirmar'}</Button>
        </div>
      </div>
    </div>,
    document.body,
  );
}

/** Ficha de un expediente: datos, etapas, estado, empresa del ERP, solicitante, otros trámites del cliente e historial. */
const IncorporationFilePage = () => {
  const { id } = useParams();
  const fileId = Number(id);
  const navigate = useNavigate();
  const [params, setParams] = useSearchParams();
  const tab = params.get('tab') === 'docs' ? 'docs' : params.get('tab') === 'sunarp' ? 'sunarp' : 'tramite';
  const setTab = (t: string) => setParams(t === 'tramite' ? {} : { tab: t }, { replace: true });
  const canManage = auth.hasPermission(P.incorporationManage);
  const canSupervise = auth.hasPermission(P.incorporationSupervise);

  const [file, setFile] = useState<IncorporationFileDetail | null>(null);
  const [responsibles, setResponsibles] = useState<Responsible[]>([]);
  const [draft, setDraft] = useState<Draft | null>(null);
  const [error, setError] = useState('');
  const [saving, setSaving] = useState(false);
  const [statusDialog, setStatusDialog] = useState<'abandonado' | 'anulado' | null>(null);
  const [linkId, setLinkId] = useState('');
  const [pauseDialog, setPauseDialog] = useState(false);
  const [planDialog, setPlanDialog] = useState(false);
  const [pauses, setPauses] = useState<PauseEntry[]>([]);

  const load = useCallback(async () => {
    try {
      const d = await incorporationService.get(fileId);
      setFile(d);
      setDraft(toDraft(d));
      setError('');
      incorporationControlService.pauses(fileId).then(setPauses).catch(() => undefined);
    } catch (err) {
      setError(extractApiErrorMessage(err, 'No se pudo cargar el expediente.'));
    }
  }, [fileId]);

  useEffect(() => {
    if (!Number.isFinite(fileId) || fileId <= 0) {
      setError('Expediente no válido.');
      return;
    }
    void load();
    incorporationService.responsibles().then(setResponsibles).catch(() => undefined);
  }, [fileId, load]);

  const locked = file?.status === 'anulado';
  const editable = canManage && !locked;
  const isMod = file?.kind === 'modificacion';

  const dirty = useMemo(() => {
    if (!file || !draft) return false;
    const base = toDraft(file);
    return (Object.keys(base) as (keyof Draft)[]).some((k) => base[k] !== draft[k]);
  }, [file, draft]);

  /** Aplica la respuesta del servidor; ante un conflicto recarga todo y avisa. */
  const run = async (action: () => Promise<IncorporationFile>, okTitle?: string) => {
    setSaving(true);
    try {
      await action();
      await load();
      if (okTitle) void notify.success(okTitle);
    } catch (err) {
      if (err instanceof IncorporationConflict) {
        await load();
        void notify.warning('El expediente cambió', err.message);
      } else {
        void notify.error('No se pudo guardar', extractApiErrorMessage(err, 'Revise su conexión e intente de nuevo.'));
      }
    } finally {
      setSaving(false);
    }
  };

  const saveData = () => {
    if (!file || !draft) return;
    const base = toDraft(file);
    const fields: Record<string, string | number | null> = {};
    (Object.keys(base) as (keyof Draft)[]).forEach((k) => {
      if (base[k] === draft[k]) return;
      fields[k] = k === 'responsible_id' ? Number(draft[k]) : draft[k];
    });
    void run(() => incorporationService.update(file.id, { version: file.row_version, fields }), 'Cambios guardados');
  };

  const saveStage = (key: string, value: string) => {
    if (!file) return;
    void run(() => incorporationService.update(file.id, { version: file.row_version, stages: { [key]: value } }));
  };

  const changeStatus = async (status: IncorporationStatus, stage = '', reason = '') => {
    if (!file) return;
    await incorporationService.changeStatus(file.id, { version: file.row_version, status, stage, reason });
    await load();
    void notify.success(status === 'en_curso' ? 'Expediente reabierto' : status === 'abandonado' ? 'Marcado como abandonado' : 'Expediente anulado');
  };

  if (error && !file) {
    return (
      <div className="space-y-3">
        <Alert variant="error">{error}</Alert>
        <Button variant="secondary" onClick={() => navigate('/administracion/constitucion-empresas')}>Volver a expedientes</Button>
      </div>
    );
  }
  if (!file || !draft) {
    return (
      <p className="text-sm text-slate-500">
        <i className="fas fa-spinner fa-spin mr-2" aria-hidden />
        Cargando…
      </p>
    );
  }

  const set = (k: keyof Draft) => (e: { target: { value: string } }) => setDraft((d) => (d ? { ...d, [k]: e.target.value } : d));
  const stageDefs = file.plan.stages;

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <Link to="/administracion/constitucion-empresas" className="text-xs font-semibold uppercase tracking-wider text-primary-700/90 hover:underline">
            <i className="fas fa-arrow-left mr-1" aria-hidden />
            Administración · Constitución de empresas
          </Link>
          <PageHeading>
            <span className="font-mono">{file.code}</span> · {file.business_name}
          </PageHeading>
          <p className="mt-0.5 text-sm text-slate-600">
            {file.plan.name} · abierto el {fmtDay(file.opened_at)} ·{' '}
            {file.status === 'terminado' && file.days != null
              ? `terminó en ${file.days} días`
              : file.status === 'abandonado' || file.status === 'anulado'
                ? `estuvo ${file.days_open} días abierto`
                : `${file.days_open} días abierto`}
            {file.status === 'en_curso' && file.control.paused_days > 0 ? ` (${file.control.net_days} del estudio, ${file.control.paused_days} esperando al cliente)` : ''}
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <span className={`rounded-full px-3 py-1 text-xs font-semibold ${STATUS_BADGE[file.status]}`}>{STATUS_LABEL[file.status]}</span>
          {file.control.late ? <span className="rounded-full bg-red-100 px-3 py-1 text-xs font-semibold text-red-700">Atrasado</span> : null}
          {file.control.dormant ? <span className={`rounded-full px-3 py-1 text-xs font-semibold ${file.control.dormant === 'rojo' ? 'bg-red-100 text-red-700' : 'bg-amber-100 text-amber-800'}`}>{file.control.idle_days} d sin movimiento</span> : null}
          {file.control.ask_abandon ? <span className="rounded-full bg-slate-200 px-3 py-1 text-xs font-semibold text-slate-700">¿Abandonar?</span> : null}
          {file.control.paused_now ? <span className="rounded-full bg-sky-100 px-3 py-1 text-xs font-semibold text-sky-800">Esperando al cliente: {file.control.paused_now}</span> : null}
          {canManage && file.status === 'en_curso' && file.control.paused_now ? (
            <Button variant="secondary" onClick={() => void run(() => incorporationControlService.resume(file.id), 'El plazo del estudio vuelve a correr')}>
              <i className="fas fa-play mr-1.5" aria-hidden />
              Reanudar
            </Button>
          ) : null}
          {canManage && file.status === 'en_curso' && !file.control.paused_now ? (
            <Button variant="secondary" onClick={() => setPauseDialog(true)}>
              <i className="fas fa-hourglass-half mr-1.5" aria-hidden />
              Esperando al cliente
            </Button>
          ) : null}
          {canManage && file.status === 'en_curso' && file.kind === 'constitucion' ? (
            <Button variant="secondary" onClick={() => setPlanDialog(true)}>
              <i className="fas fa-right-left mr-1.5" aria-hidden />
              Cambiar de plan
            </Button>
          ) : null}
          {canManage && file.status === 'en_curso' ? (
            <Button variant="secondary" onClick={() => setStatusDialog('abandonado')}>
              <i className="fas fa-box-archive mr-1.5" aria-hidden />
              Abandonado
            </Button>
          ) : null}
          {canSupervise && file.status === 'abandonado' ? (
            <Button variant="secondary" onClick={() => void run(async () => { await changeStatus('en_curso'); return file; })}>
              <i className="fas fa-rotate-left mr-1.5" aria-hidden />
              Reabrir
            </Button>
          ) : null}
          {canSupervise && file.status !== 'anulado' ? (
            <Button variant="danger" onClick={() => setStatusDialog('anulado')}>Anular</Button>
          ) : null}
        </div>
      </div>

      {file.status === 'abandonado' || file.status === 'anulado' ? (
        <Alert variant={file.status === 'anulado' ? 'error' : 'warning'}>
          <strong>{STATUS_LABEL[file.status]}</strong>
          {file.status_stage ? ` en «${stageDefs.find((s) => s.key === file.status_stage)?.name ?? file.status_stage}»` : ''}: {file.status_reason}
        </Alert>
      ) : null}
      {!canManage ? <Alert variant="info">Solo puede ver este expediente.</Alert> : null}

      <div role="tablist" aria-label="Secciones del expediente" className="flex gap-1 border-b border-slate-200">
        {([['tramite', 'Trámite'], ['docs', 'Socios y documentos'], ['sunarp', 'SUNARP']] as const).map(([k, label]) => (
          <button
            key={k}
            type="button"
            role="tab"
            aria-selected={tab === k}
            onClick={() => setTab(k)}
            className={`-mb-px border-b-2 px-4 py-2 text-sm font-medium ${tab === k ? 'border-primary-600 text-primary-700' : 'border-transparent text-slate-500 hover:text-slate-800'}`}
          >
            {label}
          </button>
        ))}
      </div>

      {tab === 'docs' ? <IncorporationDocsPanel file={file} canManage={canManage} onChanged={() => void load()} /> : null}
      {tab === 'sunarp' ? <IncorporationSunarpPanel file={file} canManage={canManage} onChanged={() => void load()} /> : null}

      <div className={`grid gap-3 lg:grid-cols-3 ${tab === 'tramite' ? '' : 'hidden'}`}>
        <div className="space-y-3 lg:col-span-2">
          <section className={CARD} aria-label="Datos del expediente">
            <h2 className="mb-3 text-sm font-semibold text-slate-800">Datos del expediente</h2>
            <div className="grid gap-3 sm:grid-cols-2">
              <div className="sm:col-span-2">
                <label htmlFor="f-name" className={LABEL}>Razón social</label>
                <input id="f-name" className={FIELD} value={draft.business_name} maxLength={200} disabled={!editable} onChange={set('business_name')} />
              </div>
              <div>
                <label htmlFor="f-prov" className={LABEL}>Ciudad</label>
                <input id="f-prov" className={FIELD} value={draft.province} maxLength={80} disabled={!editable} onChange={set('province')} />
              </div>
              {isMod ? null : (
                <div>
                  <label htmlFor="f-soc" className={LABEL}>Tipo de sociedad</label>
                  <select id="f-soc" className={FIELD} value={draft.society_type} disabled={!editable} onChange={set('society_type')}>
                    <option value="">—</option>
                    {SOCIETY.map((s) => (
                      <option key={s} value={s}>{s}</option>
                    ))}
                  </select>
                </div>
              )}
              <div>
                <label htmlFor="f-open" className={LABEL}>Fecha de apertura</label>
                <input id="f-open" type="date" className={FIELD} value={draft.opened_at} disabled={!editable} onChange={set('opened_at')} />
              </div>
              {isMod ? null : (
                <div>
                  <label htmlFor="f-cap" className={LABEL}>Monto de capital</label>
                  <input id="f-cap" inputMode="decimal" className={FIELD} value={draft.capital} disabled={!editable} onChange={set('capital')} />
                </div>
              )}
              <div>
                <label htmlFor="f-ruc" className={LABEL}>RUC</label>
                <input id="f-ruc" className={`${FIELD} font-mono`} value={draft.ruc} maxLength={11} disabled={!editable || isMod} onChange={set('ruc')} />
              </div>
              <div>
                <label htmlFor="f-fin" className={LABEL}>Fecha de finalización</label>
                <input id="f-fin" type="date" className={FIELD} value={draft.finished_at} disabled={!editable} onChange={set('finished_at')} />
              </div>
              <div className="sm:col-span-2">
                <label htmlFor="f-resp" className={LABEL}>Responsable</label>
                <select id="f-resp" className={FIELD} value={draft.responsible_id} disabled={!editable} onChange={set('responsible_id')}>
                  {!responsibles.some((r) => r.id === file.responsible_id) ? <option value={file.responsible_id}>{file.responsible_name}</option> : null}
                  {responsibles.map((r) => (
                    <option key={r.id} value={r.id}>{r.name}</option>
                  ))}
                </select>
              </div>
              <div className="sm:col-span-2">
                <label htmlFor="f-notes" className={LABEL}>Observaciones</label>
                <textarea id="f-notes" className={FIELD} rows={3} maxLength={4000} value={draft.notes} disabled={!editable} onChange={set('notes')} />
              </div>
            </div>
            {editable ? (
              <div className="mt-3 flex items-center justify-end gap-2">
                {dirty ? <span className="text-xs text-amber-700">Hay cambios sin guardar</span> : null}
                <Button variant="secondary" disabled={!dirty || saving} onClick={() => setDraft(toDraft(file))}>Descartar</Button>
                <Button disabled={!dirty || saving} onClick={saveData}>{saving ? 'Guardando…' : 'Guardar cambios'}</Button>
              </div>
            ) : null}
            <p className="mt-2 text-xs text-slate-500">{isMod ? 'El RUC es el de la empresa enlazada. Con la fecha de finalización el expediente pasa solo a «Terminado».' : 'Con RUC y fecha de finalización el expediente pasa solo a «Terminado».'}</p>
          </section>

          <IncorporationMoneyPanel file={file} canManage={canManage} canSupervise={canSupervise} onChanged={() => void load()} />

          <section className={CARD} aria-label="Etapas">
            <h2 className="mb-3 text-sm font-semibold text-slate-800">Etapas del trámite</h2>
            <div className="grid gap-3 sm:grid-cols-2">
              {stageDefs.filter((s) => !s.field).map((s) => (
                <div key={s.key}>
                  <label htmlFor={`s-${s.key}`} className={LABEL}>{s.name}</label>
                  {s.kind === 'status' ? (
                    <select id={`s-${s.key}`} className={FIELD} value={file.stages[s.key] ?? ''} disabled={!editable || saving} onChange={(e) => saveStage(s.key, e.target.value)}>
                      <option value="">—</option>
                      {s.options.map((o) => (
                        <option key={o} value={o}>{o}</option>
                      ))}
                    </select>
                  ) : (
                    <input
                      id={`s-${s.key}`}
                      key={`${s.key}-${file.row_version}`}
                      className={FIELD}
                      defaultValue={file.stages[s.key] ?? ''}
                      disabled={!editable || saving}
                      onBlur={(e) => {
                        if (e.target.value.trim() !== (file.stages[s.key] ?? '')) saveStage(s.key, e.target.value);
                      }}
                    />
                  )}
                </div>
              ))}
            </div>
          </section>

          <section className={CARD} aria-label="Historial">
            <h2 className="mb-3 text-sm font-semibold text-slate-800">Historial de cambios</h2>
            {file.history.length === 0 ? (
              <p className="text-sm text-slate-500">Sin cambios todavía.</p>
            ) : (
              <ol className="divide-y divide-slate-100 text-sm">
                {file.history.map((h, i) => (
                  <li key={i} className="flex flex-wrap items-baseline justify-between gap-2 py-1.5">
                    <span>
                      <span className="font-medium text-slate-800">{h.label}</span>
                      {h.field === 'created' ? <span className="text-slate-600"> abierto como {h.new_value}</span> : (
                        <span className="text-slate-600"> · {historyValue(h.field, h.old_value)} → <span className="font-medium text-slate-800">{historyValue(h.field, h.new_value)}</span></span>
                      )}
                    </span>
                    <span className="text-xs text-slate-500">{h.user_name || 'Sistema'} · {formatDateTime(h.created_at)}</span>
                  </li>
                ))}
              </ol>
            )}
          </section>
        </div>

        <div className="space-y-3">
          <section className={CARD} aria-label="Solicitante">
            <h2 className="mb-2 text-sm font-semibold text-slate-800">Solicitante</h2>
            <p className="font-medium text-slate-800">{file.applicant.name}</p>
            <dl className="mt-1 space-y-0.5 text-sm text-slate-600">
              {file.applicant.document ? <div>Documento: <span className="font-mono">{file.applicant.document}</span></div> : null}
              {file.applicant.phone ? <div>Celular: {file.applicant.phone}</div> : null}
              {file.applicant.email ? <div>Correo: {file.applicant.email}</div> : null}
            </dl>
          </section>

          <section className={CARD} aria-label="Empresa en el ERP">
            <h2 className="mb-2 text-sm font-semibold text-slate-800">Empresa en el ERP</h2>
            {file.company_id ? (
              <div className="space-y-1 text-sm">
                <p className="font-medium text-slate-800">{file.company_name}</p>
                <p className="text-xs text-slate-500">{file.company_type === 'externo' ? 'Cliente externo (aún no es cliente de contabilidad)' : 'Cliente del estudio'}</p>
                {file.company_type === 'externo' && auth.hasPermission(P.companiesConvertToStudio) ? (
                  <Link to={`/companies/external?q=${encodeURIComponent(file.ruc)}`} className="block text-xs font-medium text-primary-700 hover:underline">
                    Pasar a cliente del estudio
                  </Link>
                ) : null}
                {editable && !isMod ? (
                  <button type="button" className="text-xs font-medium text-red-700 hover:underline" onClick={() => void run(() => incorporationService.linkCompany(file.id, 0), 'Enlace quitado')}>
                    Quitar enlace
                  </button>
                ) : null}
              </div>
            ) : (
              <div className="space-y-2 text-sm">
                <p className="text-slate-600">Todavía no tiene empresa. Al obtener el RUC se crea como cliente externo; si ya existe, se enlaza.</p>
                {editable ? (
                  <>
                    <Button variant="secondary" disabled={saving || file.ruc.length !== 11} onClick={() => void run(() => incorporationService.createCompany(file.id), 'Empresa enlazada')}>
                      <i className="fas fa-building mr-1.5" aria-hidden />
                      Crear o enlazar por RUC
                    </Button>
                    {file.ruc.length !== 11 ? <p className="text-xs text-slate-500">Primero registre el RUC.</p> : null}
                    <div>
                      <span className={LABEL}>O enlazar una empresa existente</span>
                      <IncorporationCompanyInput value={linkId} onChange={(v) => { setLinkId(v); if (v) void run(() => incorporationService.linkCompany(file.id, Number(v)), 'Empresa enlazada'); }} />
                    </div>
                  </>
                ) : null}
              </div>
            )}
          </section>

          <section className={CARD} aria-label="Otros trámites del cliente">
            <h2 className="mb-2 text-sm font-semibold text-slate-800">Otros trámites del cliente</h2>
            {file.related.length === 0 ? (
              <p className="text-sm text-slate-500">Es el único trámite de este solicitante y empresa.</p>
            ) : (
              <ul className="divide-y divide-slate-100 text-sm">
                {file.related.map((r) => (
                  <li key={r.id} className="py-1.5">
                    <Link to={`/administracion/constitucion-empresas/${r.id}`} className="font-medium text-primary-700 hover:underline">
                      <span className="font-mono">{r.code}</span> · {r.business_name}
                    </Link>
                    <span className="block text-xs text-slate-500">{r.plan_name} · {STATUS_LABEL[r.status]} · {fmtDay(r.opened_at)}</span>
                  </li>
                ))}
              </ul>
            )}
          </section>

          {pauses.length > 0 ? (
            <section className={CARD} aria-label="Esperas del cliente">
              <h2 className="mb-2 text-sm font-semibold text-slate-800">Esperas del cliente</h2>
              <ul className="space-y-1.5 text-xs text-slate-600">
                {pauses.map((p) => (
                  <li key={p.id}>
                    <span className="font-medium text-slate-800">{p.label}</span>
                    {p.note ? ` · ${p.note}` : ''}
                    <span className="block text-slate-500">
                      {fmtDay(p.started_at)} {p.open ? '→ sigue esperando' : `→ ${fmtDay(p.ended_at)}`} · {p.days} {p.days === 1 ? 'día' : 'días'}
                    </span>
                  </li>
                ))}
              </ul>
            </section>
          ) : null}

          {file.capital != null ? <p className="px-1 text-xs text-slate-500">Capital: S/ {formatAmount(file.capital)}</p> : null}
        </div>
      </div>

      {planDialog ? (
        <PlanChangeDialog
          file={file}
          onCancel={() => setPlanDialog(false)}
          onDone={() => {
            setPlanDialog(false);
            void load();
            void notify.success('Plan cambiado');
          }}
        />
      ) : null}

      {pauseDialog ? (
        <PauseDialog
          fileId={file.id}
          onCancel={() => setPauseDialog(false)}
          onDone={() => {
            setPauseDialog(false);
            void load();
            void notify.success('El expediente queda esperando al cliente');
          }}
        />
      ) : null}

      {statusDialog ? (
        <StatusDialog
          kind={statusDialog}
          stages={stageDefs}
          onCancel={() => setStatusDialog(null)}
          onConfirm={async (stage, reason) => {
            try {
              await changeStatus(statusDialog, stage, reason);
              setStatusDialog(null);
            } catch (err) {
              if (err instanceof IncorporationConflict) {
                setStatusDialog(null);
                await load();
                void notify.warning('El expediente cambió', err.message);
                return;
              }
              throw err;
            }
          }}
        />
      ) : null}
    </div>
  );
};

export default IncorporationFilePage;
