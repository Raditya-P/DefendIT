import { Plus, RefreshCw } from 'lucide-react';
import { useState } from 'react';
import { toast } from 'sonner';

import type { McpGatewayServersQuery, McpServerFragmentFragment, McpServerInput } from '@/graphql/types';

import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card } from '@/components/ui/card';
import { Spinner } from '@/components/ui/spinner';
import { McpGatewayStatus, McpTransport } from '@/graphql/types';
import { t, tNodes, translateKnown } from '@/lib/i18n';

type GatewayServer = McpGatewayServersQuery['mcpGatewayServers'][number];

interface McpBundledServersProps {
    gatewayServers: GatewayServer[];
    isChecking: boolean;
    onAdd: (input: McpServerInput) => Promise<unknown>;
    onCheck: () => void;
    servers: Pick<McpServerFragmentFragment, 'url'>[];
}

export function McpBundledServers({ gatewayServers, isChecking, onAdd, onCheck, servers }: McpBundledServersProps) {
    const addable = gatewayServers.filter(({ url }) => !servers.some((server) => server.url === url));

    if (addable.length === 0) {
        return null;
    }

    return (
        <section
            aria-labelledby="mcp-bundled-servers"
            className="flex flex-col gap-2"
        >
            <div className="flex min-h-8 items-center justify-between gap-2">
                <h2
                    className="text-sm font-medium"
                    id="mcp-bundled-servers"
                >
                    {t('Bundled servers')}
                </h2>
                {addable.some(({ status }) => status !== McpGatewayStatus.Ready) && (
                    <Button
                        disabled={isChecking}
                        onClick={onCheck}
                        size="sm"
                        variant="ghost"
                    >
                        {isChecking ? <Spinner variant="circle" /> : <RefreshCw />}
                        {t('Check again')}
                    </Button>
                )}
            </div>
            <ul className="flex flex-col gap-2">
                {addable.map((server) => (
                    <BundledServer
                        key={server.name}
                        onAdd={onAdd}
                        server={server}
                    />
                ))}
            </ul>
        </section>
    );
}

function BundledServer({ onAdd, server }: { onAdd: McpBundledServersProps['onAdd']; server: GatewayServer }) {
    const [isAdding, setIsAdding] = useState(false);
    const { credential, description, name, status, title, url } = server;

    const add = async () => {
        setIsAdding(true);

        try {
            await onAdd({
                description,
                enabled: true,
                headers: [],
                name,
                transport: McpTransport.StreamableHttp,
                url,
            });
            toast.success(t('Added. Now choose the functions agents may use.'));
        } catch (error) {
            toast.error(t('Failed to add {name}', { name: title }), { description: (error as Error).message });
        } finally {
            setIsAdding(false);
        }
    };

    return (
        <li>
            <Card className="flex flex-row items-start gap-2 p-3">
                <div className="flex min-w-0 flex-1 flex-col gap-1.5">
                    <span className="flex flex-wrap items-center gap-1.5">
                        <span className="text-sm font-medium wrap-break-word">{title}</span>
                        {status === McpGatewayStatus.Off && <Badge variant="outline">{t('Off')}</Badge>}
                    </span>
                    <p className="text-muted-foreground text-xs">{translateKnown(description)}</p>
                    {status === McpGatewayStatus.Off && (
                        <p className="text-xs wrap-anywhere">
                            {tNodes('Set {credential} in .env and recreate the gateway container', {
                                credential: <code className="font-mono">{credential}</code>,
                            })}
                        </p>
                    )}
                    {status === McpGatewayStatus.Failing && <p className="text-xs">{t('Still starting')}</p>}
                    {status === McpGatewayStatus.Unreachable && (
                        <p className="text-destructive text-xs">{t('The gateway does not answer')}</p>
                    )}
                </div>
                {status !== McpGatewayStatus.Off && (
                    <Button
                        aria-label={t('Add {name}', { name: title })}
                        disabled={isAdding || status !== McpGatewayStatus.Ready}
                        onClick={add}
                        size="sm"
                        variant="outline"
                    >
                        {isAdding ? <Spinner variant="circle" /> : <Plus />}
                        {t('Add')}
                    </Button>
                )}
            </Card>
        </li>
    );
}
