import { useCallback, useEffect, useRef, useState } from 'react';

import { baseUrl } from '@/models/api';

import type { BrowserEvent, BrowserFrame, BrowserServerMessage, BrowserState } from './browser-protocol';

const RETRY_DELAYS = [1000, 2000, 5000, 10_000];

const socketUrl = (flowId: string) =>
    `${window.location.protocol === 'https:' ? 'wss' : 'ws'}://${window.location.host}${baseUrl}/flows/${flowId}/browser/ws`;

interface Session {
    flowId: string;
    frame: BrowserFrame | null;
    isConnected: boolean;
    state: BrowserState | null;
}

const emptySession = (flowId: string): Session => ({ flowId, frame: null, isConnected: false, state: null });

export function useBrowserSession(flowId: null | string, onError: (message: string) => void) {
    const [session, setSession] = useState<Session>(() => emptySession(flowId ?? ''));
    const [attempt, setAttempt] = useState(0);
    const socketRef = useRef<null | WebSocket>(null);
    const onErrorRef = useRef(onError);

    useEffect(() => {
        onErrorRef.current = onError;
    }, [onError]);

    useEffect(() => {
        if (!flowId) {
            return;
        }

        let retry: number | undefined;
        let failures = 0;
        let stopped = false;

        const update = (change: Partial<Session>) =>
            setSession((previous) => ({
                ...(previous.flowId === flowId ? previous : emptySession(flowId)),
                ...change,
            }));

        const connect = () => {
            const socket = new WebSocket(socketUrl(flowId));

            socketRef.current = socket;
            socket.onopen = () => update({ isConnected: true });

            socket.onmessage = ({ data }) => {
                const message = JSON.parse(String(data)) as BrowserServerMessage;

                failures = 0;

                if (message.type === 'error') {
                    onErrorRef.current(message.message);
                } else if (message.type === 'frame') {
                    update({ frame: message });
                } else {
                    update(message.status === 'active' ? { state: message } : { frame: null, state: message });
                }
            };

            socket.onclose = () => {
                if (stopped) {
                    return;
                }

                update({ isConnected: false });
                retry = window.setTimeout(connect, RETRY_DELAYS[Math.min(failures, RETRY_DELAYS.length - 1)]);
                failures += 1;
            };
        };

        connect();

        return () => {
            stopped = true;
            window.clearTimeout(retry);
            socketRef.current?.close();
            socketRef.current = null;
        };
    }, [flowId, attempt]);

    const send = useCallback((event: BrowserEvent) => {
        const socket = socketRef.current;

        if (socket?.readyState === WebSocket.OPEN) {
            socket.send(JSON.stringify(event));
        }
    }, []);

    const reconnect = useCallback(() => setAttempt((value) => value + 1), []);

    const current = session.flowId === flowId ? session : emptySession(flowId ?? '');

    return { ...current, reconnect, send };
}
