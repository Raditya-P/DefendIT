import type { ApolloCache } from '@apollo/client';

import { useMutation, useQuery, useSubscription } from '@apollo/client/react';
import { useCallback, useEffect, useMemo } from 'react';

import type { CreateFlowReportInput, FlowReportFragmentFragment } from '@/graphql/types';

import {
    CreateFlowReportDocument,
    DeleteFlowReportDocument,
    FlowReportAddedDocument,
    FlowReportDeletedDocument,
    FlowReportFragmentFragmentDoc,
    FlowReportsDocument,
    FlowReportUpdatedDocument,
    RefreshFlowReportDocument,
    ReportStatus,
    ReviseFlowReportDocument,
} from '@/graphql/types';
import { updateCacheForSubscription } from '@/lib/apollo';

const GENERATING_POLL_INTERVAL_MS = 15_000;

/** The events of a quick report overtake the reply of its request, which still says it is being written. */
const applyReply = (cache: ApolloCache, reply: FlowReportFragmentFragment, variables: { flowId: string }) => {
    const cached = cache.readFragment({
        fragment: FlowReportFragmentFragmentDoc,
        id: cache.identify({ __typename: 'FlowReport', id: reply.id }),
    });

    if (!cached || Date.parse(cached.updatedAt) <= Date.parse(reply.updatedAt)) {
        updateCacheForSubscription(cache, 'flowReportAdded', 'flowReports', reply, variables);
    }
};

export function useFlowReports(flowId: null | string) {
    const variables = useMemo(() => ({ flowId: flowId ?? '' }), [flowId]);
    const { data, error, loading, refetch, startPolling, stopPolling } = useQuery(FlowReportsDocument, {
        skip: !flowId,
        variables,
    });

    // A delta that lands before the first answer has no list to go into.
    const skip = !flowId || !data;

    useSubscription(FlowReportAddedDocument, { skip, variables });
    useSubscription(FlowReportUpdatedDocument, { skip, variables });
    useSubscription(FlowReportDeletedDocument, { skip, variables });

    // `no-cache` leaves writing the reply to `applyReply`.
    const [createMutation] = useMutation(CreateFlowReportDocument, {
        fetchPolicy: 'no-cache',
        update: (cache, { data: reply }) => reply && applyReply(cache, reply.createFlowReport, variables),
    });
    const [reviseMutation] = useMutation(ReviseFlowReportDocument, {
        fetchPolicy: 'no-cache',
        update: (cache, { data: reply }) => reply && applyReply(cache, reply.reviseFlowReport, variables),
    });
    const [refreshMutation] = useMutation(RefreshFlowReportDocument, {
        fetchPolicy: 'no-cache',
        update: (cache, { data: reply }) => reply && applyReply(cache, reply.refreshFlowReport, variables),
    });
    const [deleteMutation] = useMutation(DeleteFlowReportDocument);

    const createReport = useCallback(
        (input: CreateFlowReportInput) => createMutation({ variables: { input, ...variables } }),
        [createMutation, variables],
    );
    const reviseReport = useCallback(
        (reportId: string, instruction: string) =>
            reviseMutation({ variables: { instruction, reportId, ...variables } }),
        [reviseMutation, variables],
    );
    const refreshReport = useCallback(
        (reportId: string) => refreshMutation({ variables: { reportId, ...variables } }),
        [refreshMutation, variables],
    );
    const deleteReport = useCallback(
        (reportId: string) =>
            deleteMutation({
                update: (cache) => {
                    const deleted = { __typename: 'FlowReport', id: reportId };

                    updateCacheForSubscription(cache, 'flowReportDeleted', 'flowReports', deleted, variables);
                },
                variables: { reportId, ...variables },
            }),
        [deleteMutation, variables],
    );

    const reports = data?.flowReports ?? [];
    const isGenerating = reports.some((report) => report.status === ReportStatus.Generating);

    // The end of a report is announced once, and a dropped socket can lose it.
    useEffect(() => {
        if (!isGenerating) {
            return;
        }

        startPolling(GENERATING_POLL_INTERVAL_MS);

        return stopPolling;
    }, [isGenerating, startPolling, stopPolling]);

    return {
        createReport,
        deleteReport,
        error: data ? undefined : error,
        isGenerating,
        isLoading: loading && !data,
        refetch,
        refreshReport,
        reports,
        reviseReport,
    };
}
