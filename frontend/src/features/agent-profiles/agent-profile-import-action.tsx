import { Upload } from 'lucide-react';
import { useRef, useState } from 'react';
import { toast } from 'sonner';

import { AppHeaderAction } from '@/components/layouts/app/app-header';
import { t } from '@/lib/i18n';

import { PROFILE_FILE_LIMIT } from './agent-profile-schema';

export function AgentProfileImportAction({ onImport }: { onImport: (content: string) => Promise<{ title: string }> }) {
    const inputRef = useRef<HTMLInputElement>(null);
    const [isImporting, setIsImporting] = useState(false);

    const handleChange = async (event: React.ChangeEvent<HTMLInputElement>) => {
        const input = event.target;
        const file = input.files?.[0];

        if (!file) {
            return;
        }

        setIsImporting(true);

        try {
            if (file.size > PROFILE_FILE_LIMIT) {
                throw new Error(t('The file is larger than {limit} KB', { limit: PROFILE_FILE_LIMIT / 1000 }));
            }

            const { title } = await onImport(await file.text());
            toast.success(t('Imported {title}', { title }));
        } catch (error) {
            toast.error(t('Agent profile not imported'), { description: (error as Error).message });
        } finally {
            setIsImporting(false);
            // The same file chosen again after a fix must raise another change event.
            input.value = '';
        }
    };

    return (
        <>
            <input
                accept=".md"
                aria-label={t('Agent profile file')}
                className="hidden"
                onChange={handleChange}
                ref={inputRef}
                type="file"
            />
            <AppHeaderAction
                icon={<Upload />}
                label={t('Import')}
                loading={isImporting}
                onClick={() => inputRef.current?.click()}
                variant="outline"
            />
        </>
    );
}
