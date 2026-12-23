import { Download, HardDriveDownload } from 'lucide-react';

import { formatFileSize } from '@/components/shared/file-manager';
import { Button } from '@/components/ui/button';
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from '@/components/ui/collapsible';
import { Spinner } from '@/components/ui/spinner';
import { t } from '@/lib/i18n';
import { formatDate } from '@/lib/utils/format';

import type { FlowArtifacts } from './artifacts-utils';

interface SavedFilesBarProps {
    artifacts: FlowArtifacts;
    downloadHref: null | string;
    isSaving: boolean;
    onSave: () => void;
}

export function SavedFilesBar({ artifacts, downloadHref, isSaving, onSave }: SavedFilesBarProps) {
    const skippedCount = artifacts.skipped.length + artifacts.skipped_more;

    return (
        <section
            aria-label={t('Files saved from the sandbox')}
            className="text-muted-foreground mb-2 flex flex-col gap-2 text-xs"
        >
            <div className="flex flex-wrap items-center gap-2">
                <Button
                    disabled={isSaving}
                    onClick={onSave}
                    size="sm"
                    variant="outline"
                >
                    {isSaving ? <Spinner variant="circle" /> : <HardDriveDownload />}
                    {t('Save files now')}
                </Button>
                {downloadHref && artifacts.files.length > 0 && (
                    <Button
                        asChild
                        size="sm"
                        variant="outline"
                    >
                        <a
                            download
                            href={downloadHref}
                        >
                            <Download />
                            {t('Download all saved')}
                        </a>
                    </Button>
                )}
                <span>
                    {artifacts.saved_at
                        ? t('Last saved {date}', { date: formatDate(new Date(artifacts.saved_at)) })
                        : t('Nothing saved from the sandbox yet')}
                    {!artifacts.enabled && ` ${t('· Automatic saving is off')}`}
                </span>
            </div>

            {skippedCount > 0 && (
                <Collapsible>
                    <CollapsibleTrigger className="hover:text-foreground underline underline-offset-2">
                        {skippedCount === 1
                            ? t('1 item was not saved')
                            : t('{skippedCount} items were not saved', { skippedCount })}
                    </CollapsibleTrigger>
                    <CollapsibleContent>
                        <ul className="mt-1 max-h-40 overflow-y-auto">
                            {artifacts.skipped.map((file) => (
                                <li
                                    className="break-all"
                                    key={`${file.path}:${file.reason}`}
                                >
                                    <code>{file.path || '/work'}</code>
                                    {file.size > 0 && ` (${formatFileSize(file.size)})`}: {file.reason}
                                </li>
                            ))}
                            {artifacts.skipped_more > 0 && (
                                <li>{t('and {skipped_more} more', { skipped_more: artifacts.skipped_more })}</li>
                            )}
                        </ul>
                    </CollapsibleContent>
                </Collapsible>
            )}
        </section>
    );
}
