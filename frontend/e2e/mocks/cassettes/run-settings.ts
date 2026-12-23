import type { ResultOf } from '@graphql-typed-document-node/core';

import type { FlowRunSettingsDocument, RunSettingsDefaultsDocument } from '@/graphql/types';

import { ContextPreset } from '@/graphql/types';

import { entity } from '../cassette.ts';

export const runSettingsDefaults: ResultOf<typeof RunSettingsDefaultsDocument> = {
    runSettingsDefaults: entity('RunSettings', {
        concurrentSubagents: 3,
        contextPreset: ContextPreset.Balanced,
        subtasksPerTask: 15,
        timeBudgetSeconds: 10800,
        verifyResults: true,
    }),
};

export const flowRunSettings = (
    flowId: string,
    subtasksPerTask?: number,
): ResultOf<typeof FlowRunSettingsDocument> => ({
    flow: entity('Flow', {
        id: flowId,
        runSettings: entity('FlowRunSettings', {
            concurrentSubagents: 3,
            concurrentSubagentsIsDefault: true,
            contextPreset: ContextPreset.Balanced,
            contextPresetIsDefault: true,
            subtasksPerTask: subtasksPerTask ?? 15,
            subtasksPerTaskIsDefault: subtasksPerTask === undefined,
            timeBudgetIsDefault: true,
            timeBudgetSeconds: 10800,
            verifyResults: true,
            verifyResultsIsDefault: true,
        }),
    }),
});
