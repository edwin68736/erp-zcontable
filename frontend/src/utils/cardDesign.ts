import {
  BIRTHDAY_CARD_DESIGNS,
  BIRTHDAY_CARD_FONTS,
  fillCardText,
  wrapTextLines,
  type BirthdayCardDesign,
  type BirthdayCardTemplate,
  type CardImage,
} from './birthdayCard';

/**
 * Diseño libre de la tarjeta de cumpleaños (versión 2): un fondo y una lista de elementos (textos, imágenes, formas)
 * que el estudio acomoda en el editor, sobre un lienzo cuadrado de 1080×1080 (el formato que mejor se ve en WhatsApp).
 * El editor, la ventana «Generar tarjeta» y la descarga PNG usan este mismo dibujo: lo que se diseña es lo que sale.
 */

export const CARD_SIZE = 1080;
export const CARD_MAX_ELEMENTS = 120;

export type CardFont = 'moderna' | 'clasica' | 'manuscrita' | 'redonda' | 'impacto' | 'palatino';
export type CardElementType = 'text' | 'image' | 'logo' | 'rect' | 'ellipse' | 'balloon' | 'star' | 'confetti';
export type CardAlign = 'left' | 'center' | 'right';

export interface CardElement {
  id: string;
  type: CardElementType;
  x: number;
  y: number;
  w: number;
  h: number;
  /** Grados, en sentido horario. */
  rotation: number;
  opacity: number;
  locked?: boolean;
  // Texto (admite {gerente} y {empresa})
  text?: string;
  font?: CardFont;
  size?: number;
  bold?: boolean;
  italic?: boolean;
  align?: CardAlign;
  color?: string;
  line_height?: number;
  /** Achica la letra hasta que el texto quepa en el cuadro (y lo centra en vertical). */
  autofit?: boolean;
  /** Se puede ajustar al generar cada tarjeta (no cambia el diseño guardado). */
  editable?: boolean;
  label?: string;
  // Formas
  fill?: string;
  stroke?: string;
  stroke_width?: number;
  radius?: number;
  // Imagen
  src?: string;
  fit?: 'cover' | 'contain';
  // Confeti
  count?: number;
  seed?: number;
}

export interface CardBackground {
  kind: 'color' | 'gradient' | 'image';
  color: string;
  color2?: string;
  angle?: number;
  src?: string;
}

export interface CardDesign {
  version: 2;
  background: CardBackground;
  elements: CardElement[];
}

export const CARD_FONTS = BIRTHDAY_CARD_FONTS;

export function fontStack(font: string | undefined): string {
  return (CARD_FONTS.find((f) => f.id === font) ?? CARD_FONTS[0]).stack;
}

export function newElementId(): string {
  return `e${Date.now().toString(36)}${Math.random().toString(36).slice(2, 7)}`;
}

export const CARD_ELEMENT_LABEL: Record<CardElementType, string> = {
  text: 'Texto',
  image: 'Imagen',
  logo: 'Logo del estudio',
  rect: 'Rectángulo',
  ellipse: 'Círculo',
  balloon: 'Globo',
  star: 'Estrella',
  confetti: 'Confeti',
};

/** Elemento nuevo con medidas y colores razonables, centrado en la tarjeta. */
export function newCardElement(type: CardElementType, extra: Partial<CardElement> = {}): CardElement {
  const base = { id: newElementId(), type, x: 0, y: 0, w: 200, h: 200, rotation: 0, opacity: 1 };
  let el: CardElement;
  switch (type) {
    case 'text':
      el = { ...base, w: 700, h: 140, text: 'Escriba su texto', font: 'redonda', size: 64, align: 'center', color: '#1f2937' };
      break;
    case 'image':
      el = { ...base, w: 360, h: 360, fit: 'cover' };
      break;
    case 'logo':
      el = { ...base, w: 300, h: 120 };
      break;
    case 'rect':
      el = { ...base, w: 360, h: 220, fill: '#16a34a', stroke: '', stroke_width: 0, radius: 24 };
      break;
    case 'ellipse':
      el = { ...base, w: 260, h: 260, fill: '#f59e0b', stroke: '', stroke_width: 0 };
      break;
    case 'balloon':
      el = { ...base, w: 150, h: 200, fill: '#ec4899' };
      break;
    case 'star':
      el = { ...base, w: 200, h: 200, fill: '#fbbf24', stroke: '', stroke_width: 0 };
      break;
    default:
      el = { ...base, w: CARD_SIZE, h: CARD_SIZE, count: 60, seed: 7 };
  }
  el.x = Math.round((CARD_SIZE - el.w) / 2);
  el.y = Math.round((CARD_SIZE - el.h) / 2);
  return { ...el, ...extra };
}

// ---------------------------------------------------------------------------------------------------------------------
// Plantillas de partida
// ---------------------------------------------------------------------------------------------------------------------

export interface CardPreset {
  id: BirthdayCardDesign;
  label: string;
  swatch: [string, string];
}

/** Las plantillas con las que se puede empezar (la imagen propia no es plantilla: se sube como fondo). */
export const CARD_PRESETS: CardPreset[] = BIRTHDAY_CARD_DESIGNS.filter((d) => d.id !== 'custom').map((d) => ({ id: d.id, label: d.label, swatch: d.swatch }));

interface PresetColors {
  accent: string;
  title: string;
  text: string;
}

function standardTexts(c: PresetColors, firmName: string, font: CardFont): CardElement[] {
  const t = (id: string, partial: Partial<CardElement>): CardElement => ({ id, type: 'text', x: 130, y: 0, w: 820, h: 100, rotation: 0, opacity: 1, font, align: 'center', size: 40, color: c.text, ...partial });
  return [
    { id: 'logo', type: 'logo', x: 390, y: 70, w: 300, h: 120, rotation: 0, opacity: 1 },
    t('title', { y: 215, h: 140, text: '¡Feliz cumpleaños!', size: 104, bold: true, color: c.title, autofit: true, label: 'Título' }),
    t('name', { y: 365, h: 110, text: '{gerente}', size: 80, bold: true, color: c.accent, autofit: true, editable: true, label: 'Nombre' }),
    { id: 'line', type: 'rect', x: 450, y: 490, w: 180, h: 4, rotation: 0, opacity: 0.7, fill: c.accent, stroke: '', stroke_width: 0, radius: 0 },
    t('message', {
      y: 520,
      h: 350,
      size: 42,
      line_height: 1.38,
      text: 'Que este nuevo año de vida venga lleno de salud, alegría y muchos éxitos para usted y para {empresa}. ¡Gracias por confiar en nosotros!',
      autofit: true,
      editable: true,
      label: 'Mensaje',
    }),
    t('signature', { y: 905, h: 90, size: 38, italic: true, color: c.accent, text: `Con aprecio, ${firmName}`, editable: true, label: 'Firma' }),
  ];
}

function balloon(id: string, x: number, y: number, r: number, fill: string): CardElement {
  return { id, type: 'balloon', x: x - r, y: y - r * 1.25, w: r * 2, h: r * 3.3, rotation: 0, opacity: 1, fill };
}

/** Diseño completo de una plantilla de partida. `firmName` va en la firma. */
export function presetDesign(id: BirthdayCardDesign, firmName = 'ZContable'): CardDesign {
  const info = BIRTHDAY_CARD_DESIGNS.find((d) => d.id === id) ?? BIRTHDAY_CARD_DESIGNS[0];
  const c = info.colors;
  const texts = standardTexts(c, firmName, 'redonda');
  const S = CARD_SIZE;
  const confetti = (count: number, seed: number): CardElement => ({ id: 'confetti', type: 'confetti', x: 0, y: 0, w: S, h: S, rotation: 0, opacity: 1, count, seed });
  switch (id) {
    case 'confeti':
      return { version: 2, background: { kind: 'color', color: '#ffffff' }, elements: [confetti(90, 7), ...texts] };
    case 'elegante': {
      const frame = (key: string, inset: number, w: number): CardElement => ({ id: key, type: 'rect', x: inset, y: inset, w: S - inset * 2, h: S - inset * 2, rotation: 0, opacity: 1, fill: '', stroke: c.accent, stroke_width: w, radius: 0 });
      const logoPill: CardElement = { id: 'logo-bg', type: 'rect', x: 368, y: 58, w: 344, h: 144, rotation: 0, opacity: 0.92, fill: '#ffffff', stroke: '', stroke_width: 0, radius: 24 };
      return { version: 2, background: { kind: 'gradient', color: '#0b2e22', color2: '#14532d', angle: 135 }, elements: [frame('frame1', 42, 4), frame('frame2', 62, 2), logoPill, ...texts] };
    }
    case 'minimal': {
      const bar = (key: string, y: number): CardElement => ({ id: key, type: 'rect', x: 0, y, w: S, h: 26, rotation: 0, opacity: 1, fill: c.accent, stroke: '', stroke_width: 0, radius: 0 });
      return { version: 2, background: { kind: 'color', color: '#ffffff' }, elements: [bar('bar1', 0), bar('bar2', S - 26), ...texts] };
    }
    case 'verde': {
      const disc = (key: string, cx: number, cy: number, r: number): CardElement => ({ id: key, type: 'ellipse', x: cx - r, y: cy - r, w: r * 2, h: r * 2, rotation: 0, opacity: 0.07, fill: '#ffffff', stroke: '', stroke_width: 0 });
      const logoPill: CardElement = { id: 'logo-bg', type: 'rect', x: 368, y: 58, w: 344, h: 144, rotation: 0, opacity: 0.92, fill: '#ffffff', stroke: '', stroke_width: 0, radius: 24 };
      return { version: 2, background: { kind: 'gradient', color: '#15803d', color2: '#14532d', angle: 135 }, elements: [disc('disc1', S - 90, 110, 260), disc('disc2', 60, S - 80, 220), logoPill, ...texts] };
    }
    default:
      return {
        version: 2,
        background: { kind: 'gradient', color: '#ecfdf5', color2: '#d1fae5', angle: 135 },
        elements: [
          confetti(40, 11),
          balloon('b1', 95, 150, 58, '#22c55e'),
          balloon('b2', 205, 95, 46, '#f59e0b'),
          balloon('b3', 985, 150, 60, '#3b82f6'),
          balloon('b4', 875, 100, 46, '#ec4899'),
          balloon('b5', 80, 880, 50, '#a855f7'),
          balloon('b6', 1000, 870, 52, '#14b8a6'),
          ...texts,
        ],
      };
  }
}

/** Convierte la plantilla fija anterior (si el estudio ya la había personalizado) en un diseño del editor. */
export function legacyToDesign(t: BirthdayCardTemplate, backgroundUrl: string, firmName?: string): CardDesign {
  const design = t.design === 'custom' ? presetDesign('minimal', firmName) : presetDesign(t.design, firmName);
  if (t.design === 'custom') {
    design.elements = design.elements.filter((e) => e.id !== 'bar1' && e.id !== 'bar2');
    design.background = backgroundUrl ? { kind: 'image', color: '#e5e7eb', src: backgroundUrl } : { kind: 'color', color: '#e5e7eb' };
    // Panel semitransparente: el texto se lee sobre cualquier imagen.
    design.elements.unshift({ id: 'panel', type: 'rect', x: 80, y: 190, w: CARD_SIZE - 160, h: CARD_SIZE - 330, rotation: 0, opacity: 0.8, fill: '#ffffff', stroke: '', stroke_width: 0, radius: 36 });
  }
  const set = (id: string, partial: Partial<CardElement>) => {
    const el = design.elements.find((e) => e.id === id);
    if (el) Object.assign(el, partial);
  };
  set('title', { text: t.title, color: t.title_color, font: t.font });
  set('name', { color: t.accent_color, font: t.font });
  set('line', { fill: t.accent_color });
  set('message', { text: t.message, color: t.text_color, font: t.font });
  set('signature', { text: t.signature, color: t.accent_color, font: t.font });
  if (!t.show_logo) design.elements = design.elements.filter((e) => e.id !== 'logo' && e.id !== 'logo-bg');
  return design;
}

// ---------------------------------------------------------------------------------------------------------------------
// Textos
// ---------------------------------------------------------------------------------------------------------------------

export interface CardVars {
  gerente?: string;
  empresa?: string;
}

/** Texto final de un elemento: el ajustado en la tarjeta (si lo hay) o el del diseño, con los campos reemplazados. */
export function resolveElementText(el: CardElement, vars: CardVars, overrides?: Record<string, string>): string {
  const raw = overrides && el.id in overrides ? overrides[el.id] : el.text ?? '';
  return overrides && el.id in overrides ? raw : fillCardText(raw, vars);
}

export function editableTexts(design: CardDesign): CardElement[] {
  return design.elements.filter((e) => e.type === 'text' && e.editable);
}

/** Texto para acompañar la imagen al enviarla por WhatsApp: los textos de la tarjeta de arriba abajo; el nombre va en negrita. */
export function cardShareText(design: CardDesign, vars: CardVars, overrides?: Record<string, string>): string {
  return design.elements
    .filter((e) => e.type === 'text')
    .slice()
    .sort((a, b) => a.y - b.y || a.x - b.x)
    .map((e) => {
      const t = resolveElementText(e, vars, overrides).trim();
      return t && (e.text ?? '').trim().toLowerCase() === '{gerente}' ? `*${t}*` : t;
    })
    .filter(Boolean)
    .join('\n\n');
}

/** Rutas de las imágenes que el diseño necesita cargar. */
export function designImageSources(design: CardDesign): string[] {
  const out = new Set<string>();
  if (design.background.kind === 'image' && design.background.src) out.add(design.background.src);
  for (const e of design.elements) if (e.type === 'image' && e.src) out.add(e.src);
  return [...out];
}

// ---------------------------------------------------------------------------------------------------------------------
// Dibujo
// ---------------------------------------------------------------------------------------------------------------------

/** Generador pseudoaleatorio fijo: el confeti queda siempre igual con la misma semilla. */
function seeded(seed: number): () => number {
  let s = seed >>> 0;
  return () => {
    s = (s + 0x6d2b79f5) >>> 0;
    let t = s;
    t = Math.imul(t ^ (t >>> 15), t | 1);
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

const PARTY_COLORS = ['#16a34a', '#f59e0b', '#ef4444', '#3b82f6', '#a855f7', '#ec4899', '#14b8a6'];

function imageSize(img: CardImage): [number, number] {
  return 'naturalWidth' in img ? [img.naturalWidth, img.naturalHeight] : [img.width, img.height];
}

function roundedRectPath(ctx: CanvasRenderingContext2D, x: number, y: number, w: number, h: number, r: number) {
  const rr = Math.max(0, Math.min(r, w / 2, h / 2));
  ctx.beginPath();
  if (rr === 0) {
    ctx.rect(x, y, w, h);
    return;
  }
  ctx.moveTo(x + rr, y);
  ctx.arcTo(x + w, y, x + w, y + h, rr);
  ctx.arcTo(x + w, y + h, x, y + h, rr);
  ctx.arcTo(x, y + h, x, y, rr);
  ctx.arcTo(x, y, x + w, y, rr);
  ctx.closePath();
}

function drawImageFit(ctx: CanvasRenderingContext2D, img: CardImage, x: number, y: number, w: number, h: number, fit: 'cover' | 'contain') {
  const [iw, ih] = imageSize(img);
  if (!iw || !ih) return;
  const scale = fit === 'cover' ? Math.max(w / iw, h / ih) : Math.min(w / iw, h / ih);
  const dw = iw * scale;
  const dh = ih * scale;
  ctx.save();
  ctx.beginPath();
  ctx.rect(x, y, w, h);
  ctx.clip();
  ctx.drawImage(img, x + (w - dw) / 2, y + (h - dh) / 2, dw, dh);
  ctx.restore();
}

function drawBackground(ctx: CanvasRenderingContext2D, bg: CardBackground, images: Map<string, CardImage | null>) {
  const S = CARD_SIZE;
  if (bg.kind === 'gradient') {
    const a = ((bg.angle ?? 135) * Math.PI) / 180;
    const dx = Math.sin(a);
    const dy = -Math.cos(a);
    const half = ((Math.abs(dx) + Math.abs(dy)) * S) / 2;
    const g = ctx.createLinearGradient(S / 2 - dx * half, S / 2 - dy * half, S / 2 + dx * half, S / 2 + dy * half);
    g.addColorStop(0, bg.color);
    g.addColorStop(1, bg.color2 ?? bg.color);
    ctx.fillStyle = g;
    ctx.fillRect(0, 0, S, S);
    return;
  }
  ctx.fillStyle = bg.color || '#ffffff';
  ctx.fillRect(0, 0, S, S);
  if (bg.kind === 'image' && bg.src) {
    const img = images.get(bg.src);
    if (img) drawImageFit(ctx, img, 0, 0, S, S, 'cover');
  }
}

function drawBalloonShape(ctx: CanvasRenderingContext2D, w: number, h: number, fill: string) {
  const bodyH = h * 0.76;
  const cx = w / 2;
  ctx.strokeStyle = 'rgba(100,116,139,0.55)';
  ctx.lineWidth = Math.max(2, w * 0.03);
  ctx.beginPath();
  ctx.moveTo(cx, bodyH);
  ctx.bezierCurveTo(cx - w * 0.2, bodyH + (h - bodyH) * 0.35, cx + w * 0.2, bodyH + (h - bodyH) * 0.65, cx, h);
  ctx.stroke();
  ctx.fillStyle = fill;
  ctx.beginPath();
  ctx.ellipse(cx, bodyH * 0.5, w / 2, bodyH / 2, 0, 0, Math.PI * 2);
  ctx.fill();
  ctx.beginPath();
  ctx.moveTo(cx, bodyH - 1);
  ctx.lineTo(cx - w * 0.08, bodyH + h * 0.04);
  ctx.lineTo(cx + w * 0.08, bodyH + h * 0.04);
  ctx.closePath();
  ctx.fill();
  ctx.fillStyle = 'rgba(255,255,255,0.35)';
  ctx.beginPath();
  ctx.ellipse(cx - w * 0.2, bodyH * 0.3, w * 0.09, bodyH * 0.16, -0.5, 0, Math.PI * 2);
  ctx.fill();
}

function drawStarShape(ctx: CanvasRenderingContext2D, w: number, h: number) {
  const cx = w / 2;
  const cy = h / 2;
  ctx.beginPath();
  for (let i = 0; i < 10; i++) {
    const r = i % 2 === 0 ? 1 : 0.45;
    const ang = -Math.PI / 2 + (i * Math.PI) / 5;
    const px = cx + Math.cos(ang) * r * (w / 2);
    const py = cy + Math.sin(ang) * r * (h / 2);
    if (i === 0) ctx.moveTo(px, py);
    else ctx.lineTo(px, py);
  }
  ctx.closePath();
}

function drawConfettiShape(ctx: CanvasRenderingContext2D, w: number, h: number, count: number, seed: number) {
  const rnd = seeded(seed);
  for (let i = 0; i < count; i++) {
    const x = rnd() * w;
    const y = rnd() * h;
    ctx.save();
    ctx.translate(x, y);
    ctx.rotate(rnd() * Math.PI);
    ctx.fillStyle = PARTY_COLORS[Math.floor(rnd() * PARTY_COLORS.length)];
    ctx.globalAlpha *= 0.85;
    if (rnd() > 0.5) ctx.fillRect(-8, -4, 16, 8);
    else {
      ctx.beginPath();
      ctx.arc(0, 0, 6 + rnd() * 4, 0, Math.PI * 2);
      ctx.fill();
    }
    ctx.restore();
  }
}

export interface TextLayout {
  size: number;
  lineH: number;
  lines: string[];
}

/** Parte el texto en líneas del ancho del cuadro; con `autofit` achica la letra hasta que quepa. */
export function layoutCardText(ctx: CanvasRenderingContext2D, el: CardElement, text: string): TextLayout {
  const stack = fontStack(el.font);
  const lh = el.line_height ?? 1.25;
  const style = `${el.italic ? 'italic ' : ''}${el.bold ? 'bold ' : 'normal '}`;
  let size = Math.max(8, el.size ?? 40);
  const measureAt = (s: number) => {
    ctx.font = `${style}${s}px ${stack}`;
    const lines = wrapTextLines(text, el.w, (t) => ctx.measureText(t).width);
    const widest = Math.max(0, ...lines.map((l) => ctx.measureText(l).width));
    return { lines, widest };
  };
  let { lines, widest } = measureAt(size);
  if (el.autofit) {
    while (size > 12 && (lines.length * size * lh > el.h || widest > el.w)) {
      size -= 2;
      ({ lines, widest } = measureAt(size));
    }
  }
  return { size, lineH: size * lh, lines };
}

function drawText(ctx: CanvasRenderingContext2D, el: CardElement, text: string) {
  if (!text.trim()) return;
  const layout = layoutCardText(ctx, el, text);
  const stack = fontStack(el.font);
  ctx.font = `${el.italic ? 'italic ' : ''}${el.bold ? 'bold ' : 'normal '}${layout.size}px ${stack}`;
  ctx.fillStyle = el.color || '#1f2937';
  ctx.textBaseline = 'middle';
  const align = el.align ?? 'center';
  ctx.textAlign = align;
  const x = align === 'left' ? 0 : align === 'right' ? el.w : el.w / 2;
  const blockH = layout.lines.length * layout.lineH;
  let y = el.autofit ? Math.max(0, (el.h - blockH) / 2) : 0;
  for (const line of layout.lines) {
    ctx.fillText(line, x, y + layout.lineH / 2);
    y += layout.lineH;
  }
}

export interface DrawCardOptions {
  design: CardDesign;
  vars?: CardVars;
  /** Textos ajustados en esta tarjeta (id del elemento → texto ya final). */
  overrides?: Record<string, string>;
  logo?: CardImage | null;
  images?: Map<string, CardImage | null>;
  /** En el editor: dibuja un recuadro donde falta el logo o una imagen. */
  placeholders?: boolean;
}

export function drawCardDesign(canvas: HTMLCanvasElement, opts: DrawCardOptions): void {
  const { design, vars = {}, overrides, logo, images = new Map<string, CardImage | null>(), placeholders } = opts;
  canvas.width = CARD_SIZE;
  canvas.height = CARD_SIZE;
  const ctx = canvas.getContext('2d');
  if (!ctx) return;
  drawBackground(ctx, design.background, images);
  for (const el of design.elements) {
    ctx.save();
    ctx.globalAlpha = Math.max(0, Math.min(1, el.opacity));
    ctx.translate(el.x + el.w / 2, el.y + el.h / 2);
    ctx.rotate((el.rotation * Math.PI) / 180);
    ctx.translate(-el.w / 2, -el.h / 2);
    switch (el.type) {
      case 'text':
        drawText(ctx, el, resolveElementText(el, vars, overrides));
        break;
      case 'rect':
      case 'ellipse': {
        if (el.type === 'rect') roundedRectPath(ctx, 0, 0, el.w, el.h, el.radius ?? 0);
        else {
          ctx.beginPath();
          ctx.ellipse(el.w / 2, el.h / 2, el.w / 2, el.h / 2, 0, 0, Math.PI * 2);
        }
        if (el.fill) {
          ctx.fillStyle = el.fill;
          ctx.fill();
        }
        if (el.stroke && (el.stroke_width ?? 0) > 0) {
          ctx.strokeStyle = el.stroke;
          ctx.lineWidth = el.stroke_width ?? 0;
          ctx.stroke();
        }
        break;
      }
      case 'star': {
        drawStarShape(ctx, el.w, el.h);
        ctx.fillStyle = el.fill || '#fbbf24';
        ctx.fill();
        if (el.stroke && (el.stroke_width ?? 0) > 0) {
          ctx.strokeStyle = el.stroke;
          ctx.lineWidth = el.stroke_width ?? 0;
          ctx.lineJoin = 'round';
          ctx.stroke();
        }
        break;
      }
      case 'balloon':
        drawBalloonShape(ctx, el.w, el.h, el.fill || '#ec4899');
        break;
      case 'confetti':
        drawConfettiShape(ctx, el.w, el.h, el.count ?? 40, el.seed ?? 1);
        break;
      case 'logo':
      case 'image': {
        const img = el.type === 'logo' ? logo : el.src ? images.get(el.src) : null;
        if (img) drawImageFit(ctx, img, 0, 0, el.w, el.h, el.type === 'logo' ? 'contain' : el.fit ?? 'cover');
        else if (placeholders) {
          ctx.setLineDash([10, 8]);
          ctx.strokeStyle = 'rgba(100,116,139,0.8)';
          ctx.lineWidth = 3;
          ctx.strokeRect(0, 0, el.w, el.h);
          ctx.setLineDash([]);
          ctx.fillStyle = 'rgba(100,116,139,0.9)';
          ctx.font = '600 28px sans-serif';
          ctx.textAlign = 'center';
          ctx.textBaseline = 'middle';
          ctx.fillText(el.type === 'logo' ? 'Logo del estudio' : 'Imagen', el.w / 2, el.h / 2);
        }
        break;
      }
    }
    ctx.restore();
  }
}

// ---------------------------------------------------------------------------------------------------------------------
// Geometría del editor
// ---------------------------------------------------------------------------------------------------------------------

export interface Point {
  x: number;
  y: number;
}

const rad = (deg: number) => (deg * Math.PI) / 180;

export function elementCenter(el: Pick<CardElement, 'x' | 'y' | 'w' | 'h'>): Point {
  return { x: el.x + el.w / 2, y: el.y + el.h / 2 };
}

function rotate(p: Point, deg: number): Point {
  const c = Math.cos(rad(deg));
  const s = Math.sin(rad(deg));
  return { x: p.x * c - p.y * s, y: p.x * s + p.y * c };
}

/** ¿El punto (en coordenadas de la tarjeta) cae dentro del elemento, aunque esté girado? */
export function pointInElement(el: CardElement, p: Point): boolean {
  const c = elementCenter(el);
  const l = rotate({ x: p.x - c.x, y: p.y - c.y }, -el.rotation);
  return Math.abs(l.x) <= el.w / 2 && Math.abs(l.y) <= el.h / 2;
}

/** El elemento más arriba bajo el punto, ignorando los bloqueados. */
export function hitTestElement(design: CardDesign, p: Point): CardElement | null {
  for (let i = design.elements.length - 1; i >= 0; i--) {
    const el = design.elements[i];
    if (!el.locked && pointInElement(el, p)) return el;
  }
  return null;
}

export type ResizeHandle = 'nw' | 'n' | 'ne' | 'e' | 'se' | 's' | 'sw' | 'w';

const HANDLE_DIR: Record<ResizeHandle, [number, number]> = {
  nw: [-1, -1],
  n: [0, -1],
  ne: [1, -1],
  e: [1, 0],
  se: [1, 1],
  s: [0, 1],
  sw: [-1, 1],
  w: [-1, 0],
};

export const RESIZE_HANDLES = Object.keys(HANDLE_DIR) as ResizeHandle[];

export function handleDirection(h: ResizeHandle): [number, number] {
  return HANDLE_DIR[h];
}

export interface ResizeResult {
  x: number;
  y: number;
  w: number;
  h: number;
}

/**
 * Nueva caja al arrastrar un tirador con el puntero en `p`. El tirador opuesto queda fijo, también en elementos girados.
 * `keepRatio` conserva la proporción (solo se usa en las esquinas).
 */
export function resizeBox(start: Pick<CardElement, 'x' | 'y' | 'w' | 'h' | 'rotation'>, handle: ResizeHandle, p: Point, keepRatio: boolean, min = 12): ResizeResult {
  const [hx, hy] = HANDLE_DIR[handle];
  const c = elementCenter(start);
  const anchorLocal = { x: -hx * (start.w / 2), y: -hy * (start.h / 2) };
  const ra = rotate(anchorLocal, start.rotation);
  const anchor = { x: c.x + ra.x, y: c.y + ra.y };
  const v = rotate({ x: p.x - anchor.x, y: p.y - anchor.y }, -start.rotation);
  let nw = hx !== 0 ? Math.max(min, hx * v.x) : start.w;
  let nh = hy !== 0 ? Math.max(min, hy * v.y) : start.h;
  if (keepRatio && hx !== 0 && hy !== 0) {
    const s = Math.max(nw / start.w, nh / start.h);
    nw = Math.max(min, start.w * s);
    nh = Math.max(min, start.h * s);
  }
  const off = rotate({ x: hx * (nw / 2), y: hy * (nh / 2) }, start.rotation);
  const ncx = anchor.x + off.x;
  const ncy = anchor.y + off.y;
  return { x: ncx - nw / 2, y: ncy - nh / 2, w: nw, h: nh };
}

/** Ángulo nuevo al girar con el puntero en `p`; con `snap` se ajusta a múltiplos de 15°. */
export function rotateAngle(el: Pick<CardElement, 'x' | 'y' | 'w' | 'h' | 'rotation'>, startPointer: Point, p: Point, snap: boolean): number {
  const c = elementCenter(el);
  const a0 = Math.atan2(startPointer.y - c.y, startPointer.x - c.x);
  const a1 = Math.atan2(p.y - c.y, p.x - c.x);
  let deg = el.rotation + ((a1 - a0) * 180) / Math.PI;
  if (snap) deg = Math.round(deg / 15) * 15;
  else {
    const near = Math.round(deg / 90) * 90;
    if (Math.abs(deg - near) < 3) deg = near;
  }
  deg = ((deg + 180) % 360 + 360) % 360 - 180;
  return Math.round(deg * 10) / 10;
}

export interface SnapResult {
  x: number;
  y: number;
  guideX: boolean;
  guideY: boolean;
}

/** Imanta el centro del elemento al centro de la tarjeta (y sus bordes a los de la tarjeta) al arrastrarlo. */
export function snapMove(el: Pick<CardElement, 'w' | 'h'>, x: number, y: number, threshold = 10): SnapResult {
  const mid = CARD_SIZE / 2;
  let guideX = false;
  let guideY = false;
  let nx = x;
  let ny = y;
  if (Math.abs(x + el.w / 2 - mid) < threshold) {
    nx = mid - el.w / 2;
    guideX = true;
  } else if (Math.abs(x) < threshold) nx = 0;
  else if (Math.abs(x + el.w - CARD_SIZE) < threshold) nx = CARD_SIZE - el.w;
  if (Math.abs(y + el.h / 2 - mid) < threshold) {
    ny = mid - el.h / 2;
    guideY = true;
  } else if (Math.abs(y) < threshold) ny = 0;
  else if (Math.abs(y + el.h - CARD_SIZE) < threshold) ny = CARD_SIZE - el.h;
  return { x: nx, y: ny, guideX, guideY };
}

/** Mueve un elemento en la lista de capas (índice mayor = más arriba). */
export function moveLayer(elements: CardElement[], id: string, to: 'front' | 'back' | 'up' | 'down'): CardElement[] {
  const i = elements.findIndex((e) => e.id === id);
  if (i < 0) return elements;
  const out = elements.slice();
  const [el] = out.splice(i, 1);
  const j = to === 'front' ? out.length : to === 'back' ? 0 : to === 'up' ? Math.min(out.length, i + 1) : Math.max(0, i - 1);
  out.splice(j, 0, el);
  return out;
}

export function describeElement(el: CardElement): string {
  if (el.type === 'text') {
    const t = (el.label || el.text || '').replace(/\s+/g, ' ').trim();
    return t ? (t.length > 28 ? `${t.slice(0, 28)}…` : t) : 'Texto vacío';
  }
  return CARD_ELEMENT_LABEL[el.type];
}
