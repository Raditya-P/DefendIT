import { ArrowDownToLine, Eye, FolderInput, FolderOutput, FolderUp, Search, Upload, X } from 'lucide-react';
import { useCallback, useMemo, useState } from 'react';
import { toast } from 'sonner';

import ConfirmationDialog from '@/components/shared/confirmation-dialog';
import {
    bulkCopyPathsAction,
    bulkDeleteAction,
    bulkDownloadAction,
    bulkPromoteAction,
    copyPathAction,
    deleteAction,
    downloadAction,
    FileManager,
    type FileManagerAction,
    type FileManagerBulkAction,
    type FileNode,
    pluralizeItems,
} from '@/components/shared/file-manager';
import { Button } from '@/components/ui/button';
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from '@/components/ui/empty';
import { Form, FormControl, FormField, FormItem } from '@/components/ui/form';
import { InputGroup, InputGroupAddon, InputGroupButton, InputGroupInput } from '@/components/ui/input-group';
import { Spinner } from '@/components/ui/spinner';
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip';
import { producerNames } from '@/features/artifacts/artifacts-utils';
import { FileViewDialog } from '@/features/artifacts/file-view-dialog';
import { SavedFilesBar } from '@/features/artifacts/saved-files-bar';
import { useFlowArtifacts } from '@/features/artifacts/use-flow-artifacts';
import { StatusType } from '@/graphql/types';
import { useFilesDragAndDrop } from '@/hooks/use-files-drag-and-drop';
import { copyToClipboard } from '@/lib/clipboard';
import { t, tNodes } from '@/lib/i18n';
import { useFlow } from '@/providers/flow-provider';

import { FlowFilesAttachResourcesDialog } from './flow-files-attach-resources-dialog';
import { ARTIFACTS_PATH_PREFIX, BROWSER_PATH_PREFIX, BROWSER_ROOT_GROUP, ROOT_GROUPS } from './flow-files-constants';
import { FlowFilesPromoteDialog } from './flow-files-promote-dialog';
import { FlowFilesPullDialog } from './flow-files-pull-dialog';
import { buildFlowFilesDownloadHref } from './flow-files-utils';
import { useFlowFilesData } from './use-flow-files-data';
import { useFlowFilesDelete } from './use-flow-files-delete';
import { useFlowFilesRealtime } from './use-flow-files-realtime';
import { useFlowFilesSearch } from './use-flow-files-search';
import { useFlowFilesUpload } from './use-flow-files-upload';

function FlowFiles() {
    const { flowData, flowId, flowStatus } = useFlow();
    const [viewedFile, setViewedFile] = useState<FileNode | null>(null);
    const [isPullDialogOpen, setIsPullDialogOpen] = useState(false);
    const [isAttachResourcesDialogOpen, setIsAttachResourcesDialogOpen] = useState(false);
    const [filesToPromote, setFilesToPromote] = useState<FileNode[] | null>(null);

    const { fileNodes, isInitialLoading, isLoading } = useFlowFilesData({ flowId });

    useFlowFilesRealtime({ flowId, isPaused: isLoading });

    const savedRevision = useMemo(
        () =>
            fileNodes
                .filter((file) => file.path.startsWith(`${ARTIFACTS_PATH_PREFIX}/`))
                .map((file) => `${file.path}:${file.size}`)
                .join('|'),
        [fileNodes],
    );
    const saved = useFlowArtifacts(flowId, `${flowStatus ?? ''}|${savedRevision}`);
    const shownNodes = useMemo(() => {
        const names = producerNames(saved.artifacts?.files ?? [], flowData?.tasks ?? []);

        return names.size === 0 ? fileNodes : fileNodes.map((file) => ({ ...file, detail: names.get(file.path) }));
    }, [fileNodes, flowData?.tasks, saved.artifacts?.files]);
    const rootGroups = useMemo(
        () =>
            fileNodes.some((node) => node.path.startsWith(`${BROWSER_PATH_PREFIX}/`))
                ? [...ROOT_GROUPS, BROWSER_ROOT_GROUP]
                : ROOT_GROUPS,
        [fileNodes],
    );

    const search = useFlowFilesSearch();
    const upload = useFlowFilesUpload({ flowId });
    const deletion = useFlowFilesDelete({ flowId });

    const canAcceptDrop = !!flowId && !upload.isUploading;
    const { dragHandlers, isDragging } = useFilesDragAndDrop({
        canAcceptDrop,
        onDrop: upload.uploadFiles,
    });

    const isContainerRunning = flowStatus === StatusType.Running || flowStatus === StatusType.Waiting;
    const isPullDisabled = !isContainerRunning || isLoading || upload.isUploading;

    const handleCopyPath = useCallback(async (file: FileNode) => {
        const wasCopied = await copyToClipboard(file.path);

        if (wasCopied) {
            toast.success(t('Path copied to clipboard'));

            return;
        }

        toast.error(t('Failed to copy path'));
    }, []);

    /**
     * Join the selected paths with `\n` so the result pastes as a clean
     * newline-separated list into the agent chat, a shell command, or a tool argument.
     */
    const handleBulkCopyPaths = useCallback(async (paths: string[]) => {
        if (paths.length === 0) {
            return;
        }

        const wasCopied = await copyToClipboard(paths.join('\n'));

        if (wasCopied) {
            toast.success(
                t('{count} {items} copied to clipboard', { count: paths.length, items: pluralizeItems(paths.length) }),
            );

            return;
        }

        toast.error(t('Failed to copy paths'));
    }, []);

    // `flowId` may be missing (no flow selected yet) — return '' so FileManager
    // renders a noop link instead of crashing on `null`.
    const getRowDownloadHref = useCallback(
        (file: FileNode): string => buildFlowFilesDownloadHref(flowId, [file]) ?? '',
        [flowId],
    );

    const getBulkDownloadHref = useCallback(
        (files: FileNode[]): string => buildFlowFilesDownloadHref(flowId, files) ?? '',
        [flowId],
    );

    const handleRequestPromote = useCallback((file: FileNode) => {
        setFilesToPromote([file]);
    }, []);

    const handleClosePromoteDialog = useCallback(() => setFilesToPromote(null), []);

    const promoteAction = useMemo<FileManagerAction>(
        () => ({
            appliesToDirs: true,
            icon: FolderOutput,
            id: 'flow-files-save-as-resource',
            label: t('Save as resource'),
            onSelect: handleRequestPromote,
        }),
        [handleRequestPromote],
    );

    const fileManagerActions = useMemo<FileManagerAction[]>(
        () => [
            { icon: Eye, id: 'flow-files-view', label: t('View'), onSelect: setViewedFile },
            downloadAction(getRowDownloadHref),
            copyPathAction(handleCopyPath),
            promoteAction,
            deleteAction(deletion.requestDelete),
        ],
        [getRowDownloadHref, handleCopyPath, promoteAction, deletion.requestDelete],
    );

    const fileManagerBulkActions = useMemo<FileManagerBulkAction[]>(
        () => [
            bulkDownloadAction(getBulkDownloadHref),
            bulkPromoteAction((files) => setFilesToPromote(files)),
            bulkCopyPathsAction(handleBulkCopyPaths),
            bulkDeleteAction(deletion.deleteFiles),
        ],
        [deletion.deleteFiles, getBulkDownloadHref, handleBulkCopyPaths],
    );

    const handleOpenPullDialog = useCallback(() => setIsPullDialogOpen(true), []);
    const handleClosePullDialog = useCallback(() => setIsPullDialogOpen(false), []);
    const handleOpenAttachResourcesDialog = useCallback(() => setIsAttachResourcesDialogOpen(true), []);
    const handleCloseAttachResourcesDialog = useCallback(() => setIsAttachResourcesDialogOpen(false), []);
    const handleDeleteDialogOpenChange = useCallback(
        (nextOpen: boolean) => {
            if (!nextOpen) {
                deletion.clearFileToDelete();
            }
        },
        [deletion],
    );

    const isAttachResourcesDisabled = !flowId || isLoading || upload.isUploading;

    const noFilesState = (
        <Empty>
            <EmptyHeader>
                <EmptyMedia variant="icon">
                    <FolderUp />
                </EmptyMedia>
                <EmptyTitle>{t('No files in cache')}</EmptyTitle>
                <EmptyDescription>
                    {tNodes(
                        'Upload files to make them available at {path}, or use Pull to sync files from the running container. You can also drag & drop files here.',
                        { path: <code>/work/uploads</code> },
                    )}
                </EmptyDescription>
            </EmptyHeader>
        </Empty>
    );

    const noMatchesState = (
        <Empty>
            <EmptyHeader>
                <EmptyMedia variant="icon">
                    <Search />
                </EmptyMedia>
                <EmptyTitle>{t('No matches')}</EmptyTitle>
                <EmptyDescription>
                    {tNodes('No files match {query}. Try a different query.', {
                        query: <code>{search.debouncedQuery.trim()}</code>,
                    })}
                </EmptyDescription>
            </EmptyHeader>
        </Empty>
    );

    return (
        <div
            className="relative flex h-full flex-col"
            {...dragHandlers}
        >
            <input
                aria-hidden="true"
                className="hidden"
                key={upload.fileInputKey}
                multiple
                name="flow-file-upload"
                tabIndex={-1}
                type="file"
                {...upload.fileInputProps}
            />

            {isDragging && (
                <div className="bg-primary/10 border-primary pointer-events-none absolute inset-0 z-30 flex items-center justify-center rounded-lg border-2 border-dashed">
                    <div className="text-link flex flex-col items-center gap-2">
                        <FolderUp className="size-8" />
                        <span className="text-sm font-medium">{t('Drop files to upload')}</span>
                    </div>
                </div>
            )}

            <div className="bg-background sticky top-0 z-10 pb-4">
                <Form {...search.form}>
                    <div className="flex gap-2 p-px">
                        <FormField
                            control={search.form.control}
                            name="search"
                            render={({ field }) => (
                                <FormItem className="flex-1">
                                    <FormControl>
                                        <InputGroup>
                                            <InputGroupAddon>
                                                <Search />
                                            </InputGroupAddon>
                                            <InputGroupInput
                                                {...field}
                                                autoComplete="off"
                                                placeholder={t('Search files...')}
                                                type="text"
                                            />
                                            {field.value && (
                                                <InputGroupAddon align="inline-end">
                                                    <InputGroupButton
                                                        aria-label={t('Clear file search')}
                                                        onClick={search.resetSearch}
                                                        type="button"
                                                    >
                                                        <X />
                                                    </InputGroupButton>
                                                </InputGroupAddon>
                                            )}
                                        </InputGroup>
                                    </FormControl>
                                </FormItem>
                            )}
                        />

                        <Tooltip>
                            <TooltipTrigger asChild>
                                <span>
                                    <Button
                                        aria-label={t('Upload files')}
                                        disabled={upload.isUploading || isLoading}
                                        onClick={upload.openFilePicker}
                                        size="icon-sm"
                                        type="button"
                                        variant="outline"
                                    >
                                        {upload.isUploading ? <Spinner variant="circle" /> : <Upload />}
                                    </Button>
                                </span>
                            </TooltipTrigger>
                            <TooltipContent className="max-w-64 text-center text-xs">
                                <p className="font-medium">{t('Upload files')}</p>
                                <p className="mt-1">
                                    {tNodes('Pushed to {path} — immediately accessible inside the container.', {
                                        path: <code>/work/uploads</code>,
                                    })}
                                </p>
                            </TooltipContent>
                        </Tooltip>

                        <Tooltip>
                            <TooltipTrigger asChild>
                                <span>
                                    <Button
                                        aria-label={t('Attach resources')}
                                        disabled={isAttachResourcesDisabled}
                                        onClick={handleOpenAttachResourcesDialog}
                                        size="icon-sm"
                                        type="button"
                                        variant="outline"
                                    >
                                        <FolderInput />
                                    </Button>
                                </span>
                            </TooltipTrigger>
                            <TooltipContent className="max-w-64 text-center text-xs">
                                <p className="font-medium">{t('Attach resources')}</p>
                                <p className="mt-1">
                                    {tNodes(
                                        'Copied from the library to {path} — immediately accessible inside the container.',
                                        { path: <code>/work/resources</code> },
                                    )}
                                </p>
                            </TooltipContent>
                        </Tooltip>

                        <Tooltip>
                            <TooltipTrigger asChild>
                                <span>
                                    <Button
                                        aria-label={t('Pull from container')}
                                        disabled={isPullDisabled}
                                        onClick={handleOpenPullDialog}
                                        size="icon-sm"
                                        type="button"
                                        variant="outline"
                                    >
                                        <ArrowDownToLine />
                                    </Button>
                                </span>
                            </TooltipTrigger>
                            <TooltipContent className="max-w-64 text-center text-xs">
                                {isContainerRunning ? (
                                    <>
                                        <p className="font-medium">{t('Pull file or directory from container')}</p>
                                        <p className="mt-1">
                                            {tNodes('Snapshots are stored separately under {group}.', {
                                                group: <strong>{t('Container')}</strong>,
                                            })}
                                        </p>
                                    </>
                                ) : (
                                    <p className="font-medium">{t('Container is not running')}</p>
                                )}
                            </TooltipContent>
                        </Tooltip>
                    </div>
                </Form>
            </div>

            {saved.artifacts && (
                <SavedFilesBar
                    artifacts={saved.artifacts}
                    downloadHref={buildFlowFilesDownloadHref(flowId, [
                        { id: ARTIFACTS_PATH_PREFIX, isDir: true, name: '', path: ARTIFACTS_PATH_PREFIX },
                    ])}
                    isSaving={saved.isSaving}
                    onSave={() => void saved.save()}
                />
            )}

            <FileManager
                actions={fileManagerActions}
                bulkActions={fileManagerBulkActions}
                className="min-h-0 flex-1"
                emptyState={noFilesState}
                files={shownNodes}
                isLoading={isInitialLoading}
                rootGroups={rootGroups}
                search={{ emptyState: noMatchesState, query: search.debouncedQuery }}
            />

            {viewedFile && (
                <FileViewDialog
                    href={getRowDownloadHref(viewedFile)}
                    name={viewedFile.name}
                    onClose={() => setViewedFile(null)}
                    path={viewedFile.path}
                />
            )}

            <FlowFilesPullDialog
                cachedFiles={fileNodes}
                flowId={flowId}
                isOpen={isPullDialogOpen}
                onClose={handleClosePullDialog}
            />

            <FlowFilesAttachResourcesDialog
                cachedFiles={fileNodes}
                flowId={flowId}
                isOpen={isAttachResourcesDialogOpen}
                onClose={handleCloseAttachResourcesDialog}
            />

            <FlowFilesPromoteDialog
                files={filesToPromote}
                flowId={flowId}
                onClose={handleClosePromoteDialog}
            />

            <ConfirmationDialog
                confirmText={t('Delete')}
                handleConfirm={deletion.confirmDelete}
                handleOpenChange={handleDeleteDialogOpenChange}
                isOpen={!!deletion.fileToDelete}
                itemName={deletion.fileToDelete?.name}
                itemType={deletion.fileToDelete?.isDir ? t('directory') : t('file')}
                title={deletion.fileToDelete?.isDir ? t('Delete Directory') : t('Delete File')}
            />
        </div>
    );
}

export default FlowFiles;
