import { Puzzle } from 'lucide-react';
import { useMemo, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { toast } from 'sonner';

import type { McpServerInput, PluginFragmentFragment } from '@/graphql/types';

import { AppHeader, AppHeaderActions, AppHeaderContent, AppHeaderTitle } from '@/components/layouts/app/app-header';
import ConfirmationDialog from '@/components/shared/confirmation-dialog';
import { ErrorState } from '@/components/shared/error-state';
import { LoadingState } from '@/components/shared/loading-state';
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from '@/components/ui/empty';
import { McpServerFormDialog } from '@/features/mcp-servers/mcp-server-form-dialog';
import { useMcpServers } from '@/features/mcp-servers/use-mcp-servers';
import { PluginCard, type PluginServer } from '@/features/plugins/plugin-card';
import { PluginImportAction } from '@/features/plugins/plugin-import-action';
import { usePlugins } from '@/features/plugins/use-plugins';
import { t } from '@/lib/i18n';
import { routes } from '@/lib/routes';

function SettingsPlugins() {
    const navigate = useNavigate();
    const { deletePlugin, enablePlugin, error, importPlugin, plugins, refetch } = usePlugins();
    const { createServer, servers } = useMcpServers();
    const [adding, setAdding] = useState<null | PluginServer>(null);
    const [deleting, setDeleting] = useState<null | PluginFragmentFragment>(null);
    const knownServerUrls = useMemo(() => new Set(servers?.map(({ url }) => url)), [servers]);

    const handleAddServer = async (input: McpServerInput) => {
        await createServer(input);
        toast.success(t('{name} added', { name: input.name }), {
            action: { label: t('Open'), onClick: () => navigate(routes.settings.mcpServers) },
            description: t('Allow its functions on the MCP servers page before the agents can use them.'),
        });
    };

    const handleDelete = async () => {
        if (!deleting) {
            return;
        }

        try {
            await deletePlugin(deleting.id);
            toast.success(t('Plugin deleted'));
        } catch (deleteError) {
            toast.error(t('Failed to delete the plugin'), { description: (deleteError as Error).message });
        }
    };

    return (
        <>
            <AppHeader>
                <AppHeaderContent>
                    <AppHeaderTitle icon={<Puzzle className="size-4 shrink-0" />}>{t('Plugins')}</AppHeaderTitle>
                </AppHeaderContent>
                <AppHeaderActions>
                    <PluginImportAction onImport={importPlugin} />
                </AppHeaderActions>
            </AppHeader>
            <div className="mx-auto flex w-full max-w-3xl flex-col gap-4 p-4">
                {plugins ? (
                    plugins.length > 0 ? (
                        plugins.map((plugin) => (
                            <PluginCard
                                key={plugin.id}
                                knownServerUrls={knownServerUrls}
                                onAddServer={setAdding}
                                onDelete={() => setDeleting(plugin)}
                                onEnable={(enabled) => enablePlugin(plugin.id, enabled)}
                                plugin={plugin}
                            />
                        ))
                    ) : (
                        <Empty>
                            <EmptyHeader>
                                <EmptyMedia variant="icon">
                                    <Puzzle />
                                </EmptyMedia>
                                <EmptyTitle>{t('No plugins yet')}</EmptyTitle>
                                <EmptyDescription>
                                    {t(
                                        'A plugin teaches the agents skills. Import a .zip or .tar.gz archive in the Agent Plugins format, from a source you trust.',
                                    )}
                                </EmptyDescription>
                            </EmptyHeader>
                        </Empty>
                    )
                ) : error ? (
                    <ErrorState
                        message={error.message}
                        onRetry={refetch}
                        title={t('Error loading plugins')}
                    />
                ) : (
                    <LoadingState title={t('Loading plugins...')} />
                )}
            </div>
            <McpServerFormDialog
                draft={adding}
                isOpen={!!adding}
                onClose={() => setAdding(null)}
                onSave={handleAddServer}
            />
            <ConfirmationDialog
                confirmText={t('Delete')}
                handleConfirm={handleDelete}
                handleOpenChange={(isOpen) => !isOpen && setDeleting(null)}
                isOpen={!!deleting}
                itemName={deleting?.title || deleting?.name}
                itemType={t('plugin')}
            />
        </>
    );
}

export default SettingsPlugins;
