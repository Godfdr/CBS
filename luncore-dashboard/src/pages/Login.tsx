import { useState, type FormEvent } from 'react';
import { useNavigate } from 'react-router-dom';
import { useAuth } from '../hooks/useAuth';
import { ApiError } from '../lib/api';

// This dashboard is strictly for internal bank staff — there is no
// "Customer" role here. Customer-facing access is a separate mobile app
// with its own auth path.
type AccountType = 'executive' | 'head_of_operations' | 'branch_manager' | 'second_signatory' | 'teller' | 'staff';

const DEMO_CREDENTIALS: Record<AccountType, { id: string; secret: string; label: string }> = {
  executive: { id: 'cbs-executive', secret: 'demo_executive_secret', label: 'Executive' },
  head_of_operations: { id: 'cbs-head-ops', secret: 'demo_head_ops_secret', label: 'Head of Ops' },
  branch_manager: { id: 'cbs-branch-manager', secret: 'demo_branch_manager_secret', label: 'Branch Manager' },
  second_signatory: { id: 'cbs-second-signatory', secret: 'demo_second_signatory_secret', label: 'Second Signatory' },
  teller: { id: 'cbs-teller', secret: 'demo_teller_secret', label: 'Teller' },
  staff: { id: 'cbs-staff', secret: 'demo_staff_secret', label: 'Staff' },
};

export default function Login() {
  const [accountType, setAccountType] = useState<AccountType>('branch_manager');
  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const [showPassword, setShowPassword] = useState(false);
  const [remember, setRemember] = useState(false);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const { signIn } = useAuth();
  const navigate = useNavigate();

  function useDemoCreds(type: AccountType) {
    setAccountType(type);
    setUsername(DEMO_CREDENTIALS[type].id);
    setPassword(DEMO_CREDENTIALS[type].secret);
    setError(null);
  }

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    setError(null);
    setLoading(true);
    try {
      await signIn(username, password);
      navigate('/dashboard');
    } catch (err) {
      if (err instanceof ApiError) {
        setError(err.message);
      } else {
        setError('Unable to reach the server. Is the API running on localhost:8000?');
      }
    } finally {
      setLoading(false);
    }
  }

  return (
    <div className="min-h-screen grid grid-cols-1 lg:grid-cols-[420px_1fr]">
      {/* ===== Left — Welcome panel ===== */}
      <div className="relative bg-gradient-to-b from-[#0a1628] to-[#0d1b30] text-white px-10 py-12 flex flex-col overflow-hidden">
        {/* subtle glow */}
        <div className="absolute -top-24 -left-24 w-96 h-96 bg-brand-600/20 rounded-full blur-3xl" />
        <div className="absolute bottom-0 right-0 w-96 h-96 bg-brand-500/10 rounded-full blur-3xl" />

        <div className="relative flex items-center gap-3 mb-16">
          <img src="/luncore-mark.png" alt="LunCore" className="w-10 h-10 object-contain" />
          <div className="leading-tight">
            <div className="font-extrabold text-lg tracking-tight">LunCore</div>
            <div className="text-[10px] text-navy-600 tracking-[0.18em] font-semibold text-slate-400">CORE BANKING</div>
          </div>
        </div>

        <div className="relative mb-10">
          <h1 className="text-3xl font-bold mb-3 tracking-tight">Welcome Back</h1>
          <p className="text-slate-300 text-sm leading-relaxed max-w-[280px]">
            Sign in to access your dashboard and manage banking operations seamlessly.
          </p>
        </div>

        {/* Lock hero */}
        <div className="relative flex items-center justify-center py-10">
          <div className="relative">
            <div className="absolute inset-0 bg-brand-500/40 blur-2xl rounded-full" />
            <svg width="140" height="140" viewBox="0 0 140 140" className="relative">
              <defs>
                <linearGradient id="shieldGrad" x1="0" y1="0" x2="1" y2="1">
                  <stop offset="0%" stopColor="#5b84f0" />
                  <stop offset="100%" stopColor="#1B4FD8" />
                </linearGradient>
              </defs>
              <path d="M70 8 L120 26 V64 C120 96 100 118 70 132 C40 118 20 96 20 64 V26 Z"
                fill="url(#shieldGrad)" opacity="0.9" />
              <rect x="52" y="62" width="36" height="30" rx="4" fill="#0a1628" />
              <path d="M58 62 V50 a12 12 0 0124 0 V62" stroke="#0a1628" strokeWidth="6" fill="none" />
              <circle cx="70" cy="76" r="4" fill="#5b84f0" />
            </svg>
          </div>
        </div>

        <div className="relative mt-auto space-y-5 pt-6">
          <FeatureRow title="Bank-Grade Security" desc="Your data is protected with advanced encryption." />
          <FeatureRow title="Reliable & Available" desc="High availability ensures your operations never stop." />
          <FeatureRow title="Real-time Performance" desc="Process transactions in real time across all channels." />
        </div>
      </div>

      {/* ===== Right — Sign in form ===== */}
      <div className="flex items-center justify-center px-6 py-12 bg-white">
        <div className="w-full max-w-sm">
          <h2 className="text-2xl font-bold mb-1">Sign In</h2>
          <p className="text-sm text-slate-500 mb-6">Staff sign-in only — choose your role</p>

          <div className="grid grid-cols-3 gap-2 mb-7">
            <TypeTab
              active={accountType === 'executive'}
              label={DEMO_CREDENTIALS.executive.label}
              icon={<ExecutiveIcon />}
              onClick={() => useDemoCreds('executive')}
            />
            <TypeTab
              active={accountType === 'head_of_operations'}
              label={DEMO_CREDENTIALS.head_of_operations.label}
              icon={<HeadOpsIcon />}
              onClick={() => useDemoCreds('head_of_operations')}
            />
            <TypeTab
              active={accountType === 'branch_manager'}
              label={DEMO_CREDENTIALS.branch_manager.label}
              icon={<BranchManagerIcon />}
              onClick={() => useDemoCreds('branch_manager')}
            />
            <TypeTab
              active={accountType === 'second_signatory'}
              label={DEMO_CREDENTIALS.second_signatory.label}
              icon={<SecondSignatoryIcon />}
              onClick={() => useDemoCreds('second_signatory')}
            />
            <TypeTab
              active={accountType === 'teller'}
              label={DEMO_CREDENTIALS.teller.label}
              icon={<TellerIcon />}
              onClick={() => useDemoCreds('teller')}
            />
            <TypeTab
              active={accountType === 'staff'}
              label={DEMO_CREDENTIALS.staff.label}
              icon={<StaffIcon />}
              onClick={() => useDemoCreds('staff')}
            />
          </div>

          <form onSubmit={handleSubmit} className="space-y-4">
            <div>
              <label className="block text-sm font-semibold mb-1.5">Username</label>
              <div className="relative">
                <span className="absolute left-3 top-1/2 -translate-y-1/2 text-slate-400">
                  <UserGlyph />
                </span>
                <input
                  type="text"
                  value={username}
                  onChange={(e) => setUsername(e.target.value)}
                  placeholder="Enter your username"
                  className="w-full pl-10 pr-3 py-2.5 border border-border rounded-lg text-sm focus:outline-none focus:ring-2 focus:ring-brand-500/30 focus:border-brand-500"
                  required
                />
              </div>
            </div>

            <div>
              <label className="block text-sm font-semibold mb-1.5">Password</label>
              <div className="relative">
                <span className="absolute left-3 top-1/2 -translate-y-1/2 text-slate-400">
                  <LockGlyph />
                </span>
                <input
                  type={showPassword ? 'text' : 'password'}
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  placeholder="Enter your password"
                  className="w-full pl-10 pr-10 py-2.5 border border-border rounded-lg text-sm focus:outline-none focus:ring-2 focus:ring-brand-500/30 focus:border-brand-500"
                  required
                />
                <button
                  type="button"
                  onClick={() => setShowPassword((s) => !s)}
                  className="absolute right-3 top-1/2 -translate-y-1/2 text-slate-400 hover:text-slate-600"
                >
                  <EyeGlyph off={!showPassword} />
                </button>
              </div>
            </div>

            <div className="flex items-center justify-between text-sm pt-1">
              <label className="flex items-center gap-2 text-slate-600 cursor-pointer">
                <input
                  type="checkbox"
                  checked={remember}
                  onChange={(e) => setRemember(e.target.checked)}
                  className="rounded border-border"
                />
                Remember me
              </label>
              <a href="#" className="text-brand-600 font-medium hover:underline">Forgot password?</a>
            </div>

            {error && (
              <div className="bg-danger-bg text-danger text-sm rounded-lg px-3.5 py-2.5 border border-red-100">
                {error}
              </div>
            )}

            <button
              type="submit"
              disabled={loading}
              className="w-full bg-brand-600 hover:bg-brand-500 disabled:opacity-60 text-white font-semibold py-3 rounded-lg flex items-center justify-center gap-2 transition-colors"
            >
              {loading ? 'Signing in…' : 'Sign In'}
              {!loading && <ArrowGlyph />}
            </button>
          </form>

          <div className="text-center text-xs text-slate-400 my-5">or continue with</div>

          <button className="w-full border border-border rounded-lg py-2.5 flex items-center justify-center gap-2 text-sm font-medium text-slate-700 hover:bg-surface">
            <ShieldGlyph /> Single Sign-On (SSO)
          </button>

          <div className="text-center text-xs text-slate-500 mt-6">
            Need help? <a href="#" className="text-brand-600 font-medium">Contact Support</a>
          </div>

          <div className="mt-8 text-center text-[11px] text-slate-400 bg-surface rounded-lg py-2.5 px-3">
            Demo credentials auto-filled — click a tab above, then Sign In.
          </div>
        </div>
      </div>
    </div>
  );
}

function FeatureRow({ title, desc }: { title: string; desc: string }) {
  return (
    <div className="flex gap-3">
      <div className="w-8 h-8 rounded-lg bg-white/10 flex items-center justify-center flex-shrink-0 mt-0.5">
        <ShieldGlyph small />
      </div>
      <div>
        <div className="text-sm font-semibold text-white">{title}</div>
        <div className="text-xs text-slate-400 leading-relaxed">{desc}</div>
      </div>
    </div>
  );
}

function TypeTab({ active, label, icon, onClick }: { active: boolean; label: string; icon: React.ReactNode; onClick: () => void }) {
  return (
    <button
      type="button"
      onClick={onClick}
      className={`flex flex-col items-center gap-1.5 py-3 rounded-lg border text-xs font-semibold transition-colors ${
        active
          ? 'bg-brand-600 border-brand-600 text-white'
          : 'border-border text-slate-500 hover:bg-surface'
      }`}
    >
      {icon}
      {label}
    </button>
  );
}

// ── Inline glyphs (no icon library dependency) ──────────────────────────────
function ExecutiveIcon() {
  return <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2"><path d="M12 2l8 4v6c0 5-3.5 8-8 10-4.5-2-8-5-8-10V6l8-4z"/></svg>;
}
function HeadOpsIcon() {
  return <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2"><rect x="4" y="10" width="16" height="10" rx="1"/><path d="M9 21V13h6v8"/><path d="M4 10L12 3l8 7"/></svg>;
}
function BranchManagerIcon() {
  return <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2"><rect x="3" y="7" width="18" height="13" rx="2"/><path d="M8 7V5a2 2 0 012-2h4a2 2 0 012 2v2"/></svg>;
}
function SecondSignatoryIcon() {
  return <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2"><path d="M4 20l4-1 10-10a1.5 1.5 0 00-3-3L5 16l-1 4z"/><path d="M3 21h6"/></svg>;
}
function TellerIcon() {
  return <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2"><rect x="2" y="13" width="20" height="8" rx="1"/><path d="M5 13V9a2 2 0 012-2h10a2 2 0 012 2v4"/><circle cx="12" cy="6" r="2"/></svg>;
}
function StaffIcon() {
  return <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2"><circle cx="12" cy="8" r="4"/><path d="M4 21v-1a6 6 0 0112 0v1"/></svg>;
}
function UserGlyph() {
  return <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2"><circle cx="12" cy="8" r="4"/><path d="M4 21v-1a6 6 0 0112 0v1"/></svg>;
}
function LockGlyph() {
  return <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2"><rect x="4" y="10" width="16" height="10" rx="2"/><path d="M8 10V7a4 4 0 018 0v3"/></svg>;
}
function EyeGlyph({ off }: { off: boolean }) {
  if (off) return <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2"><path d="M17.94 17.94A10.94 10.94 0 0112 20c-7 0-10-8-10-8a18.6 18.6 0 015.06-5.94M9.9 4.24A9.12 9.12 0 0112 4c7 0 10 8 10 8a18.5 18.5 0 01-2.16 3.19"/><path d="M14.12 14.12a3 3 0 11-4.24-4.24M1 1l22 22"/></svg>;
  return <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2"><path d="M1 12s4-8 11-8 11 8 11 8-4 8-11 8-11-8-11-8z"/><circle cx="12" cy="12" r="3"/></svg>;
}
function ArrowGlyph() {
  return <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.5"><path d="M5 12h14M13 6l6 6-6 6"/></svg>;
}
function ShieldGlyph({ small }: { small?: boolean }) {
  const s = small ? 14 : 16;
  return <svg width={s} height={s} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2"><path d="M12 2l8 4v6c0 5-3.5 8-8 10-4.5-2-8-5-8-10V6l8-4z"/><path d="M9 12l2 2 4-4"/></svg>;
}
