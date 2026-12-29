import { useEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { BrowserMultiFormatReader } from '@zxing/browser';
import { BarcodeFormat, DecodeHintType } from '@zxing/library';

interface BarcodeScanDialogProps {
  /** Se llama una sola vez con el texto del primer código leído. */
  onDetected: (code: string) => void;
  onClose: () => void;
}

/** Lee el código de barras del libro con la cámara (celular o tablet). */
const BarcodeScanDialog = ({ onDetected, onClose }: BarcodeScanDialogProps) => {
  const videoRef = useRef<HTMLVideoElement>(null);
  const doneRef = useRef(false);
  const [error, setError] = useState('');

  useEffect(() => {
    let stop: (() => void) | undefined;
    let cancelled = false;
    void (async () => {
      if (!window.isSecureContext || !navigator.mediaDevices?.getUserMedia) {
        setError('La cámara solo funciona en una conexión segura (https). Use el lector de código de barras o escriba el código.');
        return;
      }
      try {
        const hints = new Map();
        hints.set(DecodeHintType.POSSIBLE_FORMATS, [BarcodeFormat.CODE_128]);
        const reader = new BrowserMultiFormatReader(hints);
        const controls = await reader.decodeFromConstraints({ video: { facingMode: { ideal: 'environment' } } }, videoRef.current!, (result) => {
          if (result && !doneRef.current) {
            doneRef.current = true;
            onDetected(result.getText());
          }
        });
        if (cancelled) controls.stop();
        else stop = () => controls.stop();
      } catch (e) {
        const name = (e as { name?: string })?.name;
        setError(
          name === 'NotAllowedError'
            ? 'No se permitió el uso de la cámara. Active el permiso de cámara para este sitio en el navegador.'
            : 'No se pudo abrir la cámara de este equipo.',
        );
      }
    })();
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose();
    };
    window.addEventListener('keydown', onKey);
    return () => {
      cancelled = true;
      stop?.();
      window.removeEventListener('keydown', onKey);
    };
  }, [onDetected, onClose]);

  return createPortal(
    <div className="fixed inset-0 z-dialog flex items-end justify-center p-0 sm:items-center sm:p-4">
      <button type="button" className="absolute inset-0 bg-slate-900/60 backdrop-blur-sm" onClick={onClose} aria-label="Cerrar" />
      <div role="dialog" aria-modal="true" aria-label="Escanear código de barras" className="relative w-full max-w-md overflow-hidden rounded-t-2xl border border-slate-200 bg-white shadow-2xl sm:rounded-2xl">
        <div className="flex items-center justify-between border-b border-slate-100 px-5 py-3">
          <h2 className="text-lg font-semibold text-slate-900">Escanear código</h2>
          <button type="button" onClick={onClose} className="rounded-lg p-1 text-slate-400 hover:text-slate-600" aria-label="Cerrar">
            <i className="fas fa-xmark" aria-hidden />
          </button>
        </div>
        <div className="p-4">
          {error ? (
            <p className="rounded-lg bg-amber-50 p-3 text-sm text-amber-800">{error}</p>
          ) : (
            <>
              <div className="relative overflow-hidden rounded-xl bg-black">
                <video ref={videoRef} className="aspect-[4/3] w-full object-cover" muted playsInline />
                <div className="pointer-events-none absolute inset-x-6 top-1/2 h-0.5 -translate-y-1/2 bg-red-500/80" aria-hidden />
              </div>
              <p className="mt-2 text-center text-xs text-slate-500">Apunte la cámara al código de barras de la etiqueta.</p>
            </>
          )}
        </div>
      </div>
    </div>,
    document.body,
  );
};

export default BarcodeScanDialog;
