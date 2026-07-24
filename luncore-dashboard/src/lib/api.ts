// API client for the LunCore CBS backend.
// All requests go through Vite's dev proxy (/api, /auth) to localhost:8000,
// which avoids CORS entirely during local development.

const TOKEN_KEY = 'luncore_token';

export function getToken(): string | null {
  return localStorage.getItem(TOKEN_KEY);
}

export function setToken(token: string): void {
  localStorage.setItem(TOKEN_KEY, token);
}

export function clearToken(): void {
  localStorage.removeItem(TOKEN_KEY);
}

export class ApiError extends Error {
  status: number;
  code: string;

  constructor(status: number, code: string, message: string) {
    super(message);
    this.status = status;
    this.code = code;
    this.name = 'ApiError';
  }
}

interface RequestOptions {
  method?: 'GET' | 'POST' | 'PATCH' | 'DELETE';
  body?: unknown;
  idempotencyKey?: string;
  skipAuth?: boolean;
}

async function request<T>(path: string, opts: RequestOptions = {}): Promise<T> {
  const headers: Record<string, string> = {
    'Content-Type': 'application/json',
  };

  if (!opts.skipAuth) {
    const token = getToken();
    if (token) headers['Authorization'] = `Bearer ${token}`;
  }

  if (opts.idempotencyKey) {
    headers['X-Idempotency-Key'] = opts.idempotencyKey;
  }

  const res = await fetch(path, {
    method: opts.method ?? 'GET',
    headers,
    body: opts.body ? JSON.stringify(opts.body) : undefined,
  });

  if (res.status === 401) {
    clearToken();
    window.location.href = '/login';
    throw new ApiError(401, 'unauthorized', 'Session expired — please sign in again');
  }

  const contentType = res.headers.get('content-type') ?? '';
  const data = contentType.includes('application/json') ? await res.json() : null;

  if (!res.ok) {
    throw new ApiError(
      res.status,
      data?.error ?? 'unknown_error',
      data?.message ?? `Request failed with status ${res.status}`
    );
  }

  return data as T;
}

// ── Auth ──────────────────────────────────────────────────────────────────

export interface TokenResponse {
  access_token: string;
  token_type: string;
  expires_at: string;
  role: string;
}

export function login(clientId: string, clientSecret: string) {
  return request<TokenResponse>('/auth/token', {
    method: 'POST',
    skipAuth: true,
    body: { client_id: clientId, client_secret: clientSecret },
  });
}

// ── Health ────────────────────────────────────────────────────────────────

export interface HealthResponse {
  status: string;
  services: Record<string, string>;
  timestamp: string;
  version: string;
}

export function getHealth() {
  return request<HealthResponse>('/health', { skipAuth: true });
}

// ── Customers ─────────────────────────────────────────────────────────────

export interface Customer {
  id: string;
  cif_number: string;
  customer_type: 'INDIVIDUAL' | 'CORPORATE';
  first_name?: string;
  last_name?: string;
  company_name?: string;
  kyc_status: string;
  kyc_tier: number;
  status: string;
  risk_rating: string;
  created_at: string;
}

export function listCustomers(limit = 20, offset = 0) {
  return request<{ data: Customer[]; total: number }>(
    `/api/v1/customers?limit=${limit}&offset=${offset}`
  );
}

export function getCustomer(id: string) {
  return request<Customer>(`/api/v1/customers/${id}`);
}

export function createCustomer(payload: Record<string, unknown>, idempotencyKey: string) {
  return request<{ id: string; cif_number: string }>('/api/v1/customers', {
    method: 'POST',
    body: payload,
    idempotencyKey,
  });
}

export function listCustomerAccounts(customerId: string) {
  return request<{ data: Account[] }>(`/api/v1/customers/${customerId}/accounts`);
}

// ── Accounts ──────────────────────────────────────────────────────────────

export interface Account {
  id: string;
  account_number: string;
  customer_id: string;
  product_id: string;
  account_type: string;
  currency: string;
  status: string;
  daily_debit_limit?: number;
  single_txn_limit?: number;
  balance_floor: number;
  balance_ceiling?: number;
  opened_at: string;
}

export interface Balance {
  account_id: string;
  account_number: string;
  currency: string;
  balance_kobo: number;
  natural_balance_kobo: number;
  entry_count: number;
  last_entry_at: string | null;
}

export function listAccounts(limit = 20, offset = 0) {
  return request<{ data: Account[]; total: number }>(
    `/api/v1/accounts?limit=${limit}&offset=${offset}`
  );
}

export function getAccount(id: string) {
  return request<Account>(`/api/v1/accounts/${id}`);
}

export function getBalance(id: string) {
  return request<Balance>(`/api/v1/accounts/${id}/balance`);
}

export function openAccount(payload: Record<string, unknown>, idempotencyKey: string) {
  return request<{ id: string; account_number: string }>('/api/v1/accounts', {
    method: 'POST',
    body: payload,
    idempotencyKey,
  });
}

export interface LedgerEntry {
  id: string;
  transaction_id: string;
  account_id: string;
  direction: 'DEBIT' | 'CREDIT';
  amount_kobo: number;
  currency: string;
  value_date: string;
  posting_date: string;
  status: string;
  description?: string;
  reference?: string;
}

export function listAccountEntries(accountId: string) {
  return request<{ data: LedgerEntry[] }>(`/api/v1/accounts/${accountId}/entries`);
}

// ── Products ──────────────────────────────────────────────────────────────

export interface Product {
  id: string;
  product_code: string;
  product_name: string;
  product_type: string;
  currency: string;
  min_kyc_tier: number;
  status: string;
}

export interface InterestRule {
  id: string;
  rule_name: string;
  rate_type: string;
  annual_rate_bps: number;
  calculation_method: string;
  accrual_frequency: string;
  applies_to: string;
}

export interface FeeRule {
  id: string;
  fee_name: string;
  fee_code: string;
  fee_type: string;
  trigger_event: string;
  amount_kobo?: number;
  rate_bps?: number;
}

export function listProducts() {
  return request<{ data: Product[] }>('/api/v1/products');
}

export function getProduct(id: string) {
  return request<Product>(`/api/v1/products/${id}`);
}

export function listInterestRules(productId: string) {
  return request<{ data: InterestRule[] }>(`/api/v1/products/${productId}/interest-rules`);
}

export function listFeeRules(productId: string) {
  return request<{ data: FeeRule[] }>(`/api/v1/products/${productId}/fee-rules`);
}

// ── Reconciliation ────────────────────────────────────────────────────────

export interface ReconciliationRun {
  id: string;
  run_type: string;
  status: string;
  total_debits_kobo?: number;
  total_credits_kobo?: number;
  difference_kobo?: number;
  started_at: string;
  completed_at?: string;
  duration_ms?: number;
  notes?: string;
}

export function listReconciliationRuns(type?: string) {
  const params = type ? `?type=${type}` : '';
  return request<{ data: ReconciliationRun[] }>(`/api/v1/reconciliation/runs${params}`);
}

export function getReconciliationSummary() {
  return request<Record<string, ReconciliationRun>>('/api/v1/reconciliation/summary');
}

// ── Ledger ────────────────────────────────────────────────────────────────

export interface TrialBalance {
  total_debits_kobo: number;
  total_credits_kobo: number;
  difference_kobo: number;
  is_balanced: boolean;
  total_entries: number;
  last_entry_at: string | null;
}

export function getTrialBalance() {
  return request<TrialBalance>('/api/v1/ledger/trial-balance');
}

// ── Transactions ──────────────────────────────────────────────────────────

export interface Transaction {
  id: string;
  idempotency_key: string;
  type: string;
  channel: string;
  amount_kobo: number;
  amount_naira: number;
  currency: string;
  debit_account_id: string;
  credit_account_id: string;
  status: string;
  narration?: string;
  reference?: string;
  failure_reason?: string;
  initiated_at: string;
  settled_at?: string;
  failed_at?: string;
  version: number;
}

export function getTransaction(id: string) {
  return request<Transaction>(`/api/v1/transactions/${id}`);
}

export function getAccountTransactions(accountId: string, limit = 20, offset = 0) {
  return request<{ data: Transaction[]; total: number }>(
    `/api/v1/accounts/${accountId}/transactions?limit=${limit}&offset=${offset}`
  );
}

export interface TransferPayload {
  debit_account_id: string;
  credit_account_id: string;
  amount_naira: number;
  currency?: string;
  narration?: string;
  reference?: string;
}

export function transfer(payload: TransferPayload, idempotencyKey: string) {
  return request<{
    transaction_id: string;
    status: string;
    amount_kobo: number;
    amount_naira: number;
    settled_at: string;
  }>('/api/v1/transactions/transfer', {
    method: 'POST',
    body: payload,
    idempotencyKey,
  });
}

export function deposit(
  payload: { credit_account_id: string; amount_naira: number; currency?: string; narration?: string },
  idempotencyKey: string
) {
  return request('/api/v1/transactions/deposit', {
    method: 'POST',
    body: payload,
    idempotencyKey,
  });
}

export function withdrawal(
  payload: { debit_account_id: string; amount_naira: number; currency?: string; narration?: string },
  idempotencyKey: string
) {
  return request('/api/v1/transactions/withdrawal', {
    method: 'POST',
    body: payload,
    idempotencyKey,
  });
}

// ── Payments ──────────────────────────────────────────────────────────────

export interface Payment {
  id: string;
  payment_reference: string;
  settlement_reference?: string;
  direction: 'OUTBOUND' | 'INBOUND';
  rail_type: string;
  amount_kobo: number;
  amount_naira: number;
  currency: string;
  customer_account_id: string;
  suspense_account_id: string;
  counterparty_account_number: string;
  counterparty_bank_code: string;
  counterparty_bank_name: string;
  counterparty_name?: string;
  status: string;
  failure_reason?: string;
  instructed_at: string;
  processing_at?: string;
  settled_at?: string;
  failed_at?: string;
  version: number;
}

export function listPayments(direction?: string, status?: string) {
  const params = new URLSearchParams();
  if (direction) params.set('direction', direction);
  if (status) params.set('status', status);
  return request<{ data: Payment[]; total: number }>(`/api/v1/payments?${params}`);
}

export function getPayment(id: string) {
  return request<Payment>(`/api/v1/payments/${id}`);
}

export interface SendPaymentPayload {
  customer_account_id: string;
  amount_naira: number;
  currency?: string;
  counterparty_account_number: string;
  counterparty_bank_code: string;
  counterparty_bank_name: string;
  counterparty_name?: string;
  narration?: string;
}

export function sendPayment(payload: SendPaymentPayload, idempotencyKey: string) {
  return request<{
    payment_id: string;
    payment_reference: string;
    status: string;
    settlement_reference: string;
    amount_naira: number;
  }>('/api/v1/payments/send', {
    method: 'POST',
    body: payload,
    idempotencyKey,
  });
}

// ── Approvals — maker-checker queue ─────────────────────────────────────────

export interface PendingApproval {
  id: string;
  transaction_type: 'TRANSFER' | 'DEPOSIT' | 'WITHDRAWAL' | 'SEND_PAYMENT' | 'RECEIVE_PAYMENT';
  amount_kobo: number;
  currency: string;
  initiated_by: string;
  initiator_role: string;
  branch_id?: string;
  narration?: string;
  reference?: string;
  required_approvals: 1 | 2;
  status: 'PENDING' | 'APPROVED' | 'REJECTED' | 'FAILED';
  resulting_transaction_id?: string;
  failure_reason?: string;
  created_at: string;
  decided_at?: string;
}

export interface ApprovalSignoff {
  id: string;
  approval_id: string;
  approver_id: string;
  approver_role: string;
  decision: 'APPROVE' | 'REJECT';
  comment?: string;
  decided_at: string;
}

export function listApprovals(limit = 50, offset = 0) {
  return request<{ data: PendingApproval[]; total: number; limit: number; offset: number }>(
    `/api/v1/approvals?limit=${limit}&offset=${offset}`
  );
}

export function getApproval(id: string) {
  return request<{ approval: PendingApproval; signoffs: ApprovalSignoff[] }>(`/api/v1/approvals/${id}`);
}

export function approveRequest(id: string, comment?: string) {
  return request<PendingApproval>(`/api/v1/approvals/${id}/approve`, {
    method: 'POST',
    body: { comment: comment ?? '' },
  });
}

export function rejectRequest(id: string, comment?: string) {
  return request<PendingApproval>(`/api/v1/approvals/${id}/reject`, {
    method: 'POST',
    body: { comment: comment ?? '' },
  });
}

// ── Live ledger feed (WebSocket) ────────────────────────────────────────────

export interface LedgerFeedEntry {
  type: 'entry_settled';
  id: string;
  transaction_id: string;
  account_id: string;
  direction: 'DEBIT' | 'CREDIT';
  amount_kobo: number;
  currency: string;
  entry_code?: string;
  description?: string;
  settled_at: string;
}

// connectLedgerStream opens a WebSocket to the live ledger feed and invokes
// onEntry for every settled entry broadcast by the server. The auth token is
// passed as a query parameter because the browser WebSocket API cannot set
// an Authorization header on the handshake request. Returns a cleanup
// function that closes the connection.
export function connectLedgerStream(onEntry: (entry: LedgerFeedEntry) => void): () => void {
  const token = getToken();
  if (!token) return () => {};

  const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
  const url = `${protocol}//${window.location.host}/api/v1/ledger/stream?token=${encodeURIComponent(token)}`;

  let closed = false;
  let socket: WebSocket | null = null;
  let retryTimer: ReturnType<typeof setTimeout> | null = null;

  function connect() {
    if (closed) return;
    socket = new WebSocket(url);
    socket.onmessage = (event) => {
      try {
        const entry = JSON.parse(event.data) as LedgerFeedEntry;
        onEntry(entry);
      } catch {
        // ignore malformed frames (e.g. control pings surfaced as messages)
      }
    };
    socket.onclose = () => {
      if (!closed) retryTimer = setTimeout(connect, 3000);
    };
    socket.onerror = () => {
      socket?.close();
    };
  }

  connect();

  return () => {
    closed = true;
    if (retryTimer) clearTimeout(retryTimer);
    socket?.close();
  };
}
