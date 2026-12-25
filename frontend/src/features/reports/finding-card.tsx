import { ChevronDown, Pencil, Trash2 } from 'lucide-react';

import type { FindingFragmentFragment } from '@/graphql/types';

import Markdown from '@/components/shared/markdown';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card } from '@/components/ui/card';
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from '@/components/ui/collapsible';
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip';
import { t } from '@/lib/i18n';

import { findingStatusLabels, severityLabels } from './report-labels';

interface FindingCardProps {
    finding: FindingFragmentFragment;
    onDelete: (finding: FindingFragmentFragment) => void;
    onEdit: (finding: FindingFragmentFragment) => void;
}

const describeExploitation = ({ cve, listedOn, ransomware }: FindingFragmentFragment['knownExploited'][number]) =>
    ransomware
        ? t('{cve} is exploited in real attacks, ransomware included. Listed by CISA since {listedOn}.', {
              cve,
              listedOn,
          })
        : t('{cve} is exploited in real attacks. Listed by CISA since {listedOn}.', { cve, listedOn });

export function FindingCard({ finding, onDelete, onEdit }: FindingCardProps) {
    const severity = severityLabels[finding.severity];
    const status = findingStatusLabels[finding.status];
    const parts = [
        { text: finding.description, title: t('Description') },
        { text: finding.proofOfConcept, title: t('Proof of concept') },
        { text: finding.impact, title: t('Impact') },
        { text: finding.remediation, title: t('Remediation') },
    ].filter(({ text }) => text.trim());
    const references = [finding.cve, finding.cwe, finding.cvssVector].filter(Boolean);
    const exploitation = finding.knownExploited.map(describeExploitation);

    return (
        <Card>
            <Collapsible>
                <div className="flex items-start gap-2 p-3">
                    <CollapsibleTrigger className="group focus-visible:ring-ring flex min-w-0 flex-1 items-start gap-2 rounded-md text-left focus-visible:ring-2 focus-visible:outline-hidden">
                        <ChevronDown className="text-muted-foreground mt-0.5 size-4 shrink-0 transition-transform group-data-[state=closed]:-rotate-90" />
                        <span className="flex min-w-0 flex-1 flex-col gap-1.5">
                            <span className="text-sm font-medium wrap-break-word">{finding.title}</span>
                            <span className="flex flex-wrap items-center gap-1.5">
                                <Badge variant={severity.variant}>
                                    {severity.label}
                                    {typeof finding.cvssScore === 'number' && ` ${finding.cvssScore.toFixed(1)}`}
                                </Badge>
                                <Badge variant={status.variant}>{status.label}</Badge>
                                {exploitation.length > 0 && (
                                    <Tooltip>
                                        <TooltipTrigger asChild>
                                            <Badge variant="red">{t('Known exploited')}</Badge>
                                        </TooltipTrigger>
                                        <TooltipContent className="max-w-80">
                                            {exploitation.map((text) => (
                                                <p key={text}>{text}</p>
                                            ))}
                                        </TooltipContent>
                                    </Tooltip>
                                )}
                                {finding.target && (
                                    <code className="text-muted-foreground text-xs break-all">{finding.target}</code>
                                )}
                            </span>
                        </span>
                    </CollapsibleTrigger>
                    <Button
                        aria-label={t('Edit finding {title}', { title: finding.title })}
                        onClick={() => onEdit(finding)}
                        size="icon-sm"
                        variant="ghost"
                    >
                        <Pencil />
                    </Button>
                    <Button
                        aria-label={t('Delete finding {title}', { title: finding.title })}
                        onClick={() => onDelete(finding)}
                        size="icon-sm"
                        variant="ghost"
                    >
                        <Trash2 />
                    </Button>
                </div>
                <CollapsibleContent>
                    <div className="flex flex-col gap-4 border-t p-4 text-sm">
                        {references.length > 0 && (
                            <div className="text-muted-foreground font-mono text-xs break-all">
                                {references.join(' · ')}
                            </div>
                        )}
                        {exploitation.length > 0 && (
                            <div>
                                {exploitation.map((text) => (
                                    <p key={text}>{text}</p>
                                ))}
                            </div>
                        )}
                        {parts.map(({ text, title }) => (
                            <section
                                className="flex flex-col gap-1"
                                key={title}
                            >
                                <h4 className="font-semibold">{title}</h4>
                                <Markdown className="prose-sm prose-fixed wrap-break-word">{text}</Markdown>
                            </section>
                        ))}
                        {parts.length === 0 && (
                            <p className="text-muted-foreground">{t('No details were recorded.')}</p>
                        )}
                    </div>
                </CollapsibleContent>
            </Collapsible>
        </Card>
    );
}
