import client from '../api/client';

export type ProductCategory = {
  id: number;
  name: string;
  /** Catálogo (área) al que pertenece la categoría. */
  area?: 'contabilidad' | 'administracion';
  sort_order: number;
  active: boolean;
  created_at?: string;
  updated_at?: string;
};

export const productCategoriesService = {
  async list(area: 'contabilidad' | 'administracion' = 'contabilidad'): Promise<ProductCategory[]> {
    const res = await client.get<{ data: ProductCategory[] }>('/product-categories', { params: { area } });
    return res.data?.data ?? [];
  },

  async create(
    name: string,
    sort_order = 0,
    area: 'contabilidad' | 'administracion' = 'contabilidad',
  ): Promise<ProductCategory> {
    const res = await client.post<ProductCategory>('/product-categories', { name: name.trim(), sort_order, area });
    return res.data;
  },
};
