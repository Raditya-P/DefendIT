import { useCallback, useEffect, useRef, useState } from 'react';
import { toast } from 'sonner';

import { api, getApiErrorMessage, unwrapApiResponse } from '@/lib/axios';
import { t } from '@/lib/i18n';

import type { FlowArtifacts } from './artifacts-utils';

const path = (flowId: string) => `/flows/${flowId}/artifacts`;

/** `revision` changes when the saved files or the flow do, and the state is then read again. */
export function useFlowArtifacts(flowId: null | string, revision: string) {
    const [state, setState] = useState<null | { data: FlowArtifacts; flowId: string }>(null);
    const [isSaving, setIsSaving] = useState(false);
    const latestRequest = useRef(0);

    const load = useCallback(async () => {
        if (!flowId) {
            return;
        }

        const request = ++latestRequest.current;

        try {
            const data = unwrapApiResponse(await api.get<FlowArtifacts>(path(flowId)));

            if (request === latestRequest.current) {
                setState({ data, flowId });
            }
        } catch (error) {
            toast.error(t('Failed to load saved files'), {
                description: getApiErrorMessage(error, t('Failed to load saved files')),
                id: 'flow-artifacts-error',
            });
        }
    }, [flowId]);

    useEffect(() => {
        // A save changes many files at once; one read after the last of them is enough.
        const timer = setTimeout(() => void load(), 300);

        return () => clearTimeout(timer);
    }, [load, revision]);

    const save = useCallback(async () => {
        if (!flowId) {
            return;
        }

        setIsSaving(true);

        try {
            const data = unwrapApiResponse(
                await api.post<FlowArtifacts>(`${path(flowId)}/save`, undefined, { timeout: 0 }),
            );

            latestRequest.current++;
            setState({ data, flowId });
            toast.success(t('Files saved from the sandbox'));
        } catch (error) {
            toast.error(t('Saving files failed'), { description: getApiErrorMessage(error, t('Saving files failed')) });
        } finally {
            setIsSaving(false);
        }
    }, [flowId]);

    return { artifacts: state?.flowId === flowId ? state.data : undefined, isSaving, save };
}
