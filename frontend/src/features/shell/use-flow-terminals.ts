import { useCallback, useEffect, useRef, useState } from 'react';

import { api, getApiErrorMessage, unwrapApiResponse } from '@/lib/axios';
import { t } from '@/lib/i18n';

import { type FlowTerminals, type ShellTerminal, terminalsPath } from './shell-protocol';

/** Another browser tab may open or close terminals, so the list is read again this often. */
const REFRESH_MS = 5000;

export function useFlowTerminals(flowId: null | string) {
    const [state, setState] = useState<null | { data?: FlowTerminals; error?: string; flowId: string }>(null);
    const latestRequest = useRef(0);

    const refresh = useCallback(async () => {
        if (!flowId) {
            return;
        }

        const request = ++latestRequest.current;

        try {
            const data = unwrapApiResponse(await api.get<FlowTerminals>(terminalsPath(flowId)));

            if (request === latestRequest.current) {
                setState({ data, flowId });
            }
        } catch (error) {
            if (request === latestRequest.current) {
                const message = getApiErrorMessage(error, t('Failed to load terminals'));

                // A list that was read once stays on screen; only its age suffers.
                setState((previous) =>
                    previous?.flowId === flowId && previous.data ? previous : { error: message, flowId },
                );
            }
        }
    }, [flowId]);

    useEffect(() => {
        const first = setTimeout(() => void refresh(), 0);
        const timer = setInterval(() => void refresh(), REFRESH_MS);

        return () => {
            clearTimeout(first);
            clearInterval(timer);
        };
    }, [refresh]);

    const open = useCallback(
        async (size: { cols: number; rows: number }) => {
            const terminal = unwrapApiResponse(await api.post<ShellTerminal>(terminalsPath(flowId ?? ''), size));
            await refresh();

            return terminal;
        },
        [flowId, refresh],
    );

    const rename = useCallback(
        async (id: string, title: string) => {
            await api.put(`${terminalsPath(flowId ?? '')}/${id}`, { title });
            await refresh();
        },
        [flowId, refresh],
    );

    const close = useCallback(
        async (id: string) => {
            await api.delete(`${terminalsPath(flowId ?? '')}/${id}`);
            await refresh();
        },
        [flowId, refresh],
    );

    const current = state?.flowId === flowId ? state : null;

    return { close, data: current?.data, error: current?.error, open, refresh, rename };
}
