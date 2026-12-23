import type { Control } from 'react-hook-form';

import { Plus, Trash2 } from 'lucide-react';
import { useMemo, useState } from 'react';
import { useFieldArray } from 'react-hook-form';
import { toast } from 'sonner';

import type { McpServerFragmentFragment, McpServerInput } from '@/graphql/types';

import { Button } from '@/components/ui/button';
import {
    Dialog,
    DialogContent,
    DialogDescription,
    DialogFooter,
    DialogHeader,
    DialogTitle,
} from '@/components/ui/dialog';
import { Form, FormControl, FormDescription, FormField, FormItem, FormLabel, FormMessage } from '@/components/ui/form';
import { FormSubmitButton } from '@/components/ui/form-submit-button';
import { Input } from '@/components/ui/input';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { McpTransport } from '@/graphql/types';
import { useAppForm } from '@/hooks/use-app-form';
import { t, tNodes } from '@/lib/i18n';

import type { McpServerDraft, McpServerFormValues } from './mcp-server-schema';

import { buildMcpServerSchema, SERVER_HEADERS_LIMIT, toMcpServerInput } from './mcp-server-schema';

const transportLabels: Record<McpTransport, string> = {
    [McpTransport.Sse]: t('HTTP with server-sent events (older servers)'),
    [McpTransport.StreamableHttp]: t('Streamable HTTP'),
};

const EMPTY_DRAFT: McpServerDraft = {
    headerNames: [],
    name: '',
    transport: McpTransport.StreamableHttp,
    url: '',
};

interface McpServerFormDialogProps {
    /** Values a new server starts with. */
    draft?: McpServerDraft | null;
    isOpen: boolean;
    onClose: () => void;
    onSave: (input: McpServerInput) => Promise<unknown>;
    /** The server to change; without one the dialog adds a server. */
    server?: McpServerFragmentFragment | null;
}

export function McpServerFormDialog({ isOpen, onClose, ...props }: McpServerFormDialogProps) {
    return (
        <Dialog
            onOpenChange={(open) => !open && onClose()}
            open={isOpen}
        >
            {isOpen && (
                <McpServerForm
                    {...props}
                    onClose={onClose}
                />
            )}
        </Dialog>
    );
}

function HeaderFields({ control, storedNames }: { control: Control<McpServerFormValues>; storedNames: string[] }) {
    const { append, fields, remove } = useFieldArray({ control, name: 'headers' });

    return (
        <fieldset className="flex flex-col gap-3">
            <legend className="mb-1 text-sm font-medium">{t('Headers')}</legend>
            <p className="text-muted-foreground text-sm">
                {tNodes(
                    'Credentials the server asks for, for example {name} with {value}. Stored values are encrypted and never shown again.',
                    {
                        name: <code className="text-foreground">Authorization</code>,
                        value: <code className="text-foreground">{'Bearer <token>'}</code>,
                    },
                )}
            </p>
            {fields.map((row, index) => (
                <div
                    className="flex items-start gap-2"
                    key={row.id}
                >
                    <FormField
                        control={control}
                        name={`headers.${index}.name`}
                        render={({ field }) => (
                            <FormItem className="min-w-0 flex-1">
                                <FormControl>
                                    <Input
                                        {...field}
                                        aria-label={t('Name of header {index}', { index: index + 1 })}
                                        autoComplete="off"
                                        placeholder={t('Authorization')}
                                    />
                                </FormControl>
                                <FormMessage />
                            </FormItem>
                        )}
                    />
                    <FormField
                        control={control}
                        name={`headers.${index}.value`}
                        render={({ field }) => (
                            <FormItem className="min-w-0 flex-[2]">
                                <FormControl>
                                    <Input
                                        {...field}
                                        aria-label={t('Value of header {index}', { index: index + 1 })}
                                        autoComplete="new-password"
                                        placeholder={
                                            storedNames.includes(row.name)
                                                ? t('Stored; type to replace it')
                                                : t('Value')
                                        }
                                        type="password"
                                    />
                                </FormControl>
                                <FormMessage />
                            </FormItem>
                        )}
                    />
                    <Button
                        aria-label={t('Remove header {index}', { index: index + 1 })}
                        onClick={() => remove(index)}
                        size="icon"
                        type="button"
                        variant="ghost"
                    >
                        <Trash2 />
                    </Button>
                </div>
            ))}
            {fields.length < SERVER_HEADERS_LIMIT && (
                <Button
                    className="self-start"
                    onClick={() => append({ name: '', value: '' })}
                    size="sm"
                    type="button"
                    variant="outline"
                >
                    <Plus />
                    {t('Add header')}
                </Button>
            )}
        </fieldset>
    );
}

function McpServerForm({ draft, onClose, onSave, server }: Omit<McpServerFormDialogProps, 'isOpen'>) {
    const [opened] = useState<McpServerDraft>(server ?? draft ?? EMPTY_DRAFT);
    const [stored] = useState(server ?? undefined);
    const schema = useMemo(() => buildMcpServerSchema(stored), [stored]);

    const form = useAppForm<McpServerFormValues>({
        defaultValues: {
            description: opened.description ?? '',
            headers: opened.headerNames.map((name) => ({ name, value: '' })),
            name: opened.name,
            transport: opened.transport,
            url: opened.url,
        },
        schema,
    });

    const handleSubmit = async (values: McpServerFormValues) => {
        try {
            await onSave(toMcpServerInput(values, stored?.enabled ?? true));
            onClose();
        } catch (error) {
            toast.error(t('Failed to save the MCP server'), { description: (error as Error).message });
        }
    };

    return (
        <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-2xl">
            <DialogHeader>
                <DialogTitle>{stored ? t('Edit MCP server') : t('Add MCP server')}</DialogTitle>
                <DialogDescription>
                    {t('DefendIT connects to the server and lists its functions. Agents call only the ones you allow.')}
                </DialogDescription>
            </DialogHeader>
            <Form {...form}>
                <form
                    autoComplete="off"
                    className="flex flex-col gap-4"
                    noValidate
                    onSubmit={form.handleSubmit(handleSubmit)}
                >
                    <FormField
                        control={form.control}
                        name="name"
                        render={({ field }) => (
                            <FormItem>
                                <FormLabel>{t('Name')}</FormLabel>
                                <FormControl>
                                    <Input
                                        {...field}
                                        autoComplete="off"
                                        placeholder="burp"
                                    />
                                </FormControl>
                                <FormDescription>
                                    {tNodes('Goes into the names of the functions, as in {example}.', {
                                        example: <code className="text-foreground">mcp__burp__scan</code>,
                                    })}
                                </FormDescription>
                                <FormMessage />
                            </FormItem>
                        )}
                    />
                    <FormField
                        control={form.control}
                        name="url"
                        render={({ field }) => (
                            <FormItem>
                                <FormLabel>{t('Address')}</FormLabel>
                                <FormControl>
                                    <Input
                                        {...field}
                                        autoComplete="off"
                                        inputMode="url"
                                        placeholder="https://mcp.example.com/mcp"
                                    />
                                </FormControl>
                                <FormMessage />
                            </FormItem>
                        )}
                    />
                    <FormField
                        control={form.control}
                        name="transport"
                        render={({ field }) => (
                            <FormItem>
                                <FormLabel>{t('Transport')}</FormLabel>
                                <Select
                                    onValueChange={field.onChange}
                                    value={field.value}
                                >
                                    <FormControl>
                                        <SelectTrigger>
                                            <SelectValue />
                                        </SelectTrigger>
                                    </FormControl>
                                    <SelectContent>
                                        {[McpTransport.StreamableHttp, McpTransport.Sse].map((transport) => (
                                            <SelectItem
                                                key={transport}
                                                value={transport}
                                            >
                                                {transportLabels[transport]}
                                            </SelectItem>
                                        ))}
                                    </SelectContent>
                                </Select>
                                <FormMessage />
                            </FormItem>
                        )}
                    />
                    <FormField
                        control={form.control}
                        name="description"
                        render={({ field }) => (
                            <FormItem>
                                <FormLabel>{t('Description')}</FormLabel>
                                <FormControl>
                                    <Input
                                        {...field}
                                        autoComplete="off"
                                    />
                                </FormControl>
                                <FormDescription>
                                    {t('Optional. Tells the agents what the server is for.')}
                                </FormDescription>
                                <FormMessage />
                            </FormItem>
                        )}
                    />
                    <HeaderFields
                        control={form.control}
                        storedNames={stored?.headerNames ?? []}
                    />
                    <DialogFooter>
                        <Button
                            onClick={onClose}
                            type="button"
                            variant="outline"
                        >
                            {t('Cancel')}
                        </Button>
                        <FormSubmitButton>{stored ? t('Save server') : t('Add server')}</FormSubmitButton>
                    </DialogFooter>
                </form>
            </Form>
        </DialogContent>
    );
}
