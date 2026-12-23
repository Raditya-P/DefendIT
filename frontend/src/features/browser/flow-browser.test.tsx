import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import type { BrowserState } from './browser-protocol';

import FlowBrowser from './flow-browser';

const session = vi.hoisted(() => ({
    frame: null,
    isConnected: true,
    reconnect: vi.fn(),
    send: vi.fn(),
    state: null as BrowserState | null,
}));

vi.mock('@/providers/flow-provider', () => ({ useFlow: () => ({ flowId: '7' }) }));
vi.mock('./use-browser-session', () => ({ useBrowserSession: () => session }));

const tab = { active: true, crashed: false, id: 't1', loading: false, title: 'Shop', url: 'http://shop.test/' };
const activeState = (overrides: Partial<BrowserState> = {}): BrowserState => ({
    canControl: true,
    status: 'active',
    tabs: [tab],
    viewport: { height: 800, preset: 'desktop', width: 1280 },
    ...overrides,
});

beforeEach(() => {
    vi.clearAllMocks();
    Object.assign(session, { isConnected: true, state: activeState() });
});

describe('FlowBrowser', () => {
    it.each([
        ['none', 'No browser session'],
        ['ended', 'The browser session ended'],
        ['finished', 'This flow has finished'],
        ['disabled', 'The live browser is switched off'],
        ['unreachable', 'The browser service is not reachable'],
    ] as const)('explains the state %s', (status, title) => {
        session.state = { canControl: true, status };
        render(<FlowBrowser />);

        expect(screen.getByText(title)).toBeInTheDocument();
    });

    it('starts a session', async () => {
        const user = userEvent.setup({ delay: null });
        session.state = { canControl: true, status: 'none' };
        render(<FlowBrowser />);

        await user.click(screen.getByRole('button', { name: 'Start browser' }));

        expect(session.send).toHaveBeenCalledWith({ type: 'start' });
    });

    it('lets a viewer who may not control start nothing', () => {
        session.state = { canControl: false, status: 'none' };
        render(<FlowBrowser />);

        expect(screen.getByRole('button', { name: 'Start browser' })).toBeDisabled();
    });

    it('navigates to the typed address', async () => {
        const user = userEvent.setup({ delay: null });
        render(<FlowBrowser />);
        const address = screen.getByRole('textbox', { name: 'Address' });

        await user.clear(address);
        await user.type(address, 'shop.test/admin{Enter}');

        expect(session.send).toHaveBeenCalledWith({ type: 'navigate', url: 'shop.test/admin' });
    });

    it('answers a waiting dialog of the page with the typed text', async () => {
        const user = userEvent.setup({ delay: null });
        session.state = activeState({ dialog: { default: 'bob', message: 'Name?', type: 'prompt' } });
        render(<FlowBrowser />);

        await user.clear(screen.getByRole('textbox', { name: 'Answer to the page' }));
        await user.type(screen.getByRole('textbox', { name: 'Answer to the page' }), 'alice');
        await user.click(screen.getByRole('button', { name: 'OK' }));

        expect(session.send).toHaveBeenCalledWith({ accept: true, text: 'alice', type: 'dialog' });
    });

    it('closes the session only after the question', async () => {
        const user = userEvent.setup({ delay: null });
        render(<FlowBrowser />);

        await user.click(screen.getByRole('button', { name: 'Close session' }));
        expect(session.send).not.toHaveBeenCalledWith({ type: 'close' });
        await user.click(screen.getByRole('button', { name: 'Close session' }));

        expect(session.send).toHaveBeenCalledWith({ type: 'close' });
    });

    it('takes no command while reconnecting', () => {
        session.isConnected = false;
        render(<FlowBrowser />);

        expect(screen.getByText('Reconnecting to the browser...')).toBeInTheDocument();
        expect(screen.getByRole('button', { name: 'Reload' })).toBeDisabled();
    });
});
