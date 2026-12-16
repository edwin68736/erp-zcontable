import { useEffect } from 'react';
import { createPortal } from 'react-dom';
import { MailboxCaptureSlotCell } from './MailboxCaptureSlotCell';
import { mailboxSideStatusLabel, mailboxStatusBadgeClass, type MailboxType } from './sunatInboxConfig';
import type { SunatInboxCaptureSlot } from '../../services/sunatInbox';

/**
 * Lo que se ve en la tabla de Buzón SOL por empresa y semana: el estado de cada carga y un botón. Las cargas en sí
 * (subir, pegar, ver, descargar, verificar, observar) se hacen en la ventana `MailboxCapturesModal`, para no ocupar la tabla.
 */
export function MailboxCapturesSummary({
  slots,
  onOpen,
  actionLabel,
  label,
}: {
  slots: SunatInboxCaptureSlot[];
  onOpen: () => void;
  actionLabel: string;
  label: string;
}) {
  return (
    <div className="flex min-w-[9.5rem] flex-col items-start gap-1.5">
      {slots.map((slot) => (
        <div key={slot.slot_index} className="flex flex-wrap items-center gap-1">
          {slots.length > 1 ? <span className="w-4 text-2xs font-semibold text-slate-500">{slot.slot_index}</span> : null}
          {(['sunat', 'sunafil'] as MailboxType[])
            .filter((type) => type === 'sunafil' || !slot.sunat.buzon)
            .map((type) => {
              const side = type === 'sunat' ? slot.sunat : slot.sunafil;
              return (
                <span
                  key={type}
                  title={`${type === 'sunat' ? 'SUNAT' : 'SUNAFIL'}${slots.length > 1 ? ` · Carga ${slot.slot_index}` : ''}`}
                  className={`whitespace-nowrap rounded-full px-2 py-0.5 text-2xs font-medium ${mailboxStatusBadgeClass(side.status)}`}
                >
                  {!slot.sunat.buzon ? `${type === 'sunat' ? 'SUNAT' : 'SUNAFIL'}: ` : ''}
                  {mailboxSideStatusLabel(side.status)}
                </span>
              );
            })}
        </div>
      ))}
      <button
        type="button"
        onClick={onOpen}
        aria-label={`${actionLabel} ${label}`}
        title={`${actionLabel}: ${label}`}
        className="inline-flex items-center gap-1.5 rounded-lg border border-primary-200 bg-primary-50 px-2.5 py-1 text-xs font-medium text-primary-800 hover:bg-primary-100"
      >
        <i className="fas fa-upload" aria-hidden />
        {actionLabel}
      </button>
    </div>
  );
}

type Props = {
  company: string;
  /** Semana y periodo, por ejemplo «Semana 3 (14/12 – 19/12)». */
  subtitle: string;
  slots: SunatInboxCaptureSlot[];
  canUpload: boolean;
  canVerify: boolean;
  uploadKey: string;
  onUpload: (slotIndex: number, mailboxType: MailboxType, file: File) => Promise<void>;
  onVerify: (slotId: number, mailboxType: MailboxType) => Promise<void>;
  onObserve?: (slotId: number, mailboxType: MailboxType, observation: string) => Promise<void>;
  onClose: () => void;
};

/** Las cargas de una empresa en una semana, con las mismas acciones que tenía la tabla. Los datos vienen de la fila viva: lo que se sube se ve aquí al instante. */
export default function MailboxCapturesModal({ company, subtitle, slots, canUpload, canVerify, uploadKey, onUpload, onVerify, onObserve, onClose }: Props) {
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      // Si hay otra ventana encima (vista previa, pegar, observar), Esc cierra esa y no ésta.
      if (e.key === 'Escape' && document.querySelectorAll('[role=dialog]').length <= 1) onClose();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [onClose]);
  // En el body: dentro de la tabla, «fixed» queda relativo al contenedor y la ventana sale descentrada.
  return createPortal(
    <div className="fixed inset-0 z-panel flex items-center justify-center p-4">
      <button type="button" aria-label="Cerrar" onClick={onClose} className="absolute inset-0 bg-slate-900/50" />
      <div role="dialog" aria-modal="true" aria-label={`Cargas de ${company}`} className="relative flex max-h-[90vh] w-full max-w-3xl flex-col rounded-xl bg-white shadow-xl">
        <div className="flex items-start justify-between gap-3 border-b border-slate-100 p-4">
          <div className="min-w-0">
            <p className="truncate text-sm font-bold text-slate-800">{company}</p>
            <p className="text-xs text-slate-500">{subtitle}</p>
          </div>
          <button type="button" onClick={onClose} aria-label="Cerrar" className="px-2 text-slate-400 hover:text-slate-700">
            <i className="fas fa-times" aria-hidden />
          </button>
        </div>
        <div className={`grid grid-cols-1 gap-4 overflow-auto p-4 ${slots.length > 1 ? 'md:grid-cols-2' : ''}`}>
          {slots.map((slot) => (
            <div key={slot.slot_index} className="rounded-xl border border-slate-200 bg-slate-50/50 p-3">
              <h3 className="mb-3 text-sm font-semibold text-slate-800">{slots.length === 1 ? 'Carga' : `Carga ${slot.slot_index}`}</h3>
              <MailboxCaptureSlotCell
                slot={slot}
                canUpload={canUpload}
                canVerify={canVerify}
                layout="detail"
                uploadKey={uploadKey}
                onUpload={onUpload}
                onVerify={onVerify}
                onObserve={onObserve}
              />
            </div>
          ))}
        </div>
      </div>
    </div>,
    document.body,
  );
}
