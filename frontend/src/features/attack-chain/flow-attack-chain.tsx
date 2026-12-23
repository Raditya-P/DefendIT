import { ChevronLeft, ChevronRight, Eye, ScanSearch, Search, Waypoints } from 'lucide-react';
import { useCallback, useMemo, useState } from 'react';
import { toast } from 'sonner';

import type { AttackNodeKind } from '@/graphql/types';

import { ErrorState } from '@/components/shared/error-state';
import { LoadingState } from '@/components/shared/loading-state';
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert';
import { Button } from '@/components/ui/button';
import {
    DropdownMenu,
    DropdownMenuCheckboxItem,
    DropdownMenuContent,
    DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu';
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from '@/components/ui/empty';
import { Input } from '@/components/ui/input';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Spinner } from '@/components/ui/spinner';
import { t } from '@/lib/i18n';
import { cn } from '@/lib/utils';
import { useFlow } from '@/providers/flow-provider';

import type { ChainNode } from './chain';
import type { CameraChoice } from './graph-canvas';
import type { View } from './views';

import { graphAt, kindLabels, KINDS, momentsOf } from './chain';
import { ChainTables } from './chain-tables';
import { fold } from './fold';
import { GraphCanvas } from './graph-canvas';
import { NodeDetails } from './node-details';
import { NodeList } from './node-list';
import { TimelineBar } from './timeline-bar';
import { useAttackChain } from './use-attack-chain';
import { escalationsOf, viewOf, VIEWS } from './views';

const ALL_CREDENTIALS = 'all';

const matching = (nodes: ChainNode[], query: string): ChainNode[] => {
    const term = query.trim().toLowerCase();

    if (!term) {
        return [];
    }

    return nodes.filter((node) =>
        [node.label, node.key, ...Object.values(node.properties)].some((text) => text.toLowerCase().includes(term)),
    );
};

function AttackChainPanel({ flowId }: { flowId: null | string }) {
    const { error, graph, isLoading, isReading, read, readError, refetch } = useAttackChain(flowId);
    const [view, setView] = useState<View>('main');
    const [moment, setMoment] = useState<null | number>(null);
    const [hidden, setHidden] = useState<ReadonlySet<AttackNodeKind>>(new Set());
    const [credential, setCredential] = useState(ALL_CREDENTIALS);
    const [escalation, setEscalation] = useState<null | string>(null);
    const [opened, setOpened] = useState<ReadonlySet<string>>(new Set());
    const [selected, setSelected] = useState<null | string>(null);
    const [focus, setFocus] = useState<null | string>(null);
    const [camera, setCamera] = useState<CameraChoice | null>(null);
    const [query, setQuery] = useState('');
    const [match, setMatch] = useState(-1);
    const [isFullScreen, setIsFullScreen] = useState(false);

    const moments = useMemo(() => momentsOf(graph), [graph]);
    const then = useMemo(() => (moment === null ? graph : graphAt(graph, moment)), [graph, moment]);
    const credentials = useMemo(() => then.nodes.filter((node) => node.kind === 'credential'), [then]);
    const chosenCredential = credentials.find(({ id }) => id === credential)?.id ?? null;
    const escalations = useMemo(() => escalationsOf(then), [then]);
    const event = Math.max(
        0,
        escalations.findIndex(({ id }) => id === escalation),
    );
    const shown = useMemo(
        () => viewOf(then, view, { credential: chosenCredential, escalation, hidden }),
        [chosenCredential, escalation, hidden, then, view],
    );
    const folded = useMemo(() => fold(shown, opened), [opened, shown]);
    const matches = useMemo(() => matching(shown.nodes, query), [query, shown]);
    const node = then.nodes.find(({ id }) => id === selected);
    const current = match >= 0 && match < matches.length ? match : -1;

    const resetCamera = useCallback(() => {
        setCamera(null);
        setFocus(null);
    }, []);

    const reveal = useCallback(
        (nodeId: string) => {
            setSelected(nodeId);

            const card = folded.cards.find(({ id }) => id === folded.cardOf.get(nodeId));

            if (card?.members) {
                setOpened((previous) => new Set(previous).add(card.group!));
            }

            setCamera(null);
            setFocus(nodeId);
        },
        [folded],
    );

    const goToMatch = (step: number) => {
        if (!matches.length) {
            return;
        }

        const next =
            current < 0 ? (step > 0 ? 0 : matches.length - 1) : (current + step + matches.length) % matches.length;

        setMatch(next);
        reveal(matches[next]!.id);
    };

    const handleRead = async () => {
        try {
            await read();
        } catch (readFailure) {
            toast.error(t('Failed to read the results'), { description: (readFailure as Error).message });
        }
    };

    if (isLoading) {
        return <LoadingState title={t('Loading the attack chain...')} />;
    }

    if (error) {
        return (
            <ErrorState
                message={error.message}
                onRetry={refetch}
                title={t('Error loading the attack chain')}
            />
        );
    }

    const readButton = (
        <Button
            disabled={isReading}
            onClick={handleRead}
            size="sm"
            variant="outline"
        >
            {isReading ? <Spinner /> : <ScanSearch />}
            {isReading ? t('Reading the results...') : t('Read the results so far')}
        </Button>
    );
    const failure = readError && !isReading && (
        <Alert variant="destructive">
            <AlertTitle>{t('Not all results were read')}</AlertTitle>
            <AlertDescription className="wrap-anywhere">{readError}</AlertDescription>
        </Alert>
    );

    if (!graph.nodes.length) {
        return (
            <div className="flex flex-col gap-4 pb-4">
                {failure}
                <Empty>
                    <EmptyHeader>
                        <EmptyMedia variant="icon">
                            <Waypoints />
                        </EmptyMedia>
                        <EmptyTitle>{t('Nothing is known yet')}</EmptyTitle>
                        <EmptyDescription>
                            {t(
                                'Hosts, services, weaknesses and access appear here while the agents work. For a flow that ran without this, have its results read.',
                            )}
                        </EmptyDescription>
                    </EmptyHeader>
                    {readButton}
                </Empty>
            </div>
        );
    }

    return (
        <div
            className={cn(
                'flex flex-col gap-3 pb-4',
                isFullScreen && 'bg-background fixed inset-0 z-40 overflow-auto p-4',
            )}
            onKeyDown={(keyEvent) => {
                if (keyEvent.key === 'Escape' && !keyEvent.defaultPrevented) {
                    setIsFullScreen(false);
                }
            }}
        >
            <div className="flex flex-wrap items-center gap-2">
                <Select
                    onValueChange={(value) => {
                        setView(value as View);
                        setMatch(-1);
                        resetCamera();
                    }}
                    value={view}
                >
                    <SelectTrigger
                        aria-label={t('View|of the attack chain')}
                        className="h-8 w-52"
                    >
                        <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                        {VIEWS.map(({ label, value }) => (
                            <SelectItem
                                key={value}
                                value={value}
                            >
                                {label}
                            </SelectItem>
                        ))}
                    </SelectContent>
                </Select>
                <DropdownMenu>
                    <DropdownMenuTrigger asChild>
                        <Button
                            size="sm"
                            variant="outline"
                        >
                            <Eye />
                            {t('Kinds')}
                            {hidden.size > 0 && ` ${t('({count} hidden)', { count: hidden.size })}`}
                        </Button>
                    </DropdownMenuTrigger>
                    <DropdownMenuContent>
                        {KINDS.map((kind) => (
                            <DropdownMenuCheckboxItem
                                checked={!hidden.has(kind)}
                                key={kind}
                                onCheckedChange={(checked) => {
                                    const next = new Set(hidden);

                                    if (checked) {
                                        next.delete(kind);
                                    } else {
                                        next.add(kind);
                                    }

                                    setHidden(next);
                                }}
                                onSelect={(selectEvent) => selectEvent.preventDefault()}
                            >
                                {kindLabels[kind].one}
                            </DropdownMenuCheckboxItem>
                        ))}
                    </DropdownMenuContent>
                </DropdownMenu>
                <div className="relative min-w-40 flex-1">
                    <Search className="text-muted-foreground pointer-events-none absolute top-1/2 left-2 size-4 -translate-y-1/2" />
                    <Input
                        aria-label={t('Search the graph')}
                        className="h-8 pl-8"
                        onChange={(changeEvent) => {
                            setQuery(changeEvent.target.value);
                            setMatch(-1);
                        }}
                        onKeyDown={(keyEvent) => {
                            if (keyEvent.key === 'Enter' && !keyEvent.nativeEvent.isComposing) {
                                keyEvent.preventDefault();
                                goToMatch(keyEvent.shiftKey ? -1 : 1);
                            }
                        }}
                        placeholder={t('Search')}
                        type="search"
                        value={query}
                    />
                </div>
                <span
                    className="text-muted-foreground text-xs tabular-nums"
                    role="status"
                >
                    {query.trim() &&
                        (current < 0
                            ? `${matches.length} ${matches.length === 1 ? t('match') : t('matches')}`
                            : t('{current} of {count}', { count: matches.length, current: current + 1 }))}
                </span>
                {opened.size > 0 && (
                    <Button
                        onClick={() => {
                            setOpened(new Set());
                            resetCamera();
                        }}
                        size="sm"
                        variant="ghost"
                    >
                        {t('Fold groups again')}
                    </Button>
                )}
                {readButton}
            </div>
            {failure}

            {view === 'access' && (
                <Select
                    onValueChange={(value) => {
                        setCredential(value);
                        resetCamera();
                    }}
                    value={chosenCredential ?? ALL_CREDENTIALS}
                >
                    <SelectTrigger
                        aria-label={t('Credential')}
                        className="h-8 w-72 max-w-full"
                    >
                        <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                        <SelectItem value={ALL_CREDENTIALS}>{t('All credentials')}</SelectItem>
                        {credentials.map((item) => (
                            <SelectItem
                                key={item.id}
                                value={item.id}
                            >
                                {item.label}
                                {item.properties.host && ` ${t('on {host}', { host: item.properties.host })}`}
                            </SelectItem>
                        ))}
                    </SelectContent>
                </Select>
            )}
            {view === 'escalation' && escalations.length > 0 && (
                <div className="flex items-center gap-2 text-sm">
                    <Button
                        aria-label={t('Previous escalation')}
                        disabled={event === 0}
                        onClick={() => {
                            setEscalation(escalations[event - 1]!.id);
                            resetCamera();
                        }}
                        size="icon-sm"
                        variant="outline"
                    >
                        <ChevronLeft />
                    </Button>
                    <span>
                        {t('Escalation {event} of {count}: {label}', {
                            count: escalations.length,
                            event: event + 1,
                            label: escalations[event]!.label,
                        })}
                    </span>
                    <Button
                        aria-label={t('Next escalation')}
                        disabled={event === escalations.length - 1}
                        onClick={() => {
                            setEscalation(escalations[event + 1]!.id);
                            resetCamera();
                        }}
                        size="icon-sm"
                        variant="outline"
                    >
                        <ChevronRight />
                    </Button>
                </div>
            )}

            <div className="flex flex-col gap-3 2xl:flex-row">
                {shown.nodes.length ? (
                    <GraphCanvas
                        camera={camera}
                        className={cn('flex-1', isFullScreen ? 'h-[70vh]' : 'h-112')}
                        focus={focus}
                        folded={folded}
                        isFullScreen={isFullScreen}
                        onCameraChange={setCamera}
                        onOpenGroup={(group) => setOpened((previous) => new Set(previous).add(group))}
                        onSelect={setSelected}
                        onToggleFullScreen={() => setIsFullScreen(!isFullScreen)}
                        selected={selected}
                    />
                ) : (
                    <p className="text-muted-foreground flex-1 rounded-md border p-6 text-center text-sm">
                        {t('This view has nothing to show. Try All actions.')}
                    </p>
                )}
                {node && (
                    <div className="2xl:w-80">
                        <NodeDetails
                            graph={then}
                            node={node}
                            onClose={() => setSelected(null)}
                            onSelect={reveal}
                        />
                    </div>
                )}
            </div>

            <TimelineBar
                moment={moment}
                moments={moments}
                onChange={setMoment}
            />
            <NodeList
                nodes={shown.nodes}
                onSelect={reveal}
                selected={selected}
            />
            <ChainTables
                graph={then}
                onSelect={reveal}
            />
        </div>
    );
}

/** Keyed by the flow, so that no choice made for one flow is carried to the next. */
function FlowAttackChain() {
    const { flowId } = useFlow();

    return (
        <AttackChainPanel
            flowId={flowId}
            key={flowId}
        />
    );
}

export default FlowAttackChain;
