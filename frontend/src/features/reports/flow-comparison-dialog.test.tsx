import { MockedProvider } from '@apollo/client/testing/react';
import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import type { FlowComparisonQuery } from '@/graphql/types';
import type { Flow } from '@/providers/flows-provider';

import {
    AttackNodeKind,
    FindingSeverity,
    FindingStatus,
    FlowComparisonDocument,
    ProviderType,
    StatusType,
} from '@/graphql/types';

import { FlowComparisonDialog } from './flow-comparison-dialog';

const provider = vi.hoisted(() => ({
    flows: [] as Flow[],
    flowsError: undefined as Error | undefined,
    isLoading: false,
    refetch: vi.fn(),
}));

vi.mock('@/providers/flows-provider', () => ({ useFlows: () => provider }));

const flow = (id: string, title: string): Flow => ({
    createdAt: '2026-10-01T10:00:00Z',
    id,
    provider: { name: 'anthropic', type: ProviderType.Anthropic },
    status: StatusType.Finished,
    terminals: [],
    title,
    updatedAt: '2026-10-01T10:00:00Z',
    userId: '1',
});

const finding = (id: string, title: string, severity: FindingSeverity, status = FindingStatus.Confirmed) => ({
    id,
    severity,
    status,
    target: '',
    title,
});

const port = (id: string, key: string, properties: Record<string, unknown> = {}) => ({
    id,
    key,
    kind: AttackNodeKind.Port,
    properties,
});

type Comparison = FlowComparisonQuery['flowComparison'];

const nothing = { changed: [], changedTotal: 0, new: [], newTotal: 0, notFound: [], notFoundTotal: 0 };

const comparison: Comparison = {
    attackNodes: {
        changed: [
            {
                node: port('22', '10.0.0.5:22/tcp'),
                properties: [{ after: 'closed', before: 'open', name: 'state' }],
            },
        ],
        changedTotal: 1,
        new: [port('80', '10.0.0.5:80/tcp', { product: 'nginx', state: 'open', version: '1.27' })],
        newTotal: 201,
        notFound: [],
        notFoundTotal: 0,
        unchangedTotal: 6,
    },
    findings: {
        changed: [
            {
                after: finding('12', 'Open redirect', FindingSeverity.Low),
                before: finding('2', 'Open redirect', FindingSeverity.High),
            },
        ],
        changedTotal: 1,
        new: [finding('11', 'SQL injection', FindingSeverity.Critical)],
        newTotal: 1,
        notFound: [finding('3', 'Directory listing', FindingSeverity.Medium)],
        notFoundTotal: 1,
        unchangedTotal: 4,
    },
};

const answer = (earlierFlowId: string, result: object) => ({
    request: { query: FlowComparisonDocument, variables: { earlierFlowId, flowId: '7' } },
    ...result,
});

const open = (...mocks: ReturnType<typeof answer>[]) =>
    render(
        <MockedProvider mocks={mocks}>
            <FlowComparisonDialog
                flowId="7"
                isOpen
                onClose={vi.fn()}
            />
        </MockedProvider>,
    );

beforeEach(() => {
    vi.clearAllMocks();
    Object.assign(provider, {
        flows: [flow('9', 'Later'), flow('7', 'This one'), flow('3', 'Oldest'), flow('5', 'Previous')],
        flowsError: undefined,
        isLoading: false,
    });
});

describe('FlowComparisonDialog', () => {
    it('offers only the earlier flows, the latest of them first', () => {
        open();

        expect(screen.getAllByRole('option').map((option) => option.textContent)).toEqual([
            expect.stringMatching(/^#5Previous/),
            expect.stringMatching(/^#3Oldest/),
        ]);
    });

    it('sorts what the chosen flow and this one recorded by what became of it', async () => {
        const user = userEvent.setup({ delay: null });
        open(answer('5', { result: { data: { flowComparison: comparison } } }));

        await user.click(screen.getByRole('option', { name: /Previous/ }));

        const findings = within(await screen.findByRole('region', { name: 'Findings' }));
        expect(findings.getByRole('region', { name: 'New (1)' })).toHaveTextContent(/SQL injectionCritical/);
        expect(findings.getByRole('region', { name: 'Changed (1)' })).toHaveTextContent(/Open redirectHighLow/);
        expect(findings.getByRole('region', { name: 'Not found this time (1)' })).toHaveTextContent(
            /Directory listingMedium/,
        );
        expect(findings.getByText('Unchanged: 4')).toBeInTheDocument();

        const nodes = within(screen.getByRole('region', { name: 'Hosts, services and endpoints' }));
        expect(nodes.getByRole('region', { name: 'Changed (1)' })).toHaveTextContent(/22\/tcpPortstate: openclosed/);
        expect(nodes.getByRole('region', { name: 'New (201)' })).toHaveTextContent(/open nginx 1\.27…and 200 more$/);
        expect(nodes.queryByRole('region', { name: /Not found/ })).not.toBeInTheDocument();
    });

    it('says that neither flow recorded anything', async () => {
        const user = userEvent.setup({ delay: null });
        const empty = { ...nothing, unchangedTotal: 0 };
        open(answer('5', { result: { data: { flowComparison: { attackNodes: empty, findings: empty } } } }));

        await user.click(screen.getByRole('option', { name: /Previous/ }));

        expect(await screen.findAllByText('Neither flow recorded any.')).toHaveLength(2);
    });

    it('says that the flows recorded the same', async () => {
        const user = userEvent.setup({ delay: null });
        const same = { ...nothing, unchangedTotal: 3 };
        open(answer('5', { result: { data: { flowComparison: { attackNodes: same, findings: same } } } }));

        await user.click(screen.getByRole('option', { name: /Previous/ }));

        expect(await screen.findAllByText('No differences. Unchanged: 3')).toHaveLength(2);
    });

    it('shows a failure and compares again on request', async () => {
        const user = userEvent.setup({ delay: null });
        open(
            answer('5', { error: new Error('flow 5 is gone') }),
            answer('5', { delay: 30, result: { data: { flowComparison: comparison } } }),
        );

        await user.click(screen.getByRole('option', { name: /Previous/ }));
        expect(await screen.findByRole('alert')).toHaveTextContent('flow 5 is gone');
        await user.click(screen.getByRole('button', { name: 'Try again' }));

        expect(screen.getByText('Comparing the flows...')).toBeInTheDocument();
        expect(await screen.findByText('SQL injection')).toBeInTheDocument();
    });

    it('goes back to the list to choose another flow', async () => {
        const user = userEvent.setup({ delay: null });
        open(answer('5', { result: { data: { flowComparison: comparison } } }));

        await user.click(screen.getByRole('option', { name: /Previous/ }));
        await screen.findByText('SQL injection');
        await user.click(screen.getByRole('button', { name: 'Choose another flow' }));

        expect(screen.getByRole('option', { name: /Oldest/ })).toBeInTheDocument();
        expect(screen.queryByText('SQL injection')).not.toBeInTheDocument();
    });

    it('says when there is no earlier flow', () => {
        provider.flows = [flow('7', 'This one'), flow('9', 'Later')];
        open();

        expect(screen.getByText('No earlier flow')).toBeInTheDocument();
    });

    it('does not take flows it is still loading, or could not load, for none', () => {
        Object.assign(provider, { flows: [], isLoading: true });
        const { unmount } = open();
        expect(screen.getByText('Loading flows...')).toBeInTheDocument();
        unmount();

        Object.assign(provider, { flowsError: new Error('no connection'), isLoading: false });
        open();
        expect(screen.getByRole('alert')).toHaveTextContent('no connection');
    });
});
