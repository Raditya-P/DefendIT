import { useMutation, useQuery } from '@apollo/client/react';
import { useCallback } from 'react';

import { FlowRunSettingsDocument, RunSettingsDefaultsDocument, UpdateFlowRunSettingsDocument } from '@/graphql/types';

import { type RunSettingsValues, toRunSettingsInput, toRunSettingsValues } from './run-settings';

/** The settings of an existing flow, read again each time the panel is opened. */
export function useFlowRunSettings(flowId: string, isWanted: boolean) {
    const { data, error, loading, refetch } = useQuery(FlowRunSettingsDocument, {
        fetchPolicy: 'cache-and-network',
        skip: !isWanted,
        variables: { flowId },
    });
    const [updateMutation] = useMutation(UpdateFlowRunSettingsDocument);

    const update = useCallback(
        (values: RunSettingsValues) => updateMutation({ variables: { flowId, input: toRunSettingsInput(values) } }),
        [flowId, updateMutation],
    );

    const settings = data?.flow.runSettings;

    return {
        error,
        isLoading: loading && !settings,
        refetch,
        update,
        values: settings ? toRunSettingsValues(settings) : undefined,
    };
}

/** The values of the installation, asked for once the panel that shows them is open. */
export function useRunSettingsDefaults(isWanted: boolean) {
    const { data, error, loading, refetch } = useQuery(RunSettingsDefaultsDocument, { skip: !isWanted });

    return { defaults: data?.runSettingsDefaults, error, isLoading: loading, refetch };
}
