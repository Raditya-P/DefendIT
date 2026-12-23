import { Blocks, Plus } from 'lucide-react';
import { useState } from 'react';
import { toast } from 'sonner';

import type { McpServerFragmentFragment } from '@/graphql/types';

import {
    AppHeader,
    AppHeaderAction,
    AppHeaderActions,
    AppHeaderContent,
    AppHeaderTitle,
} from '@/components/layouts/app/app-header';
import ConfirmationDialog from '@/components/shared/confirmation-dialog';
import { ErrorState } from '@/components/shared/error-state';
import { LoadingState } from '@/components/shared/loading-state';
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from '@/components/ui/empty';
import { McpBundledServers } from '@/features/mcp-servers/mcp-bundled-servers';
import { McpServerCard } from '@/features/mcp-servers/mcp-server-card';
import { McpServerFormDialog } from '@/features/mcp-servers/mcp-server-form-dialog';
import { keepMcpServer } from '@/features/mcp-servers/mcp-server-schema';
import { useMcpGatewayServers, useMcpServers } from '@/features/mcp-servers/use-mcp-servers';
import { t } from '@/lib/i18n';

function SettingsMcpServers() {
    const { allowTools, checkServer, createServer, deleteServer, error, refetch, servers, updateServer } =
        useMcpServers();
    const { gatewayServers, isChecking, recheck } = useMcpGatewayServers();
    const [isAdding, setIsAdding] = useState(false);
    const [editing, setEditing] = useState<McpServerFragmentFragment | null>(null);
    const [deleting, setDeleting] = useState<McpServerFragmentFragment | null>(null);

    const closeForm = () => {
        setIsAdding(false);
        setEditing(null);
    };

    const handleDelete = async () => {
        if (!deleting) {
            return;
        }

        try {
            await deleteServer(deleting.id);
            toast.success(t('MCP server deleted'));
        } catch (deleteError) {
            toast.error(t('Failed to delete the MCP server'), { description: (deleteError as Error).message });
        }
    };

    const bundled = servers && (
        <McpBundledServers
            gatewayServers={gatewayServers}
            isChecking={isChecking}
            onAdd={createServer}
            onCheck={() => void recheck()}
            servers={servers}
        />
    );

    return (
        <>
            <AppHeader>
                <AppHeaderContent>
                    <AppHeaderTitle icon={<Blocks className="size-4 shrink-0" />}>{t('MCP servers')}</AppHeaderTitle>
                </AppHeaderContent>
                <AppHeaderActions>
                    <AppHeaderAction
                        icon={<Plus />}
                        label={t('Add server')}
                        onClick={() => setIsAdding(true)}
                    />
                </AppHeaderActions>
            </AppHeader>
            <div className="mx-auto flex w-full max-w-3xl flex-col gap-4 p-4">
                {servers ? (
                    servers.length > 0 ? (
                        <>
                            {servers.map((server) => (
                                <McpServerCard
                                    key={server.id}
                                    onAllow={(fingerprints) => allowTools(server.id, fingerprints)}
                                    onCheck={() => checkServer(server.id)}
                                    onDelete={() => setDeleting(server)}
                                    onEdit={() => setEditing(server)}
                                    onEnable={(enabled) =>
                                        updateServer(server.id, { ...keepMcpServer(server), enabled })
                                    }
                                    server={server}
                                />
                            ))}
                            {bundled}
                        </>
                    ) : (
                        <>
                            {bundled}
                            <Empty>
                                <EmptyHeader>
                                    <EmptyMedia variant="icon">
                                        <Blocks />
                                    </EmptyMedia>
                                    <EmptyTitle>{t('No MCP servers yet')}</EmptyTitle>
                                    <EmptyDescription>
                                        {t(
                                            'Add a server that speaks the Model Context Protocol to give the agents its functions.',
                                        )}
                                    </EmptyDescription>
                                </EmptyHeader>
                            </Empty>
                        </>
                    )
                ) : error ? (
                    <ErrorState
                        message={error.message}
                        onRetry={refetch}
                        title={t('Error loading MCP servers')}
                    />
                ) : (
                    <LoadingState title={t('Loading MCP servers...')} />
                )}
            </div>
            <McpServerFormDialog
                isOpen={isAdding || !!editing}
                onClose={closeForm}
                onSave={(input) => (editing ? updateServer(editing.id, input) : createServer(input))}
                server={editing}
            />
            <ConfirmationDialog
                confirmText={t('Delete')}
                handleConfirm={handleDelete}
                handleOpenChange={(isOpen) => !isOpen && setDeleting(null)}
                isOpen={!!deleting}
                itemName={deleting?.name}
                itemType={t('MCP server')}
            />
        </>
    );
}

export default SettingsMcpServers;
