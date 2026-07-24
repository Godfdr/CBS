import { useEffect, useMemo, useState, type FormEvent } from 'react';
import { Link } from 'react-router-dom';
import DashboardLayout from '../components/layout/DashboardLayout';
import Breadcrumbs from '../components/ui/Breadcrumbs';
import Card from '../components/ui/Card';
import Button from '../components/ui/Button';
import StatusPill from '../components/ui/StatusPill';
import EmptyState from '../components/ui/EmptyState';
import { SkeletonTableRows } from '../components/ui/SkeletonRows';
import SearchInput from '../components/ui/SearchInput';
import Pagination from '../components/ui/Pagination';
import StepBar, { wizardSteps } from '../components/ui/StepBar';
import FormField, { inputClass } from '../components/ui/FormField';
import { ReviewRow } from '../components/ui/ReviewRow';
import SuccessPanel from '../components/ui/SuccessPanel';
import { IconPlus, IconPerson, IconBuilding, IconUsers } from '../components/ui/icons';
import * as api from '../lib/api';
import { customerDisplayName, generateIdempotencyKey } from '../lib/format';

const LIMIT = 20;
const STATUS_OPTIONS = ['All', 'PENDING', 'VERIFIED', 'REJECTED'];

export default function Customers() {
  const [customers, setCustomers] = useState<api.Customer[]>([]);
  const [total, setTotal] = useState(0);
  const [offset, setOffset] = useState(0);
  const [loading, setLoading] = useState(true);
  const [showWizard, setShowWizard] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [search, setSearch] = useState('');
  const [kycFilter, setKycFilter] = useState('All');

  async function load(nextOffset = offset) {
    setLoading(true);
    try {
      const res = await api.listCustomers(LIMIT, nextOffset);
      setCustomers(res.data ?? []);
      setTotal(res.total ?? 0);
      setOffset(nextOffset);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load customers');
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => { load(0); /* eslint-disable-next-line react-hooks/exhaustive-deps */ }, []);

  const visible = useMemo(() => {
    return customers.filter((c) => {
      if (kycFilter !== 'All' && c.kyc_status.toUpperCase() !== kycFilter) return false;
      if (!search.trim()) return true;
      const q = search.trim().toLowerCase();
      return customerDisplayName(c).toLowerCase().includes(q) || c.cif_number.toLowerCase().includes(q);
    });
  }, [customers, search, kycFilter]);

  return (
    <DashboardLayout>
      <Breadcrumbs items={[{ label: 'Customers' }]} />
      <div className="flex items-start justify-between mb-6">
        <div>
          <h1 className="text-[22px] font-bold tracking-tight mb-1">Customers</h1>
          <p className="text-sm text-slate-500">{total} customers registered on LunCore</p>
        </div>
        <Button variant="primary" onClick={() => setShowWizard(true)}>
          <IconPlus size={14} /> New Customer
        </Button>
      </div>

      {error && <div className="bg-danger-bg text-danger text-sm rounded-lg px-4 py-3 mb-5">{error}</div>}

      <div className="flex items-center gap-3 mb-4">
        <SearchInput value={search} onChange={setSearch} placeholder="Search by name or CIF number…" />
        <select value={kycFilter} onChange={(e) => setKycFilter(e.target.value)} className={`${inputClass()} max-w-[180px]`}>
          {STATUS_OPTIONS.map((s) => <option key={s} value={s}>{s === 'All' ? 'All KYC statuses' : s}</option>)}
        </select>
      </div>

      <Card padding="none" className="overflow-hidden">
        <div className="overflow-x-auto">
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
                <SkeletonTableRows colCount={6} />
              ) : visible.length === 0 ? (
                <tr>
                  <td colSpan={6}>
                    <EmptyState
                      icon={<IconUsers size={18} />}
                      title={customers.length === 0 ? 'No customers yet' : 'No customers match your filters'}
                      description={customers.length === 0 ? 'Create one to get started.' : 'Try a different search term or KYC status.'}
                    />
                  </td>
                </tr>
              ) : (
                visible.map((c) => (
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
        <Pagination offset={offset} limit={LIMIT} total={total} onPrev={() => load(Math.max(0, offset - LIMIT))} onNext={() => load(offset + LIMIT)} />
      </Card>

      {showWizard && <CreateCustomerWizard onClose={() => setShowWizard(false)} onCreated={() => { setShowWizard(false); load(0); }} />}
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
  const [touched, setTouched] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [result, setResult] = useState<{ id: string; cif_number: string } | null>(null);

  const step2Errors = {
    firstName: type === 'INDIVIDUAL' && !firstName.trim() ? 'First name is required' : undefined,
    lastName: type === 'INDIVIDUAL' && !lastName.trim() ? 'Last name is required' : undefined,
    companyName: type === 'CORPORATE' && !companyName.trim() ? 'Company name is required' : undefined,
  };
  const step2HasErrors = Object.values(step2Errors).some(Boolean);

  function next(e: FormEvent) {
    e.preventDefault();
    if (step === 2) {
      setTouched(true);
      if (step2HasErrors) return;
    }
    setStep((s) => (s < 3 ? ((s + 1) as Step) : s));
  }
  function back() { setTouched(false); setStep((s) => (s > 1 ? ((s - 1) as Step) : s)); }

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
            <StepBar steps={wizardSteps(['Customer Type', 'Identity Details', 'Review & Confirm'], step - 1)} />

            {!result ? (
              <>
                {step === 1 && (
                  <form onSubmit={next} className="space-y-5 mt-6">
                    <div>
                      <div className="text-[13px] font-bold mb-3">Customer Type</div>
                      <div className="grid grid-cols-2 gap-3">
                        <TypeCard active={type === 'INDIVIDUAL'} onClick={() => setType('INDIVIDUAL')} title="Individual" desc="Personal banking customer" icon={<IconPerson size={17} />} />
                        <TypeCard active={type === 'CORPORATE'} onClick={() => setType('CORPORATE')} title="Corporate" desc="Business or organisation" icon={<IconBuilding size={17} />} />
                      </div>
                    </div>
                    <FormField label="Minimum KYC Tier">
                      <select value={kycTier} onChange={(e) => setKycTier(e.target.value)} className={inputClass()}>
                        <option value="1">Tier 1 — Basic</option>
                        <option value="2">Tier 2 — Standard</option>
                        <option value="3">Tier 3 — Enhanced</option>
                      </select>
                    </FormField>
                    <div className="flex justify-end pt-3">
                      <Button type="submit" variant="primary">Continue →</Button>
                    </div>
                  </form>
                )}

                {step === 2 && (
                  <form onSubmit={next} className="space-y-4 mt-6" noValidate>
                    {type === 'INDIVIDUAL' ? (
                      <>
                        <div className="grid grid-cols-2 gap-3">
                          <FormField label="First Name" required error={touched ? step2Errors.firstName : undefined}>
                            <input value={firstName} onChange={(e) => setFirstName(e.target.value)} className={inputClass(touched && !!step2Errors.firstName)} />
                          </FormField>
                          <FormField label="Last Name" required error={touched ? step2Errors.lastName : undefined}>
                            <input value={lastName} onChange={(e) => setLastName(e.target.value)} className={inputClass(touched && !!step2Errors.lastName)} />
                          </FormField>
                        </div>
                        <FormField label="Middle Name">
                          <input value={middleName} onChange={(e) => setMiddleName(e.target.value)} className={inputClass()} />
                        </FormField>
                        <div className="grid grid-cols-2 gap-3">
                          <FormField label="Date of Birth">
                            <input type="date" value={dateOfBirth} onChange={(e) => setDateOfBirth(e.target.value)} className={inputClass()} />
                          </FormField>
                          <FormField label="Nationality (ISO-3)">
                            <input value={nationality} onChange={(e) => setNationality(e.target.value)} className={inputClass()} maxLength={3} />
                          </FormField>
                        </div>
                      </>
                    ) : (
                      <>
                        <FormField label="Company Name" required error={touched ? step2Errors.companyName : undefined}>
                          <input value={companyName} onChange={(e) => setCompanyName(e.target.value)} className={inputClass(touched && !!step2Errors.companyName)} />
                        </FormField>
                        <FormField label="Registration Number (RC Number)">
                          <input value={registrationNumber} onChange={(e) => setRegistrationNumber(e.target.value)} className={inputClass()} placeholder="RC-1234567" />
                        </FormField>
                      </>
                    )}
                    <div className="flex justify-between pt-3">
                      <Button type="button" variant="secondary" onClick={back}>← Back</Button>
                      <Button type="submit" variant="primary">Continue →</Button>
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
                      <Button variant="secondary" onClick={back}>← Back</Button>
                      <Button variant="primary" onClick={handleConfirm} disabled={submitting}>
                        {submitting ? 'Creating…' : 'Confirm & Create'}
                      </Button>
                    </div>
                  </div>
                )}
              </>
            ) : (
              <SuccessPanel title="Customer Created" headline={result.cif_number} subline={displayName}>
                <Link to={`/customers/${result.id}`} className="block bg-brand-600 hover:bg-brand-500 text-white rounded-lg py-2.5 text-sm font-semibold mb-2">View Customer</Link>
                <Button variant="secondary" className="w-full" onClick={onCreated}>Done</Button>
              </SuccessPanel>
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
              <ReviewRow label="Type" value={type} />
              <ReviewRow label="KYC Tier" value={`Tier ${kycTier}`} />
              {type === 'INDIVIDUAL' && nationality && <ReviewRow label="Nationality" value={nationality} />}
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
