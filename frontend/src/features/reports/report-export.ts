import type { FlowReportFragmentFragment } from '@/graphql/types';

import { baseUrl } from '@/models/api';

type ServerFormat = 'docx' | 'md' | 'zip';

export const buildReportExportHref = (
    { flowId, id }: Pick<FlowReportFragmentFragment, 'flowId' | 'id'>,
    format: ServerFormat,
): string => `${baseUrl}/flows/${flowId}/reports/${id}/export?format=${format}`;

/** Without the extension; matches the names the server gives the other formats. */
export const reportFileName = ({ flowId, id }: Pick<FlowReportFragmentFragment, 'flowId' | 'id'>): string =>
    `report-flow-${flowId}-${id}`;
