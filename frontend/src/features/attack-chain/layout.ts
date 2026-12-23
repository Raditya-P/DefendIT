export type Direction = 'down' | 'right';

export interface Layout {
    height: number;
    /** The top left corner of every node. */
    positions: Map<string, Point>;
    width: number;
}

export interface LayoutEdge {
    source: string;
    target: string;
}

export interface LayoutSize {
    columnGap: number;
    nodeHeight: number;
    nodeWidth: number;
    rowGap: number;
}

export interface Point {
    x: number;
    y: number;
}

export const NODE_SIZE: LayoutSize = { columnGap: 120, nodeHeight: 56, nodeWidth: 220, rowGap: 16 };

const ORDER_SWEEPS = 4;

/** The edges that remain once those closing a cycle are dropped. */
const acyclic = (ids: readonly string[], edges: readonly LayoutEdge[]): Map<string, string[]> => {
    const next = new Map<string, string[]>(ids.map((id) => [id, []]));

    for (const { source, target } of edges) {
        if (source !== target && next.has(target)) {
            next.get(source)?.push(target);
        }
    }

    const state = new Map<string, 'done' | 'open'>();
    const kept = new Map<string, string[]>(ids.map((id) => [id, []]));

    for (const root of ids) {
        if (state.has(root)) {
            continue;
        }

        // An explicit stack: a chain of thousands of nodes would overflow the call stack.
        const stack = [{ id: root, index: 0 }];

        state.set(root, 'open');

        while (stack.length) {
            const frame = stack[stack.length - 1]!;
            const target = next.get(frame.id)![frame.index++];

            if (target === undefined) {
                state.set(frame.id, 'done');
                stack.pop();
                continue;
            }

            if (state.get(target) === 'open') {
                continue;
            }

            kept.get(frame.id)!.push(target);

            if (!state.has(target)) {
                state.set(target, 'open');
                stack.push({ id: target, index: 0 });
            }
        }
    }

    return kept;
};

/** The column of every node: one past the furthest of the nodes that point at it. */
const rank = (ids: readonly string[], next: Map<string, string[]>): Map<string, number> => {
    const waiting = new Map(ids.map((id) => [id, 0]));

    for (const targets of next.values()) {
        for (const target of targets) {
            waiting.set(target, waiting.get(target)! + 1);
        }
    }

    const ranks = new Map(ids.map((id) => [id, 0]));
    const queue = ids.filter((id) => !waiting.get(id));

    for (let index = 0; index < queue.length; index++) {
        const id = queue[index]!;

        for (const target of next.get(id)!) {
            ranks.set(target, Math.max(ranks.get(target)!, ranks.get(id)! + 1));
            waiting.set(target, waiting.get(target)! - 1);

            if (!waiting.get(target)) {
                queue.push(target);
            }
        }
    }

    return ranks;
};

const DOWN_GAP = 44;

/**
 * A layered layout read left to right. Columns follow the longest path, the order within a column
 * follows the neighbours to keep edges short and uncrossed, and no two nodes overlap. The same
 * input always gives the same picture.
 */
const rightwards = (ids: readonly string[], edges: readonly LayoutEdge[], size: LayoutSize): Layout => {
    const next = acyclic(ids, edges);
    const ranks = rank(ids, next);
    const previous = new Map<string, string[]>(ids.map((id) => [id, []]));

    for (const [source, targets] of next) {
        for (const target of targets) {
            previous.get(target)!.push(source);
        }
    }

    const columns: string[][] = [];

    for (const id of ids) {
        (columns[ranks.get(id)!] ??= []).push(id);
    }

    const place = new Map<string, number>();
    const number = (column: string[]) => column.forEach((id, index) => place.set(id, index));

    columns.forEach(number);

    const order = (column: string[], neighbours: Map<string, string[]>) => {
        const weight = new Map(
            column.map((id) => {
                const around = neighbours.get(id)!;
                const sum = around.reduce((total, other) => total + place.get(other)!, 0);

                return [id, around.length ? sum / around.length : place.get(id)!];
            }),
        );

        column.sort((left, right) => weight.get(left)! - weight.get(right)!);
        number(column);
    };

    for (let sweep = 0; sweep < ORDER_SWEEPS; sweep++) {
        for (let index = 1; index < columns.length; index++) {
            order(columns[index]!, previous);
        }

        for (let index = columns.length - 2; index >= 0; index--) {
            order(columns[index]!, next);
        }
    }

    const step = size.nodeHeight + size.rowGap;
    const tops = new Map<string, number>();
    let height = 0;

    for (const column of columns) {
        let free = 0;

        for (const id of column) {
            // Beside the middle of what points here, but never above the node before it.
            const around = previous.get(id)!;
            const middle = around.reduce((total, other) => total + tops.get(other)!, 0) / around.length;
            const top = around.length ? Math.max(free, middle) : free;

            tops.set(id, top);
            free = top + step;
            height = Math.max(height, top + size.nodeHeight);
        }
    }

    const positions = new Map<string, Point>();

    columns.forEach((column, index) => {
        for (const id of column) {
            positions.set(id, { x: index * (size.nodeWidth + size.columnGap), y: tops.get(id)! });
        }
    });

    return {
        height,
        positions,
        width: columns.length ? columns.length * (size.nodeWidth + size.columnGap) - size.columnGap : 0,
    };
};

/** The same layering read in either direction: downwards it is the rightward picture with its axes swapped. */
export const layout = (
    ids: readonly string[],
    edges: readonly LayoutEdge[],
    direction: Direction = 'right',
): Layout => {
    if (direction === 'right') {
        return rightwards(ids, edges, NODE_SIZE);
    }

    const turned = rightwards(ids, edges, {
        columnGap: DOWN_GAP,
        nodeHeight: NODE_SIZE.nodeWidth,
        nodeWidth: NODE_SIZE.nodeHeight,
        rowGap: NODE_SIZE.rowGap,
    });

    return {
        height: turned.width,
        positions: new Map([...turned.positions].map(([id, { x, y }]) => [id, { x: y, y: x }])),
        width: turned.height,
    };
};
