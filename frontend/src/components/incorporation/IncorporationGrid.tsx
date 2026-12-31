/* eslint-disable @typescript-eslint/no-explicit-any */
import { useCallback, useEffect, useMemo, useRef } from 'react';
import { Editor, RevoGrid, type EditorType } from '@revolist/react-datagrid';
import type { ColumnRegular } from '@revolist/revogrid';
import { IncorporationConflict, incorporationService, type IncorporationFile, type IncorporationPlan, type Responsible, type UpdateFileInput } from '../../services/incorporation';
import { extractApiErrorMessage } from '../../utils/apiError';
import { formatAmount } from '../../utils/format';
import { notify } from '../../utils/notify';
import { DATE_PROPS, buildRow, dateInputToIso, daysClass, payClass, stageProp, statusValueClass, type GridRow } from './incorporationRows';
import './incorporationGrid.css';

/** Lista desplegable de una celda: la elección se guarda al instante. */
const SelectEditor = Editor(({ value, save, close, column }: EditorType) => {
  // La columna llega envuelta: sus opciones están en column.column (así lo entrega RevoGrid a los editores).
  const c = column as unknown as { options?: string[]; column?: { options?: string[] } };
  const options: string[] = c?.column?.options ?? c?.options ?? [];
  return (
    <select
      autoFocus
      defaultValue={String(value ?? '')}
      className="h-full w-full border border-primary-500 bg-white text-sm"
      onChange={(e) => save(e.target.value)}
      onBlur={() => close()}
      onKeyDown={(e) => {
        if (e.key === 'Escape') close();
      }}
    >
      <option value="" />
      {options.map((o) => (
        <option key={o} value={o}>
          {o}
        </option>
      ))}
    </select>
  );
});

interface Props {
  plan: IncorporationPlan;
  files: IncorporationFile[];
  responsibles: Responsible[];
  canEdit: boolean;
  height: number | string;
  /** Un expediente cambió en el servidor (guardado o conflicto): la pantalla reemplaza la fila. */
  onFileChanged: (file: IncorporationFile) => void;
  /** Algo falló: la pantalla vuelve a cargar la página para que la grilla muestre lo que hay en el servidor. */
  onReload: () => void;
  onOpen: (id: number) => void;
  onSaving: (pending: number) => void;
}

type Change = { id: number; prop: string; value: unknown };

/** Grilla tipo Excel de los expedientes de un plan: edición por celda, pegado de bloques y columnas fijas. */
const IncorporationGrid = ({ plan, files, responsibles, canEdit, height, onFileChanged, onReload, onOpen, onSaving }: Props) => {
  const stages = plan.stages;
  const rows = useMemo(() => files.map((f) => buildRow(f, stages)), [files, stages]);
  const filesRef = useRef(files);
  useEffect(() => {
    filesRef.current = files;
  }, [files]);
  const openRef = useRef(onOpen);
  useEffect(() => {
    openRef.current = onOpen;
  }, [onOpen]);

  const respByName = useMemo(() => new Map(responsibles.map((r) => [r.name, r.id])), [responsibles]);

  const columns = useMemo<ColumnRegular[]>(() => {
    const dead = (m: GridRow) => (m.status === 'abandonado' || m.status === 'anulado' ? 'inc-dead' : '');
    const lock = (p: any) => p.model?.status === 'anulado';
    const text = (prop: string, name: string, size: number, extra: Record<string, unknown> = {}) =>
      ({ prop, name, size, readonly: lock, cellProperties: ({ model }: any) => ({ class: dead(model) }), ...extra }) as unknown as ColumnRegular;
    const select = (prop: string, name: string, size: number, options: string[], colorize = true) =>
      ({
        prop, name, size, editor: SelectEditor, options, readonly: lock,
        cellProperties: ({ model }: any) => ({ class: dead(model) || (colorize ? statusValueClass(model[prop]) : '') }),
      }) as unknown as ColumnRegular;

    const cols: ColumnRegular[] = [
      {
        prop: 'open', name: '', size: 78, readonly: true, pin: 'colPinStart',
        cellTemplate: (h: any, { model }: any) => h('button', { class: 'inc-open', type: 'button', onClick: () => openRef.current(model.id) }, 'Ficha'),
      } as unknown as ColumnRegular,
      text('code', 'N.º', 90, { readonly: true, pin: 'colPinStart', cellTemplate: (h: any, { model }: any) => h('span', { class: 'inc-code' }, model.code) }),
      text('business_name', 'RAZÓN SOCIAL', 240, { pin: 'colPinStart' }),
      text('province', 'CIUDAD', 110),
      text('opened_at_v', 'APERTURA', 100),
    ];
    for (const s of stages) {
      const name = s.name.toUpperCase();
      if (s.field === 'capital') {
        cols.push(text('capital', name, 110, {
          cellTemplate: (h: any, { model }: any) => h('span', {}, model.capital === '' || model.capital == null ? '' : formatAmount(model.capital as number)),
        }));
      } else if (s.field === 'finished_at') {
        cols.push(text('finished_at_v', name, 110));
      } else if (s.field) {
        cols.push(text(s.field, name, 130));
      } else if (s.kind === 'status') {
        cols.push(select(stageProp(s.key), name, 140, s.options));
      } else {
        cols.push(text(stageProp(s.key), name, 120));
      }
    }
    const amountCell = (prop: string) => (h: any, { model }: any) => h('span', {}, model[prop] === '' || model[prop] == null ? '' : formatAmount(model[prop] as number));
    cols.push(
      text('base_price', 'COSTO BASE', 110, { cellTemplate: amountCell('base_price') }),
      { prop: 'paid', name: 'COBRADO', size: 100, readonly: true, cellTemplate: amountCell('paid'), cellProperties: ({ model }: any) => ({ class: dead(model) }) } as unknown as ColumnRegular,
      { prop: 'balance', name: 'SALDO', size: 100, readonly: true, cellTemplate: amountCell('balance'), cellProperties: ({ model }: any) => ({ class: dead(model) }) } as unknown as ColumnRegular,
      { prop: 'pay_label', name: 'COBRO', size: 120, readonly: true, cellProperties: ({ model }: any) => ({ class: dead(model) || payClass(model.pay_status) }) } as unknown as ColumnRegular,
      { prop: 'expenses_label', name: 'EGRESOS', size: 120, readonly: true, cellProperties: ({ model }: any) => ({ class: dead(model) || (model._file.money.expenses_confirmed ? '' : 'inc-warn') }) } as unknown as ColumnRegular,
      {
        prop: 'days_view', name: 'PLAZO (d)', size: 90, readonly: true,
        cellProperties: ({ model }: any) => ({ class: dead(model) || daysClass(model) }),
      } as unknown as ColumnRegular,
      select('responsible_name', 'RESPONSABLE', 130, responsibles.map((r) => r.name), false),
      { prop: 'applicant_name', name: 'SOLICITANTE', size: 160, readonly: true } as unknown as ColumnRegular,
      {
        prop: 'company_label', name: 'EMPRESA EN EL ERP', size: 200, readonly: true,
        cellTemplate: (h: any, { model }: any) => h('span', { class: model.company_label ? 'inc-chip' : 'inc-chip inc-chip-muted' }, model.company_label || 'sin empresa'),
      } as unknown as ColumnRegular,
      {
        prop: 'other_files', name: 'OTROS TRÁMITES', size: 110, readonly: true,
        cellTemplate: (h: any, { model }: any) => (model.other_files > 0 ? h('span', { class: 'inc-chip' }, `${model.other_files} más`) : h('span', {}, '—')),
      } as unknown as ColumnRegular,
      {
        prop: 'status', name: 'ESTADO', size: 110, readonly: true,
        cellTemplate: (h: any, { model }: any) => h('span', {}, ({ en_curso: 'En curso', terminado: 'Terminado', abandonado: 'Abandonado', anulado: 'Anulado' } as Record<string, string>)[model.status] ?? model.status),
      } as unknown as ColumnRegular,
    );
    return cols;
  }, [stages, responsibles]);

  // Un guardado a la vez por expediente: cada uno parte de la versión que dejó el anterior (si no, chocaría consigo mismo).
  const queues = useRef(new Map<number, Promise<void>>());
  const pending = useRef(0);

  const toRequest = useCallback(
    (changes: Change[]): UpdateFileInput | string => {
      const fields: Record<string, string | number | null> = {};
      const st: Record<string, string> = {};
      for (const { prop, value } of changes) {
        const v = value == null ? '' : String(value);
        if (prop === 'responsible_name') {
          const id = respByName.get(v);
          if (!id) return 'Elija un responsable de la lista.';
          fields.responsible_id = id;
        } else if (DATE_PROPS.has(prop)) {
          fields[prop === 'opened_at_v' ? 'opened_at' : 'finished_at'] = dateInputToIso(v);
        } else if (prop.startsWith('s_')) {
          st[prop.slice(2)] = v;
        } else if (['business_name', 'province', 'capital', 'ruc', 'base_price'].includes(prop)) {
          fields[prop] = v;
        } else {
          return `La columna «${prop}» no se puede editar.`;
        }
      }
      return { version: 0, fields: Object.keys(fields).length ? fields : undefined, stages: Object.keys(st).length ? st : undefined };
    },
    [respByName],
  );

  const saveRow = useCallback(
    (id: number, changes: Change[]) => {
      const req = toRequest(changes);
      if (typeof req === 'string') {
        void notify.warning('Cambio no válido', req);
        onReload();
        return;
      }
      const run = async () => {
        const current = filesRef.current.find((f) => f.id === id);
        if (!current) return;
        try {
          const saved = await incorporationService.update(id, { ...req, version: current.row_version });
          filesRef.current = filesRef.current.map((f) => (f.id === id ? saved : f));
          onFileChanged(saved);
        } catch (err) {
          if (err instanceof IncorporationConflict) {
            filesRef.current = filesRef.current.map((f) => (f.id === id ? err.current : f));
            onFileChanged(err.current);
            void notify.warning('El expediente cambió', err.message);
          } else {
            void notify.error('No se pudo guardar', extractApiErrorMessage(err, 'Revise su conexión e intente de nuevo.'));
            onReload();
          }
        }
      };
      pending.current += 1;
      onSaving(pending.current);
      const prev = queues.current.get(id) ?? Promise.resolve();
      const next = prev.then(run).finally(() => {
        pending.current -= 1;
        onSaving(pending.current);
        if (queues.current.get(id) === next) queues.current.delete(id);
      });
      queues.current.set(id, next);
    },
    [toRequest, onFileChanged, onReload, onSaving],
  );

  const onAfterEdit = useCallback(
    (detail: any) => {
      const changes = new Map<number, Change[]>();
      const push = (id: number, prop: string, value: unknown) => changes.set(id, [...(changes.get(id) ?? []), { id, prop, value }]);
      if (detail?.data && detail?.models) {
        for (const idx of Object.keys(detail.data)) {
          const model = detail.models[idx] as GridRow | undefined;
          if (!model) continue;
          for (const prop of Object.keys(detail.data[idx])) push(model.id, prop, detail.data[idx][prop]);
        }
      } else if (detail?.model && detail?.prop) {
        push((detail.model as GridRow).id, detail.prop as string, detail.val);
      }
      changes.forEach((list, id) => saveRow(id, list));
    },
    [saveRow],
  );

  return (
    <RevoGrid
      className="inc-grid"
      style={{ height }}
      theme="compact"
      columns={columns}
      source={rows}
      range
      resize
      rowSize={30}
      readonly={!canEdit}
      useClipboard={canEdit}
      onAfteredit={(e: CustomEvent) => onAfterEdit(e.detail)}
    />
  );
};

export default IncorporationGrid;
