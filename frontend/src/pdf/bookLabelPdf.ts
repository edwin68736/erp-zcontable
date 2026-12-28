import { PDFDocument, StandardFonts, rgb, type PDFFont } from 'pdf-lib';
import { barcodeCanvas } from '../utils/barcode';

/** Etiquetas de código de barras para ticketera térmica (203 dpi ≈ 8 puntos por mm). Una etiqueta por página. */

export type LabelWidthMm = 80 | 58;

export const LABEL_SIZES: Record<LabelWidthMm, { widthMm: number; heightMm: number; marginMm: number; label: string }> = {
  80: { widthMm: 80, heightMm: 42, marginMm: 4, label: 'Rollo de 80 mm' },
  58: { widthMm: 58, heightMm: 38, marginMm: 3, label: 'Rollo de 58 mm' },
};

export interface BookLabel {
  barcode: string;
  companyName: string;
  typeName: string;
  volume: string;
  period: string;
  totalFolios: number;
}

const PT_PER_MM = 72 / 25.4;
const DOTS_PER_MM = 8;
const mm = (v: number) => v * PT_PER_MM;

/** Recorta con «…» para que el texto quepa en el ancho dado. */
function fit(text: string, font: PDFFont, size: number, maxWidth: number): string {
  if (font.widthOfTextAtSize(text, size) <= maxWidth) return text;
  let t = text;
  while (t.length > 1 && font.widthOfTextAtSize(`${t}…`, size) > maxWidth) t = t.slice(0, -1);
  return `${t.trimEnd()}…`;
}

/** Quita lo que la fuente estándar del PDF no sabe dibujar (la ñ y las tildes sí). */
function safe(text: string): string {
  // eslint-disable-next-line no-control-regex
  return text.replace(/[^\x20-\x7E\u00A0-\u00FF]/g, '');
}

export async function buildBookLabelsPdf(labels: BookLabel[], width: LabelWidthMm): Promise<Blob> {
  const size = LABEL_SIZES[width];
  const doc = await PDFDocument.create();
  const bold = await doc.embedFont(StandardFonts.HelveticaBold);
  const regular = await doc.embedFont(StandardFonts.Helvetica);
  const W = mm(size.widthMm);
  const H = mm(size.heightMm);
  const M = mm(size.marginMm);
  const innerW = W - 2 * M;
  const innerDots = Math.floor((size.widthMm - 2 * size.marginMm) * DOTS_PER_MM);

  for (const l of labels) {
    const page = doc.addPage([W, H]);
    // La barra más fina en puntos enteros de la impresora: el lector la distingue mejor.
    const base = barcodeCanvas(l.barcode, { moduleWidth: 1, height: 1 });
    const k = Math.max(1, Math.min(4, Math.floor(innerDots / base.width)));
    const canvas = barcodeCanvas(l.barcode, { moduleWidth: k, height: Math.round(11 * DOTS_PER_MM) });
    const png = await doc.embedPng(canvas.toDataURL('image/png'));
    const imgW = Math.min(canvas.width / DOTS_PER_MM, size.widthMm - 2 * size.marginMm);
    const imgH = canvas.height / DOTS_PER_MM;

    let y = H - M;
    const company = fit(safe(l.companyName.toUpperCase()), bold, 8, innerW);
    y -= 8;
    page.drawText(company, { x: M, y, size: 8, font: bold, color: rgb(0, 0, 0) });

    const detail = [l.typeName, l.volume, l.period && `Periodo ${l.period}`, l.totalFolios > 0 && `${l.totalFolios} folios`].filter(Boolean).join(' · ');
    y -= 9;
    page.drawText(fit(safe(detail), regular, 7, innerW), { x: M, y, size: 7, font: regular, color: rgb(0, 0, 0) });

    y -= mm(1.5) + mm(imgH);
    page.drawImage(png, { x: M + (innerW - mm(imgW)) / 2, y, width: mm(imgW), height: mm(imgH) });

    const code = safe(l.barcode);
    const cw = bold.widthOfTextAtSize(code, 9);
    page.drawText(code, { x: M + (innerW - cw) / 2, y: y - 11, size: 9, font: bold, color: rgb(0, 0, 0) });
  }
  const bytes = await doc.save();
  return new Blob([bytes as BlobPart], { type: 'application/pdf' });
}
