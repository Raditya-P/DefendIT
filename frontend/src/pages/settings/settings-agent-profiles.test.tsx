import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router-dom';
import { toast } from 'sonner';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import type { AgentProfileFragmentFragment } from '@/graphql/types';

import { SidebarProvider } from '@/components/ui/sidebar';
import { AgentProfileModel, AgentProfileSource } from '@/graphql/types';

import SettingsAgentProfiles from './settings-agent-profiles';

const state = vi.hoisted(() => ({
    createProfile: vi.fn(),
    deleteProfile: vi.fn(),
    error: undefined as Error | undefined,
    exportProfile: vi.fn(),
    importProfile: vi.fn(),
    profiles: undefined as AgentProfileFragmentFragment[] | undefined,
    refetch: vi.fn(),
    setProfileEnabled: vi.fn(),
    tools: [{ description: 'Edits files.', group: 'Sandbox', name: 'file' }],
    updateProfile: vi.fn(),
}));

vi.mock('@/features/agent-profiles/use-agent-profiles', () => ({ useAgentProfiles: () => state }));
vi.mock('sonner', () => ({ toast: { error: vi.fn(), info: vi.fn(), success: vi.fn() } }));

const profile = (overrides: Partial<AgentProfileFragmentFragment> = {}): AgentProfileFragmentFragment => ({
    description: 'Tests the mainframe.',
    enabled: true,
    key: 'mainframe',
    maxToolCalls: null,
    model: AgentProfileModel.Coder,
    overridden: false,
    plugin: null,
    role: 'Probe it.',
    source: AgentProfileSource.User,
    subagents: [],
    title: 'Mainframe tester',
    tools: ['file'],
    updatedAt: null,
    ...overrides,
});

const builtIn = profile({ key: 'recon', source: AgentProfileSource.BuiltIn, title: 'Recon' });
const fromPlugin = profile({
    enabled: false,
    key: 'sap',
    plugin: 'erp-kit',
    source: AgentProfileSource.Plugin,
    title: 'SAP tester',
});

const setup = () => {
    const user = userEvent.setup({ applyAccept: false, delay: null });
    render(
        <MemoryRouter>
            <SidebarProvider>
                <SettingsAgentProfiles />
            </SidebarProvider>
        </MemoryRouter>,
    );

    return user;
};

beforeEach(() => {
    vi.clearAllMocks();
    Object.assign(state, { error: undefined, profiles: [builtIn, fromPlugin, profile()] });

    for (const action of ['createProfile', 'deleteProfile', 'updateProfile'] as const) {
        state[action].mockResolvedValue({});
    }
});

describe('SettingsAgentProfiles', () => {
    it('lists own, plugin and built-in profiles and searches them', async () => {
        const user = setup();

        expect(screen.getAllByRole('heading', { level: 2 }).map(({ textContent }) => textContent)).toEqual([
            'Your profiles',
            'From plugins',
            'Built in',
        ]);
        await user.type(screen.getByRole('searchbox', { name: 'Search agent profiles' }), 'erp');

        expect(screen.getByRole('button', { name: /^SAP tester/ })).toBeInTheDocument();
        expect(screen.queryByRole('button', { name: /^Recon/ })).not.toBeInTheDocument();
        await user.type(screen.getByRole('searchbox'), 'zzz');
        expect(screen.getByText('No profile matches')).toBeInTheDocument();
    });

    it('offers to edit and delete only an own profile', async () => {
        const user = setup();

        await user.click(screen.getByRole('button', { name: /^Recon/ }));
        expect(screen.getByRole('button', { name: 'Copy' })).toBeInTheDocument();
        expect(screen.queryByRole('button', { name: 'Edit' })).not.toBeInTheDocument();
        await user.click(screen.getByRole('button', { name: /^Recon/ }));
        await user.click(screen.getByRole('button', { name: /^Mainframe tester/ }));
        await user.click(screen.getByRole('button', { name: 'Delete' }));
        expect(state.deleteProfile).not.toHaveBeenCalled();
        await user.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Delete' }));

        await waitFor(() => expect(state.deleteProfile).toHaveBeenCalledExactlyOnceWith('mainframe'));
    });

    it('saves an edited profile under its key', async () => {
        const user = setup();

        await user.click(screen.getByRole('button', { name: /^Mainframe tester/ }));
        await user.click(screen.getByRole('button', { name: 'Edit' }));
        const dialog = screen.getByRole('dialog');

        expect(within(dialog).getByLabelText('Key')).toHaveAttribute('readonly');
        await user.clear(within(dialog).getByLabelText('Title'));
        await user.type(within(dialog).getByLabelText('Title'), 'Host tester');
        await user.click(within(dialog).getByRole('button', { name: 'Save profile' }));

        await waitFor(() =>
            expect(state.updateProfile).toHaveBeenCalledExactlyOnceWith(
                'mainframe',
                expect.objectContaining({ key: 'mainframe', title: 'Host tester', tools: ['file'] }),
            ),
        );
        expect(state.createProfile).not.toHaveBeenCalled();
    });

    it('says why a profile of a switched-off plugin stays off', async () => {
        state.setProfileEnabled.mockResolvedValue({ enabled: false });
        const user = setup();

        await user.click(screen.getByRole('switch', { name: 'Use SAP tester' }));

        expect(state.setProfileEnabled).toHaveBeenCalledExactlyOnceWith('sap', true);
        await waitFor(() =>
            expect(toast.info).toHaveBeenCalledExactlyOnceWith('Switch on the plugin erp-kit to use this profile'),
        );
    });

    it('imports a file and passes on why the server refuses one', async () => {
        state.importProfile.mockResolvedValueOnce({ title: 'Imported one' });
        state.importProfile.mockRejectedValueOnce(new Error('the role is empty'));
        const user = setup();

        await user.upload(screen.getByLabelText('Agent profile file'), new File(['---'], 'a.md'));
        await waitFor(() => expect(toast.success).toHaveBeenCalledExactlyOnceWith('Imported Imported one'));
        expect(state.importProfile).toHaveBeenCalledWith('---');
        await user.upload(screen.getByLabelText('Agent profile file'), new File(['x'], 'b.md'));

        await waitFor(() =>
            expect(toast.error).toHaveBeenCalledExactlyOnceWith('Agent profile not imported', {
                description: 'the role is empty',
            }),
        );
    });

    it('shows the failure to load with a way to try again', async () => {
        Object.assign(state, { error: new Error('offline'), profiles: undefined });
        const user = setup();

        await user.click(screen.getByRole('button', { name: 'Try again' }));

        expect(screen.getByText('offline')).toBeInTheDocument();
        expect(state.refetch).toHaveBeenCalledOnce();
    });
});
