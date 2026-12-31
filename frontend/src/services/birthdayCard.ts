import client from '../api/client';
import type { BirthdayCardTemplate } from '../utils/birthdayCard';
import { legacyToDesign, presetDesign, type CardDesign } from '../utils/cardDesign';

export interface BirthdayCardData {
  /** Diseño libre guardado por el editor; null = aún no se usó el editor. */
  design: CardDesign | null;
  /** Plantilla fija anterior: solo viene si no hay diseño, para convertirla al abrir el editor. */
  template: BirthdayCardTemplate | null;
  background_url: string;
  logo_url: string;
  firm_name: string;
}

export const birthdayCardService = {
  /** Lectura para Administración → Cumpleaños. */
  async getForAdmin(): Promise<BirthdayCardData> {
    const res = await client.get<{ data: BirthdayCardData }>('/admin/birthday-card');
    return res.data.data;
  },

  /** Lectura para Ajustes → Tarjeta de cumpleaños. */
  async getForSettings(): Promise<BirthdayCardData> {
    const res = await client.get<{ data: BirthdayCardData }>('/settings/birthday-card');
    return res.data.data;
  },

  async save(design: CardDesign): Promise<BirthdayCardData> {
    const res = await client.put<{ data: BirthdayCardData }>('/settings/birthday-card', design);
    return res.data.data;
  },

  /** Sube una imagen para usarla en el diseño; devuelve su ruta. */
  async uploadAsset(file: File): Promise<string> {
    const form = new FormData();
    form.append('file', file);
    const res = await client.post<{ data: { url: string } }>('/settings/birthday-card/assets', form);
    return res.data.data.url;
  },
};

/** Diseño con el que se dibuja la tarjeta: el guardado por el editor, la plantilla fija anterior convertida, o la plantilla de partida. */
export function designFromCard(data: BirthdayCardData): CardDesign {
  if (data.design) return data.design;
  const firm = data.firm_name || undefined;
  if (data.template) return legacyToDesign(data.template, data.background_url, firm);
  return presetDesign('globos', firm);
}
