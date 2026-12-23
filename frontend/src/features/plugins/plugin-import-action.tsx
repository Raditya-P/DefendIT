import { Upload } from 'lucide-react';
import { useRef, useState } from 'react';
import { toast } from 'sonner';

import { AppHeaderAction } from '@/components/layouts/app/app-header';
import { getApiErrorMessage } from '@/lib/axios';
import { t } from '@/lib/i18n';

import type { ImportedPlugin } from './use-plugins';

// MUST stay in sync with the backend: backend/pkg/plugins/archive.go.
export const PLUGIN_ARCHIVE_LIMIT_MB = 10;

export function PluginImportAction({ onImport }: { onImport: (archive: File) => Promise<ImportedPlugin> }) {
    const inputRef = useRef<HTMLInputElement>(null);
    const [isImporting, setIsImporting] = useState(false);

    const handleChange = async (event: React.ChangeEvent<HTMLInputElement>) => {
        const input = event.target;
        const archive = input.files?.[0];

        // The same file chosen again after a fix must raise another change event.
        const clear = () => {
            input.value = '';
        };

        if (!archive) {
            return;
        }

        if (archive.size > PLUGIN_ARCHIVE_LIMIT_MB * 1024 * 1024) {
            toast.error(t('Plugin not imported'), {
                description: t('The archive is larger than {limit} MB', { limit: PLUGIN_ARCHIVE_LIMIT_MB }),
            });
            clear();

            return;
        }

        setIsImporting(true);

        try {
            const { name, skills, version, warnings } = await onImport(archive);
            const title = t('Imported {name}{version}', { name, version: version && ` ${version}` });

            if (warnings.length > 0) {
                toast.warning(title, { description: t('Some parts of it are left out; the plugin lists them.') });
            } else {
                toast.success(title, {
                    description: skills.length > 0 ? `Skills: ${skills.join(', ')}` : undefined,
                });
            }
        } catch (error) {
            toast.error(t('Plugin not imported'), { description: getApiErrorMessage(error, t('The upload failed')) });
        } finally {
            setIsImporting(false);
            clear();
        }
    };

    return (
        <>
            <input
                accept=".zip,.tar.gz,.tgz"
                aria-label={t('Plugin archive')}
                className="hidden"
                onChange={handleChange}
                ref={inputRef}
                type="file"
            />
            <AppHeaderAction
                icon={<Upload />}
                label={t('Import plugin')}
                loading={isImporting}
                onClick={() => inputRef.current?.click()}
            />
        </>
    );
}
