import { AttackEdgeKind, AttackNodeKind } from '@/graphql/types';
import { t } from '@/lib/i18n';

import type { ChainEdge, ChainNode, Graph } from './chain';

import { isFalsePositive } from './chain';

export type View = 'access' | 'all' | 'escalation' | 'infrastructure' | 'main';

export const VIEWS: readonly { label: string; value: View }[] = [
    { label: t('Main attack chain'), value: 'main' },
    { label: t('All actions'), value: 'all' },
    { label: t('Infrastructure'), value: 'infrastructure' },
    { label: t('Access'), value: 'access' },
    { label: t('Privilege escalation'), value: 'escalation' },
];

const weaknessKinds = new Set([AttackNodeKind.Misconfiguration, AttackNodeKind.Vulnerability]);

const outcomeKinds = new Set([
    ...weaknessKinds,
    AttackNodeKind.Access,
    AttackNodeKind.Account,
    AttackNodeKind.Credential,
    AttackNodeKind.PrivilegeChange,
]);

/** The relations that say where something is, followed backwards to give a weakness its place. */
const placing = new Set([
    AttackEdgeKind.Exposes,
    AttackEdgeKind.HasEndpoint,
    AttackEdgeKind.HasMisconfiguration,
    AttackEdgeKind.HasPort,
    AttackEdgeKind.HasVulnerability,
    AttackEdgeKind.HostsApp,
    AttackEdgeKind.RunsService,
]);

const infrastructureKinds = new Set([
    AttackNodeKind.Endpoint,
    AttackNodeKind.Host,
    AttackNodeKind.Port,
    AttackNodeKind.Service,
    AttackNodeKind.WebApp,
]);

/** The part of the graph made of the kept nodes and the edges between them. */
export const restrict = (graph: Graph, keep: (node: ChainNode) => boolean): Graph => {
    const nodes = graph.nodes.filter(keep);
    const kept = new Set(nodes.map(({ id }) => id));

    return { edges: graph.edges.filter((edge) => kept.has(edge.source) && kept.has(edge.target)), nodes };
};

const groupBy = (edges: ChainEdge[], end: 'source' | 'target'): Map<string, ChainEdge[]> => {
    const byEnd = new Map<string, ChainEdge[]>();

    for (const edge of edges) {
        const list = byEnd.get(edge[end]);

        if (list) {
            list.push(edge);
        } else {
            byEnd.set(edge[end], [edge]);
        }
    }

    return byEnd;
};

export const incomingOf = (edges: ChainEdge[]) => groupBy(edges, 'target');

export const outgoingOf = (edges: ChainEdge[]) => groupBy(edges, 'source');

/** Every node reached from the seeds by following edges one way, the seeds included. */
const reach = (seeds: Iterable<string>, edges: Map<string, ChainEdge[]>, end: 'source' | 'target'): Set<string> => {
    const reached = new Set(seeds);
    const queue = [...reached];

    for (let index = 0; index < queue.length; index++) {
        for (const edge of edges.get(queue[index]!) ?? []) {
            if (!reached.has(edge[end])) {
                reached.add(edge[end]);
                queue.push(edge[end]);
            }
        }
    }

    return reached;
};

/** Weaknesses and what they led to, each with the chain of places it sits on. */
const mainChain = (graph: Graph): Graph => {
    const standing = restrict(graph, (node) => !isFalsePositive(node));
    const seeds = standing.nodes.filter((node) => outcomeKinds.has(node.kind)).map(({ id }) => id);
    const kept = reach(seeds, incomingOf(standing.edges.filter((edge) => placing.has(edge.kind))), 'source');

    return restrict(
        standing,
        (node) => kept.has(node.id) && node.kind !== AttackNodeKind.Artifact && node.kind !== AttackNodeKind.Attempt,
    );
};

const accessKinds = new Set([
    AttackNodeKind.Access,
    AttackNodeKind.Account,
    AttackNodeKind.Credential,
    AttackNodeKind.Host,
]);

const accessGraph = (graph: Graph, credential: null | string): Graph => {
    const access = restrict(
        graph,
        (node) =>
            accessKinds.has(node.kind) &&
            !(node.kind === AttackNodeKind.Access && node.properties.confirmed === 'false'),
    );

    if (!credential) {
        return access;
    }

    const gained = reach([credential], outgoingOf(access.edges), 'target');
    const hosts = new Set(access.nodes.filter((node) => node.kind === AttackNodeKind.Host).map(({ id }) => id));
    const kept = new Set(gained);

    for (const edge of access.edges) {
        if (gained.has(edge.target) && hosts.has(edge.source)) {
            kept.add(edge.source);
        }
    }

    return restrict(access, (node) => kept.has(node.id));
};

/** The privilege changes, oldest first. */
export const escalationsOf = (graph: Graph): ChainNode[] =>
    graph.nodes
        .filter((node) => node.kind === AttackNodeKind.PrivilegeChange)
        .sort((left, right) => left.firstSeen - right.firstSeen || Number(left.id) - Number(right.id));

/** One change: what it started from, what enabled it, what it led to, and the hosts of those. */
const escalationGraph = (graph: Graph, event: string): Graph => {
    const kept = new Set([event]);

    for (const edge of graph.edges) {
        if (edge.source === event) {
            kept.add(edge.target);
        } else if (edge.target === event) {
            kept.add(edge.source);
        }
    }

    const hosts = new Set(graph.nodes.filter((node) => node.kind === AttackNodeKind.Host).map(({ id }) => id));

    for (const edge of graph.edges) {
        if (edge.target !== event && kept.has(edge.target) && hosts.has(edge.source)) {
            kept.add(edge.source);
        }
    }

    return restrict(graph, (node) => kept.has(node.id));
};

export interface ViewOptions {
    /** Narrows the access view to what one credential gave. */
    credential: null | string;
    /** The privilege change on show, by default the oldest. */
    escalation: null | string;
    hidden: ReadonlySet<AttackNodeKind>;
}

export const viewOf = (graph: Graph, view: View, { credential, escalation, hidden }: ViewOptions): Graph => {
    let shown = graph;

    if (view === 'main') {
        shown = mainChain(graph);
    } else if (view === 'infrastructure') {
        shown = restrict(graph, (node) => infrastructureKinds.has(node.kind));
    } else if (view === 'access') {
        shown = accessGraph(graph, credential);
    } else if (view === 'escalation') {
        const events = escalationsOf(graph);
        const event = events.find(({ id }) => id === escalation) ?? events[0];

        shown = event ? escalationGraph(graph, event.id) : { edges: [], nodes: [] };
    }

    return hidden.size ? restrict(shown, (node) => !hidden.has(node.kind)) : shown;
};
