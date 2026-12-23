import { ArrowDown, ArrowUp } from 'lucide-react';
import { useId } from 'react';

import type { AgentProfilesQuery } from '@/graphql/types';

import { Button } from '@/components/ui/button';
import { Checkbox } from '@/components/ui/checkbox';
import { t, translateKnown } from '@/lib/i18n';

export type AgentProfileTool = AgentProfilesQuery['agentProfileTools'][number];

interface AgentProfileToolPickerProps {
    catalogue: AgentProfileTool[];
    onChange: (tools: string[]) => void;
    /** The chosen tools, in the order the agent is offered them. */
    value: string[];
}

export function AgentProfileToolPicker({ catalogue, onChange, value }: AgentProfileToolPickerProps) {
    const id = useId();
    const groups = [...new Set(catalogue.map(({ group }) => group))];

    const move = (index: number, step: number) => {
        const next = [...value];
        next.splice(index + step, 0, ...next.splice(index, 1));
        onChange(next);
    };

    return (
        <div className="flex flex-col gap-3">
            <div className="grid max-h-72 gap-3 overflow-y-auto rounded-md border p-3 sm:grid-cols-2">
                {groups.map((group) => (
                    <div
                        aria-labelledby={`${id}-${group}`}
                        className="flex flex-col gap-2"
                        key={group}
                        role="group"
                    >
                        <span
                            className="text-muted-foreground text-xs font-semibold"
                            id={`${id}-${group}`}
                        >
                            {translateKnown(group)}
                        </span>
                        {catalogue
                            .filter((tool) => tool.group === group)
                            .map((tool) => (
                                <div
                                    className="flex items-start gap-2"
                                    key={tool.name}
                                >
                                    <Checkbox
                                        aria-describedby={`${id}-${tool.name}-about`}
                                        checked={value.includes(tool.name)}
                                        className="mt-0.5"
                                        id={`${id}-${tool.name}`}
                                        onCheckedChange={(checked) =>
                                            onChange(
                                                checked
                                                    ? [...value, tool.name]
                                                    : value.filter((name) => name !== tool.name),
                                            )
                                        }
                                    />
                                    <span className="flex min-w-0 flex-col">
                                        <label
                                            className="text-sm font-medium break-all"
                                            htmlFor={`${id}-${tool.name}`}
                                        >
                                            {tool.name}
                                        </label>
                                        <span
                                            className="text-muted-foreground text-xs"
                                            id={`${id}-${tool.name}-about`}
                                        >
                                            {translateKnown(tool.description)}
                                        </span>
                                    </span>
                                </div>
                            ))}
                    </div>
                ))}
            </div>
            {value.length > 1 && (
                <details>
                    <summary className="text-muted-foreground focus-visible:ring-ring w-fit cursor-pointer rounded-sm text-sm focus-visible:ring-2 focus-visible:outline-hidden">
                        {t('Order of the {count} tools', { count: value.length })}
                    </summary>
                    <ol className="mt-2 divide-y rounded-md border">
                        {value.map((name, index) => (
                            <li
                                className="flex items-center gap-2 py-1 pr-1 pl-3 text-sm"
                                key={name}
                            >
                                <span className="min-w-0 flex-1 break-all">{name}</span>
                                <Button
                                    aria-label={t('Move {name} up', { name })}
                                    disabled={index === 0}
                                    onClick={() => move(index, -1)}
                                    size="icon-sm"
                                    type="button"
                                    variant="ghost"
                                >
                                    <ArrowUp />
                                </Button>
                                <Button
                                    aria-label={t('Move {name} down', { name })}
                                    disabled={index === value.length - 1}
                                    onClick={() => move(index, 1)}
                                    size="icon-sm"
                                    type="button"
                                    variant="ghost"
                                >
                                    <ArrowDown />
                                </Button>
                            </li>
                        ))}
                    </ol>
                </details>
            )}
        </div>
    );
}
