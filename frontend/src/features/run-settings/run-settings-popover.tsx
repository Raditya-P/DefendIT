import { RotateCcw, SlidersHorizontal } from 'lucide-react';
import { useId, useState } from 'react';

import type { ContextPreset } from '@/graphql/types';

import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { InputGroupButton } from '@/components/ui/input-group';
import { Label } from '@/components/ui/label';
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Skeleton } from '@/components/ui/skeleton';
import { Switch } from '@/components/ui/switch';
import { t } from '@/lib/i18n';

import {
    contextPresetLabels,
    hasOwnRunSettings,
    MAX_CONCURRENT_SUBAGENTS,
    MAX_SUBTASKS_PER_TASK,
    MAX_TIME_BUDGET_MINUTES,
    parseWholeNumber,
    type RunSettingsDefaults,
    type RunSettingsValues,
    secondsToMinutes,
} from './run-settings';

export interface RunSettingsPopoverProps {
    defaults: RunSettingsDefaults | undefined;
    disabled?: boolean;
    error?: Error;
    isLoading?: boolean;
    /** Called when the panel is closed with something changed. */
    onChange: (values: RunSettingsValues) => void;
    onOpenChange?: (isOpen: boolean) => void;
    onRetry: () => void;
    /** Undefined while the settings of a flow are not loaded. */
    values: RunSettingsValues | undefined;
}

export function RunSettingsPopover({
    defaults,
    disabled,
    error,
    isLoading,
    onChange,
    onOpenChange,
    onRetry,
    values,
}: RunSettingsPopoverProps) {
    const [isOpen, setIsOpen] = useState(false);
    // Holds only what was edited since the panel opened, so that a late answer of the server still shows.
    const [draft, setDraft] = useState<RunSettingsValues>({});
    const [edited, setEdited] = useState<Set<keyof RunSettingsValues>>(new Set());

    const merged: RunSettingsValues = { ...values };

    for (const key of edited) {
        Object.assign(merged, { [key]: draft[key] });
    }

    const set = <Key extends keyof RunSettingsValues>(key: Key, value: RunSettingsValues[Key]) => {
        setDraft((current) => ({ ...current, [key]: value }));
        setEdited((current) => new Set(current).add(key));
    };

    // A value the field refuses takes back what was typed on the way to it, such as the 5 of 55.
    const revert = (key: keyof RunSettingsValues) =>
        setEdited((current) => new Set([...current].filter((other) => other !== key)));

    const handleOpenChange = (open: boolean) => {
        if (!open && values && edited.size > 0) {
            const isChanged = [...edited].some((key) => draft[key] !== values[key]);

            if (isChanged) {
                onChange(merged);
            }
        }

        setDraft({});
        setEdited(new Set());
        setIsOpen(open);
        onOpenChange?.(open);
    };

    const isReady = !!defaults && !!values;

    return (
        <Popover
            onOpenChange={handleOpenChange}
            open={isOpen}
        >
            <PopoverTrigger asChild>
                <InputGroupButton
                    aria-label={t('Run settings')}
                    className="relative shrink-0"
                    disabled={disabled}
                    variant="ghost"
                >
                    <SlidersHorizontal />
                    <span className="hidden sm:inline">{t('Run settings')}</span>
                    {!!values && hasOwnRunSettings(values) && (
                        <span
                            aria-hidden
                            className="bg-primary absolute top-1 right-1 size-1.5 rounded-full"
                        />
                    )}
                </InputGroupButton>
            </PopoverTrigger>
            <PopoverContent
                align="start"
                aria-label={t('Run settings')}
                className="max-h-(--radix-popover-content-available-height) w-80 max-w-[calc(100vw-2rem)] overflow-y-auto"
                side="top"
            >
                <div className="flex flex-col gap-3">
                    <p className="text-sm font-medium">{t('Run settings')}</p>
                    {error && !isReady ? (
                        <div
                            className="flex flex-col items-start gap-2 text-sm"
                            role="alert"
                        >
                            <p className="text-destructive">{t('Could not load the run settings.')}</p>
                            <Button
                                onClick={onRetry}
                                size="sm"
                                type="button"
                                variant="outline"
                            >
                                {t('Try again')}
                            </Button>
                        </div>
                    ) : !isReady || isLoading ? (
                        <div
                            aria-label={t('Loading run settings')}
                            className="flex flex-col gap-3"
                            role="status"
                        >
                            <Skeleton className="h-14 w-full" />
                            <Skeleton className="h-14 w-full" />
                            <Skeleton className="h-14 w-full" />
                        </div>
                    ) : (
                        <>
                            <NumberSetting
                                defaultValue={secondsToMinutes(defaults.timeBudgetSeconds)}
                                hint={t('Agent work time per task. 0 means no limit.')}
                                label={t('Time budget (minutes)')}
                                max={MAX_TIME_BUDGET_MINUTES}
                                min={0}
                                onChange={(minutes) =>
                                    set('timeBudgetSeconds', minutes === undefined ? undefined : minutes * 60)
                                }
                                onInvalid={() => revert('timeBudgetSeconds')}
                                value={
                                    merged.timeBudgetSeconds === undefined
                                        ? undefined
                                        : secondsToMinutes(merged.timeBudgetSeconds)
                                }
                            />
                            <NumberSetting
                                defaultValue={defaults.subtasksPerTask}
                                hint={t('The most steps a task is split into.')}
                                label={t('Subtasks per task')}
                                max={MAX_SUBTASKS_PER_TASK}
                                min={1}
                                onChange={(value) => set('subtasksPerTask', value)}
                                onInvalid={() => revert('subtasksPerTask')}
                                value={merged.subtasksPerTask}
                            />
                            <NumberSetting
                                defaultValue={defaults.concurrentSubagents}
                                hint={t('Sub-agents that may work side by side. 0 turns them off.')}
                                label={t('Concurrent sub-agents')}
                                max={MAX_CONCURRENT_SUBAGENTS}
                                min={0}
                                onChange={(value) => set('concurrentSubagents', value)}
                                onInvalid={() => revert('concurrentSubagents')}
                                value={merged.concurrentSubagents}
                            />
                            <SwitchSetting
                                defaultValue={defaults.verifyResults}
                                hint={t('An agent checks the result of every step before it counts as done.')}
                                label={t('Check results')}
                                onChange={(value) => set('verifyResults', value)}
                                value={merged.verifyResults}
                            />
                            <PresetSetting
                                defaultValue={defaults.contextPreset}
                                onChange={(value) => set('contextPreset', value)}
                                value={merged.contextPreset}
                            />
                            <p className="text-muted-foreground text-xs">
                                {t(
                                    'Changes apply when you close this panel and count from the next step the flow plans.',
                                )}
                            </p>
                        </>
                    )}
                </div>
            </PopoverContent>
        </Popover>
    );
}

function NumberSetting({
    defaultValue,
    hint,
    label,
    max,
    min,
    onChange,
    onInvalid,
    value,
}: {
    defaultValue: number;
    hint: string;
    label: string;
    max: number;
    min: number;
    onChange: (value: number | undefined) => void;
    onInvalid: () => void;
    value: number | undefined;
}) {
    const id = useId();
    // What is typed, as long as it is not a value the field accepts.
    const [rejected, setRejected] = useState<null | string>(null);

    return (
        <div className="flex flex-col gap-1.5">
            <SettingHeader
                id={id}
                isDefault={value === undefined}
                label={label}
                onReset={() => {
                    setRejected(null);
                    onChange(undefined);
                }}
            />
            <Input
                aria-describedby={`${id}-hint`}
                aria-invalid={rejected !== null}
                id={id}
                inputMode="numeric"
                max={max}
                min={min}
                onBlur={() => setRejected(null)}
                onChange={(event) => {
                    const text = event.target.value;
                    const parsed = parseWholeNumber(text, min, max);

                    setRejected(parsed === null ? text : null);

                    if (parsed === null) {
                        onInvalid();
                    } else {
                        onChange(parsed);
                    }
                }}
                type="number"
                value={rejected ?? value ?? defaultValue}
            />
            <p
                className={rejected === null ? 'text-muted-foreground text-xs' : 'text-destructive text-xs'}
                id={`${id}-hint`}
            >
                {rejected === null ? hint : t('Enter a whole number from {min} to {max}.', { max, min })}
            </p>
        </div>
    );
}

function PresetSetting({
    defaultValue,
    onChange,
    value,
}: {
    defaultValue: ContextPreset;
    onChange: (value: ContextPreset | undefined) => void;
    value: ContextPreset | undefined;
}) {
    const id = useId();
    const current = value ?? defaultValue;

    return (
        <div className="flex flex-col gap-1.5">
            <SettingHeader
                id={id}
                isDefault={value === undefined}
                label={t('Context')}
                onReset={() => onChange(undefined)}
            />
            <Select
                onValueChange={(next) => onChange(next as ContextPreset)}
                value={current}
            >
                <SelectTrigger
                    className="w-full"
                    id={id}
                >
                    <SelectValue />
                </SelectTrigger>
                <SelectContent>
                    {Object.entries(contextPresetLabels).map(([preset, { label }]) => (
                        <SelectItem
                            key={preset}
                            value={preset}
                        >
                            {label}
                        </SelectItem>
                    ))}
                </SelectContent>
            </Select>
            <p className="text-muted-foreground text-xs">{contextPresetLabels[current].description}</p>
        </div>
    );
}

function SettingHeader({
    id,
    isDefault,
    label,
    onReset,
}: {
    id: string;
    isDefault: boolean;
    label: string;
    onReset: () => void;
}) {
    return (
        <div className="flex min-h-6 items-center justify-between gap-2">
            <Label htmlFor={id}>{label}</Label>
            {isDefault ? (
                <Badge variant="secondary">{t('Default')}</Badge>
            ) : (
                <Button
                    aria-label={t('Reset {label} to default', { label })}
                    onClick={onReset}
                    size="xs"
                    type="button"
                    variant="ghost"
                >
                    <RotateCcw />
                    {t('Reset')}
                </Button>
            )}
        </div>
    );
}

function SwitchSetting({
    defaultValue,
    hint,
    label,
    onChange,
    value,
}: {
    defaultValue: boolean;
    hint: string;
    label: string;
    onChange: (value: boolean | undefined) => void;
    value: boolean | undefined;
}) {
    const id = useId();

    return (
        <div className="flex flex-col gap-1.5">
            <SettingHeader
                id={id}
                isDefault={value === undefined}
                label={label}
                onReset={() => onChange(undefined)}
            />
            <div className="flex items-center justify-between gap-3">
                <p
                    className="text-muted-foreground text-xs"
                    id={`${id}-hint`}
                >
                    {hint}
                </p>
                <Switch
                    aria-describedby={`${id}-hint`}
                    checked={value ?? defaultValue}
                    id={id}
                    onCheckedChange={onChange}
                />
            </div>
        </div>
    );
}
