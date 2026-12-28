import { useCallback, useEffect, useState, type FormEvent } from 'react';
import Alert from '../../components/ui/Alert';
import Input from '../../components/ui/Input';
import { clientAppAdminService, type ClientAppSettings } from '../../services/clientAccess';
import { formatDateTime } from '../../utils/format';
import { notify } from '../../utils/notify';
import { clientApiErrorMessage, OFFICE_HOURS_MAX, validateOfficeHours, validateWhatsapp } from '../../utils/clientAccess';
import AppNote from './AppNote';

type Draft = Pick<ClientAppSettings, 'office_hours_text' | 'whatsapp_number' | 'assistant_enabled' | 'indicators_enabled'>;

const toDraft = (s: ClientAppSettings): Draft => ({
  office_hours_text: s.office_hours_text,
  whatsapp_number: s.whatsapp_number,
  assistant_enabled: s.assistant_enabled,
  indicators_enabled: s.indicators_enabled,
});

const Toggle = ({ checked, onChange, label, children }: { checked: boolean; onChange: (v: boolean) => void; label: string; children: string }) => (
  <label className="flex cursor-pointer items-start gap-3 rounded-lg border border-slate-200 p-3 hover:bg-slate-50">
    <input type="checkbox" checked={checked} onChange={(e) => onChange(e.target.checked)} className="mt-1 h-4 w-4" />
    <span className="text-sm">
      <span className="block font-medium text-slate-800">{label}</span>
      <span className="block text-xs text-slate-500">{children}</span>
    </span>
  </label>
);

/** Ajustes de la app: horario de atención, WhatsApp del estudio e interruptores de funciones. */
const AppSettingsTab = () => {
  const [saved, setSaved] = useState<ClientAppSettings | null>(null);
  const [draft, setDraft] = useState<Draft | null>(null);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState('');
  const [saving, setSaving] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    setLoadError('');
    try {
      const s = await clientAppAdminService.getSettings();
      setSaved(s);
      setDraft(toDraft(s));
    } catch (e) {
      setLoadError(clientApiErrorMessage(e, 'No se pudieron cargar los ajustes de la app.'));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  if (loading) {
    return <div className="rounded-lg border border-slate-200 bg-white px-4 py-6 text-sm text-slate-600"><i className="fas fa-spinner fa-spin mr-2" /> Cargando…</div>;
  }
  if (!saved || !draft) {
    return (
      <Alert variant="error">
        {loadError || 'No se pudieron cargar los ajustes.'}{' '}
        <button type="button" onClick={() => void load()} className="font-medium underline">Reintentar</button>
      </Alert>
    );
  }

  const hoursError = validateOfficeHours(draft.office_hours_text);
  const whatsappError = validateWhatsapp(draft.whatsapp_number);
  const original = toDraft(saved);
  const dirty = (Object.keys(original) as (keyof Draft)[]).some((k) => original[k] !== draft[k]);

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    const problem = hoursError || whatsappError;
    if (problem) {
      void notify.warning('Revise los datos', problem);
      return;
    }
    setSaving(true);
    try {
      const next = await clientAppAdminService.saveSettings({
        office_hours_text: draft.office_hours_text.trim(),
        whatsapp_number: draft.whatsapp_number.trim(),
        assistant_enabled: draft.assistant_enabled,
        indicators_enabled: draft.indicators_enabled,
      });
      setSaved(next);
      setDraft(toDraft(next));
      void notify.success('Ajustes guardados', 'La app los toma la próxima vez que el cliente actualice.');
    } catch (err) {
      void notify.error('No se pudieron guardar los ajustes', clientApiErrorMessage(err, 'Revise su conexión y vuelva a intentarlo.'));
    } finally {
      setSaving(false);
    }
  };

  return (
    <form onSubmit={(e) => void submit(e)} className="space-y-5" noValidate>
      <section className="space-y-3 rounded-xl border border-slate-200 bg-white p-4 shadow-sm">
        <h2 className="m-0 text-sm font-semibold text-slate-800">Atención al cliente</h2>
        <AppNote>
          en «Mi equipo», el horario de atención y el botón «Escribir por WhatsApp» del estudio. Si deja el WhatsApp vacío, el botón no aparece.
        </AppNote>
        <Input
          label="Horario de atención"
          value={draft.office_hours_text}
          maxLength={OFFICE_HOURS_MAX}
          onChange={(e) => setDraft({ ...draft, office_hours_text: e.target.value })}
          placeholder="Lun–vie 9:00–18:00 · Sáb 9:00–13:00"
          error={hoursError}
          disabled={saving}
        />
        <Input
          label="WhatsApp del estudio"
          value={draft.whatsapp_number}
          maxLength={30}
          inputMode="tel"
          onChange={(e) => setDraft({ ...draft, whatsapp_number: e.target.value })}
          placeholder="+51 987 654 321"
          error={whatsappError}
          disabled={saving}
        />
        <p className="m-0 text-xs text-slate-500">Números, +, espacios, guiones y paréntesis; entre 8 y 15 dígitos. Incluya el código de país.</p>
      </section>

      <section className="space-y-3 rounded-xl border border-slate-200 bg-white p-4 shadow-sm">
        <h2 className="m-0 text-sm font-semibold text-slate-800">Funciones de la app</h2>
        <AppNote>las pestañas o secciones que se activan aquí. Apagadas, el cliente no las ve.</AppNote>
        <div className="grid gap-3 md:grid-cols-2">
          <Toggle label="Agente IA" checked={draft.assistant_enabled} onChange={(v) => setDraft({ ...draft, assistant_enabled: v })}>
            Muestra la vista del Agente IA. Por ahora es solo la pantalla: todavía no responde consultas.
          </Toggle>
          <Toggle label="Indicadores" checked={draft.indicators_enabled} onChange={(v) => setDraft({ ...draft, indicators_enabled: v })}>
            Muestra la sección de indicadores del negocio (fase 3 de la app).
          </Toggle>
        </div>
      </section>

      <div className="flex flex-wrap items-center gap-3">
        <button
          type="submit"
          disabled={saving || !dirty}
          className="inline-flex items-center justify-center rounded-lg bg-primary-600 px-5 py-2.5 text-sm font-medium text-white shadow-sm hover:bg-primary-700 disabled:opacity-60"
        >
          <i className="fas fa-save mr-2 text-xs" /> {saving ? 'Guardando…' : 'Guardar ajustes'}
        </button>
        {dirty && !saving ? (
          <button type="button" onClick={() => setDraft(original)} className="text-sm text-slate-600 underline">
            Descartar cambios
          </button>
        ) : null}
        <span className="text-xs text-slate-500">Última modificación: {formatDateTime(saved.updated_at)}</span>
      </div>
    </form>
  );
};

export default AppSettingsTab;
