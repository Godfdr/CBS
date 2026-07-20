export function formatNaira(kobo: number): string {
  const naira = kobo / 100;
  return `₦${naira.toLocaleString('en-NG', { minimumFractionDigits: 2, maximumFractionDigits: 2 })}`;
}

export function formatCompactNaira(kobo: number): string {
  const naira = kobo / 100;
  if (Math.abs(naira) >= 1_000_000) {
    return `₦${(naira / 1_000_000).toFixed(1)}M`;
  }
  if (Math.abs(naira) >= 1_000) {
    return `₦${(naira / 1_000).toFixed(1)}K`;
  }
  return `₦${naira.toFixed(2)}`;
}

export function formatTime(iso: string): string {
  return new Date(iso).toLocaleTimeString('en-NG', {
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
    hour12: false,
  });
}

export function formatDate(iso: string): string {
  return new Date(iso).toLocaleDateString('en-NG', {
    year: 'numeric',
    month: 'short',
    day: 'numeric',
  });
}

export function formatDateTime(iso: string): string {
  return `${formatDate(iso)} · ${formatTime(iso)}`;
}

export function initials(name: string): string {
  return name
    .split(' ')
    .filter(Boolean)
    .slice(0, 2)
    .map((w) => w[0]?.toUpperCase())
    .join('');
}

export function customerDisplayName(c: { customer_type: string; first_name?: string; last_name?: string; company_name?: string }): string {
  if (c.customer_type === 'CORPORATE') return c.company_name ?? 'Unknown Business';
  return `${c.first_name ?? ''} ${c.last_name ?? ''}`.trim() || 'Unknown Customer';
}

export function generateIdempotencyKey(prefix: string): string {
  return `${prefix}-${Date.now()}-${Math.random().toString(36).slice(2, 10)}`;
}

export function maskAccountNumber(accountNumber: string): string {
  if (accountNumber.length < 4) return accountNumber;
  return `···${accountNumber.slice(-4)}`;
}
