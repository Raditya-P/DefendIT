import { FitAddon } from '@xterm/addon-fit';
import '@xterm/xterm/css/xterm.css';
import { SearchAddon } from '@xterm/addon-search';
import { Unicode11Addon } from '@xterm/addon-unicode11';
import { Terminal } from '@xterm/xterm';
import { useCallback, useEffect, useRef, useState } from 'react';
import { toast } from 'sonner';

import { getTerminalTheme, isDarkMode, TERMINAL_OPTIONS } from '@/components/shared/terminal/terminal-config';
import { copyToClipboard } from '@/lib/clipboard';
import { t } from '@/lib/i18n';

import {
    ACK_BYTES,
    ARROW_KEYS,
    arrowSequence,
    reconnectDelay,
    type ShellMessage,
    terminalSocketUrl,
    withControl,
} from './shell-protocol';

export type ShellConnection = 'connected' | 'connecting' | 'ended' | 'reconnecting';

interface UseShellTerminalParams {
    flowId: string;
    fontSize: number;
    /** Called when the server says the shell is over or the connection drops, so that the list is read again. */
    onChange: () => void;
    terminalId: string;
    theme: 'dark' | 'light' | 'system';
}

export function useShellTerminal({ flowId, fontSize, onChange, terminalId, theme }: UseShellTerminalParams) {
    const containerRef = useRef<HTMLDivElement | null>(null);
    const terminalRef = useRef<null | Terminal>(null);
    const fitRef = useRef<FitAddon | null>(null);
    const sendRef = useRef<(data: string) => void>(() => {});
    const onChangeRef = useRef(onChange);
    const controlRef = useRef(false);
    const [connection, setConnection] = useState<ShellConnection>('connecting');
    const [isControlDown, setIsControlDown] = useState(false);
    const [searchAddon, setSearchAddon] = useState<null | SearchAddon>(null);

    useEffect(() => {
        onChangeRef.current = onChange;
    }, [onChange]);

    useEffect(() => {
        const container = containerRef.current;

        if (!container) {
            return;
        }

        const terminal = new Terminal({
            ...TERMINAL_OPTIONS,
            convertEol: false,
            cursorBlink: true,
            disableStdin: false,
            fontWeight: 400,
        });
        const fit = new FitAddon();
        const search = new SearchAddon();

        terminal.loadAddon(fit);
        terminal.loadAddon(search);
        terminal.loadAddon(new Unicode11Addon());
        terminal.unicode.activeVersion = '11';
        terminalRef.current = terminal;
        fitRef.current = fit;
        // The handle e2e tests and devtools read the buffer through.
        (container as HTMLDivElement & { xterm?: Terminal }).xterm = terminal;

        const encoder = new TextEncoder();
        let socket: null | WebSocket = null;
        let retry: ReturnType<typeof setTimeout> | undefined;
        let attempt = 0;
        let isDisposed = false;
        // Bytes of earlier output still to be written; the terminal answers the queries found in them, and
        // those answers must not reach the shell a second time.
        let replaying = 0;

        const sendText = (message: object) => {
            if (socket?.readyState === WebSocket.OPEN) {
                socket.send(JSON.stringify(message));
            }
        };

        const send = (data: string) => {
            if (socket?.readyState === WebSocket.OPEN && data) {
                const bytes = encoder.encode(data);

                // The server takes no message above 128 KiB, and a paste may be larger.
                for (let at = 0; at < bytes.length; at += 64 * 1024) {
                    socket.send(bytes.subarray(at, at + 64 * 1024));
                }
            }
        };

        sendRef.current = send;

        const connect = () => {
            const ws = new WebSocket(terminalSocketUrl(window.location, flowId, terminalId));
            let unconfirmed = 0;
            let isOver = false;

            ws.binaryType = 'arraybuffer';
            socket = ws;

            ws.onmessage = (event: MessageEvent<ArrayBuffer | string>) => {
                if (typeof event.data === 'string') {
                    const message = JSON.parse(event.data) as ShellMessage;

                    if (message.type === 'replay') {
                        attempt = 0;
                        replaying = message.bytes ?? 0;
                        terminal.reset();
                        setConnection('connected');
                        sendText({ cols: terminal.cols, rows: terminal.rows, type: 'resize' });
                    } else if (message.type === 'exit') {
                        isOver = true;
                        setConnection('ended');
                        terminal.write(`\r\n[${t('the shell has ended')}]\r\n`);
                        onChangeRef.current();
                    } else if (message.type === 'lost') {
                        terminal.write(`\r\n[${t('output skipped')}]\r\n`);
                    } else if (message.type === 'notice') {
                        toast.warning(message.message);
                    }

                    return;
                }

                const chunk = new Uint8Array(event.data);

                terminal.write(chunk, () => {
                    replaying = Math.max(0, replaying - chunk.length);
                    unconfirmed += chunk.length;

                    if (unconfirmed >= ACK_BYTES && ws.readyState === WebSocket.OPEN) {
                        ws.send(JSON.stringify({ bytes: unconfirmed, type: 'ack' }));
                        unconfirmed = 0;
                    }
                });
            };

            ws.onclose = () => {
                if (isDisposed || isOver) {
                    return;
                }

                setConnection('reconnecting');
                onChangeRef.current();
                retry = setTimeout(connect, reconnectDelay(attempt++));
            };
        };

        const dataListener = terminal.onData((data) => {
            if (replaying > 0) {
                return;
            }

            if (controlRef.current) {
                controlRef.current = false;
                setIsControlDown(false);
                send(withControl(data));

                return;
            }

            send(data);
        });
        const resizeListener = terminal.onResize(({ cols, rows }) => sendText({ cols, rows, type: 'resize' }));

        terminal.attachCustomKeyEventHandler((event) => {
            if (event.type !== 'keydown' || !event.ctrlKey || !event.shiftKey) {
                return true;
            }

            // Ctrl+Shift+V stays with the browser, which pastes into the terminal by itself.
            if (event.code === 'KeyC') {
                event.preventDefault();
                void copyToClipboard(terminal.getSelection());

                return false;
            }

            return event.code !== 'KeyV';
        });

        const safeFit = () => {
            if (container.offsetHeight > 0 && container.offsetWidth > 0) {
                fit.fit();
            }
        };

        const observer = new ResizeObserver(safeFit);

        const frame = requestAnimationFrame(() => {
            terminal.open(container);
            observer.observe(container);
            safeFit();
            setSearchAddon(search);
            connect();
            terminal.focus();
        });

        return () => {
            isDisposed = true;
            cancelAnimationFrame(frame);
            clearTimeout(retry);
            observer.disconnect();
            socket?.close();
            dataListener.dispose();
            resizeListener.dispose();
            terminal.dispose();
            terminalRef.current = null;
            delete (container as HTMLDivElement & { xterm?: Terminal }).xterm;
            setSearchAddon(null);
            setConnection('connecting');
        };
    }, [flowId, terminalId]);

    useEffect(() => {
        const terminal = terminalRef.current;

        if (!terminal) {
            return;
        }

        const apply = () => {
            terminal.options.theme = getTerminalTheme(isDarkMode(theme));
        };

        const media = window.matchMedia('(prefers-color-scheme: dark)');

        apply();
        media.addEventListener('change', apply);

        return () => media.removeEventListener('change', apply);
    }, [theme, flowId, terminalId]);

    useEffect(() => {
        const terminal = terminalRef.current;

        if (terminal) {
            terminal.options.fontSize = fontSize;

            if (containerRef.current?.offsetHeight) {
                fitRef.current?.fit();
            }
        }
    }, [fontSize, flowId, terminalId]);

    const sendKey = useCallback((key: 'Escape' | 'Tab' | keyof typeof ARROW_KEYS) => {
        const terminal = terminalRef.current;

        if (!terminal) {
            return;
        }

        if (key === 'Escape') {
            sendRef.current('\x1b');
        } else if (key === 'Tab') {
            sendRef.current('\t');
        } else {
            sendRef.current(arrowSequence(key, terminal.modes.applicationCursorKeysMode));
        }

        terminal.focus();
    }, []);

    const toggleControl = useCallback(() => {
        controlRef.current = !controlRef.current;
        setIsControlDown(controlRef.current);
        terminalRef.current?.focus();
    }, []);

    const copy = useCallback(async () => {
        const selection = terminalRef.current?.getSelection();

        if (!selection) {
            toast.info(t('Select some text in the terminal first'));
        } else if (await copyToClipboard(selection)) {
            toast.success(t('Copied to clipboard'));
        } else {
            toast.error(t('Failed to copy'));
        }
    }, []);

    const paste = useCallback(async () => {
        try {
            terminalRef.current?.paste(await navigator.clipboard.readText());
            terminalRef.current?.focus();
        } catch {
            toast.error(t('The browser did not allow reading the clipboard'), {
                description: t('Use the paste command of your keyboard or long-press menu instead.'),
            });
        }
    }, []);

    return { connection, containerRef, copy, isControlDown, paste, searchAddon, sendKey, toggleControl };
}
