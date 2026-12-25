import { GitCompareArrows, ShieldAlert } from 'lucide-react';
import { useMemo, useState } from 'react';
import { toast } from 'sonner';

import type { FindingFragmentFragment } from '@/graphql/types';

import ConfirmationDialog from '@/components/shared/confirmation-dialog';
import { ErrorState } from '@/components/shared/error-state';
import { LoadingState } from '@/components/shared/loading-state';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from '@/components/ui/empty';
import { FindingStatus } from '@/graphql/types';
import { t } from '@/lib/i18n';
import { useFlow } from '@/providers/flow-provider';

import { FindingCard } from './finding-card';
import { FindingFormDialog } from './finding-form-dialog';
import { FlowComparisonDialog } from './flow-comparison-dialog';
import { SEVERITIES, severityLabels } from './report-labels';
import { useFindings } from './use-findings';

function FlowFindings() {
    const { flowId } = useFlow();
    const { deleteFinding, error, findings, isLoading, refetch, updateFinding } = useFindings(flowId);
    const [editing, setEditing] = useState<FindingFragmentFragment | null>(null);
    const [deleting, setDeleting] = useState<FindingFragmentFragment | null>(null);
    const [isComparing, setIsComparing] = useState(false);

    const counts = useMemo(() => {
        const reported = findings.filter((finding) => finding.status !== FindingStatus.FalsePositive);

        return SEVERITIES.map((severity) => ({
            count: reported.filter((finding) => finding.severity === severity).length,
            severity,
        })).filter(({ count }) => count > 0);
    }, [findings]);

    const handleDelete = async () => {
        if (!deleting) {
            return;
        }

        try {
            await deleteFinding(deleting.id);
            toast.success(t('Finding deleted'));
        } catch (deleteError) {
            toast.error(t('Failed to delete the finding'), { description: (deleteError as Error).message });
        }
    };

    if (isLoading) {
        return <LoadingState title={t('Loading findings...')} />;
    }

    if (error) {
        return (
            <ErrorState
                message={error.message}
                onRetry={refetch}
                title={t('Error loading findings')}
            />
        );
    }

    return (
        <div className="flex flex-col gap-4 pb-4">
            <Button
                className="self-start"
                onClick={() => setIsComparing(true)}
                size="sm"
                variant="outline"
            >
                <GitCompareArrows />
                {t('Compare with an earlier flow')}
            </Button>

            {counts.length > 0 && (
                <div
                    aria-label={t('Findings by severity')}
                    className="flex flex-wrap gap-2"
                    role="group"
                >
                    {counts.map(({ count, severity }) => (
                        <Badge
                            key={severity}
                            variant={severityLabels[severity].variant}
                        >
                            {count} {severityLabels[severity].label}
                        </Badge>
                    ))}
                </div>
            )}

            {findings.length > 0 ? (
                findings.map((finding) => (
                    <FindingCard
                        finding={finding}
                        key={finding.id}
                        onDelete={setDeleting}
                        onEdit={setEditing}
                    />
                ))
            ) : (
                <Empty>
                    <EmptyHeader>
                        <EmptyMedia variant="icon">
                            <ShieldAlert />
                        </EmptyMedia>
                        <EmptyTitle>{t('No findings yet')}</EmptyTitle>
                        <EmptyDescription>
                            {t(
                                'Weaknesses appear here as soon as an agent confirms them. For a flow that has already ended, create a report to collect them from its results.',
                            )}
                        </EmptyDescription>
                    </EmptyHeader>
                </Empty>
            )}

            {flowId && (
                <FlowComparisonDialog
                    flowId={flowId}
                    isOpen={isComparing}
                    onClose={() => setIsComparing(false)}
                />
            )}
            <FindingFormDialog
                finding={editing}
                onClose={() => setEditing(null)}
                onSave={updateFinding}
            />
            <ConfirmationDialog
                confirmText={t('Delete')}
                handleConfirm={handleDelete}
                handleOpenChange={(isOpen) => !isOpen && setDeleting(null)}
                isOpen={!!deleting}
                itemName={deleting?.title}
                itemType={t('finding')}
            />
        </div>
    );
}

export default FlowFindings;
