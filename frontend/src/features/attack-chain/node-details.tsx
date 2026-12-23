import { ArrowLeft, ArrowRight, X } from 'lucide-react';

import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card } from '@/components/ui/card';
import { numberLocale, t } from '@/lib/i18n';

import type { ChainNode, Graph } from './chain';

import { severityLabels } from '../reports/report-labels';
import { kindLabels, relationLabels, severityOf } from './chain';

interface NodeDetailsProps {
    graph: Graph;
    node: ChainNode;
    onClose: () => void;
    onSelect: (nodeId: string) => void;
}

const formatMoment = (moment: number) => new Date(moment).toLocaleString(numberLocale);

export function NodeDetails({ graph, node, onClose, onSelect }: NodeDetailsProps) {
    const severity = severityOf(node);
    const byId = new Map(graph.nodes.map((other) => [other.id, other]));
    const connections = graph.edges
        .filter((edge) => edge.source === node.id || edge.target === node.id)
        .map((edge) => {
            const isOutgoing = edge.source === node.id;

            return { edge, isOutgoing, other: byId.get(isOutgoing ? edge.target : edge.source)! };
        });

    return (
        <Card
            aria-label={t('Node details')}
            className="flex flex-col gap-3 p-3"
            role="region"
        >
            <div className="flex items-start gap-2">
                <div className="flex min-w-0 flex-1 flex-col gap-1">
                    <span className="flex flex-wrap items-center gap-1.5">
                        <Badge variant="outline">{kindLabels[node.kind].one}</Badge>
                        {severity && (
                            <Badge variant={severityLabels[severity].variant}>{severityLabels[severity].label}</Badge>
                        )}
                    </span>
                    <h3 className="text-sm font-medium wrap-break-word">{node.label}</h3>
                </div>
                <Button
                    aria-label={t('Close details')}
                    onClick={onClose}
                    size="icon-sm"
                    variant="ghost"
                >
                    <X />
                </Button>
            </div>
            <dl className="grid grid-cols-[auto_1fr] gap-x-3 gap-y-1 text-xs">
                {Object.entries(node.properties)
                    .filter(([, value]) => value)
                    .sort(([left], [right]) => left.localeCompare(right, 'en'))
                    .map(([name, value]) => (
                        <div
                            className="contents"
                            key={name}
                        >
                            <dt className="text-muted-foreground">{name.replaceAll('_', ' ')}</dt>
                            <dd className="wrap-anywhere whitespace-pre-wrap">{value}</dd>
                        </div>
                    ))}
                <dt className="text-muted-foreground">{t('first seen')}</dt>
                <dd>{formatMoment(node.firstSeen)}</dd>
                {node.updatedAt > node.firstSeen && (
                    <>
                        <dt className="text-muted-foreground">{t('last change')}</dt>
                        <dd>{formatMoment(node.updatedAt)}</dd>
                    </>
                )}
            </dl>
            <div className="flex flex-col gap-1">
                <h4 className="text-muted-foreground text-xs font-medium">
                    {t('Connections ({count})', { count: connections.length })}
                </h4>
                <ul className="flex max-h-60 flex-col overflow-auto">
                    {connections.map(({ edge, isOutgoing, other }) => (
                        <li key={edge.id}>
                            <Button
                                className="h-auto w-full justify-start py-1 text-left whitespace-normal"
                                onClick={() => onSelect(other.id)}
                                size="sm"
                                variant="ghost"
                            >
                                {isOutgoing ? (
                                    <ArrowRight aria-label={t('to')} />
                                ) : (
                                    <ArrowLeft aria-label={t('from')} />
                                )}
                                <span className="min-w-0 wrap-anywhere">
                                    <span className="text-muted-foreground">{relationLabels[edge.kind]}</span>{' '}
                                    {kindLabels[other.kind].one.toLowerCase()} {other.label}
                                </span>
                            </Button>
                        </li>
                    ))}
                </ul>
            </div>
        </Card>
    );
}
