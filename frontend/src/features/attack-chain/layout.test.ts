import { describe, expect, it } from 'vitest';

import { layout, NODE_SIZE } from './layout';

const edge = (source: string, target: string) => ({ source, target });
const column = (x: number) => x * (NODE_SIZE.nodeWidth + NODE_SIZE.columnGap);

describe('layout', () => {
    it('puts each node one column past the longest way to it', () => {
        const { positions, width } = layout(['a', 'b', 'c', 'd'], [edge('a', 'b'), edge('b', 'c'), edge('a', 'c')]);

        expect(['a', 'b', 'c', 'd'].map((id) => positions.get(id)!.x)).toEqual([0, column(1), column(2), 0]);
        expect(width).toBe(column(3) - NODE_SIZE.columnGap);
    });

    it('lays out a cycle without losing a node', () => {
        const { positions } = layout(['a', 'b', 'c'], [edge('a', 'b'), edge('b', 'c'), edge('c', 'a'), edge('a', 'a')]);

        expect(['a', 'b', 'c'].map((id) => positions.get(id)!.x)).toEqual([0, column(1), column(2)]);
    });

    it('orders a column to follow its neighbours instead of crossing edges', () => {
        const { positions } = layout(['a', 'b', 'x', 'y'], [edge('a', 'y'), edge('b', 'x')]);

        expect(positions.get('a')!.y < positions.get('b')!.y).toBe(positions.get('y')!.y < positions.get('x')!.y);
    });

    it('never overlaps two nodes of a large graph and repeats the same picture', () => {
        const ids = Array.from({ length: 2000 }, (_, index) => `n${index}`);
        const edges = ids.slice(1).map((id, index) => edge(`n${index % 40}`, id));
        const first = layout(ids, edges);
        const places = new Set([...first.positions.values()].map(({ x, y }) => `${x}:${Math.round(y / 56)}`));

        expect(first.positions.size).toBe(2000);
        expect(places.size).toBe(2000);
        expect(layout(ids, edges)).toEqual(first);
    });

    it('survives a chain far deeper than the call stack', () => {
        const ids = Array.from({ length: 30_000 }, (_, index) => `n${index}`);
        const edges = ids.slice(1).map((id, index) => edge(`n${index}`, id));

        expect(layout(ids, edges).positions.get('n29999')!.x).toBe(column(29_999));
    });

    it('reads downwards as well, with the ranks as rows', () => {
        const { height, positions, width } = layout(['a', 'b', 'c'], [edge('a', 'b'), edge('a', 'c')], 'down');
        const [a, b, c] = ['a', 'b', 'c'].map((id) => positions.get(id)!);

        expect([b!.y, c!.y]).toEqual([NODE_SIZE.nodeHeight + 44, NODE_SIZE.nodeHeight + 44]);
        expect(Math.abs(c!.x - b!.x)).toBe(NODE_SIZE.nodeWidth + NODE_SIZE.rowGap);
        expect(a!.y).toBe(0);
        expect([width, height]).toEqual([2 * NODE_SIZE.nodeWidth + NODE_SIZE.rowGap, 2 * NODE_SIZE.nodeHeight + 44]);
    });

    it('takes no room for nothing', () => {
        expect(layout([], [])).toEqual({ height: 0, positions: new Map(), width: 0 });
    });
});
