import { useEffect, useState } from 'react';
import { Link } from '@tanstack/react-router';
import { useQuery } from '@tanstack/react-query';
import {
  ArrowRight,
  Check,
  CreditCard,
  Eye,
  Image as ImageIcon,
  Package,
  Palette,
  Rocket,
  Sparkles,
  Truck,
  X,
} from 'lucide-react';
import { adminApi } from '@/lib/admin-api';
import { useI18n } from '@/i18n';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';

interface OnboardingCopy {
  welcomeTitle: string;
  welcomeSubtitle: string;
  progress: string;
  skipBtn: string;
  reopenBtn: string;
  completedBadge: string;
  pendingBadge: string;
  allDoneTitle: string;
  allDoneSubtitle: string;
  steps: {
    theme: { title: string; desc: string; cta: string };
    logo: { title: string; desc: string; cta: string };
    product: { title: string; desc: string; cta: string };
    delivery: { title: string; desc: string; cta: string };
    payments: { title: string; desc: string; cta: string };
    preview: { title: string; desc: string; cta: string };
    publish: { title: string; desc: string; cta: string };
  };
}

const COPY: Record<'en' | 'fr' | 'ar', OnboardingCopy> = {
  en: {
    welcomeTitle: 'Welcome to {store}. Let’s get your store ready.',
    welcomeSubtitle:
      'Complete these steps at your own pace. Progress reflects your real store setup — you can always jump straight into the dashboard or skip steps for later.',
    progress: '{done} of {total} completed',
    skipBtn: 'Hide checklist',
    reopenBtn: 'Setup guide',
    completedBadge: 'Done',
    pendingBadge: 'Unpublished',
    allDoneTitle: 'Your store is live and ready for orders.',
    allDoneSubtitle: 'Every core setup step is complete. Manage products, orders, and analytics below.',
    steps: {
      theme: { title: 'Customize your theme', desc: 'Choose your palette, typography, and homepage sections.', cta: 'Open Theme Studio' },
      logo: { title: 'Add your store logo', desc: 'Upload or select your brand mark so shoppers recognize your store.', cta: 'Add logo' },
      product: { title: 'Add your first product', desc: 'Create a product with price, variants, stock, and photography.', cta: 'Add product' },
      delivery: { title: 'Configure delivery', desc: 'Set shipping zones or connect your Tunisian carrier account.', cta: 'Set up delivery' },
      payments: { title: 'Configure payment methods', desc: 'Enable Cash on Delivery or review available payment options.', cta: 'Configure payments' },
      preview: { title: 'Preview your storefront', desc: 'Inspect your store draft on desktop and mobile before publishing.', cta: 'Preview draft' },
      publish: { title: 'Publish your store', desc: 'Go live only when you are ready — new stores stay unpublished until published.', cta: 'Publish store' },
    },
  },
  fr: {
    welcomeTitle: 'Bienvenue dans {store}. Préparons votre boutique.',
    welcomeSubtitle:
      'Avancez à votre rythme. La progression reflète l’état réel de votre boutique et vous pouvez masquer ce guide à tout moment.',
    progress: '{done} sur {total} terminées',
    skipBtn: 'Masquer le guide',
    reopenBtn: 'Guide de lancement',
    completedBadge: 'Terminé',
    pendingBadge: 'Non publié',
    allDoneTitle: 'Votre boutique est publiée et prête.',
    allDoneSubtitle: 'Toutes les étapes clés sont configurées. Pilotez vos ventes ci-dessous.',
    steps: {
      theme: { title: 'Personnaliser le thème', desc: 'Choisissez vos couleurs, polices et sections d’accueil.', cta: 'Ouvrir le studio' },
      logo: { title: 'Ajouter votre logo', desc: 'Importez l’identité visuelle de votre marque.', cta: 'Ajouter un logo' },
      product: { title: 'Ajouter votre premier produit', desc: 'Créez un article avec prix, variantes, stock et photos.', cta: 'Ajouter un produit' },
      delivery: { title: 'Configurer la livraison', desc: 'Créez vos zones ou connectez votre compte transporteur.', cta: 'Configurer' },
      payments: { title: 'Configurer les paiements', desc: 'Activez le paiement à la livraison (COD).', cta: 'Gérer les paiements' },
      preview: { title: 'Prévisualiser la boutique', desc: 'Vérifiez le rendu brouillon sur ordinateur et mobile.', cta: 'Prévisualiser' },
      publish: { title: 'Publier la boutique', desc: 'Les nouvelles boutiques restent non publiées jusqu’à votre validation.', cta: 'Publier' },
    },
  },
  ar: {
    welcomeTitle: 'مرحبًا بك في {store}. لنجهّز متجرك معًا.',
    welcomeSubtitle:
      'أكمل هذه الخطوات بالوتيرة التي تناسبك. التقدم يعكس الإعدادات الفعلية المحفوظة ويمكنك إخفاء القائمة والعودة إليها لاحقًا.',
    progress: 'تم إكمال {done} من {total}',
    skipBtn: 'إخفاء القائمة',
    reopenBtn: 'دليل الإعداد',
    completedBadge: 'مكتمل',
    pendingBadge: 'غير منشور',
    allDoneTitle: 'متجرك منشور وجاهز لاستقبال الطلبات.',
    allDoneSubtitle: 'اكتملت جميع خطوات الإعداد الأساسية. يمكنك إدارة المنتجات والطلبات أدناه.',
    steps: {
      theme: { title: 'تخصيص القالب', desc: 'اختر ألوانك وخطوطك وأقسام الصفحة الرئيسية.', cta: 'فتح محرر القالب' },
      logo: { title: 'إضافة شعار المتجر', desc: 'ارفع شعار علامتك ليظهر بوضوح لعملائك.', cta: 'إضافة الشعار' },
      product: { title: 'إضافة أول منتج', desc: 'أضف منتجًا مع السعر والمتغيرات والمخزون والصور.', cta: 'إضافة منتج' },
      delivery: { title: 'إعداد التوصيل والشحن', desc: 'اضبط مناطق الشحن أو اربط حساب شركة التوصيل.', cta: 'إعداد التوصيل' },
      payments: { title: 'إعداد طرق الدفع', desc: 'فعّل الدفع عند الاستلام أو راجع الخيارات المتاحة.', cta: 'إعداد الدفع' },
      preview: { title: 'معاينة المتجر', desc: 'شاهد نسخة المسودة على الحاسوب والهاتف قبل النشر.', cta: 'معاينة المسودة' },
      publish: { title: 'نشر المتجر', desc: 'يبقى المتجر الجديد غير منشور حتى تضغط على نشر.', cta: 'نشر المتجر' },
    },
  },
};

function readDismissed(storeId: string): boolean {
  try {
    return window.localStorage.getItem(`arbah_onboarding_hidden_${storeId}`) === '1';
  } catch {
    return false;
  }
}

function writeDismissed(storeId: string, hidden: boolean) {
  try {
    if (hidden) {
      window.localStorage.setItem(`arbah_onboarding_hidden_${storeId}`, '1');
    } else {
      window.localStorage.removeItem(`arbah_onboarding_hidden_${storeId}`);
    }
  } catch {
    // ignore storage errors
  }
}

function readPreviewed(storeId: string): boolean {
  try {
    return window.localStorage.getItem(`arbah_onboarding_previewed_${storeId}`) === '1';
  } catch {
    return false;
  }
}

export function OnboardingChecklist({
  storeId,
  storeName,
  canManage,
}: {
  storeId: string;
  storeName: string;
  canManage: boolean;
}) {
  const { locale, dir } = useI18n();
  const c = COPY[locale] ?? COPY.en;
  const [dismissed, setDismissed] = useState(false);

  useEffect(() => {
    setDismissed(readDismissed(storeId));
  }, [storeId]);

  const themesQuery = useQuery({
    queryKey: ['store', storeId, 'themes', 'overview'],
    queryFn: () => adminApi.getStoreThemes(storeId),
    enabled: Boolean(storeId && canManage),
    staleTime: 20_000,
  });

  const productsQuery = useQuery({
    queryKey: ['store', storeId, 'products', { page: 1, limit: 1, probe: true }],
    queryFn: () => adminApi.listProducts(storeId, { page: 1, limit: 1 }),
    enabled: Boolean(storeId),
    staleTime: 20_000,
  });

  const shippingZonesQuery = useQuery({
    queryKey: ['store', storeId, 'shipping-zones', 'probe'],
    queryFn: () => adminApi.listShippingZones(storeId),
    enabled: Boolean(storeId && canManage),
    staleTime: 20_000,
  });

  const deliveryIntQuery = useQuery({
    queryKey: ['store', storeId, 'delivery', 'integrations'],
    queryFn: () => adminApi.listDeliveryIntegrations(storeId),
    enabled: Boolean(storeId && canManage),
    staleTime: 20_000,
  });

  const paymentMethodsQuery = useQuery({
    queryKey: ['store', storeId, 'payment-methods', 'probe'],
    queryFn: () => adminApi.listPaymentMethods(storeId),
    enabled: Boolean(storeId && canManage),
    staleTime: 20_000,
  });

  if (!canManage) return null;

  const activeThemeKey = themesQuery.data?.active_theme_key ?? 'moto';
  const activeCfg = themesQuery.data?.configs?.find((th) => th.theme_key === activeThemeKey);
  const draftCfg = activeCfg?.draft_config ?? activeCfg?.published_config;
  const logoConfigured = Boolean(draftCfg?.global_settings?.branding?.logo_url?.trim());
  const themeCustomized = Boolean(
    activeCfg &&
      ((activeCfg.revision ?? 0) > 1 || (activeCfg.published_revision ?? 0) > 0),
  );
  const isPublished = Boolean(activeCfg?.published_revision && activeCfg.published_revision > 0);
  const hasProduct = (productsQuery.data?.pagination?.total ?? 0) > 0;
  const hasDelivery =
    (shippingZonesQuery.data?.zones?.length ?? 0) > 0 ||
    (deliveryIntQuery.data?.integrations?.some((i) => i.enabled) ?? false);
  const hasPayment = paymentMethodsQuery.data?.payment_methods?.some((pm) => pm.enabled) ?? false;
  const hasPreviewed = isPublished || readPreviewed(storeId);

  const steps = [
    { id: 'theme', done: themeCustomized, icon: Palette, to: '/stores/$storeId/themes' as const, ...c.steps.theme },
    { id: 'logo', done: logoConfigured, icon: ImageIcon, to: '/stores/$storeId/themes' as const, ...c.steps.logo },
    { id: 'product', done: hasProduct, icon: Package, to: '/stores/$storeId/products' as const, ...c.steps.product },
    { id: 'delivery', done: hasDelivery, icon: Truck, to: '/stores/$storeId/settings/delivery' as const, ...c.steps.delivery },
    { id: 'payments', done: hasPayment, icon: CreditCard, to: '/stores/$storeId/payments' as const, ...c.steps.payments },
    { id: 'preview', done: hasPreviewed, icon: Eye, to: '/stores/$storeId/themes' as const, ...c.steps.preview },
    { id: 'publish', done: isPublished, icon: Rocket, to: '/stores/$storeId/themes' as const, ...c.steps.publish },
  ];

  const doneCount = steps.filter((s) => s.done).length;
  const pct = Math.round((doneCount / steps.length) * 100);
  const allDone = doneCount === steps.length;

  if (dismissed) {
    return (
      <div className="flex justify-end">
        <Button
          type="button"
          variant="outline"
          size="sm"
          onClick={() => {
            writeDismissed(storeId, false);
            setDismissed(false);
          }}
        >
          <Sparkles className="h-3.5 w-3.5" />
          <span>
            {c.reopenBtn} ({doneCount}/{steps.length})
          </span>
        </Button>
      </div>
    );
  }

  return (
    <Card dir={dir} className="border-border bg-card shadow-xs" data-onboarding-checklist>
      <CardHeader className="pb-4">
        <div className="flex flex-col sm:flex-row sm:items-start justify-between gap-3">
          <div className="space-y-1">
            <div className="flex flex-wrap items-center gap-2">
              <CardTitle className="text-lg">
                {allDone ? c.allDoneTitle : c.welcomeTitle.replace('{store}', storeName)}
              </CardTitle>
              {!isPublished && (
                <Badge variant="secondary" className="text-[11px]">
                  {c.pendingBadge}
                </Badge>
              )}
            </div>
            <CardDescription className="max-w-2xl">
              {allDone ? c.allDoneSubtitle : c.welcomeSubtitle}
            </CardDescription>
          </div>
          <Button
            type="button"
            variant="ghost"
            size="sm"
            className="shrink-0 self-start"
            onClick={() => {
              writeDismissed(storeId, true);
              setDismissed(true);
            }}
          >
            <X className="h-3.5 w-3.5" />
            <span>{c.skipBtn}</span>
          </Button>
        </div>

        {/* Progress Bar */}
        <div className="pt-3 space-y-1.5">
          <div className="flex items-center justify-between text-xs font-medium text-muted-foreground">
            <span>{c.progress.replace('{done}', String(doneCount)).replace('{total}', String(steps.length))}</span>
            <span className="tabular-nums">{pct}%</span>
          </div>
          <div className="h-2 w-full rounded-full bg-muted overflow-hidden">
            <div
              className="h-full rounded-full bg-primary transition-all duration-300"
              style={{ width: `${pct}%` }}
            />
          </div>
        </div>
      </CardHeader>

      <CardContent className="grid grid-cols-1 md:grid-cols-2 gap-3 pt-0">
        {steps.map((step) => {
          const Icon = step.icon;
          return (
            <div
              key={step.id}
              data-onboarding-step={step.id}
              data-step-done={step.done ? 'true' : 'false'}
              className={`flex flex-col sm:flex-row sm:items-center justify-between gap-3 rounded-lg border p-3.5 transition-colors ${
                step.done ? 'border-emerald-200 bg-emerald-50/40' : 'border-border bg-background'
              }`}
            >
              <div className="flex items-start gap-3 min-w-0">
                <span
                  className={`mt-0.5 inline-flex h-7 w-7 shrink-0 items-center justify-center rounded-full border ${
                    step.done
                      ? 'border-emerald-600 bg-emerald-600 text-white'
                      : 'border-border bg-card text-muted-foreground'
                  }`}
                >
                  {step.done ? <Check className="h-3.5 w-3.5" /> : <Icon className="h-3.5 w-3.5" />}
                </span>
                <div className="min-w-0 space-y-0.5">
                  <div className="flex items-center gap-2 flex-wrap">
                    <span className={`text-sm font-medium ${step.done ? 'text-foreground' : 'text-foreground'}`}>
                      {step.title}
                    </span>
                    {step.done && (
                      <Badge variant="outline" className="border-emerald-300 bg-emerald-50 text-emerald-800 text-[10px] py-0">
                        {c.completedBadge}
                      </Badge>
                    )}
                  </div>
                  <p className="text-xs text-muted-foreground leading-relaxed">{step.desc}</p>
                </div>
              </div>

              <Button asChild size="sm" variant={step.done ? 'ghost' : 'outline'} className="shrink-0 self-start sm:self-center">
                <Link
                  to={step.to}
                  params={{ storeId }}
                  onClick={() => {
                    if (step.id === 'preview') {
                      try {
                        window.localStorage.setItem(`arbah_onboarding_previewed_${storeId}`, '1');
                      } catch {
                        // ignore
                      }
                    }
                  }}
                >
                  <span className="text-xs">{step.cta}</span>
                  <ArrowRight className="h-3 w-3 rtl-flip" />
                </Link>
              </Button>
            </div>
          );
        })}
      </CardContent>
    </Card>
  );
}
