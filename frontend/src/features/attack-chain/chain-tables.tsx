import type { ReactNode } from 'react';

import { useMemo, useState } from 'react';

import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { t } from '@/lib/i18n';

import type { Graph } from './chain';

import { findingStatusLabels, severityLabels } from '../reports/report-labels';
import { kindLabels } from './chain';
import { credentialRows, openPorts, weaknessRows } from './tables';

const ROWS = 50;

interface ChainTableProps {
    columns: string[];
    empty: string;
    onSelect: (nodeId: string) => void;
    rows: { cells: ReactNode[]; id: string }[];
    title: string;
}

export function ChainTables({ graph, onSelect }: { graph: Graph; onSelect: (nodeId: string) => void }) {
    const ports = useMemo(() => openPorts(graph), [graph]);
    const weaknesses = useMemo(() => weaknessRows(graph), [graph]);
    const credentials = useMemo(() => credentialRows(graph), [graph]);

    return (
        <div className="flex flex-col gap-6">
            <ChainTable
                columns={[t('Port'), t('Host'), t('Service'), t('Version')]}
                empty={t('No open ports are known yet.')}
                onSelect={onSelect}
                rows={ports.map((row) => ({
                    cells: [`${row.port}/${row.protocol}`, row.host, row.service, row.version],
                    id: row.id,
                }))}
                title={t('Open ports')}
            />
            <ChainTable
                columns={[t('Weakness'), t('Severity'), 'CVE', t('Kind'), t('Where'), t('Status')]}
                empty={t('No vulnerabilities or misconfigurations are known yet.')}
                onSelect={onSelect}
                rows={weaknesses.map((row) => ({
                    cells: [
                        row.name,
                        row.severity ? (
                            <Badge variant={severityLabels[row.severity].variant}>
                                {severityLabels[row.severity].label}
                            </Badge>
                        ) : (
                            t('Not rated')
                        ),
                        row.cve,
                        kindLabels[row.kind].one,
                        row.on.join(', '),
                        findingStatusLabels[row.status as keyof typeof findingStatusLabels]?.label ?? row.status,
                    ],
                    id: row.id,
                }))}
                title={t('Vulnerabilities')}
            />
            <ChainTable
                columns={[t('Account'), t('Type'), t('Host'), t('Source'), t('Confirmed'), t('Access')]}
                empty={t('No credentials are known yet.')}
                onSelect={onSelect}
                rows={credentials.map((row) => ({
                    cells: [
                        row.account || t('Unknown account'),
                        row.type,
                        row.host,
                        row.source,
                        row.confirmed,
                        row.access.join(', '),
                    ],
                    id: row.id,
                }))}
                title={t('Credentials')}
            />
        </div>
    );
}

function ChainTable({ columns, empty, onSelect, rows, title }: ChainTableProps) {
    const [isExpanded, setIsExpanded] = useState(false);

    return (
        <section className="flex flex-col gap-2">
            <h3 className="text-sm font-medium">
                {title} ({rows.length})
            </h3>
            {rows.length ? (
                <div className="overflow-x-auto rounded-md border">
                    <Table aria-label={title}>
                        <TableHeader>
                            <TableRow>
                                {columns.map((column) => (
                                    <TableHead key={column}>{column}</TableHead>
                                ))}
                            </TableRow>
                        </TableHeader>
                        <TableBody>
                            {(isExpanded ? rows : rows.slice(0, ROWS)).map(({ cells, id }) => (
                                <TableRow key={id}>
                                    {cells.map((cell, index) => (
                                        <TableCell key={columns[index]}>
                                            {index === 0 ? (
                                                <Button
                                                    className="h-auto p-0 text-left whitespace-normal"
                                                    onClick={() => onSelect(id)}
                                                    variant="link"
                                                >
                                                    {cell}
                                                </Button>
                                            ) : (
                                                cell
                                            )}
                                        </TableCell>
                                    ))}
                                </TableRow>
                            ))}
                        </TableBody>
                    </Table>
                </div>
            ) : (
                <p className="text-muted-foreground text-sm">{empty}</p>
            )}
            {!isExpanded && rows.length > ROWS && (
                <Button
                    className="self-start"
                    onClick={() => setIsExpanded(true)}
                    size="sm"
                    variant="link"
                >
                    {t('Show all {count} rows', { count: rows.length })}
                </Button>
            )}
        </section>
    );
}
