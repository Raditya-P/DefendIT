import { ApolloClient, ApolloLink, Observable } from '@apollo/client';
import { ApolloProvider } from '@apollo/client/react';
import { act, render } from '@testing-library/react';
import { toast } from 'sonner';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { ProviderType, StatusType } from '@/graphql/types';
import { createCache } from '@/lib/apollo';

import { type Flow, FlowsProvider, useFlows } from './flows-provider';

vi.mock('sonner', () => ({ toast: { error: vi.fn(), loading: vi.fn(() => 'toast'), success: vi.fn() } }));

const flowWith = (id: string, status: StatusType) =>
    ({
        __typename: 'Flow',
        createdAt: '2026-12-01T00:00:00Z',
        id,
        provider: { __typename: 'Provider', name: 'custom', type: ProviderType.Custom },
        status,
        terminals: [],
        title: 'Scan',
        updatedAt: '2026-12-01T00:00:00Z',
        userId: '1',
    }) as Flow;

const lostAnswer = () => new TypeError('Failed to fetch');

const FIRST_READ = [flowWith('5', StatusType.Running)];

/** Fails the mutation with `failure`; the reads after the first one answer with `reads` in turn, the last one again and again. */
const renderFlows = (failure: Error, reads: (Error | Flow[])[]) => {
    const wire: string[] = [];
    const answers = [FIRST_READ, ...reads];
    const link = new ApolloLink(
        (operation) =>
            new Observable((observer) => {
                const name = operation.operationName ?? '';

                if (name === 'finishFlow' || name === 'deleteFlow') {
                    wire.push(name);
                    observer.error(failure);
                } else if (name === 'flows') {
                    wire.push(name);
                    const answer = answers.length > 1 ? answers.shift()! : answers[0]!;

                    if (answer instanceof Error) {
                        observer.error(answer);
                    } else {
                        observer.next({ data: { flows: answer } });
                        observer.complete();
                    }
                }
            }),
    );
    const flows: { current?: ReturnType<typeof useFlows> } = {};

    function Reader() {
        flows.current = useFlows();

        return null;
    }

    render(
        <ApolloProvider client={new ApolloClient({ cache: createCache(), link })}>
            <FlowsProvider>
                <Reader />
            </FlowsProvider>
        </ApolloProvider>,
    );

    const settle = async (start: (value: NonNullable<typeof flows.current>) => Promise<boolean>) => {
        let result: boolean | undefined;

        await act(async () => {
            void start(flows.current!).then((value) => {
                result = value;
            });
            await vi.advanceTimersByTimeAsync(60_000);
        });

        return result;
    };

    return { settle, wire };
};

describe('FlowsProvider', () => {
    beforeEach(() => {
        vi.useFakeTimers();
    });

    afterEach(() => {
        vi.useRealTimers();
        vi.clearAllMocks();
    });

    it('reports a flow as finished when only the answer was lost', async () => {
        const { settle } = renderFlows(lostAnswer(), [
            lostAnswer(),
            [flowWith('5', StatusType.Running)],
            [flowWith('5', StatusType.Finished)],
        ]);

        expect(await settle(({ finishFlow }) => finishFlow(FIRST_READ[0]!))).toBe(true);
        expect(toast.success).toHaveBeenCalledWith('Flow finished successfully', expect.anything());
        expect(toast.error).not.toHaveBeenCalled();
    });

    it('reports a flow as deleted when only the answer was lost', async () => {
        const { settle } = renderFlows(lostAnswer(), [FIRST_READ, [flowWith('6', StatusType.Running)]]);

        expect(await settle(({ deleteFlow }) => deleteFlow(FIRST_READ[0]!))).toBe(true);
        expect(toast.success).toHaveBeenCalledWith('Flow deleted successfully', expect.anything());
        expect(toast.error).not.toHaveBeenCalled();
    });

    it('reports the failure when the server never finishes the flow', async () => {
        const { settle } = renderFlows(lostAnswer(), [
            [flowWith('5', StatusType.Running), flowWith('6', StatusType.Finished)],
        ]);

        expect(await settle(({ finishFlow }) => finishFlow(FIRST_READ[0]!))).toBe(false);
        expect(toast.error).toHaveBeenCalledWith('Failed to fetch', expect.anything());
        expect(toast.success).not.toHaveBeenCalled();
    });

    it('takes an answer that refuses as final', async () => {
        const { settle, wire } = renderFlows(new Error('flow belongs to another user'), [
            [flowWith('5', StatusType.Finished)],
        ]);

        expect(await settle(({ finishFlow }) => finishFlow(FIRST_READ[0]!))).toBe(false);
        expect(toast.error).toHaveBeenCalledWith('flow belongs to another user', expect.anything());
        expect(wire).toEqual(['flows', 'finishFlow']);
    });
});
