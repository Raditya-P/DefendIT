import { ChevronDown, Plus, Trash2 } from 'lucide-react';
import { useState } from 'react';
import { toast } from 'sonner';

import type { PluginFragmentFragment } from '@/graphql/types';

import Markdown from '@/components/shared/markdown';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card } from '@/components/ui/card';
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from '@/components/ui/collapsible';
import { Switch } from '@/components/ui/switch';
import { t } from '@/lib/i18n';

export type PluginServer = PluginFragmentFragment['servers'][number];
interface PluginCardProps {
    /** Addresses of the MCP servers the user already has. */
    knownServerUrls: ReadonlySet<string>;
    onAddServer: (server: PluginServer) => void;
    onDelete: () => void;
    onEnable: (enabled: boolean) => Promise<unknown>;
    plugin: PluginFragmentFragment;
}

type PluginSkill = PluginFragmentFragment['skills'][number];

const count = (amount: number, one: string, many: string) => `${amount} ${amount === 1 ? one : many}`;

export function PluginCard({ knownServerUrls, onAddServer, onDelete, onEnable, plugin }: PluginCardProps) {
    const [isSwitching, setIsSwitching] = useState(false);
    const title = plugin.title || plugin.name;
    const origin = [plugin.version, plugin.author, plugin.license].filter(Boolean).join(' · ');

    const handleEnable = async (enabled: boolean) => {
        setIsSwitching(true);

        try {
            await onEnable(enabled);
        } catch (error) {
            toast.error(t('Failed to switch {title}', { title }), { description: (error as Error).message });
        } finally {
            setIsSwitching(false);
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
                            {plugin.description && (
                                <span className="text-muted-foreground text-sm wrap-break-word">
                                    {plugin.description}
                                </span>
                            )}
                            <span className="flex flex-wrap items-center gap-1.5">
                                <Badge variant="secondary">
                                    {count(plugin.skills.length, t('skill'), t('skills'))}
                                </Badge>
                                {plugin.servers.length > 0 && (
                                    <Badge variant="secondary">
                                        {count(plugin.servers.length, t('MCP server'), t('MCP servers|in a sentence'))}
                                    </Badge>
                                )}
                                {plugin.agentProfiles.length > 0 && (
                                    <Badge variant="secondary">
                                        {count(plugin.agentProfiles.length, t('agent profile'), t('agent profiles'))}
                                    </Badge>
                                )}
                                {plugin.warnings.length > 0 && <Badge variant="yellow">{t('Parts left out')}</Badge>}
                                {origin && (
                                    <span className="text-muted-foreground text-xs wrap-break-word">{origin}</span>
                                )}
                            </span>
                        </span>
                    </CollapsibleTrigger>
                    <Switch
                        aria-label={t('Use {title}', { title })}
                        checked={plugin.enabled}
                        className="mt-1.5"
                        disabled={isSwitching}
                        onCheckedChange={handleEnable}
                    />
                    <Button
                        aria-label={t('Delete {title}', { title })}
                        onClick={onDelete}
                        size="icon-sm"
                        variant="ghost"
                    >
                        <Trash2 />
                    </Button>
                </div>
                <CollapsibleContent>
                    <div className="flex flex-col gap-4 border-t p-4 text-sm">
                        {plugin.warnings.length > 0 && (
                            <section className="flex flex-col gap-1">
                                <h3 className="font-semibold">{t('Left out')}</h3>
                                <ul className="text-muted-foreground list-disc pl-5">
                                    {plugin.warnings.map((warning) => (
                                        <li
                                            className="wrap-break-word"
                                            key={warning}
                                        >
                                            {warning}
                                        </li>
                                    ))}
                                </ul>
                            </section>
                        )}
                        {plugin.servers.length > 0 && (
                            <section className="flex flex-col gap-2">
                                <h3 className="font-semibold">{t('MCP servers')}</h3>
                                <ul className="divide-y rounded-md border">
                                    {plugin.servers.map((server) => (
                                        <li
                                            className="flex items-center gap-3 p-3"
                                            key={server.name}
                                        >
                                            <span className="flex min-w-0 flex-1 flex-col">
                                                <span className="font-medium wrap-break-word">{server.name}</span>
                                                <span className="text-muted-foreground text-xs break-all">
                                                    {server.url}
                                                </span>
                                            </span>
                                            {knownServerUrls.has(server.url) ? (
                                                <Badge variant="green">{t('Added')}</Badge>
                                            ) : (
                                                <Button
                                                    aria-label={t('Add MCP server {name}', { name: server.name })}
                                                    onClick={() => onAddServer(server)}
                                                    size="sm"
                                                    variant="outline"
                                                >
                                                    <Plus />
                                                    {t('Add')}
                                                </Button>
                                            )}
                                        </li>
                                    ))}
                                </ul>
                            </section>
                        )}
                        {plugin.skills.length > 0 && (
                            <section className="flex flex-col gap-2">
                                <h3 className="font-semibold">{t('Skills')}</h3>
                                <ul className="divide-y rounded-md border">
                                    {plugin.skills.map((skill) => (
                                        <PluginSkillRow
                                            key={skill.id}
                                            skill={skill}
                                        />
                                    ))}
                                </ul>
                            </section>
                        )}
                        {/^https?:\/\//i.test(plugin.homepage) && (
                            <a
                                className="focus-visible:ring-ring w-fit rounded-sm underline underline-offset-4 focus-visible:ring-2 focus-visible:outline-hidden"
                                href={plugin.homepage}
                                rel="noopener noreferrer"
                                target="_blank"
                            >
                                {t('Homepage')}
                            </a>
                        )}
                    </div>
                </CollapsibleContent>
            </Collapsible>
        </Card>
    );
}

function PluginSkillRow({ skill }: { skill: PluginSkill }) {
    return (
        <li className="flex flex-col gap-1.5 p-3">
            <span className="font-medium wrap-break-word">{skill.name}</span>
            <span className="text-muted-foreground wrap-break-word">{skill.description}</span>
            <details>
                <summary className="text-muted-foreground focus-visible:ring-ring w-fit cursor-pointer rounded-sm text-xs focus-visible:ring-2 focus-visible:outline-hidden">
                    {t('Instructions')}
                    {skill.files.length > 0 &&
                        ` ${t('and {files}', { files: count(skill.files.length, t('file'), t('files')) })}`}
                </summary>
                <div className="bg-muted mt-2 flex max-h-96 flex-col gap-3 overflow-auto rounded-md p-3">
                    <Markdown className="prose-sm prose-fixed wrap-break-word">{skill.instructions}</Markdown>
                    {skill.files.length > 0 && (
                        <ul className="font-mono text-xs break-all">
                            {skill.files.map((file) => (
                                <li key={file}>{file}</li>
                            ))}
                        </ul>
                    )}
                </div>
            </details>
        </li>
    );
}
