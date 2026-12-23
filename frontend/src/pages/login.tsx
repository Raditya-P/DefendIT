import { useLocation, useSearchParams } from 'react-router-dom';

import Logo from '@/components/icons/logo';
import { LanguageSwitch } from '@/components/shared/language-switch';
import { Spinner } from '@/components/ui/spinner';
import LoginForm from '@/features/authentication/login-form';
import { t } from '@/lib/i18n';
import { routes } from '@/lib/routes';
import { getSafeReturnUrl } from '@/lib/utils/auth';
import { useUser } from '@/providers/user-provider';

function Login() {
    const [searchParams] = useSearchParams();
    const location = useLocation();
    const { authInfo, isLoading } = useUser();
    const authProviders = authInfo?.providers || [];

    const returnUrl = getSafeReturnUrl(
        (location.state?.from as string) || searchParams.get('returnUrl'),
        routes.newFlow,
    );

    return (
        <div className="flex h-dvh w-full items-center justify-center">
            <div className="h-dvh w-full lg:grid lg:grid-cols-2">
                <div className="relative flex items-center justify-center px-4 py-12">
                    <LanguageSwitch className="absolute top-4 right-4" />
                    {!isLoading ? (
                        <LoginForm
                            providers={authProviders}
                            returnUrl={returnUrl}
                        />
                    ) : (
                        <Spinner
                            className="size-16"
                            variant="circle"
                        />
                    )}
                </div>
                <div className="bg-sidebar bg-kawung text-sidebar-foreground hidden lg:flex">
                    <div className="m-auto flex max-w-md flex-col items-center gap-6 px-8 text-center">
                        <Logo className="size-56" />
                        <div className="flex flex-col gap-2">
                            <p className="text-3xl font-bold tracking-tight">{t('Defend what matters')}</p>
                            <p className="text-sidebar-foreground/85">
                                {t('AI agents for authorized penetration testing, on your own server.')}
                            </p>
                        </div>
                    </div>
                </div>
            </div>
        </div>
    );
}

export default Login;
