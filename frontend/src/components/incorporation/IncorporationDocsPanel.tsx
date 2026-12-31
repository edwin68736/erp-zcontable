import { useCallback, useEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import Alert from '../ui/Alert';
import Button from '../ui/Button';
import IncorporationCertificatesPanel from './IncorporationCertificatesPanel';
import ReasonDialog from './ReasonDialog';
import {
  DocProblemsError,
  IncorporationConflict,
  incorporationDocsService as api,
  incorporationService,
  type DocsDetail,
  type IncorporationFileDetail,
  type Partner,
  type PartnerInput,
} from '../../services/incorporation';
import { saveBlobAs } from '../../services/sire';
import { extractApiErrorMessage } from '../../utils/apiError';
import { formatDateTime, formatMoneyPen } from '../../utils/format';
import { notify } from '../../utils/notify';

const FIELD = 'w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-primary-400 focus:outline-none focus:ring-2 focus:ring-primary-500/30 disabled:bg-slate-50 disabled:text-slate-500';
const LABEL = 'mb-1 block text-xs font-semibold uppercase tracking-wide text-slate-500';
const CARD = 'rounded-2xl border border-slate-200 bg-white p-4 shadow-sm';
const TITLE = 'text-sm font-semibold text-slate-800';

const GROUP_LABEL: Record<string, string> = { inicio: 'Inicio', notaria: 'Documentos para la notaría', registros: 'Documentos de Registros Públicos' };

const fmtSize = (n: number) => (n >= 1048576 ? `${(n / 1048576).toFixed(1)} MB` : `${Math.max(1, Math.round(n / 1024))} KB`);

const EMPTY_PARTNER: PartnerInput = {
  name: '', document: '', nationality: 'peruana', occupation: '', address: '', civil_status: '', property_regime: '', spouse_name: '',
  spouse_document: '', share_percent: 0, contribution_kind: 'dinero', contribution_amount: 0, is_manager: false,
};

/** Número escrito por la persona («1,250.50» o «1250,5») → número, o NaN. */
function parseNum(v: string): number {
  const t = v.trim().replace(/\s/g, '');
  if (!t) return 0;
  return Number(t.includes(',') && !t.includes('.') ? t.replace(',', '.') : t.replace(/,/g, ''));
}

function PartnerDialog({ docs, initial, onCancel, onSave }: { docs: DocsDetail; initial: Partner | null; onCancel: () => void; onSave: (p: PartnerInput) => Promise<void> }) {
  const [p, setP] = useState<PartnerInput>(initial ? { ...initial } : EMPTY_PARTNER);
  const [share, setShare] = useState(initial ? String(initial.share_percent) : '');
  const [amount, setAmount] = useState(initial && initial.contribution_amount ? String(initial.contribution_amount) : '');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const set = (k: keyof PartnerInput) => (e: { target: { value: string } }) => setP((x) => ({ ...x, [k]: e.target.value }));
  const married = p.civil_status === 'casado';
  const withSpouse = married || p.civil_status === 'conviviente';

  const submit = async () => {
    const s = parseNum(share);
    const a = parseNum(amount);
    if (!p.name.trim()) return setError('Escriba el nombre del socio.');
    if (Number.isNaN(s) || s < 0 || s > 100) return setError('El porcentaje debe estar entre 0 y 100.');
    if (Number.isNaN(a) || a < 0) return setError('El aporte no es válido.');
    setBusy(true);
    try {
      await onSave({ ...p, name: p.name.trim(), share_percent: s, contribution_amount: a });
    } catch (err) {
      setError(extractApiErrorMessage(err, 'No se pudo guardar el socio.'));
      setBusy(false);
    }
  };

  return createPortal(
    <div className="fixed inset-0 z-dialog flex items-end justify-center p-0 sm:items-center sm:p-4">
      <button type="button" className="absolute inset-0 bg-slate-900/50 backdrop-blur-sm" onClick={() => !busy && onCancel()} aria-label="Cerrar" />
      <div role="dialog" aria-modal="true" aria-label={initial ? 'Editar socio' : 'Agregar socio'} className="relative max-h-[92vh] w-full max-w-2xl overflow-y-auto rounded-t-2xl border border-slate-200 bg-white p-5 shadow-2xl sm:rounded-2xl">
        <h2 className="text-lg font-semibold text-slate-900">{initial ? 'Editar socio' : 'Agregar socio'}</h2>
        <p className="mt-1 text-sm text-slate-600">Estos datos llenan las plantillas de los documentos (acto constitutivo, declaraciones juradas…).</p>
        <div className="mt-3 grid gap-3 sm:grid-cols-2">
          {error ? <div className="sm:col-span-2"><Alert variant="error">{error}</Alert></div> : null}
          <div className="sm:col-span-2">
            <label htmlFor="pt-name" className={LABEL}>Nombre completo</label>
            <input id="pt-name" className={FIELD} value={p.name} maxLength={150} onChange={set('name')} autoFocus />
          </div>
          <div>
            <label htmlFor="pt-doc" className={LABEL}>DNI o documento</label>
            <input id="pt-doc" className={`${FIELD} font-mono`} value={p.document} maxLength={20} onChange={set('document')} />
          </div>
          <div>
            <label htmlFor="pt-nat" className={LABEL}>Nacionalidad</label>
            <input id="pt-nat" className={FIELD} value={p.nationality} maxLength={40} onChange={set('nationality')} />
          </div>
          <div>
            <label htmlFor="pt-occ" className={LABEL}>Ocupación</label>
            <input id="pt-occ" className={FIELD} value={p.occupation} maxLength={80} onChange={set('occupation')} />
          </div>
          <div>
            <label htmlFor="pt-civ" className={LABEL}>Estado civil</label>
            <select id="pt-civ" className={FIELD} value={p.civil_status} onChange={(e) => setP((x) => ({ ...x, civil_status: e.target.value, property_regime: e.target.value === 'casado' ? x.property_regime : '' }))}>
              <option value="">—</option>
              {docs.civil_statuses.map((c) => <option key={c.key} value={c.key}>{c.label}</option>)}
            </select>
          </div>
          <div className="sm:col-span-2">
            <label htmlFor="pt-addr" className={LABEL}>Domicilio</label>
            <input id="pt-addr" className={FIELD} value={p.address} maxLength={200} onChange={set('address')} />
          </div>
          {married ? (
            <div className="sm:col-span-2">
              <label htmlFor="pt-reg" className={LABEL}>Régimen patrimonial</label>
              <select id="pt-reg" className={FIELD} value={p.property_regime} onChange={set('property_regime')}>
                <option value="">—</option>
                {docs.regimes.map((c) => <option key={c.key} value={c.key}>{c.label}</option>)}
              </select>
            </div>
          ) : null}
          {withSpouse ? (
            <>
              <div>
                <label htmlFor="pt-sp" className={LABEL}>Nombre del cónyuge o conviviente</label>
                <input id="pt-sp" className={FIELD} value={p.spouse_name} maxLength={150} onChange={set('spouse_name')} />
              </div>
              <div>
                <label htmlFor="pt-spd" className={LABEL}>Documento del cónyuge</label>
                <input id="pt-spd" className={`${FIELD} font-mono`} value={p.spouse_document} maxLength={20} onChange={set('spouse_document')} />
              </div>
            </>
          ) : null}
          <div>
            <label htmlFor="pt-pct" className={LABEL}>Participación (%)</label>
            <input id="pt-pct" inputMode="decimal" className={FIELD} value={share} onChange={(e) => setShare(e.target.value)} />
          </div>
          <div>
            <label htmlFor="pt-kind" className={LABEL}>Tipo de aporte</label>
            <select id="pt-kind" className={FIELD} value={p.contribution_kind} onChange={set('contribution_kind')}>
              {docs.contribution_kinds.map((c) => <option key={c.key} value={c.key}>{c.label}</option>)}
            </select>
          </div>
          <div>
            <label htmlFor="pt-amt" className={LABEL}>Monto del aporte (S/)</label>
            <input id="pt-amt" inputMode="decimal" className={FIELD} value={amount} onChange={(e) => setAmount(e.target.value)} />
          </div>
          <label className="flex items-center gap-2 self-end pb-2 text-sm text-slate-700">
            <input type="checkbox" checked={p.is_manager} onChange={(e) => setP((x) => ({ ...x, is_manager: e.target.checked }))} />
            Será el gerente general
          </label>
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

/** Pestaña «Socios y documentos» de la ficha: socios, objeto social, checklist, generación de documentos y carpeta de adjuntos. */
const IncorporationDocsPanel = ({ file, canManage, onChanged }: { file: IncorporationFileDetail; canManage: boolean; onChanged: () => void }) => {
  const [docs, setDocs] = useState<DocsDetail | null>(null);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const [purpose, setPurpose] = useState('');
  const [partnerDlg, setPartnerDlg] = useState<{ partner: Partner | null } | null>(null);
  const [voidDlg, setVoidDlg] = useState<{ id: number; name: string } | null>(null);
  const [problems, setProblems] = useState<{ key: string; label: string; list: string[] } | null>(null);
  const [kind, setKind] = useState('');
  const fileInput = useRef<HTMLInputElement>(null);
  const editable = canManage && file.status !== 'anulado';
  // Objeto social, documentos de plantilla y checklist son de la constitución; una modificación solo usa socios y carpeta.
  const isMod = file.kind === 'modificacion';

  const apply = (d: DocsDetail) => {
    setDocs(d);
    setPurpose(d.corporate_purpose);
  };

  const load = useCallback(async () => {
    try {
      apply(await api.get(file.id));
      setError('');
    } catch (err) {
      setError(extractApiErrorMessage(err, 'No se pudieron cargar los documentos del expediente.'));
    }
  }, [file.id]);

  useEffect(() => {
    void load();
  }, [load]);

  const run = async (action: () => Promise<DocsDetail>, ok?: string) => {
    setBusy(true);
    try {
      apply(await action());
      onChanged();
      if (ok) void notify.success(ok);
    } catch (err) {
      void notify.error('No se pudo guardar', extractApiErrorMessage(err, 'Revise su conexión e intente de nuevo.'));
    } finally {
      setBusy(false);
    }
  };

  const savePurpose = async () => {
    setBusy(true);
    try {
      await incorporationService.update(file.id, { version: file.row_version, fields: { corporate_purpose: purpose } });
      await load();
      onChanged();
      void notify.success('Objeto social guardado');
    } catch (err) {
      if (err instanceof IncorporationConflict) {
        onChanged();
        void notify.warning('El expediente cambió', err.message);
      } else {
        void notify.error('No se pudo guardar', extractApiErrorMessage(err, 'Revise su conexión e intente de nuevo.'));
      }
    } finally {
      setBusy(false);
    }
  };

  const generate = async (key: string, label: string, force: boolean) => {
    setBusy(true);
    try {
      const id = await api.generate(file.id, key, force);
      setProblems(null);
      await load();
      onChanged();
      const g = (await api.get(file.id)).generated.find((x) => x.id === id);
      if (g) saveBlobAs(await api.generatedBlob(file.id, id), `${g.name.replace(/[\\/:*?"<>|]+/g, '-')}`);
      void notify.success('Documento generado');
    } catch (err) {
      if (err instanceof DocProblemsError) setProblems({ key, label, list: err.problems });
      else void notify.error('No se pudo generar', extractApiErrorMessage(err, 'Revise su conexión e intente de nuevo.'));
    } finally {
      setBusy(false);
    }
  };

  const download = async (get: () => Promise<Blob>, name: string) => {
    try {
      saveBlobAs(await get(), name);
    } catch (err) {
      void notify.error('No se pudo descargar', extractApiErrorMessage(err, 'Intente de nuevo.'));
    }
  };

  if (error && !docs) return <Alert variant="error">{error}</Alert>;
  if (!docs) {
    return (
      <p className="text-sm text-slate-500">
        <i className="fas fa-spinner fa-spin mr-2" aria-hidden />
        Cargando…
      </p>
    );
  }

  const pctSum = docs.partners.reduce((a, p) => a + p.share_percent, 0);
  const contribSum = docs.partners.reduce((a, p) => a + p.contribution_amount, 0);
  const pctOk = docs.partners.length === 0 || Math.abs(pctSum - 100) < 0.01;
  const contribOk = file.capital == null || docs.partners.length === 0 || Math.abs(contribSum - file.capital) < 0.01;
  const checked = docs.checklist.filter((c) => c.checked).length;
  const groups = ['inicio', 'notaria', 'registros'].filter((g) => docs.checklist.some((c) => c.group === g));
  const purposeWords = purpose.trim() ? purpose.trim().split(/\s+/).length : 0;
  const purposeDirty = purpose.trim() !== docs.corporate_purpose.trim();

  return (
    <div className="grid gap-3 lg:grid-cols-3">
      <div className="space-y-3 lg:col-span-2">
        <section className={CARD} aria-label="Socios">
          <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
            <h2 className={TITLE}>Socios</h2>
            {editable ? <Button variant="secondary" onClick={() => setPartnerDlg({ partner: null })}><i className="fas fa-user-plus mr-1.5" aria-hidden />Agregar socio</Button> : null}
          </div>
          {docs.partners.length === 0 ? (
            <p className="text-sm text-slate-500">Todavía no hay socios. Regístrelos para que las plantillas salgan completas.</p>
          ) : (
            <>
              <ul className="divide-y divide-slate-100 text-sm">
                {docs.partners.map((p, i) => (
                  <li key={p.id} className="flex flex-wrap items-center justify-between gap-2 py-2">
                    <span>
                      <span className="font-medium text-slate-800">{i + 1}. {p.name}</span>
                      {p.is_manager ? <span className="ml-2 rounded-full bg-primary-100 px-2 py-0.5 text-[11px] font-semibold text-primary-800">Gerente</span> : null}
                      <span className="block text-xs text-slate-500">
                        {p.document ? <span className="font-mono">{p.document}</span> : 'Sin documento'} · {p.share_percent.toFixed(2)} % · aporte {p.contribution_amount > 0 ? formatMoneyPen(p.contribution_amount) : '—'}
                        {p.civil_status ? ` · ${docs.civil_statuses.find((c) => c.key === p.civil_status)?.label ?? p.civil_status}` : ''}
                      </span>
                    </span>
                    {editable ? (
                      <span className="flex gap-3 text-xs font-medium">
                        <button type="button" className="text-primary-700 hover:underline" onClick={() => setPartnerDlg({ partner: p })}>Editar</button>
                        <button
                          type="button"
                          className="text-red-700 hover:underline"
                          onClick={async () => {
                            if (await notify.confirm({ title: 'Retirar socio', message: `¿Retirar a ${p.name}? Quedará en el historial del expediente.`, confirmLabel: 'Retirar', danger: true })) {
                              void run(() => api.removePartner(file.id, p.id), 'Socio retirado');
                            }
                          }}
                        >
                          Retirar
                        </button>
                      </span>
                    ) : null}
                  </li>
                ))}
              </ul>
              <p className={`mt-2 text-xs ${pctOk && contribOk ? 'text-slate-500' : 'text-amber-700'}`}>
                Participación {pctSum.toFixed(2)} % {pctOk ? '' : '(debe sumar 100 %)'} · aportes {formatMoneyPen(contribSum)}
                {file.capital != null ? ` de un capital de ${formatMoneyPen(file.capital)}${contribOk ? '' : ' (no coinciden)'}` : ''}
              </p>
            </>
          )}
        </section>

        {isMod ? null : (
        <section className={CARD} aria-label="Objeto social">
          <div className="mb-2 flex items-center justify-between">
            <h2 className={TITLE}>Objeto social</h2>
            <span className={`text-xs ${purposeWords > 1000 ? 'font-semibold text-red-700' : 'text-slate-500'}`}>{purposeWords} / 1 000 palabras</span>
          </div>
          <textarea className={FIELD} rows={5} value={purpose} disabled={!editable || busy} onChange={(e) => setPurpose(e.target.value)} placeholder="Texto aprobado por el gerente, con el nombre de la sociedad en el encabezado." />
          {editable ? (
            <div className="mt-2 flex justify-end gap-2">
              <Button variant="secondary" disabled={!purposeDirty || busy} onClick={() => setPurpose(docs.corporate_purpose)}>Descartar</Button>
              <Button disabled={!purposeDirty || busy || purposeWords > 1000} onClick={() => void savePurpose()}>Guardar objeto social</Button>
            </div>
          ) : null}
        </section>
        )}

        {file.society_type === 'SACS' ? <IncorporationCertificatesPanel fileId={file.id} canManage={editable} onChanged={onChanged} /> : null}

        {isMod ? null : (
        <section className={CARD} aria-label="Generar documentos">
          <h2 className={`${TITLE} mb-1`}>Generar documentos</h2>
          <p className="mb-2 text-xs text-slate-500">Se llenan con los datos del expediente usando la plantilla Word vigente de este tipo de sociedad.</p>
          {problems ? (
            <div className="mb-3">
              <Alert variant="warning">
                <strong>Antes de generar «{problems.label}»:</strong>
                <ul className="mt-1 list-disc pl-5">
                  {problems.list.map((p) => <li key={p}>{p}</li>)}
                </ul>
                <div className="mt-2 flex flex-wrap gap-2">
                  <Button variant="secondary" disabled={busy} onClick={() => setProblems(null)}>Voy a corregirlo</Button>
                  <Button variant="secondary" disabled={busy} onClick={() => void generate(problems.key, problems.label, true)}>Generar de todos modos</Button>
                </div>
              </Alert>
            </div>
          ) : null}
          <ul className="divide-y divide-slate-100 text-sm">
            {docs.available.map((d) => (
              <li key={d.key} className="flex flex-wrap items-center justify-between gap-2 py-2">
                <span className="text-slate-800">
                  <span className="mr-2 font-mono text-xs text-slate-400">{d.number}</span>
                  {d.label}
                  {!d.available ? <span className="ml-2 text-xs text-slate-400">· sin plantilla para este tipo de sociedad</span> : <span className="ml-2 text-xs text-slate-400">· plantilla v{d.version}</span>}
                </span>
                {editable || canManage ? (
                  <Button variant="secondary" disabled={!d.available || busy || file.status === 'anulado'} onClick={() => void generate(d.key, d.label, false)}>
                    <i className="fas fa-file-word mr-1.5" aria-hidden />
                    Generar
                  </Button>
                ) : null}
              </li>
            ))}
          </ul>
          {docs.generated.length > 0 ? (
            <div className="mt-3 border-t border-slate-100 pt-3">
              <h3 className="mb-1 text-xs font-semibold uppercase tracking-wide text-slate-500">Documentos generados</h3>
              <ul className="divide-y divide-slate-100 text-sm">
                {docs.generated.map((g) => (
                  <li key={g.id} className="flex flex-wrap items-center justify-between gap-2 py-1.5">
                    <span>
                      <button type="button" className="text-left font-medium text-primary-700 hover:underline" onClick={() => void download(() => api.generatedBlob(file.id, g.id), g.name)}>{g.name}</button>
                      {g.forced ? <span className="ml-2 rounded-full bg-amber-100 px-2 py-0.5 text-[11px] font-semibold text-amber-800">con avisos</span> : null}
                    </span>
                    <span className="flex flex-wrap items-center gap-2 text-xs text-slate-500">
                      {docs.pdf_available ? (
                        <button type="button" className="font-semibold text-primary-700 hover:underline" onClick={() => void download(() => api.generatedPdfBlob(file.id, g.id), g.name.replace(/\.docx$/i, '') + '.pdf')}>PDF</button>
                      ) : null}
                      plantilla v{g.version} · {g.generated_by} · {formatDateTime(g.created_at)}
                    </span>
                  </li>
                ))}
              </ul>
            </div>
          ) : null}
        </section>
        )}

        <section className={CARD} aria-label="Carpeta de archivos">
          <h2 className={`${TITLE} mb-2`}>Carpeta de archivos</h2>
          {editable ? (
            <div className="mb-3 flex flex-wrap items-end gap-2">
              <div>
                <label htmlFor="at-kind" className={LABEL}>Tipo de documento</label>
                <select id="at-kind" className={FIELD} value={kind} onChange={(e) => setKind(e.target.value)}>
                  <option value="">Elija…</option>
                  {docs.attachment_kinds.map((k) => <option key={k.key} value={k.key}>{k.label}</option>)}
                </select>
              </div>
              <div>
                <label htmlFor="at-file" className={LABEL}>Archivo (PDF, imagen o Word, hasta 15 MB)</label>
                <input
                  id="at-file"
                  ref={fileInput}
                  type="file"
                  accept=".pdf,.png,.jpg,.jpeg,.webp,.doc,.docx"
                  className="block w-full text-sm text-slate-600 file:mr-3 file:rounded-lg file:border-0 file:bg-slate-100 file:px-3 file:py-2 file:text-sm file:font-medium"
                  onChange={(e) => {
                    const f = e.target.files?.[0];
                    if (!f) return;
                    if (!kind) {
                      void notify.warning('Elija el tipo de documento', 'Indique qué documento es antes de subir el archivo.');
                      e.target.value = '';
                      return;
                    }
                    void run(() => api.addAttachment(file.id, kind, f), 'Archivo guardado').finally(() => {
                      if (fileInput.current) fileInput.current.value = '';
                    });
                  }}
                  disabled={busy}
                />
              </div>
            </div>
          ) : null}
          {docs.attachments.length === 0 ? (
            <p className="text-sm text-slate-500">Todavía no hay archivos: DNI de los socios, partida registral, anotación de inscripción, ficha RUC…</p>
          ) : (
            <ul className="divide-y divide-slate-100 text-sm">
              {docs.attachments.map((a) => (
                <li key={a.id} className="flex flex-wrap items-center justify-between gap-2 py-1.5">
                  <span>
                    <span className={a.voided_at ? 'text-slate-400 line-through' : ''}>
                      <button type="button" className="text-left font-medium text-primary-700 hover:underline" onClick={() => void download(() => api.attachmentBlob(file.id, a.id), a.name)}>{a.name}</button>
                      <span className="ml-2 text-xs text-slate-500">{a.kind_label} · {fmtSize(a.size)}</span>
                    </span>
                    {a.voided_at ? <span className="ml-2 text-xs italic text-red-700">Retirado: {a.void_reason}</span> : null}
                  </span>
                  <span className="flex items-center gap-3 text-xs text-slate-500">
                    {a.uploaded_by} · {formatDateTime(a.created_at)}
                    {editable && !a.voided_at ? <button type="button" className="font-medium text-red-700 hover:underline" onClick={() => setVoidDlg({ id: a.id, name: a.name })}>Retirar</button> : null}
                  </span>
                </li>
              ))}
            </ul>
          )}
        </section>
      </div>

      {isMod ? null : (
      <div className="space-y-3">
        <section className={CARD} aria-label="Checklist del expediente">
          <div className="mb-2 flex items-center justify-between">
            <h2 className={TITLE}>Checklist</h2>
            <span className={`text-xs font-semibold ${checked === docs.checklist.length ? 'text-emerald-700' : 'text-slate-500'}`}>{checked} de {docs.checklist.length}</span>
          </div>
          {groups.map((g) => (
            <div key={g} className="mb-2">
              <h3 className="mb-1 text-[11px] font-semibold uppercase tracking-wide text-slate-400">{GROUP_LABEL[g]}</h3>
              <ul className="space-y-1">
                {docs.checklist.filter((c) => c.group === g).map((c) => (
                  <li key={c.key}>
                    <label className="flex cursor-pointer items-start gap-2 text-sm text-slate-800">
                      <input type="checkbox" className="mt-1" checked={c.checked} disabled={!editable || busy} onChange={(e) => void run(() => api.setCheck(file.id, c.key, e.target.checked))} />
                      <span>
                        {c.title}
                        {c.description ? <span className="block text-xs text-slate-500">{c.description}</span> : null}
                        {c.checked && c.checked_at ? <span className="block text-xs text-emerald-700">{c.checked_by} · {formatDateTime(c.checked_at)}</span> : null}
                      </span>
                    </label>
                  </li>
                ))}
              </ul>
            </div>
          ))}
        </section>
      </div>
      )}

      {partnerDlg ? (
        <PartnerDialog
          docs={docs}
          initial={partnerDlg.partner}
          onCancel={() => setPartnerDlg(null)}
          onSave={async (body) => {
            apply(await api.savePartner(file.id, partnerDlg.partner?.id ?? null, body));
            setPartnerDlg(null);
            onChanged();
            void notify.success(partnerDlg.partner ? 'Socio actualizado' : 'Socio agregado');
          }}
        />
      ) : null}
      {voidDlg ? (
        <ReasonDialog
          title={`Retirar «${voidDlg.name}»`}
          hint="El archivo no se borra: queda tachado, con su motivo, en la carpeta del expediente."
          onCancel={() => setVoidDlg(null)}
          onConfirm={async (reason) => {
            apply(await api.voidAttachment(file.id, voidDlg.id, reason));
            setVoidDlg(null);
            onChanged();
            void notify.success('Archivo retirado');
          }}
        />
      ) : null}
    </div>
  );
};

export default IncorporationDocsPanel;
