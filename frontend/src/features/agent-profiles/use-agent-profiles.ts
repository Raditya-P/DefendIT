import { useApolloClient, useMutation, useQuery } from '@apollo/client/react';
import { useCallback, useMemo } from 'react';

import type { AgentProfileInput } from '@/graphql/types';

import {
    AgentProfileFileDocument,
    AgentProfilesDocument,
    AgentProfileSource,
    CreateAgentProfileDocument,
    DeleteAgentProfileDocument,
    ImportAgentProfileDocument,
    SetAgentProfileEnabledDocument,
    UpdateAgentProfileDocument,
} from '@/graphql/types';
import { translateKnown } from '@/lib/i18n';

// Profiles have no identifier of their own: one key can stand for several of them.
const REFETCH = { awaitRefetchQueries: true, refetchQueries: [AgentProfilesDocument] };

export function useAgentProfiles() {
    const client = useApolloClient();
    const { data, error, refetch } = useQuery(AgentProfilesDocument, { fetchPolicy: 'cache-and-network' });
    const [createMutation] = useMutation(CreateAgentProfileDocument, REFETCH);
    const [deleteMutation] = useMutation(DeleteAgentProfileDocument, REFETCH);
    const [importMutation] = useMutation(ImportAgentProfileDocument, REFETCH);
    const [switchMutation] = useMutation(SetAgentProfileEnabledDocument, REFETCH);
    const [updateMutation] = useMutation(UpdateAgentProfileDocument, REFETCH);

    const exportProfile = useCallback(
        async (key: string, plugin: null | string): Promise<string> => {
            const reply = await client.query({
                fetchPolicy: 'no-cache',
                query: AgentProfileFileDocument,
                variables: { key, plugin },
            });

            return reply.data!.agentProfileFile;
        },
        [client],
    );

    const actions = useMemo(
        () => ({
            createProfile: (input: AgentProfileInput) => createMutation({ variables: { input } }),
            deleteProfile: (key: string) => deleteMutation({ variables: { key } }),
            importProfile: async (content: string) => {
                const reply = await importMutation({ variables: { content } });

                return reply.data!.importAgentProfile;
            },
            setProfileEnabled: async (key: string, enabled: boolean) => {
                const reply = await switchMutation({ variables: { enabled, key } });

                return reply.data!.setAgentProfileEnabled;
            },
            updateProfile: (key: string, input: AgentProfileInput) => updateMutation({ variables: { input, key } }),
        }),
        [createMutation, deleteMutation, importMutation, switchMutation, updateMutation],
    );

    const profiles = useMemo(
        () =>
            data?.agentProfiles.map((profile) =>
                profile.source === AgentProfileSource.BuiltIn
                    ? {
                          ...profile,
                          description: translateKnown(profile.description),
                          title: translateKnown(profile.title),
                      }
                    : profile,
            ),
        [data],
    );

    return {
        ...actions,
        error,
        exportProfile,
        profiles,
        refetch,
        tools: data?.agentProfileTools,
    };
}
