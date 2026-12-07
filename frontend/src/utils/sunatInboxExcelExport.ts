import ExcelJS from 'exceljs';
import { saveAs } from 'file-saver';
import type { SunatInboxCaptureSlot, SunatInboxExportRow, SunatInboxMailboxSide, SunatInboxWeekOption } from '../services/sunatInbox';
import { mailboxSideStatusLabel, mailboxStatusLabel } from '../components/activity/sunatInboxConfig';
import { timelinessLabel } from '../components/activity/timelinessConfig';
import { summarizeMailboxSlots } from './mailboxCaptureUtils';
import { BUZON_CUT } from '../components/activity/buzonCut';

const DAY_NAMES = ['DOMINGO', 'LUNES', 'MARTES', 'MIERCOLES', 'JUEVES', 'VIERNES', 'SABADO'];

const HEADER_FILL: ExcelJS.Fill = { type: 'pattern', pattern: 'solid', fgColor: { argb: 'FF1E293B' } };
const HEADER_FONT: Partial<ExcelJS.Font> = { bold: true, color: { argb: 'FFFFFFFF' }, size: 10 };
const SUPERVISOR_LABEL_FILL: ExcelJS.Fill = { type: 'pattern', pattern: 'solid', fgColor: { argb: 'FF000000' } };
const THIN_BORDER: Partial<ExcelJS.Borders> = {
  top: { style: 'thin', color: { argb: 'FFCBD5E1' } },
  left: { style: 'thin', color: { argb: 'FFCBD5E1' } },
  bottom: { style: 'thin', color: { argb: 'FFCBD5E1' } },
  right: { style: 'thin', color: { argb: 'FFCBD5E1' } },
};

/**
 * Paleta de los demás reportes (PDT 601/621, Detracciones…): verde entregado a tiempo, celeste entregado fuera de plazo,
 * naranja pendiente y rosado suspendida; además rojo vencido (la pantalla lo marca en rojo) y gris «no corresponde».
 */
export const MAILBOX_EXCEL_FILL = {
  aTiempo: 'FFDCFCE7',
  fueraDePlazo: 'FFE0F2FE',
  pendiente: 'FFFFEDD5',
  vencido: 'FFFCA5A5',
  observado: 'FFFDBA74',
  suspendida: 'FFFEE2E2',
  noCorresponde: 'FFE2E8F0',
} as const;

export type MailboxExcelCompanyFlags = { suspendida?: boolean; noCorresponde?: boolean };

/** Texto y color de una captura: el estado y la puntualidad que muestra la lista (dos líneas). Sin color si no tiene plazo. */
export function mailboxExcelCell(side: SunatInboxMailboxSide | undefined, flags: MailboxExcelCompanyFlags): { text: string; argb?: string } {
  if (flags.suspendida) return { text: 'SUSPENDIDA', argb: MAILBOX_EXCEL_FILL.suspendida };
  if (flags.noCorresponde) return { text: 'NO CORRESPONDE', argb: MAILBOX_EXCEL_FILL.noCorresponde };

  // SUNAT según las notificaciones del buzón: el estado del corte y el mismo color de puntualidad.
  if (side?.buzon) {
    if (side.buzon === 'no_aplica') return { text: '—' };
    const code = side.timeliness?.timeliness;
    const byCode: Record<string, string> = {
      on_time: MAILBOX_EXCEL_FILL.aTiempo,
      late: MAILBOX_EXCEL_FILL.fueraDePlazo,
      missing: MAILBOX_EXCEL_FILL.vencido,
      pending: MAILBOX_EXCEL_FILL.pendiente,
    };
    return { text: BUZON_CUT[side.buzon].label.toUpperCase(), argb: code ? byCode[code] : undefined };
  }

  const raw = (side?.status ?? '').trim().toLowerCase();
  const status = ['cargado', 'verificado', 'observado'].includes(raw) ? raw : 'pendiente';
  const code = side?.timeliness?.timeliness;
  const statusText = mailboxSideStatusLabel(status);
  const timelinessText = code ? timelinessLabel(code) : '';
  const lines = timelinessText && timelinessText !== statusText ? [statusText, timelinessText] : [statusText];
  const text = lines.join('\n').toUpperCase();

  let argb: string | undefined;
  if (status === 'observado') argb = MAILBOX_EXCEL_FILL.observado;
  else if (code === 'on_time') argb = MAILBOX_EXCEL_FILL.aTiempo;
  else if (code === 'late') argb = MAILBOX_EXCEL_FILL.fueraDePlazo;
  else if (code === 'missing') argb = MAILBOX_EXCEL_FILL.vencido;
  else if (code === 'pending') argb = MAILBOX_EXCEL_FILL.pendiente;
  return { text, argb };
}

/** El «Resumen» de la fila, igual que la columna de la lista. */
export function mailboxExcelSummary(slots: SunatInboxCaptureSlot[], flags: MailboxExcelCompanyFlags): string {
  if (flags.suspendida) return 'SUSPENDIDA';
  if (flags.noCorresponde) return 'NO CORRESPONDE';
  return mailboxStatusLabel(summarizeMailboxSlots(slots)).toUpperCase();
}

function solid(argb: string): ExcelJS.Fill {
  return { type: 'pattern', pattern: 'solid', fgColor: { argb } };
}

type ReportColumn = {
  weekStart: string;
  slotIndex: number;
  headerLabel: string;
  sortKey: string;
};

function parseDateOnly(value: string): Date | null {
  const trimmed = value.trim();
  if (!trimmed) return null;
  const d = new Date(trimmed);
  if (!Number.isNaN(d.getTime())) return d;
  const m = trimmed.match(/^(\d{4})-(\d{2})-(\d{2})/);
  if (!m) return null;
  return new Date(Number(m[1]), Number(m[2]) - 1, Number(m[3]));
}

function formatDueDateHeader(dueAt?: string, weekStart?: string, slotIndex = 1, capturesPerWeek = 2): string {
  let date = dueAt ? parseDateOnly(dueAt) : null;
  if (!date && weekStart) {
    const parts = weekStart.split('-');
    if (parts.length === 3) {
      const ws = new Date(Number(parts[0]), Number(parts[1]) - 1, Number(parts[2]));
      if (capturesPerWeek <= 1) {
        date = ws;
      } else {
        const span = 6;
        const offset = ((slotIndex - 1) * span) / (capturesPerWeek - 1);
        const d = new Date(ws);
        d.setDate(d.getDate() + Math.min(span, Math.round(offset)));
        date = d;
      }
    }
  }
  if (!date) return `CARGA ${slotIndex}`;
  const day = DAY_NAMES[date.getDay()];
  const dd = String(date.getDate()).padStart(2, '0');
  const mm = String(date.getMonth() + 1).padStart(2, '0');
  const yy = String(date.getFullYear()).slice(-2);
  return `${day} ${dd}/${mm}/${yy}`;
}

function buildReportColumns(
  weeks: SunatInboxWeekOption[],
  rows: SunatInboxExportRow[],
  capturesPerWeek: number,
): ReportColumn[] {
  const cols: ReportColumn[] = [];
  for (const week of weeks) {
    for (let slotIndex = 1; slotIndex <= capturesPerWeek; slotIndex++) {
      let dueAt = '';
      for (const row of rows) {
        const slot = row.weeks[week.week_start]?.find((s) => s.slot_index === slotIndex);
        if (slot?.sunat?.timeliness?.due_at) {
          dueAt = slot.sunat.timeliness.due_at;
          break;
        }
        if (slot?.sunafil?.timeliness?.due_at) {
          dueAt = slot.sunafil.timeliness.due_at;
          break;
        }
      }
      const headerLabel = formatDueDateHeader(dueAt, week.week_start, slotIndex, capturesPerWeek);
      const sortKey = dueAt || `${week.week_start}#${slotIndex}`;
      cols.push({ weekStart: week.week_start, slotIndex, headerLabel, sortKey });
    }
  }
  cols.sort((a, b) => a.sortKey.localeCompare(b.sortKey) || a.slotIndex - b.slotIndex);
  return cols;
}

function findSlot(slots: SunatInboxCaptureSlot[] | undefined, slotIndex: number): SunatInboxCaptureSlot | undefined {
  return slots?.find((s) => s.slot_index === slotIndex);
}

function styleCell(cell: ExcelJS.Cell, fill?: ExcelJS.Fill) {
  cell.border = THIN_BORDER;
  cell.alignment = { vertical: 'middle', horizontal: 'center' };
  if (fill) cell.fill = fill;
}

function applyHeaderRow(row: ExcelJS.Row, colCount: number) {
  for (let c = 1; c <= colCount; c++) {
    const cell = row.getCell(c);
    cell.fill = HEADER_FILL;
    cell.font = HEADER_FONT;
    cell.border = THIN_BORDER;
    cell.alignment = { vertical: 'middle', horizontal: 'center', wrapText: true };
  }
}

export async function exportSunatInboxReportExcel(options: {
  periodYm: string;
  weeks: SunatInboxWeekOption[];
  rows: SunatInboxExportRow[];
  capturesPerWeek: number;
  workspace: 'supervisor' | 'assistant';
  /** 'week' cuando el backend ya restringió `weeks`/`rows` a una sola semana (igual que la tabla en
   * modo semana); 'month' para el reporte de todas las semanas del periodo. Solo afecta el subtítulo
   * y el nombre de archivo — la estructura de columnas ya sigue naturalmente el largo de `weeks`. */
  scope: 'week' | 'month';
}): Promise<void> {
  const { periodYm, weeks, rows, capturesPerWeek, workspace, scope } = options;
  if (rows.length === 0) {
    throw new Error('No hay datos para exportar.');
  }
  const columns = buildReportColumns(weeks, rows, capturesPerWeek);

  const workbook = new ExcelJS.Workbook();
  const sheet = workbook.addWorksheet('Buzones SUNAT-SUNAFIL');
  // NRO, CÓDIGO, RUC, RAZÓN SOCIAL, ASISTENTE, RESUMEN — mismas columnas que la tabla en pantalla.
  const fixedCols = 6;
  const totalCols = fixedCols + columns.length * 2;

  sheet.mergeCells(1, 1, 1, totalCols);
  const titleCell = sheet.getCell(1, 1);
  titleCell.value = `REPORTE BUZONES SUNAT / SUNAFIL — ${periodYm}`;
  titleCell.font = { size: 14, bold: true };
  titleCell.alignment = { horizontal: 'left' };

  const periodParts = periodYm.split('-');
  let periodLabel = periodYm;
  if (periodParts.length === 2) {
    const y = Number(periodParts[0]);
    const m = Number(periodParts[1]) - 1;
    if (Number.isFinite(y) && Number.isFinite(m)) {
      const first = new Date(y, m, 1);
      const last = new Date(y, m + 1, 0);
      const fmt = (d: Date) =>
        `${String(d.getDate()).padStart(2, '0')}/${String(d.getMonth() + 1).padStart(2, '0')}/${d.getFullYear()}`;
      periodLabel = `${fmt(first)} – ${fmt(last)}`;
    }
  }
  const scopeLabel =
    scope === 'week' && weeks.length === 1
      ? `Semana ${weeks[0].week_index}${weeks[0].date_range ? ` (${weeks[0].date_range})` : ''}`
      : `Mes completo (${weeks.length} semana${weeks.length === 1 ? '' : 's'})`;
  sheet.mergeCells(2, 1, 2, totalCols);
  sheet.getCell(2, 1).value =
    `Periodo: ${periodLabel} · Alcance: ${scopeLabel} · Vista: ${workspace === 'assistant' ? 'Asistente' : 'Supervisor'} · ${rows.length} empresa${rows.length === 1 ? '' : 's'}`;
  sheet.getCell(2, 1).font = { size: 10, color: { argb: 'FF64748B' } };

  let rowIdx = 4;
  const supervisors = [...new Set(rows.map((r) => (r.supervisor_username || 'SIN SUPERVISOR').trim().toUpperCase()))].sort(
    (a, b) => a.localeCompare(b),
  );

  for (const supervisor of supervisors) {
    const group = rows
      .filter((r) => (r.supervisor_username || 'SIN SUPERVISOR').trim().toUpperCase() === supervisor)
      .sort((a, b) => (a.code || '').localeCompare(b.code || '') || a.business_name.localeCompare(b.business_name));
    if (group.length === 0) continue;

    const supLabel = sheet.getCell(rowIdx, 1);
    supLabel.value = 'SUPERVISOR:';
    supLabel.fill = SUPERVISOR_LABEL_FILL;
    supLabel.font = HEADER_FONT;
    supLabel.border = THIN_BORDER;

    sheet.mergeCells(rowIdx, 2, rowIdx, totalCols);
    const supName = sheet.getCell(rowIdx, 2);
    supName.value = `${supervisor} (${group.length} empresa${group.length === 1 ? '' : 's'})`;
    supName.font = { bold: true, size: 11 };
    supName.border = THIN_BORDER;
    supName.alignment = { horizontal: 'left', vertical: 'middle' };
    rowIdx += 1;

    const headerRow1 = sheet.getRow(rowIdx);
    headerRow1.getCell(1).value = 'NRO';
    headerRow1.getCell(2).value = 'CÓDIGO';
    headerRow1.getCell(3).value = 'RUC';
    headerRow1.getCell(4).value = 'RAZÓN SOCIAL';
    headerRow1.getCell(5).value = 'ASISTENTE';
    headerRow1.getCell(6).value = 'RESUMEN';
    for (let i = 0; i < columns.length; i++) {
      const startCol = fixedCols + i * 2 + 1;
      sheet.mergeCells(rowIdx, startCol, rowIdx, startCol + 1);
      headerRow1.getCell(startCol).value = columns[i].headerLabel;
    }
    applyHeaderRow(headerRow1, totalCols);
    rowIdx += 1;

    const headerRow2 = sheet.getRow(rowIdx);
    for (let c = 1; c <= fixedCols; c++) headerRow2.getCell(c).value = '';
    for (let i = 0; i < columns.length; i++) {
      const startCol = fixedCols + i * 2 + 1;
      headerRow2.getCell(startCol).value = 'SUNAT';
      headerRow2.getCell(startCol + 1).value = 'SUNAFIL';
    }
    applyHeaderRow(headerRow2, totalCols);
    rowIdx += 1;

    // Las columnas fijas (NRO, CÓDIGO, RUC, RAZÓN SOCIAL, ASISTENTE, RESUMEN) ocupan ambas filas de cabecera.
    for (let c = 1; c <= fixedCols; c++) {
      sheet.mergeCells(rowIdx - 2, c, rowIdx - 1, c);
    }

    let nro = 0;
    for (const row of group) {
      nro += 1;
      const dataRow = sheet.getRow(rowIdx);
      dataRow.getCell(1).value = nro;
      dataRow.getCell(2).value = row.code || '—';
      dataRow.getCell(3).value = row.ruc || '—';
      dataRow.getCell(4).value = row.business_name || '—';
      dataRow.getCell(4).alignment = { horizontal: 'left', vertical: 'middle' };
      dataRow.getCell(5).value = row.assistant_username || 'SIN ASIGNAR';
      dataRow.getCell(5).alignment = { horizontal: 'left', vertical: 'middle' };
      const flags = { suspendida: !!row.suspendida, noCorresponde: !!row.no_corresponde };
      // Suspendida o «No corresponde» colorean toda la fila, como en los demás reportes.
      const rowArgb = flags.suspendida ? MAILBOX_EXCEL_FILL.suspendida : flags.noCorresponde ? MAILBOX_EXCEL_FILL.noCorresponde : undefined;
      const rowFill = rowArgb ? solid(rowArgb) : undefined;
      dataRow.getCell(6).value = mailboxExcelSummary(columns.flatMap((c) => findSlot(row.weeks[c.weekStart], c.slotIndex) ?? []), flags);
      for (let c = 1; c <= fixedCols; c++) styleCell(dataRow.getCell(c), rowFill);
      for (const c of [4, 5]) dataRow.getCell(c).alignment = { vertical: 'middle', horizontal: 'left' };

      for (let i = 0; i < columns.length; i++) {
        const col = columns[i];
        const slot = findSlot(row.weeks[col.weekStart], col.slotIndex);
        const startCol = fixedCols + i * 2 + 1;
        [slot?.sunat, slot?.sunafil].forEach((side, k) => {
          const cell = dataRow.getCell(startCol + k);
          const view = mailboxExcelCell(side, flags);
          cell.value = view.text;
          styleCell(cell, view.argb ? solid(view.argb) : undefined);
          cell.alignment = { vertical: 'middle', horizontal: 'center', wrapText: true };
          cell.font = { bold: true, size: 9 };
        });
      }
      dataRow.height = 26;
      rowIdx += 1;
    }

    rowIdx += 1;
  }

  sheet.getColumn(1).width = 6;
  sheet.getColumn(2).width = 12;
  sheet.getColumn(3).width = 13;
  sheet.getColumn(4).width = 32;
  sheet.getColumn(5).width = 18;
  sheet.getColumn(6).width = 18;
  for (let c = fixedCols + 1; c <= totalCols; c++) {
    sheet.getColumn(c).width = 17;
  }

  const scopeSuffix = scope === 'week' && weeks.length === 1 ? `-semana${weeks[0].week_index}` : '-mes-completo';
  const buffer = await workbook.xlsx.writeBuffer();
  saveAs(
    new Blob([buffer], { type: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet' }),
    `reporte-buzones-sunat-${workspace}-${periodYm}${scopeSuffix}.xlsx`,
  );
}
