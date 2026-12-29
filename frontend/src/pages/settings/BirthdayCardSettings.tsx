import { useCallback, useEffect, useMemo, useState } from 'react';
import BirthdayCardPreview from '../../components/birthday/BirthdayCardPreview';
import Alert from '../../components/ui/Alert';
import Button from '../../components/ui/Button';
import PageHeading from '../../components/ui/PageHeading';
import { PAGE_WORKSPACE_CLASS } from '../../constants/pageLayout';
import { P } from '../../rbac/codes';
import { auth } from '../../services/auth';
import { birthdayCardService, type BirthdayCardData } from '../../services/birthdayCard';
import { extractApiErrorMessage } from '../../utils/apiError';
import {
  BIRTHDAY_CARD_DESIGNS,
  BIRTHDAY_CARD_FONTS,
  BIRTHDAY_CARD_LIMITS,
  defaultBirthdayCardTemplate,
  fillCardText,
  type BirthdayCardDesign,
  type BirthdayCardTemplate,
} from '../../utils/birthdayCard';
import { notify } from '../../utils/notify';

const SAMPLE = { gerente: 'Juan Pérez', empresa: 'EMPRESA DEMO S.A.C.' };
const FIELD = 'w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-primary-400 focus:outline-none focus:ring-2 focus:ring-primary-500/30';

/** Ajustes del estudio → Tarjeta de cumpleaños: el diseño GLOBAL con el que se generan las tarjetas de los gerentes. */
const BirthdayCardSettings = () => {
  const canEdit = useMemo(() => auth.hasPermission(P.settingsFirmUpdate), []);
  const canUpload = useMemo(() => auth.hasPermission(P.settingsFirmUploadLogo), []);
  const [data, setData] = useState<BirthdayCardData | null>(null);
  const [draft, setDraft] = useState<BirthdayCardTemplate | null>(null);
  const [saved, setSaved] = useState<BirthdayCardTemplate | null>(null);
  const [loadError, setLoadError] = useState('');
  const [saving, setSaving] = useState(false);
  const [uploading, setUploading] = useState(false);

  const apply = useCallback((d: BirthdayCardData) => {
    const tpl = d.template ?? defaultBirthdayCardTemplate(d.firm_name || undefined);
    setData(d);
    setDraft(tpl);
    setSaved(tpl);
  }, []);

  useEffect(() => {
    birthdayCardService
      .getForSettings()
      .then(apply)
      .catch((err) => setLoadError(extractApiErrorMessage(err, 'No se pudo cargar el diseño de la tarjeta.')));
  }, [apply]);

  const dirty = useMemo(() => JSON.stringify(draft) !== JSON.stringify(saved), [draft, saved]);

  const content = useMemo(
    () =>
      draft
        ? {
            title: draft.title,
            name: SAMPLE.gerente,
            message: fillCardText(draft.message, SAMPLE),
            signature: draft.signature,
          }
        : null,
    [draft],
  );

  if (loadError) {
    return (
      <div className={PAGE_WORKSPACE_CLASS}>
        <Alert variant="error">{loadError}</Alert>
      </div>
    );
  }
  if (!data || !draft || !content) {
    return (
      <div className={PAGE_WORKSPACE_CLASS}>
        <p className="text-sm text-slate-500">
          <i className="fas fa-spinner fa-spin mr-2" aria-hidden />
          Cargando…
        </p>
      </div>
    );
  }

  const set = <K extends keyof BirthdayCardTemplate>(key: K, value: BirthdayCardTemplate[K]) => setDraft({ ...draft, [key]: value });

  const pickDesign = (id: BirthdayCardDesign) => {
    const d = BIRTHDAY_CARD_DESIGNS.find((x) => x.id === id)!;
    // Cada diseño trae colores pensados para su fondo; se pueden cambiar a mano después.
    setDraft({ ...draft, design: id, accent_color: d.colors.accent, title_color: d.colors.title, text_color: d.colors.text });
  };

  const insertField = (field: string) => set('message', `${draft.message}${draft.message && !draft.message.endsWith(' ') ? ' ' : ''}${field}`.slice(0, BIRTHDAY_CARD_LIMITS.message));

  const save = async () => {
    setSaving(true);
    try {
      apply(await birthdayCardService.save(draft));
      void notify.success('Diseño guardado', 'Las nuevas tarjetas de cumpleaños usarán este diseño.');
    } catch (err) {
      void notify.error('No se pudo guardar', extractApiErrorMessage(err, 'Revise los datos e intente de nuevo.'));
    } finally {
      setSaving(false);
    }
  };

  const restore = async () => {
    const ok = await notify.confirm({ message: '¿Volver al diseño original? Se pierden los cambios sin guardar.', confirmLabel: 'Restaurar' });
    if (ok) setDraft(defaultBirthdayCardTemplate(data.firm_name || undefined));
  };

  const upload = async (file: File) => {
    setUploading(true);
    try {
      const d = await birthdayCardService.uploadBackground(file);
      setData(d);
      setDraft((cur) => (cur ? { ...cur, design: 'custom' } : cur));
      void notify.success('Imagen subida', 'Falta guardar el diseño para aplicarla.');
    } catch (err) {
      void notify.error('No se pudo subir la imagen', extractApiErrorMessage(err, 'Use una imagen PNG, JPG o WebP de hasta 10 MB.'));
    } finally {
      setUploading(false);
    }
  };

  const hasCustomBg = Boolean(data.background_url);

  return (
    <div className={PAGE_WORKSPACE_CLASS}>
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <p className="text-xs font-semibold uppercase tracking-wider text-primary-700/90">Ajustes del estudio</p>
          <PageHeading hint="Diseño único para todas las tarjetas de cumpleaños de los gerentes. Al generar cada tarjeta solo se ajusta el nombre y el mensaje.">
            Tarjeta de cumpleaños
          </PageHeading>
        </div>
        <div className="flex gap-2">
          <Button variant="secondary" onClick={() => void restore()} disabled={!canEdit || saving}>
            Restaurar diseño original
          </Button>
          <Button onClick={() => void save()} disabled={!canEdit || !dirty || saving}>
            {saving ? 'Guardando…' : 'Guardar diseño'}
          </Button>
        </div>
      </div>

      {!canEdit ? <Alert variant="info">Puede ver el diseño, pero no tiene permiso para modificarlo.</Alert> : null}

      <div className="mt-4 grid grid-cols-1 gap-6 lg:grid-cols-12">
        <div className="space-y-5 lg:col-span-7">
          <section className="rounded-xl border border-slate-200 bg-white p-4 shadow-sm">
            <h2 className="mb-3 text-sm font-bold text-slate-800">Fondo</h2>
            <div className="grid grid-cols-2 gap-2 sm:grid-cols-3" role="group" aria-label="Diseño de fondo">
              {BIRTHDAY_CARD_DESIGNS.map((d) => {
                const disabled = !canEdit || (d.id === 'custom' && !hasCustomBg);
                return (
                  <button
                    key={d.id}
                    type="button"
                    disabled={disabled}
                    aria-pressed={draft.design === d.id}
                    onClick={() => pickDesign(d.id)}
                    title={d.id === 'custom' && !hasCustomBg ? 'Suba primero una imagen' : undefined}
                    className={`flex items-center gap-2 rounded-xl border p-2 text-left text-sm transition disabled:opacity-50 ${
                      draft.design === d.id ? 'border-primary-500 bg-primary-50 ring-1 ring-primary-500/50' : 'border-slate-200 bg-white hover:border-primary-300'
                    }`}
                  >
                    <span className="h-9 w-9 shrink-0 rounded-lg border border-slate-200" style={{ background: `linear-gradient(135deg, ${d.swatch[0]}, ${d.swatch[1]})` }} aria-hidden />
                    <span className="font-medium text-slate-800">{d.label}</span>
                  </button>
                );
              })}
            </div>
            {canEdit && canUpload ? (
              <div className="mt-3 flex flex-wrap items-center gap-3">
                <label className="inline-flex cursor-pointer items-center gap-2 rounded-lg border border-slate-300 bg-white px-3 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50">
                  <i className={`fas ${uploading ? 'fa-spinner fa-spin' : 'fa-image'}`} aria-hidden />
                  {hasCustomBg ? 'Cambiar imagen propia' : 'Subir imagen propia'}
                  <input
                    type="file"
                    accept="image/png,image/jpeg,image/webp"
                    className="hidden"
                    disabled={uploading}
                    onChange={(e) => {
                      const f = e.target.files?.[0];
                      if (f) void upload(f);
                      e.currentTarget.value = '';
                    }}
                  />
                </label>
                <span className="text-xs text-slate-500">Mejor cuadrada (1080×1080). PNG, JPG o WebP, máx. 10 MB.</span>
              </div>
            ) : null}
          </section>

          <section className="space-y-3 rounded-xl border border-slate-200 bg-white p-4 shadow-sm">
            <h2 className="text-sm font-bold text-slate-800">Textos</h2>
            <div>
              <label htmlFor="bc-title" className="mb-1 block text-xs font-medium text-slate-600">Título</label>
              <input id="bc-title" className={FIELD} maxLength={BIRTHDAY_CARD_LIMITS.title} value={draft.title} disabled={!canEdit} onChange={(e) => set('title', e.target.value)} />
            </div>
            <div>
              <div className="mb-1 flex items-center justify-between gap-2">
                <label htmlFor="bc-message" className="text-xs font-medium text-slate-600">Mensaje</label>
                {canEdit ? (
                  <span className="flex items-center gap-1.5 text-[11px] text-slate-500">
                    Insertar:
                    <button type="button" onClick={() => insertField('{gerente}')} className="rounded-md border border-slate-300 px-1.5 py-0.5 font-mono hover:bg-slate-50">{'{gerente}'}</button>
                    <button type="button" onClick={() => insertField('{empresa}')} className="rounded-md border border-slate-300 px-1.5 py-0.5 font-mono hover:bg-slate-50">{'{empresa}'}</button>
                  </span>
                ) : null}
              </div>
              <textarea id="bc-message" rows={4} className={FIELD} maxLength={BIRTHDAY_CARD_LIMITS.message} value={draft.message} disabled={!canEdit} onChange={(e) => set('message', e.target.value)} />
              <p className="mt-1 text-right text-[11px] text-slate-400">{draft.message.length}/{BIRTHDAY_CARD_LIMITS.message}</p>
            </div>
            <div>
              <label htmlFor="bc-signature" className="mb-1 block text-xs font-medium text-slate-600">Firma</label>
              <input id="bc-signature" className={FIELD} maxLength={BIRTHDAY_CARD_LIMITS.signature} value={draft.signature} disabled={!canEdit} onChange={(e) => set('signature', e.target.value)} />
            </div>
          </section>

          <section className="space-y-3 rounded-xl border border-slate-200 bg-white p-4 shadow-sm">
            <h2 className="text-sm font-bold text-slate-800">Estilo</h2>
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
              <div>
                <label htmlFor="bc-font" className="mb-1 block text-xs font-medium text-slate-600">Tipografía</label>
                <select id="bc-font" className={FIELD} value={draft.font} disabled={!canEdit} onChange={(e) => set('font', e.target.value as BirthdayCardTemplate['font'])}>
                  {BIRTHDAY_CARD_FONTS.map((f) => (
                    <option key={f.id} value={f.id}>{f.label}</option>
                  ))}
                </select>
                {draft.font === 'manuscrita' ? (
                  <p className="mt-1 text-[11px] text-slate-400">La letra manuscrita depende de las fuentes instaladas en el equipo.</p>
                ) : null}
              </div>
              <label className="mt-5 inline-flex items-center gap-2 text-sm text-slate-700">
                <input type="checkbox" className="h-4 w-4 rounded border-slate-300 text-primary-600" checked={draft.show_logo} disabled={!canEdit} onChange={(e) => set('show_logo', e.target.checked)} />
                Mostrar el logo del estudio
              </label>
            </div>
            <div className="grid grid-cols-3 gap-3">
              {(
                [
                  ['title_color', 'Título'],
                  ['accent_color', 'Nombre y detalles'],
                  ['text_color', 'Mensaje'],
                ] as const
              ).map(([key, label]) => (
                <label key={key} className="block text-xs font-medium text-slate-600">
                  {label}
                  <input type="color" value={draft[key]} disabled={!canEdit} onChange={(e) => set(key, e.target.value)} className="mt-1 block h-9 w-full cursor-pointer rounded-lg border border-slate-300 bg-white p-1" />
                </label>
              ))}
            </div>
          </section>
        </div>

        <div className="lg:col-span-5">
          <div className="lg:sticky lg:top-4">
            <p className="mb-2 text-xs font-medium text-slate-500">Vista previa (con datos de ejemplo)</p>
            <BirthdayCardPreview template={draft} content={content} logoUrl={data.logo_url} backgroundUrl={data.background_url} />
          </div>
        </div>
      </div>
    </div>
  );
};

export default BirthdayCardSettings;
