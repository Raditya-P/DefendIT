import {
    ArrowDown,
    ArrowLeft,
    ArrowRight,
    ArrowUp,
    ChevronDown,
    ChevronUp,
    ClipboardPaste,
    Copy,
    Minus,
    Plus,
    Search,
} from 'lucide-react';
import { useState } from 'react';

import { useTerminalSearch } from '@/components/shared/terminal/use-terminal-search';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { InputGroup, InputGroupAddon, InputGroupButton, InputGroupInput } from '@/components/ui/input-group';
import { useTheme } from '@/hooks/use-theme';
import { t } from '@/lib/i18n';

import { type ShellConnection, useShellTerminal } from './use-shell-terminal';

const FONT_SIZE_KEY = 'shell-font-size';
const MIN_FONT_SIZE = 9;
const MAX_FONT_SIZE = 24;

const CONNECTION_LABELS: Record<ShellConnection, string> = {
    connected: t('Connected'),
    connecting: t('Connecting...'),
    ended: t('Ended'),
    reconnecting: t('Reconnecting...'),
};

const readFontSize = () => {
    const stored = Number(localStorage.getItem(FONT_SIZE_KEY));

    return stored >= MIN_FONT_SIZE && stored <= MAX_FONT_SIZE ? stored : 13;
};

interface ShellViewProps {
    flowId: string;
    onChange: () => void;
    terminalId: string;
}

export function ShellView({ flowId, onChange, terminalId }: ShellViewProps) {
    const { theme } = useTheme();
    const [fontSize, setFontSize] = useState(readFontSize);
    const [searchValue, setSearchValue] = useState('');
    const { connection, containerRef, copy, isControlDown, paste, searchAddon, sendKey, toggleControl } =
        useShellTerminal({ flowId, fontSize, onChange, terminalId, theme });
    const { findNext, findPrevious } = useTerminalSearch(searchAddon, !!searchAddon, searchValue, theme);

    const changeFontSize = (step: number) => {
        const next = Math.min(MAX_FONT_SIZE, Math.max(MIN_FONT_SIZE, fontSize + step));

        setFontSize(next);
        localStorage.setItem(FONT_SIZE_KEY, String(next));
    };

    return (
        <div className="flex min-h-0 flex-1 flex-col gap-2">
            <div className="flex flex-wrap items-center gap-2 p-px">
                <InputGroup className="min-w-40 flex-1">
                    <InputGroupAddon>
                        <Search />
                    </InputGroupAddon>
                    <InputGroupInput
                        aria-label={t('Search this terminal')}
                        autoComplete="off"
                        onChange={(event) => setSearchValue(event.target.value)}
                        onKeyDown={(event) => {
                            if (event.key === 'Enter') {
                                (event.shiftKey ? findPrevious : findNext)();
                            }
                        }}
                        placeholder={t('Search...')}
                        value={searchValue}
                    />
                    {searchValue && (
                        <InputGroupAddon align="inline-end">
                            <InputGroupButton
                                aria-label={t('Previous match')}
                                onClick={findPrevious}
                                size="icon-xs"
                            >
                                <ChevronUp />
                            </InputGroupButton>
                            <InputGroupButton
                                aria-label={t('Next match')}
                                onClick={findNext}
                                size="icon-xs"
                            >
                                <ChevronDown />
                            </InputGroupButton>
                        </InputGroupAddon>
                    )}
                </InputGroup>
                <Button
                    aria-label={t('Smaller text')}
                    disabled={fontSize <= MIN_FONT_SIZE}
                    onClick={() => changeFontSize(-1)}
                    size="icon-sm"
                    variant="outline"
                >
                    <Minus />
                </Button>
                <Button
                    aria-label={t('Larger text')}
                    disabled={fontSize >= MAX_FONT_SIZE}
                    onClick={() => changeFontSize(1)}
                    size="icon-sm"
                    variant="outline"
                >
                    <Plus />
                </Button>
                <Button
                    aria-label={t('Copy selection')}
                    onClick={() => void copy()}
                    size="icon-sm"
                    variant="outline"
                >
                    <Copy />
                </Button>
                <Button
                    aria-label={t('Paste')}
                    onClick={() => void paste()}
                    size="icon-sm"
                    variant="outline"
                >
                    <ClipboardPaste />
                </Button>
                <Badge
                    role="status"
                    variant="outline"
                >
                    {CONNECTION_LABELS[connection]}
                </Badge>
            </div>

            <div
                aria-label={t('Shell terminal')}
                className="min-h-48 flex-1 overflow-hidden"
                ref={containerRef}
                role="group"
            />

            <div
                aria-label={t('Terminal keys')}
                className="flex gap-1 overflow-x-auto pb-1 lg:hidden pointer-coarse:flex"
                role="toolbar"
            >
                <Button
                    onClick={() => sendKey('Escape')}
                    size="sm"
                    variant="outline"
                >
                    {t('Esc')}
                </Button>
                <Button
                    onClick={() => sendKey('Tab')}
                    size="sm"
                    variant="outline"
                >
                    {t('Tab')}
                </Button>
                <Button
                    aria-pressed={isControlDown}
                    onClick={toggleControl}
                    size="sm"
                    variant={isControlDown ? 'default' : 'outline'}
                >
                    {t('Ctrl')}
                </Button>
                {(
                    [
                        ['left', ArrowLeft],
                        ['up', ArrowUp],
                        ['down', ArrowDown],
                        ['right', ArrowRight],
                    ] as const
                ).map(([key, Icon]) => (
                    <Button
                        aria-label={t('Arrow {key}', { key })}
                        key={key}
                        onClick={() => sendKey(key)}
                        size="icon-sm"
                        variant="outline"
                    >
                        <Icon />
                    </Button>
                ))}
            </div>
        </div>
    );
}
