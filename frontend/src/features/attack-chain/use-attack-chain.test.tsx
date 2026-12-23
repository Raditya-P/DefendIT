import type { ReactNode } from 'react';

import { ApolloClient, ApolloLink, InMemoryCache, Observable } from '@apollo/client';
import { ApolloProvider } from '@apollo/client/react';
import { act, renderHook, waitFor } from '@testing-library/react';
import { describe, expect, it } from 'vitest';

import { chainReply, engagement } from '@/test-utils/attack-chain';

import { useAttackChain } from './use-attack-chain';

/** A server whose chain queries answer only when the test says so. */
const server = () => {
    const pending: ((nodes: number) => void)[] = [];
    let signal: (() => void) | undefined;
    const link = new ApolloLink(
        (operation) =>
            new Observable((observer) => {
                if (operation.operationName === 'attackChainChanged') {
                    signal = () => observer.next({ data: { attackChainChanged: { changedAt: 'now', flowId: '7' } } });

                    return;
                }

                pending.push((nodes) => {
                    const graph = engagement();

                    observer.next({
                        data: { attackChain: chainReply({ edges: [], nodes: graph.nodes.slice(0, nodes) }) },
                    });
                    observer.complete();
                });
            }),
    );
    const client = new ApolloClient({ cache: new InMemoryCache(), link });
    const wrapper = ({ children }: { children: ReactNode }) => (
        <ApolloProvider client={client}>{children}</ApolloProvider>
    );

    return { pending, signal: () => signal!(), subscribed: () => !!signal, wrapper };
};

describe('useAttackChain', () => {
    it('asks again for a change announced while an answer was still on its way', async () => {
        const { pending, signal, subscribed, wrapper } = server();
        const { result } = renderHook(() => useAttackChain('7'), { wrapper });

        await waitFor(() => expect(pending).toHaveLength(1));
        act(() => pending[0]!(1));
        await waitFor(() => expect(subscribed()).toBe(true));

        act(() => signal());
        await waitFor(() => expect(pending).toHaveLength(2));
        act(() => signal());
        act(() => signal());
        act(() => pending[1]!(2));
        await waitFor(() => expect(pending).toHaveLength(3));
        act(() => pending[2]!(3));

        await waitFor(() => expect(result.current.graph.nodes).toHaveLength(3));
        expect(pending).toHaveLength(3);
    });

    it('asks again once the socket is back', async () => {
        const { pending, wrapper } = server();

        renderHook(() => useAttackChain('7'), { wrapper });
        await waitFor(() => expect(pending).toHaveLength(1));
        act(() => pending[0]!(1));
        await waitFor(() => expect(pending).toHaveLength(1));

        act(() => {
            window.dispatchEvent(new Event('ws:reconnected'));
        });

        await waitFor(() => expect(pending).toHaveLength(2));
    });
});
