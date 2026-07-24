import type { ReactNode } from 'react';
import { IconCheck, IconClock, IconX, IconFlag } from './icons';

type Tone = 'success' | 'warning' | 'info' | 'danger' | 'neutral';

const TONE_STYLES: Record<Tone, string> = {
  success: 'bg-success-bg text-success',
  warning: 'bg-warning-bg text-warning',
  info: 'bg-info-bg text-info',
  danger: 'bg-danger-bg text-danger',
  neutral: 'bg-slate-100 text-slate-500',
};

const TONE_ICONS: Record<Tone, ReactNode> = {
  success: <IconCheck size={10} />,
  warning: <IconClock size={10} />,
  info: <IconClock size={10} />,
  danger: <IconX size={10} />,
  neutral: <IconFlag size={10} />,
};

// Every status string the app renders anywhere (accounts, customers, KYC,
// transactions, payments, approvals, reconciliation) maps to one of five
// tones. Color never carries meaning alone — the text label and a small
// icon travel with it, so the signal survives for colorblind users too.
const STATUS_TONE: Record<string, Tone> = {
  SETTLED: 'success',
  ACTIVE: 'success',
  VERIFIED: 'success',
  PASSED: 'success',
  APPROVED: 'success',
  PENDING: 'warning',
  PENDING_REVIEW: 'warning',
  UNDER_ASSESSMENT: 'warning',
  PENDING_APPROVAL: 'warning',
  DRAFT: 'warning',
  FLAGGED: 'warning',
  PROCESSING: 'info',
  INSTRUCTED: 'info',
  RUNNING: 'info',
  FROZEN: 'warning',
  FAILED: 'danger',
  REJECTED: 'danger',
  DECLINED: 'danger',
  CLOSED: 'neutral',
  REVERSED: 'neutral',
};

export default function StatusPill({ status }: { status: string }) {
  const key = status.toUpperCase();
  const tone = STATUS_TONE[key] ?? 'neutral';
  return (
    <span
      className={`inline-flex items-center gap-1.5 text-[11px] font-bold px-2.5 py-1 rounded-full uppercase tracking-wide ${TONE_STYLES[tone]}`}
    >
      {TONE_ICONS[tone]}
      {status}
    </span>
  );
}
