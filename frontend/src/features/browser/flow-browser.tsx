import type { FormEvent } from 'react';

import { ArrowLeft, ArrowRight, Globe, Plus, Power, RotateCw, X } from 'lucide-react';
import { useCallback, useEffect, useRef, useState } from 'react';
import { toast } from 'sonner';

import ConfirmationDialog from '@/components/shared/confirmation-dialog';
import { ErrorState } from '@/components/shared/error-state';
import { LoadingState } from '@/components/shared/loading-state';
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert';
import { Button } from '@/components/ui/button';
import { Empty, EmptyContent, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from '@/components/ui/empty';
import { Input } from '@/components/ui/input';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { t } from '@/lib/i18n';
import { cn } from '@/lib/utils';
import { useFlow } from '@/providers/flow-provider';

import type { BrowserEvent, BrowserState } from './browser-protocol';

import BrowserScreen from './browser-screen';
import { useBrowserSession } from './use-browser-session';

const SIZES = [
    { label: t('Fit panel'), value: 'fit' },
    { label: t('Desktop'), value: 'desktop' },
    { label: t('Laptop'), value: 'laptop' },
    { label: t('Tablet'), value: 'tablet' },
    { label: t('Phone'), value: 'phone' },
];

const RESIZE_DELAY = 300;

type Send = (event: BrowserEvent) => void;

function AddressField({ disabled, send, url }: { disabled: boolean; send: Send; url: string }) {
    // While the user edits, what the page does must not overwrite the field.
    const [draft, setDraft] = useState<null | string>(null);

    const handleSubmit = (event: FormEvent) => {
        event.preventDefault();
        const address = (draft ?? url).trim();

        if (address) {
            send({ type: 'navigate', url: address });
            setDraft(null);
        }
    };

    return (
        <form
            className="min-w-40 flex-1"
            onSubmit={handleSubmit}
        >
            <Input
                aria-label={t('Address')}
                autoCapitalize="off"
                autoComplete="off"
                className="h-8"
                disabled={disabled}
                onBlur={() => setDraft(null)}
                onChange={(event) => setDraft(event.target.value)}
                placeholder={t('Enter an address')}
                spellCheck={false}
                value={draft ?? (url === 'about:blank' ? '' : url)}
            />
        </form>
    );
}

function FlowBrowser() {
    const { flowId } = useFlow();
    const showError = useCallback((message: string) => toast.error(message), []);
    const { frame, isConnected, reconnect, send, state } = useBrowserSession(flowId, showError);
    const [isClosing, setIsClosing] = useState(false);
    const panelRef = useRef<HTMLDivElement>(null);
    const preset = state?.viewport?.preset;
    const canControl = !!state?.canControl && isConnected;

    const fit = useCallback(() => {
        const width = Math.round(panelRef.current?.clientWidth ?? 0);

        if (width > 0) {
            // The height of the panel depends on the picture, so it comes from the screen.
            send({ height: Math.round(window.innerHeight * 0.65), size: 'fit', type: 'viewport', width });
        }
    }, [send]);

    useEffect(() => {
        const panel = panelRef.current;

        if (preset !== 'fit' || !canControl || !panel) {
            return;
        }

        let timer: number | undefined;
        const observer = new ResizeObserver(() => {
            window.clearTimeout(timer);
            timer = window.setTimeout(fit, RESIZE_DELAY);
        });

        observer.observe(panel);

        return () => {
            window.clearTimeout(timer);
            observer.disconnect();
        };
    }, [canControl, fit, preset]);

    if (!state) {
        return <LoadingState title={t('Connecting to the browser...')} />;
    }

    if (state.status !== 'active') {
        return (
            <NoSession
                canControl={canControl}
                onRetry={reconnect}
                onStart={() => send({ type: 'start' })}
                state={state}
            />
        );
    }

    const tabs = state.tabs ?? [];
    const shown = tabs.find((tab) => tab.active);

    return (
        <div
            className="flex flex-col gap-2 pb-4"
            ref={panelRef}
        >
            {!isConnected && (
                <Alert role="status">
                    <AlertTitle>{t('Reconnecting to the browser...')}</AlertTitle>
                </Alert>
            )}

            <div
                aria-label={t('Browser tabs')}
                className="flex flex-wrap items-center gap-1"
                role="group"
            >
                {tabs.map((tab) => (
                    <div
                        className={cn('flex max-w-48 items-center rounded-md border', tab.active && 'bg-accent')}
                        key={tab.id}
                    >
                        <Button
                            aria-pressed={tab.active}
                            className="min-w-0 justify-start"
                            disabled={!canControl}
                            onClick={() => send({ action: 'switch', tab: tab.id, type: 'tab' })}
                            size="xs"
                            title={tab.url}
                            variant="ghost"
                        >
                            <span className="truncate">{tab.loading ? t('Loading...') : tab.title}</span>
                        </Button>
                        {tabs.length > 1 && (
                            <Button
                                aria-label={t('Close tab {title}', { title: tab.title })}
                                disabled={!canControl}
                                onClick={() => send({ action: 'close', tab: tab.id, type: 'tab' })}
                                size="icon-xs"
                                variant="ghost"
                            >
                                <X />
                            </Button>
                        )}
                    </div>
                ))}
                <Button
                    aria-label={t('New tab')}
                    disabled={!canControl}
                    onClick={() => send({ action: 'new', type: 'tab' })}
                    size="icon-xs"
                    variant="ghost"
                >
                    <Plus />
                </Button>
            </div>

            <div className="flex flex-wrap items-center gap-1">
                <Button
                    aria-label={t('Back')}
                    disabled={!canControl}
                    onClick={() => send({ type: 'back' })}
                    size="icon-sm"
                    variant="ghost"
                >
                    <ArrowLeft />
                </Button>
                <Button
                    aria-label={t('Forward')}
                    disabled={!canControl}
                    onClick={() => send({ type: 'forward' })}
                    size="icon-sm"
                    variant="ghost"
                >
                    <ArrowRight />
                </Button>
                <Button
                    aria-label={t('Reload')}
                    disabled={!canControl}
                    onClick={() => send({ type: 'reload' })}
                    size="icon-sm"
                    variant="ghost"
                >
                    <RotateCw />
                </Button>
                <AddressField
                    disabled={!canControl}
                    key={shown?.id}
                    send={send}
                    url={shown?.url ?? ''}
                />
                <Select
                    disabled={!canControl}
                    onValueChange={(size) => (size === 'fit' ? fit() : send({ size, type: 'viewport' }))}
                    value={preset}
                >
                    <SelectTrigger
                        aria-label={t('Window size')}
                        className="w-32"
                    >
                        <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                        {SIZES.map(({ label, value }) => (
                            <SelectItem
                                key={value}
                                value={value}
                            >
                                {label}
                            </SelectItem>
                        ))}
                    </SelectContent>
                </Select>
                <Button
                    disabled={!canControl}
                    onClick={() => setIsClosing(true)}
                    size="sm"
                    variant="outline"
                >
                    <Power />
                    {t('Close session')}
                </Button>
            </div>

            {state.dialog && (
                <PageDialog
                    canControl={canControl}
                    dialog={state.dialog}
                    key={`${state.dialog.type}:${state.dialog.message}`}
                    send={send}
                />
            )}
            {shown?.crashed && (
                <Alert variant="destructive">
                    <AlertTitle>{t('The page crashed')}</AlertTitle>
                    <AlertDescription>{t('Reload it, or open another address.')}</AlertDescription>
                </Alert>
            )}

            {frame ? (
                <BrowserScreen
                    canControl={canControl}
                    frame={frame}
                    send={send}
                />
            ) : (
                <LoadingState title={t('Waiting for the picture...')} />
            )}

            <ConfirmationDialog
                confirmIcon={<Power />}
                confirmText={t('Close session')}
                description={t('Its tabs, cookies and sign-ins are discarded. Files it saved stay with the flow.')}
                handleConfirm={() => send({ type: 'close' })}
                handleOpenChange={setIsClosing}
                isOpen={isClosing}
                title={t('Close the browser session?')}
            />
        </div>
    );
}

function NoSession({
    canControl,
    onRetry,
    onStart,
    state,
}: {
    canControl: boolean;
    onRetry: () => void;
    onStart: () => void;
    state: BrowserState;
}) {
    if (state.status === 'unreachable') {
        return (
            <ErrorState
                message={state.reason}
                onRetry={onRetry}
                title={t('The browser service is not reachable')}
            />
        );
    }

    const { description, title } = {
        disabled: {
            description: t('An administrator can switch it on with LIVE_BROWSER_ENABLED.'),
            title: t('The live browser is switched off'),
        },
        ended: { description: state.reason, title: t('The browser session ended') },
        finished: {
            description: t('Its browser session is closed. Screenshots and downloads stay with the flow.'),
            title: t('This flow has finished'),
        },
        none: {
            description: t(
                'A Chrome window of this flow that you and its agents share. Start it, or let an agent do so.',
            ),
            title: t('No browser session'),
        },
    }[state.status as 'disabled' | 'ended' | 'finished' | 'none'];
    const canStart = state.status === 'none' || state.status === 'ended';

    return (
        <Empty>
            <EmptyHeader>
                <EmptyMedia variant="icon">
                    <Globe />
                </EmptyMedia>
                <EmptyTitle>{title}</EmptyTitle>
                <EmptyDescription>{description}</EmptyDescription>
            </EmptyHeader>
            {canStart && (
                <EmptyContent>
                    <Button
                        disabled={!canControl}
                        onClick={onStart}
                    >
                        {state.status === 'ended' ? t('Start again') : t('Start browser')}
                    </Button>
                </EmptyContent>
            )}
        </Empty>
    );
}

function PageDialog({
    canControl,
    dialog,
    send,
}: {
    canControl: boolean;
    dialog: NonNullable<BrowserState['dialog']>;
    send: Send;
}) {
    const [text, setText] = useState(dialog.default);
    const answer = (accept: boolean) => send({ accept, text, type: 'dialog' });

    return (
        <Alert>
            <AlertTitle>{t('The page is waiting for an answer')}</AlertTitle>
            <AlertDescription className="gap-2">
                <p className="break-all whitespace-pre-wrap">{dialog.message}</p>
                {dialog.type === 'prompt' && (
                    <Input
                        aria-label={t('Answer to the page')}
                        disabled={!canControl}
                        onChange={(event) => setText(event.target.value)}
                        value={text}
                    />
                )}
                <div className="flex gap-2">
                    <Button
                        disabled={!canControl}
                        onClick={() => answer(true)}
                        size="sm"
                    >
                        OK
                    </Button>
                    {dialog.type !== 'alert' && (
                        <Button
                            disabled={!canControl}
                            onClick={() => answer(false)}
                            size="sm"
                            variant="outline"
                        >
                            {t('Cancel')}
                        </Button>
                    )}
                </div>
            </AlertDescription>
        </Alert>
    );
}

export default FlowBrowser;
