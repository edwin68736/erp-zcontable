import { useCallback, useEffect, useMemo, useState } from 'react';
import CardCanvas from '../../components/birthday/CardCanvas';
import CardEditor from '../../components/birthday/CardEditor';
import Alert from '../../components/ui/Alert';
import Button from '../../components/ui/Button';
import PageHeading from '../../components/ui/PageHeading';
import { PAGE_WORKSPACE_CLASS } from '../../constants/pageLayout';
import { P } from '../../rbac/codes';
import { auth } from '../../services/auth';
import { birthdayCardService, designFromCard, type BirthdayCardData } from '../../services/birthdayCard';
import { extractApiErrorMessage } from '../../utils/apiError';
import { presetDesign, type CardDesign } from '../../utils/cardDesign';
import { notify } from '../../utils/notify';

const SAMPLE = { gerente: 'Juan Pérez', empresa: 'EMPRESA DEMO S.A.C.' };

/**
 * Ajustes del estudio → Tarjeta de cumpleaños: editor del diseño GLOBAL con el que se generan las tarjetas de los
 * gerentes. Al generar cada tarjeta solo se ajustan los textos marcados como editables.
 */
const BirthdayCardSettings = () => {
  const canEdit = useMemo(() => auth.hasPermission(P.settingsFirmUpdate), []);
  const canUpload = useMemo(() => auth.hasPermission(P.settingsFirmUploadLogo), []);
  const [data, setData] = useState<BirthdayCardData | null>(null);
  const [initial, setInitial] = useState<CardDesign | null>(null);
  const [draft, setDraft] = useState<CardDesign | null>(null);
  const [savedJson, setSavedJson] = useState('');
  const [editorKey, setEditorKey] = useState(0);
  const [loadError, setLoadError] = useState('');
  const [saving, setSaving] = useState(false);

  const apply = useCallback((d: BirthdayCardData) => {
    const design = designFromCard(d);
    setData(d);
    setInitial(design);
    setDraft(design);
    setSavedJson(JSON.stringify(design));
    setEditorKey((k) => k + 1);
  }, []);

  useEffect(() => {
    birthdayCardService
      .getForSettings()
      .then(apply)
      .catch((err) => setLoadError(extractApiErrorMessage(err, 'No se pudo cargar el diseño de la tarjeta.')));
  }, [apply]);

  const dirty = useMemo(() => (draft ? JSON.stringify(draft) !== savedJson : false), [draft, savedJson]);

  // Avisa antes de cerrar la pestaña con cambios sin guardar.
  useEffect(() => {
    if (!dirty) return;
    const warn = (e: BeforeUnloadEvent) => {
      e.preventDefault();
      e.returnValue = '';
    };
    window.addEventListener('beforeunload', warn);
    return () => window.removeEventListener('beforeunload', warn);
  }, [dirty]);

  if (loadError) {
    return (
      <div className={PAGE_WORKSPACE_CLASS}>
        <Alert variant="error">{loadError}</Alert>
      </div>
    );
  }
  if (!data || !initial || !draft) {
    return (
      <div className={PAGE_WORKSPACE_CLASS}>
        <p className="text-sm text-slate-500">
          <i className="fas fa-spinner fa-spin mr-2" aria-hidden />
          Cargando…
        </p>
      </div>
    );
  }

  const save = async () => {
    setSaving(true);
    try {
      const d = await birthdayCardService.save(draft);
      setData(d);
      setSavedJson(JSON.stringify(draft));
      void notify.success('Diseño guardado', 'Las nuevas tarjetas de cumpleaños usarán este diseño.');
    } catch (err) {
      void notify.error('No se pudo guardar', extractApiErrorMessage(err, 'Revise los datos e intente de nuevo.'));
    } finally {
      setSaving(false);
    }
  };

  const restore = async () => {
    const ok = await notify.confirm({ message: '¿Volver al diseño original? Se pierden los cambios sin guardar.', confirmLabel: 'Restaurar' });
    if (!ok) return;
    setInitial(presetDesign('globos', data.firm_name || undefined));
    setEditorKey((k) => k + 1);
  };

  return (
    <div className={PAGE_WORKSPACE_CLASS}>
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <p className="text-xs font-semibold uppercase tracking-wider text-primary-700/90">Ajustes del estudio</p>
          <PageHeading hint="Diseñe aquí la tarjeta: agregue textos, imágenes y formas, y muévalos como en un editor de imágenes. Es un diseño único para todas las tarjetas de cumpleaños de los gerentes; al generar cada una solo se ajustan los textos marcados como editables.">
            Tarjeta de cumpleaños
          </PageHeading>
        </div>
        {canEdit ? (
          <div className="flex items-center gap-2">
            {dirty ? <span className="text-xs font-medium text-amber-700">Cambios sin guardar</span> : null}
            <Button variant="secondary" onClick={() => void restore()} disabled={saving}>
              Restaurar diseño original
            </Button>
            <Button onClick={() => void save()} disabled={!dirty || saving}>
              {saving ? 'Guardando…' : 'Guardar diseño'}
            </Button>
          </div>
        ) : null}
      </div>

      {!canEdit ? <Alert variant="info">Puede ver el diseño, pero no tiene permiso para modificarlo.</Alert> : null}

      <div className="mt-4">
        {canEdit ? (
          <CardEditor
            key={editorKey}
            initial={initial}
            logoUrl={data.logo_url}
            firmName={data.firm_name}
            canUpload={canUpload}
            onUploadImage={birthdayCardService.uploadAsset}
            onChange={setDraft}
          />
        ) : (
          <div className="mx-auto max-w-[640px]">
            <CardCanvas design={draft} vars={SAMPLE} logoUrl={data.logo_url} />
          </div>
        )}
      </div>
    </div>
  );
};

export default BirthdayCardSettings;
