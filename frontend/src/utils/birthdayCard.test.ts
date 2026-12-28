import { describe, expect, it } from 'vitest';
import { birthdayCardFileName, birthdayCardShareText, defaultBirthdayCardTemplate, fillCardText, wrapTextLines } from './birthdayCard';

const measure = (s: string) => s.length * 10;

describe('tarjeta de cumpleaños', () => {
  it('reemplaza los campos y usa un texto neutro si falta el dato', () => {
    expect(fillCardText('Hola {gerente} de {EMPRESA}', { gerente: ' Ana ', empresa: 'ACME' })).toBe('Hola Ana de ACME');
    expect(fillCardText('Hola {gerente} de {empresa}', {})).toBe('Hola estimado cliente de su empresa');
    // Empresa que ya termina en punto + punto del mensaje: un solo punto; los puntos suspensivos se respetan.
    expect(fillCardText('Para {empresa}. Gracias...', { empresa: 'ACME S.A.C.' })).toBe('Para ACME S.A.C. Gracias...');
  });

  it('parte el texto por ancho y respeta los saltos de línea', () => {
    expect(wrapTextLines('uno dos tres cuatro', 90, measure)).toEqual(['uno dos', 'tres', 'cuatro']);
    expect(wrapTextLines('a\n\nb', 100, measure)).toEqual(['a', '', 'b']);
    // Una palabra más larga que el ancho no se pierde.
    expect(wrapTextLines('supercalifragilistico x', 50, measure)).toEqual(['supercalifragilistico', 'x']);
  });

  it('la plantilla por defecto es válida y usa el nombre del estudio', () => {
    const t = defaultBirthdayCardTemplate('Estudio Pérez');
    expect(t.signature).toContain('Estudio Pérez');
    expect(t.message).toContain('{empresa}');
    expect(t.title.length).toBeLessThanOrEqual(80);
    expect(t.message.length).toBeLessThanOrEqual(400);
  });

  it('arma un nombre de archivo seguro', () => {
    expect(birthdayCardFileName('Ñandú & Cía S.A.C.')).toBe('tarjeta-cumpleanos-nandu-cia-s-a-c.png');
    expect(birthdayCardFileName('***')).toBe('tarjeta-cumpleanos-cliente.png');
  });

  it('el texto para compartir omite lo vacío', () => {
    expect(birthdayCardShareText({ title: '¡Feliz!', name: 'Ana', message: 'Mensaje', signature: '' })).toBe('¡Feliz!\n\n*Ana*\n\nMensaje');
  });
});
