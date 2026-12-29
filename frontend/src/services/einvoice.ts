import client from '../api/client';

export type EInvoiceEnvironment = 'pruebas' | 'produccion';
export type EInvoiceSendMode = 'pse' | 'sunat_direct';
export type EInvoiceProvider = 'validapse' | 'pseapp';

/** Estado del envío de un comprobante (vacío = comprobante interno, no va a SUNAT). */
export type EInvoiceStatus = '' | 'pending' | 'signed' | 'accepted' | 'observed' | 'rejected' | 'error';

export interface EInvoiceSettings {
  enabled: boolean;
  facturador_url: string;
  environment: EInvoiceEnvironment;
  send_mode: EInvoiceSendMode;
  provider: EInvoiceProvider;
  pse_user: string;
  sol_user: string;
  automatic_send: boolean;
  trade_name: string;
  ubigeo: string;
  department: string;
  province: string;
  district: string;
  last_test_status: string;
  last_test_message: string;
  last_test_at: string | null;
  last_sync_at: string | null;
  /** Los secretos nunca llegan al navegador: solo si ya están guardados. */
  token_configured: boolean;
  pse_secret_configured: boolean;
  sol_pass_configured: boolean;
  certificate_configured: boolean;
}

/** Lo que se envía al guardar: un secreto vacío conserva el guardado. */
export type EInvoiceSettingsInput = Partial<
  Omit<EInvoiceSettings, 'token_configured' | 'pse_secret_configured' | 'sol_pass_configured' | 'certificate_configured'>
> & {
  token?: string;
  pse_secret?: string;
  sol_pass?: string;
  certificate_pem?: string;
};

export interface EInvoiceReceiptState {
  id: number;
  number: string;
  einvoice_status: EInvoiceStatus;
  electronic: boolean;
  /** Hay hash firmado: el PDF ya es el definitivo (no depende de la respuesta de SUNAT). */
  pdf_ready: boolean;
  sunat_hash: string;
  qr_data: string;
  sunat_code: string;
  sunat_message: string;
  last_error: string;
  sunat_accepted_at: string | null;
  has_xml: boolean;
  has_cdr: boolean;
  /** Tipo SUNAT: 01 factura, 03 boleta, 07 nota de crédito. */
  document_type?: string;
  /** Nota de crédito: motivo, y comprobante que corrige. */
  note_reason_code?: string;
  note_reason?: string;
  affected_number?: string;
  /** Comprobante anulado: la nota de crédito aceptada por SUNAT que lo dejó sin efecto. */
  annulled_by_number?: string;
  annulled_at?: string | null;
  /** Nota de crédito más reciente de este comprobante (en proceso, aceptada o con error). */
  /** Última nota que SUNAT rechazó (o que falló con veredicto): no bloquea, se puede emitir otra. */
  failed_credit_note?: { id: number; number: string; sunat_code?: string; message?: string } | null;
  credit_note?: { id: number; number: string; einvoice_status: EInvoiceStatus; last_error?: string } | null;
}

/** Motivo del catálogo 09 de SUNAT que el ERP sabe emitir (acreditan el comprobante completo). */
export interface CreditNoteReason {
  code: string;
  label: string;
  factura_only: boolean;
  annuls_receipt: boolean;
}

export type EInvoiceTestResult =
  | { kind: 'ok'; status: string; message: string; settings: EInvoiceSettings }
  | { kind: 'transfer'; ruc: string; current_consumer: string; transfer_requested: boolean; message: string };

export const einvoiceService = {
  async getSettings(): Promise<EInvoiceSettings> {
    const res = await client.get<{ data: EInvoiceSettings }>('/einvoice/settings');
    return res.data.data;
  },

  async saveSettings(body: EInvoiceSettingsInput): Promise<EInvoiceSettings> {
    const res = await client.put<{ data: EInvoiceSettings }>('/einvoice/settings', body);
    return res.data.data;
  },

  /**
   * Conecta el ERP con el facturador canjeando el código de enlace que se genera en el panel del facturador
   * (Conexiones). Guarda la dirección y el token cifrado: no hay que copiar nada a mano.
   */
  async connect(facturadorUrl: string, code: string): Promise<{ settings: EInvoiceSettings; system: string }> {
    const res = await client.post<{ data: { settings: EInvoiceSettings; system: string } }>('/einvoice/connect', {
      facturador_url: facturadorUrl,
      code,
    });
    return res.data.data;
  },

  /**
   * Registra al emisor en el facturador y prueba la conexión. Si el RUC del estudio ya está registrado allá con
   * otro sistema (p. ej. Tukifac) no es un error: devuelve kind «transfer» para preguntar al usuario y, si acepta,
   * se repite con requestTransfer (lo aprueba un administrador del facturador).
   */
  async testSettings(requestTransfer = false): Promise<EInvoiceTestResult> {
    try {
      const res = await client.post<{ data: { status: string; message: string; settings: EInvoiceSettings } }>(
        '/einvoice/settings/test',
        requestTransfer ? { request_transfer: true } : {},
      );
      return { kind: 'ok', ...res.data.data };
    } catch (e) {
      const r = (e as { response?: { status?: number; data?: Record<string, unknown> } }).response;
      if (r?.status === 409 && r.data?.code === 'ruc_assigned') {
        return {
          kind: 'transfer',
          ruc: String(r.data.ruc ?? ''),
          current_consumer: String(r.data.current_consumer ?? ''),
          transfer_requested: r.data.transfer_requested === true,
          message: String(r.data.error ?? ''),
        };
      }
      throw e;
    }
  },

  async receiptState(receiptId: number): Promise<EInvoiceReceiptState> {
    const res = await client.get<{ data: EInvoiceReceiptState }>(`/fiscal-receipts/${receiptId}/einvoice`);
    return res.data.data;
  },

  async retry(receiptId: number): Promise<EInvoiceReceiptState> {
    const res = await client.post<{ data: EInvoiceReceiptState }>(`/fiscal-receipts/${receiptId}/einvoice/retry`);
    return res.data.data;
  },

  /** Motivos de nota de crédito disponibles (el primero, «01 Anulación de la operación», es el habitual). */
  async creditNoteReasons(): Promise<CreditNoteReason[]> {
    const res = await client.get<{ data: CreditNoteReason[] }>('/fiscal-receipts/credit-note-reasons');
    return res.data.data;
  },

  /**
   * Anula una boleta o factura aceptada por SUNAT emitiendo una nota de crédito por su total. La nota viaja a SUNAT en
   * segundo plano: el comprobante queda anulado cuando SUNAT la acepta.
   */
  async issueCreditNote(receiptId: number, body: { reason_code: string; reason?: string }): Promise<{ id: number; number: string }> {
    const res = await client.post<{ data: { id: number; number: string } }>(`/fiscal-receipts/${receiptId}/credit-note`, body);
    return res.data.data;
  },

  /** Descarga el XML firmado o el CDR guardados en el ERP (el PDF se arma localmente). */
  async downloadFile(receiptId: number, kind: 'xml' | 'cdr'): Promise<Blob> {
    const res = await client.get<Blob>(`/fiscal-receipts/${receiptId}/einvoice/files/${kind}`, { responseType: 'blob' });
    return res.data;
  },
};

export const EINVOICE_STATUS_LABEL: Record<string, string> = {
  pending: 'Firmando…',
  signed: 'Enviado a SUNAT (esperando respuesta)',
  accepted: 'Aceptado por SUNAT',
  observed: 'Aceptado con observaciones',
  rejected: 'Rechazado por SUNAT',
  error: 'Con error',
};
