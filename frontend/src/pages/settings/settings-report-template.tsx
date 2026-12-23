import { FileCog } from 'lucide-react';
import { Navigate, useNavigate, useParams, useSearchParams } from 'react-router-dom';

import { AppHeader, AppHeaderContent, AppHeaderTitle } from '@/components/layouts/app/app-header';
import { ErrorState } from '@/components/shared/error-state';
import { LoadingState } from '@/components/shared/loading-state';
import { TemplateEditor } from '@/features/report-templates/template-editor';
import { copyName, emptyTemplate, toFormValues } from '@/features/report-templates/template-form';
import { useReportTemplates } from '@/features/report-templates/use-report-templates';
import { ReportTemplate } from '@/graphql/types';
import { t } from '@/lib/i18n';
import { routes } from '@/lib/routes';

function SettingsReportTemplate() {
    const { templateId = 'new' } = useParams();
    const [search] = useSearchParams();
    const navigate = useNavigate();
    const { createTemplate, error, refetch, templates, updateTemplate } = useReportTemplates();
    const isNew = templateId === 'new';
    const sourceId = isNew ? search.get('from') : templateId;
    // The server writes an ID as a bare number, and the one in the address is text.
    const source = templates?.find(({ id }) => String(id) === sourceId);
    const header = isNew ? t('New report template') : (source?.name ?? t('Report template'));

    if (!isNew && source && source.template !== ReportTemplate.Custom) {
        return (
            <Navigate
                replace
                to={`${routes.settings.reportTemplate('new')}?from=${source.id}`}
            />
        );
    }

    const content = () => {
        if (!templates) {
            return error ? (
                <ErrorState
                    message={error.message}
                    onRetry={refetch}
                    title={t('Error loading the template')}
                />
            ) : (
                <LoadingState title={t('Loading the template...')} />
            );
        }

        if (sourceId && !source) {
            return (
                <ErrorState
                    message={t('It may have been deleted.')}
                    title={t('Report template not found')}
                />
            );
        }

        const names = templates.map(({ name }) => name);
        const initialValues = source
            ? { ...toFormValues(source), ...(isNew && { name: copyName(source.name, names) }) }
            : emptyTemplate();

        return (
            <TemplateEditor
                initialValues={initialValues}
                key={templateId}
                onCreate={createTemplate}
                onCreated={({ id }) => navigate(routes.settings.reportTemplate(id), { replace: true })}
                onReload={async () => {
                    const { data } = await refetch();

                    return data?.reportTemplates.find(({ id }) => String(id) === templateId);
                }}
                onUpdate={(revision, input) => updateTemplate(templateId, revision, input)}
                template={isNew ? undefined : source}
            />
        );
    };

    return (
        <>
            <AppHeader>
                <AppHeaderContent>
                    <AppHeaderTitle icon={<FileCog className="size-4 shrink-0" />}>{header}</AppHeaderTitle>
                </AppHeaderContent>
            </AppHeader>
            {content()}
        </>
    );
}

export default SettingsReportTemplate;
