import { Check, Globe } from 'lucide-react';
import { LOCALE_META, SUPPORTED_LOCALES } from '@/i18n/config';
import { useI18n } from '@/i18n';
import { Button } from '@/components/ui/button';
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu';

export function LanguageSelector({ compact = false }: { compact?: boolean }) {
  const { locale, setLocale, t, dir } = useI18n();
  const current = LOCALE_META[locale];

  return (
    <DropdownMenu dir={dir}>
      <DropdownMenuTrigger asChild>
        <Button
          type="button"
          variant="outline"
          size="sm"
          aria-label={t('common.language.switchLanguage')}
          className="gap-1.5"
        >
          <Globe className="h-3.5 w-3.5 shrink-0" />
          <span className={compact ? 'hidden sm:inline' : 'inline'}>{current.nativeName}</span>
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-48">
        <DropdownMenuLabel>{t('common.language.label')}</DropdownMenuLabel>
        <DropdownMenuSeparator />
        {SUPPORTED_LOCALES.map((code) => {
          const meta = LOCALE_META[code];
          const selected = code === locale;
          return (
            <DropdownMenuItem
              key={code}
              onSelect={() => setLocale(code)}
              lang={code}
              dir={meta.dir}
              className="flex items-center justify-between gap-2 cursor-pointer"
            >
              <span>{meta.nativeName}</span>
              {selected && <Check className="h-3.5 w-3.5 text-primary shrink-0" />}
            </DropdownMenuItem>
          );
        })}
        <DropdownMenuSeparator />
        <div className="px-2 py-1.5 text-[11px] text-muted-foreground">
          {t('common.language.savedLocally')}
        </div>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
