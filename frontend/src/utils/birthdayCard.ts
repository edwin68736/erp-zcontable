import { loadImageBlobForPdf } from './pdfLogo';

/**
 * Tarjeta de cumpleaños de los gerentes. El diseño es GLOBAL (Ajustes → Tarjeta de cumpleaños) y se dibuja en un
 * canvas de 1080×1080 (cuadrado: el formato que mejor se ve en WhatsApp). La vista previa de Ajustes y la ventana
 * «Generar tarjeta» usan este mismo dibujo, así lo que se diseña es lo que sale.
 */

export const CARD_SIZE = 1080;

export type BirthdayCardDesign = 'globos' | 'confeti' | 'elegante' | 'minimal' | 'verde' | 'custom';
export type BirthdayCardFont = 'moderna' | 'clasica' | 'manuscrita' | 'redonda';

export interface BirthdayCardTemplate {
  design: BirthdayCardDesign;
  font: BirthdayCardFont;
  accent_color: string;
  title_color: string;
  text_color: string;
  title: string;
  /** Admite los campos {gerente} y {empresa}. */
  message: string;
  signature: string;
  show_logo: boolean;
}

/** Textos que se dibujan en una tarjeta concreta (ya con los campos reemplazados). */
export interface BirthdayCardContent {
  title: string;
  name: string;
  message: string;
  signature: string;
}

export const BIRTHDAY_CARD_DESIGNS: {
  id: BirthdayCardDesign;
  label: string;
  /** Colores sugeridos al elegir el diseño (se pueden cambiar después). */
  colors: { accent: string; title: string; text: string };
  /** Muestra para el selector. */
  swatch: [string, string];
}[] = [
  { id: 'globos', label: 'Globos', colors: { accent: '#16a34a', title: '#166534', text: '#1f2937' }, swatch: ['#ecfdf5', '#bbf7d0'] },
  { id: 'confeti', label: 'Confeti', colors: { accent: '#16a34a', title: '#14532d', text: '#1f2937' }, swatch: ['#ffffff', '#fde68a'] },
  { id: 'elegante', label: 'Elegante', colors: { accent: '#d4af37', title: '#f5e7b2', text: '#f3f4f6' }, swatch: ['#0b2e22', '#14532d'] },
  { id: 'minimal', label: 'Minimalista', colors: { accent: '#16a34a', title: '#111827', text: '#374151' }, swatch: ['#ffffff', '#f3f4f6'] },
  { id: 'verde', label: 'Verde ZContable', colors: { accent: '#fde68a', title: '#ffffff', text: '#ecfdf5' }, swatch: ['#15803d', '#166534'] },
  { id: 'custom', label: 'Imagen propia', colors: { accent: '#16a34a', title: '#14532d', text: '#1f2937' }, swatch: ['#e5e7eb', '#cbd5e1'] },
];

export const BIRTHDAY_CARD_FONTS: { id: BirthdayCardFont; label: string; stack: string }[] = [
  { id: 'redonda', label: 'Redondeada', stack: "'Trebuchet MS', 'Arial Rounded MT Bold', 'Segoe UI', sans-serif" },
  { id: 'moderna', label: 'Moderna', stack: "'Segoe UI', 'Helvetica Neue', Arial, sans-serif" },
  { id: 'clasica', label: 'Clásica', stack: "Georgia, 'Times New Roman', serif" },
  { id: 'manuscrita', label: 'Manuscrita', stack: "'Segoe Script', 'Brush Script MT', 'Lucida Handwriting', cursive" },
];

export const BIRTHDAY_CARD_LIMITS = { title: 80, message: 400, signature: 120 } as const;

export function defaultBirthdayCardTemplate(firmName = 'ZContable'): BirthdayCardTemplate {
  const base = BIRTHDAY_CARD_DESIGNS[0].colors;
  return {
    design: 'globos',
    font: 'redonda',
    accent_color: base.accent,
    title_color: base.title,
    text_color: base.text,
    title: '¡Feliz cumpleaños!',
    message:
      'Que este nuevo año de vida venga lleno de salud, alegría y muchos éxitos para usted y para {empresa}. ¡Gracias por confiar en nosotros!',
    signature: `Con aprecio, ${firmName}`,
    show_logo: true,
  };
}

/** Reemplaza {gerente} y {empresa} (sin importar mayúsculas). Un campo sin dato queda con un texto neutro. */
export function fillCardText(text: string, vars: { gerente?: string; empresa?: string }): string {
  const gerente = (vars.gerente ?? '').trim() || 'estimado cliente';
  const empresa = (vars.empresa ?? '').trim() || 'su empresa';
  return (
    text
      .replace(/\{gerente\}/gi, gerente)
      .replace(/\{empresa\}/gi, empresa)
      // «…S.A.C.» + «.» del mensaje no debe quedar «S.A.C..» (los puntos suspensivos no se tocan).
      .replace(/([^.])\.\.(?!\.)/g, '$1.')
  );
}

/** Parte un texto en líneas que no pasen de `maxWidth` según `measure`; respeta los saltos de línea. */
export function wrapTextLines(text: string, maxWidth: number, measure: (s: string) => number): string[] {
  const out: string[] = [];
  for (const para of text.replace(/\r\n?/g, '\n').split('\n')) {
    const words = para.split(/\s+/).filter(Boolean);
    if (words.length === 0) {
      out.push('');
      continue;
    }
    let line = '';
    for (const w of words) {
      const next = line ? `${line} ${w}` : w;
      if (line && measure(next) > maxWidth) {
        out.push(line);
        line = w;
      } else {
        line = next;
      }
    }
    out.push(line);
  }
  return out;
}

export type CardImage = ImageBitmap | HTMLImageElement;

const imageCache = new Map<string, Promise<CardImage | null>>();

/** Descarga la imagen (logo o fondo) como Blob, para que el canvas no quede «contaminado» y se pueda exportar a PNG. */
export function loadCardImage(url: string | undefined | null): Promise<CardImage | null> {
  const key = (url ?? '').trim();
  if (!key) return Promise.resolve(null);
  let p = imageCache.get(key);
  if (!p) {
    p = (async () => {
      try {
        const blob = await loadImageBlobForPdf(key);
        if (!blob) return null;
        return await createImageBitmap(blob);
      } catch {
        return null;
      }
    })();
    // Un fallo también se recuerda (cada redibujo no debe volver a pedir una imagen que no existe); al subir otra imagen la URL cambia.
    imageCache.set(key, p);
  }
  return p;
}

// ---------------------------------------------------------------------------------------------------------------------
// Dibujo
// ---------------------------------------------------------------------------------------------------------------------

/** Generador pseudoaleatorio fijo: el confeti queda siempre igual para la misma tarjeta. */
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

function drawBalloon(ctx: CanvasRenderingContext2D, x: number, y: number, r: number, color: string) {
  ctx.save();
  ctx.strokeStyle = 'rgba(100,116,139,0.55)';
  ctx.lineWidth = 3;
  ctx.beginPath();
  ctx.moveTo(x, y + r * 1.25);
  ctx.bezierCurveTo(x - r * 0.4, y + r * 1.8, x + r * 0.4, y + r * 2.1, x, y + r * 2.7);
  ctx.stroke();
  ctx.fillStyle = color;
  ctx.beginPath();
  ctx.ellipse(x, y, r, r * 1.25, 0, 0, Math.PI * 2);
  ctx.fill();
  ctx.fillStyle = 'rgba(255,255,255,0.35)';
  ctx.beginPath();
  ctx.ellipse(x - r * 0.35, y - r * 0.45, r * 0.22, r * 0.4, -0.5, 0, Math.PI * 2);
  ctx.fill();
  ctx.beginPath();
  ctx.moveTo(x, y + r * 1.25);
  ctx.lineTo(x - r * 0.16, y + r * 1.5);
  ctx.lineTo(x + r * 0.16, y + r * 1.5);
  ctx.closePath();
  ctx.fillStyle = color;
  ctx.fill();
  ctx.restore();
}

function drawConfetti(ctx: CanvasRenderingContext2D, count: number, seed: number, avoid?: { x: number; y: number; w: number; h: number }) {
  const rnd = seeded(seed);
  for (let i = 0; i < count; i++) {
    const x = rnd() * CARD_SIZE;
    const y = rnd() * CARD_SIZE;
    if (avoid && x > avoid.x && x < avoid.x + avoid.w && y > avoid.y && y < avoid.y + avoid.h) continue;
    ctx.save();
    ctx.translate(x, y);
    ctx.rotate(rnd() * Math.PI);
    ctx.fillStyle = PARTY_COLORS[Math.floor(rnd() * PARTY_COLORS.length)];
    ctx.globalAlpha = 0.85;
    if (rnd() > 0.5) ctx.fillRect(-8, -4, 16, 8);
    else {
      ctx.beginPath();
      ctx.arc(0, 0, 6 + rnd() * 4, 0, Math.PI * 2);
      ctx.fill();
    }
    ctx.restore();
  }
}

function drawCover(ctx: CanvasRenderingContext2D, img: CardImage) {
  const iw = 'naturalWidth' in img ? img.naturalWidth : img.width;
  const ih = 'naturalHeight' in img ? img.naturalHeight : img.height;
  if (!iw || !ih) return;
  const scale = Math.max(CARD_SIZE / iw, CARD_SIZE / ih);
  const w = iw * scale;
  const h = ih * scale;
  ctx.drawImage(img, (CARD_SIZE - w) / 2, (CARD_SIZE - h) / 2, w, h);
}

function roundedRect(ctx: CanvasRenderingContext2D, x: number, y: number, w: number, h: number, r: number) {
  ctx.beginPath();
  ctx.moveTo(x + r, y);
  ctx.arcTo(x + w, y, x + w, y + h, r);
  ctx.arcTo(x + w, y + h, x, y + h, r);
  ctx.arcTo(x, y + h, x, y, r);
  ctx.arcTo(x, y, x + w, y, r);
  ctx.closePath();
}

function drawBackground(ctx: CanvasRenderingContext2D, t: BirthdayCardTemplate, bg: CardImage | null) {
  const S = CARD_SIZE;
  const gradient = (a: string, b: string) => {
    const g = ctx.createLinearGradient(0, 0, S, S);
    g.addColorStop(0, a);
    g.addColorStop(1, b);
    ctx.fillStyle = g;
    ctx.fillRect(0, 0, S, S);
  };
  switch (t.design) {
    case 'globos': {
      gradient('#ecfdf5', '#d1fae5');
      drawBalloon(ctx, 95, 150, 58, '#22c55e');
      drawBalloon(ctx, 205, 95, 46, '#f59e0b');
      drawBalloon(ctx, 985, 150, 60, '#3b82f6');
      drawBalloon(ctx, 875, 100, 46, '#ec4899');
      drawBalloon(ctx, 80, 880, 50, '#a855f7');
      drawBalloon(ctx, 1000, 870, 52, '#14b8a6');
      drawConfetti(ctx, 40, 11, { x: 100, y: 230, w: 880, h: 720 });
      break;
    }
    case 'confeti': {
      ctx.fillStyle = '#ffffff';
      ctx.fillRect(0, 0, S, S);
      drawConfetti(ctx, 90, 7, { x: 110, y: 200, w: 860, h: 700 });
      break;
    }
    case 'elegante': {
      gradient('#0b2e22', '#14532d');
      ctx.strokeStyle = t.accent_color;
      ctx.lineWidth = 4;
      ctx.strokeRect(42, 42, S - 84, S - 84);
      ctx.lineWidth = 1.5;
      ctx.strokeRect(62, 62, S - 124, S - 124);
      break;
    }
    case 'minimal': {
      ctx.fillStyle = '#ffffff';
      ctx.fillRect(0, 0, S, S);
      ctx.fillStyle = t.accent_color;
      ctx.fillRect(0, 0, S, 26);
      ctx.fillRect(0, S - 26, S, 26);
      break;
    }
    case 'verde': {
      gradient('#15803d', '#14532d');
      ctx.fillStyle = 'rgba(255,255,255,0.07)';
      ctx.beginPath();
      ctx.arc(S - 90, 110, 260, 0, Math.PI * 2);
      ctx.fill();
      ctx.beginPath();
      ctx.arc(60, S - 80, 220, 0, Math.PI * 2);
      ctx.fill();
      break;
    }
    case 'custom': {
      ctx.fillStyle = '#e5e7eb';
      ctx.fillRect(0, 0, S, S);
      if (bg) drawCover(ctx, bg);
      // Panel semitransparente: el texto se lee sobre cualquier imagen.
      ctx.fillStyle = 'rgba(255,255,255,0.8)';
      roundedRect(ctx, 80, 190, S - 160, S - 330, 36);
      ctx.fill();
      break;
    }
  }
}

function fontStack(font: BirthdayCardFont): string {
  return (BIRTHDAY_CARD_FONTS.find((f) => f.id === font) ?? BIRTHDAY_CARD_FONTS[0]).stack;
}

/** Tamaño de letra más grande (hasta `max`) con el que el texto cabe en `maxWidth`. */
function fitFontSize(ctx: CanvasRenderingContext2D, text: string, weight: string, stack: string, max: number, min: number, maxWidth: number) {
  let size = max;
  while (size > min) {
    ctx.font = `${weight} ${size}px ${stack}`;
    if (ctx.measureText(text).width <= maxWidth) break;
    size -= 2;
  }
  ctx.font = `${weight} ${size}px ${stack}`;
  return size;
}

export interface DrawBirthdayCardInput {
  template: BirthdayCardTemplate;
  content: BirthdayCardContent;
  logo?: CardImage | null;
  background?: CardImage | null;
}

export function drawBirthdayCard(canvas: HTMLCanvasElement, input: DrawBirthdayCardInput): void {
  const { template: t, content, logo, background } = input;
  const S = CARD_SIZE;
  canvas.width = S;
  canvas.height = S;
  const ctx = canvas.getContext('2d');
  if (!ctx) return;
  const stack = fontStack(t.font);
  const maxW = 820;
  const cx = S / 2;

  drawBackground(ctx, t, background ?? null);
  ctx.textAlign = 'center';
  ctx.textBaseline = 'alphabetic';

  // Logo (arriba, centrado)
  let top = 110;
  if (t.show_logo && logo) {
    const lw = 'naturalWidth' in logo ? logo.naturalWidth : logo.width;
    const lh = 'naturalHeight' in logo ? logo.naturalHeight : logo.height;
    if (lw && lh) {
      const scale = Math.min(300 / lw, 110 / lh);
      const w = lw * scale;
      const h = lh * scale;
      if (t.design === 'elegante' || t.design === 'verde') {
        // Sobre fondos oscuros el logo se apoya en una pastilla clara para que se vea.
        ctx.fillStyle = 'rgba(255,255,255,0.92)';
        roundedRect(ctx, cx - w / 2 - 22, 78 - 12, w + 44, h + 24, 22);
        ctx.fill();
      }
      ctx.drawImage(logo, cx - w / 2, 78, w, h);
      top = 78 + h;
    }
  }

  // Título
  const title = content.title.trim();
  let y = Math.max(top + 120, 330);
  if (title) {
    const size = fitFontSize(ctx, title, 'bold', stack, 104, 44, maxW);
    ctx.fillStyle = t.title_color;
    ctx.fillText(title, cx, y);
    y += size * 0.35;
  }

  // Nombre del gerente
  const name = content.name.trim();
  if (name) {
    y += 40;
    const size = fitFontSize(ctx, name, 'bold', stack, 80, 36, maxW);
    y += size * 0.85;
    ctx.fillStyle = t.accent_color;
    ctx.fillText(name, cx, y);
    y += 22;
    ctx.fillStyle = t.accent_color;
    ctx.globalAlpha = 0.7;
    ctx.fillRect(cx - 90, y, 180, 4);
    ctx.globalAlpha = 1;
  }

  // Mensaje (se achica la letra si es largo)
  const message = content.message.trim();
  const signature = content.signature.trim();
  const bottomLimit = signature ? 900 : 960;
  if (message) {
    y += 50;
    let size = 42;
    let lines: string[] = [];
    let lineH = 0;
    for (; size >= 24; size -= 2) {
      ctx.font = `normal ${size}px ${stack}`;
      lines = wrapTextLines(message, maxW, (s) => ctx.measureText(s).width);
      lineH = size * 1.38;
      if (y + lines.length * lineH <= bottomLimit) break;
    }
    ctx.fillStyle = t.text_color;
    for (const line of lines) {
      y += lineH;
      ctx.fillText(line, cx, y - lineH * 0.2);
    }
  }

  // Firma
  if (signature) {
    ctx.font = `italic 38px ${stack}`;
    const lines = wrapTextLines(signature, maxW, (s) => ctx.measureText(s).width).slice(0, 2);
    ctx.fillStyle = t.accent_color;
    let sy = 960 - (lines.length - 1) * 44;
    for (const line of lines) {
      ctx.fillText(line, cx, sy);
      sy += 44;
    }
  }
}

export function canvasToPngBlob(canvas: HTMLCanvasElement): Promise<Blob | null> {
  return new Promise((resolve) => canvas.toBlob((b) => resolve(b), 'image/png'));
}

/** Nombre de archivo seguro: «tarjeta-cumpleanos-razon-social.png». */
export function birthdayCardFileName(company: string): string {
  const slug = company
    .normalize('NFD')
    .replace(/[\u0300-\u036f]/g, '')
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '')
    .slice(0, 50);
  return `tarjeta-cumpleanos-${slug || 'cliente'}.png`;
}

/** Texto para acompañar la imagen al enviarla por WhatsApp. */
export function birthdayCardShareText(c: BirthdayCardContent): string {
  return [c.title.trim(), c.name.trim() ? `*${c.name.trim()}*` : '', c.message.trim(), c.signature.trim()].filter(Boolean).join('\n\n');
}
