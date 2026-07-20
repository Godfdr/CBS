import { useEffect, useState, type FormEvent } from 'react';
import { Link } from 'react-router-dom';
import DashboardLayout from '../components/layout/DashboardLayout';
import StatusPill from '../components/ui/StatusPill';
import * as api from '../lib/api';
import { customerDisplayName, generateIdempotencyKey } from '../lib/format';

export default function Customers() {
  const [customers, setCustomers] = useState<api.Customer[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(true);
  const [showWizard, setShowWizard] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function load() {
    setLoading(true);
    try {
      const res = await api.listCustomers(50, 0);
      setCustomers(res.data ?? []);
      setTotal(res.total ?? 0);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load customers');
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => { load(); }, []);

  return (
    <DashboardLayout>
      <div className="flex items-start justify-between mb-6">
        <div>
          <h1 className="text-[22px] font-bold tracking-tight mb-1">Customers</h1>
          <p className="text-sm text-slate-500">{total} customers registered on LunCore</p>
        </div>
        <button onClick={() => setShowWizard(true)} className="bg-brand-600 hover:bg-brand-500 text-white text-sm font-semibold px-4 py-2.5 rounded-lg flex items-center gap-2">
          <IconPlus /> New Customer
        </button>
      </div>

      {error && <div className="bg-danger-bg text-danger text-sm rounded-lg px-4 py-3 mb-5">{error}</div>}

      <div className="bg-white border border-border rounded-2xl overflow-hidden">
        <table className="w-full">
          <thead>
            <tr className="text-left text-[11px] uppercase tracking-wide text-slate-400 font-bold bg-surface">
              <th className="px-5 py-3">Customer</th>
              <th className="px-5 py-3">CIF Number</th>
              <th className="px-5 py-3">Type</th>
              <th className="px-5 py-3">KYC Tier</th>
              <th className="px-5 py-3">KYC Status</th>
              <th className="px-5 py-3">Status</th>
            </tr>
          </thead>
          <tbody>
            {loading ? (
              <tr><td colSpan={6} className="text-center py-10 text-slate-400 text-sm">Loading customers…</td></tr>
            ) : customers.length === 0 ? (
              <tr><td colSpan={6} className="text-center py-10 text-slate-400 text-sm">No customers yet — create one to get started.</td></tr>
            ) : (
              customers.map((c) => (
                <tr key={c.id} className="border-t border-slate-50 hover:bg-surface">
                  <td className="px-5 py-3.5">
                    <Link to={`/customers/${c.id}`} className="flex items-center gap-2.5">
                      <div className="w-8 h-8 rounded-full bg-info-bg text-info flex items-center justify-center font-bold text-[11px] flex-shrink-0">
                        {c.customer_type === 'CORPORATE' ? 'CO' : 'IN'}
                      </div>
                      <span className="font-semibold text-[13px] text-brand-600">{customerDisplayName(c)}</span>
                    </Link>
                  </td>
                  <td className="px-5 py-3.5 font-mono text-[12.5px] text-slate-500">{c.cif_number}</td>
                  <td className="px-5 py-3.5 text-[13px] text-slate-600">{c.customer_type}</td>
                  <td className="px-5 py-3.5 text-[13px] text-slate-600">Tier {c.kyc_tier}</td>
                  <td className="px-5 py-3.5"><StatusPill status={c.kyc_status} /></td>
                  <td className="px-5 py-3.5"><StatusPill status={c.status} /></td>
                </tr>
              ))
            )}
          </tbody>
        </table>
      </div>

      {showWizard && <CreateCustomerWizard onClose={() => setShowWizard(false)} onCreated={() => { setShowWizard(false); load(); }} />}
    </DashboardLayout>
  );
}

type Step = 1 | 2 | 3;

function CreateCustomerWizard({ onClose, onCreated }: { onClose: () => void; onCreated: () => void }) {
  const [step, setStep] = useState<Step>(1);
  const [type, setType] = useState<'INDIVIDUAL' | 'CORPORATE'>('INDIVIDUAL');
  const [firstName, setFirstName] = useState('');
  const [lastName, setLastName] = useState('');
  const [middleName, setMiddleName] = useState('');
  const [companyName, setCompanyName] = useState('');
  const [registrationNumber, setRegistrationNumber] = useState('');
  const [nationality, setNationality] = useState('NGA');
  const [dateOfBirth, setDateOfBirth] = useState('');
  const [kycTier, setKycTier] = useState('1');
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [result, setResult] = useState<{ id: string; cif_number: string } | null>(null);

  function next(e: FormEvent) { e.preventDefault(); setStep((s) => (s < 3 ? ((s + 1) as Step) : s)); }
  function back() { setStep((s) => (s > 1 ? ((s - 1) as Step) : s)); }

  async function handleConfirm() {
    setSubmitting(true);
    setError(null);
    try {
      const payload: Record<string, unknown> = { customer_type: type };
      if (type === 'INDIVIDUAL') {
        payload.first_name = firstName;
        payload.last_name = lastName;
        payload.middle_name = middleName;
        payload.nationality = nationality;
        if (dateOfBirth) payload.date_of_birth = new Date(dateOfBirth).toISOString();
      } else {
        payload.company_name = companyName;
        payload.registration_number = registrationNumber;
      }
      const res = await api.createCustomer(payload, generateIdempotencyKey('cust'));
      setResult(res);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to create customer');
      setStep(1);
    } finally {
      setSubmitting(false);
    }
  }

  const displayName = type === 'INDIVIDUAL' ? `${firstName} ${lastName}`.trim() || '—' : companyName || '—';

  return (
    <div className="fixed inset-0 bg-black/40 flex items-center justify-center z-50 p-4">
      <div className="bg-white rounded-2xl w-full max-w-4xl max-h-[92vh] overflow-hidden flex flex-col">
        <div className="px-7 py-5 border-b border-slate-100 flex items-center justify-between">
          <div>
            <div className="text-[11px] text-slate-400 mb-0.5">Customers &nbsp;/&nbsp; New Customer</div>
            <h2 className="text-lg font-bold">Onboard New Customer</h2>
          </div>
          <button onClick={onClose} className="text-slate-400 hover:text-slate-600 text-xl leading-none">×</button>
        </div>

        <div className="grid grid-cols-[1fr_300px] flex-1 overflow-hidden">
          <div className="p-7 overflow-y-auto">
            <StepBar step={step} labels={['Customer Type', 'Identity Details', 'Review & Confirm']} />

            {!result ? (
              <>
                {step === 1 && (
                  <form onSubmit={next} className="space-y-5 mt-6">
                    <div>
                      <div className="text-[13px] font-bold mb-3">Customer Type</div>
                      <div className="grid grid-cols-2 gap-3">
                        <TypeCard active={type === 'INDIVIDUAL'} onClick={() => setType('INDIVIDUAL')} title="Individual" desc="Personal banking customer" icon={<IconPerson />} />
                        <TypeCard active={type === 'CORPORATE'} onClick={() => setType('CORPORATE')} title="Corporate" desc="Business or organisation" icon={<IconBuilding />} />
                      </div>
                    </div>
                    <div>
                      <Field label="Minimum KYC Tier">
                        <select value={kycTier} onChange={(e) => setKycTier(e.target.value)} className="input">
                          <option value="1">Tier 1 — Basic</option>
                          <option value="2">Tier 2 — Standard</option>
                          <option value="3">Tier 3 — Enhanced</option>
                        </select>
                      </Field>
                    </div>
                    <div className="flex justify-end pt-3">
                      <button type="submit" className="bg-brand-600 hover:bg-brand-500 text-white text-sm font-semibold px-5 py-2.5 rounded-lg">Continue →</button>
                    </div>
                  </form>
                )}

                {step === 2 && (
                  <form onSubmit={next} className="space-y-4 mt-6">
                    {type === 'INDIVIDUAL' ? (
                      <>
                        <div className="grid grid-cols-2 gap-3">
                          <Field label="First Name *"><input required value={firstName} onChange={(e) => setFirstName(e.target.value)} className="input" /></Field>
                          <Field label="Last Name *"><input required value={lastName} onChange={(e) => setLastName(e.target.value)} className="input" /></Field>
                        </div>
                        <Field label="Middle Name"><input value={middleName} onChange={(e) => setMiddleName(e.target.value)} className="input" /></Field>
                        <div className="grid grid-cols-2 gap-3">
                          <Field label="Date of Birth"><input type="date" value={dateOfBirth} onChange={(e) => setDateOfBirth(e.target.value)} className="input" /></Field>
                          <Field label="Nationality (ISO-3)"><input value={nationality} onChange={(e) => setNationality(e.target.value)} className="input" maxLength={3} /></Field>
                        </div>
                      </>
                    ) : (
                      <>
                        <Field label="Company Name *"><input required value={companyName} onChange={(e) => setCompanyName(e.target.value)} className="input" /></Field>
                        <Field label="Registration Number (RC Number)"><input value={registrationNumber} onChange={(e) => setRegistrationNumber(e.target.value)} className="input" placeholder="RC-1234567" /></Field>
                      </>
                    )}
                    <div className="flex justify-between pt-3">
                      <button type="button" onClick={back} className="border border-border text-sm font-semibold px-5 py-2.5 rounded-lg">← Back</button>
                      <button type="submit" className="bg-brand-600 hover:bg-brand-500 text-white text-sm font-semibold px-5 py-2.5 rounded-lg">Continue →</button>
                    </div>
                  </form>
                )}

                {step === 3 && (
                  <div className="mt-6">
                    <div className="text-[13px] font-bold mb-3">Review Details</div>
                    <div className="bg-surface rounded-xl p-4 space-y-2.5 mb-5">
                      <ReviewRow label="Customer Type" value={type} />
                      <ReviewRow label="Name" value={displayName} bold />
                      {type === 'INDIVIDUAL' && <ReviewRow label="Nationality" value={nationality} />}
                      {type === 'CORPORATE' && <ReviewRow label="RC Number" value={registrationNumber || '—'} />}
                      <ReviewRow label="Minimum KYC Tier" value={`Tier ${kycTier}`} />
                    </div>
                    {error && <div className="bg-danger-bg text-danger text-sm rounded-lg px-3 py-2 mb-4">{error}</div>}
                    <div className="flex justify-between">
                      <button type="button" onClick={back} className="border border-border text-sm font-semibold px-5 py-2.5 rounded-lg">← Back</button>
                      <button onClick={handleConfirm} disabled={submitting} className="bg-brand-600 hover:bg-brand-500 disabled:opacity-60 text-white text-sm font-semibold px-5 py-2.5 rounded-lg">
                        {submitting ? 'Creating…' : 'Confirm & Create'}
                      </button>
                    </div>
                  </div>
                )}
              </>
            ) : (
              <div className="text-center py-10">
                <div className="w-14 h-14 rounded-full bg-success-bg text-success flex items-center justify-center mx-auto mb-4">
                  <svg width="28" height="28" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="3"><path d="M20 6L9 17l-5-5"/></svg>
                </div>
                <h3 className="text-lg font-bold mb-1">Customer Created</h3>
                <div className="text-xl font-bold font-mono text-brand-600 mb-1">{result.cif_number}</div>
                <div className="text-xs text-slate-400 mb-6">{displayName}</div>
                <Link to={`/customers/${result.id}`} className="block bg-brand-600 hover:bg-brand-500 text-white rounded-lg py-2.5 text-sm font-semibold mb-2">View Customer</Link>
                <button onClick={onCreated} className="w-full border border-border rounded-lg py-2.5 text-sm font-semibold">Done</button>
              </div>
            )}
          </div>

          <div className="bg-surface border-l border-border p-6">
            <div className="text-[11px] uppercase tracking-wide text-slate-400 font-bold mb-3">Summary</div>
            <div className="w-11 h-11 rounded-full bg-info-bg text-info flex items-center justify-center font-bold text-sm mb-3">
              {type === 'CORPORATE' ? 'CO' : 'IN'}
            </div>
            <div className="text-[14px] font-bold mb-1">{displayName}</div>
            <div className="text-[11.5px] text-slate-400 mb-5">{type === 'INDIVIDUAL' ? 'Individual Customer' : 'Corporate Customer'}</div>

            <div className="space-y-3 text-[12.5px]">
              <SummaryRow label="Type" value={type} />
              <SummaryRow label="KYC Tier" value={`Tier ${kycTier}`} />
              {type === 'INDIVIDUAL' && nationality && <SummaryRow label="Nationality" value={nationality} />}
            </div>

            <div className="mt-6 bg-white border border-border rounded-xl p-3.5">
              <div className="text-[11px] font-bold text-slate-500 mb-1.5">Note</div>
              <div className="text-[11.5px] text-slate-500 leading-relaxed">
                A CIF number is generated automatically once created. KYC status starts as PENDING.
              </div>
            </div>
          </div>
        </div>
      </div>
      <style>{`.input { width: 100%; border: 1px solid #e6eaf0; border-radius: 8px; padding: 9px 12px; font-size: 13.5px; } .input:focus { outline: none; box-shadow: 0 0 0 3px rgba(27,79,216,0.15); border-color: #1B4FD8; }`}</style>
    </div>
  );
}

function StepBar({ step, labels }: { step: Step; labels: string[] }) {
  return (
    <div className="flex items-center">
      {labels.map((label, i) => {
        const num = (i + 1) as Step;
        const done = step > num;
        const active = step === num;
        return (
          <div key={label} className="flex items-center flex-1 last:flex-none">
            <div className="flex items-center gap-2">
              <div className={`w-6.5 h-6.5 rounded-full flex items-center justify-center text-[11px] font-bold ${done ? 'bg-success text-white' : active ? 'bg-brand-600 text-white' : 'bg-slate-200 text-slate-400'}`}>
                {done ? '✓' : num}
              </div>
              <span className={`text-[12px] font-semibold whitespace-nowrap ${active || done ? 'text-navy-950' : 'text-slate-400'}`}>{label}</span>
            </div>
            {i < labels.length - 1 && <div className={`flex-1 h-[1.5px] mx-3 ${done ? 'bg-success' : 'bg-slate-200'}`} />}
          </div>
        );
      })}
    </div>
  );
}

function TypeCard({ active, onClick, title, desc, icon }: { active: boolean; onClick: () => void; title: string; desc: string; icon: React.ReactNode }) {
  return (
    <button type="button" onClick={onClick} className={`text-left p-4 rounded-xl border-2 transition-colors ${active ? 'border-brand-600 bg-info-bg' : 'border-border hover:bg-surface'}`}>
      <div className={`w-9 h-9 rounded-lg flex items-center justify-center mb-2.5 ${active ? 'bg-brand-600 text-white' : 'bg-white text-slate-400 border border-border'}`}>{icon}</div>
      <div className="text-[13.5px] font-bold">{title}</div>
      <div className="text-[11.5px] text-slate-400">{desc}</div>
    </button>
  );
}

function Field({ label, children }: { label: string; children: React.ReactNode }) {
  return <div><label className="block text-[12.5px] font-semibold mb-1.5">{label}</label>{children}</div>;
}
function ReviewRow({ label, value, bold }: { label: string; value: string; bold?: boolean }) {
  return <div className="flex justify-between text-[13px]"><span className="text-slate-500">{label}</span><span className={bold ? 'font-bold' : 'font-medium'}>{value}</span></div>;
}
function SummaryRow({ label, value }: { label: string; value: string }) {
  return <div className="flex justify-between border-b border-white pb-2.5"><span className="text-slate-500">{label}</span><span className="font-semibold">{value}</span></div>;
}
function IconPlus() { return <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.5"><path d="M12 5v14M5 12h14"/></svg>; }
function IconPerson() { return <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2"><circle cx="12" cy="8" r="4"/><path d="M4 21v-1a6 6 0 0112 0v1"/></svg>; }
function IconBuilding() { return <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2"><path d="M3 21h18M5 21V7l7-4 7 4v14M9 9h1M9 13h1M14 9h1M14 13h1"/></svg>; }
