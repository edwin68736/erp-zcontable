import { useCallback, useEffect, useMemo, useReducer, useRef, useState, type ReactNode } from 'react';
import { loadCardImage } from '../../utils/birthdayCard';
import {
  CARD_ELEMENT_LABEL,
  CARD_FONTS,
  CARD_MAX_ELEMENTS,
  CARD_PRESETS,
  CARD_SIZE,
  RESIZE_HANDLES,
  describeElement,
  handleDirection,
  hitTestElement,
  moveLayer,
  newCardElement,
  newElementId,
  presetDesign,
  resizeBox,
  rotateAngle,
  snapMove,
  type CardDesign,
  type CardElement,
  type CardElementType,
  type Point,
  type ResizeHandle,
} from '../../utils/cardDesign';
import { notify } from '../../utils/notify';
import CardCanvas from './CardCanvas';

const SAMPLE_VARS = { gerente: 'Juan Pérez', empresa: 'EMPRESA DEMO S.A.C.' };
const FIELD = 'w-full rounded-lg border border-slate-300 px-2.5 py-1.5 text-sm focus:border-primary-400 focus:outline-none focus:ring-2 focus:ring-primary-500/30 disabled:bg-slate-50';
const TOOL = 'inline-flex items-center gap-1.5 rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-50 disabled:cursor-not-allowed disabled:opacity-50';
const CARD = 'rounded-xl border border-slate-200 bg-white p-3 shadow-sm';
const MIN_SIZE = 12;

const ADD_TOOLS: { type: CardElementType; label: string; icon: string }[] = [
  { type: 'text', label: 'Texto', icon: 'fa-font' },
  { type: 'rect', label: 'Rectángulo', icon: 'fa-square' },
  { type: 'ellipse', label: 'Círculo', icon: 'fa-circle' },
  { type: 'star', label: 'Estrella', icon: 'fa-star' },
  { type: 'balloon', label: 'Globo', icon: 'fa-cake-candles' },
  { type: 'confetti', label: 'Confeti', icon: 'fa-wand-magic-sparkles' },
  { type: 'logo', label: 'Logo', icon: 'fa-building' },
];

type Gesture =
  | { kind: 'move'; id: string; start: Point; orig: CardElement; base: CardDesign }
  | { kind: 'resize'; id: string; handle: ResizeHandle; orig: CardElement; base: CardDesign }
  | { kind: 'rotate'; id: string; start: Point; orig: CardElement; base: CardDesign };

const patchElement = (d: CardDesign, id: string, patch: Partial<CardElement>): CardDesign => ({ ...d, elements: d.elements.map((e) => (e.id === id ? { ...e, ...patch } : e)) });

const clamp = (n: number, min: number, max: number) => Math.min(max, Math.max(min, n));
const round1 = (n: number) => Math.round(n * 10) / 10;

function Field({ label, children, className = '' }: { label: string; children: ReactNode; className?: string }) {
  return (
    <label className={`block text-xs font-medium text-slate-600 ${className}`}>
      {label}
      <div className="mt-1">{children}</div>
    </label>
  );
}

function NumberField({ label, value, min, max, step = 1, onChange }: { label: string; value: number; min: number; max: number; step?: number; onChange: (n: number) => void }) {
  return (
    <Field label={label}>
      <input
        type="number"
        className={FIELD}
        value={Number.isFinite(value) ? round1(value) : 0}
        min={min}
        max={max}
        step={step}
        onChange={(e) => {
          const n = Number(e.target.value);
          if (Number.isFinite(n)) onChange(clamp(n, min, max));
        }}
      />
    </Field>
  );
}

function ColorField({ label, value, onChange, children }: { label: string; value: string; onChange: (v: string) => void; children?: ReactNode }) {
  return (
    <Field label={label}>
      <input type="color" value={/^#[0-9a-fA-F]{6}$/.test(value) ? value : '#000000'} onChange={(e) => onChange(e.target.value)} className="block h-9 w-full cursor-pointer rounded-lg border border-slate-300 bg-white p-1" />
      {children}
    </Field>
  );
}

interface CardEditorProps {
  initial: CardDesign;
  logoUrl: string;
  firmName: string;
  canUpload: boolean;
  /** Sube una imagen y devuelve su ruta. */
  onUploadImage: (file: File) => Promise<string>;
  /** Avisa de cada cambio del diseño (para saber si hay algo sin guardar). */
  onChange: (design: CardDesign) => void;
}

/**
 * Editor de la tarjeta de cumpleaños, estilo Canva básico: se agregan textos, imágenes y formas; se arrastran, se
 * redimensionan y se giran con el ratón; hay capas, deshacer/rehacer y plantillas de partida. El diseño es un JSON que se
 * guarda en el estudio y que luego usa «Generar tarjeta» en Administración → Cumpleaños.
 */
const CardEditor = ({ initial, logoUrl, firmName, canUpload, onUploadImage, onChange }: CardEditorProps) => {
  const [design, setDesign] = useState<CardDesign>(initial);
  const designRef = useRef(design);
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [guides, setGuides] = useState({ x: false, y: false });
  const [uploading, setUploading] = useState(false);
  const [, force] = useReducer((n: number) => n + 1, 0);
  const past = useRef<CardDesign[]>([]);
  const future = useRef<CardDesign[]>([]);
  const lastEdit = useRef<{ key: string; t: number } | null>(null);
  const gesture = useRef<Gesture | null>(null);
  const containerRef = useRef<HTMLDivElement>(null);
  const fileRef = useRef<HTMLInputElement>(null);
  const fileMode = useRef<'element' | 'replace' | 'background'>('element');

  useEffect(() => {
    designRef.current = design;
    onChange(design);
  }, [design, onChange]);

  const selected = useMemo(() => design.elements.find((e) => e.id === selectedId) ?? null, [design, selectedId]);

  const commit = useCallback((next: CardDesign, key?: string) => {
    const now = Date.now();
    const merge = Boolean(key && lastEdit.current && lastEdit.current.key === key && now - lastEdit.current.t < 1200);
    if (!merge) {
      past.current.push(designRef.current);
      if (past.current.length > 100) past.current.shift();
      future.current = [];
    }
    lastEdit.current = key ? { key, t: now } : null;
    designRef.current = next;
    setDesign(next);
    force();
  }, []);

  const update = useCallback((id: string, patch: Partial<CardElement>, key?: string) => commit(patchElement(designRef.current, id, patch), key ? `${key}:${id}` : undefined), [commit]);

  const undo = useCallback(() => {
    const prev = past.current.pop();
    if (!prev) return;
    future.current.push(designRef.current);
    designRef.current = prev;
    lastEdit.current = null;
    setDesign(prev);
    setSelectedId((id) => (id && prev.elements.some((e) => e.id === id) ? id : null));
    force();
  }, []);

  const redo = useCallback(() => {
    const next = future.current.pop();
    if (!next) return;
    past.current.push(designRef.current);
    designRef.current = next;
    lastEdit.current = null;
    setDesign(next);
    setSelectedId((id) => (id && next.elements.some((e) => e.id === id) ? id : null));
    force();
  }, []);

  const addElement = useCallback(
    (type: CardElementType, extra: Partial<CardElement> = {}) => {
      if (designRef.current.elements.length >= CARD_MAX_ELEMENTS) {
        void notify.warning('Demasiados elementos', `La tarjeta admite hasta ${CARD_MAX_ELEMENTS} elementos.`);
        return;
      }
      const el = newCardElement(type, extra);
      commit({ ...designRef.current, elements: [...designRef.current.elements, el] });
      setSelectedId(el.id);
      if (type === 'text') window.setTimeout(() => document.getElementById('ce-text')?.focus(), 50);
    },
    [commit],
  );

  const removeSelected = useCallback(() => {
    const id = selectedId;
    if (!id) return;
    commit({ ...designRef.current, elements: designRef.current.elements.filter((e) => e.id !== id) });
    setSelectedId(null);
  }, [commit, selectedId]);

  const duplicateSelected = useCallback(() => {
    const src = designRef.current.elements.find((e) => e.id === selectedId);
    if (!src) return;
    if (designRef.current.elements.length >= CARD_MAX_ELEMENTS) {
      void notify.warning('Demasiados elementos', `La tarjeta admite hasta ${CARD_MAX_ELEMENTS} elementos.`);
      return;
    }
    const copy = { ...src, id: newElementId(), x: src.x + 30, y: src.y + 30, locked: false };
    commit({ ...designRef.current, elements: [...designRef.current.elements, copy] });
    setSelectedId(copy.id);
  }, [commit, selectedId]);

  // ── Gestos con el ratón ─────────────────────────────────────────────────────────────────────────────────
  const toCard = (e: { clientX: number; clientY: number }): Point => {
    const r = containerRef.current?.getBoundingClientRect();
    if (!r || r.width === 0) return { x: 0, y: 0 };
    return { x: ((e.clientX - r.left) * CARD_SIZE) / r.width, y: ((e.clientY - r.top) * CARD_SIZE) / r.height };
  };

  const onWindowMove = useCallback((e: PointerEvent) => {
    const g = gesture.current;
    if (!g) return;
    const p = toCard(e);
    let next: CardDesign;
    if (g.kind === 'move') {
      let x = g.orig.x + (p.x - g.start.x);
      let y = g.orig.y + (p.y - g.start.y);
      if (!e.altKey && g.orig.rotation % 90 === 0) {
        const s = snapMove(g.orig, x, y);
        x = s.x;
        y = s.y;
        setGuides({ x: s.guideX, y: s.guideY });
      } else setGuides({ x: false, y: false });
      next = patchElement(g.base, g.id, { x: round1(x), y: round1(y) });
    } else if (g.kind === 'resize') {
      const [hx, hy] = handleDirection(g.handle);
      const corner = hx !== 0 && hy !== 0;
      const ratioByDefault = g.orig.type === 'image' || g.orig.type === 'logo' || g.orig.type === 'balloon' || g.orig.type === 'star';
      const keep = corner && (ratioByDefault ? !e.shiftKey : e.shiftKey);
      const box = resizeBox(g.orig, g.handle, p, keep, MIN_SIZE);
      const patch: Partial<CardElement> = { x: round1(box.x), y: round1(box.y), w: round1(box.w), h: round1(box.h) };
      // En un texto, arrastrar una esquina cambia también el tamaño de la letra.
      if (g.orig.type === 'text' && corner && g.orig.size) patch.size = clamp(Math.round(g.orig.size * (box.w / g.orig.w)), 8, 400);
      next = patchElement(g.base, g.id, patch);
    } else {
      next = patchElement(g.base, g.id, { rotation: rotateAngle(g.orig, g.start, p, e.shiftKey) });
    }
    designRef.current = next;
    setDesign(next);
  }, []);

  const onWindowUp = useCallback(() => {
    const g = gesture.current;
    gesture.current = null;
    window.removeEventListener('pointermove', onWindowMove);
    window.removeEventListener('pointerup', onWindowUp);
    setGuides({ x: false, y: false });
    if (g && designRef.current !== g.base) {
      past.current.push(g.base);
      if (past.current.length > 100) past.current.shift();
      future.current = [];
      lastEdit.current = null;
      force();
    }
  }, [onWindowMove]);

  useEffect(
    () => () => {
      window.removeEventListener('pointermove', onWindowMove);
      window.removeEventListener('pointerup', onWindowUp);
    },
    [onWindowMove, onWindowUp],
  );

  const startGesture = (g: Gesture) => {
    gesture.current = g;
    window.addEventListener('pointermove', onWindowMove);
    window.addEventListener('pointerup', onWindowUp);
  };

  const onStagePointerDown = (e: React.PointerEvent) => {
    if (e.button !== 0) return;
    const p = toCard(e);
    const hit = hitTestElement(designRef.current, p);
    setSelectedId(hit ? hit.id : null);
    if (hit) startGesture({ kind: 'move', id: hit.id, start: p, orig: hit, base: designRef.current });
  };

  const onHandleDown = (e: React.PointerEvent, handle: ResizeHandle) => {
    e.stopPropagation();
    if (!selected || e.button !== 0) return;
    startGesture({ kind: 'resize', id: selected.id, handle, orig: selected, base: designRef.current });
  };

  const onRotateDown = (e: React.PointerEvent) => {
    e.stopPropagation();
    if (!selected || e.button !== 0) return;
    startGesture({ kind: 'rotate', id: selected.id, start: toCard(e), orig: selected, base: designRef.current });
  };

  // ── Teclado ─────────────────────────────────────────────────────────────────────────────────────────────
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const t = e.target as HTMLElement | null;
      if (t && (t.tagName === 'INPUT' || t.tagName === 'TEXTAREA' || t.tagName === 'SELECT' || t.isContentEditable)) return;
      const mod = e.ctrlKey || e.metaKey;
      if (mod && e.key.toLowerCase() === 'z') {
        e.preventDefault();
        if (e.shiftKey) redo();
        else undo();
      } else if (mod && e.key.toLowerCase() === 'y') {
        e.preventDefault();
        redo();
      } else if (mod && e.key.toLowerCase() === 'd' && selectedId) {
        e.preventDefault();
        duplicateSelected();
      } else if ((e.key === 'Delete' || e.key === 'Backspace') && selectedId) {
        e.preventDefault();
        removeSelected();
      } else if (e.key === 'Escape') setSelectedId(null);
      else if (selectedId && e.key.startsWith('Arrow')) {
        const el = designRef.current.elements.find((x) => x.id === selectedId);
        if (!el || el.locked) return;
        e.preventDefault();
        const d = e.shiftKey ? 10 : 1;
        const dx = e.key === 'ArrowLeft' ? -d : e.key === 'ArrowRight' ? d : 0;
        const dy = e.key === 'ArrowUp' ? -d : e.key === 'ArrowDown' ? d : 0;
        update(el.id, { x: el.x + dx, y: el.y + dy }, 'nudge');
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [duplicateSelected, redo, removeSelected, selectedId, undo, update]);

  // ── Imágenes ────────────────────────────────────────────────────────────────────────────────────────────
  const pickFile = (mode: 'element' | 'replace' | 'background') => {
    fileMode.current = mode;
    fileRef.current?.click();
  };

  const onFile = async (file: File) => {
    setUploading(true);
    try {
      const url = await onUploadImage(file);
      const mode = fileMode.current;
      if (mode === 'background') {
        commit({ ...designRef.current, background: { kind: 'image', color: designRef.current.background.color || '#e5e7eb', src: url } });
      } else if (mode === 'replace' && selectedId) {
        update(selectedId, { src: url });
      } else {
        const img = await loadCardImage(url);
        const iw = img ? ('naturalWidth' in img ? img.naturalWidth : img.width) : 0;
        const ih = img ? ('naturalHeight' in img ? img.naturalHeight : img.height) : 0;
        const scale = iw && ih ? Math.min(560 / iw, 560 / ih, 1) : 1;
        const w = iw ? Math.round(iw * scale) : 360;
        const h = ih ? Math.round(ih * scale) : 360;
        addElement('image', { src: url, w, h, x: Math.round((CARD_SIZE - w) / 2), y: Math.round((CARD_SIZE - h) / 2), fit: 'contain' });
      }
    } catch (err) {
      const msg = (err as { response?: { data?: { error?: string } } })?.response?.data?.error;
      void notify.error('No se pudo subir la imagen', msg || 'Use una imagen PNG, JPG o WebP de hasta 10 MB.');
    } finally {
      setUploading(false);
    }
  };

  const applyPreset = async (id: (typeof CARD_PRESETS)[number]['id']) => {
    const ok = await notify.confirm({ message: '¿Reemplazar el diseño actual por esta plantilla? Puede volver atrás con «Deshacer».', confirmLabel: 'Usar plantilla' });
    if (!ok) return;
    commit(presetDesign(id, firmName));
    setSelectedId(null);
  };

  const bg = design.background;
  const insertField = (field: string) => {
    if (!selected || selected.type !== 'text') return;
    const cur = selected.text ?? '';
    update(selected.id, { text: `${cur}${cur && !cur.endsWith(' ') ? ' ' : ''}${field}`.slice(0, 600) }, 'text');
  };

  // ── Interfaz ────────────────────────────────────────────────────────────────────────────────────────────
  const isShape = selected && (selected.type === 'rect' || selected.type === 'ellipse' || selected.type === 'star' || selected.type === 'balloon');

  return (
    <div className="grid grid-cols-1 gap-4 lg:grid-cols-12">
      <input
        ref={fileRef}
        type="file"
        accept="image/png,image/jpeg,image/webp"
        className="hidden"
        onChange={(e) => {
          const f = e.target.files?.[0];
          if (f) void onFile(f);
          e.currentTarget.value = '';
        }}
      />

      <div className="space-y-3 lg:col-span-7">
        <div className={`${CARD} flex flex-wrap items-center gap-1.5`} role="toolbar" aria-label="Herramientas del editor">
          <button type="button" className={TOOL} onClick={undo} disabled={past.current.length === 0} title="Deshacer (Ctrl+Z)">
            <i className="fas fa-rotate-left" aria-hidden /> Deshacer
          </button>
          <button type="button" className={TOOL} onClick={redo} disabled={future.current.length === 0} title="Rehacer (Ctrl+Y)">
            <i className="fas fa-rotate-right" aria-hidden /> Rehacer
          </button>
          <span className="mx-1 h-5 w-px bg-slate-200" aria-hidden />
          {ADD_TOOLS.map((t) => (
            <button key={t.type} type="button" className={TOOL} onClick={() => addElement(t.type)} title={`Agregar ${t.label.toLowerCase()}`}>
              <i className={`fas ${t.icon}`} aria-hidden /> {t.label}
            </button>
          ))}
          {canUpload ? (
            <button type="button" className={TOOL} onClick={() => pickFile('element')} disabled={uploading} title="Subir una imagen y agregarla">
              <i className={`fas ${uploading ? 'fa-spinner fa-spin' : 'fa-image'}`} aria-hidden /> Imagen
            </button>
          ) : null}
        </div>

        <div className="mx-auto w-full max-w-[640px]">
          <CardCanvas design={design} vars={SAMPLE_VARS} logoUrl={logoUrl} containerRef={containerRef} placeholders>
            <div className="absolute inset-0 touch-none" onPointerDown={onStagePointerDown}>
              {guides.x ? <div className="pointer-events-none absolute inset-y-0 left-1/2 w-px bg-fuchsia-500/80" /> : null}
              {guides.y ? <div className="pointer-events-none absolute inset-x-0 top-1/2 h-px bg-fuchsia-500/80" /> : null}
              {selected ? (
                <div
                  className="pointer-events-none absolute border-2 border-primary-500"
                  style={{
                    left: `${(selected.x / CARD_SIZE) * 100}%`,
                    top: `${(selected.y / CARD_SIZE) * 100}%`,
                    width: `${(selected.w / CARD_SIZE) * 100}%`,
                    height: `${(selected.h / CARD_SIZE) * 100}%`,
                    transform: `rotate(${selected.rotation}deg)`,
                  }}
                >
                  {!selected.locked ? (
                    <>
                      {RESIZE_HANDLES.map((h) => {
                        const [hx, hy] = handleDirection(h);
                        return (
                          <span
                            key={h}
                            data-handle={h}
                            onPointerDown={(e) => onHandleDown(e, h)}
                            className="pointer-events-auto absolute h-3 w-3 rounded-sm border border-primary-600 bg-white"
                            style={{ left: `${(hx + 1) * 50}%`, top: `${(hy + 1) * 50}%`, transform: 'translate(-50%, -50%)', cursor: `${h}-resize` }}
                          />
                        );
                      })}
                      <span className="pointer-events-none absolute left-1/2 top-0 h-6 w-px -translate-y-full bg-primary-500" />
                      <span
                        data-handle="rotate"
                        onPointerDown={onRotateDown}
                        title="Girar (Mayús = de 15° en 15°)"
                        className="pointer-events-auto absolute left-1/2 flex h-5 w-5 -translate-x-1/2 cursor-grab items-center justify-center rounded-full border border-primary-600 bg-white text-[9px] text-primary-700"
                        style={{ top: -30 }}
                      >
                        <i className="fas fa-rotate" aria-hidden />
                      </span>
                    </>
                  ) : null}
                </div>
              ) : null}
            </div>
          </CardCanvas>
          <p className="mt-2 text-center text-[11px] text-slate-500">
            Arrastre para mover · tiradores para cambiar el tamaño · Mayús conserva la proporción · flechas para ajustar · Supr para borrar · se muestra con datos de ejemplo
          </p>
        </div>

        <div className={CARD}>
          <h2 className="mb-2 text-sm font-bold text-slate-800">Plantillas de partida</h2>
          <div className="grid grid-cols-2 gap-2 sm:grid-cols-5">
            {CARD_PRESETS.map((p) => (
              <button
                key={p.id}
                type="button"
                onClick={() => void applyPreset(p.id)}
                className="flex items-center gap-2 rounded-xl border border-slate-200 bg-white p-2 text-left text-xs font-medium text-slate-800 hover:border-primary-300"
              >
                <span className="h-8 w-8 shrink-0 rounded-lg border border-slate-200" style={{ background: `linear-gradient(135deg, ${p.swatch[0]}, ${p.swatch[1]})` }} aria-hidden />
                {p.label}
              </button>
            ))}
          </div>
        </div>
      </div>

      <div className="space-y-3 lg:col-span-5">
        {selected ? (
          <section className={`${CARD} space-y-3`} aria-label="Elemento seleccionado">
            <div className="flex items-center justify-between gap-2">
              <h2 className="text-sm font-bold text-slate-800">{CARD_ELEMENT_LABEL[selected.type]}</h2>
              <button type="button" className="text-xs font-medium text-slate-500 hover:text-slate-700" onClick={() => setSelectedId(null)}>
                Ver el fondo
              </button>
            </div>

            {selected.type === 'text' ? (
              <>
                <div>
                  <div className="mb-1 flex items-center justify-between gap-2">
                    <label htmlFor="ce-text" className="text-xs font-medium text-slate-600">Texto</label>
                    <span className="flex items-center gap-1.5 text-[11px] text-slate-500">
                      Insertar:
                      <button type="button" onClick={() => insertField('{gerente}')} className="rounded-md border border-slate-300 px-1.5 py-0.5 font-mono hover:bg-slate-50">{'{gerente}'}</button>
                      <button type="button" onClick={() => insertField('{empresa}')} className="rounded-md border border-slate-300 px-1.5 py-0.5 font-mono hover:bg-slate-50">{'{empresa}'}</button>
                    </span>
                  </div>
                  <textarea id="ce-text" rows={4} maxLength={600} className={FIELD} value={selected.text ?? ''} onChange={(e) => update(selected.id, { text: e.target.value }, 'text')} />
                </div>
                <div className="grid grid-cols-2 gap-3">
                  <Field label="Tipografía">
                    <select className={FIELD} value={selected.font ?? 'redonda'} onChange={(e) => update(selected.id, { font: e.target.value as CardElement['font'] })}>
                      {CARD_FONTS.map((f) => (
                        <option key={f.id} value={f.id}>{f.label}</option>
                      ))}
                    </select>
                  </Field>
                  <NumberField label="Tamaño de letra" value={selected.size ?? 40} min={8} max={400} onChange={(n) => update(selected.id, { size: n }, 'size')} />
                </div>
                <div className="flex flex-wrap items-end gap-2">
                  <button type="button" aria-pressed={Boolean(selected.bold)} className={`${TOOL} ${selected.bold ? '!border-primary-500 !bg-primary-50' : ''}`} onClick={() => update(selected.id, { bold: !selected.bold })} title="Negrita">
                    <i className="fas fa-bold" aria-hidden />
                  </button>
                  <button type="button" aria-pressed={Boolean(selected.italic)} className={`${TOOL} ${selected.italic ? '!border-primary-500 !bg-primary-50' : ''}`} onClick={() => update(selected.id, { italic: !selected.italic })} title="Cursiva">
                    <i className="fas fa-italic" aria-hidden />
                  </button>
                  {(['left', 'center', 'right'] as const).map((a) => (
                    <button key={a} type="button" aria-pressed={(selected.align ?? 'center') === a} className={`${TOOL} ${(selected.align ?? 'center') === a ? '!border-primary-500 !bg-primary-50' : ''}`} onClick={() => update(selected.id, { align: a })} title={`Alinear ${a === 'left' ? 'a la izquierda' : a === 'center' ? 'al centro' : 'a la derecha'}`}>
                      <i className={`fas fa-align-${a}`} aria-hidden />
                    </button>
                  ))}
                </div>
                <div className="grid grid-cols-2 gap-3">
                  <ColorField label="Color" value={selected.color ?? '#1f2937'} onChange={(v) => update(selected.id, { color: v }, 'color')} />
                  <NumberField label="Interlineado" value={selected.line_height ?? 1.25} min={0.8} max={3} step={0.05} onChange={(n) => update(selected.id, { line_height: n }, 'lh')} />
                </div>
                <label className="flex items-start gap-2 text-sm text-slate-700">
                  <input type="checkbox" className="mt-0.5 h-4 w-4 rounded border-slate-300 text-primary-600" checked={Boolean(selected.autofit)} onChange={(e) => update(selected.id, { autofit: e.target.checked })} />
                  <span>Ajustar la letra al cuadro <span className="text-xs text-slate-500">(se achica sola si el texto no cabe y se centra en vertical)</span></span>
                </label>
                <label className="flex items-start gap-2 text-sm text-slate-700">
                  <input type="checkbox" className="mt-0.5 h-4 w-4 rounded border-slate-300 text-primary-600" checked={Boolean(selected.editable)} onChange={(e) => update(selected.id, { editable: e.target.checked })} />
                  <span>Se puede cambiar al generar cada tarjeta <span className="text-xs text-slate-500">(nombre, mensaje, firma…)</span></span>
                </label>
                {selected.editable ? (
                  <Field label="Nombre del campo en la ventana de la tarjeta">
                    <input className={FIELD} maxLength={40} value={selected.label ?? ''} onChange={(e) => update(selected.id, { label: e.target.value }, 'label')} placeholder="Ej. Mensaje" />
                  </Field>
                ) : null}
              </>
            ) : null}

            {isShape ? (
              <div className="grid grid-cols-2 gap-3">
                <ColorField label="Relleno" value={selected.fill || '#16a34a'} onChange={(v) => update(selected.id, { fill: v }, 'fill')}>
                  {selected.type === 'rect' || selected.type === 'ellipse' ? (
                    <label className="mt-1 flex items-center gap-1.5 text-[11px] text-slate-600">
                      <input type="checkbox" className="h-3.5 w-3.5 rounded border-slate-300" checked={!selected.fill} onChange={(e) => update(selected.id, { fill: e.target.checked ? '' : '#16a34a' })} />
                      Sin relleno
                    </label>
                  ) : null}
                </ColorField>
                {selected.type !== 'balloon' ? (
                  <>
                    <ColorField label="Borde" value={selected.stroke || '#111827'} onChange={(v) => update(selected.id, { stroke: v, stroke_width: selected.stroke_width || 4 }, 'stroke')} />
                    <NumberField label="Grosor del borde" value={selected.stroke_width ?? 0} min={0} max={100} onChange={(n) => update(selected.id, { stroke_width: n, stroke: selected.stroke || '#111827' }, 'sw')} />
                  </>
                ) : null}
                {selected.type === 'rect' ? <NumberField label="Esquinas redondeadas" value={selected.radius ?? 0} min={0} max={1000} onChange={(n) => update(selected.id, { radius: n }, 'radius')} /> : null}
              </div>
            ) : null}

            {selected.type === 'image' ? (
              <div className="grid grid-cols-2 gap-3">
                <Field label="Ajuste">
                  <select className={FIELD} value={selected.fit ?? 'cover'} onChange={(e) => update(selected.id, { fit: e.target.value as 'cover' | 'contain' })}>
                    <option value="contain">Completa (sin recortar)</option>
                    <option value="cover">Llenar el cuadro (recorta)</option>
                  </select>
                </Field>
                {canUpload ? (
                  <div className="flex items-end">
                    <button type="button" className={TOOL} onClick={() => pickFile('replace')} disabled={uploading}>
                      <i className="fas fa-image" aria-hidden /> Cambiar imagen
                    </button>
                  </div>
                ) : null}
              </div>
            ) : null}

            {selected.type === 'logo' ? <p className="text-xs text-slate-500">Es el logo del estudio (Ajustes → Datos del estudio). Se dibuja completo dentro del cuadro.</p> : null}

            {selected.type === 'confetti' ? (
              <div className="grid grid-cols-2 gap-3">
                <NumberField label="Cantidad" value={selected.count ?? 40} min={1} max={300} onChange={(n) => update(selected.id, { count: Math.round(n) }, 'count')} />
                <div className="flex items-end">
                  <button type="button" className={TOOL} onClick={() => update(selected.id, { seed: Math.floor(Math.random() * 100000) })}>
                    <i className="fas fa-shuffle" aria-hidden /> Mezclar
                  </button>
                </div>
              </div>
            ) : null}

            <div className="grid grid-cols-4 gap-2">
              <NumberField label="X" value={selected.x} min={-3000} max={4000} onChange={(n) => update(selected.id, { x: n }, 'x')} />
              <NumberField label="Y" value={selected.y} min={-3000} max={4000} onChange={(n) => update(selected.id, { y: n }, 'y')} />
              <NumberField label="Ancho" value={selected.w} min={1} max={4000} onChange={(n) => update(selected.id, { w: n }, 'w')} />
              <NumberField label="Alto" value={selected.h} min={1} max={4000} onChange={(n) => update(selected.id, { h: n }, 'h')} />
            </div>
            <div className="grid grid-cols-2 gap-3">
              <NumberField label="Giro (grados)" value={selected.rotation} min={-720} max={720} onChange={(n) => update(selected.id, { rotation: n }, 'rot')} />
              <Field label={`Opacidad ${Math.round(selected.opacity * 100)} %`}>
                <input type="range" min={0} max={100} value={Math.round(selected.opacity * 100)} onChange={(e) => update(selected.id, { opacity: Number(e.target.value) / 100 }, 'op')} className="w-full accent-primary-600" />
              </Field>
            </div>

            <div className="flex flex-wrap gap-1.5 border-t border-slate-100 pt-3">
              <button type="button" className={TOOL} onClick={() => commit({ ...design, elements: moveLayer(design.elements, selected.id, 'front') })} title="Traer al frente"><i className="fas fa-angles-up" aria-hidden /></button>
              <button type="button" className={TOOL} onClick={() => commit({ ...design, elements: moveLayer(design.elements, selected.id, 'up') })} title="Subir una capa"><i className="fas fa-angle-up" aria-hidden /></button>
              <button type="button" className={TOOL} onClick={() => commit({ ...design, elements: moveLayer(design.elements, selected.id, 'down') })} title="Bajar una capa"><i className="fas fa-angle-down" aria-hidden /></button>
              <button type="button" className={TOOL} onClick={() => commit({ ...design, elements: moveLayer(design.elements, selected.id, 'back') })} title="Enviar al fondo"><i className="fas fa-angles-down" aria-hidden /></button>
              <button type="button" className={TOOL} onClick={duplicateSelected}><i className="fas fa-clone" aria-hidden /> Duplicar</button>
              <button type="button" className={TOOL} onClick={() => update(selected.id, { locked: !selected.locked })} aria-pressed={Boolean(selected.locked)}>
                <i className={`fas ${selected.locked ? 'fa-lock' : 'fa-lock-open'}`} aria-hidden /> {selected.locked ? 'Desbloquear' : 'Bloquear'}
              </button>
              <button type="button" className={`${TOOL} !border-red-300 !text-red-700 hover:!bg-red-50`} onClick={removeSelected}><i className="fas fa-trash" aria-hidden /> Eliminar</button>
            </div>
          </section>
        ) : (
          <section className={`${CARD} space-y-3`} aria-label="Fondo">
            <h2 className="text-sm font-bold text-slate-800">Fondo</h2>
            <p className="text-xs text-slate-500">Haga clic en un elemento de la tarjeta para editarlo. Sin nada seleccionado se edita el fondo.</p>
            <Field label="Tipo de fondo">
              <select
                className={FIELD}
                value={bg.kind}
                onChange={(e) => {
                  const kind = e.target.value as typeof bg.kind;
                  commit({ ...design, background: { ...bg, kind, color2: bg.color2 || '#d1fae5', angle: bg.angle ?? 135 } });
                }}
              >
                <option value="color">Color liso</option>
                <option value="gradient">Degradado</option>
                <option value="image" disabled={!bg.src && !canUpload}>Imagen</option>
              </select>
            </Field>
            {bg.kind !== 'image' || bg.color ? (
              <div className="grid grid-cols-2 gap-3">
                <ColorField label={bg.kind === 'gradient' ? 'Color inicial' : 'Color'} value={bg.color || '#ffffff'} onChange={(v) => commit({ ...design, background: { ...bg, color: v } }, 'bgc')} />
                {bg.kind === 'gradient' ? <ColorField label="Color final" value={bg.color2 || '#d1fae5'} onChange={(v) => commit({ ...design, background: { ...bg, color2: v } }, 'bgc2')} /> : null}
              </div>
            ) : null}
            {bg.kind === 'gradient' ? (
              <Field label={`Dirección ${Math.round(bg.angle ?? 135)}°`}>
                <input type="range" min={0} max={360} value={bg.angle ?? 135} onChange={(e) => commit({ ...design, background: { ...bg, angle: Number(e.target.value) } }, 'bga')} className="w-full accent-primary-600" />
              </Field>
            ) : null}
            {bg.kind === 'image' || canUpload ? (
              <div className="flex flex-wrap items-center gap-2">
                {canUpload ? (
                  <button type="button" className={TOOL} onClick={() => pickFile('background')} disabled={uploading}>
                    <i className={`fas ${uploading ? 'fa-spinner fa-spin' : 'fa-image'}`} aria-hidden /> {bg.src ? 'Cambiar imagen de fondo' : 'Usar una imagen de fondo'}
                  </button>
                ) : null}
                <span className="text-xs text-slate-500">Mejor cuadrada (1080×1080). PNG, JPG o WebP, máx. 10 MB.</span>
              </div>
            ) : null}
          </section>
        )}

        <section className={CARD} aria-label="Capas">
          <h2 className="mb-2 text-sm font-bold text-slate-800">Capas <span className="font-normal text-slate-500">· {design.elements.length}</span></h2>
          {design.elements.length === 0 ? <p className="text-xs text-slate-500">La tarjeta no tiene elementos: agréguelos con la barra de herramientas o empiece con una plantilla.</p> : null}
          <ul className="max-h-60 space-y-0.5 overflow-y-auto">
            {design.elements
              .map((e, i) => ({ e, i }))
              .reverse()
              .map(({ e }) => (
                <li key={e.id}>
                  <button
                    type="button"
                    onClick={() => setSelectedId(e.id)}
                    aria-pressed={e.id === selectedId}
                    className={`flex w-full items-center gap-2 rounded-lg px-2 py-1.5 text-left text-xs ${e.id === selectedId ? 'bg-primary-50 font-semibold text-primary-800' : 'text-slate-700 hover:bg-slate-50'}`}
                  >
                    <i
                      className={`fas ${{ text: 'fa-font', image: 'fa-image', logo: 'fa-building', rect: 'fa-square', ellipse: 'fa-circle', balloon: 'fa-cake-candles', star: 'fa-star', confetti: 'fa-wand-magic-sparkles' }[e.type]} w-4 text-center text-slate-400`}
                      aria-hidden
                    />
                    <span className="min-w-0 flex-1 truncate">{describeElement(e)}</span>
                    {e.editable ? <span className="rounded-full bg-emerald-100 px-1.5 text-[10px] font-semibold text-emerald-800">editable</span> : null}
                    {e.locked ? <i className="fas fa-lock text-slate-400" aria-hidden /> : null}
                  </button>
                </li>
              ))}
          </ul>
        </section>
      </div>
    </div>
  );
};

export default CardEditor;
