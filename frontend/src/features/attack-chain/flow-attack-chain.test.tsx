import { act, fireEvent, render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { engagement } from '@/test-utils/attack-chain';

import type { Graph } from './chain';

import FlowAttackChain from './flow-attack-chain';

const state = vi.hoisted(() => ({
    error: undefined as Error | undefined,
    graph: { edges: [], nodes: [] } as Graph,
    isLoading: false,
    isReading: false,
    read: vi.fn(),
    readError: '',
    refetch: vi.fn(),
}));

vi.mock('@/providers/flow-provider', () => ({ useFlow: () => ({ flowId: '7' }) }));
vi.mock('./use-attack-chain', () => ({ useAttackChain: () => state }));

beforeEach(() => {
    vi.clearAllMocks();
    Object.assign(state, {
        error: undefined,
        graph: engagement(),
        isLoading: false,
        isReading: false,
        readError: '',
    });
    state.read.mockResolvedValue(undefined);
});

afterEach(() => {
    vi.useRealTimers();
});

const graphic = () => screen.getByRole('group', { name: /^Attack chain graph/ });
const rows = (table: string) => within(screen.getByRole('table', { name: table })).getAllByRole('row').length - 1;

describe('FlowAttackChain', () => {
    it('draws the main chain and tabulates what is known', () => {
        render(<FlowAttackChain />);

        expect(graphic()).toHaveTextContent('SQL injection');
        expect(graphic()).toHaveTextContent('High');
        expect(graphic()).not.toHaveTextContent('password guessing');
        expect([rows('Open ports'), rows('Vulnerabilities'), rows('Credentials')]).toEqual([2, 1, 1]);
    });

    it('offers to read the results of a flow that has nothing yet', async () => {
        const user = userEvent.setup({ delay: null });
        state.graph = { edges: [], nodes: [] };
        render(<FlowAttackChain />);

        expect(screen.getByText('Nothing is known yet')).toBeInTheDocument();
        await user.click(screen.getByRole('button', { name: 'Read the results so far' }));

        expect(state.read).toHaveBeenCalledOnce();
    });

    it('does not start a second reading while one runs, and says what went wrong in the last', () => {
        state.isReading = true;
        state.readError = 'part 2 of 3: no answer';
        const { rerender } = render(<FlowAttackChain />);

        expect(screen.getByRole('button', { name: /Reading the results/ })).toBeDisabled();
        expect(screen.queryByText('part 2 of 3: no answer')).not.toBeInTheDocument();

        state.isReading = false;
        rerender(<FlowAttackChain />);

        expect(screen.getByText('part 2 of 3: no answer')).toBeInTheDocument();
    });

    it('follows the connections of a node from the table without a pointer', async () => {
        const user = userEvent.setup({ delay: null });
        render(<FlowAttackChain />);

        screen.getByRole('button', { name: 'SQL injection' }).focus();
        await user.keyboard('{Enter}');
        const details = screen.getByRole('region', { name: 'Node details' });

        expect(details).toHaveTextContent('CVE-2026-1');
        await user.click(within(details).getByRole('button', { name: /exposes credential password of web/ }));

        expect(within(details).getByRole('heading', { name: 'password of web' })).toBeInTheDocument();
    });

    it('counts the matches of a search and walks them with Enter', async () => {
        const user = userEvent.setup({ delay: null });
        render(<FlowAttackChain />);
        const search = screen.getByRole('searchbox', { name: 'Search the graph' });

        await user.type(search, 'on 10.0.0.5');
        expect(screen.getByRole('status')).toHaveTextContent('2 matches');

        await user.keyboard('{Enter}{Enter}');
        expect(screen.getByRole('status')).toHaveTextContent('2 of 2');
        expect(screen.getByRole('region', { name: 'Node details' })).toHaveTextContent('root on 10.0.0.5');

        await user.keyboard('{Enter}');
        expect(screen.getByRole('status')).toHaveTextContent('1 of 2');
    });

    it('hides a kind from the graph', async () => {
        const user = userEvent.setup({ delay: null });
        render(<FlowAttackChain />);

        await user.click(screen.getByRole('button', { name: 'Kinds' }));
        await user.click(screen.getByRole('menuitemcheckbox', { name: 'Vulnerability' }));
        await user.keyboard('{Escape}');

        expect(graphic()).not.toHaveTextContent('SQL injection');
        expect(screen.getByRole('button', { name: 'Kinds (1 hidden)' })).toBeInTheDocument();
    });

    it('opens a group of equal nodes and folds it again', async () => {
        const user = userEvent.setup({ delay: null });
        const graph = engagement();
        const [host] = graph.nodes;

        for (let index = 0; index < 8; index++) {
            graph.nodes.push({ ...host!, id: `h${index}`, label: `192.0.2.${index}` });
        }

        state.graph = graph;
        render(<FlowAttackChain />);
        await user.click(screen.getByRole('combobox', { name: 'View' }));
        await user.click(screen.getByRole('option', { name: 'Infrastructure' }));

        expect(graphic()).toHaveTextContent('8 hosts');
        await user.click(within(graphic()).getByText('8 hosts'));
        expect(graphic()).toHaveTextContent('192.0.2.7');

        await user.click(screen.getByRole('button', { name: 'Fold groups again' }));
        expect(graphic()).not.toHaveTextContent('192.0.2.7');
    });

    it('moves the graph and the tables back in time and returns to live', async () => {
        const user = userEvent.setup({ delay: null });
        render(<FlowAttackChain />);
        const slider = screen.getByRole('slider', { name: 'Moment' });

        act(() => {
            fireEvent.change(slider, { target: { value: '1' } });
        });

        expect(graphic()).toHaveTextContent('SQL injection');
        expect(graphic()).not.toHaveTextContent('password of web');
        expect(rows('Vulnerabilities')).toBe(1);
        expect(screen.getByText('No credentials are known yet.')).toBeInTheDocument();

        await user.click(screen.getByRole('button', { name: 'Live' }));
        expect(graphic()).toHaveTextContent('password of web');
    });

    it('replays from the start to live', () => {
        vi.useFakeTimers();
        render(<FlowAttackChain />);

        act(() => screen.getByRole('button', { name: 'Play the replay' }).click());
        expect(screen.getByText('No vulnerabilities or misconfigurations are known yet.')).toBeInTheDocument();

        for (let tick = 0; tick < 6; tick++) {
            act(() => vi.advanceTimersByTime(500));
        }

        expect(screen.getByRole('slider', { name: 'Moment' })).toHaveAttribute(
            'aria-valuetext',
            expect.stringMatching(/^Live/),
        );
        expect(screen.getByRole('button', { name: 'Play the replay' })).toBeInTheDocument();
    });

    it('steps through the privilege escalations', async () => {
        const user = userEvent.setup({ delay: null });
        render(<FlowAttackChain />);

        await user.click(screen.getByRole('combobox', { name: 'View' }));
        await user.click(screen.getByRole('option', { name: 'Privilege escalation' }));

        expect(screen.getByText('Escalation 1 of 1: sudo rule')).toBeInTheDocument();
        expect(screen.getByRole('button', { name: 'Next escalation' })).toBeDisabled();
    });

    it('fills the window and leaves it with Escape', async () => {
        const user = userEvent.setup({ delay: null });
        render(<FlowAttackChain />);

        await user.click(screen.getByRole('button', { name: 'Full screen' }));
        expect(screen.getByRole('button', { name: 'Leave full screen' })).toBeInTheDocument();

        await user.keyboard('{Escape}');
        expect(screen.getByRole('button', { name: 'Full screen' })).toBeInTheDocument();
    });
});
