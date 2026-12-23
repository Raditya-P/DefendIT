import { useApolloClient } from '@apollo/client/react';
import { FileText, Plus } from 'lucide-react';
import { useState } from 'react';
import { toast } from 'sonner';

import type { FlowReportFragmentFragment } from '@/graphql/types';

import ConfirmationDialog from '@/components/shared/confirmation-dialog';
import { ErrorState } from '@/components/shared/error-state';
import { LoadingState } from '@/components/shared/loading-state';
import Markdown from '@/components/shared/markdown';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from '@/components/ui/empty';
import { ReportBrandingDocument } from '@/graphql/types';
import { t } from '@/lib/i18n';
import { Log } from '@/lib/log';
import { generatePDFFromMarkdown } from '@/lib/report';
import { useFlow } from '@/providers/flow-provider';

import { ReportCard } from './report-card';
import { ReportCreateDialog } from './report-create-dialog';
import { reportFileName } from './report-export';
import { templateLabels } from './report-labels';
import { ReportReviseDialog } from './report-revise-dialog';
import { useFlowReports } from './use-flow-reports';

function FlowReports() {
    const client = useApolloClient();
    const { flowData, flowId } = useFlow();
    const {
        createReport,
        deleteReport,
        error,
        isGenerating,
        isLoading,
        refetch,
        refreshReport,
        reports,
        reviseReport,
    } = useFlowReports(flowId);
    const [isCreating, setIsCreating] = useState(false);
    const [viewingId, setViewingId] = useState<null | string>(null);
    const [revising, setRevising] = useState<FlowReportFragmentFragment | null>(null);
    const [deleting, setDeleting] = useState<FlowReportFragmentFragment | null>(null);

    const viewing = reports.find((report) => report.id === viewingId && report.content !== '');

    const handleDownloadPdf = async (report: FlowReportFragmentFragment) => {
        try {
            const { data } = await client.query({ fetchPolicy: 'network-only', query: ReportBrandingDocument });

            const branding = data?.reportBranding;

            await generatePDFFromMarkdown(
                report.content,
                reportFileName(report),
                branding && {
                    ...branding,
                    accent: report.accent || branding.accent,
                    footer: report.footer || branding.footer,
                },
            );
        } catch (pdfError) {
            Log.error('Report PDF failed:', pdfError);
            toast.error(t('Failed to create the PDF'), { description: (pdfError as Error).message });
        }
    };

    const handleRefresh = async (report: FlowReportFragmentFragment) => {
        try {
            await refreshReport(report.id);
        } catch (refreshError) {
            toast.error(t('Failed to refresh the report'), { description: (refreshError as Error).message });
        }
    };

    const handleDelete = async () => {
        if (!deleting) {
            return;
        }

        try {
            await deleteReport(deleting.id);
            toast.success(t('Report deleted'));
        } catch (deleteError) {
            toast.error(t('Failed to delete the report'), { description: (deleteError as Error).message });
        }
    };

    if (isLoading) {
        return <LoadingState title={t('Loading reports...')} />;
    }

    if (error) {
        return (
            <ErrorState
                message={error.message}
                onRetry={refetch}
                title={t('Error loading reports')}
            />
        );
    }

    return (
        <div className="flex flex-col gap-4 pb-4">
            <Button
                className="self-start"
                disabled={isGenerating || !flowId}
                onClick={() => setIsCreating(true)}
                size="sm"
            >
                <Plus />
                {t('New report')}
            </Button>

            {reports.length > 0 ? (
                reports.map((report) => (
                    <ReportCard
                        isBusy={isGenerating}
                        key={report.id}
                        onDelete={setDeleting}
                        onDownloadPdf={handleDownloadPdf}
                        onRefresh={handleRefresh}
                        onRevise={setRevising}
                        onView={({ id }) => setViewingId(id)}
                        report={report}
                    />
                ))
            ) : (
                <Empty>
                    <EmptyHeader>
                        <EmptyMedia variant="icon">
                            <FileText />
                        </EmptyMedia>
                        <EmptyTitle>{t('No reports yet')}</EmptyTitle>
                        <EmptyDescription>
                            {t('Turn the findings of this flow into a document for a client, engineers or leadership.')}
                        </EmptyDescription>
                    </EmptyHeader>
                </Empty>
            )}

            <ReportCreateDialog
                flowTitle={flowData?.flow?.title ?? ''}
                isOpen={isCreating}
                onClose={() => setIsCreating(false)}
                onCreate={createReport}
            />
            <ReportReviseDialog
                onClose={() => setRevising(null)}
                onRevise={reviseReport}
                report={revising}
            />
            <Dialog
                onOpenChange={(isOpen) => !isOpen && setViewingId(null)}
                open={!!viewing}
            >
                {viewing && (
                    <DialogContent className="max-h-[90vh] grid-rows-[auto_minmax(0,1fr)] sm:max-w-4xl">
                        <DialogHeader>
                            <DialogTitle className="pr-6 leading-tight">{viewing.title}</DialogTitle>
                            <DialogDescription>
                                {viewing.templateName || templateLabels[viewing.template].label}
                            </DialogDescription>
                        </DialogHeader>
                        <div
                            aria-label={t('Report text')}
                            className="focus-visible:ring-ring overflow-y-auto rounded-md pr-2 focus-visible:ring-2 focus-visible:outline-hidden"
                            role="region"
                            tabIndex={0}
                        >
                            <Markdown className="prose-sm prose-fixed wrap-break-word">{viewing.content}</Markdown>
                        </div>
                    </DialogContent>
                )}
            </Dialog>
            <ConfirmationDialog
                confirmText={t('Delete')}
                handleConfirm={handleDelete}
                handleOpenChange={(isOpen) => !isOpen && setDeleting(null)}
                isOpen={!!deleting}
                itemName={deleting?.title}
                itemType={t('report')}
            />
        </div>
    );
}

export default FlowReports;
