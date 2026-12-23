import { posRequest } from './posCatalog';

export interface POSMember {
  id: string;
  name: string;
  phone: string;
  billingAccountId: string;
}

export interface POSMemberType {
  id: string;
  code?: string;
  name: string;
  active: boolean;
}

export interface POSSaleItem {
  productId: string;
  productName: string;
  sku: string;
  quantity: number;
  unitPriceSatang: number;
  unitCostSatang: number;
  lineTotalSatang: number;
  note?: string;
  stockTracked?: boolean;
}

export interface POSSale {
  id: string;
  billingAccountId?: string;
  buyerName: string;
  status: 'open' | 'paid' | 'void';
  paymentId?: string;
  createdAt: string;
  createdByName: string;
  subtotalSatang: number;
  discountType: 'amount' | 'percent';
  discountRateBps: number;
  discountSatang: number;
  netBeforeVatSatang: number;
  vatRateBps: number;
  vatSatang: number;
  pricesIncludeTax: boolean;
  totalSatang: number;
  items: POSSaleItem[];
  paymentMethod?: 'cash' | 'promptpay';
  cashReceivedSatang?: number;
  changeSatang?: number;
  referenceNumber?: string;
  stockLocation: 'primary' | 'secondary';
  splitMode?: 'none' | 'equal';
  splitCount?: number;
}

export interface POSSettingsRecord {
  promptPayType: string;
  promptPayId: string;
  promptPayReceiverName: string;
  receiptHeader: string;
  receiptFooter: string;
  logoData?: string;
  navbarTitle: string;
  navbarIconData?: string;
  customerDisplayTitle: string;
  customerDisplayHighlight: string;
  customerDisplaySubtitle: string;
  customerDisplayCardText: string;
  customerDisplayCtaText: string;
  defaultLowStock: number;
  theme: 'light' | 'dark';
  language: 'th' | 'en';
  taxRatePercent: number;
  pricesIncludeTax: boolean;
  inheritBookingPromptPay: boolean;
  paymentQrImage?: string;
  storeTaxId: string;
  storePhone: string;
  storeEmail: string;
  storeAddress: string;
  effectivePromptPayType?: string;
  effectivePromptPayReceiverName?: string;
  effectivePromptPayIdMasked?: string;
  effectivePromptPaySource?: string;
  effectivePromptPayAvailable?: boolean;
  secondaryStockEnabled: boolean;
  primaryStockName: string;
  secondaryStockName: string;
  saleStockLocation: 'primary' | 'secondary';
}

export interface POSBillingSummary {
  paymentId?: string;
  billingAccountId: string;
  memberId: string;
  displayName: string;
  matchTotalSatang: number;
  posTotalSatang: number;
  totalSatang: number;
  promptPayPayload?: string;
  receiverName?: string;
  lines?: POSBillingLine[];
  calculatedAt?: string;
  detailVersion?: string;
}

export interface POSBillingLine {
  sourceType: 'match' | 'pos';
  sourceId: string;
  label: string;
  amountSatang: number;
  snapshot?: Record<string, any>;
}

export interface POSReceivable {
  billingAccountId: string;
  memberId: string;
  displayName: string;
  memberName?: string;
  matchDisplayName?: string;
  searchAliases?: string[];
  phone?: string;
  matchTotalSatang: number;
  posTotalSatang: number;
  totalSatang: number;
  lineCount: number;
  lines: POSBillingLine[];
  calculatedAt: string;
  summaryOnly?: boolean;
  detailVersion?: string;
}

export interface POSPaymentHistory {
  paymentId: string;
  billingAccountId?: string;
  memberId?: string;
  displayName: string;
  originSystem: 'match' | 'pos';
  method: 'cash' | 'promptpay';
  amountSatang: number;
  matchTotalSatang: number;
  posTotalSatang: number;
  cashReceivedSatang?: number;
  changeSatang?: number;
  referenceNumber?: string;
  receivedByType: string;
  receivedByName: string;
  createdAt: string;
  status: 'paid' | 'void';
  canCancel: boolean;
  voidedAt?: string;
  voidedBy?: string;
  lines: POSBillingLine[];
}

export interface POSPaymentHistoryPage {
  items: POSPaymentHistory[];
  page: number;
  pageSize: number;
  total: number;
  totalPages: number;
}

export function listPOSMembers(search = '') {
  return posRequest<{ items: POSMember[] }>(`/api/admin/pos/members?search=${encodeURIComponent(search)}`).then((result) => result.items);
}

export function listPOSMemberTypes() {
  return posRequest<{ items: POSMemberType[] }>('/api/admin/pos/member-types').then((result) => result.items);
}

export function createPOSMember(input: { name: string; phone: string; memberTypeId: string }) {
  return posRequest<POSMember & { memberTypeId: string }>('/api/admin/pos/members', {
    method: 'POST',
    body: JSON.stringify(input),
  });
}

export function listPOSSales(status = 'all', signal?: AbortSignal) {
  return posRequest<{ items: POSSale[]; total: number }>(`/api/admin/pos/sales?status=${encodeURIComponent(status)}`, { signal }).then((result) => result.items);
}

export function getPOSHeldSale(id: string) {
  return posRequest<POSSale>(`/api/admin/pos/sales/${encodeURIComponent(id)}`);
}

export function createPOSSale(input: {
  requestId: string;
  action: 'hold' | 'pay';
  buyerType: 'member' | 'anonymous';
  buyerId?: string;
  buyerIds?: string[];
  splitMode?: 'none' | 'equal';
  method?: 'cash' | 'promptpay';
  discountType: 'amount' | 'percent';
  discountAmountSatang: number;
  discountRateBps: number;
  expectedTotalSatang: number;
  cashReceivedSatang?: number;
  referenceNumber?: string;
  replaceSaleIds?: string[];
  items: Array<{ productId: string; quantity: number; note?: string }>;
}, signal?: AbortSignal) {
  return posRequest<{ saleId: string; status: string; totalSatang: number; paymentId?: string; billingAccountId?: string; sale?: POSSale; affectedAccountIds?: string[]; stockBalances?: { id: string; primaryStock: number; secondaryStock: number }[] }>('/api/admin/pos/sales', {
    method: 'POST',
    body: JSON.stringify(input),
    signal,
  });
}

export function voidPOSSale(id: string, note = '') {
  return posRequest<unknown>(`/api/admin/pos/sales/${encodeURIComponent(id)}/void`, { method: 'POST', body: JSON.stringify({ note }) });
}

export function voidPOSPayment(id: string, note = '') {
  return posRequest<{ status: string; paymentId: string; saleIds: string[] }>(`/api/admin/pos/payments/${encodeURIComponent(id)}/void`, { method: 'POST', body: JSON.stringify({ note }) });
}

export function getPOSBillingSummary(accountId: string, includeQR = true) {
  return posRequest<POSBillingSummary>(`/api/admin/pos/billing-summary?accountId=${encodeURIComponent(accountId)}${includeQR ? '' : '&qr=0'}`);
}

export function getPOSAffectedReceivables(accountIds: string[]) {
  const params = new URLSearchParams();
  for (const id of accountIds) params.append('accountId', id);
  return posRequest<{ items: POSBillingSummary[] }>(`/api/admin/pos/receivables/affected?${params}`).then(result => result.items);
}

export function listPOSReceivables(search = '') {
  return posRequest<{ items: POSReceivable[] }>(`/api/admin/pos/receivables?page=1&pageSize=100&search=${encodeURIComponent(search)}`).then((result) => result.items);
}

export function listPOSReceivablesPage(page = 1, pageSize = 20, search = '', signal?: AbortSignal) {
  const params = new URLSearchParams({ page: String(page), pageSize: String(pageSize), search, view: 'summary' });
  return posRequest<{ items: POSReceivable[]; page: number; pageSize: number; total: number; totalPages: number }>(`/api/admin/pos/receivables?${params}`, { signal });
}

export function listPOSPaymentHistory() {
  return posRequest<{ items: POSPaymentHistory[] }>('/api/admin/pos/payment-history?page=1&pageSize=20').then((result) => result.items);
}

export function listPOSPaymentHistoryPage(params: {
  page: number;
  pageSize: number;
  search?: string;
  status?: 'all' | 'completed' | 'refunded';
  method?: 'all' | 'cash' | 'promptpay';
  signal?: AbortSignal;
}) {
  const query = new URLSearchParams({
    page: String(params.page),
    pageSize: String(params.pageSize),
  });
  if (params.search?.trim()) query.set('search', params.search.trim());
  if (params.status && params.status !== 'all') query.set('status', params.status);
  if (params.method && params.method !== 'all') query.set('method', params.method);
  return posRequest<POSPaymentHistoryPage>(`/api/admin/pos/payment-history?${query.toString()}`, { signal: params.signal });
}

export function settlePOSAccount(input: { billingAccountId: string; method: 'cash' | 'promptpay'; expectedTotalSatang: number; cashReceivedSatang?: number; referenceNumber?: string; discountType?: 'amount' | 'percent'; discountAmountSatang?: number; discountRateBps?: number; requestId?: string; expectedSources?: { sourceType: string; sourceId: string; amountSatang: number }[] }) {
  return posRequest<{ status: string; summary: POSBillingSummary }>('/api/admin/pos/settlements', { method: 'POST', body: JSON.stringify(input) });
}

export function settlePOSBatch(items: Parameters<typeof settlePOSAccount>[0][]) {
  return posRequest<{ items: { billingAccountId: string; summary?: POSBillingSummary; error?: string; retryable?: boolean }[] }>('/api/admin/pos/settlements/batch', { method: 'POST', body: JSON.stringify({ items }) });
}

export function getPOSSettings() {
  return posRequest<POSSettingsRecord>('/api/admin/pos/settings');
}

export function savePOSSettings(input: Partial<POSSettingsRecord>) {
  return posRequest<unknown>('/api/admin/pos/settings', { method: 'PUT', body: JSON.stringify(input) });
}

export function getPOSPaymentQR(amountSatang: number, signal?: AbortSignal) {
  return posRequest<{ promptPayPayload: string; receiverName: string; amountSatang: number; source: string; fallbackImage?: string }>(`/api/admin/pos/qr?amountSatang=${amountSatang}`, { signal });
}
