import { useEffect, useMemo, useState } from 'react';
import { Link } from 'react-router-dom';
import Pagination from '../../components/Pagination';
import Alert from '../../components/ui/Alert';
import Button from '../../components/ui/Button';
import PageHeading from '../../components/ui/PageHeading';
import {
  incorporationImportService as api,
  incorporationService,
  type ImportColumn,
  type ImportResult,
  type IncorporationPlan,
  type Responsible,
} from '../../services/incorporation';
import { extractApiErrorMessage } from '../../utils/apiError';
import { notify } from '../../utils/notify';

const FIELD = 'rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-primary-400 focus:outline-none focus:ring-2 focus:ring-primary-500/30';
const LABEL = 'mb-1 block text-xs font-semibold uppercase tracking-wide text-slate-500';
const CARD = 'rounded-2xl border border-slate-200 bg-white p-4 shadow-sm';
const TH = 'py-2 pr-3 text-xs font-semibold uppercase tracking-wide text-slate-500';

/** Convierte lo copiado de Excel (celdas separadas por tab, filas por salto de línea) en filas de celdas. */
function parsePaste(text: string): string[][] {
  return text
    .replace(/\r/g, '')
    .split('\n')
    .map((line) => line.split('\t').map((c) => c.trim().replace(/^"|"$/g, '')))
    .filter((cells, i, all) => !(i === all.length - 1 && cells.every((c) => c === '')));
}

/**
 * Carga inicial del corte: se pegan desde el Excel las filas de los expedientes que siguen en curso (un plan a la vez),
 * se revisan y, si todas están bien, se crean conservando su número.
 */
export default function IncorporationImportPage() {
  const [plans, setPlans] = useState<IncorporationPlan[]>([]);
  const [people, setPeople] = useState<Responsible[]>([]);
  const [plan, setPlan] = useState('');
  const [responsible, setResponsible] = useState(0);
  const [cols, setCols] = useState<ImportColumn[]>([]);
  const [text, setText] = useState('');
  const [result, setResult] = useState<ImportResult | null>(null);
  const [done, setDone] = useState(false);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const [page, setPage] = useState(1);
  const [perPage, setPerPage] = useState(20);

  useEffect(() => {
    void (async () => {
      try {
        const [ps, rs] = await Promise.all([incorporationService.plans(true), incorporationService.responsibles()]);
        const usable = ps.filter((p) => p.kind !== 'modificacion');
        setPlans(usable);
        setPeople(rs);
        if (usable[0]) setPlan(usable[0].code);
      } catch (err) {
        setError(extractApiErrorMessage(err, 'No se pudieron cargar los planes'));
      }
    })();
  }, []);

  useEffect(() => {
    if (!plan) return;
    setResult(null);
    setDone(false);
    void api
      .columns(plan)
      .then(setCols)
      .catch((err) => setError(extractApiErrorMessage(err, 'No se pudieron cargar las columnas')));
  }, [plan]);

  const rows = useMemo(() => parsePaste(text), [text]);
  const header = useMemo(() => cols.map((c) => c.name).join('\t'), [cols]);
  const pageRows = (result?.rows ?? []).slice((page - 1) * perPage, page * perPage);
  const allValid = !!result && result.total > 0 && result.valid === result.total && !done;

  const run = async (validateOnly: boolean) => {
    if (!responsible) {
      notify.warning('Elija el responsable', 'Todos los expedientes cargados quedarán a su nombre; después se puede cambiar uno por uno.');
      return;
    }
    if (rows.length === 0) {
      notify.warning('No hay filas', 'Pegue las filas copiadas del Excel.');
      return;
    }
    setBusy(true);
    setError('');
    try {
      const r = await api.run({ plan_code: plan, responsible_id: responsible, validate_only: validateOnly, rows });
      setResult(r);
      setPage(1);
      if (!validateOnly) {
        setDone(true);
        const failed = r.rows.filter((x) => x.errors.length > 0).length;
        if (failed === 0) notify.success(`${r.created} expedientes cargados`);
        else notify.warning(`${r.created} cargados, ${failed} con problemas`, 'Revise la lista: los que fallaron se pueden cargar de nuevo después de corregirlos.');
      } else if (r.valid === r.total) {
        notify.success('Todo en orden', `${r.total} filas listas para cargar.`);
      } else {
        notify.warning('Hay filas con problemas', `${r.total - r.valid} de ${r.total} necesitan corrección.`);
      }
    } catch (err) {
      setError(extractApiErrorMessage(err, 'No se pudo revisar la carga'));
    } finally {
      setBusy(false);
    }
  };

  const confirmLoad = async () => {
    const ok = await notify.confirm({
      title: `¿Cargar ${result?.total} expedientes?`,
      message: 'Se crean en curso con los números que vienen del Excel. Después se corrigen desde la grilla, una fila a la vez.',
      confirmLabel: 'Cargar expedientes',
    });
    if (ok) await run(false);
  };

  return (
    <div className="space-y-4">
      <div>
        <Link to="/administracion/constitucion-empresas" className="text-xs font-semibold text-primary-700 hover:underline">
          ← Administración · Constitución de empresas
        </Link>
        <PageHeading hint="El día del corte, pegue aquí desde el Excel los expedientes que siguen en curso. Solo en curso: los terminados quedan en el Excel. Un plan a la vez.">
          Carga inicial
        </PageHeading>
      </div>

      {error ? <Alert variant="error">{error}</Alert> : null}

      <div className={`${CARD} grid gap-3 md:grid-cols-2`}>
        <div>
          <label className={LABEL} htmlFor="imp-plan">Plan</label>
          <select id="imp-plan" className={`w-full ${FIELD}`} value={plan} onChange={(e) => setPlan(e.target.value)}>
            {plans.map((p) => (
              <option key={p.code} value={p.code}>{p.code} · {p.name}</option>
            ))}
          </select>
        </div>
        <div>
          <label className={LABEL} htmlFor="imp-resp">Responsable de los expedientes</label>
          <select id="imp-resp" className={`w-full ${FIELD}`} value={responsible} onChange={(e) => setResponsible(Number(e.target.value))}>
            <option value={0}>Elija…</option>
            {people.map((p) => (
              <option key={p.id} value={p.id}>{p.name}</option>
            ))}
          </select>
        </div>
      </div>

      <div className={CARD}>
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h2 className="text-sm font-bold text-slate-800">Orden de las columnas</h2>
          <Button
            type="button"
            variant="secondary"
            onClick={() => {
              void navigator.clipboard.writeText(header).then(() => notify.success('Encabezados copiados', 'Péguelos en una hoja nueva para acomodar sus columnas en este orden.'));
            }}
          >
            Copiar encabezados
          </Button>
        </div>
        <p className="mt-1 text-xs text-slate-500">
          Acomode en el Excel las columnas en este orden (puede dejar celdas vacías), copie solo las filas y péguelas abajo. Las fechas van como dd/mm/aaaa.
        </p>
        <ol className="mt-2 flex flex-wrap gap-1.5">
          {cols.map((c, i) => (
            <li key={c.key} title={[c.hint, c.options?.join(' · ')].filter(Boolean).join(' — ')} className={`rounded-full border px-2 py-0.5 text-xs ${c.fixed ? 'border-primary-200 bg-primary-50 text-primary-800' : 'border-slate-200 bg-slate-50 text-slate-700'}`}>
              <span className="font-semibold">{i + 1}.</span> {c.name}
            </li>
          ))}
        </ol>
      </div>

      <div className={CARD}>
        <label className={LABEL} htmlFor="imp-text">Filas copiadas del Excel</label>
        <textarea
          id="imp-text"
          className={`h-40 w-full font-mono text-xs ${FIELD}`}
          placeholder="Pegue aquí (Ctrl+V). Una fila de Excel por línea, sin encabezados."
          value={text}
          onChange={(e) => {
            setText(e.target.value);
            setResult(null);
            setDone(false);
          }}
        />
        <div className="mt-2 flex flex-wrap items-center gap-2">
          <Button type="button" onClick={() => void run(true)} disabled={busy || rows.length === 0}>
            {busy ? 'Revisando…' : 'Revisar'}
          </Button>
          <span className="text-xs text-slate-500">{rows.length} filas pegadas</span>
        </div>
      </div>

      {result ? (
        <div className={CARD}>
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h2 className="text-sm font-bold text-slate-800">
              {done ? 'Resultado de la carga' : 'Revisión'} · {result.valid} de {result.total} en orden
              {done ? ` · ${result.created} cargados` : ''}
            </h2>
            {allValid ? (
              <Button type="button" onClick={() => void confirmLoad()} disabled={busy}>
                Cargar {result.total} expedientes
              </Button>
            ) : null}
            {done && result.created > 0 ? (
              <Link to="/administracion/constitucion-empresas" className="text-sm font-semibold text-primary-700 hover:underline">
                Ver expedientes
              </Link>
            ) : null}
          </div>
          <div className="mt-2 overflow-x-auto">
            <table className="w-full text-left text-sm">
              <thead>
                <tr className="border-b border-slate-200">
                  <th className={TH}>Fila</th>
                  <th className={TH}>Razón social</th>
                  <th className={TH}>Estado</th>
                </tr>
              </thead>
              <tbody>
                {pageRows.map((r) => (
                  <tr key={r.line} className="border-b border-slate-100 align-top">
                    <td className="py-2 pr-3 text-slate-500">{r.line}</td>
                    <td className="py-2 pr-3 font-medium text-slate-800">{r.label}</td>
                    <td className="py-2 pr-3">
                      {r.errors.length === 0 ? (
                        <span className="rounded-full bg-emerald-50 px-2 py-0.5 text-xs font-semibold text-emerald-700">{r.created ? `Cargado como ${r.created}` : 'En orden'}</span>
                      ) : (
                        <ul className="list-disc space-y-0.5 pl-4 text-xs text-red-700">
                          {r.errors.map((e, i) => (
                            <li key={i}>{e}</li>
                          ))}
                        </ul>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <Pagination
            page={page}
            perPage={perPage}
            total={result.rows.length}
            onPageChange={setPage}
            onPerPageChange={(n) => {
              setPerPage(n);
              setPage(1);
            }}
          />
        </div>
      ) : null}
    </div>
  );
}
