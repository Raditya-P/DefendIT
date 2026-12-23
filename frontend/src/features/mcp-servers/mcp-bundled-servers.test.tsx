import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { toast } from 'sonner';
import { afterEach, describe, expect, it, vi } from 'vitest';

import { McpGatewayStatus, McpTransport } from '@/graphql/types';

import { McpBundledServers } from './mcp-bundled-servers';

vi.mock('sonner', () => ({ toast: { error: vi.fn(), success: vi.fn() } }));

type Props = Parameters<typeof McpBundledServers>[0];

const gatewayServer = (overrides: Partial<Props['gatewayServers'][number]> = {}): Props['gatewayServers'][number] => ({
    credential: '',
    description: 'Open ports of hosts.',
    name: 'shodan',
    status: McpGatewayStatus.Ready,
    title: 'Shodan',
    url: 'http://mcp-gateway:8000/shodan/mcp',
    ...overrides,
});

const renderServers = (props: Partial<Props> = {}) => {
    const onAdd = vi.fn().mockResolvedValue({});
    const onCheck = vi.fn();
    const view = render(
        <McpBundledServers
            gatewayServers={[gatewayServer()]}
            isChecking={false}
            onAdd={onAdd}
            onCheck={onCheck}
            servers={[]}
            {...props}
        />,
    );

    return { ...view, onAdd, onCheck };
};

afterEach(() => vi.clearAllMocks());

describe('McpBundledServers', () => {
    it('shows nothing without a gateway', () => {
        expect(renderServers({ gatewayServers: [] }).container).toBeEmptyDOMElement();
    });

    it('shows nothing when every server is added', () => {
        const servers = [{ url: 'http://mcp-gateway:8000/shodan/mcp' }];

        expect(renderServers({ servers }).container).toBeEmptyDOMElement();
    });

    it('leaves out only the server with an added address', () => {
        renderServers({
            gatewayServers: [
                gatewayServer(),
                gatewayServer({ name: 'github', title: 'GitHub', url: 'http://mcp-gateway:8000/github/mcp' }),
            ],
            servers: [{ url: 'http://mcp-gateway:8000/shodan/mcp' }],
        });

        expect(screen.getByRole('button', { name: 'Add GitHub' })).toBeEnabled();
        expect(screen.queryByRole('button', { name: 'Add Shodan' })).not.toBeInTheDocument();
        expect(screen.queryByRole('button', { name: 'Check again' })).not.toBeInTheDocument();
    });

    it('adds a ready server with the values of the gateway', async () => {
        const { onAdd } = renderServers();

        await userEvent.click(screen.getByRole('button', { name: 'Add Shodan' }));

        expect(onAdd).toHaveBeenCalledWith({
            description: 'Open ports of hosts.',
            enabled: true,
            headers: [],
            name: 'shodan',
            transport: McpTransport.StreamableHttp,
            url: 'http://mcp-gateway:8000/shodan/mcp',
        });
        await waitFor(() =>
            expect(toast.success).toHaveBeenCalledWith('Added. Now choose the functions agents may use.'),
        );
    });

    it('shows why the server refused to add it', async () => {
        renderServers({ onAdd: vi.fn().mockRejectedValue(new Error('name is taken')) });

        await userEvent.click(screen.getByRole('button', { name: 'Add Shodan' }));

        await waitFor(() =>
            expect(toast.error).toHaveBeenCalledWith('Failed to add Shodan', { description: 'name is taken' }),
        );
        expect(toast.success).not.toHaveBeenCalled();
    });

    it('names the missing variable of a server that is off and offers no Add', async () => {
        const { onCheck } = renderServers({
            gatewayServers: [gatewayServer({ credential: 'MCP_SHODAN_API_KEY', status: McpGatewayStatus.Off })],
        });

        expect(screen.getByText('Off')).toBeInTheDocument();
        expect(screen.getByText('MCP_SHODAN_API_KEY').tagName).toBe('CODE');
        expect(screen.queryByRole('button', { name: 'Add Shodan' })).not.toBeInTheDocument();

        await userEvent.click(screen.getByRole('button', { name: 'Check again' }));

        expect(onCheck).toHaveBeenCalledOnce();
    });

    it.each([
        [McpGatewayStatus.Failing, 'Still starting'],
        [McpGatewayStatus.Unreachable, 'The gateway does not answer'],
    ])('disables Add for a %s server', (status, message) => {
        renderServers({ gatewayServers: [gatewayServer({ status })] });

        expect(screen.getByText(message)).toBeInTheDocument();
        expect(screen.getByRole('button', { name: 'Add Shodan' })).toBeDisabled();
        expect(screen.getByRole('button', { name: 'Check again' })).toBeEnabled();
    });
});
