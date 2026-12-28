import client from '../api/client';
import type { BirthdayCardTemplate } from '../utils/birthdayCard';

export interface BirthdayCardData {
  /** null = el estudio aún no personalizó la tarjeta (se usa la plantilla por defecto). */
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

  async save(template: BirthdayCardTemplate): Promise<BirthdayCardData> {
    const res = await client.put<{ data: BirthdayCardData }>('/settings/birthday-card', template);
    return res.data.data;
  },

  async uploadBackground(file: File): Promise<BirthdayCardData> {
    const form = new FormData();
    form.append('file', file);
    const res = await client.post<{ data: BirthdayCardData }>('/settings/birthday-card/background', form);
    return res.data.data;
  },
};
