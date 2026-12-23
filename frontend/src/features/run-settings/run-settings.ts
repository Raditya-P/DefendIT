import type { FlowRunSettingsFragmentFragment, RunSettingsInput } from '@/graphql/types';

import { ContextPreset } from '@/graphql/types';
import { t } from '@/lib/i18n';

export const MAX_TIME_BUDGET_MINUTES = 30 * 24 * 60;
export const MAX_SUBTASKS_PER_TASK = 50;
export const MAX_CONCURRENT_SUBAGENTS = 8;

export const contextPresetLabels: Record<ContextPreset, { description: string; label: string }> = {
    [ContextPreset.Balanced]: { description: t('The usual amount of history'), label: t('Balanced') },
    [ContextPreset.Compact]: { description: t('Less history, for small or expensive models'), label: t('Compact') },
    [ContextPreset.Extended]: { description: t('More history, for models with room for it'), label: t('Extended') },
};

export interface RunSettingsDefaults {
    concurrentSubagents: number;
    contextPreset: ContextPreset;
    subtasksPerTask: number;
    timeBudgetSeconds: number;
    verifyResults: boolean;
}

/** What the owner has set; a value that is absent stands for the installation's one. */
export type RunSettingsValues = {
    [Key in keyof RunSettingsDefaults]?: RunSettingsDefaults[Key];
};

export const hasOwnRunSettings = (values: RunSettingsValues): boolean =>
    Object.values(values).some((value) => value !== undefined);

export const toRunSettingsInput = (values: RunSettingsValues): RunSettingsInput => ({
    concurrentSubagents: values.concurrentSubagents,
    contextPreset: values.contextPreset,
    subtasksPerTask: values.subtasksPerTask,
    timeBudgetSeconds: values.timeBudgetSeconds,
    verifyResults: values.verifyResults,
});

export const toRunSettingsValues = (settings: FlowRunSettingsFragmentFragment): RunSettingsValues => ({
    concurrentSubagents: settings.concurrentSubagentsIsDefault ? undefined : settings.concurrentSubagents,
    contextPreset: settings.contextPresetIsDefault ? undefined : settings.contextPreset,
    subtasksPerTask: settings.subtasksPerTaskIsDefault ? undefined : settings.subtasksPerTask,
    timeBudgetSeconds: settings.timeBudgetIsDefault ? undefined : settings.timeBudgetSeconds,
    verifyResults: settings.verifyResultsIsDefault ? undefined : settings.verifyResults,
});

export const secondsToMinutes = (seconds: number): number => Math.round((seconds / 60) * 100) / 100;

/** The number in a field, or null when it is not a whole number within the bounds. */
export const parseWholeNumber = (text: string, min: number, max: number): null | number => {
    const value = Number(text);

    return text.trim() !== '' && Number.isInteger(value) && value >= min && value <= max ? value : null;
};
