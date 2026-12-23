import type { Control } from 'react-hook-form';

import type { KnowledgeDocumentFragmentFragment } from '@/graphql/types';

import { DetailSplitLayout } from '@/components/shared/detail-split-layout';
import { type EditorViewMode } from '@/components/shared/markdown-editor';
import { Badge } from '@/components/ui/badge';
import { t } from '@/lib/i18n';

import type { FormValues } from './knowledge-form';

import { KnowledgeContentField, KnowledgeMetaFields } from './knowledge-form-controls';

interface KnowledgeFormLayoutProps {
    control: Control<FormValues>;
    isNew: boolean;
    isSaving: boolean;
    knowledge?: KnowledgeDocumentFragmentFragment | null;
    viewMode?: EditorViewMode;
}

interface KnowledgeIntroBlockProps {
    isNew: boolean;
    knowledge?: KnowledgeDocumentFragmentFragment | null;
}

export function KnowledgeFormLayoutDesktop({
    control,
    isNew,
    isSaving,
    knowledge,
    viewMode,
}: KnowledgeFormLayoutProps) {
    return (
        <DetailSplitLayout
            content={
                <KnowledgeContentField
                    control={control}
                    fillParent
                    isSaving={isSaving}
                    viewMode={viewMode}
                />
            }
            contentClassName="flex h-full min-h-0 flex-col overflow-hidden p-4"
            panel={
                <>
                    <KnowledgeIntroBlock
                        isNew={isNew}
                        knowledge={knowledge}
                    />
                    <KnowledgeMetaFields
                        control={control}
                        isNew={isNew}
                        isSaving={isSaving}
                    />
                </>
            }
        />
    );
}

export function KnowledgeFormLayoutMobile({ control, isNew, isSaving, knowledge, viewMode }: KnowledgeFormLayoutProps) {
    return (
        <div className="flex min-h-0 flex-1 flex-col gap-4 p-4">
            <KnowledgeIntroBlock
                isNew={isNew}
                knowledge={knowledge}
            />
            <KnowledgeMetaFields
                control={control}
                isNew={isNew}
                isSaving={isSaving}
            />
            <KnowledgeContentField
                control={control}
                hasLabel
                isSaving={isSaving}
                viewMode={viewMode}
            />
        </div>
    );
}

function KnowledgeIntroBlock({ isNew, knowledge }: KnowledgeIntroBlockProps) {
    return (
        <div className="flex flex-col gap-4">
            <div className="flex flex-col gap-2 text-center">
                <h2 className="text-2xl font-semibold">
                    {isNew ? t('Create a new knowledge document') : t('Edit knowledge document')}
                </h2>
                <p className="text-muted-foreground">
                    {isNew
                        ? t('Add an entry to the vector knowledge base')
                        : t('Edits to content or metadata will trigger re-embedding')}
                </p>
            </div>

            {!isNew && knowledge ? (
                <div className="text-muted-foreground flex flex-wrap items-center gap-2 text-xs">
                    <Badge variant={knowledge.manual ? 'secondary' : 'outline'}>
                        {knowledge.manual ? t('manual') : t('agent')}
                    </Badge>
                    {knowledge.flowId ? (
                        <Badge variant="outline">{t('flow #{flowId}', { flowId: knowledge.flowId })}</Badge>
                    ) : null}
                    {knowledge.taskId ? (
                        <Badge variant="outline">{t('task #{taskId}', { taskId: knowledge.taskId })}</Badge>
                    ) : null}
                    {knowledge.subtaskId ? (
                        <Badge variant="outline">{t('subtask #{subtaskId}', { subtaskId: knowledge.subtaskId })}</Badge>
                    ) : null}
                    <span>·</span>
                    <span>
                        {t('chunk {partSize} of {totalSize}', {
                            partSize: knowledge.partSize,
                            totalSize: knowledge.totalSize,
                        })}
                    </span>
                </div>
            ) : null}
        </div>
    );
}
