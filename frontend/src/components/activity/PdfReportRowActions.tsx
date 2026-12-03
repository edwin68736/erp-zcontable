import { useMemo, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import Button from '../ui/Button';
import { P } from '../../rbac/codes';
import { auth } from '../../services/auth';
import { pdfReportService, type PdfReportListRow, type PdfReportSlug } from '../../services/pdfReports';
import { supervisorsService } from '../../services/supervisors';
import { extractApiErrorMessage } from '../../utils/apiError';
import { notify } from '../../utils/notify';
import type { ActivityWorkspace } from '../../navigation/activityRoutes';
import { PDF_REPORT_MODULES, pdfReportRowCapabilities, todayDateStr, PDF_REPORT_MAX_BYTES, isPdfFile } from './pdfReportConfig';

type Props = {
  slug: PdfReportSlug;
  row: PdfReportListRow;
  periodYm: string;
  workspace: ActivityWorkspace;
  /** Se llama tras cargar, aprobar u observar para que la lista se recargue. */
  onChanged: () => void;
};

const BTN =
  'inline-flex items-center gap-1.5 rounded-lg border px-2.5 py-1 text-xs font-medium transition disabled:cursor-not-allowed disabled:opacity-50';

/**
 * Columna «Carga / revisión» de la lista de un informe en PDF (Siscont balances, Informe detracciones): el asistente elige el PDF y
 * lo entrega desde la misma fila (con su fecha de cumplimiento) y el supervisor aprueba u observa sin abrir el detalle. Usa las
 * mismas reglas y permisos que la pantalla de detalle.
 */
export default function PdfReportRowActions({ slug, row, periodYm, workspace, onChanged }: Props) {
  const mod = PDF_REPORT_MODULES[slug];
  const perms = useMemo(
    () => ({
      upload: auth.hasPermission(P.supervisorsAttachmentsUpload),
      approve: auth.hasPermission(P.supervisorsDeclarationsApprove),
      observe: auth.hasPermission(P.supervisorsDeclarationsObserve),
    }),
    [],
  );
  const cap = pdfReportRowCapabilities(row, workspace, perms);

  const fileRef = useRef<HTMLInputElement>(null);
  const [picked, setPicked] = useState<File | null>(null);
  const [fecha, setFecha] = useState(todayDateStr());
  const [uploading, setUploading] = useState(false);
  const [observeOpen, setObserveOpen] = useState(false);
  const [notes, setNotes] = useState('');
  const [busy, setBusy] = useState(false);

  const choose = (files: FileList | null) => {
    const file = files?.[0];
    if (fileRef.current) fileRef.current.value = '';
    if (!file) return;
    if (!isPdfFile(file)) {
      notify.warning('Revise los datos', 'Solo se permite un archivo PDF.');
      return;
    }
    if (file.size > PDF_REPORT_MAX_BYTES) {
      notify.warning('Revise los datos', 'El archivo supera el máximo de 10 MB.');
      return;
    }
    setFecha(todayDateStr());
    setPicked(file);
  };

  const upload = async () => {
    if (!picked || uploading) return;
    try {
      setUploading(true);
      await pdfReportService.submit(slug, row.company_id, periodYm, picked, fecha);
      void notify.success(row.file_name ? 'Archivo reemplazado' : 'Archivo cargado', `${row.business_name}: queda por revisar.`);
      setPicked(null);
      onChanged();
    } catch (err) {
      notify.fromMessage('error', extractApiErrorMessage(err, 'No se pudo cargar el archivo.'));
    } finally {
      setUploading(false);
    }
  };

  const approve = async () => {
    if (!row.declaration_id || busy) return;
    const ok = await notify.confirm({
      icon: 'info',
      title: '¿Aprobar la entrega?',
      message: `${row.business_name}${row.file_name ? ` · ${row.file_name}` : ''}. Queda como entregada y el asistente ya no podrá cambiarla.`,
      confirmLabel: 'Aprobar',
      cancelLabel: 'Cancelar',
    });
    if (!ok) return;
    try {
      setBusy(true);
      await supervisorsService.approveDeclaration(row.declaration_id);
      void notify.success('Entrega aprobada', row.business_name);
      onChanged();
    } catch (err) {
      notify.fromMessage('error', extractApiErrorMessage(err, 'No se pudo aprobar.'));
    } finally {
      setBusy(false);
    }
  };

  const observe = async () => {
    if (!row.declaration_id || busy) return;
    const text = notes.trim();
    if (!text) {
      notify.warning('Revise los datos', 'Ingrese el texto de la observación.');
      return;
    }
    try {
      setBusy(true);
      await supervisorsService.observeDeclaration(row.declaration_id, text);
      void notify.success('Observación registrada', row.business_name);
      setObserveOpen(false);
      setNotes('');
      onChanged();
    } catch (err) {
      notify.fromMessage('error', extractApiErrorMessage(err, 'No se pudo observar.'));
    } finally {
      setBusy(false);
    }
  };

  if (!cap.canSubmit && !cap.canReview) return <span className="text-slate-300">—</span>;

  return (
    <div className="flex flex-wrap items-center gap-1.5">
      {cap.canSubmit ? (
        <>
          <input ref={fileRef} type="file" accept="application/pdf,.pdf" className="hidden" onChange={(e) => choose(e.target.files)} />
          <button
            type="button"
            onClick={() => fileRef.current?.click()}
            className={`${BTN} border-primary-300 bg-primary-50 text-primary-800 hover:bg-primary-100`}
            title={row.file_name ? `Reemplazar el PDF cargado (${row.file_name})` : `Cargar el ${mod.documentLabel} en PDF`}
          >
            <i className="fas fa-upload text-2xs" aria-hidden />
            {row.file_name ? 'Reemplazar' : 'Subir PDF'}
          </button>
        </>
      ) : null}
      {cap.canReview ? (
        <>
          {perms.approve ? (
            <button type="button" disabled={busy} onClick={() => void approve()} className={`${BTN} border-emerald-300 bg-emerald-50 text-emerald-800 hover:bg-emerald-100`} title="Dar el visto bueno a la entrega">
              <i className={`fas ${busy ? 'fa-spinner fa-spin' : 'fa-check'} text-2xs`} aria-hidden />
              Aprobar
            </button>
          ) : null}
          {perms.observe ? (
            <button type="button" disabled={busy} onClick={() => setObserveOpen(true)} className={`${BTN} border-amber-300 bg-amber-50 text-amber-800 hover:bg-amber-100`} title="Devolver al asistente con una observación">
              <i className="fas fa-comment-dots text-2xs" aria-hidden />
              Observar
            </button>
          ) : null}
        </>
      ) : null}

      {picked
        ? createPortal(
            <div className="fixed inset-0 z-dialog flex items-center justify-center bg-slate-900/50 p-4" onMouseDown={(e) => e.target === e.currentTarget && !uploading && setPicked(null)}>
              <div role="dialog" aria-modal="true" aria-labelledby={`pdf-up-${row.company_id}`} className="notify-pop w-full max-w-md rounded-xl bg-white p-5 shadow-2xl">
                <h3 id={`pdf-up-${row.company_id}`} className="m-0 text-base font-bold text-slate-900">
                  Subir {mod.documentLabel}
                </h3>
                <p className="m-0 mt-1 text-sm text-slate-600">{row.business_name}</p>
                <div className="mt-3 rounded-lg border border-slate-200 bg-slate-50 px-3 py-2 text-sm text-slate-700">
                  <i className="fas fa-file-pdf mr-2 text-red-500" aria-hidden />
                  {picked.name} <span className="text-xs text-slate-400">({(picked.size / 1024 / 1024).toFixed(2)} MB)</span>
                </div>
                {row.file_name ? <p className="m-0 mt-2 text-xs text-amber-700">Reemplaza al archivo actual: {row.file_name}.</p> : null}
                <label className="mt-3 block text-xs font-medium text-slate-500">
                  Fecha de cumplimiento
                  <input type="date" value={fecha} max={todayDateStr()} onChange={(e) => setFecha(e.target.value)} className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm text-slate-800" />
                </label>
                <p className="m-0 mt-1 text-xs text-slate-400">Cuándo se hizo el trabajo; no puede ser una fecha futura. Al subirlo queda «Por revisar».</p>
                <div className="mt-4 flex justify-end gap-2">
                  <Button variant="secondary" disabled={uploading} onClick={() => setPicked(null)}>
                    Cancelar
                  </Button>
                  <Button disabled={uploading || !fecha} onClick={() => void upload()}>
                    <i className={`fas ${uploading ? 'fa-spinner fa-spin' : 'fa-upload'} mr-1.5`} aria-hidden />
                    {uploading ? 'Subiendo…' : 'Subir'}
                  </Button>
                </div>
              </div>
            </div>,
            document.body,
          )
        : null}

      {observeOpen
        ? createPortal(
            <div className="fixed inset-0 z-dialog flex items-center justify-center bg-slate-900/50 p-4" onMouseDown={(e) => e.target === e.currentTarget && !busy && setObserveOpen(false)}>
              <div role="dialog" aria-modal="true" aria-labelledby={`pdf-obs-${row.company_id}`} className="notify-pop w-full max-w-md rounded-xl bg-white p-5 shadow-2xl">
                <h3 id={`pdf-obs-${row.company_id}`} className="m-0 text-base font-bold text-slate-900">
                  Observar la entrega
                </h3>
                <p className="m-0 mt-1 text-sm text-slate-600">{row.business_name}</p>
                <label className="mt-3 block text-xs font-medium text-slate-500">
                  Motivo de la observación
                  <textarea value={notes} onChange={(e) => setNotes(e.target.value)} rows={4} autoFocus className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm text-slate-800" placeholder="Qué debe corregir el asistente…" />
                </label>
                <div className="mt-4 flex justify-end gap-2">
                  <Button variant="secondary" disabled={busy} onClick={() => setObserveOpen(false)}>
                    Cancelar
                  </Button>
                  <Button disabled={busy || !notes.trim()} onClick={() => void observe()}>
                    {busy ? 'Guardando…' : 'Observar'}
                  </Button>
                </div>
              </div>
            </div>,
            document.body,
          )
        : null}
    </div>
  );
}
