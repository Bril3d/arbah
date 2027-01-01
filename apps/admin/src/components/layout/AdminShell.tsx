import React, { useState } from 'react';
import { Link, useNavigate, useRouterState } from '@tanstack/react-router';
import {
  Boxes,
  Check,
  ChevronsUpDown,
  CreditCard,
  FolderTree,
  Globe,
  Image as ImageIcon,
  LayoutDashboard,
  LogOut,
  Menu,
  Package,
  Palette,
  Percent,
  Plus,
  Receipt,
  Settings,
  ShoppingBag,
  Truck,
  Users,
  X,
} from 'lucide-react';
import { useAuth } from '@/lib/auth-context';
import { useStoreSession } from '@/lib/store-context';
import { useI18n } from '@/i18n';
import { cn } from '@/lib/utils';
import { EmailVerificationBanner } from '@/components/shared/EmailVerificationBanner';
import { LanguageSelector } from '@/components/shared/LanguageSelector';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu';
import { Separator } from '@/components/ui/separator';

interface NavGroup {
  label: string;
  items: Array<{
    label: string;
    to: string;
    icon: React.ComponentType<{ className?: string }>;
    manageOnly?: boolean;
  }>;
}

export function AdminShell({ children }: { children: React.ReactNode }) {
  const { user, logout, isSigningOut } = useAuth();
  const { store, role, canManage, tenantStores } = useStoreSession();
  const { t, dir } = useI18n();
  const navigate = useNavigate();
  const pathname = useRouterState({ select: (s) => s.location.pathname });
  const [mobileOpen, setMobileOpen] = useState(false);

  const base = `/stores/${store.id}`;

  const groups: NavGroup[] = [
    {
      label: t('common.nav.groups.main'),
      items: [
        { label: t('common.nav.items.overview'), to: `${base}`, icon: LayoutDashboard },
        { label: t('common.nav.items.orders'), to: `${base}/orders`, icon: ShoppingBag },
        { label: t('common.nav.items.shipments'), to: `${base}/shipments`, icon: Truck },
        { label: t('common.nav.items.products'), to: `${base}/products`, icon: Package },
        { label: t('common.nav.items.categories'), to: `${base}/categories`, icon: FolderTree },
        { label: t('common.nav.items.inventory'), to: `${base}/inventory`, icon: Boxes },
      ],
    },
    {
      label: t('common.nav.groups.sales'),
      items: [
        { label: t('common.nav.items.discounts'), to: `${base}/discounts`, icon: Percent },
        { label: t('common.nav.items.shipping'), to: `${base}/shipping`, icon: Truck },
        { label: t('common.nav.items.taxes'), to: `${base}/taxes`, icon: Receipt },
        { label: t('common.nav.items.payments'), to: `${base}/payments`, icon: CreditCard },
      ],
    },
    {
      label: t('common.nav.groups.store'),
      items: [
        { label: t('common.nav.items.themes'), to: `${base}/themes`, icon: Palette },
        { label: t('common.nav.items.media'), to: `${base}/media`, icon: ImageIcon },
        { label: t('common.nav.items.domains'), to: `${base}/domains`, icon: Globe, manageOnly: true },
        { label: t('common.nav.items.team'), to: `${base}/team`, icon: Users, manageOnly: true },
        { label: t('common.nav.items.settings'), to: `${base}/settings`, icon: Settings },
      ],
    },
  ];

  async function handleLogout() {
    if (isSigningOut) return;
    setMobileOpen(false);
    await logout();
  }

  function isActivePath(to: string): boolean {
    if (to === base) {
      return pathname === base || pathname === `${base}/`;
    }
    return pathname === to || pathname.startsWith(`${to}/`);
  }

  const sidebarBody = (
    <div className="flex h-full flex-col bg-card">
      <div className="p-3 border-b border-border">
        <DropdownMenu dir={dir}>
          <DropdownMenuTrigger asChild>
            <button
              type="button"
              className="w-full flex items-center justify-between gap-2 rounded-md border border-border bg-background px-2.5 py-2 text-start hover:bg-accent transition-colors cursor-pointer"
              aria-label={t('common.nav.switchStore')}
            >
              <div className="min-w-0">
                <div className="text-xs font-semibold text-foreground truncate">{store.name}</div>
                <div className="text-[11px] text-muted-foreground font-mono truncate" dir="ltr">
                  {store.currency_code} · {store.slug}
                </div>
              </div>
              <ChevronsUpDown className="h-3.5 w-3.5 text-muted-foreground shrink-0" />
            </button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="start" className="w-64">
            <DropdownMenuLabel>{t('common.auth.yourStores')}</DropdownMenuLabel>
            {tenantStores.map((st) => {
              const suspended = st.status !== 'active' || st.tenant_status !== 'active';
              return (
                <DropdownMenuItem
                  key={st.id}
                  onSelect={() => {
                    setMobileOpen(false);
                    void navigate({ to: '/stores/$storeId', params: { storeId: st.id } });
                  }}
                >
                  <div className="flex-1 min-w-0">
                    <div className="text-xs font-medium truncate">{st.name}</div>
                    <div className="text-[10px] text-muted-foreground truncate">
                      {st.tenant_name} · <span>{t(`common.roles.${st.role}`)}</span>
                      {suspended ? ` · ${t('common.auth.suspendedBadge')}` : ''}
                    </div>
                  </div>
                  {st.id === store.id && <Check className="h-3.5 w-3.5 text-primary shrink-0" />}
                </DropdownMenuItem>
              );
            })}
            <DropdownMenuSeparator />
            <DropdownMenuItem
              onSelect={() => {
                setMobileOpen(false);
                void navigate({ to: '/stores', search: { tab: 'create' } });
              }}
            >
              <Plus className="h-3.5 w-3.5" />
              <span>{t('common.auth.createAnotherStore')}</span>
            </DropdownMenuItem>
            <DropdownMenuItem
              onSelect={() => {
                setMobileOpen(false);
                void navigate({ to: '/stores' });
              }}
            >
              <span className="ps-5 text-xs text-muted-foreground">{t('common.auth.viewAllStores')}</span>
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </div>

      <nav aria-label={t('common.nav.ariaLabel')} className="flex-1 overflow-y-auto px-3 py-4 space-y-5">
        {groups.map((grp) => {
          const visibleItems = grp.items.filter((item) => !item.manageOnly || canManage);
          if (visibleItems.length === 0) return null;
          return (
            <div key={grp.label} className="space-y-1">
              <div className="px-2 text-[11px] font-medium text-muted-foreground">{grp.label}</div>
              <ul className="space-y-0.5">
                {visibleItems.map((item) => {
                  const Icon = item.icon;
                  const active = isActivePath(item.to);
                  return (
                    <li key={item.to}>
                      <Link
                        to={item.to}
                        onClick={() => setMobileOpen(false)}
                        className={cn(
                          'flex items-center gap-2.5 rounded-md px-2.5 py-2 text-sm transition-colors',
                          active
                            ? 'bg-primary text-primary-foreground font-medium'
                            : 'text-foreground/85 hover:bg-muted hover:text-foreground',
                        )}
                      >
                        <Icon className="h-4 w-4 shrink-0" />
                        <span className="truncate">{item.label}</span>
                      </Link>
                    </li>
                  );
                })}
              </ul>
            </div>
          );
        })}
      </nav>

      <Separator />

      <div className="p-3 space-y-2">
        <div className="flex items-center justify-between gap-2 px-1">
          <div className="min-w-0">
            <div className="text-xs font-medium text-foreground truncate">{user?.name}</div>
            <div className="text-[11px] text-muted-foreground truncate" dir="ltr">
              {user?.email}
            </div>
          </div>
          <Badge variant="outline" className="shrink-0 capitalize">
            {t(`common.roles.${role === 'unknown' ? 'staff' : role}`)}
          </Badge>
        </div>
        <Button
          variant="outline"
          size="sm"
          className="w-full justify-start text-muted-foreground hover:text-foreground"
          disabled={isSigningOut}
          onClick={handleLogout}
        >
          <LogOut className="h-3.5 w-3.5 rtl-flip" />
          <span>{isSigningOut ? t('common.actions.signingOut') : t('common.actions.signOut')}</span>
        </Button>
      </div>
    </div>
  );

  return (
    <div dir={dir} className="min-h-screen flex bg-background text-foreground">
      <a
        href="#admin-main"
        className="sr-only focus:not-sr-only focus:fixed focus:top-2 focus:start-2 focus:z-50 focus:rounded-md focus:bg-primary focus:px-3 focus:py-2 focus:text-xs focus:text-primary-foreground"
      >
        {t('common.brand.skipToContent')}
      </a>

      <aside className="hidden lg:block w-60 shrink-0 border-e border-border sticky top-0 h-screen">
        {sidebarBody}
      </aside>

      {mobileOpen && (
        <div className="fixed inset-0 z-50 lg:hidden flex">
          <div
            className="fixed inset-0 bg-foreground/35"
            onClick={() => setMobileOpen(false)}
            aria-hidden="true"
          />
          <aside className="relative z-10 w-64 max-w-[85vw] h-full border-e border-border bg-card shadow-lg flex flex-col">
            <div className="flex items-center justify-between px-3 py-2.5 border-b border-border shrink-0">
              <span className="text-xs font-semibold text-foreground">{t('common.brand.workspace')}</span>
              <button
                type="button"
                onClick={() => setMobileOpen(false)}
                aria-label={t('common.actions.closeMenu')}
                className="rounded-md p-1.5 text-muted-foreground hover:bg-muted lg:hidden"
              >
                <X className="h-4 w-4" />
              </button>
            </div>
            <div className="flex-1 min-h-0 overflow-hidden">{sidebarBody}</div>
          </aside>
        </div>
      )}

      <div className="flex-1 min-w-0 flex flex-col">
        <header className="sticky top-0 z-30 h-14 border-b border-border bg-card/95 backdrop-blur-xs px-4 sm:px-6 flex items-center justify-between gap-4">
          <div className="flex items-center gap-3 min-w-0">
            <Button
              variant="outline"
              size="icon"
              className="lg:hidden"
              onClick={() => setMobileOpen(true)}
              aria-label={t('common.actions.openMenu')}
            >
              <Menu className="h-4 w-4" />
            </Button>
            <div className="flex items-center gap-2 min-w-0">
              <img
                src="/favicon.svg"
                alt=""
                width="24"
                height="24"
                className="h-6 w-6 shrink-0 rounded-[5px]"
              />
              <span className="text-sm font-semibold tracking-tight text-foreground">{t('common.brand.name')}</span>
              <span className="text-muted-foreground">/</span>
              <span className="text-sm text-muted-foreground truncate">{store.name}</span>
            </div>
          </div>

          <div className="flex items-center gap-2 text-xs text-muted-foreground">
            <LanguageSelector compact />
            <span className="hidden sm:inline font-mono" dir="ltr">
              {store.time_zone}
            </span>
            <Badge variant="secondary" className="tabular-nums" dir="ltr">
              {store.currency_code}
            </Badge>
          </div>
        </header>

        <main id="admin-main" className="flex-1 p-4 sm:p-6 lg:p-8 max-w-[1360px] w-full mx-auto">
          <EmailVerificationBanner />
          {children}
        </main>
      </div>
    </div>
  );
}
