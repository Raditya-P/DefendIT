import { baseUrl } from '@/models/api';

export interface FlowTerminals {
    max: number;
    sandbox_running: boolean;
    terminals: ShellTerminal[];
}

export interface ShellMessage {
    bytes?: number;
    code?: number;
    message?: string;
    type: 'exit' | 'lost' | 'notice' | 'replay';
}

export interface ShellTerminal {
    created_at: string;
    id: string;
    title: string;
}

/** How many written bytes are confirmed to the server at once. */
export const ACK_BYTES = 64 * 1024;

export const ARROW_KEYS = { down: 'B', left: 'D', right: 'C', up: 'A' } as const;

export const terminalsPath = (flowId: string) => `/flows/${flowId}/terminals`;

export const terminalSocketUrl = (location: { host: string; protocol: string }, flowId: string, terminalId: string) =>
    `${location.protocol === 'https:' ? 'wss' : 'ws'}://${location.host}${baseUrl}${terminalsPath(flowId)}/${terminalId}/ws`;

/** A program in application cursor mode (vim, less) expects the arrows in their other form. */
export const arrowSequence = (key: keyof typeof ARROW_KEYS, applicationMode: boolean) =>
    `\x1b${applicationMode ? 'O' : '['}${ARROW_KEYS[key]}`;

/** What the key that follows the on-screen Ctrl key sends. */
export const withControl = (data: string): string => {
    if (data === ' ') {
        return '\x00';
    }

    const code = data.length === 1 ? data.toUpperCase().charCodeAt(0) : 0;

    return code >= 0x40 && code <= 0x5f ? String.fromCharCode(code & 0x1f) : data;
};

export const reconnectDelay = (attempt: number) => Math.min(500 * 2 ** attempt, 10_000);
