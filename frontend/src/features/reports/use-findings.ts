import { useMutation, useQuery, useSubscription } from '@apollo/client/react';
import { useCallback, useMemo } from 'react';

import type { FindingFragmentFragment, UpdateFindingInput } from '@/graphql/types';

import {
    DeleteFindingDocument,
    FindingAddedDocument,
    FindingDeletedDocument,
    FindingsDocument,
    FindingUpdatedDocument,
    UpdateFindingDocument,
} from '@/graphql/types';
import { updateCacheForSubscription } from '@/lib/apollo';

import { SEVERITIES } from './report-labels';

/** Restates the order of a report: worst first, then by score, then as recorded. */
export const compareFindings = (left: FindingFragmentFragment, right: FindingFragmentFragment): number =>
    SEVERITIES.indexOf(left.severity) - SEVERITIES.indexOf(right.severity) ||
    (right.cvssScore ?? -1) - (left.cvssScore ?? -1) ||
    Number(left.id) - Number(right.id);

export function useFindings(flowId: null | string) {
    const variables = useMemo(() => ({ flowId: flowId ?? '' }), [flowId]);
    const { data, error, loading, refetch } = useQuery(FindingsDocument, { skip: !flowId, variables });

    // A delta that lands before the first answer has no list to go into.
    const skip = !flowId || !data;

    useSubscription(FindingAddedDocument, { skip, variables });
    useSubscription(FindingUpdatedDocument, { skip, variables });
    useSubscription(FindingDeletedDocument, { skip, variables });

    const [updateMutation] = useMutation(UpdateFindingDocument);
    const [deleteMutation] = useMutation(DeleteFindingDocument);

    const updateFinding = useCallback(
        (findingId: string, input: UpdateFindingInput) =>
            updateMutation({ variables: { findingId, input, ...variables } }),
        [updateMutation, variables],
    );
    const deleteFinding = useCallback(
        (findingId: string) =>
            deleteMutation({
                update: (cache) => {
                    const deleted = { __typename: 'Finding', id: findingId };

                    updateCacheForSubscription(cache, 'findingDeleted', 'findings', deleted, variables);
                },
                variables: { findingId, ...variables },
            }),
        [deleteMutation, variables],
    );

    const findings = useMemo(() => [...(data?.findings ?? [])].sort(compareFindings), [data?.findings]);

    return {
        deleteFinding,
        error: data ? undefined : error,
        findings,
        isLoading: loading && !data,
        refetch,
        updateFinding,
    };
}
