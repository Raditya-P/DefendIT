import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router-dom';
import { toast } from 'sonner';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import type { PluginFragmentFragment } from '@/graphql/types';

import { SidebarProvider } from '@/components/ui/sidebar';
import { McpTransport } from '@/graphql/types';
import { mcpServer, plugin } from '@/test-utils/mcp';

import SettingsPlugins from './settings-plugins';

const state = vi.hoisted(() => ({
    createServer: vi.fn(),
    deletePlugin: vi.fn(),
    enablePlugin: vi.fn(),
    importPlugin: vi.fn(),
    plugins: [] as PluginFragmentFragment[],
    servers: [] as Array<{ url: string }>,
}));

vi.mock('@/features/plugins/use-plugins', () => ({ usePlugins: () => state }));
vi.mock('@/features/mcp-servers/use-mcp-servers', () => ({ useMcpServers: () => state }));
vi.mock('sonner', () => ({ toast: { error: vi.fn(), success: vi.fn(), warning: vi.fn() } }));

const setup = () => {
    const user = userEvent.setup({ applyAccept: false, delay: null });
    render(
        <MemoryRouter>
            <SidebarProvider>
                <SettingsPlugins />
            </SidebarProvider>
        </MemoryRouter>,
    );

    return user;
};

const suggested = {
    headerNames: ['X-Key'],
    name: 'burp',
    transport: McpTransport.Sse,
    url: 'https://mcp.example.com/sse',
};

beforeEach(() => {
    vi.clearAllMocks();
    Object.assign(state, { plugins: [plugin()], servers: [] });

    for (const action of ['createServer', 'deletePlugin', 'enablePlugin'] as const) {
        state[action].mockResolvedValue({});
    }
});

describe('SettingsPlugins', () => {
    it('shows what a plugin brings and what is left out', async () => {
        state.plugins = [plugin({ warnings: ['hooks.json is not used: DefendIT runs no hooks'] })];
        const user = setup();

        expect(screen.getByText('1 skill')).toBeInTheDocument();
        await user.click(screen.getByRole('button', { name: /^Recon Kit/ }));

        expect(screen.getByText('hooks.json is not used: DefendIT runs no hooks')).toBeInTheDocument();
        expect(screen.getByText('Instructions and 1 file')).toBeInTheDocument();
        expect(screen.getByText('scan.sh', { selector: 'li' })).toBeInTheDocument();
    });

    it('never links to a homepage that is not a web address', async () => {
        state.plugins = [plugin({ homepage: 'javascript:alert(1)' })];
        const user = setup();

        await user.click(screen.getByRole('button', { name: /^Recon Kit/ }));

        expect(screen.queryByRole('link', { name: 'Homepage' })).not.toBeInTheDocument();
    });

    it('imports an archive and names its skills', async () => {
        state.importPlugin.mockResolvedValue({ name: 'recon-kit', skills: ['scan'], version: '1.2.0', warnings: [] });
        const user = setup();
        const archive = new File(['zip'], 'recon.zip');

        await user.upload(screen.getByLabelText('Plugin archive'), archive);

        await waitFor(() => expect(state.importPlugin).toHaveBeenCalledExactlyOnceWith(archive));
        expect(toast.success).toHaveBeenCalledExactlyOnceWith('Imported recon-kit 1.2.0', {
            description: 'Skills: scan',
        });
    });

    it('warns about an imported plugin that is not used in full', async () => {
        state.importPlugin.mockResolvedValue({ name: 'kit', skills: [], version: '', warnings: ['hooks'] });
        const user = setup();

        await user.upload(screen.getByLabelText('Plugin archive'), new File(['zip'], 'kit.zip'));

        await waitFor(() =>
            expect(toast.warning).toHaveBeenCalledExactlyOnceWith('Imported kit', {
                description: 'Some parts of it are left out; the plugin lists them.',
            }),
        );
        expect(toast.success).not.toHaveBeenCalled();
    });

    it('passes on the reason the server refuses an archive', async () => {
        state.importPlugin.mockRejectedValue({
            response: { data: { msg: 'the archive has no plugin.json' }, status: 400 },
        });
        const user = setup();

        await user.upload(screen.getByLabelText('Plugin archive'), new File(['zip'], 'recon.zip'));

        await waitFor(() =>
            expect(toast.error).toHaveBeenCalledExactlyOnceWith('Plugin not imported', {
                description: 'the archive has no plugin.json',
            }),
        );
    });

    it('sends no archive the server would refuse for its size', async () => {
        const user = setup();
        const archive = new File(['zip'], 'recon.zip');
        Object.defineProperty(archive, 'size', { value: 10 * 1024 * 1024 + 1 });

        await user.upload(screen.getByLabelText('Plugin archive'), archive);

        expect(toast.error).toHaveBeenCalledOnce();
        expect(state.importPlugin).not.toHaveBeenCalled();
    });

    it('adds a server the plugin works with once the user has entered its credentials', async () => {
        state.plugins = [plugin({ servers: [suggested] })];
        const user = setup();

        await user.click(screen.getByRole('button', { name: /^Recon Kit/ }));
        await user.click(screen.getByRole('button', { name: 'Add MCP server burp' }));
        const dialog = screen.getByRole('dialog');
        await user.click(within(dialog).getByRole('button', { name: 'Add server' }));
        expect(within(dialog).getByText('Value is required')).toBeInTheDocument();
        await user.type(within(dialog).getByLabelText('Value of header 1'), 'k-1');
        await user.click(within(dialog).getByRole('button', { name: 'Add server' }));

        await waitFor(() =>
            expect(state.createServer).toHaveBeenCalledExactlyOnceWith({
                description: '',
                enabled: true,
                headers: [{ name: 'X-Key', value: 'k-1' }],
                name: 'burp',
                transport: 'sse',
                url: 'https://mcp.example.com/sse',
            }),
        );
    });

    it('marks a server the user already has', async () => {
        state.plugins = [plugin({ servers: [suggested] })];
        state.servers = [mcpServer({ url: 'https://mcp.example.com/sse' })];
        const user = setup();

        await user.click(screen.getByRole('button', { name: /^Recon Kit/ }));

        expect(screen.getByText('Added')).toBeInTheDocument();
        expect(screen.queryByRole('button', { name: 'Add MCP server burp' })).not.toBeInTheDocument();
    });

    it('switches a plugin off, and deletes it only after a confirmation', async () => {
        const user = setup();

        await user.click(screen.getByRole('switch', { name: 'Use Recon Kit' }));
        expect(state.enablePlugin).toHaveBeenCalledExactlyOnceWith('9', false);

        await user.click(screen.getByRole('button', { name: 'Delete Recon Kit' }));
        expect(state.deletePlugin).not.toHaveBeenCalled();
        await user.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Delete' }));
        await waitFor(() => expect(state.deletePlugin).toHaveBeenCalledExactlyOnceWith('9'));
    });
});
