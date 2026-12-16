import { useCallback, useEffect, useRef, useState } from 'react';
import { Link, useParams, useSearchParams } from 'react-router-dom';
import Button from '../../../components/ui/Button';
import PageHeading from '../../../components/ui/PageHeading';
import { companyAccessCredentialsService, type CompanyAccessCredentialRow } from '../../../services/companyAccessCredentials';
import { sunatBuzonService, type BuzonApiError, type BuzonDetail, type BuzonFilters, type BuzonSync } from '../../../services/sunatBuzon';
import { Card, Spinner } from '../sire/SireShared';
import { INPUT_CLS, SELECT_CLS } from '../sire/sireUi';
import { ETIQUETA_BADGE, buzonBadge, fmtDateTime, timeAgo } from './buzonUi';
import Alert from '../../../components/ui/Alert';
import { notify } from '../../../utils/notify';
import SunatAccessModal from '../../../components/finance/SunatAccessModal';
import { SUNAT_TARGETS, type SunatAccessTarget } from '../../../utils/sunatSol';
import { emitBuzonUpdated } from '../../../utils/buzonUnread';
import LongTaskPanel from '../../../components/LongTaskPanel';
import { failTask, finishTask, startTask, taskKey } from '../../../utils/longTasks';
import { useTask, useTaskSettled } from '../../../utils/useLongTasks';

const PER_PAGE = 25;

/** Resultado de una notificación en el control diario. «Leída tarde» no cuenta: ese día quedó sin leer. */
const RESULTADO = {
  leida_en_dia: { label: 'Leída en su día', cls: 'bg-emerald-100 text-emerald-800' },
  leida_tarde: { label: 'Leída tarde', cls: 'bg-red-100 text-red-800' },
  sin_leer: { label: 'Sin leer', cls: 'bg-red-100 text-red-800' },
  del_dia: { label: 'Por leer hoy', cls: 'bg-orange-50 text-orange-800 ring-1 ring-orange-300' },
} as const;

function BuzonError({ error }: { error: BuzonApiError }) {
  const [detail, setDetail] = useState(false);
  const fixCreds = error.code === 'credenciales_rechazadas' || error.code === 'sin_clave';
  return (
    <div role="alert" className="rounded-xl border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-800">
      <p className="font-medium">{error.message}</p>
      <div className="mt-2 flex flex-wrap items-center gap-3 text-xs">
        {fixCreds ? (
          <Link to="/finance/claves-sol" className="font-semibold text-red-900 underline">
            Ir a Claves SOL
          </Link>
        ) : null}
        {error.detail ? (
          <button type="button" onClick={() => setDetail((v) => !v)} className="text-red-700 underline">
            {detail ? 'Ocultar detalle técnico' : 'Ver detalle técnico'}
          </button>
        ) : null}
      </div>
      {detail && error.detail ? <p className="mt-2 break-words rounded-md bg-white/70 px-2 py-1.5 font-mono text-2xs text-slate-700">{error.detail}</p> : null}
    </div>
  );
}

type ViewProps = {
  companyId: number;
  /** Filtros con los que abre: 2 = notificaciones (lo que se trabaja), 1 = mensajes, 0 = todo. */
  initialTipo?: 0 | 1 | 2;
  initialNoLeidas?: boolean;
  /** A dónde lleva la flecha de «volver a la lista»: cada módulo vuelve a su propia lista. */
  backTo?: string;
  /** Ruta de esta pantalla en su módulo (sin el id de empresa); la usa el indicador de tareas para volver aquí. */
  basePath?: string;
};

/**
 * Buzón de una empresa: lo ya guardado de la última sincronización; «Sincronizar» entra a SUNAT con la clave de la
 * empresa y actualiza el buzón (una empresa a la vez). Es el cuerpo común: cada módulo (Herramientas, Asistente,
 * Supervisores) tiene su propia página con su propia ruta que lo usa.
 */
export const BuzonCompanyView = ({ companyId, initialTipo = 2, initialNoLeidas = false, backTo = '/tools/notificaciones-sunat', basePath = '/tools/notificaciones-sunat' }: ViewProps) => {
  const [company, setCompany] = useState<CompanyAccessCredentialRow | null>(null);
  const [companyError, setCompanyError] = useState('');
  const [detail, setDetail] = useState<BuzonDetail | null>(null);
  const [loading, setLoading] = useState(true);
  const [listError, setListError] = useState<BuzonApiError | null>(null);
  // La sincronización con SUNAT la sigue el registro global (utils/longTasks): sobrevive a un cambio de pantalla.
  const task = useTask(taskKey('buzon', companyId));
  const syncing = task?.status === 'running';
  const ownTask = useRef<number | null>(null);
  const [syncError, setSyncError] = useState<BuzonApiError | null>(null);
  const [filters, setFilters] = useState<BuzonFilters>(() => ({
    tipo: initialTipo,
    no_leidas: initialNoLeidas,
    page: 1,
    per_page: PER_PAGE,
  }));
  // «Ingresar a SUNAT»: la persona lee ahí sus notificaciones (eso las marca como leídas en SUNAT) y luego actualiza aquí.
  const [sunatTarget, setSunatTarget] = useState<SunatAccessTarget | null>(null);
  const [visitedSunat, setVisitedSunat] = useState(false);
  const [qInput, setQInput] = useState('');

  useEffect(() => {
    if (!Number.isFinite(companyId) || companyId <= 0) return;
    let alive = true;
    companyAccessCredentialsService
      .get(companyId)
      .then((r) => {
        if (alive) setCompany(r);
      })
      .catch(() => {
        if (alive) setCompanyError('No se pudo cargar la empresa (¿no está en su alcance?).');
      });
    return () => {
      alive = false;
    };
  }, [companyId]);

  const load = useCallback(async () => {
    setLoading(true);
    setListError(null);
    try {
      setDetail(await sunatBuzonService.get(companyId, filters));
    } catch (e) {
      setListError(e as BuzonApiError);
    } finally {
      setLoading(false);
    }
  }, [companyId, filters]);

  useEffect(() => {
    if (!Number.isFinite(companyId) || companyId <= 0) return;
    void load();
  }, [companyId, load]);

  const state: BuzonSync | null = detail?.state ?? null;
  const hasKey = company?.sol_configurado ?? false;
  const blocked = !!state?.blocked;
  const otherRunning = !!detail && detail.running !== 0 && detail.running !== companyId;

  const sync = async () => {
    setSyncError(null);
    const t = startTask({
      tool: 'buzon',
      toolLabel: 'Buzón SOL',
      companyId,
      companyName: company?.business_name || `Empresa ${companyId}`,
      detail: 'Sincronización del buzón',
      href: `${basePath}/${companyId}`,
    });
    ownTask.current = t.id;
    try {
      const st = await sunatBuzonService.sync(companyId);
      finishTask(t.id, {
        summary: st.nuevos > 0 ? `${st.nuevos} ${st.nuevos === 1 ? 'novedad' : 'novedades'} en el buzón` : 'Buzón sincronizado, sin novedades',
      });
      setFilters((f) => ({ ...f, page: 1 }));
      setVisitedSunat(false);
      await load();
      emitBuzonUpdated();
    } catch (e) {
      failTask(t.id, e);
      setSyncError(e as BuzonApiError);
      await load();
    }
  };

  // Salió de la pantalla durante la sincronización y volvió: lo sincronizado ya está guardado en el servidor.
  useTaskSettled(taskKey('buzon', companyId), ownTask, (done) => {
    if (done.status === 'error') setSyncError({ message: done.errorMessage ?? 'SUNAT no respondió. Intente de nuevo.' } as BuzonApiError);
    else void notify.success('Buzón sincronizado');
    setFilters((f) => ({ ...f, page: 1 }));
    void load();
  });

  const setFilter = (patch: Partial<BuzonFilters>) => setFilters((f) => ({ ...f, ...patch, page: 1 }));

  if (!Number.isFinite(companyId) || companyId <= 0) {
    return <p className="pt-4 text-sm text-red-700">Empresa no válida.</p>;
  }

  const badge = company ? buzonBadge(company, state ?? undefined) : null;
  const total = detail?.messages.total ?? 0;
  const pages = Math.max(1, Math.ceil(total / PER_PAGE));
  const page = filters.page ?? 1;
  const neverSynced = !!detail && !state?.last_success_at;

  return (
    <div className="space-y-3">
      <div>
        <div className="flex flex-wrap items-center gap-x-3 gap-y-0.5">
          <Link to={backTo} title="Volver a la lista" aria-label="Volver a la lista" className="inline-flex h-8 w-8 shrink-0 items-center justify-center rounded-full border border-slate-200 bg-white text-slate-500 transition-colors hover:bg-slate-50 hover:text-primary-700">
            <i className="fas fa-arrow-left text-xs" aria-hidden />
          </Link>
          <PageHeading>{company?.business_name || 'Notificaciones SUNAT'}</PageHeading>
          <p className="text-sm font-medium text-slate-500">{company ? `RUC ${company.ruc} · Cod ${company.code}` : companyError || 'Cargando empresa…'}</p>
        </div>
      </div>

      {companyError ? <Alert variant="error">{companyError}</Alert> : null}

      {visitedSunat && !syncing ? (
        <Alert variant="info">
          Cuando termine de leer sus notificaciones en SUNAT, pulse <strong>Actualizar lo leído</strong> para que aquí queden como leídas. Al actualizar, el sistema entra a SUNAT con la clave de la empresa y cierra su sesión en SUNAT: hágalo al terminar.
        </Alert>
      ) : null}

      {company ? (
        <div className="flex flex-wrap items-center gap-x-6 gap-y-3 rounded-xl border border-slate-200 bg-white p-4 shadow-sm">
          <div>
            <span className="block text-[10px] font-semibold uppercase text-slate-400">Estado</span>
            {badge ? <span className={`rounded-full px-2 py-0.5 text-xs font-medium ${badge.className}`}>{badge.label}</span> : null}
          </div>
          <div>
            <span className="block text-[10px] font-semibold uppercase text-slate-400">Última sincronización</span>
            <span className="text-sm font-medium text-slate-800" title={fmtDateTime(state?.last_success_at)}>
              {state?.last_success_at ? timeAgo(state.last_success_at) : 'nunca'}
            </span>
            {state?.last_success_at ? <span className="ml-1 text-xs text-slate-500">({state.source === 'nocturna' ? 'nocturna' : state.source === 'programada' ? 'programada' : 'manual'})</span> : null}
          </div>
          {[
            ['Notificaciones', state?.notificaciones],
            ['Mensajes', state?.mensajes],
            ['Notif. sin leer', state?.notif_no_leidas],
            ['Sin leer de hoy', detail?.hoy?.sin_leer],
            ['Urgentes sin leer', state?.urgentes],
            ['Nuevas', state?.nuevos],
          ].map(([label, v]) => (
            <div key={label as string}>
              <span className="block text-[10px] font-semibold uppercase text-slate-400">{label}</span>
              <span className="text-sm font-bold text-slate-800">{state?.last_success_at ? (v as number) : '—'}</span>
            </div>
          ))}
          <div className="ml-auto flex flex-wrap items-center gap-2">
            {(['sunat', 'sunafil'] as const).map((target) => {
              const { label, image, imageWidth } = SUNAT_TARGETS[target];
              return (
                <button
                  key={target}
                  type="button"
                  disabled={!hasKey}
                  onClick={() => {
                    setSunatTarget(target);
                    if (target === 'sunat') setVisitedSunat(true);
                  }}
                  title={
                    !hasKey
                      ? 'La empresa no tiene clave SOL'
                      : target === 'sunat'
                        ? 'Entrar a SUNAT con la clave de la empresa para leer sus notificaciones'
                        : 'Entrar a SUNAFIL (casilla electrónica) con la clave SOL de la empresa'
                  }
                  aria-label={`Ingresar a ${label}`}
                  className="inline-flex shrink-0 rounded-full bg-white ring-1 ring-slate-200 transition hover:shadow-sm hover:brightness-95 focus:outline-none focus-visible:ring-2 focus-visible:ring-blue-400 disabled:cursor-not-allowed disabled:opacity-40 disabled:grayscale disabled:hover:shadow-none disabled:hover:brightness-100"
                >
                  <img src={image} width={imageWidth} height={96} alt="" aria-hidden draggable={false} className="h-8 w-auto max-w-none shrink-0 select-none" />
                </button>
              );
            })}
            <Button disabled={syncing || !hasKey || blocked || otherRunning} onClick={() => void sync()} title={!hasKey ? 'La empresa no tiene clave SOL' : 'Leer de nuevo el buzón en SUNAT y ver qué quedó leído'}>
              <i className={`fas ${syncing ? 'fa-spinner fa-spin' : 'fa-rotate'} mr-1.5`} aria-hidden />
              {syncing ? 'Sincronizando…' : visitedSunat ? 'Actualizar lo leído' : 'Sincronizar'}
            </Button>
          </div>
        </div>
      ) : null}

      {company && !hasKey ? (
        <Alert variant="warning">
          <strong>Sin clave:</strong> la empresa no tiene usuario o clave SOL cargados, así que no se puede sincronizar. Complételos en{' '}
          <Link to="/finance/claves-sol" className="font-semibold underline">
            Claves SOL
          </Link>{' '}
          (botón Editar).
        </Alert>
      ) : null}
      {blocked ? (
        <BuzonError
          error={{
            message: state?.error_message || 'SUNAT rechazó el usuario o la clave SOL de esta empresa. Corríjalos en Claves SOL (Editar) para volver a sincronizar.',
            code: 'credenciales_rechazadas',
          }}
        />
      ) : null}
      {otherRunning ? (
        <Alert variant="info">
          Se está sincronizando otra empresa. Espere a que termine para sincronizar esta.
        </Alert>
      ) : null}
      <LongTaskPanel task={task} title="Sincronizando el buzón con SUNAT" hint="Entra a SOL con la clave de la empresa y lee el buzón. Puede seguir usando el sistema." />
      {syncError ? <BuzonError error={syncError} /> : null}
      {!syncError && !blocked && state?.status === 'error' && state.error_message ? (
        <Alert variant="warning">
          El último intento ({timeAgo(state.last_attempt_at)}) falló: {state.error_message}
        </Alert>
      ) : null}
      {hasKey && !syncing ? (
        <p className="text-xs text-slate-500">
          Al sincronizar se inicia sesión en SUNAT con la clave de esta empresa. Si alguien tiene esta empresa abierta en SUNAT en este momento, esa sesión se cerrará.
        </p>
      ) : null}

      {detail && !neverSynced ? (
        <Card
          title="Buzón guardado"
          subtitle="Es lo que había en SUNAT al sincronizar. Una notificación solo figura como leída cuando una sincronización la ve leída en SUNAT; aquí no se marca nada."
        >
          <div className="mb-3 flex flex-wrap items-end gap-3">
            <div className="inline-flex overflow-hidden rounded-lg border border-slate-300" role="group" aria-label="Tipo">
              {(
                [
                  [0, 'Todo'],
                  [2, 'Notificaciones'],
                  [1, 'Mensajes'],
                ] as const
              ).map(([v, label]) => (
                <button
                  key={v}
                  type="button"
                  aria-pressed={(filters.tipo ?? 0) === v}
                  onClick={() => setFilter({ tipo: v })}
                  className={`px-3 py-1.5 text-sm font-semibold ${(filters.tipo ?? 0) === v ? 'bg-blue-900 text-white' : 'bg-white text-slate-700 hover:bg-slate-50'}`}
                >
                  {label}
                </button>
              ))}
            </div>
            <label className="text-xs text-slate-600">
              <span className="mb-0.5 block">Etiqueta</span>
              <select value={filters.etiqueta ?? ''} onChange={(e) => setFilter({ etiqueta: e.target.value })} className={`${SELECT_CLS} !py-1.5`}>
                <option value="">Todas</option>
                {Object.entries(detail.etiquetas)
                  .filter(([code]) => code !== '00')
                  .map(([code, name]) => (
                    <option key={code} value={code}>
                      {name}
                    </option>
                  ))}
              </select>
            </label>
            {(
              [
                ['no_leidas', 'No leídas'],
                ['urgentes', 'Urgentes'],
                ['nuevos', 'Nuevas'],
                ['hoy', 'Le tocan hoy'],
              ] as const
            ).map(([key, label]) => (
              <label key={key} className="flex items-center gap-1.5 pb-1.5 text-sm text-slate-700">
                <input type="checkbox" checked={!!filters[key]} onChange={(e) => setFilter({ [key]: e.target.checked })} />
                {label}
              </label>
            ))}
            <form
              className="ml-auto"
              onSubmit={(e) => {
                e.preventDefault();
                setFilter({ q: qInput });
              }}
            >
              <label className="text-xs text-slate-600">
                <span className="mb-0.5 block">Buscar en el asunto</span>
                <input value={qInput} onChange={(e) => setQInput(e.target.value)} placeholder="Ej.: orden de pago" className={`${INPUT_CLS} w-60 !py-1.5`} />
              </label>
            </form>
          </div>

          {listError ? <BuzonError error={listError} /> : null}
          <div className={`overflow-auto ${loading ? 'opacity-60' : ''}`}>
            <table className="min-w-full border-collapse text-left text-xs">
              <thead>
                <tr className="bg-slate-50 text-slate-500 uppercase">
                  {[
                    ['Publicada', 'Fecha en que SUNAT publicó el mensaje.'],
                    ['Tipo', ''],
                    ['Asunto', ''],
                    ['Etiqueta', ''],
                    ['Adj.', ''],
                    ['Le tocaba', 'Día en que había que leerla: el de su publicación; si salió después de las 18:00 o en domingo, el siguiente día de trabajo.'],
                    ['Leída el', 'Cuándo una sincronización vio que se leyó (SUNAT no informa la hora exacta de la lectura).'],
                    ['Resultado', ''],
                  ].map(([h, hint]) => (
                    <th key={h} title={hint || undefined} className="whitespace-nowrap border-b border-slate-200 px-2 py-1.5 font-semibold">
                      {h}
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {detail.messages.rows.map((m) => (
                  <tr key={m.id} className={`border-b border-slate-100 align-top ${m.es_nuevo ? 'bg-red-50/50' : !m.leido ? 'bg-amber-50/60' : ''}`}>
                    <td className="whitespace-nowrap px-2 py-2 text-slate-600">{m.fec_publica_texto}</td>
                    <td className="whitespace-nowrap px-2 py-2">{m.tipo === 2 ? 'Notificación' : 'Mensaje'}</td>
                    <td className={`px-2 py-2 ${m.leido ? 'text-slate-700' : 'font-semibold text-slate-900'}`}>
                      {!m.leido ? <span className="mr-1.5 inline-block h-2 w-2 rounded-full bg-amber-500 align-middle" title="Sin leer en SUNAT" aria-label="Sin leer en SUNAT" /> : null}
                      {m.es_nuevo ? <span className="mr-1.5 rounded bg-red-600 px-1.5 py-0.5 text-[10px] font-bold uppercase text-white">Nuevo</span> : null}
                      {m.urgente ? <i className="fas fa-flag mr-1 text-red-600" title="Urgente" aria-label="Urgente" /> : null}
                      {m.asunto}
                    </td>
                    <td className="px-2 py-2">
                      {m.cod_etiqueta && m.cod_etiqueta !== '00' ? (
                        <span className={`whitespace-nowrap rounded px-1.5 py-0.5 font-medium ${ETIQUETA_BADGE[m.cod_etiqueta] ?? 'bg-slate-100 text-slate-700'}`}>
                          {detail.etiquetas[m.cod_etiqueta] ?? m.cod_etiqueta}
                        </span>
                      ) : (
                        <span className="text-slate-400">—</span>
                      )}
                    </td>
                    <td className="px-2 py-2 text-center">{m.adjuntos > 0 ? <i className="fas fa-paperclip text-slate-500" title={`${m.adjuntos} adjunto(s)`} /> : ''}</td>
                    <td className="whitespace-nowrap px-2 py-2 text-slate-600">{m.dia_control ? `${m.dia_control.slice(8, 10)}/${m.dia_control.slice(5, 7)}` : '—'}</td>
                    <td className="whitespace-nowrap px-2 py-2 text-slate-600">{m.leido ? (m.leido_detectado_at ? fmtDateTime(m.leido_detectado_at) : 'Ya estaba leída') : '—'}</td>
                    <td className="whitespace-nowrap px-2 py-2">
                      {(() => {
                        const r = m.resultado ? RESULTADO[m.resultado] : { label: m.leido ? 'Leído' : 'No leído', cls: m.leido ? 'bg-slate-100 text-slate-600' : 'bg-amber-50 text-amber-700' };
                        return <span className={`rounded-full px-2 py-0.5 font-medium ${r.cls}`}>{r.label}</span>;
                      })()}
                    </td>
                  </tr>
                ))}
                {detail.messages.rows.length === 0 ? (
                  <tr>
                    <td colSpan={8} className="px-2 py-8 text-center text-slate-500">
                      Nada coincide con los filtros.
                    </td>
                  </tr>
                ) : null}
              </tbody>
            </table>
          </div>
          {pages > 1 ? (
            <div className="mt-3 flex items-center justify-between text-xs text-slate-600">
              <span>
                Página {page} de {pages} · {total} en total
              </span>
              <div className="flex gap-2">
                <Button variant="secondary" className="!px-3 !py-1" disabled={page <= 1 || loading} onClick={() => setFilters((f) => ({ ...f, page: page - 1 }))}>
                  Anterior
                </Button>
                <Button variant="secondary" className="!px-3 !py-1" disabled={page >= pages || loading} onClick={() => setFilters((f) => ({ ...f, page: page + 1 }))}>
                  Siguiente
                </Button>
              </div>
            </div>
          ) : null}
        </Card>
      ) : null}

      {detail && neverSynced && hasKey && !blocked ? (
        <div className="rounded-2xl border border-dashed border-slate-300 bg-white px-4 py-10 text-center text-sm text-slate-500">
          Esta empresa aún no se ha sincronizado. Pulse <strong>Sincronizar</strong> para traer su buzón de SUNAT (la sincronización nocturna lo hará sola a la 1:00 a. m.).
        </div>
      ) : null}
      {loading && !detail ? <Spinner label="Cargando lo guardado…" /> : null}
      {listError && !detail ? <BuzonError error={listError} /> : null}
      {sunatTarget && company ? <SunatAccessModal row={company} target={sunatTarget} onClose={() => setSunatTarget(null)} /> : null}
    </div>
  );
};

/** Herramientas → Notificaciones SUNAT → una empresa (página con ruta propia). */
const BuzonCompany = () => {
  const { companyId: rawId } = useParams();
  // La lista de empresas y el aviso flotante abren esta pantalla ya filtrada: ?tipo=2&no_leidas=1.
  const [params] = useSearchParams();
  const companyId = Number(rawId);
  if (!Number.isFinite(companyId) || companyId <= 0) return <p className="pt-4 text-sm text-red-700">Empresa no válida.</p>;
  const tipo = params.get('tipo') === '1' ? 1 : params.get('tipo') === '0' ? 0 : 2;
  return <BuzonCompanyView key={companyId} companyId={companyId} initialTipo={tipo} initialNoLeidas={params.get('no_leidas') === '1'} />;
};

export default BuzonCompany;
