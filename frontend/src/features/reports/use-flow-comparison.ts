import { useQuery } from '@apollo/client/react';
import { useMemo } from 'react';

import { FlowComparisonDocument } from '@/graphql/types';

/** Compares the flow with an earlier one, once that is chosen. */
export function useFlowComparison(flowId: string, earlierFlowId: null | string) {
    const variables = useMemo(() => ({ earlierFlowId: earlierFlowId ?? '', flowId }), [earlierFlowId, flowId]);
    // A picture of one moment that only the dialog shows, so it stays out of the cache.
    const { data, error, loading, refetch } = useQuery(FlowComparisonDocument, {
        fetchPolicy: 'no-cache',
        notifyOnNetworkStatusChange: true,
        skip: !earlierFlowId,
        variables,
    });

    return {
        comparison: loading ? undefined : data?.flowComparison,
        error: loading ? undefined : error,
        isLoading: loading,
        refetch,
    };
}
