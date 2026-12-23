import type { AttackChainQuery } from '@/graphql/types';

import { AttackEdgeKind, AttackNodeKind, FindingSeverity } from '@/graphql/types';
import { t } from '@/lib/i18n';

export interface ChainEdge {
    firstSeen: number;
    id: string;
    kind: AttackEdgeKind;
    source: string;
    target: string;
}

export interface ChainNode {
    firstSeen: number;
    history: ChainVersion[];
    id: string;
    key: string;
    kind: AttackNodeKind;
    label: string;
    properties: Record<string, string>;
    updatedAt: number;
}

export interface Graph {
    edges: ChainEdge[];
    nodes: ChainNode[];
}

interface ChainVersion {
    at: number;
    label: string;
    properties: Record<string, string>;
}

const asText = (properties: Record<string, unknown>): Record<string, string> =>
    Object.fromEntries(Object.entries(properties).map(([name, value]) => [name, String(value)]));

export const toGraph = (chain: AttackChainQuery['attackChain']): Graph => ({
    edges: chain.edges.map((edge) => ({ ...edge, firstSeen: Date.parse(edge.firstSeen) })),
    nodes: chain.nodes.map((node) => ({
        ...node,
        firstSeen: Date.parse(node.firstSeen),
        history: node.history.map((version) => ({
            at: Date.parse(version.at),
            label: version.label,
            properties: asText(version.properties),
        })),
        properties: asText(node.properties),
        updatedAt: Date.parse(node.updatedAt),
    })),
});

/** The moments at which something appeared or changed, oldest first. */
export const momentsOf = ({ edges, nodes }: Graph): number[] => {
    const moments = new Set<number>();

    for (const node of nodes) {
        moments.add(node.firstSeen);
        moments.add(node.updatedAt);

        for (const version of node.history) {
            moments.add(version.at);
        }
    }

    for (const edge of edges) {
        moments.add(edge.firstSeen);
    }

    return [...moments].sort((left, right) => left - right);
};

/** The graph as it stood at a moment: what had appeared by then, as it read then. */
export const graphAt = (graph: Graph, moment: number): Graph => {
    const nodes = graph.nodes
        .filter((node) => node.firstSeen <= moment)
        .map((node) => {
            if (node.updatedAt <= moment) {
                return node;
            }

            const version = node.history.findLast(({ at }) => at <= moment);

            return version ? { ...node, label: version.label, properties: version.properties } : node;
        });
    const present = new Set(nodes.map(({ id }) => id));

    return {
        edges: graph.edges.filter(
            (edge) => edge.firstSeen <= moment && present.has(edge.source) && present.has(edge.target),
        ),
        nodes,
    };
};

export const KINDS: readonly AttackNodeKind[] = [
    AttackNodeKind.Host,
    AttackNodeKind.Port,
    AttackNodeKind.Service,
    AttackNodeKind.WebApp,
    AttackNodeKind.Endpoint,
    AttackNodeKind.Vulnerability,
    AttackNodeKind.Misconfiguration,
    AttackNodeKind.Credential,
    AttackNodeKind.Account,
    AttackNodeKind.Access,
    AttackNodeKind.PrivilegeChange,
    AttackNodeKind.Attempt,
    AttackNodeKind.Artifact,
];

export const kindLabels: Record<AttackNodeKind, { many: string; one: string }> = {
    [AttackNodeKind.Access]: { many: t('accesses'), one: t('Access') },
    [AttackNodeKind.Account]: { many: t('accounts'), one: t('Account') },
    [AttackNodeKind.Artifact]: { many: t('artifacts'), one: t('Artifact') },
    [AttackNodeKind.Attempt]: { many: t('attempts'), one: t('Attempt') },
    [AttackNodeKind.Credential]: { many: t('credentials'), one: t('Credential') },
    [AttackNodeKind.Endpoint]: { many: t('endpoints'), one: t('Endpoint') },
    [AttackNodeKind.Host]: { many: t('hosts'), one: t('Host') },
    [AttackNodeKind.Misconfiguration]: { many: t('misconfigurations'), one: t('Misconfiguration') },
    [AttackNodeKind.Port]: { many: t('ports'), one: t('Port') },
    [AttackNodeKind.PrivilegeChange]: { many: t('privilege changes'), one: t('Privilege change') },
    [AttackNodeKind.Service]: { many: t('services'), one: t('Service') },
    [AttackNodeKind.Vulnerability]: { many: t('vulnerabilities'), one: t('Vulnerability') },
    [AttackNodeKind.WebApp]: { many: t('web apps'), one: t('Web app') },
};

export const relationLabels: Record<AttackEdgeKind, string> = {
    [AttackEdgeKind.AsAccount]: t('as account'),
    [AttackEdgeKind.AuthenticatesAs]: t('authenticates as'),
    [AttackEdgeKind.Enables]: 'enables',
    [AttackEdgeKind.EscalatesFrom]: t('escalates from'),
    [AttackEdgeKind.EscalatesTo]: t('escalates to'),
    [AttackEdgeKind.Exposes]: 'exposes',
    [AttackEdgeKind.HasAccess]: t('has access'),
    [AttackEdgeKind.HasAccount]: t('has account'),
    [AttackEdgeKind.HasEndpoint]: t('has endpoint'),
    [AttackEdgeKind.HasMisconfiguration]: t('has misconfiguration'),
    [AttackEdgeKind.HasPort]: t('has port'),
    [AttackEdgeKind.HasVulnerability]: t('has vulnerability'),
    [AttackEdgeKind.HostsApp]: t('hosts app'),
    [AttackEdgeKind.PivotsTo]: t('pivots to'),
    [AttackEdgeKind.Produced]: 'produced',
    [AttackEdgeKind.RunsService]: t('runs service'),
    [AttackEdgeKind.TargetedBy]: t('targeted by'),
    [AttackEdgeKind.YieldsAccess]: t('yields access'),
};

const severities: readonly string[] = Object.values(FindingSeverity);

export const severityOf = (node: ChainNode): FindingSeverity | undefined =>
    severities.includes(node.properties.severity ?? '') ? (node.properties.severity as FindingSeverity) : undefined;

export const isFalsePositive = (node: ChainNode): boolean => node.properties.status === 'false_positive';
