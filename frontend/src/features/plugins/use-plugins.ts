import { useMutation, useQuery } from '@apollo/client/react';
import { useCallback } from 'react';

import { DeletePluginDocument, PluginsDocument, SetPluginEnabledDocument } from '@/graphql/types';
import { api, unwrapApiResponse } from '@/lib/axios';

export interface ImportedPlugin {
    id: number;
    name: string;
    profiles: string[];
    skills: string[];
    version: string;
    warnings: string[];
}

export function usePlugins() {
    const { data, error, refetch } = useQuery(PluginsDocument);
    const [deleteMutation] = useMutation(DeletePluginDocument, {
        awaitRefetchQueries: true,
        refetchQueries: [PluginsDocument],
    });
    const [enableMutation] = useMutation(SetPluginEnabledDocument);

    const importPlugin = useCallback(
        async (archive: File): Promise<ImportedPlugin> => {
            const form = new FormData();
            form.append('file', archive);

            const imported = unwrapApiResponse(
                await api.post<ImportedPlugin, FormData>('/plugins/', form, {
                    headers: { 'Content-Type': undefined },
                    timeout: 0,
                }),
            );

            // The plugin is stored by now, so a list that fails to load is not a failed import.
            await refetch().catch(() => undefined);

            return imported;
        },
        [refetch],
    );

    const deletePlugin = useCallback(
        (pluginId: string) => deleteMutation({ variables: { pluginId } }),
        [deleteMutation],
    );
    const enablePlugin = useCallback(
        (pluginId: string, enabled: boolean) => enableMutation({ variables: { enabled, pluginId } }),
        [enableMutation],
    );

    return { deletePlugin, enablePlugin, error, importPlugin, plugins: data?.plugins, refetch };
}
