import type { ReactNode } from 'react';

import { ArrowRight, GitCompareArrows } from 'lucide-react';
import { useMemo, useState } from 'react';

import type { FlowComparisonQuery } from '@/graphql/types';

import { ErrorState } from '@/components/shared/error-state';
import { LoadingState } from '@/components/shared/loading-state';
import { Badge, type BadgeVariant } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Command, CommandEmpty, CommandGroup, CommandInput, CommandItem, CommandList } from '@/components/ui/command';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from '@/components/ui/empty';
import { kindLabels } from '@/features/attack-chain/chain';
import { t } from '@/lib/i18n';
import { formatTableDate } from '@/lib/utils/format';
import { type Flow, useFlows } from '@/providers/flows-provider';

import { findingStatusLabels, severityLabels } from './report-labels';
import { useFlowComparison } from './use-flow-comparison';

type AttackNodeComparison = Comparison['attackNodes'];

type ComparedFinding = FindingComparison['new'][number];

type ComparedNode = AttackNodeComparison['new'][number];

type Comparison = FlowComparisonQuery['flowComparison'];

type FindingComparison = Comparison['findings'];

interface FlowComparisonDialogProps {
    flowId: string;
    isOpen: boolean;
    onClose: () => void;
}

interface Label {
    label: string;
    variant: BadgeVariant;
}

const PROPERTIES = ['state', 'name', 'product', 'version'];

export function FlowComparisonDialog({ flowId, isOpen, onClose }: FlowComparisonDialogProps) {
    return (
        <Dialog
            onOpenChange={(isNextOpen) => !isNextOpen && onClose()}
            open={isOpen}
        >
            <DialogContent className="flex max-h-[90vh] flex-col sm:max-w-3xl">
                <DialogHeader>
                    <DialogTitle>{t('Compare with an earlier flow')}</DialogTitle>
                    <DialogDescription>
                        {t(
                            'Shows what this flow recorded differently. What it did not find may still be there: this flow may not have looked for it.',
                        )}
                    </DialogDescription>
                </DialogHeader>
                {isOpen && <FlowComparison flowId={flowId} />}
            </DialogContent>
        </Dialog>
    );
}

function AttackNodeChanges({ attackNodes }: { attackNodes: AttackNodeComparison }) {
    return (
        <ComparisonSection
            emptyText={t('Neither flow recorded any.')}
            title={t('Hosts, services and endpoints')}
            total={attackNodes.newTotal + attackNodes.changedTotal + attackNodes.notFoundTotal}
            unchangedTotal={attackNodes.unchangedTotal}
        >
            <ComparisonGroup
                title={t('New')}
                total={attackNodes.newTotal}
            >
                {attackNodes.new.map((node) => (
                    <NodeRow
                        key={node.id}
                        node={node}
                    />
                ))}
            </ComparisonGroup>
            <ComparisonGroup
                title={t('Changed')}
                total={attackNodes.changedTotal}
            >
                {attackNodes.changed.map(({ node, properties }) => (
                    <ComparisonRow
                        key={node.id}
                        title={node.key}
                    >
                        <Badge variant="outline">{kindLabels[node.kind].one}</Badge>
                        {properties.map(({ after, before, name }) => (
                            <span
                                className="text-muted-foreground flex flex-wrap items-center gap-1 text-xs wrap-anywhere"
                                key={name}
                            >
                                {name}: {before}
                                <ArrowRight
                                    aria-label={t('to')}
                                    className="size-3"
                                />
                                {after}
                            </span>
                        ))}
                    </ComparisonRow>
                ))}
            </ComparisonGroup>
            <ComparisonGroup
                title={t('Not found this time')}
                total={attackNodes.notFoundTotal}
            >
                {attackNodes.notFound.map((node) => (
                    <NodeRow
                        key={node.id}
                        node={node}
                    />
                ))}
            </ComparisonGroup>
        </ComparisonSection>
    );
}

function ComparisonGroup({ children, title, total }: { children: ReactNode[]; title: string; total: number }) {
    if (total === 0) {
        return null;
    }

    return (
        <section
            aria-label={`${title} (${total})`}
            className="flex flex-col gap-1"
        >
            <h4 className="text-muted-foreground text-xs font-medium">
                {title} ({total})
            </h4>
            <ul className="divide-y rounded-md border">{children}</ul>
            {total > children.length && (
                <p className="text-muted-foreground text-xs">
                    {t('…and {count} more', { count: total - children.length })}
                </p>
            )}
        </section>
    );
}

function ComparisonRow({ children, title }: { children: ReactNode; title: string }) {
    return (
        <li className="flex flex-col gap-1 px-3 py-2">
            <span className="text-sm wrap-anywhere">{title}</span>
            <span className="flex flex-wrap items-center gap-1.5">{children}</span>
        </li>
    );
}

function ComparisonSection({
    children,
    emptyText,
    title,
    total,
    unchangedTotal,
}: {
    children: ReactNode;
    emptyText: string;
    title: string;
    total: number;
    unchangedTotal: number;
}) {
    return (
        <section
            aria-label={title}
            className="flex flex-col gap-3"
        >
            <h3 className="text-sm font-semibold">{title}</h3>
            {children}
            {total + unchangedTotal === 0 ? (
                <p className="text-muted-foreground text-sm">{emptyText}</p>
            ) : (
                <p className="text-muted-foreground text-sm">
                    {total === 0 && `${t('No differences.')} `}
                    {t('Unchanged: {count}', { count: unchangedTotal })}
                </p>
            )}
        </section>
    );
}

function EarlierFlowPicker({ flows, onSelect }: { flows: Flow[]; onSelect: (flow: Flow) => void }) {
    return (
        <Command
            className="min-h-0 border"
            label={t('Earlier flows')}
        >
            <CommandInput placeholder={t('Search earlier flows...')} />
            <CommandList>
                <CommandEmpty>{t('No matching flow')}</CommandEmpty>
                <CommandGroup>
                    {flows.map((flow) => (
                        <CommandItem
                            key={flow.id}
                            onSelect={() => onSelect(flow)}
                            value={`#${flow.id} ${flow.title}`}
                        >
                            <span className="text-muted-foreground tabular-nums">#{flow.id}</span>
                            <span className="min-w-0 flex-1 truncate">{flow.title}</span>
                            <span className="text-muted-foreground text-xs">
                                {formatTableDate(new Date(flow.createdAt))}
                            </span>
                        </CommandItem>
                    ))}
                </CommandGroup>
            </CommandList>
        </Command>
    );
}

function FindingChanges({ findings }: { findings: FindingComparison }) {
    return (
        <ComparisonSection
            emptyText={t('Neither flow recorded any.')}
            title={t('Findings')}
            total={findings.newTotal + findings.changedTotal + findings.notFoundTotal}
            unchangedTotal={findings.unchangedTotal}
        >
            <ComparisonGroup
                title={t('New')}
                total={findings.newTotal}
            >
                {findings.new.map((finding) => (
                    <FindingRow
                        finding={finding}
                        key={finding.id}
                    />
                ))}
            </ComparisonGroup>
            <ComparisonGroup
                title={t('Changed')}
                total={findings.changedTotal}
            >
                {findings.changed.map(({ after, before }) => (
                    <ComparisonRow
                        key={after.id}
                        title={after.title}
                    >
                        <LabelChange
                            after={severityLabels[after.severity]}
                            before={severityLabels[before.severity]}
                        />
                        <LabelChange
                            after={findingStatusLabels[after.status]}
                            before={findingStatusLabels[before.status]}
                        />
                        <FindingTarget target={after.target} />
                    </ComparisonRow>
                ))}
            </ComparisonGroup>
            <ComparisonGroup
                title={t('Not found this time')}
                total={findings.notFoundTotal}
            >
                {findings.notFound.map((finding) => (
                    <FindingRow
                        finding={finding}
                        key={finding.id}
                    />
                ))}
            </ComparisonGroup>
        </ComparisonSection>
    );
}

function FindingRow({ finding }: { finding: ComparedFinding }) {
    const severity = severityLabels[finding.severity];
    const status = findingStatusLabels[finding.status];

    return (
        <ComparisonRow title={finding.title}>
            <Badge variant={severity.variant}>{severity.label}</Badge>
            <Badge variant={status.variant}>{status.label}</Badge>
            <FindingTarget target={finding.target} />
        </ComparisonRow>
    );
}

function FindingTarget({ target }: { target: string }) {
    return target ? <code className="text-muted-foreground text-xs break-all">{target}</code> : null;
}

function FlowComparison({ flowId }: { flowId: string }) {
    const { flows, flowsError, isLoading: isLoadingFlows, refetch: refetchFlows } = useFlows();
    const [earlier, setEarlier] = useState<Flow | null>(null);
    const { comparison, error, isLoading, refetch } = useFlowComparison(flowId, earlier?.id ?? null);

    const earlierFlows = useMemo(
        () =>
            flows
                .filter(({ id }) => Number(id) < Number(flowId))
                .sort((left, right) => Number(right.id) - Number(left.id)),
        [flowId, flows],
    );

    if (!earlier && isLoadingFlows) {
        return <LoadingState title={t('Loading flows...')} />;
    }

    if (!earlier && flowsError && flows.length === 0) {
        return (
            <ErrorState
                message={flowsError.message}
                onRetry={refetchFlows}
                title={t('Error loading flows')}
            />
        );
    }

    if (!earlier) {
        return earlierFlows.length > 0 ? (
            <EarlierFlowPicker
                flows={earlierFlows}
                onSelect={setEarlier}
            />
        ) : (
            <Empty>
                <EmptyHeader>
                    <EmptyMedia variant="icon">
                        <GitCompareArrows />
                    </EmptyMedia>
                    <EmptyTitle>{t('No earlier flow')}</EmptyTitle>
                    <EmptyDescription>{t('There is no flow older than this one to compare it with.')}</EmptyDescription>
                </EmptyHeader>
            </Empty>
        );
    }

    return (
        <>
            <div className="flex items-center gap-2">
                <span className="min-w-0 flex-1 truncate text-sm font-medium">
                    {t('Flow #{flowId} — {title}', { flowId: earlier.id, title: earlier.title })}
                </span>
                <Button
                    onClick={() => setEarlier(null)}
                    size="sm"
                    variant="outline"
                >
                    {t('Choose another flow')}
                </Button>
            </div>
            <div className="flex min-h-0 flex-col gap-6 overflow-y-auto">
                {isLoading && <LoadingState title={t('Comparing the flows...')} />}
                {error && (
                    <ErrorState
                        message={error.message}
                        onRetry={refetch}
                        title={t('Error comparing the flows')}
                    />
                )}
                {comparison && (
                    <>
                        <FindingChanges findings={comparison.findings} />
                        <AttackNodeChanges attackNodes={comparison.attackNodes} />
                    </>
                )}
            </div>
        </>
    );
}

function LabelChange({ after, before }: { after: Label; before: Label }) {
    return (
        <span className="flex items-center gap-1">
            {before.label !== after.label && (
                <>
                    <Badge variant={before.variant}>{before.label}</Badge>
                    <ArrowRight
                        aria-label={t('to')}
                        className="size-3"
                    />
                </>
            )}
            <Badge variant={after.variant}>{after.label}</Badge>
        </span>
    );
}

function NodeRow({ node }: { node: ComparedNode }) {
    const details = PROPERTIES.map((name) => node.properties[name])
        .filter(Boolean)
        .join(' ');

    return (
        <ComparisonRow title={node.key}>
            <Badge variant="outline">{kindLabels[node.kind].one}</Badge>
            {details && <span className="text-muted-foreground text-xs wrap-anywhere">{details}</span>}
        </ComparisonRow>
    );
}
