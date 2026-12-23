import { ChevronDown } from 'lucide-react';
import { useState } from 'react';

import { Button } from '@/components/ui/button';
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from '@/components/ui/collapsible';
import { t } from '@/lib/i18n';

import type { ChainNode } from './chain';

import { severityLabels } from '../reports/report-labels';
import { kindLabels, KINDS, severityOf } from './chain';

const PAGE = 50;

interface NodeListProps {
    nodes: ChainNode[];
    onSelect: (nodeId: string) => void;
    selected: null | string;
}

export function NodeList({ nodes, onSelect, selected }: NodeListProps) {
    const [shown, setShown] = useState<Partial<Record<string, number>>>({});

    return (
        <Collapsible>
            <CollapsibleTrigger asChild>
                <Button
                    className="group"
                    size="sm"
                    variant="ghost"
                >
                    <ChevronDown className="transition-transform group-data-[state=closed]:-rotate-90" />
                    {t('Node list ({count})', { count: nodes.length })}
                </Button>
            </CollapsibleTrigger>
            <CollapsibleContent className="flex flex-col gap-3 pt-2">
                {KINDS.map((kind) => {
                    const ofKind = nodes.filter((node) => node.kind === kind);
                    const limit = shown[kind] ?? PAGE;

                    if (!ofKind.length) {
                        return null;
                    }

                    return (
                        <section
                            aria-label={kindLabels[kind].many}
                            key={kind}
                        >
                            <h4 className="text-muted-foreground text-xs font-medium">
                                {kindLabels[kind].one} ({ofKind.length})
                            </h4>
                            <ul className="flex flex-wrap gap-1 pt-1">
                                {ofKind.slice(0, limit).map((node) => {
                                    const severity = severityOf(node);

                                    return (
                                        <li
                                            className="max-w-full"
                                            key={node.id}
                                        >
                                            <Button
                                                aria-pressed={node.id === selected}
                                                className="h-auto max-w-full py-1 text-left whitespace-normal"
                                                onClick={() => onSelect(node.id)}
                                                size="sm"
                                                variant={node.id === selected ? 'secondary' : 'outline'}
                                            >
                                                <span className="min-w-0 wrap-anywhere">
                                                    {node.label}
                                                    {severity && ` · ${severityLabels[severity].label}`}
                                                </span>
                                            </Button>
                                        </li>
                                    );
                                })}
                            </ul>
                            {ofKind.length > limit && (
                                <Button
                                    onClick={() => setShown({ ...shown, [kind]: limit + PAGE * 4 })}
                                    size="sm"
                                    variant="link"
                                >
                                    {t('Show more {many}', { many: kindLabels[kind].many })}
                                </Button>
                            )}
                        </section>
                    );
                })}
            </CollapsibleContent>
        </Collapsible>
    );
}
