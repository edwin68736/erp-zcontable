import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { einvoiceService, type EInvoiceReceiptState } from '../services/einvoice';
import type { PosSaleDetail } from '../services/posSales';
import { isElectronicReceipt } from '../pdf/einvoicePdf';

/** Estados que todavía cambian solos: mientras estén así se sigue consultando. */
const MOVING = new Set(['pending', 'signed']);
/** Mientras se firma (segundos) se consulta seguido; ya firmado solo se espera el veredicto de SUNAT. */
const FAST_MS = 2000;
const SLOW_MS = 15000;
/** No se insiste para siempre: pasado este tiempo, queda el botón «Actualizar». */
const GIVE_UP_MS = 10 * 60 * 1000;

function sameState(a: EInvoiceReceiptState | null, b: EInvoiceReceiptState): boolean {
  return (
    !!a &&
    a.einvoice_status === b.einvoice_status &&
    a.sunat_hash === b.sunat_hash &&
    a.qr_data === b.qr_data &&
    a.sunat_message === b.sunat_message &&
    a.last_error === b.last_error &&
    a.has_xml === b.has_xml &&
    a.has_cdr === b.has_cdr &&
    a.annulled_by_number === b.annulled_by_number &&
    a.failed_credit_note?.number === b.failed_credit_note?.number &&
    a.credit_note?.number === b.credit_note?.number &&
    a.credit_note?.einvoice_status === b.credit_note?.einvoice_status
  );
}

/**
 * Sigue el estado de un comprobante electrónico: consulta hasta que tenga hash (PDF listo) y luego hasta el
 * veredicto de SUNAT. Devuelve el comprobante con sus campos de facturación electrónica al día; el objeto solo cambia
 * cuando algo cambió de verdad (así la vista previa del PDF no se regenera en cada consulta).
 */
export function useEInvoiceLive(receipt: PosSaleDetail | null, active = true) {
  const [state, setState] = useState<EInvoiceReceiptState | null>(null);
  const [busy, setBusy] = useState(false);
  const id = receipt?.id ?? 0;
  const electronic = !!receipt && isElectronicReceipt(receipt);
  const stopRef = useRef(false);

  useEffect(() => {
    setState(null);
  }, [id]);

  const apply = useCallback((s: EInvoiceReceiptState) => setState((prev) => (sameState(prev, s) ? prev : s)), []);

  const refresh = useCallback(async () => {
    if (!id) return;
    setBusy(true);
    try {
      apply(await einvoiceService.receiptState(id));
    } finally {
      setBusy(false);
    }
  }, [id, apply]);

  const retry = useCallback(async () => {
    if (!id) return;
    setBusy(true);
    try {
      apply(await einvoiceService.retry(id));
    } finally {
      setBusy(false);
    }
  }, [id, apply]);

  // Al abrir un comprobante electrónico se carga su estado una vez: trae XML/CDR, la anulación y la nota de crédito.
  useEffect(() => {
    if (!active || !id || !electronic) return;
    let cancelled = false;
    void einvoiceService
      .receiptState(id)
      .then((s) => {
        if (!cancelled) apply(s);
      })
      .catch(() => undefined);
    return () => {
      cancelled = true;
    };
  }, [active, id, electronic, apply]);

  const status = state?.einvoice_status ?? receipt?.einvoice_status ?? '';
  // También se sigue mientras la nota de crédito de este comprobante está en proceso.
  const noteMoving = MOVING.has(state?.credit_note?.einvoice_status ?? '');
  const moving = MOVING.has(status) || noteMoving;
  const hasHash = !!(state?.sunat_hash ?? receipt?.sunat_hash);

  useEffect(() => {
    if (!active || !id || !electronic || !moving) return;
    stopRef.current = false;
    const startedAt = Date.now();
    let timer: number | undefined;
    const tick = async () => {
      if (stopRef.current) return;
      try {
        apply(await einvoiceService.receiptState(id));
      } catch {
        /* se reintenta en el siguiente turno */
      }
      if (stopRef.current || Date.now() - startedAt > GIVE_UP_MS) return;
      timer = window.setTimeout(() => void tick(), hasHash ? SLOW_MS : FAST_MS);
    };
    timer = window.setTimeout(() => void tick(), hasHash ? SLOW_MS : 600);
    return () => {
      stopRef.current = true;
      if (timer) window.clearTimeout(timer);
    };
  }, [active, id, electronic, moving, hasHash, apply]);

  const merged = useMemo<PosSaleDetail | null>(() => {
    if (!receipt || !state) return receipt;
    return {
      ...receipt,
      einvoice_status: state.einvoice_status,
      sunat_hash: state.sunat_hash,
      qr_data: state.qr_data,
      sunat_code: state.sunat_code,
      sunat_message: state.sunat_message,
      einvoice_last_error: state.last_error,
    };
  }, [receipt, state]);

  /** El PDF definitivo ya se puede imprimir: interno, o electrónico con hash firmado. */
  const pdfReady = !electronic || hasHash;

  return { receipt: merged, state, electronic, pdfReady, busy, refresh, retry };
}
