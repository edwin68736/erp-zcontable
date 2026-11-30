import { useCallback, useEffect, useMemo, useRef, useState, type DragEvent } from 'react';
import { Link, useParams, useSearchParams } from 'react-router-dom';
import { resolveBackendUrl } from '../../api/client';
import {
  formatStoredAt,
  computePdt621DueMeta,
  formatPdt621DueDetail,
  pdt621DisplayStatus,
  PDT621_TERMINAL_STATUSES,
  resolvePdt621DueDate,
  SIRE_ENVIO_OPTIONS,
} from '../../components/activity/pdt621Config';
import FilePreviewModal from '../../components/FilePreviewModal';
import { PAGE_WORKSPACE_CLASS } from '../../constants/pageLayout';
import { activityModulePath, type ActivityWorkspace } from '../../navigation/activityRoutes';
import { auth } from '../../services/auth';
import { P } from '../../rbac/codes';
import {
  supervisorsService,
  type SupervisorAttachment,
  type SupervisorDeclaration,
} from '../../services/supervisors';
import { pdt621Service, type Pdt621Detail, type Pdt621Record, type Pdt621RecordInput } from '../../services/pdt621';
import { currentPeriodYM } from '../../utils/supervisorLabels';
import { extractApiErrorMessage } from '../../utils/apiError';
import { downloadRemoteFile } from '../../utils/downloadFile';
import Button from '../../components/ui/Button';
import Pdt621RecepcionarButton from '../../components/activity/Pdt621RecepcionarButton';
import { canRecepcionarPdt621, pdt621EntregaPorRecepcionar } from '../../components/activity/pdt621Config';
import { confirmDialog } from '../../utils/confirmDialog';
import Alert from '../../components/ui/Alert';
import SunatQuickAccess from '../../components/finance/SunatQuickAccess';
import { notify } from '../../utils/notify';

function formatEntrega(fecha?: string | null, hora?: string | null): string {
  if (!fecha) return '';
  const [y, m, d] = fecha.slice(0, 10).split('-');
  return `${d}/${m}/${y}${hora ? ` ${hora}` : ''}`;
}

const EMPTY_RECORD: Pdt621RecordInput = {
  observacion: '',
  fecha_declaracion: '',
  total_ventas: 0,
  total_compras: 0,
  igv: 0,
  rta: 0,
  cantidad_comprobantes_venta: 0,
  cantidad_comprobantes_compra: 0,
  envio_sire: '',
  fecha_envio_sire: '',
  motivo_no_envio: '',
};

function recordToInput(r: Pdt621Record | null | undefined): Pdt621RecordInput {
  if (!r) return { ...EMPTY_RECORD };
  return {
    observacion: r.observacion ?? '',
    fecha_declaracion: r.fecha_declaracion ?? '',
    total_ventas: r.total_ventas ?? 0,
    total_compras: r.total_compras ?? 0,
    igv: r.igv ?? 0,
    rta: r.rta ?? 0,
    cantidad_comprobantes_venta: r.cantidad_comprobantes_venta ?? 0,
    cantidad_comprobantes_compra: r.cantidad_comprobantes_compra ?? 0,
    envio_sire: r.envio_sire ?? '',
    fecha_envio_sire: r.fecha_envio_sire ?? '',
    motivo_no_envio: r.motivo_no_envio ?? '',
  };
}

const FIELD_INPUT =
  'w-full px-3 py-2 rounded-lg border border-slate-300 text-sm outline-none focus:ring-2 focus:ring-primary-500 disabled:bg-slate-50 disabled:text-slate-500';

type Pdt621DetailPageProps = {
  workspace: ActivityWorkspace;
};

const Pdt621DetailPage = ({ workspace }: Pdt621DetailPageProps) => {
  const { companyId: companyIdParam } = useParams();
  const companyId = Number(companyIdParam);
  const [searchParams] = useSearchParams();
  const periodYm = searchParams.get('period_ym') || currentPeriodYM();
  const listPath = `${activityModulePath(workspace, 'pdt-621')}?period_ym=${encodeURIComponent(periodYm)}`;

  const canUpdate = useMemo(() => auth.hasPermission(P.supervisorsDeclarationsUpdate), []);
  // El archivo PDT 621 lo carga el supervisor: el asistente solo lo ve/descarga.
  const canUploadByRole = useMemo(
    () => workspace !== 'assistant' && auth.hasPermission(P.supervisorsAttachmentsUpload),
    [workspace],
  );
  const canObserve = useMemo(() => auth.hasPermission(P.supervisorsDeclarationsObserve), []);
  const canApprove = useMemo(() => auth.hasPermission(P.supervisorsDeclarationsApprove), []);
  const canReopen = useMemo(() => auth.hasPermission(P.supervisorsDeclarationsReopen), []);

  const [detail, setDetail] = useState<Pdt621Detail | null>(null);
  const [attachments, setAttachments] = useState<SupervisorAttachment[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [uploading, setUploading] = useState(false);
  const [supervisorNotes, setSupervisorNotes] = useState('');
  const [actionLoading, setActionLoading] = useState(false);
  const [reopenReason, setReopenReason] = useState('');
  const [reopenOpen, setReopenOpen] = useState(false);
  const [record, setRecord] = useState<Pdt621RecordInput>({ ...EMPTY_RECORD });
  // Campos que esta persona cambió desde que abrió o guardó: solo esos se envían al guardar, así no pisa lo que la otra persona
  // (asistente o supervisor) registró mientras tanto.
  const [dirty, setDirty] = useState<string[]>([]);
  // "Notas adicionales" (record.observacion) va oculto por defecto; se abre solo si ya tiene texto o
  // si el supervisor marca el checkbox. No es la observación al asistente (eso es el motivo de Observar).
  const [showNotas, setShowNotas] = useState(false);
  const [recordSaving, setRecordSaving] = useState(false);
  const [preview, setPreview] = useState<{ url: string; fileName: string } | null>(null);
  const [downloadingId, setDownloadingId] = useState<number | null>(null);
  const [removingId, setRemovingId] = useState<number | null>(null);
  const [dragOver, setDragOver] = useState(false);
  const fileRef = useRef<HTMLInputElement>(null);

  const declaration = detail?.declaration;
  // Terminal: una vez "Entregado", nadie edita nada (ni el asistente ni el supervisor) salvo que se
  // reabra con el permiso dedicado — mismo criterio que Pdt601DetailPage.tsx.
  const declarationLocked = !!declaration && PDT621_TERMINAL_STATUSES.has(declaration.status);
  // Suspendida (docs/diseno-limpieza-control-detail-2026-09-16.md §5.9.7) ya NO se marca desde este
  // módulo — se lee de solo lectura desde el control (Estado cta. detracciones es el único que la
  // escribe). formLocked bloquea el formulario igual que declarationLocked.
  const controlSuspendida = !!detail?.control_suspendida;
  // «No corresponde» (la empresa no hace PDT 621 este periodo) bloquea igual que la suspensión.
  const noCorresponde = declaration?.status === 'no_corresponde';
  const formLocked = declarationLocked || controlSuspendida || noCorresponde;
  const canUpload = canUploadByRole && !noCorresponde && !controlSuspendida;
  // El asistente carga el PDF — "Fecha de declaración e importes PDT 621" y la observación de
  // revisión las completa el supervisor después, mismo criterio que "Seguimiento" en
  // Pdt601DetailPage.tsx (seguimientoReadOnlyForAssistant). La 1ra/2da entrega ya no la marca el
  // asistente: la registra el supervisor asignado con "Recepcionar" (hora del servidor).
  const importesReadOnlyForAssistant = workspace === 'assistant';
  const entregaPorRecepcionar = pdt621EntregaPorRecepcionar(declaration?.status, controlSuspendida);
  const canRecepcionar =
    workspace !== 'assistant' && !!entregaPorRecepcionar && canRecepcionarPdt621(detail?.supervisor_user_id);
  const displayStatus = useMemo(
    () =>
      pdt621DisplayStatus({
        status: declaration?.status ?? '',
        suspendida: controlSuspendida,
        assistantTimeliness: detail?.assistant_timeliness,
      }),
    [declaration?.status, controlSuspendida, detail?.assistant_timeliness],
  );

  // Estos 4 campos se llenan por sincronización desde la liquidación (ver syncPdt621Record en
  // SupervisorLiquidacionCreatePage.tsx) — si ya tienen algún valor, dejarlos editables a mano
  // no sirve de nada (la liquidación es la fuente de verdad y los va a volver a sobreescribir en
  // el próximo guardado), así que se bloquean. Si están todos en cero es porque aún no hay
  // liquidación registrada para esta empresa/periodo — ahí se siguen llenando a mano como antes.
  const pdt621Locked = useMemo(() => {
    const rec = detail?.record;
    if (!rec) return false;
    return rec.total_ventas > 0 || rec.total_compras > 0 || rec.igv !== 0 || rec.rta > 0;
  }, [detail?.record]);

  // Fecha límite por grupo de RUC del calendario interno (docs/diseno-limpieza-control-detail-2026-
  // 09-16.md §5.7b) — reemplaza a declaration.due_date (0% de uso real, §3.1) como fuente de
  // "Vencimiento", con la fecha genérica del control como respaldo si el periodo no tiene ninguna
  // actividad "pdt_621" configurada en el calendario.
  const dueResolved = useMemo(() => {
    if (!detail || !declaration) return { dueDate: undefined, isOverdue: false, daysRemaining: null as number | null };
    const dueDate = resolvePdt621DueDate(detail.calendar_due_date, detail.control_due_date);
    const meta = computePdt621DueMeta(declaration.status, dueDate, controlSuspendida || noCorresponde);
    return { dueDate, ...meta };
  }, [detail, declaration, controlSuspendida, noCorresponde]);

  const loadAttachments = useCallback(async (declarationId: number) => {
    const rows = await supervisorsService.listAttachments(0, declarationId);
    setAttachments(rows);
  }, []);

  const load = useCallback(async () => {
    if (!Number.isFinite(companyId) || companyId <= 0) {
      setError('Empresa inválida.');
      setLoading(false);
      return;
    }
    try {
      setLoading(true);
      setError('');
      const data = await pdt621Service.getDetail(companyId, periodYm);
      setDetail(data);
      setRecord(recordToInput(data.record));
      setDirty([]);
      setShowNotas(!!data.record?.observacion?.trim());
      await loadAttachments(data.declaration.id);
    } catch (err) {
      console.error(err);
      setError(extractApiErrorMessage(err, 'No se pudo cargar el detalle.'));
      setDetail(null);
    } finally {
      setLoading(false);
    }
  }, [companyId, periodYm, loadAttachments]);

  useEffect(() => {
    void load();
  }, [load]);

  const refreshDeclaration = (decl: SupervisorDeclaration) => {
    setDetail((d) => (d ? { ...d, declaration: decl } : d));
  };

  const handleReopen = async () => {
    if (!declaration || !canReopen) return;
    const reason = reopenReason.trim();
    if (!reason) {
      notify.warning('Revise los datos', 'Ingrese el motivo de la reapertura.');
      return;
    }
    try {
      setActionLoading(true);
      const updated = await supervisorsService.reopenDeclaration(declaration.id, reason);
      refreshDeclaration(updated);
      setReopenReason('');
      setReopenOpen(false);
      notify.success('Declaración reabierta — volvió a "Por revisar"');
    } catch (err) {
      notify.fromMessage('error', extractApiErrorMessage(err, 'No se pudo reabrir.'));
    } finally {
      setActionLoading(false);
    }
  };

  const handleUpload = async (files: FileList | null) => {
    if (!declaration || !canUpload || !files?.length) return;
    // Solo se carga un archivo de PDT 621 por declaración: el backend borra los anteriores al
    // guardar el nuevo (SaveAttachment), así que acá solo se sube.
    if (files.length > 1) {
      notify.warning('Revise los datos', 'Solo se puede cargar un archivo a la vez.');
      if (fileRef.current) fileRef.current.value = '';
      return;
    }
    const file = files[0];
    try {
      setUploading(true);
      await supervisorsService.uploadAttachment(detail!.control_id, declaration.id, file);
      await loadAttachments(declaration.id);
      notify.success('Archivo cargado');
    } catch (err) {
      notify.fromMessage('error', extractApiErrorMessage(err, 'No se pudo subir archivo'));
    } finally {
      setUploading(false);
      if (fileRef.current) fileRef.current.value = '';
    }
  };

  // Quitar un archivo sin reemplazarlo: solo quien aprueba declaraciones (supervisor/administrador) —
  // sirve para limpiar adjuntos duplicados o subidos por error. El backend borra también el archivo
  // físico (DeleteAttachment).
  const canRemoveAttachment = canApprove && canUpload;
  const handleRemoveAttachment = async (attachment: SupervisorAttachment) => {
    if (!declaration || !canRemoveAttachment) return;
    if (!(await confirmDialog({ message: `¿Quitar el archivo "${attachment.file_name}"? Esta acción no se puede deshacer.`, confirmLabel: 'Quitar', danger: true }))) return;
    try {
      setRemovingId(attachment.id);
      await supervisorsService.deleteAttachment(attachment.id);
      await loadAttachments(declaration.id);
      notify.success('Archivo quitado');
    } catch (err) {
      notify.fromMessage('error', extractApiErrorMessage(err, 'No se pudo quitar el archivo.'));
    } finally {
      setRemovingId(null);
    }
  };

  const handleDrop = (e: DragEvent<HTMLDivElement>) => {
    e.preventDefault();
    setDragOver(false);
    if (!canUpload || uploading) return;
    void handleUpload(e.dataTransfer.files);
  };

  const handleApprove = async () => {
    if (!declaration || !canApprove) return;
    try {
      setActionLoading(true);
      const updated = await supervisorsService.approveDeclaration(declaration.id);
      refreshDeclaration(updated);
      notify.success('Declaración aprobada');
    } catch (err) {
      notify.fromMessage('error', extractApiErrorMessage(err, 'No se pudo aprobar.'));
    } finally {
      setActionLoading(false);
    }
  };

  const handleObserve = async () => {
    if (!declaration || !canObserve) return;
    const notes = supervisorNotes.trim();
    if (!notes) {
      notify.warning('Revise los datos', 'Ingrese el motivo de la observación.');
      return;
    }
    try {
      setActionLoading(true);
      const updated = await supervisorsService.observeDeclaration(declaration.id, notes);
      refreshDeclaration(updated);
      const me = auth.getUser();
      setDetail((d) =>
        d
          ? {
              ...d,
              observacion_motivo: notes,
              observado_por: me?.name || me?.username || '',
              observado_at: new Date().toISOString(),
            }
          : d,
      );
      setSupervisorNotes('');
      notify.success('Archivador observado');
    } catch (err) {
      notify.fromMessage('error', extractApiErrorMessage(err, 'No se pudo observar.'));
    } finally {
      setActionLoading(false);
    }
  };

  const handleRecepcionado = (updated: Pdt621Detail, message: string) => {
    setDetail((d) =>
      d
        ? {
            ...d,
            record: updated.record,
            declaration: updated.declaration,
            assistant_timeliness: updated.assistant_timeliness,
          }
        : d,
    );
    setRecord(recordToInput(updated.record));
    setDirty([]);
    notify.fromMessage('success', message);
  };

  const patchRecord = (patch: Partial<Pdt621RecordInput>) => {
    setRecord((prev) => ({ ...prev, ...patch }));
    setDirty((prev) => Array.from(new Set([...prev, ...Object.keys(patch)])));
  };

  // Fecha de hoy de esta PC (AAAA-MM-DD): ninguna de las dos fechas puede ser futura (el servidor lo vuelve a validar).
  const today = new Date().toLocaleDateString('en-CA');
  // Con importes del PDT cargados, la fecha de declaración es obligatoria; si se envió SIRE, la fecha de envío.
  const hasImportes = record.total_ventas > 0 || record.total_compras > 0 || record.igv > 0 || record.rta > 0;
  const declaracionRequerida = hasImportes;

  const handleSaveRecord = async () => {
    if (!canUpdate || formLocked) return;
    if (dirty.length === 0) {
      notify.fromMessage('info', 'No hay cambios por guardar.');
      return;
    }
    const revisar = (m: string) => notify.warning('Revise los datos', m);
    if (record.envio_sire === 'si' && !record.fecha_envio_sire) return revisar('Indique la fecha de envío del SIRE.');
    if (record.envio_sire === 'no' && !record.motivo_no_envio.trim()) return revisar('Ingrese el motivo por el que no se envió SIRE.');
    if (!record.envio_sire && (record.fecha_envio_sire || record.motivo_no_envio.trim())) return revisar('Indique si se envió SIRE (Sí o No) antes de registrar su fecha o su motivo.');
    if (record.fecha_declaracion && record.fecha_declaracion > today) return revisar('La fecha de declaración no puede ser futura.');
    if (record.fecha_envio_sire && record.fecha_envio_sire > today) return revisar('La fecha de envío del SIRE no puede ser futura.');
    const tocoImportes = ['total_ventas', 'total_compras', 'igv', 'rta'].some((k) => dirty.includes(k));
    if (tocoImportes && hasImportes && !record.fecha_declaracion) return revisar('Registre la fecha de declaración junto con los importes del PDT 621.');
    try {
      setRecordSaving(true);
      const updated = await pdt621Service.saveRecord(companyId, periodYm, { ...record, fields: dirty });
      setDetail((d) =>
        d
          ? {
              ...d,
              record: updated.record,
              declaration: updated.declaration,
              assistant_timeliness: updated.assistant_timeliness,
              control_suspendida: updated.control_suspendida,
            }
          : d,
      );
      setRecord(recordToInput(updated.record));
      setDirty([]);
      notify.success('Registro guardado');
    } catch (err) {
      notify.fromMessage('error', extractApiErrorMessage(err, 'No se pudo guardar el registro.'));
    } finally {
      setRecordSaving(false);
    }
  };

  if (loading) {
    return (
      <div className={`${PAGE_WORKSPACE_CLASS} text-center text-slate-500 py-12`}>
        <i className="fas fa-spinner fa-spin mr-2" aria-hidden />
        Cargando detalle…
      </div>
    );
  }

  if (error || !detail || !declaration) {
    return (
      <div className={PAGE_WORKSPACE_CLASS}>
        <Link to={listPath} className="text-sm text-primary-700 hover:underline">
          ← Volver al listado
        </Link>
        <Alert variant="error" className="mt-4">
          {error || 'No se encontró el registro.'}
        </Alert>
      </div>
    );
  }

  return (
    <div className={PAGE_WORKSPACE_CLASS}>
      <Link to={listPath} className="text-sm text-primary-700 hover:underline">
        ← Volver al listado
      </Link>

      <div className="mt-2">
        <h1 className="text-xl font-bold text-slate-800 tracking-tight leading-7">
          Control Vencimientos PDT 621 — {detail.business_name}
        </h1>
        <p className="text-slate-500 mt-1 text-sm">
          Periodo {periodYm} · RUC {detail.ruc} · Código {detail.code}
          {detail.dig ? ` · Dígito ${detail.dig}` : ''}
        </p>
        <SunatQuickAccess companyId={companyId} />
      </div>

      <div className="grid gap-4 lg:grid-cols-2">
        <div className="bg-white rounded-xl border border-slate-200 p-4 shadow-sm space-y-3">
          <h2 className="text-sm font-semibold text-slate-800">Empresa</h2>
          <dl className="grid grid-cols-2 gap-x-4 gap-y-2 text-sm">
            <dt className="text-slate-500">Asistente</dt>
            <dd className="text-slate-800">{detail.assistant_username || '—'}</dd>
            <dt className="text-slate-500">Estado</dt>
            <dd>
              <span className={`inline-block px-2 py-0.5 rounded-full text-xs font-medium ${displayStatus.className}`}>
                {displayStatus.label}
              </span>
            </dd>
            <dt className="text-slate-500">Vencimiento</dt>
            <dd className={dueResolved.isOverdue ? 'text-red-700 font-medium' : 'text-slate-800'}>
              {formatPdt621DueDetail(dueResolved.dueDate, dueResolved.isOverdue, dueResolved.daysRemaining)}
            </dd>
          </dl>
          {controlSuspendida ? (
            // Suspendida (§5.9.7) ya NO se marca desde este módulo — de solo lectura, se marca
            // desde Estado cta. detracciones.
            <p className="flex items-start gap-2 text-sm text-slate-500">
              <i className="fas fa-ban mt-0.5 text-purple-600" aria-hidden />
              Esta empresa está marcada "Suspendida" en este periodo (desde Control de
              Detracciones).
            </p>
          ) : null}
        </div>

        {(canApprove || canObserve) && (
          <div className="bg-white rounded-xl border border-slate-200 p-4 shadow-sm space-y-3">
            <h2 className="text-sm font-semibold text-slate-800">Revisión supervisor</h2>
            {controlSuspendida ? (
              // Suspendida bloquea TODO registro, incluido el flujo de observar/aprobar.
              <p className="flex items-start gap-2 text-sm text-slate-500">
                <i className="fas fa-ban mt-0.5 text-purple-600" aria-hidden />
                Esta empresa está marcada "Suspendida" en este periodo — no aplica observar ni
                aprobar.
              </p>
            ) : noCorresponde ? (
              <p className="text-sm text-slate-500">Marcada «No corresponde» en este periodo — no aplica recepcionar, observar ni aprobar.</p>
            ) : declarationLocked ? (
              // Terminal: ya no aplica observar/aprobar — la única salida es Reabrir, si se tiene
              // el permiso dedicado (docs/diseno-estados-pdt601-pdt621-2026-09-16.md §7).
              <div className="space-y-3">
                <p className="flex items-start gap-2 text-sm text-slate-500">
                  <i className="fas fa-check-circle mt-0.5 text-primary-600" aria-hidden />
                  Esta declaración ya fue entregada — no aplica observar ni aprobar de nuevo.
                </p>
                {canReopen ? (
                  reopenOpen ? (
                    <div>
                      <label className="block text-xs font-medium text-slate-500 mb-1">Motivo de la reapertura</label>
                      <textarea
                        value={reopenReason}
                        onChange={(e) => setReopenReason(e.target.value)}
                        rows={3}
                        className="w-full px-3 py-2 rounded-lg border border-slate-300 text-sm outline-none focus:ring-2 focus:ring-primary-500"
                        placeholder="Indique por qué se reabre…"
                      />
                      <div className="mt-2 flex gap-2">
                        <button
                          type="button"
                          disabled={actionLoading}
                          onClick={() => void handleReopen()}
                          className="px-4 py-2 rounded-lg bg-red-600 text-white text-sm font-medium hover:bg-red-700 disabled:opacity-50"
                        >
                          Confirmar reapertura
                        </button>
                        <button
                          type="button"
                          disabled={actionLoading}
                          onClick={() => {
                            setReopenOpen(false);
                            setReopenReason('');
                          }}
                          className="px-4 py-2 rounded-lg border border-slate-300 text-slate-700 text-sm font-medium hover:bg-slate-50"
                        >
                          Cancelar
                        </button>
                      </div>
                    </div>
                  ) : (
                    <button
                      type="button"
                      onClick={() => setReopenOpen(true)}
                      className="px-4 py-2 rounded-lg border border-red-300 bg-red-50 text-red-800 text-sm font-medium hover:bg-red-100"
                    >
                      Reabrir
                    </button>
                  )
                ) : null}
              </div>
            ) : declaration.status !== 'por_revisar' ? (
              // Todavía no hay nada que revisar (Pendiente) u observado esperando corrección.
              <div className="space-y-3">
                {declaration.status === 'observado' && detail.observacion_motivo ? (
                  <Alert variant="warning">
                    <p className="text-xs font-semibold uppercase tracking-wide text-amber-800">Motivo de la observación</p>
                    <p className="mt-1 text-sm text-slate-800 whitespace-pre-wrap">{detail.observacion_motivo}</p>
                    {detail.observado_por || detail.observado_at ? (
                      <p className="mt-1 text-xs text-slate-500">
                        Observado{detail.observado_por ? ` por ${detail.observado_por}` : ''}
                        {detail.observado_at ? ` el ${formatStoredAt(detail.observado_at)}` : ''}
                      </p>
                    ) : null}
                  </Alert>
                ) : null}
                <p className="flex items-start gap-2 text-sm text-slate-500">
                  <i className="fas fa-hourglass-half mt-0.5 text-slate-400" aria-hidden />
                  {declaration.status === 'observado'
                    ? 'Esperando que el asistente corrija la observación y que el supervisor recepcione de nuevo el archivador (2da entrega).'
                    : 'Esperando que el supervisor recepcione el archivador del asistente.'}
                </p>
              </div>
            ) : (
              <>
                {canObserve ? (
                  <div>
                    <label className="block text-xs font-medium text-slate-500 mb-1">Motivo de la observación</label>
                    <textarea
                      value={supervisorNotes}
                      onChange={(e) => setSupervisorNotes(e.target.value)}
                      rows={3}
                      className="w-full px-3 py-2 rounded-lg border border-slate-300 text-sm outline-none focus:ring-2 focus:ring-primary-500"
                      placeholder="Indique qué debe corregir el asistente…"
                    />
                    <button
                      type="button"
                      disabled={actionLoading}
                      onClick={() => void handleObserve()}
                      className="mt-2 px-4 py-2 rounded-lg border border-amber-300 bg-amber-50 text-amber-900 text-sm font-medium hover:bg-amber-100 disabled:opacity-50"
                    >
                      Observar
                    </button>
                  </div>
                ) : null}
                {canApprove ? (
                  <button
                    type="button"
                    disabled={actionLoading}
                    onClick={() => void handleApprove()}
                    className="px-4 py-2 rounded-lg bg-primary-600 text-white text-sm font-medium hover:bg-primary-700 disabled:opacity-50"
                  >
                    Aprobar
                  </button>
                ) : null}
              </>
            )}
          </div>
        )}
      </div>

      <div className="bg-white rounded-xl border border-slate-200 p-4 shadow-sm space-y-4">
        <h2 className="text-sm font-semibold text-slate-800">Revisión de archivadores</h2>

        {declarationLocked ? (
          <div className="flex items-start gap-2.5 rounded-lg border border-slate-300 bg-slate-100 px-3 py-2.5 text-sm text-slate-700">
            <i className="fas fa-lock mt-0.5" aria-hidden />
            <span>
              Esta declaración ya fue entregada ({displayStatus.label}) — no se puede editar. Si hace
              falta corregir algo, pida que la reabran.
            </span>
          </div>
        ) : null}

        {/* Una sola puerta para todo lo que no aplica con Suspendida (antes eran 4 condicionales
            sueltas: entregas, importes/comprobantes/SIRE, más el select de estado ya eliminado) —
            mismo criterio de "una sola puerta" que Pdt601DetailPage.tsx. */}
        {noCorresponde && !controlSuspendida ? (
          <Alert variant="info">Marcada «No corresponde» en este periodo: no se evalúa ni se registra nada. Quite la marca desde el listado si la empresa sí debe registrarlo.</Alert>
        ) : controlSuspendida ? (
          <div className="flex items-start gap-2.5 rounded-lg border border-purple-300 bg-purple-50 px-3 py-2.5 text-sm text-purple-900">
            <i className="fas fa-ban mt-0.5" aria-hidden />
            <span>
              <span className="block font-medium">Esta empresa está suspendida en este periodo</span>
              <span className="block text-xs mt-0.5 opacity-80">
                No es necesario (ni se permite) registrar entregas, importes ni SIRE.
              </span>
            </span>
          </div>
        ) : (
          <>
            {/* 1ra/2da entrega: de solo lectura para todos. Las registra el supervisor asignado con
                "Recepcionar" y la fecha/hora la pone el servidor (RecepcionarPdt621) — así nadie
                puede acomodarla al calendario. La 1ra queda como historial (mide el cumplimiento);
                la 2da es la recepción tras una observación. */}
            <div className="grid gap-4 sm:grid-cols-2">
              {(['primera', 'segunda'] as const).map((entrega) => {
                const fecha = entrega === 'primera' ? detail.record?.primera_entrega_fecha : detail.record?.segunda_entrega_fecha;
                const hora = entrega === 'primera' ? detail.record?.primera_entrega_hora : detail.record?.segunda_entrega_hora;
                return (
                  <div key={entrega}>
                    <span className="block text-xs text-slate-500 mb-1">
                      {entrega === 'primera' ? '1ra entrega' : '2da entrega (tras observación)'} — recepción del supervisor
                    </span>
                    <div className="flex flex-wrap items-center gap-3 min-h-[2.5rem]">
                      {fecha ? (
                        <span className="inline-flex items-center gap-2 text-sm font-medium text-slate-800 tabular-nums">
                          <i className="fas fa-inbox text-primary-600" aria-hidden />
                          {formatEntrega(fecha, hora)}
                        </span>
                      ) : entregaPorRecepcionar !== entrega ? (
                        <span className="text-sm text-slate-400">—</span>
                      ) : null}
                      {canRecepcionar && entregaPorRecepcionar === entrega ? (
                        <Pdt621RecepcionarButton
                          companyId={companyId}
                          periodYm={periodYm}
                          businessName={detail.business_name}
                          entrega={entrega}
                          onDone={handleRecepcionado}
                          onError={(m) => notify.fromMessage('error', m)}
                        />
                      ) : entregaPorRecepcionar === entrega && !fecha ? (
                        <span className="text-sm text-slate-500">Pendiente de recepción por el supervisor</span>
                      ) : null}
                    </div>
                  </div>
                );
              })}
            </div>

            <h2 className="text-sm font-semibold text-slate-800 pt-2 border-t border-slate-100">
              Fecha de declaración e importes PDT 621
            </h2>
            {importesReadOnlyForAssistant ? (
              <p className="text-xs text-slate-500 -mt-2">
                Estos datos los completa el supervisor luego de revisar el archivo cargado.
              </p>
            ) : pdt621Locked ? (
              <p className="text-xs text-slate-500 -mt-2">
                Total ventas, Total compras, IGV y Renta se sincronizan desde la liquidación de esta empresa/periodo — no
                se editan a mano acá.
              </p>
            ) : null}
            <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-5">
              <div>
                <label className="block text-xs text-slate-500 mb-1">Fecha de declaración{declaracionRequerida ? ' *' : ''}</label>
                <input
                  type="date"
                  max={today}
                  disabled={!canUpdate || declarationLocked || importesReadOnlyForAssistant}
                  value={record.fecha_declaracion}
                  onChange={(e) => patchRecord({ fecha_declaracion: e.target.value })}
                  className={FIELD_INPUT}
                />
              </div>
              <div>
                <label className="block text-xs text-slate-500 mb-1">Total ventas</label>
                <input
                  type="number"
                  step="0.01"
                  disabled={!canUpdate || declarationLocked || pdt621Locked || importesReadOnlyForAssistant}
                  value={record.total_ventas}
                  onChange={(e) => patchRecord({ total_ventas: Number(e.target.value) || 0 })}
                  className={FIELD_INPUT}
                />
              </div>
              <div>
                <label className="block text-xs text-slate-500 mb-1">Total compras</label>
                <input
                  type="number"
                  step="0.01"
                  disabled={!canUpdate || declarationLocked || pdt621Locked || importesReadOnlyForAssistant}
                  value={record.total_compras}
                  onChange={(e) => patchRecord({ total_compras: Number(e.target.value) || 0 })}
                  className={FIELD_INPUT}
                />
              </div>
              <div>
                <label className="block text-xs text-slate-500 mb-1">IGV</label>
                <input
                  type="number"
                  step="0.01"
                  disabled={!canUpdate || declarationLocked || pdt621Locked || importesReadOnlyForAssistant}
                  value={record.igv}
                  onChange={(e) => patchRecord({ igv: Number(e.target.value) || 0 })}
                  className={FIELD_INPUT}
                />
              </div>
              <div>
                <label className="block text-xs text-slate-500 mb-1">Renta</label>
                <input
                  type="number"
                  step="0.01"
                  disabled={!canUpdate || declarationLocked || pdt621Locked || importesReadOnlyForAssistant}
                  value={record.rta}
                  onChange={(e) => patchRecord({ rta: Number(e.target.value) || 0 })}
                  className={FIELD_INPUT}
                />
              </div>
            </div>

            {/* Cantidad de comprobantes (NO montos) — solo registro manual del supervisor, nunca se
                sincroniza desde la liquidación, así que no entra al candado `pdt621Locked` de arriba. */}
            <div className="grid gap-4 sm:grid-cols-2">
              <div>
                <label className="block text-xs text-slate-500 mb-1">Cantidad de comprobantes de venta</label>
                <input
                  type="number"
                  step="1"
                  min="0"
                  disabled={!canUpdate || declarationLocked || importesReadOnlyForAssistant}
                  value={record.cantidad_comprobantes_venta || ''}
                  onChange={(e) => patchRecord({ cantidad_comprobantes_venta: Number(e.target.value) || 0 })}
                  placeholder="0"
                  className={FIELD_INPUT}
                />
              </div>
              <div>
                <label className="block text-xs text-slate-500 mb-1">Cantidad de comprobantes de compra</label>
                <input
                  type="number"
                  step="1"
                  min="0"
                  disabled={!canUpdate || declarationLocked || importesReadOnlyForAssistant}
                  value={record.cantidad_comprobantes_compra || ''}
                  onChange={(e) => patchRecord({ cantidad_comprobantes_compra: Number(e.target.value) || 0 })}
                  placeholder="0"
                  className={FIELD_INPUT}
                />
              </div>
            </div>

            <h2 className="text-sm font-semibold text-slate-800 pt-2 border-t border-slate-100">SIRE</h2>
            <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
              <div>
                <label className="block text-xs text-slate-500 mb-1">¿Se envió SIRE?</label>
                <select
                  disabled={!canUpdate || declarationLocked}
                  value={record.envio_sire}
                  onChange={(e) => {
                    const envio_sire = e.target.value;
                    // Sí: no hay motivo. No: no hay fecha de envío. Sin responder: ninguno de los dos.
                    patchRecord(
                      envio_sire === 'si'
                        ? { envio_sire, motivo_no_envio: '' }
                        : envio_sire === 'no'
                          ? { envio_sire, fecha_envio_sire: '' }
                          : { envio_sire: '', fecha_envio_sire: '', motivo_no_envio: '' },
                    );
                  }}
                  className={FIELD_INPUT}
                >
                  {SIRE_ENVIO_OPTIONS.map((opt) => (
                    <option key={opt.value || 'none'} value={opt.value}>
                      {opt.label}
                    </option>
                  ))}
                </select>
              </div>
              <div>
                <label className="block text-xs text-slate-500 mb-1">Fecha de envío{record.envio_sire === 'si' ? ' *' : ''}</label>
                <input
                  type="date"
                  max={today}
                  disabled={!canUpdate || declarationLocked || record.envio_sire !== 'si'}
                  value={record.fecha_envio_sire}
                  onChange={(e) => patchRecord({ fecha_envio_sire: e.target.value })}
                  className={FIELD_INPUT}
                />
              </div>
              <div>
                <label className="block text-xs text-slate-500 mb-1">
                  Motivo por el que no se envió{record.envio_sire === 'no' ? ' *' : ''}
                </label>
                <input
                  type="text"
                  disabled={!canUpdate || declarationLocked || record.envio_sire !== 'no'}
                  value={record.motivo_no_envio}
                  onChange={(e) => patchRecord({ motivo_no_envio: e.target.value })}
                  placeholder={record.envio_sire === 'no' ? 'Indique el motivo…' : '—'}
                  className={FIELD_INPUT}
                />
              </div>
            </div>
          </>
        )}

        {/* Notas adicionales: nota libre y opcional del supervisor sobre el PDT 621 — NO es la
            observación al asistente (eso es el motivo de "Observar", que es lo que ve el asistente y
            sale en la columna Observación). Oculta por defecto; se guarda con "Guardar registro". */}
        <div className="space-y-2">
          <label className="inline-flex items-center gap-2 text-sm text-slate-700 cursor-pointer select-none">
            <input
              type="checkbox"
              checked={showNotas}
              disabled={!canUpdate || formLocked || importesReadOnlyForAssistant}
              onChange={async (e) => {
                if (e.target.checked) {
                  setShowNotas(true);
                  return;
                }
                if (
                  record.observacion.trim() &&
                  !(await confirmDialog({ message: '¿Quitar las notas adicionales? Se borrarán al guardar el registro.', confirmLabel: 'Quitar', danger: true }))
                ) {
                  return;
                }
                patchRecord({ observacion: '' });
                setShowNotas(false);
              }}
              className="rounded border-slate-300 text-primary-600 focus:ring-primary-500"
            />
            Agregar notas adicionales
          </label>
          {showNotas ? (
            <div>
              <textarea
                disabled={!canUpdate || formLocked || importesReadOnlyForAssistant}
                value={record.observacion}
                onChange={(e) => patchRecord({ observacion: e.target.value })}
                rows={3}
                className={FIELD_INPUT}
                placeholder="Nota opcional del supervisor sobre este PDT 621…"
              />
              <p className="mt-1 text-xs text-slate-500">
                Nota opcional del supervisor. No es una observación al asistente: para eso use "Observar".
              </p>
            </div>
          ) : null}
        </div>

        {canUpdate ? (
          <div className="flex justify-end pt-2">
            <Button disabled={recordSaving || formLocked} onClick={() => void handleSaveRecord()}>
              {recordSaving ? 'Guardando…' : 'Guardar registro'}
            </Button>
          </div>
        ) : null}
      </div>

      <div
        className={`bg-white rounded-xl border p-4 shadow-sm space-y-3 transition-colors ${
          dragOver ? 'border-primary-400 bg-primary-50/40' : 'border-slate-200'
        }`}
        onDragOver={(e) => {
          e.preventDefault();
          if (canUpload && !uploading) setDragOver(true);
        }}
        onDragLeave={(e) => {
          // Solo al salir de la tarjeta, no al pasar entre sus elementos internos (evita parpadeo).
          if (!e.currentTarget.contains(e.relatedTarget as Node | null)) setDragOver(false);
        }}
        onDrop={handleDrop}
      >
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h2 className="text-sm font-semibold text-slate-800">Archivo PDT 621</h2>
          <span className="text-xs text-slate-500">
            {attachments.length === 0 ? 'Sin archivo cargado' : `${attachments.length} archivo${attachments.length > 1 ? 's' : ''}`}
          </span>
        </div>
        {canUpload ? (
          // Zona de carga: se puede arrastrar y soltar el archivo (en toda la tarjeta) o hacer clic
          // para elegirlo. Se resalta mientras se arrastra un archivo encima.
          <label
            className={`group flex flex-col items-center justify-center gap-2 rounded-xl border-2 border-dashed px-4 py-8 text-center transition-colors ${
              uploading
                ? 'cursor-wait border-primary-300 bg-primary-50/60'
                : dragOver
                  ? 'cursor-copy border-primary-500 bg-primary-50'
                  : 'cursor-pointer border-slate-300 bg-slate-50/60 hover:border-primary-400 hover:bg-primary-50/40'
            }`}
          >
            <span
              className={`flex h-14 w-14 items-center justify-center rounded-full transition-colors ${
                dragOver || uploading ? 'bg-primary-600 text-white' : 'bg-white text-primary-600 shadow-sm group-hover:bg-primary-600 group-hover:text-white'
              }`}
            >
              <i
                className={`fas ${uploading ? 'fa-spinner fa-spin' : 'fa-cloud-upload-alt'} text-2xl ${dragOver ? 'animate-bounce' : ''}`}
                aria-hidden
              />
            </span>
            <span className="text-sm font-semibold text-slate-800">
              {uploading ? 'Subiendo archivo…' : dragOver ? 'Suelta el archivo para cargarlo' : 'Arrastra y suelta aquí el PDT 621'}
            </span>
            {!uploading ? (
              <span className="text-xs text-slate-500">
                o <span className="font-medium text-primary-700 underline underline-offset-2">haz clic para seleccionarlo</span> · PDF o
                imagen, máx. 10 MB
              </span>
            ) : null}
            {attachments.length > 0 && !uploading ? (
              <span className="mt-1 inline-flex items-center gap-1.5 rounded-full bg-amber-50 px-2.5 py-0.5 text-xs font-medium text-amber-800">
                <i className="fas fa-sync-alt text-3xs" aria-hidden />
                Reemplaza al archivo ya cargado
              </span>
            ) : null}
            <input
              ref={fileRef}
              type="file"
              accept=".pdf,image/*"
              className="sr-only"
              disabled={uploading}
              onChange={(e) => void handleUpload(e.target.files)}
            />
          </label>
        ) : null}
        {attachments.length === 0 ? (
          canUpload ? null : <p className="text-sm text-slate-500">Sin archivos cargados.</p>
        ) : (
          <ul className="divide-y divide-slate-100">
            {attachments.map((a) => {
              const fileUrl = resolveBackendUrl(a.file_url);
              return (
                <li key={a.id} className="py-2 flex items-center justify-between gap-2 text-sm">
                  <span className="truncate">
                    <i className="fas fa-paperclip text-slate-400 mr-2" aria-hidden />
                    {a.file_name}
                  </span>
                  <span className="text-xs text-slate-500 shrink-0">{formatStoredAt(a.created_at)}</span>
                  <span className="flex items-center gap-3 shrink-0">
                    <button
                      type="button"
                      onClick={() => setPreview({ url: fileUrl, fileName: a.file_name })}
                      className="inline-flex items-center gap-1.5 text-primary-700 text-xs font-medium hover:underline"
                    >
                      <i className="fas fa-eye" aria-hidden />
                      Ver
                    </button>
                    <button
                      type="button"
                      disabled={downloadingId === a.id}
                      onClick={() => {
                        setDownloadingId(a.id);
                        void downloadRemoteFile(fileUrl, a.file_name).finally(() => setDownloadingId(null));
                      }}
                      className="inline-flex items-center gap-1.5 text-slate-600 text-xs font-medium hover:underline disabled:opacity-50"
                    >
                      <i className="fas fa-download" aria-hidden />
                      {downloadingId === a.id ? 'Descargando…' : 'Descargar'}
                    </button>
                    {canRemoveAttachment ? (
                      <button
                        type="button"
                        disabled={removingId === a.id}
                        onClick={() => void handleRemoveAttachment(a)}
                        className="inline-flex items-center gap-1.5 text-red-700 text-xs font-medium hover:underline disabled:opacity-50"
                      >
                        <i className="fas fa-trash" aria-hidden />
                        {removingId === a.id ? 'Quitando…' : 'Quitar'}
                      </button>
                    ) : null}
                  </span>
                </li>
              );
            })}
          </ul>
        )}
      </div>

      {preview ? (
        <FilePreviewModal
          open
          url={preview.url}
          title={preview.fileName}
          onClose={() => setPreview(null)}
          onDownload={() => void downloadRemoteFile(preview.url, preview.fileName)}
        />
      ) : null}
    </div>
  );
};

export default Pdt621DetailPage;
