import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group';
import { changeLanguage, type Language, language, LANGUAGE_NAMES, LANGUAGES, t } from '@/lib/i18n';
import { cn } from '@/lib/utils';

export function LanguageSwitch({ className }: { className?: string }) {
    return (
        <ToggleGroup
            aria-label={t('Language')}
            className={cn('bg-muted dark:bg-background h-7 gap-0 rounded-lg p-0.5', className)}
            onValueChange={(value) => value && changeLanguage(value as Language)}
            type="single"
            value={language}
        >
            {LANGUAGES.map((code) => {
                const short = code.toUpperCase();

                return (
                    <ToggleGroupItem
                        aria-label={`${short}, ${LANGUAGE_NAMES[code]}`}
                        className="data-[state=on]:bg-primary data-[state=on]:text-primary-foreground h-6 min-w-0 rounded-md px-2 text-xs data-[state=on]:shadow-sm"
                        key={code}
                        value={code}
                    >
                        {short}
                    </ToggleGroupItem>
                );
            })}
        </ToggleGroup>
    );
}
