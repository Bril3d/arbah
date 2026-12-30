import { apiRequest } from './api-client';
import type {
  AnalyticsCashFlowResponse,
  AnalyticsGranularity,
  AnalyticsInventoryResponse,
  AnalyticsOrdersResponse,
  AnalyticsOverviewResponse,
  AnalyticsProductsResponse,
  AnalyticsRecentActivityResponse,
  AnalyticsRevenueResponse,
} from './analytics-types';
import type {
  Category,
  CategoryTranslation,
  DeliveryIntegration,
  DeliveryProviderInfo,
  Discount,
  DomainChallenge,
  InventoryItem,
  InventoryMovement,
  MediaAsset,
  PickupBatch,
  ProviderLocality,
  MembershipSummary,
  Order,
  OrderStatusEvent,
  PageMeta,
  Payment,
  PaymentMethodConfig,
  PaymentTransaction,
  PresignedUpload,
  PreviewSessionCreated,
  Product,
  ProductMedia,
  ProductTranslation,
  ProductVariant,
  ReconciliationReport,
  SessionResponse,
  Shipment,
  ShippingMethod,
  ShippingZone,
  Store,
  StoreDomain,
  StoreLocaleSettings,
  StoreMember,
  StorePricingSettings,
  StoreThemeConfig,
  StoreThemesOverview,
  TaxRule,
  Tenant,
  ThemeConfigDocument,
  ThemeKey,
  User,
  UserStoreSummary,
} from './types';

export const adminApi = {
  // Auth
  session: () => apiRequest<SessionResponse>('/auth/session', { skipAuthRedirect: true }),
  me: () => apiRequest<{ user: User }>('/auth/me', { skipAuthRedirect: true }),
  listMyStores: () => apiRequest<{ stores: UserStoreSummary[] }>('/auth/stores'),
  login: (payload: { email: string; password: string }) =>
    apiRequest<{ user: User; csrf_token: string }>('/auth/login', {
      method: 'POST',
      body: payload,
      skipAuthRedirect: true,
    }),
  register: (payload: { email: string; name: string; password: string }) =>
    apiRequest<{ user: User }>('/auth/register', {
      method: 'POST',
      body: payload,
      skipAuthRedirect: true,
    }),
  logout: () => apiRequest<{ status: string }>('/auth/logout', { method: 'POST', skipAuthRedirect: true }),
  verifyEmail: (token: string) =>
    apiRequest<{ verified: boolean; user: User }>('/auth/email/verify', {
      method: 'POST',
      body: { token },
      skipAuthRedirect: true,
    }),
  resendVerification: (locale?: string) =>
    apiRequest<{ status: string; message: string }>('/auth/email/resend', {
      method: 'POST',
      body: locale ? { locale } : {},
      skipAuthRedirect: true,
    }),
  forgotPassword: (email: string, locale?: string) =>
    apiRequest<{ status: string; message: string }>('/auth/password/forgot', {
      method: 'POST',
      body: locale ? { email, locale } : { email },
      skipAuthRedirect: true,
    }),
  validatePasswordReset: (token: string) =>
    apiRequest<{ valid: boolean }>('/auth/password/validate', {
      method: 'POST',
      body: { token },
      skipAuthRedirect: true,
    }),
  resetPassword: (token: string, newPassword: string, locale?: string) =>
    apiRequest<{ status: string; message: string }>('/auth/password/reset', {
      method: 'POST',
      body: locale ? { token, new_password: newPassword, locale } : { token, new_password: newPassword },
      skipAuthRedirect: true,
    }),

  // Tenants & Stores
  listPlans: () =>
    apiRequest<{
      plans: Array<{
        id: 'starter' | 'growth' | 'pro' | 'business';
        name: string;
        description: string;
        currency_code: string;
        monthly_price_millimes: number;
        annual_price_millimes: number;
        sort_order: number;
      }>;
    }>('/plans'),
  createAdditionalStore: (payload: {
    store_name: string;
    business_type: string;
    phone: string;
    plan_id: string;
    billing_interval: 'monthly' | 'annual';
  }) =>
    apiRequest<{
      tenant: { id: string; name: string; slug: string; status: string };
      store: Store;
      subscription: { plan_id: string; billing_interval: string; status: string; business_type: string };
      redirect_path: string;
    }>('/onboarding/stores', {
      method: 'POST',
      body: payload,
    }),
  onboardTenant: (payload: {
    tenant_name: string;
    tenant_slug: string;
    store_name: string;
    store_slug: string;
    currency_code: string;
    time_zone: string;
  }) =>
    apiRequest<{ tenant: Tenant; store: Store; membership: MembershipSummary }>('/tenants', {
      method: 'POST',
      body: payload,
    }),
  listTenantStores: (tenantId: string) =>
    apiRequest<{ stores: Store[] }>(`/tenants/${encodeURIComponent(tenantId)}/stores`),
  createStoreInTenant: (
    tenantId: string,
    payload: { name: string; slug: string; currency_code: string; time_zone: string },
  ) =>
    apiRequest<{ store: Store }>(`/tenants/${encodeURIComponent(tenantId)}/stores`, {
      method: 'POST',
      body: payload,
    }),
  getStore: (storeId: string) =>
    apiRequest<{ store: Store }>(`/stores/${encodeURIComponent(storeId)}`, { storeId }),
  updateStore: (
    storeId: string,
    payload: { name?: string; slug?: string; currency_code?: string; time_zone?: string },
  ) =>
    apiRequest<{ store: Store }>(`/stores/${encodeURIComponent(storeId)}`, {
      method: 'PATCH',
      storeId,
      body: payload,
    }),
  getStoreLocaleSettings: (storeId: string) =>
    apiRequest<{ locale: StoreLocaleSettings }>(
      `/stores/${encodeURIComponent(storeId)}/settings/locale`,
      { storeId },
    ),
  updateStoreLocaleSettings: (storeId: string, payload: StoreLocaleSettings) =>
    apiRequest<{ locale: StoreLocaleSettings }>(
      `/stores/${encodeURIComponent(storeId)}/settings/locale`,
      {
        method: 'PATCH',
        storeId,
        body: payload,
      },
    ),
  getCategoryTranslations: (storeId: string, categoryId: string) =>
    apiRequest<{ translations: Record<string, CategoryTranslation> }>(
      `/categories/${encodeURIComponent(categoryId)}/translations`,
      { storeId },
    ),
  updateCategoryTranslations: (
    storeId: string,
    categoryId: string,
    translations: Record<string, CategoryTranslation>,
  ) =>
    apiRequest<{ translations: Record<string, CategoryTranslation> }>(
      `/categories/${encodeURIComponent(categoryId)}/translations`,
      { method: 'PATCH', storeId, body: { translations } },
    ),
  getProductTranslations: (storeId: string, productId: string) =>
    apiRequest<{ translations: Record<string, ProductTranslation> }>(
      `/products/${encodeURIComponent(productId)}/translations`,
      { storeId },
    ),
  updateProductTranslations: (
    storeId: string,
    productId: string,
    translations: Record<string, ProductTranslation>,
  ) =>
    apiRequest<{ translations: Record<string, ProductTranslation> }>(
      `/products/${encodeURIComponent(productId)}/translations`,
      { method: 'PATCH', storeId, body: { translations } },
    ),

  // Memberships
  listMembers: (storeId: string) =>
    apiRequest<{ members: StoreMember[] }>(`/stores/${encodeURIComponent(storeId)}/members`, { storeId }),
  addMember: (storeId: string, payload: { email: string; role: string }) =>
    apiRequest<{
      status: string;
      message: string;
      invitation: { id: string; email: string; role: string; expires_at: string };
      invite_token?: string;
    }>(`/stores/${encodeURIComponent(storeId)}/members`, {
      method: 'POST',
      storeId,
      body: payload,
    }),
  updateMemberRole: (storeId: string, userId: string, payload: { role: string }) =>
    apiRequest<{ member: StoreMember }>(
      `/stores/${encodeURIComponent(storeId)}/members/${encodeURIComponent(userId)}`,
      { method: 'PATCH', storeId, body: payload },
    ),
  removeMember: (storeId: string, userId: string) =>
    apiRequest<{ status: string }>(
      `/stores/${encodeURIComponent(storeId)}/members/${encodeURIComponent(userId)}`,
      { method: 'DELETE', storeId },
    ),

  // Domains
  listDomains: (storeId: string) =>
    apiRequest<{ domains: StoreDomain[] }>(`/stores/${encodeURIComponent(storeId)}/domains`, { storeId }),
  registerDomain: (storeId: string, domain: string) =>
    apiRequest<{ domain: StoreDomain; challenge: DomainChallenge }>(
      `/stores/${encodeURIComponent(storeId)}/domains`,
      { method: 'POST', storeId, body: { domain } },
    ),
  updateDomain: (
    storeId: string,
    domainId: string,
    payload: { is_primary?: boolean; regenerate_verification?: boolean },
  ) =>
    apiRequest<{ domain: StoreDomain; challenge?: DomainChallenge }>(
      `/stores/${encodeURIComponent(storeId)}/domains/${encodeURIComponent(domainId)}`,
      { method: 'PATCH', storeId, body: payload },
    ),
  deleteDomain: (storeId: string, domainId: string) =>
    apiRequest<{ status: string }>(
      `/stores/${encodeURIComponent(storeId)}/domains/${encodeURIComponent(domainId)}`,
      { method: 'DELETE', storeId },
    ),
  verifyDomain: (storeId: string, domainId: string) =>
    apiRequest<{ domain: StoreDomain }>(
      `/stores/${encodeURIComponent(storeId)}/domains/${encodeURIComponent(domainId)}/verify`,
      { method: 'POST', storeId },
    ),

  // Categories
  listCategories: (storeId: string) =>
    apiRequest<{ categories: Category[] }>('/categories', { storeId }),
  createCategory: (
    storeId: string,
    payload: {
      parent_id?: string | null;
      name: string;
      slug: string;
      description?: string;
      image_url?: string | null;
      sort_order?: number;
      is_active?: boolean;
    },
  ) => apiRequest<{ category: Category }>('/categories', { method: 'POST', storeId, body: payload }),
  updateCategory: (
    storeId: string,
    id: string,
    payload: {
      parent_id?: string | null;
      clear_parent?: boolean;
      name?: string;
      slug?: string;
      description?: string;
      image_url?: string | null;
      clear_image?: boolean;
      sort_order?: number;
      is_active?: boolean;
    },
  ) =>
    apiRequest<{ category: Category }>(`/categories/${encodeURIComponent(id)}`, {
      method: 'PATCH',
      storeId,
      body: payload,
    }),
  archiveCategory: (storeId: string, id: string) =>
    apiRequest<{ status: string }>(`/categories/${encodeURIComponent(id)}`, {
      method: 'DELETE',
      storeId,
    }),

  // Products & Variants
  listProducts: (
    storeId: string,
    params: { page?: number; limit?: number; q?: string; status?: string; category?: string; sort?: string } = {},
  ) => {
    const qs = new URLSearchParams();
    if (params.page) qs.set('page', String(params.page));
    if (params.limit) qs.set('limit', String(params.limit));
    if (params.q) qs.set('q', params.q);
    if (params.status) qs.set('status', params.status);
    if (params.category) qs.set('category', params.category);
    if (params.sort) qs.set('sort', params.sort);
    const suffix = qs.toString() ? `?${qs.toString()}` : '';
    return apiRequest<{ products: Product[]; pagination: PageMeta }>(`/products${suffix}`, { storeId });
  },
  getProduct: (storeId: string, id: string) =>
    apiRequest<{ product: Product }>(`/products/${encodeURIComponent(id)}`, { storeId }),
  createProduct: (storeId: string, payload: Record<string, unknown>) =>
    apiRequest<{ product: Product }>('/products', { method: 'POST', storeId, body: payload }),
  updateProduct: (storeId: string, id: string, payload: Record<string, unknown>) =>
    apiRequest<{ product: Product }>(`/products/${encodeURIComponent(id)}`, {
      method: 'PATCH',
      storeId,
      body: payload,
    }),
  archiveProduct: (storeId: string, id: string) =>
    apiRequest<{ status: string }>(`/products/${encodeURIComponent(id)}`, {
      method: 'DELETE',
      storeId,
    }),
  createVariant: (storeId: string, productId: string, payload: Record<string, unknown>) =>
    apiRequest<{ variant: ProductVariant }>(`/products/${encodeURIComponent(productId)}/variants`, {
      method: 'POST',
      storeId,
      body: payload,
    }),
  updateVariant: (storeId: string, productId: string, variantId: string, payload: Record<string, unknown>) =>
    apiRequest<{ variant: ProductVariant }>(
      `/products/${encodeURIComponent(productId)}/variants/${encodeURIComponent(variantId)}`,
      { method: 'PATCH', storeId, body: payload },
    ),
  archiveVariant: (storeId: string, productId: string, variantId: string) =>
    apiRequest<{ status: string }>(
      `/products/${encodeURIComponent(productId)}/variants/${encodeURIComponent(variantId)}`,
      { method: 'DELETE', storeId },
    ),
  listProductMedia: (storeId: string, productId: string) =>
    apiRequest<{ media: ProductMedia[] }>(
      `/products/${encodeURIComponent(productId)}/media`,
      { storeId },
    ),
  attachProductMedia: (
    storeId: string,
    productId: string,
    payload: { media_id: string; position?: number; is_primary?: boolean },
  ) =>
    apiRequest<{ media: ProductMedia }>(
      `/products/${encodeURIComponent(productId)}/media`,
      { method: 'POST', storeId, body: payload },
    ),
  updateProductMedia: (
    storeId: string,
    productId: string,
    mediaId: string,
    payload: { position?: number; is_primary?: boolean },
  ) =>
    apiRequest<{ media: ProductMedia }>(
      `/products/${encodeURIComponent(productId)}/media/${encodeURIComponent(mediaId)}`,
      { method: 'PATCH', storeId, body: payload },
    ),
  detachProductMedia: (storeId: string, productId: string, mediaId: string) =>
    apiRequest<{ status: string }>(
      `/products/${encodeURIComponent(productId)}/media/${encodeURIComponent(mediaId)}`,
      { method: 'DELETE', storeId },
    ),

  // Inventory
  getInventory: (storeId: string, productId: string) =>
    apiRequest<{ items: InventoryItem[] }>(`/products/${encodeURIComponent(productId)}/inventory`, { storeId }),
  updateInventoryConfig: (
    storeId: string,
    productId: string,
    payload: { variant_id?: string | null; track_inventory?: boolean; allow_negative?: boolean },
  ) =>
    apiRequest<{ item: InventoryItem }>(`/products/${encodeURIComponent(productId)}/inventory`, {
      method: 'PATCH',
      storeId,
      body: payload,
    }),
  adjustInventory: (
    storeId: string,
    productId: string,
    payload: { variant_id?: string | null; delta: number; reason: string },
  ) =>
    apiRequest<{ item: InventoryItem; movement: InventoryMovement }>(
      `/products/${encodeURIComponent(productId)}/inventory/adjustments`,
      { method: 'POST', storeId, body: payload },
    ),
  listInventoryMovements: (storeId: string, productId: string, page = 1, limit = 20) =>
    apiRequest<{ movements: InventoryMovement[]; pagination: PageMeta }>(
      `/products/${encodeURIComponent(productId)}/inventory/movements?page=${page}&limit=${limit}`,
      { storeId },
    ),

  // Media
  listMedia: (storeId: string, params: { status?: string; page?: number; limit?: number } = {}) => {
    const qs = new URLSearchParams();
    if (params.status) qs.set('status', params.status);
    if (params.page) qs.set('page', String(params.page));
    if (params.limit) qs.set('limit', String(params.limit));
    const suffix = qs.toString() ? `?${qs.toString()}` : '';
    return apiRequest<{ media: MediaAsset[]; pagination: PageMeta }>(`/media${suffix}`, { storeId });
  },
  authorizeUpload: (
    storeId: string,
    payload: { filename: string; mime_type: string; file_size_bytes: number; alt_text?: string },
  ) =>
    apiRequest<{ media: MediaAsset; upload: PresignedUpload }>('/media/upload-authorizations', {
      method: 'POST',
      storeId,
      body: payload,
    }),
  completeUpload: (storeId: string, id: string) =>
    apiRequest<{ media: MediaAsset }>(`/media/${encodeURIComponent(id)}/complete`, {
      method: 'POST',
      storeId,
    }),
  retryMedia: (storeId: string, id: string) =>
    apiRequest<{ media: MediaAsset }>(`/media/${encodeURIComponent(id)}/retry`, {
      method: 'POST',
      storeId,
    }),
  updateMedia: (storeId: string, id: string, altText: string) =>
    apiRequest<{ media: MediaAsset }>(`/media/${encodeURIComponent(id)}`, {
      method: 'PATCH',
      storeId,
      body: { alt_text: altText },
    }),
  deleteMedia: (storeId: string, id: string) =>
    apiRequest<{ status: string }>(`/media/${encodeURIComponent(id)}`, {
      method: 'DELETE',
      storeId,
    }),

  // Orders
  listOrders: (
    storeId: string,
    params: {
      page?: number;
      limit?: number;
      order_status?: string;
      payment_status?: string;
      fulfillment_status?: string;
      q?: string;
    } = {},
  ) => {
    const qs = new URLSearchParams();
    if (params.page) qs.set('page', String(params.page));
    if (params.limit) qs.set('limit', String(params.limit));
    if (params.order_status) qs.set('order_status', params.order_status);
    if (params.payment_status) qs.set('payment_status', params.payment_status);
    if (params.fulfillment_status) qs.set('fulfillment_status', params.fulfillment_status);
    if (params.q) qs.set('q', params.q);
    const suffix = qs.toString() ? `?${qs.toString()}` : '';
    return apiRequest<{ orders: Order[]; pagination: PageMeta }>(`/orders${suffix}`, { storeId });
  },
  getOrder: (storeId: string, id: string) =>
    apiRequest<{ order: Order }>(`/orders/${encodeURIComponent(id)}`, { storeId }),
  getOrderHistory: (storeId: string, id: string) =>
    apiRequest<{ history: OrderStatusEvent[] }>(`/orders/${encodeURIComponent(id)}/history`, { storeId }),
  updateOrderStatus: (storeId: string, id: string, payload: Record<string, unknown>) =>
    apiRequest<{ order: Order }>(`/orders/${encodeURIComponent(id)}/status`, {
      method: 'PATCH',
      storeId,
      body: payload,
    }),
  cancelOrder: (storeId: string, id: string, reason: string) =>
    apiRequest<{ order: Order }>(`/orders/${encodeURIComponent(id)}/cancel`, {
      method: 'POST',
      storeId,
      body: { reason },
    }),

  // Payments
  listPaymentMethods: (storeId: string) =>
    apiRequest<{ payment_methods: PaymentMethodConfig[] }>('/payment-methods', { storeId }),
  createPaymentMethod: (storeId: string, payload: Record<string, unknown>) =>
    apiRequest<{ payment_method: PaymentMethodConfig }>('/payment-methods', {
      method: 'POST',
      storeId,
      body: payload,
    }),
  updatePaymentMethod: (storeId: string, id: string, payload: Record<string, unknown>) =>
    apiRequest<{ payment_method: PaymentMethodConfig }>(`/payment-methods/${encodeURIComponent(id)}`, {
      method: 'PATCH',
      storeId,
      body: payload,
    }),
  listPayments: (
    storeId: string,
    params: { page?: number; limit?: number; status?: string; order_id?: string } = {},
  ) => {
    const qs = new URLSearchParams();
    if (params.page) qs.set('page', String(params.page));
    if (params.limit) qs.set('limit', String(params.limit));
    if (params.status) qs.set('status', params.status);
    if (params.order_id) qs.set('order_id', params.order_id);
    const suffix = qs.toString() ? `?${qs.toString()}` : '';
    return apiRequest<{ payments: Payment[]; pagination: PageMeta }>(`/payments${suffix}`, { storeId });
  },
  confirmCOD: (storeId: string, paymentId: string, note: string, idempotencyKey?: string) =>
    apiRequest<{ payment: Payment }>(`/payments/${encodeURIComponent(paymentId)}/confirm-cod`, {
      method: 'POST',
      storeId,
      body: idempotencyKey ? { note, idempotency_key: idempotencyKey } : { note },
    }),
  refundPayment: (storeId: string, paymentId: string, amount: string, reason: string, idempotencyKey?: string) =>
    apiRequest<{ payment: Payment }>(`/payments/${encodeURIComponent(paymentId)}/refund`, {
      method: 'POST',
      storeId,
      body: idempotencyKey
        ? { amount, reason, idempotency_key: idempotencyKey }
        : { amount, reason },
    }),
  listPaymentTransactions: (
    storeId: string,
    params: { page?: number; limit?: number; transaction_type?: string; status?: string; payment_id?: string } = {},
  ) => {
    const qs = new URLSearchParams();
    if (params.page) qs.set('page', String(params.page));
    if (params.limit) qs.set('limit', String(params.limit));
    if (params.transaction_type) qs.set('transaction_type', params.transaction_type);
    if (params.status) qs.set('status', params.status);
    if (params.payment_id) qs.set('payment_id', params.payment_id);
    const suffix = qs.toString() ? `?${qs.toString()}` : '';
    return apiRequest<{ transactions: PaymentTransaction[]; pagination: PageMeta }>(
      `/admin/payments/transactions${suffix}`,
      { storeId },
    );
  },
  getPaymentReconciliation: (storeId: string) =>
    apiRequest<{ reconciliation: ReconciliationReport }>('/admin/payments/reconciliation', { storeId }),

  // Shipping, Taxes & Discounts
  getPricingSettings: (storeId: string) =>
    apiRequest<{ settings: StorePricingSettings }>('/shipping/settings', { storeId }),
  updatePricingSettings: (storeId: string, payload: Record<string, unknown>) =>
    apiRequest<{ settings: StorePricingSettings }>('/shipping/settings', {
      method: 'PATCH',
      storeId,
      body: payload,
    }),
  listShippingZones: (storeId: string) =>
    apiRequest<{ zones: ShippingZone[] }>('/shipping/zones', { storeId }),
  createShippingZone: (storeId: string, payload: Record<string, unknown>) =>
    apiRequest<{ zone: ShippingZone }>('/shipping/zones', { method: 'POST', storeId, body: payload }),
  updateShippingZone: (storeId: string, id: string, payload: Record<string, unknown>) =>
    apiRequest<{ zone: ShippingZone }>(`/shipping/zones/${encodeURIComponent(id)}`, {
      method: 'PATCH',
      storeId,
      body: payload,
    }),
  deleteShippingZone: (storeId: string, id: string) =>
    apiRequest<{ deleted: boolean }>(`/shipping/zones/${encodeURIComponent(id)}`, {
      method: 'DELETE',
      storeId,
    }),
  listShippingMethods: (storeId: string, zoneId?: string) => {
    const suffix = zoneId ? `?zone_id=${encodeURIComponent(zoneId)}` : '';
    return apiRequest<{ methods: ShippingMethod[] }>(`/shipping/methods${suffix}`, { storeId });
  },
  createShippingMethod: (storeId: string, payload: Record<string, unknown>) =>
    apiRequest<{ method: ShippingMethod }>('/shipping/methods', {
      method: 'POST',
      storeId,
      body: payload,
    }),
  updateShippingMethod: (storeId: string, id: string, payload: Record<string, unknown>) =>
    apiRequest<{ method: ShippingMethod }>(`/shipping/methods/${encodeURIComponent(id)}`, {
      method: 'PATCH',
      storeId,
      body: payload,
    }),
  deleteShippingMethod: (storeId: string, id: string) =>
    apiRequest<{ deleted: boolean }>(`/shipping/methods/${encodeURIComponent(id)}`, {
      method: 'DELETE',
      storeId,
    }),

  listTaxRules: (storeId: string) =>
    apiRequest<{ tax_rules: TaxRule[] }>('/tax/rules', { storeId }),
  createTaxRule: (storeId: string, payload: Record<string, unknown>) =>
    apiRequest<{ tax_rule: TaxRule }>('/tax/rules', { method: 'POST', storeId, body: payload }),
  updateTaxRule: (storeId: string, id: string, payload: Record<string, unknown>) =>
    apiRequest<{ tax_rule: TaxRule }>(`/tax/rules/${encodeURIComponent(id)}`, {
      method: 'PATCH',
      storeId,
      body: payload,
    }),
  deleteTaxRule: (storeId: string, id: string) =>
    apiRequest<{ deleted: boolean }>(`/tax/rules/${encodeURIComponent(id)}`, {
      method: 'DELETE',
      storeId,
    }),

  listDiscounts: (storeId: string) =>
    apiRequest<{ discounts: Discount[] }>('/discounts', { storeId }),
  createDiscount: (storeId: string, payload: Record<string, unknown>) =>
    apiRequest<{ discount: Discount }>('/discounts', { method: 'POST', storeId, body: payload }),
  updateDiscount: (storeId: string, id: string, payload: Record<string, unknown>) =>
    apiRequest<{ discount: Discount }>(`/discounts/${encodeURIComponent(id)}`, {
      method: 'PATCH',
      storeId,
      body: payload,
    }),
  deleteDiscount: (storeId: string, id: string) =>
    apiRequest<{ deleted: boolean }>(`/discounts/${encodeURIComponent(id)}`, {
      method: 'DELETE',
      storeId,
    }),

  // Themes
  getStoreThemes: (storeId: string) =>
    apiRequest<StoreThemesOverview>(`/stores/${encodeURIComponent(storeId)}/themes`, { storeId }),
  getStoreTheme: (storeId: string, themeKey: ThemeKey) =>
    apiRequest<{ theme: StoreThemeConfig; active: boolean }>(
      `/stores/${encodeURIComponent(storeId)}/themes/${encodeURIComponent(themeKey)}`,
      { storeId },
    ),
  saveThemeDraft: (
    storeId: string,
    themeKey: ThemeKey,
    payload: { expected_revision: number; config: ThemeConfigDocument },
  ) =>
    apiRequest<{ theme: StoreThemeConfig }>(
      `/stores/${encodeURIComponent(storeId)}/themes/${encodeURIComponent(themeKey)}/draft`,
      {
        method: 'PUT',
        storeId,
        body: payload,
      },
    ),
  publishTheme: (
    storeId: string,
    themeKey: ThemeKey,
    payload: { expected_revision?: number; activate?: boolean } = {},
  ) =>
    apiRequest<{ theme: StoreThemeConfig; active_theme_key: ThemeKey }>(
      `/stores/${encodeURIComponent(storeId)}/themes/${encodeURIComponent(themeKey)}/publish`,
      {
        method: 'POST',
        storeId,
        body: payload,
      },
    ),
  unpublishTheme: (
    storeId: string,
    themeKey: ThemeKey,
    payload: { expected_revision?: number } = {},
  ) =>
    apiRequest<{ theme: StoreThemeConfig }>(
      `/stores/${encodeURIComponent(storeId)}/themes/${encodeURIComponent(themeKey)}/unpublish`,
      {
        method: 'POST',
        storeId,
        body: payload,
      },
    ),
  resetThemeDraft: (storeId: string, themeKey: ThemeKey, payload: { expected_revision: number }) =>
    apiRequest<{ theme: StoreThemeConfig }>(
      `/stores/${encodeURIComponent(storeId)}/themes/${encodeURIComponent(themeKey)}/reset-draft`,
      {
        method: 'POST',
        storeId,
        body: payload,
      },
    ),
  switchActiveTheme: (
    storeId: string,
    payload: { theme_key: ThemeKey; expected_selection_revision?: number },
  ) =>
    apiRequest<{ active_theme_key: ThemeKey; selection_revision: number; theme: StoreThemeConfig }>(
      `/stores/${encodeURIComponent(storeId)}/themes/switch`,
      {
        method: 'POST',
        storeId,
        body: payload,
      },
    ),
  createThemePreviewSession: (storeId: string, themeKey: ThemeKey) =>
    apiRequest<PreviewSessionCreated>(
      `/stores/${encodeURIComponent(storeId)}/themes/${encodeURIComponent(themeKey)}/preview-sessions`,
      {
        method: 'POST',
        storeId,
        body: {},
      },
    ),

  // Analytics (owner/admin only: store:manage)
  getAnalyticsOverview: (
    storeId: string,
    params: { from?: string; to?: string; compare?: boolean; low_stock_threshold?: number } = {},
  ) => {
    const qs = new URLSearchParams();
    if (params.from) qs.set('from', params.from);
    if (params.to) qs.set('to', params.to);
    if (params.compare === false) qs.set('compare', 'false');
    if (params.low_stock_threshold) qs.set('low_stock_threshold', String(params.low_stock_threshold));
    const suffix = qs.toString() ? `?${qs.toString()}` : '';
    return apiRequest<AnalyticsOverviewResponse>(`/admin/analytics/overview${suffix}`, { storeId });
  },
  getAnalyticsRevenue: (
    storeId: string,
    params: { from?: string; to?: string; granularity?: AnalyticsGranularity } = {},
  ) => {
    const qs = new URLSearchParams();
    if (params.from) qs.set('from', params.from);
    if (params.to) qs.set('to', params.to);
    if (params.granularity) qs.set('granularity', params.granularity);
    const suffix = qs.toString() ? `?${qs.toString()}` : '';
    return apiRequest<AnalyticsRevenueResponse>(`/admin/analytics/revenue${suffix}`, { storeId });
  },
  getAnalyticsCashFlow: (
    storeId: string,
    params: { from?: string; to?: string; granularity?: 'day' | 'week' | 'month' } = {},
  ) => {
    const qs = new URLSearchParams();
    if (params.from) qs.set('from', params.from);
    if (params.to) qs.set('to', params.to);
    if (params.granularity) qs.set('granularity', params.granularity);
    const suffix = qs.toString() ? `?${qs.toString()}` : '';
    return apiRequest<AnalyticsCashFlowResponse>(`/admin/analytics/cash-flow${suffix}`, { storeId });
  },
  getAnalyticsOrders: (
    storeId: string,
    params: { from?: string; to?: string; granularity?: AnalyticsGranularity } = {},
  ) => {
    const qs = new URLSearchParams();
    if (params.from) qs.set('from', params.from);
    if (params.to) qs.set('to', params.to);
    if (params.granularity) qs.set('granularity', params.granularity);
    const suffix = qs.toString() ? `?${qs.toString()}` : '';
    return apiRequest<AnalyticsOrdersResponse>(`/admin/analytics/orders${suffix}`, { storeId });
  },
  getAnalyticsProducts: (
    storeId: string,
    params: { from?: string; to?: string; sort?: 'revenue' | 'units'; page?: number; limit?: number } = {},
  ) => {
    const qs = new URLSearchParams();
    if (params.from) qs.set('from', params.from);
    if (params.to) qs.set('to', params.to);
    if (params.sort) qs.set('sort', params.sort);
    if (params.page) qs.set('page', String(params.page));
    if (params.limit) qs.set('limit', String(params.limit));
    const suffix = qs.toString() ? `?${qs.toString()}` : '';
    return apiRequest<AnalyticsProductsResponse>(`/admin/analytics/products${suffix}`, { storeId });
  },
  getAnalyticsInventory: (
    storeId: string,
    params: {
      low_stock_threshold?: number;
      filter?: 'all' | 'low_stock' | 'out_of_stock';
      page?: number;
      limit?: number;
    } = {},
  ) => {
    const qs = new URLSearchParams();
    if (params.low_stock_threshold) qs.set('low_stock_threshold', String(params.low_stock_threshold));
    if (params.filter) qs.set('filter', params.filter);
    if (params.page) qs.set('page', String(params.page));
    if (params.limit) qs.set('limit', String(params.limit));
    const suffix = qs.toString() ? `?${qs.toString()}` : '';
    return apiRequest<AnalyticsInventoryResponse>(`/admin/analytics/inventory${suffix}`, { storeId });
  },
  getAnalyticsRecentActivity: (
    storeId: string,
    params: { low_stock_threshold?: number; limit?: number } = {},
  ) => {
    const qs = new URLSearchParams();
    if (params.low_stock_threshold) qs.set('low_stock_threshold', String(params.low_stock_threshold));
    if (params.limit) qs.set('limit', String(params.limit));
    const suffix = qs.toString() ? `?${qs.toString()}` : '';
    return apiRequest<AnalyticsRecentActivityResponse>(`/admin/analytics/recent-activity${suffix}`, {
      storeId,
    });
  },

  // Multi-Carrier Delivery Integrations & Shipments
  listDeliveryProviders: (storeId: string) =>
    apiRequest<{ providers: DeliveryProviderInfo[] }>('/delivery/providers', { storeId }),
  listDeliveryIntegrations: (storeId: string) =>
    apiRequest<{ integrations: DeliveryIntegration[] }>('/delivery/integrations', { storeId }),
  createDeliveryIntegration: (
    storeId: string,
    payload: {
      provider_id: string;
      name: string;
      credentials: Record<string, string>;
      webhook_secret?: string;
      config?: Record<string, unknown>;
      enabled?: boolean;
    },
  ) =>
    apiRequest<{ integration: DeliveryIntegration }>('/delivery/integrations', {
      method: 'POST',
      storeId,
      body: payload,
    }),
  updateDeliveryIntegration: (
    storeId: string,
    id: string,
    payload: {
      name?: string;
      credentials?: Record<string, string>;
      webhook_secret?: string;
      config?: Record<string, unknown>;
      enabled?: boolean;
    },
  ) =>
    apiRequest<{ integration: DeliveryIntegration }>(`/delivery/integrations/${encodeURIComponent(id)}`, {
      method: 'PATCH',
      storeId,
      body: payload,
    }),
  testDeliveryIntegration: (storeId: string, id: string) =>
    apiRequest<{ integration: DeliveryIntegration; result: { ok: boolean; message: string } }>(
      `/delivery/integrations/${encodeURIComponent(id)}/test`,
      { method: 'POST', storeId, body: {} },
    ),
  disconnectDeliveryIntegration: (storeId: string, id: string) =>
    apiRequest<{ integration: DeliveryIntegration }>(
      `/delivery/integrations/${encodeURIComponent(id)}/disconnect`,
      { method: 'POST', storeId, body: {} },
    ),
  deleteDeliveryIntegration: (storeId: string, id: string) =>
    apiRequest<{ status: string }>(`/delivery/integrations/${encodeURIComponent(id)}`, {
      method: 'DELETE',
      storeId,
    }),
  listShipments: (
    storeId: string,
    params: {
      q?: string;
      provider_id?: string;
      status?: string;
      cod_status?: string;
      order_id?: string;
      from?: string;
      to?: string;
      page?: number;
      limit?: number;
    } = {},
  ) => {
    const qs = new URLSearchParams();
    if (params.q) qs.set('q', params.q);
    if (params.provider_id) qs.set('provider_id', params.provider_id);
    if (params.status) qs.set('status', params.status);
    if (params.cod_status) qs.set('cod_status', params.cod_status);
    if (params.order_id) qs.set('order_id', params.order_id);
    if (params.from) qs.set('from', params.from);
    if (params.to) qs.set('to', params.to);
    if (params.page) qs.set('page', String(params.page));
    if (params.limit) qs.set('limit', String(params.limit));
    const suffix = qs.toString() ? `?${qs.toString()}` : '';
    return apiRequest<{ shipments: Shipment[]; pagination: PageMeta }>(`/delivery/shipments${suffix}`, { storeId });
  },
  getShipment: (storeId: string, id: string) =>
    apiRequest<{ shipment: Shipment }>(`/delivery/shipments/${encodeURIComponent(id)}`, { storeId }),
  createOrderShipment: (
    storeId: string,
    orderId: string,
    payload: {
      integration_id: string;
      idempotency_key?: string;
      locality_id?: number;
      secondary_phone?: string;
      is_fragile?: boolean;
      allow_open_package?: boolean;
      exchange_count?: number;
      package_notes?: string;
    },
  ) =>
    apiRequest<{ shipment: Shipment }>(`/delivery/orders/${encodeURIComponent(orderId)}/shipments`, {
      method: 'POST',
      storeId,
      body: payload,
    }),
  listDeliveryLocalities: (
    storeId: string,
    providerId: string,
    params?: { q?: string; governorate?: string; limit?: number },
  ) => {
    const qs = new URLSearchParams();
    if (params?.q) qs.set('q', params.q);
    if (params?.governorate) qs.set('governorate', params.governorate);
    if (params?.limit) qs.set('limit', String(params.limit));
    const suffix = qs.toString() ? `?${qs.toString()}` : '';
    return apiRequest<{ localities: ProviderLocality[]; synced_at?: string | null }>(
      `/delivery/providers/${encodeURIComponent(providerId)}/localities${suffix}`,
      { storeId },
    );
  },
  refreshDeliveryLocalities: (storeId: string, providerId: string, integrationId?: string) =>
    apiRequest<{ synced_count: number; synced_at?: string | null }>(
      `/delivery/providers/${encodeURIComponent(providerId)}/localities/refresh`,
      { method: 'POST', storeId, body: integrationId ? { integration_id: integrationId } : {} },
    ),
  listPickupBatches: (storeId: string) =>
    apiRequest<{ pickups: PickupBatch[] }>('/delivery/pickups', { storeId }),
  createPickupBatch: (storeId: string, payload: { integration_id: string; shipment_ids: string[] }) =>
    apiRequest<{ pickup: PickupBatch }>('/delivery/pickups', {
      method: 'POST',
      storeId,
      body: payload,
    }),
  printPickupBatch: (storeId: string, pickupId: string) =>
    apiRequest<{ receipt_url: string }>(`/delivery/pickups/${encodeURIComponent(pickupId)}/print`, {
      method: 'POST',
      storeId,
      body: {},
    }),
  trackShipment: (storeId: string, id: string) =>
    apiRequest<{ shipment: Shipment }>(`/delivery/shipments/${encodeURIComponent(id)}/track`, {
      method: 'POST',
      storeId,
      body: {},
    }),
  getShipmentLabel: (storeId: string, id: string) =>
    apiRequest<{ label: { url: string; content_type: string } }>(
      `/delivery/shipments/${encodeURIComponent(id)}/label`,
      { storeId },
    ),
  cancelShipment: (storeId: string, id: string, reason: string) =>
    apiRequest<{ shipment: Shipment }>(`/delivery/shipments/${encodeURIComponent(id)}/cancel`, {
      method: 'POST',
      storeId,
      body: { reason },
    }),
};
