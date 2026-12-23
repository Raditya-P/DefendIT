import { describe, expect, it } from 'vitest';

import { AttackNodeKind } from '@/graphql/types';
import { chainEdge, chainNode, engagement } from '@/test-utils/attack-chain';

import type { View, ViewOptions } from './views';

import { escalationsOf, viewOf } from './views';

const idsOf = (view: View, options: Partial<ViewOptions> = {}, graph = engagement()) =>
    viewOf(graph, view, { credential: null, escalation: null, hidden: new Set(), ...options })
        .nodes.map(({ id }) => id)
        .sort();

describe('viewOf', () => {
    it.each<[View, string[]]>([
        ['main', ['host', 'password', 'root', 'sqli', 'sudo', 'user', 'web']],
        ['infrastructure', ['host', 'openssh', 'ssh', 'web']],
        ['access', ['host', 'password', 'root', 'user']],
        ['escalation', ['host', 'root', 'sudo', 'user']],
    ])('shows in the %s view only what belongs to it', (view, ids) => {
        expect(idsOf(view)).toEqual(ids);
    });

    it('shows everything among all actions, without the kinds that are hidden', () => {
        expect(idsOf('all')).toHaveLength(11);
        expect(idsOf('all', { hidden: new Set([AttackNodeKind.Attempt, AttackNodeKind.Port]) })).toHaveLength(8);
    });

    it('keeps only the edges whose ends are both shown', () => {
        const shown = viewOf(engagement(), 'infrastructure', {
            credential: null,
            escalation: null,
            hidden: new Set(),
        });

        expect(shown.edges.map(({ id }) => id).sort()).toEqual([
            'host-has_port-ssh',
            'host-has_port-web',
            'ssh-runs_service-openssh',
        ]);
    });

    it('narrows the access view to what one credential gave and where', () => {
        const graph = engagement();

        graph.nodes.push(chainNode('key', 'credential', 'key of deploy'), chainNode('other', 'access', 'deploy on db'));
        graph.edges.push(chainEdge('key', 'yields_access', 'other'));

        expect(idsOf('access', { credential: 'password' }, graph)).toEqual(['host', 'password', 'user']);
        expect(idsOf('access', { credential: 'key' }, graph)).toEqual(['key', 'other']);
    });

    it('leaves an access that was not confirmed out of the access view', () => {
        const graph = engagement();

        graph.nodes.find(({ id }) => id === 'root')!.properties.confirmed = 'false';

        expect(idsOf('access', {}, graph)).toEqual(['host', 'password', 'user']);
    });

    it('shows one escalation at a time, the oldest unless another is asked for', () => {
        const graph = engagement();

        graph.nodes.push(chainNode('cron', 'privilege_change', 'cron job', {}, 9), chainNode('svc', 'access', 'svc'));
        graph.edges.push(chainEdge('cron', 'escalates_to', 'svc'));

        expect(escalationsOf(graph).map(({ id }) => id)).toEqual(['sudo', 'cron']);
        expect(idsOf('escalation', { escalation: 'cron' }, graph)).toEqual(['cron', 'svc']);
        expect(idsOf('escalation', { escalation: 'gone' }, graph)).toEqual(['host', 'root', 'sudo', 'user']);
        expect(idsOf('escalation', {}, { edges: [], nodes: [] })).toEqual([]);
    });
});
