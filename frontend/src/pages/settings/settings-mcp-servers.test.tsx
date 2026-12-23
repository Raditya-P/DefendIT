import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { toast } from 'sonner';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import type { McpServerFragmentFragment } from '@/graphql/types';

import { SidebarProvider } from '@/components/ui/sidebar';
import { mcpServer, mcpTool } from '@/test-utils/mcp';

import SettingsMcpServers from './settings-mcp-servers';

const state = vi.hoisted(() => ({
    allowTools: vi.fn(),
    checkServer: vi.fn(),
    createServer: vi.fn(),
    deleteServer: vi.fn(),
    error: undefined as Error | undefined,
    refetch: vi.fn(),
    servers: [] as McpServerFragmentFragment[] | undefined,
    updateServer: vi.fn(),
}));

vi.mock('@/features/mcp-servers/use-mcp-servers', () => ({
    useMcpGatewayServers: () => ({ gatewayServers: [], isChecking: false, recheck: vi.fn() }),
    useMcpServers: () => state,
}));
vi.mock('sonner', () => ({ toast: { error: vi.fn(), success: vi.fn() } }));

const setup = () => {
    const user = userEvent.setup({ delay: null });
    const { rerender } = render(<SettingsMcpServers />, { wrapper: SidebarProvider });

    return { rerender: () => rerender(<SettingsMcpServers />), user };
};

beforeEach(() => {
    vi.clearAllMocks();
    Object.assign(state, { error: undefined, servers: [mcpServer()] });

    for (const action of ['allowTools', 'checkServer', 'createServer', 'deleteServer', 'updateServer'] as const) {
        state[action].mockResolvedValue({});
    }
});

describe('SettingsMcpServers', () => {
    it('explains an empty list and a failed one', () => {
        state.servers = [];
        const { rerender } = setup();
        expect(screen.getByText('No MCP servers yet')).toBeInTheDocument();

        Object.assign(state, { error: new Error('no connection'), servers: undefined });
        rerender();
        expect(screen.getByRole('alert')).toHaveTextContent('no connection');
    });

    it('adds a server with its credentials', async () => {
        const { user } = setup();

        await user.click(screen.getByRole('button', { name: 'Add server' }));
        const dialog = screen.getByRole('dialog');
        await user.click(within(dialog).getByRole('button', { name: 'Add server' }));
        expect(within(dialog).getByText('Address is required')).toBeInTheDocument();
        expect(state.createServer).not.toHaveBeenCalled();

        await user.type(within(dialog).getByRole('textbox', { name: 'Name' }), 'proxy');
        await user.type(within(dialog).getByRole('textbox', { name: 'Address' }), 'https://proxy.example.com/mcp');
        await user.click(within(dialog).getByRole('button', { name: 'Add header' }));
        await user.type(within(dialog).getByLabelText('Name of header 1'), 'X-Key');
        await user.type(within(dialog).getByLabelText('Value of header 1'), 'k-1');
        await user.click(within(dialog).getByRole('button', { name: 'Add server' }));

        await waitFor(() =>
            expect(state.createServer).toHaveBeenCalledExactlyOnceWith({
                description: '',
                enabled: true,
                headers: [{ name: 'X-Key', value: 'k-1' }],
                name: 'proxy',
                transport: 'streamable_http',
                url: 'https://proxy.example.com/mcp',
            }),
        );
        await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    });

    it('keeps the form open with the reason when the server is refused', async () => {
        state.updateServer.mockRejectedValue(new Error('you already have an MCP server with this name'));
        const { user } = setup();

        await user.click(screen.getByRole('button', { name: 'Edit burp' }));
        await user.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Save server' }));

        await waitFor(() =>
            expect(toast.error).toHaveBeenCalledExactlyOnceWith('Failed to save the MCP server', {
                description: 'you already have an MCP server with this name',
            }),
        );
        expect(screen.getByRole('dialog')).toBeInTheDocument();
    });

    it('edits a server without touching the stored credentials', async () => {
        state.servers = [mcpServer({ enabled: false })];
        const { user } = setup();

        await user.click(screen.getByRole('button', { name: 'Edit burp' }));
        const dialog = screen.getByRole('dialog');
        expect(within(dialog).getByLabelText('Value of header 1')).toHaveValue('');
        await user.clear(within(dialog).getByRole('textbox', { name: 'Name' }));
        await user.type(within(dialog).getByRole('textbox', { name: 'Name' }), 'proxy');
        await user.click(within(dialog).getByRole('button', { name: 'Save server' }));

        await waitFor(() =>
            expect(state.updateServer).toHaveBeenCalledExactlyOnceWith(
                '5',
                expect.objectContaining({ enabled: false, headers: [{ name: 'Authorization' }], name: 'proxy' }),
            ),
        );
    });

    it('switches a server off and nothing else', async () => {
        const { user } = setup();

        await user.click(screen.getByRole('switch', { name: 'Use burp' }));

        expect(state.updateServer).toHaveBeenCalledExactlyOnceWith('5', {
            description: 'The proxy of the team.',
            enabled: false,
            headers: [{ name: 'Authorization' }],
            name: 'burp',
            transport: 'streamable_http',
            url: 'https://mcp.example.com/mcp',
        });
    });

    it('allows exactly the functions the user selected', async () => {
        state.servers = [
            mcpServer({
                tools: [
                    mcpTool({ allowed: true, fingerprint: 'f-scan', name: 'scan' }),
                    mcpTool({ changed: true, fingerprint: 'f-stop', name: 'stop' }),
                    mcpTool({ fingerprint: 'f-list', name: 'list' }),
                ],
            }),
        ];
        const { user } = setup();

        expect(screen.getByText('1 of 3 functions allowed')).toBeInTheDocument();
        expect(screen.getByRole('checkbox', { name: 'Allow scan' })).toBeChecked();
        expect(screen.getByRole('checkbox', { name: 'Allow stop' })).not.toBeChecked();
        expect(screen.getByText('Changed since you allowed it')).toBeInTheDocument();
        expect(screen.getByRole('button', { name: 'Save allowed functions' })).toBeDisabled();

        await user.click(screen.getByRole('checkbox', { name: 'Allow scan' }));
        await user.click(screen.getByRole('checkbox', { name: 'Allow list' }));
        await user.click(screen.getByRole('button', { name: 'Save allowed functions' }));

        await waitFor(() => expect(state.allowTools).toHaveBeenCalledExactlyOnceWith('5', ['f-list']));
    });

    it('drops a selection the server has overtaken', async () => {
        const { rerender, user } = setup();
        await user.click(screen.getByRole('checkbox', { name: 'Allow scan' }));

        state.servers = [mcpServer({ tools: [mcpTool({ description: 'Deletes one host.', fingerprint: 'f-other' })] })];
        rerender();

        expect(screen.getByText('Deletes one host.')).toBeInTheDocument();
        expect(screen.getByRole('checkbox', { name: 'Allow scan' })).not.toBeChecked();
    });

    it('shows why a server cannot be reached and checks it again', async () => {
        state.servers = [mcpServer({ error: 'connection refused', tools: [] })];
        const { user } = setup();

        expect(screen.getByRole('status')).toHaveTextContent('connection refused');
        expect(screen.queryByText('The server offers no functions.')).not.toBeInTheDocument();
        expect(screen.queryByText('0 of 0 functions allowed')).not.toBeInTheDocument();
        await user.click(screen.getByRole('button', { name: 'Check burp again' }));

        expect(state.checkServer).toHaveBeenCalledExactlyOnceWith('5');
    });

    it('deletes a server after a confirmation', async () => {
        const { user } = setup();

        await user.click(screen.getByRole('button', { name: 'Delete burp' }));
        expect(state.deleteServer).not.toHaveBeenCalled();
        await user.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Delete' }));

        await waitFor(() => expect(state.deleteServer).toHaveBeenCalledExactlyOnceWith('5'));
    });
});
