import type { BadgeVariant } from '@/components/ui/badge';

import { FindingSeverity, FindingStatus, ReportTemplate } from '@/graphql/types';
import { t } from '@/lib/i18n';

interface Label {
    label: string;
    variant: BadgeVariant;
}

/** Worst first. */
export const SEVERITIES: readonly FindingSeverity[] = [
    FindingSeverity.Critical,
    FindingSeverity.High,
    FindingSeverity.Medium,
    FindingSeverity.Low,
    FindingSeverity.Info,
];

export const severityLabels: Record<FindingSeverity, Label> = {
    [FindingSeverity.Critical]: { label: t('Critical'), variant: 'destructive' },
    [FindingSeverity.High]: { label: t('High'), variant: 'orange' },
    [FindingSeverity.Info]: { label: t('Info'), variant: 'secondary' },
    [FindingSeverity.Low]: { label: t('Low'), variant: 'blue' },
    [FindingSeverity.Medium]: { label: t('Medium'), variant: 'yellow' },
};

export const findingStatusLabels: Record<FindingStatus, Label> = {
    [FindingStatus.Confirmed]: { label: t('Confirmed'), variant: 'purple' },
    [FindingStatus.FalsePositive]: { label: t('False positive'), variant: 'outline' },
    [FindingStatus.Open]: { label: t('Open|finding status'), variant: 'secondary' },
    [FindingStatus.Resolved]: { label: t('Resolved'), variant: 'green' },
};

export const templateLabels: Record<ReportTemplate, { description: string; label: string }> = {
    [ReportTemplate.Client]: {
        description: t('Summary, scope, every finding in detail and a plan for fixing them.'),
        label: t('Client report'),
    },
    [ReportTemplate.Custom]: {
        description: t('A template of your own.'),
        label: t('Own template'),
    },
    [ReportTemplate.Executive]: {
        description: t('The risk and the priorities in plain language, without technical detail.'),
        label: t('Executive summary'),
    },
    [ReportTemplate.Technical]: {
        description: t('How the attack went, every finding in detail and the work behind it, for engineers.'),
        label: t('Technical report'),
    },
};

const identifierLabels: Record<string, string> = {
    cve: 'CVE',
    domain: 'domain',
    email: t('email address'),
    hash: 'hash',
    ip: t('IP address'),
    path: 'path',
    port: 'port',
};

export const identifierLabel = (kind: string): string => identifierLabels[kind] ?? kind;
