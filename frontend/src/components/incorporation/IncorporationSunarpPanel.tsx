import { useCallback, useEffect, useState } from 'react';
import Alert from '../ui/Alert';
import Button from '../ui/Button';
import { incorporationDocsService as api, type IncorporationFileDetail, type SunarpDetail } from '../../services/incorporation';
import { extractApiErrorMessage } from '../../utils/apiError';
import { formatDateTime } from '../../utils/format';
import { notify } from '../../utils/notify';

const FIELD = 'w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-primary-400 focus:outline-none focus:ring-2 focus:ring-primary-500/30 disabled:bg-slate-50';
const LABEL = 'mb-1 block text-xs font-semibold uppercase tracking-wide text-slate-500';
const CARD = 'rounded-2xl border border-slate-200 bg-white p-4 shadow-sm';

const STATUS_BADGE: Record<string, string> = {
  OK: 'bg-emerald-100 text-emerald-800',
  OBSERVADO: 'bg-red-100 text-red-700',
  LIQUIDADO: 'bg-amber-100 text-amber-800',
  REINGRESADO: 'bg-sky-100 text-sky-800',
};

/** Pestaña «SUNARP»: seguimiento asistido del título. La persona consulta Síguelo Plus (con su captcha) y anota aquí el resultado. */
const IncorporationSunarpPanel = ({ file, canManage, onChanged }: { file: IncorporationFileDetail; canManage: boolean; onChanged: () => void }) => {
  const [d, setD] = useState<SunarpDetail | null>(null);
  const [error, setError] = useState('');
  const [result, setResult] = useState('');
  const [note, setNote] = useState('');
  const [updateStage, setUpdateStage] = useState(true);
  const [busy, setBusy] = useState(false);
  const editable = canManage && file.status !== 'anulado';

  const load = useCallback(async () => {
    try {
      setD(await api.sunarp(file.id));
      setError('');
    } catch (err) {
      setError(extractApiErrorMessage(err, 'No se pudo cargar el seguimiento de SUNARP.'));
    }
  }, [file.id]);

  useEffect(() => {
    void load();
  }, [load, file.row_version]);

  if (error && !d) return <Alert variant="error">{error}</Alert>;
  if (!d) {
    return (
      <p className="text-sm text-slate-500">
        <i className="fas fa-spinner fa-spin mr-2" aria-hidden />
        Cargando…
      </p>
    );
  }
  if (!d.enabled) {
    return <Alert variant="info">El seguimiento de SUNARP está disponible en los expedientes del plan con inscripción registral (SAC, SAC-S con título).</Alert>;
  }

  const picked = d.results.find((r) => r.key === result);

  const submit = async () => {
    if (!result) return void notify.warning('Elija el resultado', 'Indique qué muestra Síguelo Plus para este título.');
    setBusy(true);
    try {
      setD(await api.addSunarpQuery(file.id, { result, note: note.trim(), update_stage: updateStage && !!picked?.stage }));
      setResult('');
      setNote('');
      onChanged();
      void notify.success('Consulta registrada');
    } catch (err) {
      void notify.error('No se pudo registrar', extractApiErrorMessage(err, 'Revise su conexión e intente de nuevo.'));
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="grid gap-3 lg:grid-cols-3">
      <div className="space-y-3 lg:col-span-2">
        <section className={CARD} aria-label="Título en SUNARP">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div>
              <h2 className="text-sm font-semibold text-slate-800">Título en SUNARP</h2>
              <p className="mt-1 text-sm text-slate-700">
                {d.title_number ? <>N.º de título: <span className="font-mono font-semibold">{d.title_number}</span></> : 'Todavía no tiene n.º de título. Regístrelo en la etapa «Título» del trámite.'}
              </p>
            </div>
            <div className="flex items-center gap-2">
              {d.status ? <span className={`rounded-full px-3 py-1 text-xs font-semibold ${STATUS_BADGE[d.status] ?? 'bg-slate-100 text-slate-700'}`}>{d.status}</span> : null}
              <a href={d.siguelo_url} target="_blank" rel="noopener noreferrer" className="inline-flex items-center rounded-lg border border-slate-300 bg-white px-3 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50">
                <i className="fas fa-arrow-up-right-from-square mr-1.5" aria-hidden />
                Abrir Síguelo Plus
              </a>
            </div>
          </div>
          <p className="mt-2 text-xs text-slate-500">
            Síguelo Plus pide el código de la imagen en cada consulta, así que el ERP no puede consultarlo solo: abra el enlace, consulte el título y anote aquí lo que vea.
            {d.observations > 0 || d.reentries > 0 ? ` Observaciones: ${d.observations} · reingresos: ${d.reentries}.` : ''}
          </p>
        </section>

        {editable && d.title_number ? (
          <section className={CARD} aria-label="Registrar consulta">
            <h2 className="mb-2 text-sm font-semibold text-slate-800">Registrar consulta</h2>
            <div className="grid gap-3 sm:grid-cols-2">
              <div>
                <label htmlFor="sr-res" className={LABEL}>Resultado en Síguelo Plus</label>
                <select id="sr-res" className={FIELD} value={result} onChange={(e) => setResult(e.target.value)}>
                  <option value="">Elija…</option>
                  {d.results.map((r) => <option key={r.key} value={r.key}>{r.label}</option>)}
                </select>
              </div>
              <label className="flex items-center gap-2 self-end pb-2 text-sm text-slate-700">
                <input type="checkbox" checked={updateStage && !!picked?.stage} disabled={!picked?.stage} onChange={(e) => setUpdateStage(e.target.checked)} />
                {picked?.stage ? <>Actualizar la etapa «Aprobado RRPP» a <strong>{picked.stage}</strong></> : 'Este resultado no cambia la etapa'}
              </label>
              <div className="sm:col-span-2">
                <label htmlFor="sr-note" className={LABEL}>Nota (opcional)</label>
                <textarea id="sr-note" className={FIELD} rows={2} maxLength={500} value={note} onChange={(e) => setNote(e.target.value)} placeholder="Ej. Observado: falta firma del gerente en la solicitud" />
              </div>
            </div>
            <div className="mt-3 flex justify-end">
              <Button disabled={busy || !result} onClick={() => void submit()}>{busy ? 'Guardando…' : 'Registrar consulta'}</Button>
            </div>
          </section>
        ) : null}
      </div>

      <section className={CARD} aria-label="Consultas anteriores">
        <h2 className="mb-2 text-sm font-semibold text-slate-800">Consultas registradas</h2>
        {d.queries.length === 0 ? (
          <p className="text-sm text-slate-500">Todavía no se ha consultado este título.</p>
        ) : (
          <ol className="divide-y divide-slate-100 text-sm">
            {d.queries.map((q) => (
              <li key={q.id} className="py-2">
                <div className="flex items-baseline justify-between gap-2">
                  <span className="font-medium text-slate-800">{q.result_label}</span>
                  <span className="text-xs text-slate-500">{formatDateTime(q.queried_at)}</span>
                </div>
                {q.note ? <p className="text-xs text-slate-600">{q.note}</p> : null}
                <p className="text-xs text-slate-400">{q.queried_by} · título {q.title_number}</p>
              </li>
            ))}
          </ol>
        )}
      </section>
    </div>
  );
};

export default IncorporationSunarpPanel;
