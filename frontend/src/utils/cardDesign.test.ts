import { describe, expect, it } from 'vitest';
import { defaultBirthdayCardTemplate } from './birthdayCard';
import {
  CARD_PRESETS,
  CARD_SIZE,
  cardShareText,
  editableTexts,
  hitTestElement,
  legacyToDesign,
  moveLayer,
  newCardElement,
  pointInElement,
  presetDesign,
  resizeBox,
  resolveElementText,
  rotateAngle,
  snapMove,
  type CardElement,
} from './cardDesign';

const box = (p: Partial<CardElement> = {}): CardElement => ({ id: 'a', type: 'rect', x: 100, y: 100, w: 200, h: 100, rotation: 0, opacity: 1, ...p });

describe('diseño de la tarjeta de cumpleaños', () => {
  it('todas las plantillas son diseños válidos con ids únicos y dentro de los límites del servidor', () => {
    for (const p of CARD_PRESETS) {
      const d = presetDesign(p.id, 'Estudio Pérez');
      expect(d.version).toBe(2);
      expect(d.elements.length).toBeGreaterThan(3);
      expect(d.elements.length).toBeLessThanOrEqual(120);
      expect(new Set(d.elements.map((e) => e.id)).size).toBe(d.elements.length);
      for (const e of d.elements) {
        expect(e.w).toBeGreaterThan(0);
        expect(e.h).toBeGreaterThan(0);
        expect(e.opacity).toBeGreaterThanOrEqual(0);
        expect(e.opacity).toBeLessThanOrEqual(1);
        if (e.type === 'text') expect((e.text ?? '').length).toBeLessThanOrEqual(600);
      }
      expect(JSON.stringify(d).length).toBeLessThan(100 * 1024);
    }
    expect(presetDesign('globos', 'Estudio Pérez').elements.find((e) => e.id === 'signature')?.text).toContain('Estudio Pérez');
  });

  it('los textos editables son nombre, mensaje y firma, y se llenan con los datos de la tarjeta', () => {
    const d = presetDesign('globos');
    const ed = editableTexts(d);
    expect(ed.map((e) => e.id)).toEqual(['name', 'message', 'signature']);
    const vars = { gerente: 'Ana Ruiz', empresa: 'ACME S.A.C.' };
    expect(resolveElementText(ed[0], vars)).toBe('Ana Ruiz');
    expect(resolveElementText(ed[1], vars)).toContain('ACME S.A.C.');
    // Lo ajustado a mano en la tarjeta se respeta tal cual, sin volver a reemplazar campos.
    expect(resolveElementText(ed[0], vars, { name: 'Sr. Ruiz' })).toBe('Sr. Ruiz');
    expect(cardShareText(d, vars)).toMatch(/^¡Feliz cumpleaños!\n\n\*Ana Ruiz\*\n\nQue este/);
  });

  it('convierte la plantilla fija anterior conservando sus textos, colores y fondo propio', () => {
    const t = { ...defaultBirthdayCardTemplate('Estudio'), title: 'Felicidades', accent_color: '#112233', show_logo: false };
    const d = legacyToDesign(t, '', 'Estudio');
    expect(d.elements.find((e) => e.id === 'title')?.text).toBe('Felicidades');
    expect(d.elements.find((e) => e.id === 'name')?.color).toBe('#112233');
    expect(d.elements.some((e) => e.type === 'logo')).toBe(false);
    const custom = legacyToDesign({ ...t, design: 'custom' }, '/storage/firm/birthday_bg_x.png');
    expect(custom.background).toMatchObject({ kind: 'image', src: '/storage/firm/birthday_bg_x.png' });
    expect(custom.elements[0].id).toBe('panel');
  });

  it('detecta el elemento bajo el puntero, también girado, e ignora los bloqueados', () => {
    const e = box({ rotation: 90 }); // 200×100 girado: ocupa 100 de ancho × 200 de alto alrededor de (200,150)
    expect(pointInElement(e, { x: 200, y: 240 })).toBe(true);
    expect(pointInElement(e, { x: 290, y: 150 })).toBe(false);
    const top = box({ id: 'top', x: 150 });
    const d = { version: 2 as const, background: { kind: 'color' as const, color: '#fff' }, elements: [box(), top] };
    expect(hitTestElement(d, { x: 200, y: 150 })?.id).toBe('top');
    d.elements[1] = { ...top, locked: true };
    expect(hitTestElement(d, { x: 200, y: 150 })?.id).toBe('a');
  });

  it('al cambiar de tamaño el tirador opuesto queda fijo', () => {
    const e = box();
    const r = resizeBox(e, 'se', { x: 400, y: 260 }, false);
    expect(r).toEqual({ x: 100, y: 100, w: 300, h: 160 });
    const l = resizeBox(e, 'w', { x: 50, y: 999 }, false);
    expect(l).toEqual({ x: 50, y: 100, w: 250, h: 100 });
    const k = resizeBox(e, 'se', { x: 500, y: 150 }, true);
    expect(k.w / k.h).toBeCloseTo(2);
    expect(resizeBox(e, 'e', { x: 0, y: 0 }, false).w).toBe(12);
    // Girado 90°: el borde "este" apunta hacia abajo; arrastrarlo 100 px abajo suma 100 de ancho y deja fijo el lado opuesto.
    const rot = box({ rotation: 90 });
    const g = resizeBox(rot, 'e', { x: 200, y: 350 }, false);
    expect(g.w).toBeCloseTo(300);
    expect(g.y + g.h / 2 + 0).toBeGreaterThan(0);
  });

  it('el giro se ajusta a ángulos redondos', () => {
    const e = box();
    expect(rotateAngle(e, { x: 400, y: 150 }, { x: 200, y: 400 }, false)).toBe(90);
    expect(Math.abs(rotateAngle(e, { x: 400, y: 150 }, { x: 330, y: 330 }, true) % 15)).toBe(0);
  });

  it('el arrastre se imanta al centro y a los bordes de la tarjeta', () => {
    const s = snapMove({ w: 200, h: 100 }, 442, 3);
    expect(s).toEqual({ x: 440, y: 0, guideX: true, guideY: false });
    expect(snapMove({ w: 200, h: 100 }, 300, 300)).toEqual({ x: 300, y: 300, guideX: false, guideY: false });
    expect(snapMove({ w: 200, h: 100 }, CARD_SIZE - 203, 0).x).toBe(CARD_SIZE - 200);
  });

  it('ordena las capas y crea elementos centrados', () => {
    const els = [box({ id: 'a' }), box({ id: 'b' }), box({ id: 'c' })];
    expect(moveLayer(els, 'a', 'front').map((e) => e.id)).toEqual(['b', 'c', 'a']);
    expect(moveLayer(els, 'c', 'back').map((e) => e.id)).toEqual(['c', 'a', 'b']);
    expect(moveLayer(els, 'b', 'up').map((e) => e.id)).toEqual(['a', 'c', 'b']);
    expect(moveLayer(els, 'a', 'down').map((e) => e.id)).toEqual(['a', 'b', 'c']);
    const t = newCardElement('text');
    expect(t.x + t.w / 2).toBe(CARD_SIZE / 2);
    expect(t.type).toBe('text');
  });
});
