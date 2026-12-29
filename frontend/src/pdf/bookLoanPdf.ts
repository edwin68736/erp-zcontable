import { PDFDocument, StandardFonts, rgb, type PDFFont, type PDFPage } from 'pdf-lib';
import type { BookFirm, Loan } from '../services/books';
import { RELATION_LABEL, type PersonRelation } from '../services/books';
import { resolveBackendUrl } from '../api/client';
import { loadLogoDataUrlForPdf } from '../utils/pdfLogo';

/** Cargo de entrega de libros (A4): datos de quien retira, libros con su folio de salida, fecha de devolución y firma. */

const A4: [number, number] = [595.28, 841.89];
const M = 48;

function safe(text: string): string {
  // eslint-disable-next-line no-control-regex
  return (text ?? '').replace(/[^\x20-\x7E\u00A0-\u00FF]/g, '');
}

function wrap(text: string, font: PDFFont, size: number, maxWidth: number): string[] {
  const out: string[] = [];
  let line = '';
  for (const word of safe(text).split(/\s+/).filter(Boolean)) {
    const next = line ? `${line} ${word}` : word;
    if (font.widthOfTextAtSize(next, size) <= maxWidth) line = next;
    else {
      if (line) out.push(line);
      line = word;
    }
  }
  if (line) out.push(line);
  return out;
}

function fmtDate(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toLocaleString('es-PE', { timeZone: 'America/Lima', day: '2-digit', month: '2-digit', year: 'numeric', hour: '2-digit', minute: '2-digit' });
}

function fmtDay(ymd: string): string {
  const [y, m, d] = ymd.split('-');
  return y && m && d ? `${d}/${m}/${y}` : ymd;
}

export async function buildBookLoanPdf(loan: Loan, firm: BookFirm | null): Promise<Blob> {
  const doc = await PDFDocument.create();
  const bold = await doc.embedFont(StandardFonts.HelveticaBold);
  const regular = await doc.embedFont(StandardFonts.Helvetica);
  let page: PDFPage = doc.addPage(A4);
  const innerW = A4[0] - 2 * M;
  let y = A4[1] - M;

  const text = (t: string, x: number, size: number, font: PDFFont = regular, color = rgb(0.1, 0.1, 0.1)) =>
    page.drawText(safe(t), { x, y, size, font, color });

  // Encabezado: logo (si existe) y nombre del estudio.
  let textX = M;
  if (firm?.logo_url) {
    try {
      const dataUrl = await loadLogoDataUrlForPdf(resolveBackendUrl(firm.logo_url));
      if (dataUrl) {
        const img = await doc.embedPng(dataUrl);
        const h = 44;
        const w = Math.min(120, (img.width / img.height) * h);
        page.drawImage(img, { x: M, y: y - h + 6, width: w, height: h });
        textX = M + w + 12;
      }
    } catch {
      /* sin logo */
    }
  }
  text(firm?.name || 'Estudio contable', textX, 14, bold);
  y -= 16;
  if (firm?.ruc) text(`RUC ${firm.ruc}`, textX, 9);
  y -= 34;

  const title = 'CARGO DE ENTREGA DE LIBROS';
  page.drawText(title, { x: M + (innerW - bold.widthOfTextAtSize(title, 15)) / 2, y, size: 15, font: bold });
  y -= 16;
  const sub = `N° ${loan.code}`;
  page.drawText(sub, { x: M + (innerW - regular.widthOfTextAtSize(sub, 10)) / 2, y, size: 10, font: regular });
  y -= 26;

  const row = (label: string, value: string) => {
    text(`${label}:`, M, 9.5, bold);
    const lines = wrap(value || '—', regular, 9.5, innerW - 130);
    lines.forEach((ln, i) => {
      page.drawText(ln, { x: M + 130, y: y - i * 13, size: 9.5, font: regular });
    });
    y -= Math.max(1, lines.length) * 13 + 3;
  };

  row('Empresa', `${loan.company_name} (RUC ${loan.company_ruc})`);
  row('Fecha de entrega', fmtDate(loan.delivered_at));
  row('Entregado por', loan.delivered_by_name);
  y -= 4;
  row('Retira', loan.person_name);
  row('Documento', loan.person_document);
  row('Relación con la empresa', RELATION_LABEL[loan.person_relation as PersonRelation] ?? loan.person_relation);
  row('Teléfono', loan.person_phone);
  row('Motivo', loan.purpose);
  page.drawRectangle({ x: M, y: y - 6, width: innerW, height: 20, color: rgb(0.93, 0.97, 0.94) });
  y -= 1;
  text(`Fecha comprometida de devolución: ${fmtDay(loan.due_date)}`, M + 8, 10.5, bold);
  y -= 30;

  // Tabla de libros.
  const cols = [M, M + 120, M + 330, M + 420, M + 480];
  const heads = ['Código', 'Libro', 'Periodo', 'Folios', 'Folio de salida'];
  page.drawRectangle({ x: M, y: y - 5, width: innerW, height: 18, color: rgb(0.9, 0.9, 0.9) });
  heads.forEach((h, i) => page.drawText(h, { x: cols[i] + 3, y, size: 8.5, font: bold }));
  y -= 20;
  for (const it of loan.items ?? []) {
    if (y < 220) {
      page = doc.addPage(A4);
      y = A4[1] - M;
    }
    const name = [it.type_name, it.volume].filter(Boolean).join(' · ');
    page.drawText(safe(it.barcode), { x: cols[0] + 3, y, size: 8.5, font: regular });
    page.drawText(wrap(name, regular, 8.5, 205)[0] ?? '', { x: cols[1] + 3, y, size: 8.5, font: regular });
    page.drawText(safe(it.period), { x: cols[2] + 3, y, size: 8.5, font: regular });
    page.drawText(it.total_folios > 0 ? String(it.total_folios) : '—', { x: cols[3] + 3, y, size: 8.5, font: regular });
    page.drawText(String(it.folio_out), { x: cols[4] + 3, y, size: 8.5, font: regular });
    y -= 15;
    page.drawLine({ start: { x: M, y: y + 10 }, end: { x: M + innerW, y: y + 10 }, thickness: 0.4, color: rgb(0.8, 0.8, 0.8) });
  }
  y -= 12;

  if (loan.notes) {
    text('Observaciones:', M, 9.5, bold);
    y -= 13;
    for (const ln of wrap(loan.notes, regular, 9.5, innerW)) {
      text(ln, M, 9.5);
      y -= 12;
    }
    y -= 6;
  }

  const decl =
    'Declaro haber recibido los libros contables detallados, en buen estado, y me comprometo a devolverlos en la fecha ' +
    'indicada con las hojas y folios completos, sin enmendaduras ni hojas faltantes.';
  for (const ln of wrap(decl, regular, 9, innerW)) {
    text(ln, M, 9);
    y -= 12;
  }

  if (y < 150) {
    page = doc.addPage(A4);
    y = A4[1] - M;
  }
  y -= 70;
  // Firma tomada en pantalla.
  try {
    const sig = loan.signature_url ? await loadLogoDataUrlForPdf(resolveBackendUrl(loan.signature_url)) : null;
    if (sig) {
      const img = await doc.embedPng(sig);
      const h = 60;
      const w = Math.min(180, (img.width / img.height) * h);
      page.drawImage(img, { x: M + 10, y, width: w, height: h });
    }
  } catch {
    /* si la firma no carga, queda la línea para firmar a mano */
  }
  page.drawLine({ start: { x: M, y }, end: { x: M + 210, y }, thickness: 0.8 });
  page.drawLine({ start: { x: A4[0] - M - 210, y }, end: { x: A4[0] - M, y }, thickness: 0.8 });
  page.drawText(safe(loan.person_name), { x: M, y: y - 12, size: 9, font: bold });
  page.drawText(safe(loan.person_document ? `DNI/Doc. ${loan.person_document}` : 'Recibí conforme'), { x: M, y: y - 24, size: 8.5, font: regular });
  page.drawText('Entregó', { x: A4[0] - M - 210, y: y - 12, size: 9, font: bold });
  page.drawText(safe(loan.delivered_by_name), { x: A4[0] - M - 210, y: y - 24, size: 8.5, font: regular });

  const bytes = await doc.save();
  return new Blob([bytes as BlobPart], { type: 'application/pdf' });
}
