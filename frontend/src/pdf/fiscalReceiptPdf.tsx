import { PDFDocument, StandardFonts, degrees, rgb } from 'pdf-lib';
import type { FirmConfig } from '../types/dashboard';
import type { PosSaleDetail } from '../services/posSales';
import { buildFiscalReceiptA4Pdf, buildFiscalReceiptA5Pdf, buildFiscalReceiptTicketPdf } from './fiscalReceiptPdfBuild';
import { fiscalReceiptPdfFilename } from './fiscalReceiptPdfFilename';

export { docTypeLabel } from './fiscalReceiptPdfBuild';
export { fiscalReceiptPdfFilename, fiscalReceiptPdfBaseName } from './fiscalReceiptPdfFilename';

export type ReceiptPdfFormat = 'a4' | 'a5' | 'ticket';

export type FirmBranding = Partial<
  Pick<FirmConfig, 'name' | 'ruc' | 'address' | 'phone' | 'email' | 'logo_url' | 'statement_bank_info'>
>;

function firmFromBranding(firm: FirmBranding): FirmConfig {
  return {
    id: 0,
    name: firm.name?.trim() || 'Estudio contable',
    ruc: firm.ruc?.trim() || '',
    address: firm.address?.trim() || '',
    phone: firm.phone,
    email: firm.email,
    logo_url: firm.logo_url,
    statement_bank_info: firm.statement_bank_info,
  };
}

export async function buildFiscalReceiptPdfBlob(
  receipt: PosSaleDetail,
  firm: FirmBranding,
  format: ReceiptPdfFormat = 'a4',
): Promise<Blob> {
  const cfg = firmFromBranding(firm);
  const bytes =
    format === 'ticket'
      ? await buildFiscalReceiptTicketPdf(receipt, cfg)
      : format === 'a5'
        ? await buildFiscalReceiptA5Pdf(receipt, cfg)
        : await buildFiscalReceiptA4Pdf(receipt, cfg);
  return new Blob([Uint8Array.from(bytes)], { type: 'application/pdf' });
}

/**
 * Marca de agua diagonal «VISTA PREVIA» y leyenda «SIN VALIDEZ» en cada hoja. Es de uso interno: el comprobante
 * emitido nunca pasa por aquí.
 */
async function stampPreviewWatermark(bytes: Uint8Array): Promise<Uint8Array> {
  const doc = await PDFDocument.load(bytes);
  const font = await doc.embedFont(StandardFonts.HelveticaBold);
  const color = rgb(0.82, 0.1, 0.1);
  const angle = 40;
  const rad = (angle * Math.PI) / 180;
  for (const page of doc.getPages()) {
    const { width, height } = page.getSize();
    // El texto ocupa ~85 % del lado más corto, girado: se lee entero también en el ticket angosto.
    const label = 'VISTA PREVIA';
    const base = font.widthOfTextAtSize(label, 100);
    const size = Math.min(100, (Math.min(width, height) * 0.85 * 100) / base / Math.cos(rad) / 1.15);
    const w = font.widthOfTextAtSize(label, size);
    const h = size * 0.7;
    const cx = width / 2;
    const cy = height / 2;
    page.drawText(label, {
      x: cx - ((w / 2) * Math.cos(rad) - (h / 2) * Math.sin(rad)),
      y: cy - ((w / 2) * Math.sin(rad) + (h / 2) * Math.cos(rad)),
      size,
      font,
      color,
      opacity: 0.16,
      rotate: degrees(angle),
    });
    const note = 'SIN VALIDEZ - NO ES UN COMPROBANTE EMITIDO';
    const noteSize = Math.min(7, ((width - 16) / font.widthOfTextAtSize(note, 7)) * 7);
    page.drawText(note, {
      x: (width - font.widthOfTextAtSize(note, noteSize)) / 2,
      y: 5,
      size: noteSize,
      font,
      color,
      opacity: 0.8,
    });
  }
  return doc.save();
}

/** PDF de la vista previa de una venta aún no emitida (mismo diseño del comprobante, con marca de agua). */
export async function buildFiscalReceiptPreviewBlob(
  draft: PosSaleDetail,
  firm: FirmBranding,
  format: ReceiptPdfFormat = 'ticket',
): Promise<Blob> {
  const cfg = firmFromBranding(firm);
  const raw =
    format === 'ticket'
      ? await buildFiscalReceiptTicketPdf(draft, cfg)
      : format === 'a5'
        ? await buildFiscalReceiptA5Pdf(draft, cfg)
        : await buildFiscalReceiptA4Pdf(draft, cfg);
  const stamped = await stampPreviewWatermark(raw);
  return new Blob([Uint8Array.from(stamped)], { type: 'application/pdf' });
}

/**
 * Abre el PDF en una pestaña nueva.
 * El título interno del PDF (setTitle en pdf-lib) ayuda al nombre al guardar en Chrome.
 * Nota: no usar noopener aquí; con ventana en blanco + document.write la pestaña queda en about:blank.
 */
export function openPdfBlobInNewTab(blob: Blob, filename?: string): boolean {
  const name = (filename?.trim() || 'comprobante.pdf').replace(/[\\/:*?"<>|]/g, '') || 'comprobante.pdf';
  const file = new File([blob], name, { type: 'application/pdf' });
  const url = URL.createObjectURL(file);
  const w = window.open(url, '_blank');
  if (!w) {
    URL.revokeObjectURL(url);
    return false;
  }
  w.opener = null;
  setTimeout(() => URL.revokeObjectURL(url), 300_000);
  return true;
}

/** Imprime el PDF vectorial (nitidez correcta en ticket 80 mm y A4). */
export function printFiscalReceiptPdfBlob(blob: Blob): boolean {
  const url = URL.createObjectURL(blob);
  const iframe = document.createElement('iframe');
  iframe.setAttribute('title', 'Imprimir comprobante');
  iframe.style.cssText =
    'position:fixed;left:0;top:0;width:0;height:0;border:0;opacity:0;pointer-events:none;overflow:hidden';
  document.body.appendChild(iframe);

  const cleanup = () => {
    window.setTimeout(() => {
      iframe.remove();
      URL.revokeObjectURL(url);
    }, 120_000);
  };

  iframe.onload = () => {
    window.setTimeout(() => {
      try {
        const win = iframe.contentWindow;
        if (!win) return;
        win.focus();
        win.print();
      } finally {
        cleanup();
      }
    }, 350);
  };

  iframe.src = url;
  return true;
}

export async function openFiscalReceiptPdf(
  receipt: PosSaleDetail,
  firm: FirmBranding,
  format: ReceiptPdfFormat = 'a4',
): Promise<boolean> {
  const blob = await buildFiscalReceiptPdfBlob(receipt, firm, format);
  return openPdfBlobInNewTab(blob, fiscalReceiptPdfFilename(receipt));
}

export async function downloadFiscalReceiptPdf(
  receipt: PosSaleDetail,
  firm: FirmBranding,
  filename?: string,
  format: ReceiptPdfFormat = 'a4',
) {
  const blob = await buildFiscalReceiptPdfBlob(receipt, firm, format);
  const name = filename ?? fiscalReceiptPdfFilename(receipt);
  const file = new File([blob], name, { type: 'application/pdf' });
  const url = URL.createObjectURL(file);
  const a = document.createElement('a');
  a.href = url;
  a.download = name;
  a.click();
  URL.revokeObjectURL(url);
}
