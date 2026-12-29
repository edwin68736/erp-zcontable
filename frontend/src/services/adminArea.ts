import client from '../api/client';

/** Área Administración: control de cumpleaños de gerentes y calendario propio (independiente del contable). */

export interface AdminBirthdayRow {
  company_id: number;
  code: string;
  ruc: string;
  business_name: string;
  manager_name: string;
  /** AAAA-MM-DD; vacía si no se registró. */
  manager_birth_date: string;
}

export type AdminBirthdayFilter = 'all' | 'today' | 'week' | 'month' | 'missing';

export interface AdminBirthdayList {
  data: AdminBirthdayRow[];
  total: number;
  page: number;
  per_page: number;
  total_pages: number;
  /** Insignias de los filtros: sobre todas las empresas, sin la búsqueda. */
  counts: { all: number; today: number; soon: number; missing: number };
}

export type AdminEventColor = 'green' | 'blue' | 'amber' | 'red' | 'violet' | 'slate';

export interface AdminCalendarEvent {
  id: number;
  title: string;
  description: string;
  /** AAAA-MM-DD */
  event_date: string;
  /** HH:MM; vacías = todo el día. */
  start_time: string;
  end_time: string;
  color: AdminEventColor;
}

export type AdminCalendarEventInput = Omit<AdminCalendarEvent, 'id'>;

export const adminAreaService = {
  /** `today` (AAAA-MM-DD, hora de Lima) lo manda la pantalla para que «hoy» y «próximos 7 días» coincidan con lo que ve el usuario. */
  async listBirthdays(params: { q?: string; filter?: AdminBirthdayFilter; today: string; page: number; per_page: number }): Promise<AdminBirthdayList> {
    const res = await client.get<AdminBirthdayList>('/admin/birthdays', { params });
    const d = res.data;
    return { ...d, data: d.data ?? [], counts: d.counts ?? { all: 0, today: 0, soon: 0, missing: 0 } };
  },

  async listEvents(from: string, to: string): Promise<AdminCalendarEvent[]> {
    const res = await client.get<{ data: AdminCalendarEvent[] }>('/admin/calendar/events', { params: { from, to } });
    return res.data.data ?? [];
  },

  async createEvent(body: AdminCalendarEventInput): Promise<AdminCalendarEvent> {
    const res = await client.post<{ data: AdminCalendarEvent }>('/admin/calendar/events', body);
    return res.data.data;
  },

  async updateEvent(id: number, body: AdminCalendarEventInput): Promise<AdminCalendarEvent> {
    const res = await client.put<{ data: AdminCalendarEvent }>(`/admin/calendar/events/${id}`, body);
    return res.data.data;
  },

  async deleteEvent(id: number): Promise<void> {
    await client.delete(`/admin/calendar/events/${id}`);
  },
};
