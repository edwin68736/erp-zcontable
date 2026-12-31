import { useEffect, useRef, useState, type FormEvent } from 'react';
import { createPortal } from 'react-dom';
import IncorporationCompanyInput from './IncorporationCompanyInput';
import Alert from '../ui/Alert';
import Button from '../ui/Button';
import { formatMoneyPen } from '../../utils/format';
import { incorporationMoneyService, incorporationService, type Applicant, type IncorporationFile, type IncorporationPlan, type Quote, type Responsible } from '../../services/incorporation';
import { extractApiErrorMessage } from '../../utils/apiError';
import { todayInLima } from '../../utils/birthdays';

const FIELD = 'w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-primary-400 focus:outline-none focus:ring-2 focus:ring-primary-500/30';
const LABEL = 'mb-1 block text-sm font-medium text-slate-700';

interface Props {
  plan: IncorporationPlan;
  responsibles: Responsible[];
  defaultResponsibleId?: number;
  onClose: () => void;
  onCreated: (file: IncorporationFile) => void;
}

/** Abrir un expediente: el sistema asigna el correlativo del plan al guardar. El solicitante se busca antes para no duplicarlo. */
const IncorporationFormDialog = ({ plan, responsibles, defaultResponsibleId, onClose, onCreated }: Props) => {
  const isMod = plan.kind === 'modificacion';
  const procedures = plan.stages.find((st) => st.key === 'tramite')?.options ?? [];
  const [companyId, setCompanyId] = useState('');
  const [procedure, setProcedure] = useState('');
  const [businessName, setBusinessName] = useState('');
  const [province, setProvince] = useState('');
  const [openedAt, setOpenedAt] = useState(todayInLima());
  const [capital, setCapital] = useState('');
  const [price, setPrice] = useState('');
  const [quote, setQuote] = useState<Quote | null>(null);
  const priceTouched = useRef(false);
  const [responsibleId, setResponsibleId] = useState(String(defaultResponsibleId ?? ''));
  const [applicantId, setApplicantId] = useState<number | null>(null);
  const [name, setName] = useState('');
  const [documentNo, setDocumentNo] = useState('');
  const [phone, setPhone] = useState('');
  const [email, setEmail] = useState('');
  const [suggestions, setSuggestions] = useState<Applicant[]>([]);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');
  const firstRef = useRef<HTMLInputElement>(null);

  useEffect(() => {
    firstRef.current?.focus();
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape' && !saving) onClose();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [onClose, saving]);

  // Sugerencias de solicitantes ya registrados (por nombre o documento), mientras no se haya elegido uno.
  useEffect(() => {
    const q = (name.trim().length >= 2 ? name : documentNo).trim();
    if (applicantId !== null || q.length < 2) {
      setSuggestions([]);
      return;
    }
    const id = window.setTimeout(() => {
      incorporationService.searchApplicants(q).then(setSuggestions).catch(() => setSuggestions([]));
    }, 300);
    return () => window.clearTimeout(id);
  }, [name, documentNo, applicantId]);

  const pick = (a: Applicant) => {
    setApplicantId(a.id);
    setName(a.name);
    setDocumentNo(a.document);
    setPhone(a.phone);
    setEmail(a.email);
    setSuggestions([]);
  };
  const clearApplicant = () => {
    setApplicantId(null);
    setName('');
    setDocumentNo('');
    setPhone('');
    setEmail('');
  };

  // Cotiza según el tarifario del plan cuando cambia el capital; el costo se rellena solo hasta que la persona lo toca.
  useEffect(() => {
    const cap = Number(capital.replace(/,/g, ''));
    if (!capital.trim() || !Number.isFinite(cap) || cap <= 0) {
      setQuote(null);
      return undefined;
    }
    const t = window.setTimeout(() => {
      incorporationMoneyService.quote({ plan: plan.code, capital: cap }).then((q) => {
        setQuote(q);
        if (q && !priceTouched.current) setPrice(String(q.total));
      }).catch(() => setQuote(null));
    }, 400);
    return () => window.clearTimeout(t);
  }, [capital, plan.code]);

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setError('');
    if (isMod && !companyId) return setError('Elija la empresa a la que se le hará el trámite.');
    if (isMod && !procedure) return setError('Elija el trámite.');
    if (!isMod && !businessName.trim()) return setError('Escriba la razón social; si aún no la tiene, anote «a la espera del nombre».');
    if (!responsibleId) return setError('Elija el responsable del expediente.');
    if (!name.trim()) return setError('Escriba el nombre del solicitante o elija uno ya registrado.');
    const cap = capital.trim() === '' ? null : Number(capital.replace(/,/g, ''));
    if (cap !== null && (!Number.isFinite(cap) || cap <= 0)) return setError('El monto de capital debe ser un número mayor que cero.');
    const base = price.trim() === '' ? null : Number(price.replace(/,/g, ''));
    if (base !== null && (!Number.isFinite(base) || base <= 0)) return setError('El costo del trámite debe ser un número mayor que cero.');
    setSaving(true);
    try {
      const created = await incorporationService.create({
        plan_code: plan.code,
        business_name: isMod ? '' : businessName.trim(),
        company_id: isMod ? Number(companyId) : undefined,
        procedure: isMod ? procedure : undefined,
        opened_at: openedAt,
        responsible_id: Number(responsibleId),
        province: province.trim(),
        capital: isMod ? null : cap,
        base_price: base,
        applicant: { id: applicantId ?? undefined, name: name.trim(), document: documentNo.trim(), phone: phone.trim(), email: email.trim() },
      });
      onCreated(created);
    } catch (err) {
      setError(extractApiErrorMessage(err, 'No se pudo abrir el expediente.'));
    } finally {
      setSaving(false);
    }
  };

  return createPortal(
    <div className="fixed inset-0 z-dialog flex items-end justify-center p-0 sm:items-center sm:p-4">
      <button type="button" className="absolute inset-0 bg-slate-900/50 backdrop-blur-sm" onClick={() => !saving && onClose()} aria-label="Cerrar" />
      <div role="dialog" aria-modal="true" aria-label="Nuevo expediente" className="relative flex max-h-[95dvh] w-full max-w-2xl flex-col rounded-t-2xl border border-slate-200 bg-white shadow-2xl sm:rounded-2xl">
        <div className="border-b border-slate-100 px-5 py-4">
          <h2 className="text-lg font-semibold text-slate-900">Nuevo expediente · {plan.name}</h2>
          <p className="mt-1 text-sm text-slate-600">Le tocará el correlativo {plan.code}-{plan.next_number}.</p>
        </div>
        <form onSubmit={(e) => void submit(e)} className="flex min-h-0 flex-1 flex-col">
          <div className="grid flex-1 grid-cols-1 gap-3 overflow-y-auto px-5 py-4 sm:grid-cols-2">
            {error ? (
              <div className="sm:col-span-2">
                <Alert variant="error">{error}</Alert>
              </div>
            ) : null}
            {isMod ? (
              <>
                <div className="sm:col-span-2">
                  <label htmlFor="inc-company" className={LABEL}>Empresa</label>
                  <IncorporationCompanyInput id="inc-company" value={companyId} onChange={setCompanyId} />
                  <p className="mt-1 text-xs text-slate-500">La modificación es sobre una empresa que ya existe: de ella salen la razón social y el RUC.</p>
                </div>
                <div className="sm:col-span-2">
                  <label htmlFor="inc-proc" className={LABEL}>Trámite</label>
                  <select id="inc-proc" className={FIELD} value={procedure} onChange={(e) => setProcedure(e.target.value)}>
                    <option value="">Seleccione…</option>
                    {procedures.map((p) => <option key={p} value={p}>{p}</option>)}
                  </select>
                </div>
              </>
            ) : (
              <>
                <div className="sm:col-span-2">
                  <label htmlFor="inc-name" className={LABEL}>Razón social</label>
                  <input id="inc-name" ref={firstRef} className={FIELD} value={businessName} maxLength={200} onChange={(e) => setBusinessName(e.target.value)} placeholder="Ej. AGRO SUR S.A.C.S." />
                </div>
                <div>
                  <label htmlFor="inc-prov" className={LABEL}>Ciudad</label>
                  <input id="inc-prov" className={FIELD} value={province} maxLength={80} onChange={(e) => setProvince(e.target.value)} placeholder="Ej. AREQUIPA" />
                </div>
              </>
            )}
            <div>
              <label htmlFor="inc-open" className={LABEL}>Fecha de apertura</label>
              <input id="inc-open" type="date" max={todayInLima()} className={FIELD} value={openedAt} onChange={(e) => setOpenedAt(e.target.value)} />
            </div>
            <div>
              <label htmlFor="inc-resp" className={LABEL}>Responsable</label>
              <select id="inc-resp" className={FIELD} value={responsibleId} onChange={(e) => setResponsibleId(e.target.value)}>
                <option value="">Seleccione…</option>
                {responsibles.map((r) => (
                  <option key={r.id} value={r.id}>{r.name}</option>
                ))}
              </select>
            </div>
            {isMod ? null : (
              <div>
                <label htmlFor="inc-cap" className={LABEL}>Monto de capital (opcional)</label>
                <input id="inc-cap" inputMode="decimal" className={FIELD} value={capital} onChange={(e) => setCapital(e.target.value)} placeholder="Ej. 5000" />
              </div>
            )}
            <div>
              <label htmlFor="inc-price" className={LABEL}>Costo del trámite (S/)</label>
              <input id="inc-price" inputMode="decimal" className={FIELD} value={price} onChange={(e) => { priceTouched.current = true; setPrice(e.target.value); }} placeholder={isMod ? 'Honorarios del estudio' : 'Según tarifario'} />
              {isMod ? <p className="mt-1 text-xs text-slate-500">Los derechos de notaría y registros se cobran aparte, al costo (como cargo adicional).</p> : null}
              {quote ? (
                <p className="mt-1 text-xs text-slate-500">Tarifario: {formatMoneyPen(quote.total)} · adelanto sugerido {formatMoneyPen(quote.advance)} (50 %)</p>
              ) : capital.trim() ? (
                <p className="mt-1 text-xs text-slate-500">Ese capital no está en el tarifario: escriba el costo a mano.</p>
              ) : null}
            </div>

            <div className="sm:col-span-2 mt-1 border-t border-slate-100 pt-3">
              <div className="flex items-center justify-between">
                <h3 className="text-sm font-semibold text-slate-800">Solicitante</h3>
                {applicantId !== null ? (
                  <button type="button" onClick={clearApplicant} className="text-xs font-medium text-primary-700 hover:underline">Cambiar de solicitante</button>
                ) : null}
              </div>
              {applicantId !== null ? <p className="mt-1 text-xs text-emerald-700"><i className="fas fa-check mr-1" aria-hidden />Solicitante ya registrado: se reutiliza y se verán sus otros trámites.</p> : null}
            </div>
            <div className="relative">
              <label htmlFor="inc-app-name" className={LABEL}>Nombre</label>
              <input id="inc-app-name" className={FIELD} value={name} maxLength={150} disabled={applicantId !== null} onChange={(e) => setName(e.target.value)} autoComplete="off" />
            </div>
            <div>
              <label htmlFor="inc-app-doc" className={LABEL}>DNI o documento</label>
              <input id="inc-app-doc" className={FIELD} value={documentNo} maxLength={20} disabled={applicantId !== null} onChange={(e) => setDocumentNo(e.target.value)} autoComplete="off" />
            </div>
            {suggestions.length > 0 ? (
              <ul className="sm:col-span-2 -mt-1 divide-y divide-slate-100 rounded-lg border border-primary-200 bg-primary-50/40 text-sm" aria-label="Solicitantes ya registrados">
                {suggestions.map((a) => (
                  <li key={a.id}>
                    <button type="button" onClick={() => pick(a)} className="flex w-full items-center justify-between gap-2 px-3 py-1.5 text-left hover:bg-primary-50">
                      <span className="font-medium text-slate-800">{a.name}</span>
                      <span className="text-xs text-slate-500">{[a.document, a.phone].filter(Boolean).join(' · ')}</span>
                    </button>
                  </li>
                ))}
              </ul>
            ) : null}
            <div>
              <label htmlFor="inc-app-phone" className={LABEL}>Celular</label>
              <input id="inc-app-phone" className={FIELD} value={phone} maxLength={30} disabled={applicantId !== null} onChange={(e) => setPhone(e.target.value)} />
            </div>
            <div>
              <label htmlFor="inc-app-mail" className={LABEL}>Correo</label>
              <input id="inc-app-mail" type="email" className={FIELD} value={email} maxLength={150} disabled={applicantId !== null} onChange={(e) => setEmail(e.target.value)} />
            </div>
          </div>
          <div className="flex justify-end gap-2 border-t border-slate-100 px-5 py-3">
            <Button variant="secondary" onClick={onClose} disabled={saving}>Cancelar</Button>
            <Button type="submit" disabled={saving}>{saving ? 'Guardando…' : 'Abrir expediente'}</Button>
          </div>
        </form>
      </div>
    </div>,
    document.body,
  );
};

export default IncorporationFormDialog;
