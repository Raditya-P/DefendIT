import { Maximize2, Minimize2, Scan, ZoomIn, ZoomOut } from 'lucide-react';
import { useCallback, useEffect, useId, useMemo, useRef, useState } from 'react';

import { Button } from '@/components/ui/button';
import { t } from '@/lib/i18n';
import { cn } from '@/lib/utils';

import type { Card, Folded } from './fold';

import { severityLabels } from '../reports/report-labels';
import { kindLabels, relationLabels, severityOf } from './chain';
import { kindIcons } from './kind-icons';
import { type Layout, layout, NODE_SIZE } from './layout';

export interface Camera {
    scale: number;
    x: number;
    y: number;
}

/** What the user chose to see: a camera of their own, or the whole graph however small. */
export type CameraChoice = 'whole' | Camera;

interface GraphCanvasProps {
    /** Null follows the focused node, or else shows the graph as large as it stays readable. */
    camera: CameraChoice | null;
    className?: string;
    focus: null | string;
    folded: Folded;
    isFullScreen: boolean;
    onCameraChange: (camera: CameraChoice | null) => void;
    onOpenGroup: (group: string) => void;
    onSelect: (nodeId: string) => void;
    onToggleFullScreen: () => void;
    selected: null | string;
}

const MIN_SCALE = 0.05;
const MAX_SCALE = 2.5;
const MARGIN = 24;
const PAN_STEP = 60;
const ZOOM_STEP = 1.25;
const DRAG_THRESHOLD = 4;
/** Below this the labels of a card can no longer be read. */
const READABLE_SCALE = 0.6;
const LABEL_LENGTH = 30;

const clampScale = (scale: number) => Math.min(MAX_SCALE, Math.max(MIN_SCALE, scale));

const shorten = (text: string) => (text.length > LABEL_LENGTH ? `${text.slice(0, LABEL_LENGTH - 1)}…` : text);

const severityStripes: Record<string, string> = {
    critical: 'fill-red-600',
    high: 'fill-orange-500',
    info: 'fill-slate-400',
    low: 'fill-blue-500',
    medium: 'fill-yellow-500',
};

export const cardTitle = ({ members, node }: Card): string =>
    members ? `${members.length} ${kindLabels[node.kind].many}` : node.label;

export function GraphCanvas({
    camera,
    className,
    focus,
    folded,
    isFullScreen,
    onCameraChange,
    onOpenGroup,
    onSelect,
    onToggleFullScreen,
    selected,
}: GraphCanvasProps) {
    const arrow = useId();
    const [size, setSize] = useState({ height: 480, width: 800 });
    const [element, setElement] = useState<null | SVGSVGElement>(null);
    const drag = useRef<null | { isMoving: boolean; x: number; y: number }>(null);
    const hasDragged = useRef(false);

    const layouts = useMemo(() => {
        const ids = folded.cards.map(({ id }) => id);

        return { down: layout(ids, folded.links, 'down'), right: layout(ids, folded.links, 'right') };
    }, [folded]);

    const fitScale = ({ height, width }: Layout) =>
        Math.min(1, (size.width - 2 * MARGIN) / (width || 1), (size.height - 2 * MARGIN) / (height || 1));

    // Whichever way the graph reads larger in this window.
    const isDownward = fitScale(layouts.down) > fitScale(layouts.right);
    const { height, positions, width } = isDownward ? layouts.down : layouts.right;

    const seen = (): Camera => {
        if (camera && camera !== 'whole') {
            return camera;
        }

        const target = focus && !camera ? positions.get(folded.cardOf.get(focus) ?? '') : undefined;

        if (target) {
            return {
                scale: 1,
                x: size.width / 2 - target.x - NODE_SIZE.nodeWidth / 2,
                y: size.height / 2 - target.y - NODE_SIZE.nodeHeight / 2,
            };
        }

        const fitted = fitScale({ height, positions, width });
        const scale = clampScale(camera ? fitted : Math.max(READABLE_SCALE, fitted));
        // A graph too large for the window starts at its beginning.
        const place = (room: number, length: number) => Math.max(MARGIN, (room - length * scale) / 2);

        return { scale, x: place(size.width, width), y: place(size.height, height) };
    };

    const view = seen();

    const zoom = useCallback(
        (factor: number, x: number, y: number) => {
            const scale = clampScale(view.scale * factor);
            const applied = scale / view.scale;

            onCameraChange({ scale, x: x - (x - view.x) * applied, y: y - (y - view.y) * applied });
        },
        [onCameraChange, view.scale, view.x, view.y],
    );

    useEffect(() => {
        if (!element || typeof ResizeObserver === 'undefined') {
            return;
        }

        const observer = new ResizeObserver(([entry]) => {
            if (entry?.contentRect.width) {
                setSize({ height: entry.contentRect.height, width: entry.contentRect.width });
            }
        });

        observer.observe(element);

        return () => observer.disconnect();
    }, [element]);

    // React registers wheel listeners as passive, which cannot stop the page from scrolling.
    useEffect(() => {
        if (!element) {
            return;
        }

        const onWheel = (event: WheelEvent) => {
            event.preventDefault();

            const box = element.getBoundingClientRect();

            zoom(Math.exp(-event.deltaY / 500), event.clientX - box.left, event.clientY - box.top);
        };

        element.addEventListener('wheel', onWheel, { passive: false });

        return () => element.removeEventListener('wheel', onWheel);
    }, [element, zoom]);

    const pan = (x: number, y: number) => onCameraChange({ scale: view.scale, x: view.x + x, y: view.y + y });
    const zoomCentre = (factor: number) => zoom(factor, size.width / 2, size.height / 2);

    const keys: Record<string, () => void> = {
        '0': () => onCameraChange('whole'),
        '+': () => zoomCentre(ZOOM_STEP),
        '-': () => zoomCentre(1 / ZOOM_STEP),
        '=': () => zoomCentre(ZOOM_STEP),
        ArrowDown: () => pan(0, -PAN_STEP),
        ArrowLeft: () => pan(PAN_STEP, 0),
        ArrowRight: () => pan(-PAN_STEP, 0),
        ArrowUp: () => pan(0, PAN_STEP),
    };

    const activate = (card: Card) => {
        if (hasDragged.current) {
            return;
        }

        if (card.members) {
            onOpenGroup(card.group!);
        } else {
            onSelect(card.id);
        }
    };

    const chosen = selected ? folded.cardOf.get(selected) : undefined;

    return (
        <div className={cn('bg-muted/30 relative min-h-80 overflow-hidden rounded-md border', className)}>
            <svg
                aria-label={t('Attack chain graph. Arrow keys move it, plus and minus zoom, zero fits it.')}
                className="focus-visible:ring-ring absolute inset-0 size-full cursor-grab touch-none select-none focus-visible:ring-2 focus-visible:outline-hidden focus-visible:ring-inset"
                onKeyDown={(event) => {
                    const run = keys[event.key];

                    if (run && !event.ctrlKey && !event.metaKey) {
                        event.preventDefault();
                        run();
                    }
                }}
                onPointerDown={(event) => {
                    hasDragged.current = false;
                    drag.current = { isMoving: false, x: event.clientX, y: event.clientY };
                }}
                onPointerMove={(event) => {
                    const from = drag.current;

                    if (!from || !event.buttons) {
                        return;
                    }

                    const x = event.clientX - from.x;
                    const y = event.clientY - from.y;

                    if (!from.isMoving && Math.hypot(x, y) < DRAG_THRESHOLD) {
                        return;
                    }

                    // Captured only once it is a drag: capturing earlier would take the click from the card.
                    if (!from.isMoving) {
                        event.currentTarget.setPointerCapture?.(event.pointerId);
                    }

                    hasDragged.current = true;
                    drag.current = { isMoving: true, x: event.clientX, y: event.clientY };
                    pan(x, y);
                }}
                onPointerUp={() => (drag.current = null)}
                ref={setElement}
                role="group"
                tabIndex={0}
            >
                <defs>
                    <marker
                        id={arrow}
                        markerHeight={8}
                        markerWidth={8}
                        orient="auto"
                        refX={7}
                        refY={4}
                    >
                        <path
                            className="fill-muted-foreground"
                            d="M0 0 L8 4 L0 8 z"
                        />
                    </marker>
                </defs>
                <g transform={`translate(${view.x} ${view.y}) scale(${view.scale})`}>
                    {folded.links.map((link) => {
                        const from = positions.get(link.source)!;
                        const to = positions.get(link.target)!;
                        const start = isDownward
                            ? { x: from.x + NODE_SIZE.nodeWidth / 2, y: from.y + NODE_SIZE.nodeHeight }
                            : { x: from.x + NODE_SIZE.nodeWidth, y: from.y + NODE_SIZE.nodeHeight / 2 };
                        const end = isDownward
                            ? { x: to.x + NODE_SIZE.nodeWidth / 2, y: to.y }
                            : { x: to.x, y: to.y + NODE_SIZE.nodeHeight / 2 };
                        const bend = Math.max(20, Math.abs(isDownward ? end.y - start.y : end.x - start.x) / 2);
                        const controls = isDownward
                            ? `${start.x} ${start.y + bend} ${end.x} ${end.y - bend}`
                            : `${start.x + bend} ${start.y} ${end.x - bend} ${end.y}`;
                        const isChosen = link.source === chosen || link.target === chosen;

                        return (
                            <g key={link.id}>
                                <path
                                    className={cn(
                                        'fill-none',
                                        isChosen ? 'stroke-primary stroke-2' : 'stroke-muted-foreground/50',
                                    )}
                                    d={`M${start.x} ${start.y} C${controls} ${end.x} ${end.y}`}
                                    markerEnd={`url(#${arrow})`}
                                >
                                    <title>{relationLabels[link.kind]}</title>
                                </path>
                                {isChosen && (
                                    <text
                                        className="fill-foreground stroke-card stroke-[4px] text-[11px] [paint-order:stroke]"
                                        textAnchor="middle"
                                        x={(start.x + end.x) / 2}
                                        y={(start.y + end.y) / 2 - 4}
                                    >
                                        {relationLabels[link.kind]}
                                    </text>
                                )}
                            </g>
                        );
                    })}
                    {folded.cards.map((card) => {
                        const at = positions.get(card.id)!;

                        // The node list below is the keyboard way to the same nodes.
                        return (
                            <g
                                className="cursor-pointer"
                                data-card={card.members ? 'group' : card.node.kind}
                                key={card.id}
                                onClick={() => activate(card)}
                                transform={`translate(${at.x} ${at.y})`}
                            >
                                <CardShape
                                    card={card}
                                    isSelected={card.id === chosen}
                                />
                            </g>
                        );
                    })}
                </g>
            </svg>
            <div className="bg-background absolute right-2 bottom-2 flex gap-1 rounded-md border p-1">
                <Button
                    aria-label={t('Zoom in')}
                    onClick={() => zoomCentre(ZOOM_STEP)}
                    size="icon-sm"
                    variant="ghost"
                >
                    <ZoomIn />
                </Button>
                <Button
                    aria-label={t('Zoom out')}
                    onClick={() => zoomCentre(1 / ZOOM_STEP)}
                    size="icon-sm"
                    variant="ghost"
                >
                    <ZoomOut />
                </Button>
                <Button
                    aria-label={t('Fit to the window')}
                    onClick={() => onCameraChange('whole')}
                    size="icon-sm"
                    variant="ghost"
                >
                    <Scan />
                </Button>
                <Button
                    aria-label={isFullScreen ? t('Leave full screen') : t('Full screen')}
                    onClick={onToggleFullScreen}
                    size="icon-sm"
                    variant="ghost"
                >
                    {isFullScreen ? <Minimize2 /> : <Maximize2 />}
                </Button>
            </div>
        </div>
    );
}

function CardShape({ card, isSelected }: { card: Card; isSelected: boolean }) {
    const { members, node } = card;
    const Icon = kindIcons[node.kind];
    const severity = severityOf(node);
    const { nodeHeight, nodeWidth } = NODE_SIZE;
    const title = cardTitle(card);

    return (
        <>
            <title>{members ? t('{title}: click to open', { title }) : `${kindLabels[node.kind].one}: ${title}`}</title>
            {members && (
                <rect
                    className="fill-card stroke-border"
                    height={nodeHeight}
                    rx={8}
                    width={nodeWidth}
                    x={5}
                    y={5}
                />
            )}
            <rect
                className={cn('fill-card', isSelected ? 'stroke-primary stroke-2' : 'stroke-border')}
                height={nodeHeight}
                rx={8}
                width={nodeWidth}
            />
            {severity && (
                <rect
                    className={severityStripes[severity]}
                    height={nodeHeight - 16}
                    rx={2}
                    width={4}
                    x={4}
                    y={8}
                />
            )}
            <Icon
                aria-hidden
                className="text-muted-foreground"
                height={16}
                width={16}
                x={14}
                y={10}
            />
            <text
                className="fill-muted-foreground text-[11px]"
                x={36}
                y={22}
            >
                {members ? t('Group') : kindLabels[node.kind].one}
            </text>
            {severity && (
                <text
                    className="fill-foreground text-[11px] font-semibold"
                    textAnchor="end"
                    x={nodeWidth - 10}
                    y={22}
                >
                    {severityLabels[severity].label}
                </text>
            )}
            <text
                className="fill-foreground text-[13px] font-medium"
                x={14}
                y={43}
            >
                {shorten(title)}
            </text>
        </>
    );
}
