import { AttackEdgeKind, AttackNodeKind } from '@/graphql/types';
import { t } from '@/lib/i18n';

import type { ChainNode, Graph } from './chain';

import { SEVERITIES } from '../reports/report-labels';
import { isFalsePositive, severityOf } from './chain';
import { incomingOf, outgoingOf } from './views';

export interface CredentialRow {
    access: string[];
    account: string;
    confirmed: string;
    host: string;
    id: string;
    source: string;
    type: string;
}

export interface PortRow {
    host: string;
    id: string;
    port: number;
    protocol: string;
    service: string;
    version: string;
}

export interface WeaknessRow {
    cve: string;
    id: string;
    kind: AttackNodeKind;
    name: string;
    on: string[];
    severity: ReturnType<typeof severityOf>;
    status: string;
}

const byId = (graph: Graph) => new Map(graph.nodes.map((node) => [node.id, node]));

const placeOf = (node: ChainNode): string =>
    node.properties.url ||
    (node.properties.host && node.properties.port ? `${node.properties.host}:${node.properties.port}` : node.label);

export const openPorts = (graph: Graph): PortRow[] => {
    const nodes = byId(graph);
    const outgoing = outgoingOf(graph.edges);

    return graph.nodes
        .filter((node) => node.kind === AttackNodeKind.Port && ['', 'open'].includes(node.properties.state ?? ''))
        .map((node) => {
            const services = (outgoing.get(node.id) ?? [])
                .filter((edge) => edge.kind === AttackEdgeKind.RunsService)
                .map((edge) => nodes.get(edge.target)!);

            return {
                host: node.properties.host ?? '',
                id: node.id,
                port: Number(node.properties.port),
                protocol: node.properties.protocol ?? '',
                service: services.map((service) => service.label).join(', '),
                version: services
                    .map((service) =>
                        [service.properties.product, service.properties.version].filter(Boolean).join(' '),
                    )
                    .filter(Boolean)
                    .join(', '),
            };
        })
        .sort((left, right) => left.host.localeCompare(right.host, 'en', { numeric: true }) || left.port - right.port);
};

const severityRank = (row: WeaknessRow): number =>
    row.severity ? SEVERITIES.indexOf(row.severity) : SEVERITIES.length;

export const weaknessRows = (graph: Graph): WeaknessRow[] => {
    const nodes = byId(graph);
    const incoming = incomingOf(graph.edges);

    return graph.nodes
        .filter(
            (node) =>
                (node.kind === AttackNodeKind.Vulnerability || node.kind === AttackNodeKind.Misconfiguration) &&
                !isFalsePositive(node),
        )
        .map((node) => ({
            cve: node.properties.cve ?? '',
            id: node.id,
            kind: node.kind,
            name: node.label,
            on: (incoming.get(node.id) ?? [])
                .filter(
                    (edge) =>
                        edge.kind === AttackEdgeKind.HasVulnerability ||
                        edge.kind === AttackEdgeKind.HasMisconfiguration,
                )
                .map((edge) => placeOf(nodes.get(edge.source)!)),
            severity: severityOf(node),
            status: node.properties.status ?? '',
        }))
        .sort((left, right) => severityRank(left) - severityRank(right) || left.name.localeCompare(right.name, 'en'));
};

export const credentialRows = (graph: Graph): CredentialRow[] => {
    const nodes = byId(graph);
    const outgoing = outgoingOf(graph.edges);

    return graph.nodes
        .filter((node) => node.kind === AttackNodeKind.Credential)
        .map((node) => ({
            access: (outgoing.get(node.id) ?? [])
                .filter((edge) => edge.kind === AttackEdgeKind.YieldsAccess)
                .map((edge) => nodes.get(edge.target)!.label),
            account: node.properties.account ?? '',
            confirmed:
                node.properties.confirmed === 'true'
                    ? t('Yes')
                    : node.properties.confirmed === 'false'
                      ? t('No')
                      : t('Not checked'),
            host: node.properties.host ?? '',
            id: node.id,
            source: node.properties.source ?? '',
            type: (node.properties.credential_type ?? '').replaceAll('_', ' '),
        }))
        .sort((left, right) => left.account.localeCompare(right.account, 'en') || Number(left.id) - Number(right.id));
};
