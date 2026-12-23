import { useMutation, useQuery } from '@apollo/client/react';
import { useMemo } from 'react';

import type { McpServerInput } from '@/graphql/types';

import {
    AllowMcpToolsDocument,
    CheckMcpServerDocument,
    CreateMcpServerDocument,
    DeleteMcpServerDocument,
    McpGatewayServersDocument,
    McpServersDocument,
    UpdateMcpServerDocument,
} from '@/graphql/types';

const REFETCH = { awaitRefetchQueries: true, refetchQueries: [McpServersDocument] };

/** The servers of the bundled gateway; none while unknown, after a failure or without a gateway. */
export function useMcpGatewayServers() {
    const { data, error, loading, refetch } = useQuery(McpGatewayServersDocument, {
        fetchPolicy: 'cache-and-network',
    });

    return { gatewayServers: error ? [] : (data?.mcpGatewayServers ?? []), isChecking: loading, recheck: refetch };
}

export function useMcpServers() {
    const { data, error, refetch } = useQuery(McpServersDocument);
    const [createMutation] = useMutation(CreateMcpServerDocument, REFETCH);
    const [deleteMutation] = useMutation(DeleteMcpServerDocument, REFETCH);
    const [updateMutation] = useMutation(UpdateMcpServerDocument);
    const [checkMutation] = useMutation(CheckMcpServerDocument);
    const [allowMutation] = useMutation(AllowMcpToolsDocument);

    const actions = useMemo(
        () => ({
            allowTools: (serverId: string, fingerprints: string[]) =>
                allowMutation({ variables: { fingerprints, serverId } }),
            checkServer: (serverId: string) => checkMutation({ variables: { serverId } }),
            createServer: (input: McpServerInput) => createMutation({ variables: { input } }),
            deleteServer: (serverId: string) => deleteMutation({ variables: { serverId } }),
            updateServer: (serverId: string, input: McpServerInput) =>
                updateMutation({ variables: { input, serverId } }),
        }),
        [allowMutation, checkMutation, createMutation, deleteMutation, updateMutation],
    );

    return { ...actions, error, refetch, servers: data?.mcpServers };
}
