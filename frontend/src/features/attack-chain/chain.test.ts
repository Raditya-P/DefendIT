import { describe, expect, it } from 'vitest';

import { AttackNodeKind } from '@/graphql/types';
import { at, chainEdge, chainNode, engagement } from '@/test-utils/attack-chain';

import { graphAt, momentsOf, severityOf, toGraph } from './chain';

describe('toGraph', () => {
    it('reads times as milliseconds and property values as text', () => {
        const graph = toGraph({
            edges: [],
            nodes: [
                {
                    firstSeen: '2026-03-05T10:00:00Z',
                    history: [{ at: '2026-03-05T10:00:00Z', label: 'old', properties: { port: 80 } }],
                    id: '1',
                    key: 'k',
                    kind: AttackNodeKind.Port,
                    label: 'new',
                    properties: { confirmed: true },
                    updatedAt: '2026-03-05T10:00:07Z',
                },
            ],
            readError: '',
            reading: false,
        });

        expect(graph.nodes[0]).toMatchObject({
            firstSeen: at(0),
            history: [{ at: at(0), label: 'old', properties: { port: '80' } }],
            properties: { confirmed: 'true' },
            updatedAt: at(7),
        });
    });
});

describe('graphAt', () => {
    const graph = {
        edges: [chainEdge('a', 'has_port', 'b', 2)],
        nodes: [
            {
                ...chainNode('a', 'host', 'now', { os: 'linux' }),
                history: [
                    { at: at(0), label: 'first', properties: {} },
                    { at: at(3), label: 'second', properties: { os: 'unix' } },
                ],
                updatedAt: at(6),
            },
            chainNode('b', 'port', '80/tcp', {}, 2),
        ],
    };

    it.each([
        [1, ['first'], 0],
        [2, ['first', '80/tcp'], 1],
        [5, ['second', '80/tcp'], 1],
        [6, ['now', '80/tcp'], 1],
    ])('shows the graph as it stood %i seconds in', (seconds, labels, edges) => {
        const then = graphAt(graph, at(seconds));

        expect(then.nodes.map(({ label }) => label)).toEqual(labels);
        expect(then.edges).toHaveLength(edges);
    });

    it('lists every moment something appeared or changed once, oldest first', () => {
        expect(momentsOf(graph)).toEqual([at(0), at(2), at(3), at(6)]);
    });
});

describe('severityOf', () => {
    it('knows only the severities of a finding', () => {
        const [sqli, host] = [engagement().nodes[4]!, engagement().nodes[0]!];

        expect([sqli, host, chainNode('x', 'vulnerability', 'x', { severity: 'huge' })].map(severityOf)).toEqual([
            'high',
            undefined,
            undefined,
        ]);
    });
});
