import { loadImageBlobForPdf } from './pdfLogo';

/**
 * Utilitarios de la tarjeta de cumpleaños de los gerentes. El diseño (fondo y elementos) vive en `cardDesign.ts`;
 * aquí quedan los textos con campos, la carga de imágenes y los nombres de archivo. La plantilla fija anterior
 * (`BirthdayCardTemplate`) se conserva solo para convertir a diseño libre lo que el estudio ya había guardado.
 */

export type BirthdayCardDesign = 'globos' | 'confeti' | 'elegante' | 'minimal' | 'verde' | 'custom';
export type BirthdayCardFont = 'moderna' | 'clasica' | 'manuscrita' | 'redonda' | 'impacto' | 'palatino';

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
  { id: 'impacto', label: 'Impacto', stack: "Impact, Haettenschweiler, 'Arial Narrow Bold', sans-serif" },
  { id: 'palatino', label: 'Elegante (serif)', stack: "'Palatino Linotype', 'Book Antiqua', Palatino, serif" },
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
