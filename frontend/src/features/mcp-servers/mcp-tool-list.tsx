import { useState } from 'react';
import { toast } from 'sonner';

import type { McpServerFragmentFragment } from '@/graphql/types';

import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Checkbox } from '@/components/ui/checkbox';
import { Spinner } from '@/components/ui/spinner';
import { t } from '@/lib/i18n';

type McpTool = McpServerFragmentFragment['tools'][number];

interface McpToolListProps {
    onAllow: (fingerprints: string[]) => Promise<unknown>;
    server: Pick<McpServerFragmentFragment, 'name' | 'tools'>;
}

const formatSchema = (schema: string): string => {
    try {
        return JSON.stringify(JSON.parse(schema), null, 2);
    } catch {
        return schema;
    }
};

const allowedOf = (tools: readonly McpTool[]) =>
    new Set(tools.filter(({ allowed }) => allowed).map(({ fingerprint }) => fingerprint));

export function McpToolList({ onAllow, server }: McpToolListProps) {
    const { tools } = server;
    const [selected, setSelected] = useState(() => allowedOf(tools));
    const [isSaving, setIsSaving] = useState(false);

    const allowed = allowedOf(tools);
    const isDirty = tools.some(({ fingerprint }) => selected.has(fingerprint) !== allowed.has(fingerprint));
    const areAllSelected = tools.every(({ fingerprint }) => selected.has(fingerprint));

    const toggle = (fingerprint: string, isSelected: boolean) =>
        setSelected((current) => {
            const next = new Set(current);

            if (isSelected) {
                next.add(fingerprint);
            } else {
                next.delete(fingerprint);
            }

            return next;
        });

    const handleSave = async () => {
        setIsSaving(true);

        try {
            await onAllow([...selected]);
            toast.success(t('Allowed functions saved'));
        } catch (error) {
            toast.error(t('Failed to save the allowed functions'), { description: (error as Error).message });
        } finally {
            setIsSaving(false);
        }
    };

    if (tools.length === 0) {
        return <p className="text-muted-foreground text-sm">{t('The server offers no functions.')}</p>;
    }

    return (
        <div className="flex flex-col gap-3">
            <p className="text-muted-foreground text-sm">
                {t(
                    'Agents call only the functions you allow, without asking again. Their descriptions come from the server, so read them first.',
                )}
            </p>
            <ul
                aria-label={t('Functions of {name}', { name: server.name })}
                className="divide-y rounded-md border"
            >
                {tools.map((tool) => (
                    <McpToolRow
                        isSelected={selected.has(tool.fingerprint)}
                        key={tool.fingerprint}
                        onToggle={(isSelected) => toggle(tool.fingerprint, isSelected)}
                        tool={tool}
                    />
                ))}
            </ul>
            <div className="flex flex-wrap gap-2">
                <Button
                    disabled={!isDirty || isSaving}
                    onClick={handleSave}
                    size="sm"
                >
                    {isSaving && <Spinner variant="circle" />}
                    {t('Save allowed functions')}
                </Button>
                <Button
                    disabled={isSaving}
                    onClick={() =>
                        setSelected(new Set(areAllSelected ? [] : tools.map(({ fingerprint }) => fingerprint)))
                    }
                    size="sm"
                    variant="ghost"
                >
                    {areAllSelected ? t('Clear selection') : t('Select all')}
                </Button>
            </div>
        </div>
    );
}

function McpToolRow({
    isSelected,
    onToggle,
    tool,
}: {
    isSelected: boolean;
    onToggle: (isSelected: boolean) => void;
    tool: McpTool;
}) {
    return (
        <li className="flex items-start gap-3 p-3">
            <Checkbox
                aria-label={t('Allow {name}', { name: tool.name })}
                checked={isSelected}
                className="mt-0.5"
                onCheckedChange={(checked) => onToggle(checked === true)}
            />
            <div className="flex min-w-0 flex-1 flex-col gap-1.5 text-sm">
                <div className="flex flex-wrap items-center gap-1.5">
                    <code className="font-medium break-all">{tool.name}</code>
                    {tool.title && tool.title !== tool.name && <span>{tool.title}</span>}
                    {tool.readOnly && <Badge variant="outline">{t('Says it only reads')}</Badge>}
                    {tool.changed && <Badge variant="yellow">{t('Changed since you allowed it')}</Badge>}
                </div>
                {tool.description && (
                    <p className="text-muted-foreground wrap-break-word whitespace-pre-wrap">{tool.description}</p>
                )}
                <details>
                    <summary className="text-muted-foreground focus-visible:ring-ring w-fit cursor-pointer rounded-sm text-xs focus-visible:ring-2 focus-visible:outline-hidden">
                        {t('Parameters')}
                    </summary>
                    <pre className="bg-muted mt-2 max-h-80 overflow-auto rounded-md p-3 text-xs break-all whitespace-pre-wrap">
                        {formatSchema(tool.inputSchema)}
                    </pre>
                </details>
            </div>
        </li>
    );
}
