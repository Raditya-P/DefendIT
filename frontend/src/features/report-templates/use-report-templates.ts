import { useApolloClient, useMutation, useQuery } from '@apollo/client/react';
import { useCallback } from 'react';

import type { ReportTemplateInput } from '@/graphql/types';

import {
    CreateReportTemplateDocument,
    DeleteReportTemplateDocument,
    ExportReportTemplateDocument,
    ImportReportTemplateDocument,
    ReportTemplatesDocument,
    UpdateReportTemplateDocument,
} from '@/graphql/types';

export function useReportTemplates({ skip = false }: { skip?: boolean } = {}) {
    const client = useApolloClient();
    const { data, error, refetch } = useQuery(ReportTemplatesDocument, { skip });
    const options = { awaitRefetchQueries: true, refetchQueries: [ReportTemplatesDocument] };
    const [createMutation] = useMutation(CreateReportTemplateDocument, options);
    const [updateMutation] = useMutation(UpdateReportTemplateDocument);
    const [deleteMutation] = useMutation(DeleteReportTemplateDocument, options);
    const [importMutation] = useMutation(ImportReportTemplateDocument, options);

    const createTemplate = useCallback(
        async (input: ReportTemplateInput) => {
            const { data: reply } = await createMutation({ variables: { input } });

            return reply!.createReportTemplate;
        },
        [createMutation],
    );
    const updateTemplate = useCallback(
        async (templateId: string, revision: number, input: ReportTemplateInput) => {
            const { data: reply } = await updateMutation({ variables: { input, revision, templateId } });

            return reply!.updateReportTemplate;
        },
        [updateMutation],
    );
    const deleteTemplate = useCallback(
        (templateId: string) => deleteMutation({ variables: { templateId } }),
        [deleteMutation],
    );
    const importTemplate = useCallback(
        async (content: string) => {
            const { data: reply } = await importMutation({ variables: { content } });

            return reply!.importReportTemplate;
        },
        [importMutation],
    );
    const exportTemplate = useCallback(
        async (templateId: string) => {
            const { data: reply } = await client.query({
                fetchPolicy: 'no-cache',
                query: ExportReportTemplateDocument,
                variables: { templateId },
            });

            return reply!.exportReportTemplate;
        },
        [client],
    );

    return {
        createTemplate,
        deleteTemplate,
        error: data ? undefined : error,
        exportTemplate,
        importTemplate,
        refetch,
        templates: data?.reportTemplates,
        updateTemplate,
    };
}
