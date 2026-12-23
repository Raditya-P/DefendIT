import { Copy, Download, FileCog, Pencil, Plus, Trash2, Upload } from 'lucide-react';
import { useRef, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { toast } from 'sonner';

import type { ReportTemplateFragmentFragment } from '@/graphql/types';

import {
    AppHeader,
    AppHeaderAction,
    AppHeaderActions,
    AppHeaderContent,
    AppHeaderTitle,
} from '@/components/layouts/app/app-header';
import ConfirmationDialog from '@/components/shared/confirmation-dialog';
import { ErrorState } from '@/components/shared/error-state';
import { LoadingState } from '@/components/shared/loading-state';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card } from '@/components/ui/card';
import { downloadTemplateFile, TEMPLATE_FILE_LIMIT } from '@/features/report-templates/template-file';
import { countSections } from '@/features/report-templates/template-form';
import { useReportTemplates } from '@/features/report-templates/use-report-templates';
import { ReportTemplate } from '@/graphql/types';
import { t } from '@/lib/i18n';
import { routes } from '@/lib/routes';

interface TemplateCardProps {
    onDelete: () => void;
    onExport: () => void;
    template: ReportTemplateFragmentFragment;
}

function SettingsReportTemplates() {
    const navigate = useNavigate();
    const { deleteTemplate, error, exportTemplate, importTemplate, refetch, templates } = useReportTemplates();
    const [deleting, setDeleting] = useState<null | ReportTemplateFragmentFragment>(null);
    const [isImporting, setIsImporting] = useState(false);
    const fileRef = useRef<HTMLInputElement>(null);

    const handleImport = async (event: React.ChangeEvent<HTMLInputElement>) => {
        const input = event.target;
        const file = input.files?.[0];

        if (!file) {
            return;
        }

        setIsImporting(true);

        try {
            if (file.size > TEMPLATE_FILE_LIMIT) {
                throw new Error(t('The file is larger than 1 MB'));
            }

            const { name } = await importTemplate(await file.text());

            toast.success(t('Imported {name}', { name }));
        } catch (importError) {
            toast.error(t('Template not imported'), { description: (importError as Error).message });
        } finally {
            setIsImporting(false);
            // The same file chosen again after a fix must raise another change event.
            input.value = '';
        }
    };

    const handleExport = async ({ id, name }: ReportTemplateFragmentFragment) => {
        try {
            downloadTemplateFile(name, await exportTemplate(id));
        } catch (exportError) {
            toast.error(t('Failed to export the template'), { description: (exportError as Error).message });
        }
    };

    const handleDelete = async () => {
        if (!deleting) {
            return;
        }

        try {
            await deleteTemplate(deleting.id);
            toast.success(t('Template deleted'));
        } catch (deleteError) {
            toast.error(t('Failed to delete the template'), { description: (deleteError as Error).message });
        }
    };

    const own = templates?.filter(({ template }) => template === ReportTemplate.Custom) ?? [];
    const shipped = templates?.filter(({ template }) => template !== ReportTemplate.Custom) ?? [];
    const cards = (list: ReportTemplateFragmentFragment[]) =>
        list.map((template) => (
            <TemplateCard
                key={template.id}
                onDelete={() => setDeleting(template)}
                onExport={() => void handleExport(template)}
                template={template}
            />
        ));

    return (
        <>
            <AppHeader>
                <AppHeaderContent>
                    <AppHeaderTitle icon={<FileCog className="size-4 shrink-0" />}>
                        {t('Report templates')}
                    </AppHeaderTitle>
                </AppHeaderContent>
                <AppHeaderActions>
                    <input
                        accept=".json,application/json"
                        aria-label={t('Template file')}
                        className="hidden"
                        onChange={handleImport}
                        ref={fileRef}
                        type="file"
                    />
                    <AppHeaderAction
                        icon={<Upload />}
                        label={t('Import')}
                        loading={isImporting}
                        onClick={() => fileRef.current?.click()}
                        variant="outline"
                    />
                    <AppHeaderAction
                        icon={<Plus />}
                        label={t('New template')}
                        onClick={() => navigate(routes.settings.reportTemplate('new'))}
                    />
                </AppHeaderActions>
            </AppHeader>
            <div className="mx-auto flex w-full max-w-3xl flex-col gap-6 p-4">
                {templates ? (
                    <>
                        <section className="flex flex-col gap-3">
                            <h2 className="text-sm font-semibold">{t('Your templates')}</h2>
                            {own.length > 0 ? (
                                cards(own)
                            ) : (
                                <p className="text-muted-foreground rounded-lg border border-dashed p-4 text-sm">
                                    {t(
                                        'No templates of your own yet. Start from nothing, copy a shipped one or import a file.',
                                    )}
                                </p>
                            )}
                        </section>
                        <section className="flex flex-col gap-3">
                            <h2 className="text-sm font-semibold">{t('Shipped templates')}</h2>
                            {cards(shipped)}
                        </section>
                    </>
                ) : error ? (
                    <ErrorState
                        message={error.message}
                        onRetry={refetch}
                        title={t('Error loading the templates')}
                    />
                ) : (
                    <LoadingState title={t('Loading templates...')} />
                )}
            </div>
            <ConfirmationDialog
                confirmText={t('Delete')}
                handleConfirm={handleDelete}
                handleOpenChange={(isOpen) => !isOpen && setDeleting(null)}
                isOpen={!!deleting}
                itemName={deleting?.name}
                itemType={t('template')}
            />
        </>
    );
}

function TemplateCard({ onDelete, onExport, template }: TemplateCardProps) {
    const navigate = useNavigate();
    const isOwn = template.template === ReportTemplate.Custom;
    const count = countSections(template.sections);

    return (
        <Card className="flex flex-col gap-3 p-4">
            <div className="flex flex-col gap-1">
                <div className="flex flex-wrap items-center gap-2">
                    <h3 className="text-sm font-medium wrap-break-word">{template.name}</h3>
                    {!isOwn && <Badge variant="secondary">{t('Shipped')}</Badge>}
                </div>
                {template.description && (
                    <p className="text-muted-foreground text-sm wrap-break-word">{template.description}</p>
                )}
                <p className="text-muted-foreground text-xs">
                    {count === 1 ? '1 section' : t('{count} sections', { count })}
                </p>
            </div>
            <div className="flex flex-wrap gap-2">
                {isOwn && (
                    <Button
                        aria-label={t('Edit {name}', { name: template.name })}
                        onClick={() => navigate(routes.settings.reportTemplate(template.id))}
                        size="sm"
                        variant="outline"
                    >
                        <Pencil />
                        {t('Edit')}
                    </Button>
                )}
                <Button
                    aria-label={t('Copy {name}', { name: template.name })}
                    onClick={() => navigate(`${routes.settings.reportTemplate('new')}?from=${template.id}`)}
                    size="sm"
                    variant="outline"
                >
                    <Copy />
                    {t('Copy')}
                </Button>
                <Button
                    aria-label={t('Export {name}', { name: template.name })}
                    onClick={onExport}
                    size="sm"
                    variant="outline"
                >
                    <Download />
                    {t('Export')}
                </Button>
                {isOwn && (
                    <Button
                        aria-label={t('Delete {name}', { name: template.name })}
                        onClick={onDelete}
                        size="sm"
                        variant="ghost"
                    >
                        <Trash2 />
                        {t('Delete')}
                    </Button>
                )}
            </div>
        </Card>
    );
}

export default SettingsReportTemplates;
