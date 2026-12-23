import { Pencil, Plus, SquareTerminal, X } from 'lucide-react';
import { useState } from 'react';
import { toast } from 'sonner';

import ConfirmationDialog from '@/components/shared/confirmation-dialog';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Empty, EmptyContent, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from '@/components/ui/empty';
import { Input } from '@/components/ui/input';
import { Spinner } from '@/components/ui/spinner';
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs';
import { getApiErrorMessage } from '@/lib/axios';
import { t } from '@/lib/i18n';
import { useFlow } from '@/providers/flow-provider';
import { useUser } from '@/providers/user-provider';

import type { ShellTerminal } from './shell-protocol';

import { ShellView } from './shell-view';
import { useFlowTerminals } from './use-flow-terminals';

interface FlowShellPanelProps {
    flowId: string;
}

function FlowShell() {
    const { flowId } = useFlow();
    const { authInfo } = useUser();

    if (!authInfo?.privileges?.includes('terminals.shell')) {
        return (
            <Notice
                description={t('Ask an administrator for the permission to use terminals.')}
                title={t('No access')}
            />
        );
    }

    if (!flowId) {
        return null;
    }

    return (
        <FlowShellPanel
            flowId={flowId}
            key={flowId}
        />
    );
}

function FlowShellPanel({ flowId }: FlowShellPanelProps) {
    const terminals = useFlowTerminals(flowId);
    const activeKey = `shell-active-${flowId}`;
    const [selected, setSelected] = useState(() => localStorage.getItem(activeKey));
    const [isOpening, setIsOpening] = useState(false);
    const [renaming, setRenaming] = useState<null | ShellTerminal>(null);
    const [title, setTitle] = useState('');
    const [closing, setClosing] = useState<null | ShellTerminal>(null);

    const list = terminals.data?.terminals ?? [];
    const active = list.find((terminal) => terminal.id === selected) ?? list[0];
    const isSandboxRunning = !!terminals.data?.sandbox_running;
    const canOpen = isSandboxRunning && !isOpening && list.length < (terminals.data?.max ?? 0);

    const select = (id: string) => {
        setSelected(id);
        localStorage.setItem(activeKey, id);
    };

    const fail = (action: string) => (error: unknown) => {
        toast.error(action, { description: getApiErrorMessage(error, action) });
        void terminals.refresh();
    };

    const openTerminal = async () => {
        setIsOpening(true);

        try {
            select((await terminals.open({ cols: 80, rows: 24 })).id);
        } catch (error) {
            fail(t('Failed to open a terminal'))(error);
        } finally {
            setIsOpening(false);
        }
    };

    const submitRename = () => {
        if (renaming && title.trim()) {
            terminals.rename(renaming.id, title.trim()).catch(fail(t('Failed to rename the terminal')));
            setRenaming(null);
        }
    };

    if (!terminals.data) {
        return terminals.error ? (
            <Notice
                action={
                    <Button
                        onClick={() => void terminals.refresh()}
                        variant="outline"
                    >
                        {t('Try again')}
                    </Button>
                }
                description={terminals.error}
                title={t('Terminals did not load')}
            />
        ) : (
            <div
                aria-label={t('Loading terminals')}
                className="flex h-full items-center justify-center"
                role="status"
            >
                <Spinner />
            </div>
        );
    }

    const newButton = (
        <Button
            disabled={!canOpen}
            onClick={() => void openTerminal()}
            size="sm"
            variant="outline"
        >
            {isOpening ? <Spinner variant="circle" /> : <Plus />}
            {t('New terminal')}
        </Button>
    );

    if (!active) {
        return (
            <Notice
                action={isSandboxRunning ? newButton : undefined}
                description={
                    isSandboxRunning
                        ? t(
                              'Your own shell in the sandbox of this flow, beside the agents. It keeps running when you leave the page.',
                          )
                        : t(
                              'A terminal needs the running sandbox of the flow. It is not running now, or the flow is finished.',
                          )
                }
                title={isSandboxRunning ? t('No open terminals') : t('The sandbox is not running')}
            />
        );
    }

    return (
        <div className="flex size-full flex-col gap-2">
            <div className="flex flex-wrap items-center gap-2 p-px">
                <Tabs
                    className="max-w-full overflow-x-auto"
                    onValueChange={select}
                    value={active.id}
                >
                    <TabsList
                        aria-label={t('Open terminals')}
                        className="flex w-fit"
                    >
                        {list.map((terminal) => (
                            <TabsTrigger
                                key={terminal.id}
                                value={terminal.id}
                            >
                                {terminal.title}
                            </TabsTrigger>
                        ))}
                    </TabsList>
                </Tabs>
                <Button
                    aria-label={t('Rename terminal')}
                    onClick={() => {
                        setTitle(active.title);
                        setRenaming(active);
                    }}
                    size="icon-sm"
                    variant="ghost"
                >
                    <Pencil />
                </Button>
                <Button
                    aria-label={t('Close terminal')}
                    onClick={() => setClosing(active)}
                    size="icon-sm"
                    variant="ghost"
                >
                    <X />
                </Button>
                {newButton}
            </div>

            <ShellView
                flowId={flowId}
                key={active.id}
                onChange={terminals.refresh}
                terminalId={active.id}
            />

            <Dialog
                onOpenChange={(isOpen) => !isOpen && setRenaming(null)}
                open={!!renaming}
            >
                <DialogContent aria-describedby={undefined}>
                    <form
                        className="flex flex-col gap-4"
                        onSubmit={(event) => {
                            event.preventDefault();
                            submitRename();
                        }}
                    >
                        <DialogHeader>
                            <DialogTitle>{t('Rename terminal')}</DialogTitle>
                        </DialogHeader>
                        <Input
                            aria-label={t('Terminal name')}
                            autoFocus
                            maxLength={60}
                            onChange={(event) => setTitle(event.target.value)}
                            value={title}
                        />
                        <DialogFooter>
                            <Button
                                disabled={!title.trim()}
                                type="submit"
                            >
                                {t('Rename')}
                            </Button>
                        </DialogFooter>
                    </form>
                </DialogContent>
            </Dialog>

            <ConfirmationDialog
                confirmText={t('Close')}
                description={t('The shell and the programs it runs are stopped. Programs started with nohup go on.')}
                handleConfirm={() => {
                    if (closing) {
                        terminals.close(closing.id).catch(fail(t('Failed to close the terminal')));
                    }
                }}
                handleOpenChange={(isOpen) => !isOpen && setClosing(null)}
                isOpen={!!closing}
                itemName={closing?.title}
                itemType={t('terminal')}
                title={t('Close terminal')}
            />
        </div>
    );
}

function Notice({ action, description, title }: { action?: React.ReactNode; description: string; title: string }) {
    return (
        <Empty>
            <EmptyHeader>
                <EmptyMedia variant="icon">
                    <SquareTerminal />
                </EmptyMedia>
                <EmptyTitle>{title}</EmptyTitle>
                <EmptyDescription>{description}</EmptyDescription>
            </EmptyHeader>
            {action && <EmptyContent>{action}</EmptyContent>}
        </Empty>
    );
}

export default FlowShell;
