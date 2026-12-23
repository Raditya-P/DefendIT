import { ChevronDown, Pencil, RefreshCw, Trash2 } from 'lucide-react';
import { useState } from 'react';
import { toast } from 'sonner';

import type { McpServerFragmentFragment } from '@/graphql/types';

import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card } from '@/components/ui/card';
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from '@/components/ui/collapsible';
import { Spinner } from '@/components/ui/spinner';
import { Switch } from '@/components/ui/switch';
import { t, translateKnown } from '@/lib/i18n';
import { formatTableDate } from '@/lib/utils/format';

import { McpToolList } from './mcp-tool-list';

interface McpServerCardProps {
    onAllow: (fingerprints: string[]) => Promise<unknown>;
    onCheck: () => Promise<unknown>;
    onDelete: () => void;
    onEdit: () => void;
    onEnable: (enabled: boolean) => Promise<unknown>;
    server: McpServerFragmentFragment;
}

export function McpServerCard({ onAllow, onCheck, onDelete, onEdit, onEnable, server }: McpServerCardProps) {
    const [pending, setPending] = useState<'check' | 'enable' | null>(null);
    const allowedCount = server.tools.filter(({ allowed }) => allowed).length;
    const hasChanged = server.tools.some(({ changed }) => changed);

    const run = async (action: 'check' | 'enable', failure: string, change: () => Promise<unknown>) => {
        setPending(action);

        try {
            await change();
        } catch (error) {
            toast.error(failure, { description: (error as Error).message });
        } finally {
            setPending(null);
        }
    };

    return (
        <Card>
            <Collapsible defaultOpen={!!server.error || hasChanged || allowedCount === 0}>
                <div className="flex items-start gap-2 p-3">
                    <CollapsibleTrigger className="group focus-visible:ring-ring flex min-w-0 flex-1 items-start gap-2 rounded-md text-left focus-visible:ring-2 focus-visible:outline-hidden">
                        <ChevronDown className="text-muted-foreground mt-0.5 size-4 shrink-0 transition-transform group-data-[state=closed]:-rotate-90" />
                        <span className="flex min-w-0 flex-1 flex-col gap-1.5">
                            <span className="text-sm font-medium wrap-break-word">{server.name}</span>
                            <span className="text-muted-foreground text-xs break-all">{server.url}</span>
                            <span className="flex flex-wrap items-center gap-1.5">
                                {(server.tools.length > 0 || !server.error) && (
                                    <Badge variant={allowedCount > 0 ? 'green' : 'outline'}>
                                        {t('{allowedCount} of {count} functions allowed', {
                                            allowedCount,
                                            count: server.tools.length,
                                        })}
                                    </Badge>
                                )}
                                {hasChanged && <Badge variant="yellow">{t('Functions changed')}</Badge>}
                                {server.error && <Badge variant="red">{t('Not reachable')}</Badge>}
                            </span>
                        </span>
                    </CollapsibleTrigger>
                    <Switch
                        aria-label={t('Use {name}', { name: server.name })}
                        checked={server.enabled}
                        className="mt-1.5"
                        disabled={pending !== null}
                        onCheckedChange={(enabled) =>
                            run('enable', t('Failed to switch {name}', { name: server.name }), () => onEnable(enabled))
                        }
                    />
                    <Button
                        aria-label={t('Check {name} again', { name: server.name })}
                        disabled={pending !== null}
                        onClick={() => run('check', t('Failed to check {name}', { name: server.name }), onCheck)}
                        size="icon-sm"
                        variant="ghost"
                    >
                        {pending === 'check' ? <Spinner variant="circle" /> : <RefreshCw />}
                    </Button>
                    <Button
                        aria-label={t('Edit {name}', { name: server.name })}
                        onClick={onEdit}
                        size="icon-sm"
                        variant="ghost"
                    >
                        <Pencil />
                    </Button>
                    <Button
                        aria-label={t('Delete {name}', { name: server.name })}
                        onClick={onDelete}
                        size="icon-sm"
                        variant="ghost"
                    >
                        <Trash2 />
                    </Button>
                </div>
                <CollapsibleContent>
                    <div className="flex flex-col gap-4 border-t p-4">
                        {server.description && <p className="text-sm">{translateKnown(server.description)}</p>}
                        {server.error && (
                            <p
                                className="text-destructive text-sm wrap-break-word"
                                role="status"
                            >
                                {server.error}
                            </p>
                        )}
                        {(server.tools.length > 0 || !server.error) && (
                            <McpToolList
                                key={server.tools.map(({ allowed, fingerprint }) => `${fingerprint}:${allowed}`).join()}
                                onAllow={onAllow}
                                server={server}
                            />
                        )}
                        {server.checkedAt && (
                            <p className="text-muted-foreground text-xs">
                                {t('Last checked {date}', { date: formatTableDate(new Date(server.checkedAt)) })}
                            </p>
                        )}
                    </div>
                </CollapsibleContent>
            </Collapsible>
        </Card>
    );
}
