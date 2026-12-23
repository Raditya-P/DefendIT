import { Plus } from 'lucide-react';
import { Link } from 'react-router-dom';

import Logo from '@/components/icons/logo';
import { t } from '@/lib/i18n';
import { routes } from '@/lib/routes';
import { useUser } from '@/providers/user-provider';

export function DashboardWelcome() {
    const { authInfo } = useUser();
    const name = authInfo?.user?.name;

    return (
        <section
            aria-label={t('Welcome')}
            className="bg-sidebar bg-kawung text-sidebar-foreground flex flex-wrap items-center gap-4 rounded-xl p-5 shadow-sm"
        >
            <Logo className="size-18 shrink-0" />
            <div className="min-w-0 flex-1 basis-60">
                <p className="truncate text-xl font-semibold tracking-tight">
                    {name ? t('Welcome, {name}', { name }) : t('Welcome')}
                </p>
                <p className="text-sidebar-foreground/85 text-sm">
                    {t('Defend what matters: test your own systems before someone else does.')}
                </p>
            </div>
            <Link
                className="text-brand focus-visible:ring-sidebar-ring inline-flex h-9 items-center gap-2 rounded-md bg-white px-4 text-sm font-medium shadow-sm transition-colors outline-none hover:bg-white/90 focus-visible:ring-2 [&_svg]:size-4"
                to={routes.newFlow}
            >
                <Plus aria-hidden="true" />
                {t('Start a flow')}
            </Link>
        </section>
    );
}
