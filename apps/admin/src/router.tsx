import { useEffect } from 'react';
import {
  Navigate,
  Outlet,
  createRootRoute,
  createRoute,
  createRouter,
  useNavigate,
  useRouterState,
  useSearch,
  type RouterHistory,
} from '@tanstack/react-router';
import { AdminShell } from '@/components/layout/AdminShell';
import { Button } from '@/components/ui/button';
import { useI18n } from '@/i18n';
import { useAuth } from '@/lib/auth-context';
import { StoreProvider } from '@/lib/store-context';
import { CategoriesPage } from '@/pages/CategoriesPage';
import { DeliverySettingsPage } from '@/pages/DeliverySettingsPage';
import { DiscountsPage } from '@/pages/DiscountsPage';
import { DomainsPage } from '@/pages/DomainsPage';
import { ForgotPasswordPage } from '@/pages/ForgotPasswordPage';
import { InventoryPage } from '@/pages/InventoryPage';
import { LoginPage } from '@/pages/LoginPage';
import { MediaLibraryPage } from '@/pages/MediaLibraryPage';
import { OrderDetailPage } from '@/pages/OrderDetailPage';
import { OrdersPage } from '@/pages/OrdersPage';
import { OverviewPage } from '@/pages/OverviewPage';
import { PaymentsPage } from '@/pages/PaymentsPage';
import { ProductDetailPage } from '@/pages/ProductDetailPage';
import { ProductsPage } from '@/pages/ProductsPage';
import { ResetPasswordPage } from '@/pages/ResetPasswordPage';
import { SettingsPage } from '@/pages/SettingsPage';
import { ShipmentsPage } from '@/pages/ShipmentsPage';
import { ShippingPage } from '@/pages/ShippingPage';
import { StoreSelectorPage } from '@/pages/StoreSelectorPage';
import { TaxesPage } from '@/pages/TaxesPage';
import { TeamPage } from '@/pages/TeamPage';
import { ThemesPage } from '@/pages/ThemesPage';
import { VerifyEmailPage } from '@/pages/VerifyEmailPage';

function RootLayout() {
  return <Outlet />;
}

function AuthLoadingScreen() {
  const { t, dir } = useI18n();
  return (
    <div dir={dir} className="min-h-screen flex items-center justify-center bg-background p-6">
      <div className="text-sm text-muted-foreground">{t('common.auth.restoringSession')}</div>
    </div>
  );
}

function LoginGuard() {
  const { user, isLoading } = useAuth();
  const navigate = useNavigate();
  const search = useSearch({ strict: false }) as { redirect?: string };

  useEffect(() => {
    if (!isLoading && user) {
      const target =
        search.redirect &&
        search.redirect.startsWith('/') &&
        !search.redirect.startsWith('//') &&
        !search.redirect.startsWith('/login')
          ? search.redirect
          : '/stores';
      void navigate({ to: target, replace: true });
    }
  }, [isLoading, user, search.redirect, navigate]);

  if (isLoading || user) {
    return <AuthLoadingScreen />;
  }
  return <LoginPage />;
}

function ProtectedLayout() {
  const { user, isLoading, wasManualSignOut, clearManualSignOut } = useAuth();
  const navigate = useNavigate();
  const { pathname, href } = useRouterState({
    select: (s) => ({ pathname: s.location.pathname, href: s.location.href }),
  });

  useEffect(() => {
    if (!isLoading && !user && pathname !== '/login') {
      const manual = wasManualSignOut();
      if (manual) {
        clearManualSignOut();
      }
      void navigate({
        to: '/login',
        search: manual || href.startsWith('/login') ? {} : { redirect: href },
        replace: true,
      });
    }
  }, [isLoading, user, pathname, href, navigate, wasManualSignOut, clearManualSignOut]);

  if (isLoading || !user) {
    return <AuthLoadingScreen />;
  }
  return <Outlet />;
}

function StoreLayout() {
  const { storeId } = storeLayoutRoute.useParams();
  return (
    <StoreProvider storeId={storeId}>
      {() => (
        <AdminShell>
          <Outlet />
        </AdminShell>
      )}
    </StoreProvider>
  );
}

function NotFoundView() {
  const { t, dir } = useI18n();
  return (
    <div dir={dir} className="min-h-screen flex items-center justify-center bg-background p-6">
      <div className="max-w-md w-full rounded-lg border border-border bg-card p-6 space-y-3">
        <h1 className="text-lg font-semibold">{t('common.auth.pageNotFoundTitle')}</h1>
        <p className="text-sm text-muted-foreground">
          {t('common.auth.pageNotFoundDesc')}
        </p>
        <Button asChild size="sm">
          <a href="/stores">{t('common.auth.returnToStores')}</a>
        </Button>
      </div>
    </div>
  );
}

const rootRoute = createRootRoute({
  component: RootLayout,
  notFoundComponent: NotFoundView,
});

const indexRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/',
  component: () => <Navigate to="/stores" replace />,
});

const loginRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/login',
  validateSearch: (raw: Record<string, unknown>): { redirect?: string } => ({
    redirect: typeof raw.redirect === 'string' ? raw.redirect : undefined,
  }),
  component: LoginGuard,
});

const forgotPasswordRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/forgot-password',
  component: ForgotPasswordPage,
});

const resetPasswordRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/reset-password',
  component: ResetPasswordPage,
});

const verifyEmailRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/verify-email',
  component: VerifyEmailPage,
});

const protectedRoute = createRoute({
  getParentRoute: () => rootRoute,
  id: 'protected',
  component: ProtectedLayout,
});

const storesIndexRoute = createRoute({
  getParentRoute: () => protectedRoute,
  path: '/stores',
  validateSearch: (raw: Record<string, unknown>): { tab?: 'select' | 'create' } => ({
    tab: raw.tab === 'create' ? 'create' : raw.tab === 'select' ? 'select' : undefined,
  }),
  component: StoreSelectorPage,
});

const storeLayoutRoute = createRoute({
  getParentRoute: () => protectedRoute,
  path: '/stores/$storeId',
  component: StoreLayout,
});

const storeOverviewRoute = createRoute({
  getParentRoute: () => storeLayoutRoute,
  path: '/',
  component: OverviewPage,
});

const ordersRoute = createRoute({
  getParentRoute: () => storeLayoutRoute,
  path: '/orders',
  component: OrdersPage,
});

const orderDetailRoute = createRoute({
  getParentRoute: () => storeLayoutRoute,
  path: '/orders/$orderId',
  component: OrderDetailPage,
});

const productsRoute = createRoute({
  getParentRoute: () => storeLayoutRoute,
  path: '/products',
  component: ProductsPage,
});

const productDetailRoute = createRoute({
  getParentRoute: () => storeLayoutRoute,
  path: '/products/$productId',
  component: function ProductDetailRouteView() {
    const { productId } = productDetailRoute.useParams();
    return <ProductDetailPage productId={productId} />;
  },
});

const categoriesRoute = createRoute({
  getParentRoute: () => storeLayoutRoute,
  path: '/categories',
  component: CategoriesPage,
});

const inventoryRoute = createRoute({
  getParentRoute: () => storeLayoutRoute,
  path: '/inventory',
  component: InventoryPage,
});

const mediaRoute = createRoute({
  getParentRoute: () => storeLayoutRoute,
  path: '/media',
  component: MediaLibraryPage,
});

const discountsRoute = createRoute({
  getParentRoute: () => storeLayoutRoute,
  path: '/discounts',
  component: DiscountsPage,
});

const shippingRoute = createRoute({
  getParentRoute: () => storeLayoutRoute,
  path: '/shipping',
  component: ShippingPage,
});

const taxesRoute = createRoute({
  getParentRoute: () => storeLayoutRoute,
  path: '/taxes',
  component: TaxesPage,
});

const paymentsRoute = createRoute({
  getParentRoute: () => storeLayoutRoute,
  path: '/payments',
  component: PaymentsPage,
});

const domainsRoute = createRoute({
  getParentRoute: () => storeLayoutRoute,
  path: '/domains',
  component: DomainsPage,
});

const teamRoute = createRoute({
  getParentRoute: () => storeLayoutRoute,
  path: '/team',
  component: TeamPage,
});

const settingsRoute = createRoute({
  getParentRoute: () => storeLayoutRoute,
  path: '/settings',
  component: SettingsPage,
});

const deliverySettingsRoute = createRoute({
  getParentRoute: () => storeLayoutRoute,
  path: '/settings/delivery',
  component: DeliverySettingsPage,
});

const shipmentsRoute = createRoute({
  getParentRoute: () => storeLayoutRoute,
  path: '/shipments',
  component: ShipmentsPage,
});

const themesRoute = createRoute({
  getParentRoute: () => storeLayoutRoute,
  path: '/themes',
  component: ThemesPage,
});

const routeTree = rootRoute.addChildren([
  indexRoute,
  loginRoute,
  forgotPasswordRoute,
  resetPasswordRoute,
  verifyEmailRoute,
  protectedRoute.addChildren([
    storesIndexRoute,
    storeLayoutRoute.addChildren([
      storeOverviewRoute,
      ordersRoute,
      orderDetailRoute,
      productsRoute,
      productDetailRoute,
      categoriesRoute,
      inventoryRoute,
      mediaRoute,
      discountsRoute,
      shippingRoute,
      taxesRoute,
      paymentsRoute,
      domainsRoute,
      teamRoute,
      settingsRoute,
      deliverySettingsRoute,
      shipmentsRoute,
      themesRoute,
    ]),
  ]),
]);

export function createAdminRouter(history?: RouterHistory) {
  return createRouter({
    routeTree,
    history,
    defaultPreload: 'intent',
  });
}

export const router = createAdminRouter();

declare module '@tanstack/react-router' {
  interface Register {
    router: typeof router;
  }
}
