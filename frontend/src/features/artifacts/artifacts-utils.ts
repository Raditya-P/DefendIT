export interface FlowArtifacts {
    enabled: boolean;
    files: SavedFile[];
    max_file_bytes: number;
    max_files: number;
    max_flow_bytes: number;
    saved_at?: string;
    skipped: SkippedFile[];
    skipped_more: number;
}

export interface SavedFile {
    path: string;
    saved_at: string;
    subtask_id?: number;
    task_id?: number;
}

export interface SkippedFile {
    path: string;
    reason: string;
    size: number;
}

interface NamedTask {
    id: string;
    subtasks?: null | ReadonlyArray<{ id: string; title: string }>;
    title: string;
}

/** The text shown beside a saved file: the subtask that produced it, or its task. */
export function producerNames(files: readonly SavedFile[], tasks: readonly NamedTask[]): Map<string, string> {
    const subtasks = new Map<string, string>();
    const taskTitles = new Map<string, string>();

    for (const task of tasks) {
        taskTitles.set(task.id, task.title);

        for (const subtask of task.subtasks ?? []) {
            subtasks.set(subtask.id, subtask.title);
        }
    }

    const names = new Map<string, string>();

    for (const file of files) {
        const name = subtasks.get(String(file.subtask_id)) ?? taskTitles.get(String(file.task_id));

        if (name) {
            names.set(file.path, name);
        }
    }

    return names;
}

/** How much of a file the viewer reads. */
export const VIEW_LIMIT = 512 * 1024;

export type FileContent =
    | { isTruncated: boolean; kind: 'text'; text: string }
    | { kind: 'binary' }
    | { kind: 'image'; type: string };

const IMAGE_TYPES: Record<string, string> = {
    gif: 'image/gif',
    jpeg: 'image/jpeg',
    jpg: 'image/jpeg',
    png: 'image/png',
    webp: 'image/webp',
};

export const imageType = (name: string): string | undefined => {
    const dot = name.lastIndexOf('.');

    return dot < 0 ? undefined : IMAGE_TYPES[name.slice(dot + 1).toLowerCase()];
};

export function describeContent(bytes: Uint8Array, isTruncated: boolean): FileContent {
    if (bytes.includes(0)) {
        return { kind: 'binary' };
    }

    return { isTruncated, kind: 'text', text: new TextDecoder().decode(bytes, { stream: isTruncated }) };
}
