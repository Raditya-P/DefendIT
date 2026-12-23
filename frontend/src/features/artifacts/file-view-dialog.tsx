import { Download } from 'lucide-react';

import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Spinner } from '@/components/ui/spinner';
import { t } from '@/lib/i18n';

import { useFileContent } from './use-file-content';

interface FileViewDialogProps {
    href: string;
    name: string;
    onClose: () => void;
    path: string;
}

export function FileViewDialog({ href, name, onClose, path }: FileViewDialogProps) {
    const file = useFileContent(href, name);

    return (
        <Dialog
            onOpenChange={(isOpen) => !isOpen && onClose()}
            open
        >
            <DialogContent className="flex max-h-[85vh] flex-col sm:max-w-3xl">
                <DialogHeader>
                    <DialogTitle className="break-all">{name}</DialogTitle>
                    <DialogDescription className="break-all">{path}</DialogDescription>
                </DialogHeader>
                <div className="min-h-24 overflow-auto rounded-md border p-2">
                    {!file && (
                        <div
                            aria-label={t('Loading file')}
                            className="flex justify-center py-8"
                            role="status"
                        >
                            <Spinner />
                        </div>
                    )}
                    {file && 'error' in file && <p role="alert">{file.error}</p>}
                    {file && 'content' in file && file.content.kind === 'binary' && (
                        <p>{t('This is a binary file. Download it to open it.')}</p>
                    )}
                    {file && 'content' in file && file.content.kind === 'image' && (
                        <img
                            alt={name}
                            className="mx-auto max-w-full"
                            src={file.url}
                        />
                    )}
                    {file && 'content' in file && file.content.kind === 'text' && (
                        <>
                            <pre className="text-xs break-all whitespace-pre-wrap">{file.content.text}</pre>
                            {file.content.isTruncated && (
                                <p className="text-muted-foreground mt-2 text-xs">
                                    {t('Only the beginning is shown. Download the file to see all of it.')}
                                </p>
                            )}
                        </>
                    )}
                </div>
                <Button
                    asChild
                    className="self-end"
                    variant="outline"
                >
                    <a
                        download={name}
                        href={href}
                    >
                        <Download />
                        {t('Download')}
                    </a>
                </Button>
            </DialogContent>
        </Dialog>
    );
}
