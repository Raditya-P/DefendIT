import { useQuery } from '@apollo/client/react';
import { Palette } from 'lucide-react';

import { AppHeader, AppHeaderContent, AppHeaderTitle } from '@/components/layouts/app/app-header';
import { ErrorState } from '@/components/shared/error-state';
import { LoadingState } from '@/components/shared/loading-state';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { BrandingForm } from '@/features/reports/branding-form';
import { ReportBrandingDocument } from '@/graphql/types';
import { t } from '@/lib/i18n';

function SettingsReports() {
    const { data, error, refetch } = useQuery(ReportBrandingDocument);

    return (
        <>
            <AppHeader>
                <AppHeaderContent>
                    <AppHeaderTitle icon={<Palette className="size-4 shrink-0" />}>
                        {t('Report branding')}
                    </AppHeaderTitle>
                </AppHeaderContent>
            </AppHeader>
            <div className="mx-auto flex w-full max-w-2xl flex-col gap-4 p-4">
                {data ? (
                    <Card>
                        <CardHeader>
                            <CardTitle>{t('Branding')}</CardTitle>
                            <CardDescription>
                                {t(
                                    'Logo, color and footer apply to every report you download from now on. The company name goes into reports you create or refresh.',
                                )}
                            </CardDescription>
                        </CardHeader>
                        <CardContent>
                            <BrandingForm branding={data.reportBranding} />
                        </CardContent>
                    </Card>
                ) : error ? (
                    <ErrorState
                        message={error.message}
                        onRetry={refetch}
                        title={t('Error loading the branding')}
                    />
                ) : (
                    <LoadingState title={t('Loading branding...')} />
                )}
            </div>
        </>
    );
}

export default SettingsReports;
