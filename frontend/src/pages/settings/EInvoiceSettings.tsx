import { useCallback, useEffect, useMemo, useState } from 'react';
import Alert from '../../components/ui/Alert';
import Button from '../../components/ui/Button';
import PageHeading from '../../components/ui/PageHeading';
import { PAGE_WORKSPACE_CLASS } from '../../constants/pageLayout';
import { P } from '../../rbac/codes';
import { auth } from '../../services/auth';
import { einvoiceService, type EInvoiceSettings, type EInvoiceSettingsInput } from '../../services/einvoice';
import { extractApiErrorMessage } from '../../utils/apiError';
import { formatDateTime } from '../../utils/format';
import { notify } from '../../utils/notify';

const FIELD =
  'mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-primary-400 focus:outline-none focus:ring-2 focus:ring-primary-500/30 disabled:bg-slate-50';
const LABEL = 'block text-sm text-slate-700';
const HINT = 'mt-1 text-xs text-slate-500';

type Secrets = { token: string; pse_secret: string; sol_pass: string; certificate_pem: string };
const NO_SECRETS: Secrets = { token: '', pse_secret: '', sol_pass: '', certificate_pem: '' };

/** Ajustes del estudio → Facturación electrónica: conexión con el facturador, PSE y datos del emisor. */
const EInvoiceSettingsPage = () => {
  const canEdit = useMemo(() => auth.hasPermission(P.settingsFirmUpdate), []);
  const [saved, setSaved] = useState<EInvoiceSettings | null>(null);
  const [draft, setDraft] = useState<EInvoiceSettings | null>(null);
  const [secrets, setSecrets] = useState<Secrets>(NO_SECRETS);
  const [loadError, setLoadError] = useState('');
  const [saving, setSaving] = useState(false);
  const [testing, setTesting] = useState(false);
  const [connecting, setConnecting] = useState(false);
  const [showConnect, setShowConnect] = useState(false);
  const [connectUrl, setConnectUrl] = useState<string | null>(null);
  const [code, setCode] = useState('');

  const apply = useCallback((s: EInvoiceSettings) => {
    setSaved(s);
    setDraft(s);
    setSecrets(NO_SECRETS);
  }, []);

  useEffect(() => {
    einvoiceService
      .getSettings()
      .then(apply)
      .catch((e) => setLoadError(extractApiErrorMessage(e, 'No se pudo cargar la configuración.')));
  }, [apply]);

  const dirty = useMemo(
    () => JSON.stringify(draft) !== JSON.stringify(saved) || Object.values(secrets).some((v) => v.trim() !== ''),
    [draft, saved, secrets],
  );

  if (loadError) {
    return (
      <div className={PAGE_WORKSPACE_CLASS}>
        <Alert variant="error">{loadError}</Alert>
      </div>
    );
  }
  if (!draft || !saved) {
    return (
      <div className={PAGE_WORKSPACE_CLASS}>
        <p className="text-sm text-slate-500">
          <i className="fas fa-spinner fa-spin mr-2" aria-hidden />
          Cargando…
        </p>
      </div>
    );
  }

  const set = <K extends keyof EInvoiceSettings>(key: K, value: EInvoiceSettings[K]) => setDraft({ ...draft, [key]: value });
  const setSecret = (key: keyof Secrets, value: string) => setSecrets({ ...secrets, [key]: value });
  const usesPse = draft.send_mode === 'pse';
  const isProd = draft.environment === 'produccion';

  const buildInput = (): EInvoiceSettingsInput => ({
    enabled: draft.enabled,
    facturador_url: draft.facturador_url.trim(),
    environment: draft.environment,
    send_mode: draft.send_mode,
    provider: draft.provider,
    pse_user: draft.pse_user.trim(),
    sol_user: draft.sol_user.trim(),
    trade_name: draft.trade_name.trim(),
    ubigeo: draft.ubigeo.trim(),
    department: draft.department.trim(),
    province: draft.province.trim(),
    district: draft.district.trim(),
    // Vacío = conservar el secreto guardado.
    token: secrets.token.trim(),
    pse_secret: secrets.pse_secret.trim(),
    sol_pass: secrets.sol_pass,
    certificate_pem: secrets.certificate_pem.trim(),
  });

  const save = async (): Promise<boolean> => {
    if (isProd && draft.enabled && saved.environment !== 'produccion') {
      const ok = await notify.confirm({
        title: 'Pasar a producción',
        message:
          'Con el ambiente de producción, las boletas y facturas de las series marcadas «Enviar a SUNAT» tendrán validez tributaria real. ¿Continuar?',
        confirmLabel: 'Usar producción',
        danger: true,
      });
      if (!ok) return false;
    }
    setSaving(true);
    try {
      apply(await einvoiceService.saveSettings(buildInput()));
      void notify.success('Configuración guardada');
      return true;
    } catch (e) {
      void notify.error('No se pudo guardar', extractApiErrorMessage(e, 'Revise los datos e intente de nuevo.'));
      return false;
    } finally {
      setSaving(false);
    }
  };

  const refreshSettings = async () => {
    try {
      apply(await einvoiceService.getSettings());
    } catch {
      /* se conserva lo que se ve */
    }
  };

  /** Conecta con el código de enlace del panel del facturador: el token llega y se guarda solo. */
  const connect = async () => {
    setConnecting(true);
    try {
      const r = await einvoiceService.connect((connectUrl ?? draft.facturador_url).trim(), code.trim());
      const s = r.settings;
      // Se conservan las ediciones sin guardar (lo que difiere del último guardado); el resto sale del servidor.
      const edits = Object.fromEntries(
        Object.entries(draft).filter(([k, v]) => JSON.stringify(v) !== JSON.stringify((saved as unknown as Record<string, unknown>)[k])),
      );
      setSaved(s);
      setDraft({ ...s, ...edits, facturador_url: s.facturador_url });
      setSecrets({ ...secrets, token: '' });
      setCode('');
      setConnectUrl(null);
      setShowConnect(false);
      void notify.success(
        'Conectado con el facturador',
        'Complete los datos del emisor y pulse «Probar conexión y registrar emisor».',
      );
    } catch (e) {
      void notify.error('No se pudo conectar', extractApiErrorMessage(e, 'Revise la dirección y el código de enlace.'));
    } finally {
      setConnecting(false);
    }
  };

  const test = async () => {
    if (dirty && !(await save())) return;
    setTesting(true);
    try {
      let r = await einvoiceService.testSettings();
      if (r.kind === 'transfer' && !r.transfer_requested) {
        // El RUC del estudio ya figura en el facturador con otro sistema: se pregunta antes de pedir nada.
        const ok = await notify.confirm({
          title: 'El RUC ya está registrado en el facturador',
          message: `El RUC ${r.ruc} figura con el sistema «${r.current_consumer}». ¿Desde ahora emitirá con este ERP? Un administrador del facturador debe aprobarlo y «${r.current_consumer}» dejará de poder emitir con ese RUC.`,
          confirmLabel: 'Pedir el traspaso',
          danger: true,
        });
        if (!ok) {
          await refreshSettings();
          return;
        }
        r = await einvoiceService.testSettings(true);
      }
      if (r.kind === 'transfer') {
        await refreshSettings();
        void notify.warning(
          'Traspaso pendiente de aprobación',
          'Un administrador debe aprobarlo en el panel del facturador (Conexiones). Cuando lo haga, pulse «Probar conexión» otra vez.',
        );
        return;
      }
      setSaved(r.settings);
      setDraft(r.settings);
      void notify.success('Conexión correcta', r.message || 'El facturador respondió y el emisor quedó registrado.');
    } catch (e) {
      void notify.error('La prueba falló', extractApiErrorMessage(e, 'No se pudo conectar con el facturador.'));
      try {
        apply(await einvoiceService.getSettings());
      } catch {
        /* se conserva lo que se ve */
      }
    } finally {
      setTesting(false);
    }
  };

  const testPending = saved.last_test_status.startsWith('transfer_');
  const testBad = !!saved.last_test_status && !testPending && !['ok', 'connected', 'testing'].includes(saved.last_test_status);
  const connected = saved.token_configured && saved.facturador_url !== '';

  return (
    <div className={PAGE_WORKSPACE_CLASS}>
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <p className="text-xs font-semibold uppercase tracking-wider text-primary-700/90">Ajustes del estudio</p>
          <PageHeading hint="Conexión con el facturador que firma y envía boletas y facturas a SUNAT. Los PDF se generan siempre en el ERP.">
            Facturación electrónica
          </PageHeading>
        </div>
        <div className="flex gap-2">
          <Button variant="secondary" onClick={() => void test()} disabled={!canEdit || saving || testing}>
            {testing ? 'Probando…' : 'Probar conexión y registrar emisor'}
          </Button>
          <Button onClick={() => void save()} disabled={!canEdit || !dirty || saving || testing}>
            {saving ? 'Guardando…' : 'Guardar'}
          </Button>
        </div>
      </div>

      {draft.enabled && isProd ? (
        <Alert variant="warning">Ambiente de PRODUCCIÓN: lo que se emita en series que se envían a SUNAT es un comprobante real.</Alert>
      ) : null}
      {saved.enabled && !saved.last_sync_at ? (
        <Alert variant="warning">
          Falta registrar al emisor en el facturador: pulse «Probar conexión y registrar emisor». Hasta entonces no se emite ninguna
          boleta ni factura electrónica (se hizo un cambio de ambiente, credenciales o conexión).
        </Alert>
      ) : null}
      {saved.last_test_status ? (
        <Alert variant={testBad ? 'error' : testPending ? 'warning' : 'success'}>
          Última prueba{saved.last_test_at ? ` (${formatDateTime(saved.last_test_at)})` : ''}:{' '}
          {saved.last_test_message || (testBad ? 'con error' : 'correcta')}
        </Alert>
      ) : null}

      <section className="space-y-3 rounded-xl border border-slate-200 bg-white p-4 shadow-sm">
        <h3 className="text-sm font-semibold text-slate-800">Conexión</h3>
        <label className="flex items-start gap-2 text-sm">
          <input
            type="checkbox"
            className="mt-1"
            checked={draft.enabled}
            disabled={!canEdit}
            onChange={(e) => set('enabled', e.target.checked)}
          />
          <span>
            Facturación electrónica habilitada
            <span className="block text-xs text-slate-500">
              Apagada, las series marcadas «Enviar a SUNAT» no emiten. Las notas de venta y las series internas no cambian.
            </span>
          </span>
        </label>
        <div className="rounded-lg border border-primary-200 bg-primary-50/40 p-3">
          {connected && !showConnect ? (
            <div className="flex flex-wrap items-center justify-between gap-2">
              <p className="text-sm text-slate-700">
                <i className="fas fa-plug mr-2 text-emerald-600" aria-hidden />
                Conectado con el facturador <strong className="break-all">{saved.facturador_url}</strong>
              </p>
              {canEdit ? (
                <Button variant="secondary" onClick={() => setShowConnect(true)}>
                  Conectar de nuevo
                </Button>
              ) : null}
            </div>
          ) : (
            <div className="space-y-2">
              <p className="text-sm font-medium text-slate-800">Conectar con el facturador</p>
              <p className="text-xs text-slate-600">
                En el panel del facturador, entre a <strong>Conexiones</strong>, cree la conexión de este ERP y copie el
                código de enlace que muestra (dura 15 minutos y sirve una sola vez). Aquí no hay que copiar ningún token.
              </p>
              <div className="grid gap-3 md:grid-cols-[2fr_1.2fr_auto] md:items-end">
                <label className={LABEL}>
                  Dirección del facturador
                  <input
                    className={FIELD}
                    placeholder="https://facturador.ejemplo.com"
                    value={connectUrl ?? draft.facturador_url}
                    disabled={!canEdit || connecting}
                    onChange={(e) => setConnectUrl(e.target.value)}
                  />
                </label>
                <label className={LABEL}>
                  Código de enlace
                  <input
                    className={`${FIELD} font-mono uppercase tracking-wider`}
                    placeholder="XXXX-XXXX-XXXX-XXXX"
                    autoComplete="off"
                    value={code}
                    disabled={!canEdit || connecting}
                    onChange={(e) => setCode(e.target.value)}
                    onKeyDown={(e) => {
                      if (e.key === 'Enter' && code.trim() !== '') void connect();
                    }}
                  />
                </label>
                <div className="flex gap-2">
                  <Button onClick={() => void connect()} disabled={!canEdit || connecting || code.trim() === ''}>
                    {connecting ? 'Conectando…' : 'Conectar'}
                  </Button>
                  {connected ? (
                    <Button variant="secondary" onClick={() => setShowConnect(false)} disabled={connecting}>
                      Cancelar
                    </Button>
                  ) : null}
                </div>
              </div>
            </div>
          )}
        </div>
        <div className="grid gap-3 md:grid-cols-2">
          <details className="md:col-span-2">
            <summary className="cursor-pointer text-xs text-slate-500">Avanzado: escribir la dirección y el token a mano</summary>
            <div className="mt-2 grid gap-3 md:grid-cols-2">
              <label className={LABEL}>
                Dirección del facturador
                <input
                  className={FIELD}
                  placeholder="https://facturador.ejemplo.com"
                  value={draft.facturador_url}
                  disabled={!canEdit}
                  onChange={(e) => set('facturador_url', e.target.value)}
                />
                <span className={HINT}>Solo https (http únicamente para pruebas en este equipo).</span>
              </label>
              <label className={LABEL}>
                Token del facturador {draft.token_configured ? <em className="text-emerald-700">(guardado)</em> : null}
                <input
                  type="password"
                  autoComplete="new-password"
                  className={FIELD}
                  placeholder={draft.token_configured ? 'Dejar vacío para conservarlo' : 'Pegue el token entregado'}
                  value={secrets.token}
                  disabled={!canEdit}
                  onChange={(e) => setSecret('token', e.target.value)}
                />
                <span className={HINT}>Se guarda cifrado y no se vuelve a mostrar.</span>
              </label>
            </div>
          </details>
          <label className={LABEL}>
            Ambiente
            <select className={FIELD} value={draft.environment} disabled={!canEdit} onChange={(e) => set('environment', e.target.value as EInvoiceSettings['environment'])}>
              <option value="pruebas">Pruebas (beta)</option>
              <option value="produccion">Producción</option>
            </select>
          </label>
          <p className="pt-6 text-xs text-slate-500">
            Cada boleta o factura se envía a SUNAT apenas el facturador la firma.
          </p>
        </div>
      </section>

      <section className="space-y-3 rounded-xl border border-slate-200 bg-white p-4 shadow-sm">
        <h3 className="text-sm font-semibold text-slate-800">Cómo se envía a SUNAT</h3>
        <div className="grid gap-3 md:grid-cols-2">
          <label className={LABEL}>
            Modalidad
            <select className={FIELD} value={draft.send_mode} disabled={!canEdit} onChange={(e) => set('send_mode', e.target.value as EInvoiceSettings['send_mode'])}>
              <option value="pse">Por un PSE (proveedor de servicios electrónicos)</option>
              <option value="sunat_direct">Directo a SUNAT (certificado propio)</option>
            </select>
          </label>
          {usesPse ? (
            <label className={LABEL}>
              Proveedor PSE
              <select className={FIELD} value={draft.provider} disabled={!canEdit} onChange={(e) => set('provider', e.target.value as EInvoiceSettings['provider'])}>
                <option value="validapse">ValidaPSE</option>
                <option value="pseapp">Nuestro PSE</option>
              </select>
            </label>
          ) : null}
          {usesPse ? (
            <>
              <label className={LABEL}>
                Usuario del PSE
                <input className={FIELD} value={draft.pse_user} disabled={!canEdit} onChange={(e) => set('pse_user', e.target.value)} />
              </label>
              <label className={LABEL}>
                Clave / token del PSE {draft.pse_secret_configured ? <em className="text-emerald-700">(guardada)</em> : null}
                <input
                  type="password"
                  autoComplete="new-password"
                  className={FIELD}
                  placeholder={draft.pse_secret_configured ? 'Dejar vacía para conservarla' : ''}
                  value={secrets.pse_secret}
                  disabled={!canEdit}
                  onChange={(e) => setSecret('pse_secret', e.target.value)}
                />
              </label>
            </>
          ) : (
            <>
              <label className={LABEL}>
                Usuario SOL secundario
                <input className={FIELD} value={draft.sol_user} disabled={!canEdit} onChange={(e) => set('sol_user', e.target.value)} />
              </label>
              <label className={LABEL}>
                Clave SOL {draft.sol_pass_configured ? <em className="text-emerald-700">(guardada)</em> : null}
                <input
                  type="password"
                  autoComplete="new-password"
                  className={FIELD}
                  placeholder={draft.sol_pass_configured ? 'Dejar vacía para conservarla' : ''}
                  value={secrets.sol_pass}
                  disabled={!canEdit}
                  onChange={(e) => setSecret('sol_pass', e.target.value)}
                />
              </label>
              <label className={`${LABEL} md:col-span-2`}>
                Certificado digital (PEM con certificado y clave privada){' '}
                {draft.certificate_configured ? <em className="text-emerald-700">(guardado)</em> : null}
                <textarea
                  rows={4}
                  className={`${FIELD} font-mono text-xs`}
                  placeholder={draft.certificate_configured ? 'Dejar vacío para conservarlo' : '-----BEGIN CERTIFICATE-----…'}
                  value={secrets.certificate_pem}
                  disabled={!canEdit}
                  onChange={(e) => setSecret('certificate_pem', e.target.value)}
                />
                <span className={HINT}>Solo formato PEM. Se guarda cifrado y no se vuelve a mostrar.</span>
              </label>
            </>
          )}
        </div>
      </section>

      <section className="space-y-3 rounded-xl border border-slate-200 bg-white p-4 shadow-sm">
        <h3 className="text-sm font-semibold text-slate-800">Datos del emisor</h3>
        <p className="text-xs text-slate-500">
          La razón social, el RUC y la dirección salen de la configuración del estudio. Aquí se completa lo que SUNAT además exige.
        </p>
        <div className="grid gap-3 md:grid-cols-3">
          <label className={`${LABEL} md:col-span-3`}>
            Nombre comercial (opcional)
            <input className={FIELD} value={draft.trade_name} disabled={!canEdit} onChange={(e) => set('trade_name', e.target.value)} />
          </label>
          <label className={LABEL}>
            Ubigeo (6 dígitos)
            <input
              className={`${FIELD} font-mono`}
              inputMode="numeric"
              maxLength={6}
              value={draft.ubigeo}
              disabled={!canEdit}
              onChange={(e) => set('ubigeo', e.target.value.replace(/\D/g, ''))}
            />
          </label>
          <label className={LABEL}>
            Departamento
            <input className={FIELD} value={draft.department} disabled={!canEdit} onChange={(e) => set('department', e.target.value)} />
          </label>
          <label className={LABEL}>
            Provincia
            <input className={FIELD} value={draft.province} disabled={!canEdit} onChange={(e) => set('province', e.target.value)} />
          </label>
          <label className={LABEL}>
            Distrito
            <input className={FIELD} value={draft.district} disabled={!canEdit} onChange={(e) => set('district', e.target.value)} />
          </label>
        </div>
        {saved.last_sync_at ? (
          <p className="text-xs text-slate-500">Emisor registrado en el facturador el {formatDateTime(saved.last_sync_at)}.</p>
        ) : null}
      </section>
    </div>
  );
};

export default EInvoiceSettingsPage;
