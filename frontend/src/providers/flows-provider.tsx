import { useApolloClient, useMutation, useQuery, useSubscription } from '@apollo/client/react';
import { createContext, useCallback, useContext, useMemo } from 'react';
import { toast } from 'sonner';

import type { FlowFormValues } from '@/features/flows/flow-form';
import type { FlowFragmentFragment, FlowsQuery } from '@/graphql/types';

import { hasOwnRunSettings, type RunSettingsValues, toRunSettingsInput } from '@/features/run-settings/run-settings';
import {
    CreateAssistantDocument,
    CreateFlowDocument,
    DeleteFlowDocument,
    FinishFlowDocument,
    FlowCreatedDocument,
    FlowDeletedDocument,
    FlowsDocument,
    FlowUpdatedDocument,
    StatusType,
} from '@/graphql/types';
import { t } from '@/lib/i18n';
import { Log } from '@/lib/log';

export type Flow = FlowFragmentFragment;

const LOST_ANSWER_CHECKS = 10;
const LOST_ANSWER_CHECK_INTERVAL_MS = 2000;

interface FlowsContextValue {
    createFlow: (values: FlowFormValues, runSettings?: RunSettingsValues) => Promise<null | string>;
    createFlowWithAssistant: (values: FlowFormValues, runSettings?: RunSettingsValues) => Promise<null | string>;
    deleteFlow: (flow: Flow) => Promise<boolean>;
    finishFlow: (flow: Flow) => Promise<boolean>;
    flows: Array<Flow>;
    flowsData: FlowsQuery | undefined;
    flowsError: Error | undefined;
    isLoading: boolean;
    refetch: () => unknown;
}

const FlowsContext = createContext<FlowsContextValue | undefined>(undefined);

interface FlowsProviderProps {
    children: React.ReactNode;
}

export function FlowsProvider({ children }: FlowsProviderProps) {
    const {
        data: flowsData,
        error: flowsError,
        loading,
        refetch,
    } = useQuery(FlowsDocument, {
        notifyOnNetworkStatusChange: true,
    });

    const flows = useMemo(() => flowsData?.flows ?? [], [flowsData?.flows]);
    // Full-page spinner only while there's nothing to show yet: a background refetch
    // (reconnect sweep) keeps the rendered list, and a retry after a failed initial load
    // shows the spinner rather than flashing the "No flows found" empty state.
    const isLoading = loading && flows.length === 0;

    useSubscription(FlowCreatedDocument);
    useSubscription(FlowDeletedDocument);
    useSubscription(FlowUpdatedDocument);

    const [createFlowMutation] = useMutation(CreateFlowDocument);
    const [createAssistantMutation] = useMutation(CreateAssistantDocument);
    const [deleteFlowMutation] = useMutation(DeleteFlowDocument);
    const [finishFlowMutation] = useMutation(FinishFlowDocument);

    const client = useApolloClient();

    // Removing a sandbox changes the networks of the Docker host, and Chrome on that host then drops
    // the requests it has open. The server still carries them out, so its records decide.
    const isDoneWithoutAnswer = useCallback(
        async (error: unknown, isDone: (flows: Flow[]) => boolean) => {
            // What fetch rejects with when no answer came.
            if (!(error instanceof TypeError)) {
                return false;
            }

            for (let check = 0; check < LOST_ANSWER_CHECKS; check += 1) {
                await new Promise((resolve) => setTimeout(resolve, LOST_ANSWER_CHECK_INTERVAL_MS));

                try {
                    const { data } = await client.query({ fetchPolicy: 'no-cache', query: FlowsDocument });

                    if (data?.flows && isDone(data.flows)) {
                        return true;
                    }
                } catch {
                    Log.warn('Could not check what became of the flow');
                }
            }

            return false;
        },
        [client],
    );

    const createFlow = useCallback(
        async (values: FlowFormValues, runSettings?: RunSettingsValues) => {
            const { message, providerName, resourceIds } = values;

            const input = message.trim();
            const modelProvider = providerName.trim();

            if (!input || !modelProvider) {
                return null;
            }

            try {
                const { data } = await createFlowMutation({
                    variables: {
                        input,
                        modelProvider,
                        resourceIds: resourceIds?.length ? resourceIds : undefined,
                        runSettings:
                            runSettings && hasOwnRunSettings(runSettings) ? toRunSettingsInput(runSettings) : undefined,
                    },
                });

                if (data?.createFlow?.id) {
                    return data.createFlow.id;
                }

                return null;
            } catch (error) {
                const description = error instanceof Error ? error.message : t('An error occurred while creating flow');
                toast.error(t('Failed to create flow'), {
                    description,
                });
                Log.error('Error creating flow:', error);

                return null;
            }
        },
        [createFlowMutation],
    );

    const createFlowWithAssistant = useCallback(
        async (values: FlowFormValues, runSettings?: RunSettingsValues) => {
            const { message, providerName, resourceIds, useAgents } = values;

            const input = message.trim();
            const modelProvider = providerName.trim();

            if (!input || !modelProvider) {
                return null;
            }

            try {
                const { data } = await createAssistantMutation({
                    variables: {
                        flowId: '0',
                        input,
                        modelProvider,
                        resourceIds: resourceIds?.length ? resourceIds : undefined,
                        runSettings:
                            runSettings && hasOwnRunSettings(runSettings) ? toRunSettingsInput(runSettings) : undefined,
                        useAgents,
                    },
                });

                if (data?.createAssistant?.flow?.id) {
                    return data.createAssistant.flow.id;
                }

                return null;
            } catch (error) {
                const description =
                    error instanceof Error ? error.message : t('An error occurred while creating assistant');
                toast.error(t('Failed to create assistant'), {
                    description,
                });
                Log.error('Error creating assistant:', error);

                return null;
            }
        },
        [createAssistantMutation],
    );

    const deleteFlow = useCallback(
        async (flow: Flow) => {
            const { id: flowId, title } = flow;

            if (!flowId) {
                return false;
            }

            const flowDescription = `${title || t('Unknown')} (ID: ${flowId})`;

            const loadingToastId = toast.loading(t('Deleting flow...'), {
                description: flowDescription,
            });

            try {
                await deleteFlowMutation({
                    variables: { flowId },
                }).catch(async (error: unknown) => {
                    if (!(await isDoneWithoutAnswer(error, (current) => current.every(({ id }) => id !== flowId)))) {
                        throw error;
                    }
                });

                toast.success(t('Flow deleted successfully'), {
                    description: flowDescription,
                    id: loadingToastId,
                });

                return true;
            } catch (error) {
                const errorMessage =
                    error instanceof Error ? error.message : t('An error occurred while deleting flow');
                toast.error(errorMessage, {
                    description: flowDescription,
                    id: loadingToastId,
                });
                Log.error('Error deleting flow:', error);

                return false;
            }
        },
        [deleteFlowMutation, isDoneWithoutAnswer],
    );

    const finishFlow = useCallback(
        async (flow: Flow) => {
            const { id: flowId, title } = flow;

            if (!flowId) {
                return false;
            }

            const flowDescription = `${title || t('Unknown')} (ID: ${flowId})`;

            const loadingToastId = toast.loading(t('Finishing flow...'), {
                description: flowDescription,
            });

            try {
                await finishFlowMutation({
                    variables: { flowId },
                }).catch(async (error: unknown) => {
                    const isFinished = (current: Flow[]) =>
                        current.some(({ id, status }) => id === flowId && status === StatusType.Finished);

                    if (!(await isDoneWithoutAnswer(error, isFinished))) {
                        throw error;
                    }
                });

                toast.success(t('Flow finished successfully'), {
                    description: flowDescription,
                    id: loadingToastId,
                });

                return true;
            } catch (error) {
                const errorMessage =
                    error instanceof Error ? error.message : t('An error occurred while finishing flow');
                toast.error(errorMessage, {
                    description: flowDescription,
                    id: loadingToastId,
                });
                Log.error('Error finishing flow:', error);

                return false;
            }
        },
        [finishFlowMutation, isDoneWithoutAnswer],
    );

    const value = useMemo(
        () => ({
            createFlow,
            createFlowWithAssistant,
            deleteFlow,
            finishFlow,
            flows,
            flowsData,
            flowsError,
            isLoading,
            refetch,
        }),
        [createFlow, createFlowWithAssistant, deleteFlow, finishFlow, flows, flowsData, flowsError, isLoading, refetch],
    );

    return <FlowsContext.Provider value={value}>{children}</FlowsContext.Provider>;
}

export function useFlows() {
    const context = useContext(FlowsContext);

    if (context === undefined) {
        throw new Error('useFlows must be used within FlowsProvider');
    }

    return context;
}
