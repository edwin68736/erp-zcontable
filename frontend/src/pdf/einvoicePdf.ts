import QRCode from 'qrcode';
import type { PDFDocument, PDFFont, PDFImage, PDFPage } from 'pdf-lib';
import { rgb } from 'pdf-lib';
import type { PosSaleDetail } from '../services/posSales';

/**
 * Datos de boleta/factura electrónica que se imprimen en el PDF: el QR (texto exacto de SUNAT, anexo A de la RS
 * 113-2018) y el valor resumen (hash del XML firmado). Ambos se congelan al firmar: el PDF es el mismo antes y después
 * de que SUNAT responda y nunca cambia después.
 */
export interface EInvoicePdfData {
  image: PDFImage;
  hash: string;
  /** «FACTURA», «BOLETA» o «NOTA DE CRÉDITO». */
  kindLabel: string;
  /** Nombre completo del comprobante para la leyenda: «BOLETA DE VENTA ELECTRÓNICA», «NOTA DE CRÉDITO ELECTRÓNICA»… */
  fullLabel: string;
}

/** Comprobante electrónico que todavía no tiene hash: el PDF definitivo aún no se puede imprimir. */
export class EInvoiceNotReadyError extends Error {
  constructor() {
    super('El comprobante se está firmando. El PDF estará listo en unos segundos.');
    this.name = 'EInvoiceNotReadyError';
  }
}

/** Alto del bloque (QR + textos) en hojas A4/A5, en puntos. */
export const EINVOICE_SHEET_QR = 80;
export const EINVOICE_SHEET_BLOCK_H = 86;
/** QR del ticket de 80 mm. */
export const EINVOICE_TICKET_QR = 100;
export const EINVOICE_TICKET_BLOCK_H = 150;

const INK = rgb(0.08, 0.08, 0.08);

/** Los comprobantes que van a SUNAT tienen estado de envío; los internos (notas de venta, series internas) no. */
export function isElectronicReceipt(receipt: Pick<PosSaleDetail, 'einvoice_status'>): boolean {
  return Boolean(receipt.einvoice_status);
}

/** PNG del QR con corrección de error nivel Q (la que exige SUNAT). */
export async function einvoiceQrPng(text: string, width = 360): Promise<Uint8Array> {
  const url = await QRCode.toDataURL(text, { errorCorrectionLevel: 'Q', margin: 1, width, type: 'image/png' });
  const b64 = url.slice(url.indexOf(',') + 1);
  const bin = atob(b64);
  const out = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i);
  return out;
}

/**
 * Devuelve null si el comprobante es interno; si es electrónico y aún no hay hash, lanza EInvoiceNotReadyError
 * (nunca se imprime un PDF provisional ni con hash «0»).
 */
export async function loadEInvoicePdfData(doc: PDFDocument, receipt: PosSaleDetail): Promise<EInvoicePdfData | null> {
  if (!isElectronicReceipt(receipt)) return null;
  const hash = (receipt.sunat_hash ?? '').trim();
  const qr = (receipt.qr_data ?? '').trim();
  if (!hash || !qr) throw new EInvoiceNotReadyError();
  const image = await doc.embedPng(await einvoiceQrPng(qr));
  const code = (receipt.document_type_id ?? '').trim();
  if (code === '07') return { image, hash, kindLabel: 'NOTA DE CRÉDITO', fullLabel: 'NOTA DE CRÉDITO ELECTRÓNICA' };
  const kindLabel = code === '01' ? 'FACTURA' : 'BOLETA';
  return { image, hash, kindLabel, fullLabel: `${kindLabel} DE VENTA ELECTRÓNICA` };
}

function toTop(page: PDFPage, y: number) {
  return page.getHeight() - y;
}

/** Bloque QR + leyenda + resumen en hojas A4/A5: QR a la izquierda, textos a su derecha. `top` = borde superior. */
export function drawEInvoiceSheetBlock(
  page: PDFPage,
  top: number,
  x: number,
  data: EInvoicePdfData,
  font: PDFFont,
  fontB: PDFFont,
) {
  const qr = EINVOICE_SHEET_QR;
  page.drawImage(data.image, { x, y: toTop(page, top + qr), width: qr, height: qr });
  const tx = x + qr + 12;
  page.drawText(`Representación impresa de la ${data.fullLabel}`, {
    x: tx,
    y: toTop(page, top + 14),
    size: 8,
    font: fontB,
    color: INK,
  });
  page.drawText('Resumen (hash):', { x: tx, y: toTop(page, top + 30), size: 7, font: fontB, color: INK });
  page.drawText(data.hash, { x: tx + 62, y: toTop(page, top + 30), size: 7, font, color: INK });
}

/** Bloque centrado para el ticket de 80 mm. */
export function drawEInvoiceTicketBlock(
  page: PDFPage,
  top: number,
  data: EInvoicePdfData,
  fontB: PDFFont,
  pageW: number,
) {
  const qr = EINVOICE_TICKET_QR;
  page.drawImage(data.image, { x: (pageW - qr) / 2, y: toTop(page, top + qr), width: qr, height: qr });
  const centered = (text: string, y: number, size: number) => {
    const w = fontB.widthOfTextAtSize(text, size);
    page.drawText(text, { x: (pageW - w) / 2, y: toTop(page, y), size, font: fontB, color: INK });
  };
  centered(`Representación impresa de la`, top + qr + 14, 6.5);
  centered(data.fullLabel, top + qr + 23, 6.5);
  centered('Resumen (hash):', top + qr + 34, 6.5);
  centered(data.hash, top + qr + 43, 6.5);
}
