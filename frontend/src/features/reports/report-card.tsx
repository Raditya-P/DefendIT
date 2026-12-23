import { ChevronDown, Download, Eye, MoreHorizontal, PencilLine, RefreshCw, Trash2, TriangleAlert } from 'lucide-react';

import type { FlowReportFragmentFragment } from '@/graphql/types';

import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card } from '@/components/ui/card';
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from '@/components/ui/collapsible';
import {
    DropdownMenu,
    DropdownMenuContent,
    DropdownMenuItem,
    DropdownMenuSeparator,
    DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu';
import { Spinner } from '@/components/ui/spinner';
import { ReportStatus } from '@/graphql/types';
import { t } from '@/lib/i18n';
import { formatDate } from '@/lib/utils/format';

import { buildReportExportHref } from './report-export';
import { identifierLabel, templateLabels } from './report-labels';

interface ReportCardProps {
    /** One report of a flow is made at a time. */
    isBusy: boolean;
    onDelete: (report: FlowReportFragmentFragment) => void;
    onDownloadPdf: (report: FlowReportFragmentFragment) => void;
    onRefresh: (report: FlowReportFragmentFragment) => void;
    onRevise: (report: FlowReportFragmentFragment) => void;
    onView: (report: FlowReportFragmentFragment) => void;
    report: FlowReportFragmentFragment;
}

export function ReportCard({ isBusy, onDelete, onDownloadPdf, onRefresh, onRevise, onView, report }: ReportCardProps) {
    const isGenerating = report.status === ReportStatus.Generating;
    const isReadable = !isGenerating && report.content !== '';

    return (
        <Card className="flex flex-col gap-3 p-4">
            <div className="flex items-start gap-2">
                <div className="flex min-w-0 flex-1 flex-col gap-1">
                    <h3 className="text-sm font-medium wrap-break-word">{report.title}</h3>
                    <p className="text-muted-foreground text-xs">
                        {[
                            report.templateName || templateLabels[report.template].label,
                            report.client,
                            formatDate(new Date(report.updatedAt)),
                        ]
                            .filter(Boolean)
                            .join(' · ')}
                    </p>
                </div>
                {isGenerating && (
                    <Badge variant="blue">
                        <Spinner
                            className="size-3"
                            variant="circle"
                        />
                        {t('Writing')}
                    </Badge>
                )}
                {report.status === ReportStatus.Failed && <Badge variant="red">{t('Failed')}</Badge>}
                <DropdownMenu>
                    <DropdownMenuTrigger asChild>
                        <Button
                            aria-label={t('More actions for {title}', { title: report.title })}
                            size="icon-sm"
                            variant="ghost"
                        >
                            <MoreHorizontal />
                        </Button>
                    </DropdownMenuTrigger>
                    <DropdownMenuContent align="end">
                        <DropdownMenuItem
                            disabled={isBusy || !isReadable}
                            onClick={() => onRevise(report)}
                        >
                            <PencilLine />
                            {t('Change the text')}
                        </DropdownMenuItem>
                        <DropdownMenuItem
                            disabled={isBusy || !isReadable}
                            onClick={() => onRefresh(report)}
                        >
                            <RefreshCw />
                            {t('Refresh from findings')}
                        </DropdownMenuItem>
                        <DropdownMenuSeparator />
                        <DropdownMenuItem onClick={() => onDelete(report)}>
                            <Trash2 />
                            {t('Delete')}
                        </DropdownMenuItem>
                    </DropdownMenuContent>
                </DropdownMenu>
            </div>

            {report.error && (
                <p className="text-destructive flex gap-2 text-xs wrap-anywhere whitespace-pre-line">
                    <TriangleAlert className="size-4 shrink-0" />
                    {report.error}
                </p>
            )}

            {isReadable && report.diagnostics.length > 0 && (
                <Collapsible className="rounded-md border border-yellow-500/30 bg-yellow-500/5 text-xs">
                    <CollapsibleTrigger className="group focus-visible:ring-ring flex w-full items-center gap-2 rounded-md p-2 text-left font-medium focus-visible:ring-2 focus-visible:outline-hidden">
                        <TriangleAlert className="size-4 shrink-0" />
                        <span className="flex-1">
                            {report.diagnostics.length === 1
                                ? t('1 value to check')
                                : t('{count} values to check', { count: report.diagnostics.length })}
                        </span>
                        <ChevronDown className="size-4 shrink-0 transition-transform group-data-[state=closed]:-rotate-90" />
                    </CollapsibleTrigger>
                    <CollapsibleContent>
                        <div className="flex flex-col gap-2 border-t border-yellow-500/30 p-2">
                            <p className="text-muted-foreground">
                                {t(
                                    'No tool output of this flow contains these values, so the model may have got them wrong.',
                                )}
                            </p>
                            <ul className="flex flex-col gap-1">
                                {report.diagnostics.map(({ kind, place, value }) => (
                                    <li key={`${kind} ${value}`}>
                                        <code className="break-all">{value}</code>{' '}
                                        <span className="text-muted-foreground">
                                            {t('({kind}, in {place})', { kind: identifierLabel(kind), place })}
                                        </span>
                                    </li>
                                ))}
                            </ul>
                        </div>
                    </CollapsibleContent>
                </Collapsible>
            )}

            {isReadable && (
                <div className="flex flex-wrap gap-2">
                    <Button
                        onClick={() => onView(report)}
                        size="sm"
                        variant="outline"
                    >
                        <Eye />
                        {t('View')}
                    </Button>
                    <DropdownMenu>
                        <DropdownMenuTrigger asChild>
                            <Button
                                size="sm"
                                variant="outline"
                            >
                                <Download />
                                {t('Download')}
                            </Button>
                        </DropdownMenuTrigger>
                        <DropdownMenuContent align="start">
                            <DropdownMenuItem onClick={() => onDownloadPdf(report)}>PDF</DropdownMenuItem>
                            <DropdownMenuItem asChild>
                                <a
                                    download
                                    href={buildReportExportHref(report, 'docx')}
                                >
                                    {t('Word (.docx)')}
                                </a>
                            </DropdownMenuItem>
                            <DropdownMenuItem asChild>
                                <a
                                    download
                                    href={buildReportExportHref(report, 'md')}
                                >
                                    {t('Markdown')}
                                </a>
                            </DropdownMenuItem>
                            <DropdownMenuSeparator />
                            <DropdownMenuItem asChild>
                                <a
                                    download
                                    href={buildReportExportHref(report, 'zip')}
                                >
                                    {t('Archive with evidence (.zip)')}
                                </a>
                            </DropdownMenuItem>
                        </DropdownMenuContent>
                    </DropdownMenu>
                </div>
            )}
        </Card>
    );
}
