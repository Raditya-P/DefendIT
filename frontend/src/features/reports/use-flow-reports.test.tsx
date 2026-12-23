import type { PropsWithChildren } from 'react';

import { ApolloClient, ApolloLink, Observable } from '@apollo/client';
import { ApolloProvider } from '@apollo/client/react';
import { act, renderHook, waitFor } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';

import type { FlowReportFragmentFragment } from '@/graphql/types';

import { ReportStatus, ReportTemplate } from '@/graphql/types';
import { createCache, createSubscriptionCacheLink } from '@/lib/apollo';
import { flowReport } from '@/test-utils/reports';

import { useFlowReports } from './use-flow-reports';

const row = (overrides: Partial<FlowReportFragmentFragment>) => ({
    __typename: 'FlowReport',
    ...flowReport(overrides),
});
const writing = row({
    content: '',
    id: '4',
    status: ReportStatus.Generating,
    updatedAt: '2026-09-22T10:00:01.100Z',
});
const written = row({ id: '4', updatedAt: '2026-09-22T10:00:01.120Z' });
const input = {
    client: '',
    extractFindings: false,
    language: '',
    template: ReportTemplate.Client,
    title: '',
};

/** A server whose events and replies arrive in the order the test sends them. */
const setup = (listed: Array<ReturnType<typeof row>> = []) => {
    const events = new Map<string, (data: Record<string, unknown>) => void>();

    let answer: (data: Record<string, unknown>) => void = () => {};

    const reply = new Promise<Record<string, unknown>>((resolve) => {
        answer = resolve;
    });
    const queries = vi.fn(() => ({ flowReports: listed }));
    const cache = createCache();
    const server = new ApolloLink(
        ({ operationName, operationType }) =>
            new Observable((observer) => {
                if (operationType === 'subscription') {
                    events.set(operationName ?? '', (data) => observer.next({ data }));
                } else if (operationType === 'mutation') {
                    void reply.then((data) => {
                        observer.next({ data });
                        observer.complete();
                    });
                } else {
                    observer.next({ data: queries() });
                    observer.complete();
                }
            }),
    );
    const client = new ApolloClient({ cache, link: ApolloLink.from([createSubscriptionCacheLink(cache), server]) });
    const wrapper = ({ children }: PropsWithChildren) => <ApolloProvider client={client}>{children}</ApolloProvider>;
    const { result } = renderHook(() => useFlowReports('7'), { wrapper });

    return {
        emit: (name: string, item: object) => act(async () => events.get(name)?.({ [name]: item })),
        queries,
        ready: () => waitFor(() => expect(events.size).toBe(3)),
        reply: (data: Record<string, unknown>) => act(async () => answer(data)),
        result,
    };
};

const statuses = ({ result }: Pick<ReturnType<typeof setup>, 'result'>) =>
    result.current.reports.map(({ id, status }) => [id, status]);

describe('useFlowReports', () => {
    it('lists a new report from the reply alone', async () => {
        const hook = setup([row({ id: '3' })]);
        await hook.ready();

        act(() => void hook.result.current.createReport(input));
        await hook.reply({ createFlowReport: writing });

        await waitFor(() =>
            expect(statuses(hook)).toEqual([
                ['4', 'generating'],
                ['3', 'ready'],
            ]),
        );
    });

    it('keeps a finished report finished when the reply comes last', async () => {
        const hook = setup();
        await hook.ready();

        act(() => void hook.result.current.createReport(input));
        await hook.emit('flowReportAdded', writing);
        await hook.emit('flowReportUpdated', written);
        await hook.reply({ createFlowReport: writing });

        expect(statuses(hook)).toEqual([['4', 'ready']]);
        expect(hook.result.current.isGenerating).toBe(false);
    });

    it('shows a refresh from its reply', async () => {
        const hook = setup([row({ id: '4', updatedAt: '2026-09-22T10:00:00Z' })]);
        await hook.ready();

        act(() => void hook.result.current.refreshReport('4'));
        await hook.reply({ refreshFlowReport: writing });

        await waitFor(() => expect(hook.result.current.isGenerating).toBe(true));
    });

    it('asks again while a report is being written, in case its end went unheard', async () => {
        vi.useFakeTimers({ shouldAdvanceTime: true });

        try {
            const hook = setup([writing]);
            await hook.ready();
            expect(hook.queries).toHaveBeenCalledTimes(1);

            hook.queries.mockReturnValue({ flowReports: [written] });
            await act(async () => vi.advanceTimersByTimeAsync(15_000));
            await waitFor(() => expect(statuses(hook)).toEqual([['4', 'ready']]));

            const asked = hook.queries.mock.calls.length;
            await act(async () => vi.advanceTimersByTimeAsync(60_000));
            expect(hook.queries).toHaveBeenCalledTimes(asked);
        } finally {
            vi.useRealTimers();
        }
    });
});
