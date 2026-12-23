import { describe, expect, it } from 'vitest';

import { chainEdge, chainNode } from '@/test-utils/attack-chain';

import type { Graph } from './chain';

import { fold } from './fold';

/** A host with numbered ports, each running a service. */
const scanned = (ports: number): Graph => {
    const graph: Graph = { edges: [], nodes: [chainNode('h', 'host', 'h')] };

    for (let port = 1; port <= ports; port++) {
        graph.nodes.push(chainNode(`p${port}`, 'port', `${port}/tcp`), chainNode(`s${port}`, 'service', `s${port}`));
        graph.edges.push(chainEdge('h', 'has_port', `p${port}`), chainEdge(`p${port}`, 'runs_service', `s${port}`));
    }

    return graph;
};

const shownBy = (graph: Graph, opened = new Set<string>()) =>
    fold(graph, opened).cards.map((card) => (card.members ? `${card.members.length}x${card.node.kind}` : card.id));

describe('fold', () => {
    it('leaves fewer than eight equal siblings as they are', () => {
        expect(shownBy(scanned(7))).toHaveLength(15);
    });

    it('folds many ports into one card together with what hangs only below them', () => {
        const folded = fold(scanned(1000), new Set());

        expect(folded.cards.map((card) => card.members?.length)).toEqual([1000, undefined]);
        expect(folded.cardOf.get('s700')).toBe(folded.cardOf.get('p1'));
        expect(folded.links.map(({ source, target }) => [source, target])).toEqual([['h', folded.cards[0]!.id]]);
    });

    it('keeps out of a group whatever leads to something notable', () => {
        const graph = scanned(10);

        graph.nodes.push(chainNode('v', 'vulnerability', 'v'));
        graph.edges.push(chainEdge('s3', 'has_vulnerability', 'v'));

        expect(shownBy(graph).sort()).toEqual(['9xport', 'h', 'p3', 's3', 'v']);
    });

    it('keeps weaknesses of different severity apart', () => {
        const graph: Graph = { edges: [], nodes: [] };

        for (let index = 0; index < 16; index++) {
            graph.nodes.push(chainNode(`v${index}`, 'artifact', 'a', { severity: index < 8 ? 'low' : 'high' }));
        }

        expect(shownBy(graph)).toEqual(['8xartifact', '8xartifact']);
    });

    it('does not fold a node with something below it among bare ones', () => {
        const graph = scanned(1);

        for (let index = 0; index < 8; index++) {
            graph.nodes.push(chainNode(`bare${index}`, 'host', `bare${index}`));
        }

        expect(shownBy(graph)).toEqual(['8xhost', 'h', 'p1', 's1']);
    });

    it('shows the members of an opened group again', () => {
        const graph = scanned(9);
        const [group] = fold(graph, new Set()).cards;
        const opened = fold(graph, new Set([group!.group!]));

        expect(opened.cards).toHaveLength(19);
        expect(opened.cards.find(({ id }) => id === 'p4')!.group).toBe(group!.group);
    });
});
