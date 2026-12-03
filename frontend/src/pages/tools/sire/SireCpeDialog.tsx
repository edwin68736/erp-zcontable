import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import Button from '../../../components/ui/Button';
import {
  CPE_KINDS,
  cpeFileName,
  cpeLineKey,
  cpeNumber,
  cpeTipoLabel,
  formatSirePeriod,
  saveBlobAs,
  sireCpeService,
  type SireApiError,
  type SireCpeKind,
  type SireCpeLine,
  type SireCpeStartResult,
  type SireDownloadItem,
} from '../../../services/sire';
import { notify } from '../../../utils/notify';
import { SireErrorBox } from './SireShared';

import { CPE_BATCH, CPE_STATE_FILTERS, CPE_ZIP_PART, batchOf, chunk, countPending, failedLines, filterLines, cpeName, fmtCpeTotal, isPending, lineProgress, nextPending, progressLabel, type CpeStateFilter } from './sireCpeSelect';

const POLL_MS = 3000;

/** Casillas PDF / XML / CDR: se puede bajar todo junto o cada archivo por separado. */
export function CpeKindPicker({ value, onChange, disabled }: { value: SireCpeKind[]; onChange: (v: SireCpeKind[]) => void; disabled?: boolean }) {
  const toggle = (k: SireCpeKind) => onChange(value.includes(k) ? value.filter((x) => x !== k) : CPE_KINDS.map((c) => c.value).filter((x) => x === k || value.includes(x)));
  return (
    <div className="flex flex-wrap items-center gap-x-5 gap-y-1.5" role="group" aria-label="Archivos a descargar">
      {CPE_KINDS.map((k) => (
        <label key={k.value} className="inline-flex cursor-pointer items-center gap-1.5 text-sm text-slate-700" title={k.hint}>
          <input type="checkbox" className="h-4 w-4 accent-blue-900" checked={value.includes(k.value)} disabled={disabled} onChange={() => toggle(k.value)} />
          {k.label}
        </label>
      ))}
    </div>
  );
}

const HAS: Record<SireCpeKind, (l: SireCpeLine) => boolean> = { pdf: (l) => l.has_pdf, xml: (l) => l.has_xml, cdr: (l) => l.has_cdr };

/** Estado de un archivo de un comprobante: bajado, descargando, sin archivo (SUNAT no lo entrega), con error temporal o aún no pedido. */
function fileState(l: SireCpeLine, k: SireCpeKind): 'ok' | 'running' | 'fail' | 'temp' | 'idle' {
  if (HAS[k](l)) return 'ok';
  const wanted = (l.want ?? '').split(',').includes(k);
  if (l.status === 'en_proceso' && wanted) return 'running';
  if (l.status === 'sin_cpe' && wanted) return 'fail';
  if (l.status === 'error' && wanted) return 'temp';
  return 'idle';
}

/**
 * «Descarga de CPE (Módulo SIRE)»: se abre desde una consulta del historial. Muestra los comprobantes de esa propuesta,
 * los formatos a bajar (PDF, XML, CDR; todos o cada uno por separado) y el estado de cada archivo mientras se descargan.
 * Lo que ya se bajó se ve marcado y solo se pide lo que falta.
 */
export default function SireCpeDialog({
  companyId,
  ruc,
  download,
  onClose,
  onStarted,
}: {
  companyId: number;
  ruc: string;
  download: SireDownloadItem;
  onClose: () => void;
  onStarted: (r: SireCpeStartResult) => void;
}) {
  const [lines, setLines] = useState<SireCpeLine[]>([]);
  const [skipped, setSkipped] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<SireApiError | null>(null);
  const [picked, setPicked] = useState<Set<string>>(new Set());
  const [kinds, setKinds] = useState<SireCpeKind[]>(CPE_KINDS.map((k) => k.value));
  // Mientras la persona no toque la selección, se marcan solos los siguientes pendientes (al abrir, al cambiar los formatos y al terminar una tanda).
  const touched = useRef(false);
  const [sending, setSending] = useState(false);
  const [fileBusy, setFileBusy] = useState('');
  const [cancelling, setCancelling] = useState(false);
  // Filtros de la lista: buscan en toda la propuesta (RUC, serie, número, razón social) y por estado.
  const [query, setQuery] = useState('');
  const [stateFilter, setStateFilter] = useState<CpeStateFilter>('todos');

  useEffect(() => {
    const onKey = (ev: KeyboardEvent) => {
      if (ev.key === 'Escape') onClose();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [onClose]);

  const load = useCallback(
    async (quiet: boolean) => {
      if (!quiet) setLoading(true);
      try {
        const r = await sireCpeService.propuesta(companyId, download.id);
        setLines(r.lines);
        setSkipped(r.skipped);
        setError(null);
      } catch (e) {
        if (!quiet) setLines([]);
        setError(e as SireApiError);
      } finally {
        if (!quiet) setLoading(false);
      }
    },
    [companyId, download.id],
  );
  useEffect(() => {
    void load(false);
  }, [load]);

  // Mientras algo se esté descargando, el estado de cada archivo se refresca solo.
  const running = lines.some((l) => l.status === 'en_proceso');
  useEffect(() => {
    if (!running) return;
    const t = window.setInterval(() => void load(true), POLL_MS);
    return () => window.clearInterval(t);
  }, [running, load]);

  useEffect(() => {
    if (loading || running || touched.current) return;
    setPicked(new Set(nextPending(lines, kinds)));
  }, [loading, running, lines, kinds]);

  const pending = useMemo(() => countPending(lines, kinds), [lines, kinds]);
  const failed = useMemo(() => failedLines(lines), [lines]);
  const isPicked = (l: SireCpeLine) => picked.has(cpeLineKey(l));
  const pickedCount = useMemo(() => lines.reduce((n, l) => n + (picked.has(cpeLineKey(l)) ? 1 : 0), 0), [lines, picked]);
  const choose = (keys: string[]) => {
    touched.current = true;
    setPicked(new Set(keys));
  };
  const visible = useMemo(() => filterLines(lines, kinds, query, stateFilter), [lines, kinds, query, stateFilter]);
  const filtering = query.trim() !== '' || stateFilter !== 'todos';
  // De lo que se ve, lo que se puede marcar: lo que aún no está completo ni se está descargando.
  const markable = useMemo(() => visible.filter((l) => l.status !== 'en_proceso' && lineProgress(l, kinds) !== 'completo').map(cpeLineKey), [visible, kinds]);
  const allMarkablePicked = markable.length > 0 && markable.every((k) => picked.has(k));
  const toggleAll = () => {
    if (!filtering) return pickedCount > 0 ? choose([]) : choose(nextPending(lines, kinds));
    // Con un filtro activo, la casilla de la cabecera marca o desmarca lo que se ve.
    const next = new Set(picked);
    markable.forEach((k) => (allMarkablePicked ? next.delete(k) : next.add(k)));
    choose(Array.from(next));
  };
  const toggleOne = (l: SireCpeLine) => {
    const next = new Set(picked);
    const k = cpeLineKey(l);
    if (next.has(k)) next.delete(k);
    else next.add(k);
    choose(Array.from(next));
  };
  // Lo marcado puede pasar de la tanda («todos los pendientes»): se manda una tanda y el resto queda para «los siguientes».
  const overBatch = Math.max(0, pickedCount - CPE_BATCH);

  const start = async () => {
    setSending(true);
    setError(null);
    try {
      const keys = batchOf(lines, picked);
      const r = await sireCpeService.startFromDownload(companyId, download.id, { keys, kinds });
      // Al terminar la tanda se vuelven a marcar solos los siguientes pendientes.
      touched.current = false;
      onStarted(r);
      if (r.items.every((i) => i.status !== 'en_proceso')) void notify.success('Ya estaban descargados', 'Todos los archivos elegidos ya están guardados.');
      await load(true);
    } catch (e) {
      setError(e as SireApiError);
    } finally {
      setSending(false);
    }
  };

  const saveFile = async (l: SireCpeLine, k: SireCpeKind) => {
    if (!l.id) return;
    setFileBusy(`${l.id}:${k}`);
    try {
      saveBlobAs(await sireCpeService.fileBlob(companyId, l.id, k), cpeFileName(l, k));
    } catch (e) {
      setError(e as SireApiError);
    } finally {
      setFileBusy('');
    }
  };

  // Cancela la descarga en curso: lo ya bajado se conserva y lo que no llegó a bajar vuelve a quedar pendiente.
  const cancel = async () => {
    const ok = await notify.confirm({
      icon: 'warning',
      title: '¿Cancelar la descarga?',
      message: 'Se detiene en cuanto SUNAT termine de entregar el archivo que está pidiendo. Lo que ya se bajó se conserva y el resto queda pendiente.',
      confirmLabel: 'Cancelar descarga',
      cancelLabel: 'Seguir descargando',
    });
    if (!ok) return;
    setCancelling(true);
    try {
      await sireCpeService.cancel(companyId);
      touched.current = false;
      await load(true);
    } catch (e) {
      setCancelling(false);
      setError(e as SireApiError);
    }
  };
  useEffect(() => {
    if (!running) setCancelling(false);
  }, [running]);

  // El ZIP y los archivos sueltos se arman con lo que se ve: con un filtro activo, solo esos comprobantes.
  const zipSource = filtering ? visible : lines;
  const hasAnyFile = (l: SireCpeLine) => l.has_pdf || l.has_xml || l.has_cdr;
  const doneIds = useMemo(() => zipSource.filter((l) => l.id && hasAnyFile(l)).map((l) => l.id as number), [zipSource]);
  const countOf = (k: SireCpeKind) => zipSource.filter((l) => l.id && HAS[k](l)).length;
  /** ZIP con los formatos marcados o, si se indica `only`, solo con ese formato (PDF, XML o CDR). */
  const saveZip = async (only?: SireCpeKind) => {
    setFileBusy(only ? `zip:${only}` : 'zip');
    try {
      // Con muchos comprobantes se baja por partes: un ZIP cada CPE_ZIP_PART. Los que no se pudieron bajar van en el resumen.csv
      // de la última parte, para ver qué falta y por qué.
      const withFile = zipSource.filter((l) => l.id && (only ? HAS[only](l) : hasAnyFile(l))).map((l) => l.id as number);
      const parts = chunk(withFile, CPE_ZIP_PART);
      const rest = zipSource.filter((l) => l.id && !withFile.includes(l.id as number)).map((l) => l.id as number);
      if (parts.length > 0) parts[parts.length - 1] = [...parts[parts.length - 1], ...rest];
      for (let i = 0; i < parts.length; i++) {
        const suffix = parts.length > 1 ? `-parte${i + 1}de${parts.length}` : '';
        const what = only ? only.toUpperCase() : 'comprobantes';
        saveBlobAs(await sireCpeService.zipBlob(companyId, parts[i], only ? [only] : kinds), `${ruc}-${download.period}-${what}${suffix}.zip`);
      }
    } catch (e) {
      setError(e as SireApiError);
    } finally {
      setFileBusy('');
    }
  };

  const canStart = pickedCount > 0 && kinds.length > 0 && !sending && !running;

  return createPortal(
    <div
      className="fixed inset-0 z-dialog flex items-center justify-center bg-slate-900/50 p-3 sm:p-4"
      onMouseDown={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <div role="dialog" aria-modal="true" aria-labelledby="cpe-dialog-title" className="notify-pop flex max-h-[90dvh] w-full max-w-5xl flex-col overflow-hidden rounded-xl bg-white shadow-2xl">
        <div className="relative px-5 pb-2 pt-5 text-center">
          <h2 id="cpe-dialog-title" className="m-0 text-xl font-bold text-slate-800">
            Descarga de CPE (Módulo SIRE)
          </h2>
          <p className="m-0 mt-1 text-xs text-slate-500">
            {download.libro === 'compras' ? 'Compras' : 'Ventas'} · {formatSirePeriod(download.period)}
          </p>
          <button type="button" onClick={onClose} className="absolute right-3 top-3 inline-flex h-8 w-8 items-center justify-center rounded-full text-slate-400 hover:bg-slate-100 hover:text-slate-600" aria-label="Cerrar">
            <i className="fas fa-times" aria-hidden />
          </button>
        </div>

        <div className="px-5 pb-3">
          <p className="m-0 mb-1.5 text-sm font-semibold text-slate-700">Formatos a descargar:</p>
          <div className="rounded-lg border border-slate-200 bg-slate-50 px-4 py-2.5">
            <CpeKindPicker value={kinds} onChange={setKinds} disabled={sending || running} />
          </div>
        </div>

        {!loading && lines.length > 0 ? (
          <div className="flex flex-wrap items-center gap-2 px-5 pb-2">
            <div className="relative min-w-[14rem] flex-1">
              <i className="fas fa-search pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-xs text-slate-400" aria-hidden />
              <input
                type="search"
                value={query}
                onChange={(e) => setQuery(e.target.value)}
                placeholder="Buscar por RUC, serie, número (F001-123) o razón social…"
                aria-label="Buscar en la lista de comprobantes"
                className="w-full rounded-lg border border-slate-300 py-1.5 pl-8 pr-3 text-sm outline-none focus:ring-2 focus:ring-primary-500"
              />
            </div>
            <select
              value={stateFilter}
              onChange={(e) => setStateFilter(e.target.value as CpeStateFilter)}
              aria-label="Filtrar por estado"
              className="rounded-lg border border-slate-300 px-2.5 py-1.5 text-sm outline-none focus:ring-2 focus:ring-primary-500"
            >
              {CPE_STATE_FILTERS.map((f) => (
                <option key={f.value} value={f.value}>
                  {f.label}
                </option>
              ))}
            </select>
            {filtering ? (
              <>
                <span className="text-xs text-slate-500" role="status">
                  {visible.length} de {lines.length}
                </span>
                <button
                  type="button"
                  disabled={running || markable.length === 0}
                  onClick={() => choose(markable)}
                  className="rounded-lg border border-slate-300 bg-white px-2.5 py-1 text-xs font-medium text-slate-700 hover:bg-slate-50 disabled:opacity-50"
                  title="Marca solo los comprobantes que se ven (los que aún no están completos); lo que estaba marcado antes se quita"
                >
                  Marcar los que se ven ({markable.length})
                </button>
                <button
                  type="button"
                  onClick={() => {
                    setQuery('');
                    setStateFilter('todos');
                  }}
                  className="text-xs font-medium text-primary-700 hover:underline"
                >
                  Quitar filtros
                </button>
              </>
            ) : null}
          </div>
        ) : null}

        <div className="min-h-[8rem] flex-1 overflow-auto px-5">
          {error ? (
            <div className="mb-2">
              <SireErrorBox error={error} />
            </div>
          ) : null}
          {loading ? (
            <p className="py-10 text-center text-sm text-slate-500" role="status">
              <i className="fas fa-spinner fa-spin mr-2" aria-hidden />
              Leyendo la propuesta…
            </p>
          ) : lines.length === 0 ? (
            <p className="py-10 text-center text-sm text-slate-500">La propuesta no tiene comprobantes descargables.</p>
          ) : (
            <>
            <div className="mb-2 flex flex-wrap items-center gap-2 text-xs">
              <span className="font-semibold text-slate-700">
                {pickedCount} marcado{pickedCount === 1 ? '' : 's'} de {lines.length} · {pending} pendiente{pending === 1 ? '' : 's'}
              </span>
              <span className="text-slate-400">· cada tanda baja hasta {CPE_BATCH}</span>
              {failed.temporary.length > 0 ? (
                <span className="rounded-full bg-amber-50 px-2 py-0.5 font-medium text-amber-700" title="SUNAT falló de forma temporal con estos comprobantes: se vuelven a pedir en «Siguientes pendientes»">
                  {failed.temporary.length} con error temporal
                </span>
              ) : null}
              {failed.absent.length > 0 ? (
                <span className="rounded-full bg-red-50 px-2 py-0.5 font-medium text-red-700" title="SUNAT respondió que no los tiene o falló varias veces: no se piden solos">
                  {failed.absent.length} que SUNAT no entrega
                </span>
              ) : null}
              <div className="ml-auto flex flex-wrap items-center gap-1.5">
                <button type="button" disabled={running || pending === 0} onClick={() => choose(nextPending(lines, kinds))} className="rounded-lg border border-slate-300 bg-white px-2.5 py-1 font-medium text-slate-700 hover:bg-slate-50 disabled:opacity-50" title={`Marca los siguientes ${CPE_BATCH} comprobantes que aún no se han descargado`}>
                  Siguientes {CPE_BATCH} pendientes
                </button>
                <button type="button" disabled={running || pending === 0} onClick={() => choose(lines.filter((l) => isPending(l, kinds)).map(cpeLineKey))} className="rounded-lg border border-slate-300 bg-white px-2.5 py-1 font-medium text-slate-700 hover:bg-slate-50 disabled:opacity-50" title="Marca todos los que aún no se han descargado (se bajan por tandas)">
                  Todos los pendientes
                </button>
                <button
                  type="button"
                  disabled={running || failed.temporary.length + failed.absent.length === 0}
                  onClick={() => choose([...failed.temporary, ...failed.absent].map(cpeLineKey))}
                  className="rounded-lg border border-slate-300 bg-white px-2.5 py-1 font-medium text-slate-700 hover:bg-slate-50 disabled:opacity-50"
                  title="Marca los que no se pudieron bajar para volver a intentarlo (también los que SUNAT dijo no entregar)"
                >
                  Reintentar fallidos ({failed.temporary.length + failed.absent.length})
                </button>
                <button type="button" disabled={running || pickedCount === 0} onClick={() => choose([])} className="rounded-lg border border-slate-300 bg-white px-2.5 py-1 font-medium text-slate-700 hover:bg-slate-50 disabled:opacity-50">
                  Limpiar
                </button>
              </div>
            </div>
            <table className="w-full overflow-hidden rounded-lg border border-slate-200 text-left text-sm">
              <thead className="sticky top-0 bg-slate-50">
                <tr className="text-xs text-slate-600">
                  <th className="w-8 px-3 py-2">
                    <input type="checkbox" className="h-4 w-4 accent-blue-900" checked={filtering ? allMarkablePicked : pickedCount > 0} onChange={toggleAll} aria-label={filtering ? 'Marcar o quitar la marca de los que se ven' : 'Marcar los siguientes pendientes o quitar la marca'} disabled={running} />
                  </th>
                  <th className="px-2 py-2 font-semibold">RUC</th>
                  <th className="px-2 py-2 font-semibold">Tipo</th>
                  <th className="px-2 py-2 font-semibold">Serie-Número</th>
                  <th className="px-2 py-2 font-semibold">Emisión</th>
                  <th className="px-2 py-2 text-right font-semibold">Total</th>
                  <th className="px-2 py-2 font-semibold">Descargado</th>
                  {CPE_KINDS.map((k) => (
                    <th key={k.value} className="w-16 px-2 py-2 text-center font-semibold">
                      <div>{k.label}</div>
                      <button
                        type="button"
                        onClick={() => void saveZip(k.value)}
                        disabled={running || countOf(k.value) === 0 || fileBusy !== ''}
                        title={`Bajar un ZIP solo con los ${k.label} de ${filtering ? 'lo que se ve' : 'todo lo descargado'} (${countOf(k.value)})`}
                        aria-label={`Bajar un ZIP solo con los ${k.label}`}
                        className="mt-0.5 inline-flex items-center gap-1 rounded px-1 text-2xs font-medium text-primary-700 hover:bg-primary-50 disabled:cursor-not-allowed disabled:text-slate-300 disabled:hover:bg-transparent"
                      >
                        <i className={`fas ${fileBusy === `zip:${k.value}` ? 'fa-spinner fa-spin' : 'fa-file-zipper'}`} aria-hidden />
                        {countOf(k.value)}
                      </button>
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {visible.length === 0 ? (
                  <tr>
                    <td colSpan={7 + CPE_KINDS.length} className="px-3 py-8 text-center text-sm text-slate-500">
                      Ningún comprobante coincide con lo buscado.
                    </td>
                  </tr>
                ) : null}
                {visible.map((l) => {
                  const key = cpeLineKey(l);
                  return (
                    <tr key={key} className="border-t border-slate-100">
                      <td className="px-3 py-1.5">
                        <input type="checkbox" className="h-4 w-4 accent-blue-900" checked={isPicked(l)} onChange={() => toggleOne(l)} disabled={running} aria-label={`Marcar ${cpeNumber(l)}`} />
                      </td>
                      <td className="px-2 py-1.5 text-slate-700">
                        {l.ruc}
                        {l.nombre ? <div className="max-w-[14rem] truncate text-xs text-slate-400">{cpeName(l.nombre)}</div> : null}
                      </td>
                      <td className="px-2 py-1.5 text-slate-600" title={cpeTipoLabel(l.tipo)}>
                        {Number(l.tipo)}
                      </td>
                      <td className="px-2 py-1.5 font-medium text-slate-800">{cpeNumber(l)}</td>
                      <td className="whitespace-nowrap px-2 py-1.5 text-slate-600">{l.fecha || '—'}</td>
                      <td className="whitespace-nowrap px-2 py-1.5 text-right tabular-nums text-slate-700">{fmtCpeTotal(l.total)}</td>
                      <td className="whitespace-nowrap px-2 py-1.5">
                        {(() => {
                          const pr = progressLabel(l, kinds);
                          const tone = { ok: 'bg-green-50 text-green-700', warn: 'bg-amber-50 text-amber-700', muted: 'bg-slate-100 text-slate-500', busy: 'bg-blue-50 text-blue-700', bad: 'bg-red-50 text-red-700' }[pr.tone];
                          return (
                            <>
                              <span className={`rounded-full px-2 py-0.5 text-xs font-medium ${tone}`} title={l.error_message || undefined}>
                                {pr.text}
                              </span>
                              {l.error_message && l.status !== 'en_proceso' ? (
                                <div className="mt-0.5 max-w-[15rem] truncate text-2xs text-slate-400" title={l.error_message}>
                                  {l.error_message}
                                </div>
                              ) : null}
                            </>
                          );
                        })()}
                      </td>
                      {CPE_KINDS.map((k) => {
                        const st = fileState(l, k.value);
                        return (
                          <td key={k.value} className="px-2 py-1.5 text-center">
                            {st === 'ok' ? (
                              <button
                                type="button"
                                onClick={() => void saveFile(l, k.value)}
                                disabled={fileBusy === `${l.id}:${k.value}`}
                                title={`Bajar solo el ${k.label} de ${cpeNumber(l)}`}
                                aria-label={`Bajar ${k.label} de ${cpeNumber(l)}`}
                                className="inline-flex h-7 w-7 items-center justify-center rounded-full text-green-600 hover:bg-green-50 hover:text-green-800"
                              >
                                <i className={`fas ${fileBusy === `${l.id}:${k.value}` ? 'fa-spinner fa-spin' : 'fa-download'}`} aria-hidden />
                              </button>
                            ) : st === 'running' ? (
                              <i className="fas fa-spinner fa-spin text-amber-500" title="Descargando…" aria-label="Descargando" />
                            ) : st === 'fail' ? (
                              <i className="fas fa-circle-xmark text-red-500" title={l.error_message || 'SUNAT no entregó este archivo'} aria-label="SUNAT no lo entrega" />
                            ) : st === 'temp' ? (
                              <i className="fas fa-triangle-exclamation text-amber-500" title={l.error_message || 'Error temporal de SUNAT: se puede reintentar'} aria-label="Error temporal" />
                            ) : (
                              <i className="fas fa-clock text-slate-400" title="Pendiente" aria-label="Pendiente" />
                            )}
                          </td>
                        );
                      })}
                    </tr>
                  );
                })}
              </tbody>
            </table>
            </>
          )}
          {skipped > 0 ? <p className="mt-2 text-xs text-slate-400">{skipped} filas de la propuesta no son comprobantes descargables (recibos, boletas por rango…).</p> : null}
        </div>

        {overBatch > 0 && !running ? (
          <p className="m-0 px-5 pb-1 text-center text-xs text-amber-700">
            Se descargarán {CPE_BATCH} ahora; los otros {overBatch} marcados quedan pendientes para la siguiente tanda.
          </p>
        ) : null}
        <div className="flex flex-wrap items-center justify-center gap-2 border-t border-slate-100 px-5 py-4">
          <Button disabled={!canStart} onClick={() => void start()}>
            <i className={`fas ${sending || running ? 'fa-spinner fa-spin' : 'fa-cloud-arrow-down'} mr-1.5`} aria-hidden />
            {running ? 'Descargando…' : pickedCount > CPE_BATCH ? `Iniciar descarga (${CPE_BATCH} de ${pickedCount})` : `Iniciar descarga${pickedCount > 0 ? ` (${pickedCount})` : ''}`}
          </Button>
          {running ? (
            <Button variant="secondary" disabled={cancelling} onClick={() => void cancel()} className="!border-red-300 !text-red-700 hover:!bg-red-50" title="Detiene la descarga; lo ya bajado se conserva">
              <i className={`fas ${cancelling ? 'fa-spinner fa-spin' : 'fa-ban'} mr-1.5`} aria-hidden />
              {cancelling ? 'Cancelando…' : 'Cancelar descarga'}
            </Button>
          ) : null}
          <Button
            variant="secondary"
            disabled={doneIds.length === 0 || running || fileBusy !== '' || kinds.length === 0}
            onClick={() => void saveZip()}
            title={`Un ZIP con los formatos marcados de ${filtering ? 'lo que se ve' : 'todo lo ya descargado'} (por partes de ${CPE_ZIP_PART} si son muchos)`}
          >
            <i className={`fas ${fileBusy === 'zip' ? 'fa-spinner fa-spin' : 'fa-file-zipper'} mr-1.5`} aria-hidden />
            Bajar ZIP{kinds.length < CPE_KINDS.length ? ` (solo ${kinds.map((k) => k.toUpperCase()).join(' + ')})` : ''}
            {filtering ? ' de lo que se ve' : ''}
          </Button>
          <Button variant="secondary" onClick={onClose}>
            <i className="fas fa-times mr-1.5" aria-hidden />
            Cerrar
          </Button>
        </div>
      </div>
    </div>,
    document.body,
  );
}
