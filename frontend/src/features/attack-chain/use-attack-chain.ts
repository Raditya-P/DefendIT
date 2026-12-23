import { useMutation, useQuery, useSubscription } from '@apollo/client/react';
import { useCallback, useEffect, useMemo, useRef } from 'react';

import { AttackChainChangedDocument, AttackChainDocument, ReadAttackChainDocument } from '@/graphql/types';

import { toGraph } from './chain';

const READING_POLL_INTERVAL_MS = 5_000;

export function useAttackChain(flowId: null | string) {
    const variables = useMemo(() => ({ flowId: flowId ?? '' }), [flowId]);
    // The chain is always read whole and belongs to this panel only, so it stays out of the cache.
    const { data, error, loading, refetch, startPolling, stopPolling } = useQuery(AttackChainDocument, {
        fetchPolicy: 'no-cache',
        skip: !flowId,
        variables,
    });
    const chain = data?.attackChain;

    const running = useRef(false);
    const stale = useRef(false);

    // A refetch that starts while one is in flight is answered by that one, so it is repeated after.
    const reload = useCallback(async () => {
        stale.current = true;

        if (running.current) {
            return;
        }

        running.current = true;

        try {
            while (stale.current) {
                stale.current = false;
                await refetch();
            }
        } catch {
            // The query reports its own error.
        } finally {
            running.current = false;
        }
    }, [refetch]);

    useSubscription(AttackChainChangedDocument, { onData: () => void reload(), skip: !flowId || !chain, variables });

    useEffect(() => {
        const resync = () => void reload();

        window.addEventListener('ws:reconnected', resync);

        return () => window.removeEventListener('ws:reconnected', resync);
    }, [reload]);

    // The signal that a reading ended may be lost with the socket.
    useEffect(() => {
        if (chain?.reading) {
            startPolling(READING_POLL_INTERVAL_MS);
        }

        return () => stopPolling();
    }, [chain?.reading, startPolling, stopPolling]);

    const [readMutation, { loading: starting }] = useMutation(ReadAttackChainDocument);

    const read = useCallback(async () => {
        await readMutation({ variables });
        await reload();
    }, [readMutation, reload, variables]);

    const graph = useMemo(() => (chain ? toGraph(chain) : { edges: [], nodes: [] }), [chain]);

    return {
        error: chain ? undefined : error,
        graph,
        isLoading: loading && !chain,
        isReading: starting || !!chain?.reading,
        read,
        readError: chain?.readError ?? '',
        refetch,
    };
}
