import { act, renderHook } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { useBrowserSession } from './use-browser-session';

class FakeSocket {
    static all: FakeSocket[] = [];
    static OPEN = 1;

    closed = false;
    onclose: (() => void) | null = null;
    onmessage: ((event: { data: string }) => void) | null = null;
    onopen: (() => void) | null = null;
    readyState = 0;
    sent: string[] = [];

    constructor(readonly url: string) {
        FakeSocket.all.push(this);
    }

    close() {
        this.closed = true;
        this.onclose?.();
    }

    open() {
        this.readyState = 1;
        this.onopen?.();
    }

    receive(message: object) {
        this.onmessage?.({ data: JSON.stringify(message) });
    }

    send(data: string) {
        this.sent.push(data);
    }
}

const socket = (index: number) => FakeSocket.all[index]!;
const active = { canControl: true, status: 'active', type: 'state' };
const frame = { data: 'AAAA', height: 1, id: 1, type: 'frame', width: 1 };

beforeEach(() => {
    FakeSocket.all = [];
    vi.useFakeTimers();
    vi.stubGlobal('WebSocket', FakeSocket);
});

afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
});

describe('useBrowserSession', () => {
    it('opens the socket of the flow and keeps the last state and frame', () => {
        const { result } = renderHook(() => useBrowserSession('7', vi.fn()));

        act(() => {
            socket(0).open();
            socket(0).receive(active);
            socket(0).receive(frame);
        });

        expect(socket(0).url).toBe('ws://localhost:3000/api/v1/flows/7/browser/ws');
        expect(result.current.isConnected).toBe(true);
        expect(result.current.state?.status).toBe('active');
        expect(result.current.frame?.data).toBe('AAAA');
    });

    it('drops the picture of a session that has ended', () => {
        const { result } = renderHook(() => useBrowserSession('7', vi.fn()));

        act(() => {
            socket(0).open();
            socket(0).receive(active);
            socket(0).receive(frame);
            socket(0).receive({ canControl: true, status: 'ended', type: 'state' });
        });

        expect(result.current.frame).toBeNull();
    });

    it('reports an error the server sends', () => {
        const onError = vi.fn();
        renderHook(() => useBrowserSession('7', onError));

        act(() => socket(0).receive({ message: 'the address is refused', type: 'error' }));

        expect(onError).toHaveBeenCalledWith('the address is refused');
    });

    it('connects again after the connection drops', () => {
        const { result } = renderHook(() => useBrowserSession('7', vi.fn()));

        act(() => {
            socket(0).open();
            socket(0).close();
        });
        expect(result.current.isConnected).toBe(false);
        act(() => vi.advanceTimersByTime(1000));

        expect(FakeSocket.all).toHaveLength(2);
    });

    it('shows nothing of the previous flow and stays closed after leaving', () => {
        const { rerender, result, unmount } = renderHook(({ flowId }) => useBrowserSession(flowId, vi.fn()), {
            initialProps: { flowId: '7' },
        });

        act(() => {
            socket(0).open();
            socket(0).receive(active);
        });
        rerender({ flowId: '8' });

        expect(result.current.state).toBeNull();
        expect(socket(0).closed).toBe(true);

        unmount();
        act(() => vi.advanceTimersByTime(60_000));

        expect(FakeSocket.all).toHaveLength(2);
    });

    it('sends only over an open socket', () => {
        const { result } = renderHook(() => useBrowserSession('7', vi.fn()));

        act(() => result.current.send({ type: 'start' }));
        act(() => socket(0).open());
        act(() => result.current.send({ type: 'reload' }));

        expect(socket(0).sent).toEqual(['{"type":"reload"}']);
    });
});
