import { ChevronDown, Copy, Download, Pencil, Trash2 } from 'lucide-react';
import { useState } from 'react';
import { toast } from 'sonner';

import type { AgentProfileFragmentFragment } from '@/graphql/types';

import Markdown from '@/components/shared/markdown';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card } from '@/components/ui/card';
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from '@/components/ui/collapsible';
import { Switch } from '@/components/ui/switch';
import { AgentProfileSource } from '@/graphql/types';
import { t } from '@/lib/i18n';

import { modelLabels } from './agent-profile-schema';

export const UNIVERSAL_PROFILE = 'universal';

interface AgentProfileCardProps {
    onCopy: () => void;
    onDelete: () => void;
    onEdit: () => void;
    onEnable: (enabled: boolean) => Promise<unknown>;
    onExport: () => Promise<unknown>;
    profile: AgentProfileFragmentFragment;
}

export function AgentProfileCard({ onCopy, onDelete, onEdit, onEnable, onExport, profile }: AgentProfileCardProps) {
    const [isSwitching, setIsSwitching] = useState(false);
    const {
        description,
        enabled,
        key,
        maxToolCalls,
        model,
        overridden,
        plugin,
        role,
        source,
        subagents,
        title,
        tools,
    } = profile;

    const handleEnable = async (next: boolean) => {
        setIsSwitching(true);

        try {
            await onEnable(next);
        } catch (error) {
            toast.error(t('Failed to switch {title}', { title }), { description: (error as Error).message });
        } finally {
            setIsSwitching(false);
        }
    };

    const handleExport = async () => {
        try {
            await onExport();
        } catch (error) {
            toast.error(t('Failed to export {title}', { title }), { description: (error as Error).message });
        }
    };

    return (
        <Card>
            <Collapsible>
                <div className="flex items-start gap-2 p-3">
                    <CollapsibleTrigger className="group focus-visible:ring-ring flex min-w-0 flex-1 items-start gap-2 rounded-md text-left focus-visible:ring-2 focus-visible:outline-hidden">
                        <ChevronDown className="text-muted-foreground mt-0.5 size-4 shrink-0 transition-transform group-data-[state=closed]:-rotate-90" />
                        <span className="flex min-w-0 flex-1 flex-col gap-1.5">
                            <span className="text-sm font-medium wrap-break-word">{title}</span>
                            <span className="text-muted-foreground text-sm wrap-break-word">{description}</span>
                            <span className="flex flex-wrap items-center gap-1.5">
                                <Badge
                                    className="font-mono break-all"
                                    variant="secondary"
                                >
                                    {key}
                                </Badge>
                                {plugin && <Badge variant="blue">{t('Plugin {plugin}', { plugin })}</Badge>}
                                {overridden && <Badge variant="yellow">{t('Another profile has this key')}</Badge>}
                            </span>
                        </span>
                    </CollapsibleTrigger>
                    <Switch
                        aria-label={t('Use {title}', { title })}
                        checked={enabled}
                        className="mt-1.5"
                        disabled={isSwitching || overridden || key === UNIVERSAL_PROFILE}
                        onCheckedChange={handleEnable}
                    />
                </div>
                <CollapsibleContent>
                    <div className="flex flex-col gap-4 border-t p-4 text-sm">
                        <dl className="grid gap-x-4 gap-y-1 sm:grid-cols-[auto_1fr]">
                            <dt className="text-muted-foreground">{t('Model settings')}</dt>
                            <dd>{modelLabels[model]}</dd>
                            <dt className="text-muted-foreground">{t('Tools')}</dt>
                            <dd className="wrap-break-word">{tools.join(', ')}</dd>
                            {maxToolCalls && (
                                <>
                                    <dt className="text-muted-foreground">{t('Maximum tool calls')}</dt>
                                    <dd>{maxToolCalls}</dd>
                                </>
                            )}
                            {subagents.length > 0 && (
                                <>
                                    <dt className="text-muted-foreground">{t('Sub-agents')}</dt>
                                    <dd className="wrap-break-word">{subagents.join(', ')}</dd>
                                </>
                            )}
                        </dl>
                        {role ? (
                            <div className="bg-muted max-h-96 overflow-auto rounded-md p-3">
                                <Markdown className="prose-sm prose-fixed wrap-break-word">{role}</Markdown>
                            </div>
                        ) : (
                            <p className="text-muted-foreground">
                                {t('This is the primary agent as it is, without a role of its own.')}
                            </p>
                        )}
                        <div className="flex flex-wrap gap-2">
                            <Button
                                onClick={onCopy}
                                size="sm"
                                variant="outline"
                            >
                                <Copy />
                                {t('Copy')}
                            </Button>
                            <Button
                                onClick={handleExport}
                                size="sm"
                                variant="outline"
                            >
                                <Download />
                                {t('Export')}
                            </Button>
                            {source === AgentProfileSource.User && (
                                <>
                                    <Button
                                        onClick={onEdit}
                                        size="sm"
                                        variant="outline"
                                    >
                                        <Pencil />
                                        {t('Edit')}
                                    </Button>
                                    <Button
                                        onClick={onDelete}
                                        size="sm"
                                        variant="outline"
                                    >
                                        <Trash2 />
                                        {t('Delete')}
                                    </Button>
                                </>
                            )}
                        </div>
                    </div>
                </CollapsibleContent>
            </Collapsible>
        </Card>
    );
}
