import { FlowStatusIcon } from '@/components/icons/flow-status-icon';
import { Badge } from '@/components/ui/badge';
import { StatusType } from '@/graphql/types';
import { t } from '@/lib/i18n';

const STATUS_LABELS: Record<StatusType, string> = {
    [StatusType.Created]: t('Created'),
    [StatusType.Failed]: t('Failed'),
    [StatusType.Finished]: t('Finished'),
    [StatusType.Running]: t('Running'),
    [StatusType.Waiting]: t('Waiting'),
};

export function FlowStatusBadge({ className, status }: { className?: string; status: StatusType }) {
    return (
        <Badge
            className={className}
            variant="outline"
        >
            <FlowStatusIcon
                className="size-3"
                status={status}
            />
            {STATUS_LABELS[status]}
        </Badge>
    );
}
