import { useCallback, useEffect, useRef, useState } from 'react';
import Alert from '../../components/ui/Alert';
import PageHeading from '../../components/ui/PageHeading';
import { P } from '../../rbac/codes';
import { auth } from '../../services/auth';
import { incorporationDocsService as api, type TemplatesDetail } from '../../services/incorporation';
import { saveBlobAs } from '../../services/sire';
import { extractApiErrorMessage } from '../../utils/apiError';
import { formatDateTime } from '../../utils/format';
import { notify } from '../../utils/notify';

const FIELD = 'w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-primary-400 focus:outline-none focus:ring-2 focus:ring-primary-500/30';
const LABEL = 'mb-1 block text-xs font-semibold uppercase tracking-wide text-slate-500';
const CARD = 'rounded-2xl border border-slate-200 bg-white p-4 shadow-sm';

const GROUP_LABEL: Record<string, string> = { expediente: 'Expediente', solicitante: 'Solicitante', socio: 'Por socio (repite la línea o fila)', aportes: 'Aportes' };

const fmtSize = (n: number) => (n >= 1048576 ? `${(n / 1048576).toFixed(1)} MB` : `${Math.max(1, Math.round(n / 1024))} KB`);

/** Plantillas Word de los documentos de constitución: una por documento y tipo de sociedad, con versiones. */
const IncorporationTemplatesPage = () => {
  const canUpload = auth.hasPermission(P.incorporationCatalog);
  const [d, setD] = useState<TemplatesDetail | null>(null);
  const [error, setError] = useState('');
  const [docKey, setDocKey] = useState('');
  const [society, setSociety] = useState('');
  const [notes, setNotes] = useState('');
  const [busy, setBusy] = useState(false);
  const [warnings, setWarnings] = useState<string[]>([]);
  const fileInput = useRef<HTMLInputElement>(null);

  const load = useCallback(async () => {
    try {
      setD(await api.templates());
      setError('');
    } catch (err) {
      setError(extractApiErrorMessage(err, 'No se pudieron cargar las plantillas.'));
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  const download = async (get: () => Promise<Blob>, name: string) => {
    try {
      saveBlobAs(await get(), name);
    } catch (err) {
      void notify.error('No se pudo descargar', extractApiErrorMessage(err, 'Intente de nuevo.'));
    }
  };

  const upload = async (f: File) => {
    if (!docKey) {
      void notify.warning('Elija el documento', 'Indique a qué documento corresponde la plantilla.');
      if (fileInput.current) fileInput.current.value = '';
      return;
    }
    setBusy(true);
    try {
      const w = await api.uploadTemplate({ doc_key: docKey, society_type: society, notes: notes.trim(), file: f });
      setWarnings(w);
      setNotes('');
      await load();
      void notify.success('Plantilla subida');
    } catch (err) {
      void notify.error('No se pudo subir', extractApiErrorMessage(err, 'Revise el archivo e intente de nuevo.'));
    } finally {
      setBusy(false);
      if (fileInput.current) fileInput.current.value = '';
    }
  };

  if (error && !d) return <Alert variant="error">{error}</Alert>;
  if (!d) {
    return (
      <p className="text-sm text-slate-500">
        <i className="fas fa-spinner fa-spin mr-2" aria-hidden />
        Cargando…
      </p>
    );
  }
  const docLabel = (k: string) => d.docs.find((x) => x.key === k)?.label ?? k;
  const socLabel = (k: string) => d.society_types.find((x) => x.key === k)?.label ?? (k || 'Todos los tipos');
  const groups = ['expediente', 'solicitante', 'socio', 'aportes'].filter((g) => d.variables.some((v) => v.group === g));

  return (
    <div className="space-y-3">
      <div>
        <p className="text-xs font-semibold uppercase tracking-wider text-primary-700/90">Administración · Constitución de empresas</p>
        <PageHeading hint="Suba el Word del estudio con marcas {{variable}} donde van los datos. Al generar un documento se usa la versión más reciente; las anteriores se conservan.">
          Plantillas de documentos
        </PageHeading>
      </div>

      {canUpload ? (
        <section className={CARD} aria-label="Subir plantilla">
          <h2 className="mb-2 text-sm font-semibold text-slate-800">Subir una versión</h2>
          <div className="grid gap-3 sm:grid-cols-3">
            <div>
              <label htmlFor="tp-doc" className={LABEL}>Documento</label>
              <select id="tp-doc" className={FIELD} value={docKey} onChange={(e) => setDocKey(e.target.value)}>
                <option value="">Elija…</option>
                {d.docs.map((x) => <option key={x.key} value={x.key}>{x.number}. {x.label}</option>)}
              </select>
            </div>
            <div>
              <label htmlFor="tp-soc" className={LABEL}>Tipo de sociedad</label>
              <select id="tp-soc" className={FIELD} value={society} onChange={(e) => setSociety(e.target.value)}>
                {d.society_types.map((x) => <option key={x.key} value={x.key}>{x.label}</option>)}
              </select>
            </div>
            <div>
              <label htmlFor="tp-notes" className={LABEL}>Qué cambió (opcional)</label>
              <input id="tp-notes" className={FIELD} value={notes} maxLength={200} onChange={(e) => setNotes(e.target.value)} />
            </div>
            <div className="sm:col-span-3">
              <label htmlFor="tp-file" className={LABEL}>Archivo Word (.docx, hasta 5 MB)</label>
              <input
                id="tp-file"
                ref={fileInput}
                type="file"
                accept=".docx"
                disabled={busy}
                className="block w-full text-sm text-slate-600 file:mr-3 file:rounded-lg file:border-0 file:bg-slate-100 file:px-3 file:py-2 file:text-sm file:font-medium"
                onChange={(e) => {
                  const f = e.target.files?.[0];
                  if (f) void upload(f);
                }}
              />
            </div>
          </div>
          {warnings.length > 0 ? (
            <div className="mt-3">
              <Alert variant="warning">
                La plantilla se guardó, pero estas marcas no existen y saldrán vacías o darán aviso al generar: <strong>{warnings.join(', ')}</strong>
              </Alert>
            </div>
          ) : null}
        </section>
      ) : (
        <Alert variant="info">Solo puede ver y descargar las plantillas. Para subir versiones necesita el permiso de catálogo.</Alert>
      )}

      <section className={CARD} aria-label="Plantillas vigentes">
        <h2 className="mb-2 text-sm font-semibold text-slate-800">Plantillas</h2>
        {d.templates.length === 0 ? (
          <p className="text-sm text-slate-500">Todavía no hay plantillas. Descargue el modelo de ejemplo de cada documento, reemplace su texto por el del estudio y súbalo.</p>
        ) : (
          <ul className="divide-y divide-slate-100 text-sm">
            {d.templates.map((t) => (
              <li key={t.id} className="py-2">
                <p className="font-medium text-slate-800">{docLabel(t.doc_key)} <span className="font-normal text-slate-500">· {socLabel(t.society_type)}</span></p>
                <ul className="mt-1 space-y-0.5">
                  {t.versions.map((v, i) => (
                    <li key={v.id} className="flex flex-wrap items-center justify-between gap-2 text-xs text-slate-600">
                      <span>
                        <button type="button" className="font-medium text-primary-700 hover:underline" onClick={() => void download(() => api.templateBlob(v.id), v.file_name)}>
                          v{v.version} · {v.file_name}
                        </button>
                        {i === 0 ? <span className="ml-2 rounded-full bg-emerald-100 px-2 py-0.5 text-[11px] font-semibold text-emerald-800">vigente</span> : null}
                        {v.notes ? <span className="ml-2 text-slate-500">{v.notes}</span> : null}
                      </span>
                      <span className="text-slate-400">{fmtSize(v.size)} · {v.uploaded_by} · {formatDateTime(v.created_at)}</span>
                    </li>
                  ))}
                </ul>
              </li>
            ))}
          </ul>
        )}
      </section>

      <div className="grid gap-3 lg:grid-cols-2">
        <section className={CARD} aria-label="Modelos de ejemplo">
          <h2 className="mb-1 text-sm font-semibold text-slate-800">Modelos de ejemplo</h2>
          <p className="mb-2 text-xs text-slate-500">Archivos mínimos para ver cómo se escriben las marcas. No contienen texto legal: use los formatos del estudio.</p>
          <ul className="space-y-1 text-sm">
            {d.docs.map((x) => (
              <li key={x.key}>
                <button type="button" className="text-primary-700 hover:underline" onClick={() => void download(() => api.sampleBlob(x.key), `Modelo - ${x.label}.docx`)}>
                  <i className="fas fa-file-word mr-1.5" aria-hidden />
                  {x.number}. {x.label}
                </button>
              </li>
            ))}
          </ul>
        </section>
        <section className={CARD} aria-label="Marcas disponibles">
          <h2 className="mb-1 text-sm font-semibold text-slate-800">Marcas disponibles</h2>
          <p className="mb-2 text-xs text-slate-500">Escríbalas entre dobles llaves, por ejemplo {'{{razon_social}}'}. Las de «por socio» repiten el párrafo o la fila de tabla una vez por cada socio.</p>
          {groups.map((g) => (
            <div key={g} className="mb-2">
              <h3 className="text-[11px] font-semibold uppercase tracking-wide text-slate-400">{GROUP_LABEL[g]}</h3>
              <ul className="text-xs text-slate-700">
                {d.variables.filter((v) => v.group === g).map((v) => (
                  <li key={v.key} className="flex flex-wrap gap-x-2 py-0.5">
                    <code className="rounded bg-slate-100 px-1 font-mono">{`{{${v.key}}}`}</code>
                    <span>{v.label}</span>
                    {v.example ? <span className="text-slate-400">ej. {v.example}</span> : null}
                  </li>
                ))}
              </ul>
            </div>
          ))}
        </section>
      </div>
    </div>
  );
};

export default IncorporationTemplatesPage;
