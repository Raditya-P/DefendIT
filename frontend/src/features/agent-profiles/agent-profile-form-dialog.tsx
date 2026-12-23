import { useState } from 'react';
import { toast } from 'sonner';

import type { AgentProfileInput } from '@/graphql/types';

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
import { TextareaAutosize } from '@/components/ui/textarea-autosize';
import { AgentProfileModel } from '@/graphql/types';
import { useAppForm } from '@/hooks/use-app-form';
import { t } from '@/lib/i18n';

import type { AgentProfileDraft, AgentProfileFormValues } from './agent-profile-schema';
import type { AgentProfileTool } from './agent-profile-tool-picker';

import { agentProfileSchema, modelLabels, toAgentProfileInput, toFormValues } from './agent-profile-schema';
import { AgentProfileToolPicker } from './agent-profile-tool-picker';

interface AgentProfileFormDialogProps {
    catalogue: AgentProfileTool[];
    /** Values the form starts with. */
    draft: AgentProfileDraft | null;
    /** An existing profile keeps its key. */
    isExisting: boolean;
    isOpen: boolean;
    onClose: () => void;
    onSave: (input: AgentProfileInput) => Promise<unknown>;
}

export function AgentProfileFormDialog({ isOpen, onClose, ...props }: AgentProfileFormDialogProps) {
    return (
        <Dialog
            onOpenChange={(open) => !open && onClose()}
            open={isOpen}
        >
            {isOpen && (
                <AgentProfileForm
                    {...props}
                    onClose={onClose}
                />
            )}
        </Dialog>
    );
}

function AgentProfileForm({
    catalogue,
    draft,
    isExisting,
    onClose,
    onSave,
}: Omit<AgentProfileFormDialogProps, 'isOpen'>) {
    const [defaultValues] = useState(() => toFormValues(draft));
    const form = useAppForm<AgentProfileFormValues>({ defaultValues, schema: agentProfileSchema });

    const handleSubmit = async (values: AgentProfileFormValues) => {
        try {
            await onSave(toAgentProfileInput(values));
            onClose();
        } catch (error) {
            toast.error(t('Failed to save the agent profile'), { description: (error as Error).message });
        }
    };

    return (
        // A click beside the dialog must not throw away a long role.
        <DialogContent
            className="max-h-[90vh] overflow-y-auto sm:max-w-3xl"
            onInteractOutside={(event) => event.preventDefault()}
        >
            <DialogHeader>
                <DialogTitle>{isExisting ? t('Edit agent profile') : t('New agent profile')}</DialogTitle>
                <DialogDescription>
                    {t(
                        'The planner picks a profile for each subtask by its description. Changes apply to subtasks that have not started yet.',
                    )}
                </DialogDescription>
            </DialogHeader>
            <Form {...form}>
                <form
                    autoComplete="off"
                    className="flex flex-col gap-4"
                    noValidate
                    onSubmit={form.handleSubmit(handleSubmit)}
                >
                    <div className="grid gap-4 sm:grid-cols-2">
                        <FormField
                            control={form.control}
                            name="title"
                            render={({ field }) => (
                                <FormItem>
                                    <FormLabel>{t('Title')}</FormLabel>
                                    <FormControl>
                                        <Input {...field} />
                                    </FormControl>
                                    <FormMessage />
                                </FormItem>
                            )}
                        />
                        <FormField
                            control={form.control}
                            name="key"
                            render={({ field }) => (
                                <FormItem>
                                    <FormLabel>{t('Key')}</FormLabel>
                                    <FormControl>
                                        <Input
                                            {...field}
                                            readOnly={isExisting}
                                        />
                                    </FormControl>
                                    <FormDescription>
                                        {isExisting
                                            ? t('The key cannot be changed.')
                                            : t('For example mainframe-testing.')}
                                    </FormDescription>
                                    <FormMessage />
                                </FormItem>
                            )}
                        />
                    </div>
                    <FormField
                        control={form.control}
                        name="description"
                        render={({ field }) => (
                            <FormItem>
                                <FormLabel>{t('Description')}</FormLabel>
                                <FormControl>
                                    <TextareaAutosize
                                        {...field}
                                        maxRows={4}
                                    />
                                </FormControl>
                                <FormDescription>
                                    {t('What the planner reads to decide when to use it.')}
                                </FormDescription>
                                <FormMessage />
                            </FormItem>
                        )}
                    />
                    <FormField
                        control={form.control}
                        name="role"
                        render={({ field }) => (
                            <FormItem>
                                <FormLabel>{t('Role')}</FormLabel>
                                <FormControl>
                                    <TextareaAutosize
                                        {...field}
                                        className="font-mono"
                                        maxRows={16}
                                        minRows={6}
                                    />
                                </FormControl>
                                <FormDescription>
                                    {t(
                                        'The instructions of the agent, in Markdown: what to do first, how to prove a result and when to stop.',
                                    )}
                                </FormDescription>
                                <FormMessage />
                            </FormItem>
                        )}
                    />
                    <div className="grid gap-4 sm:grid-cols-2">
                        <FormField
                            control={form.control}
                            name="model"
                            render={({ field }) => (
                                <FormItem>
                                    <FormLabel>{t('Model settings')}</FormLabel>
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
                                            {Object.values(AgentProfileModel).map((model) => (
                                                <SelectItem
                                                    key={model}
                                                    value={model}
                                                >
                                                    {modelLabels[model]}
                                                </SelectItem>
                                            ))}
                                        </SelectContent>
                                    </Select>
                                    <FormDescription>
                                        {t('Uses the model your provider has for that agent.')}
                                    </FormDescription>
                                    <FormMessage />
                                </FormItem>
                            )}
                        />
                        <FormField
                            control={form.control}
                            name="maxToolCalls"
                            render={({ field }) => (
                                <FormItem>
                                    <FormLabel>{t('Maximum tool calls')}</FormLabel>
                                    <FormControl>
                                        <Input
                                            {...field}
                                            inputMode="numeric"
                                        />
                                    </FormControl>
                                    <FormDescription>
                                        {t('Optional. Can only lower the limit of the server.')}
                                    </FormDescription>
                                    <FormMessage />
                                </FormItem>
                            )}
                        />
                    </div>
                    <FormField
                        control={form.control}
                        name="tools"
                        render={({ field }) => (
                            <FormItem>
                                <FormLabel asChild>
                                    <span>{t('Tools')}</span>
                                </FormLabel>
                                <AgentProfileToolPicker
                                    catalogue={catalogue}
                                    onChange={field.onChange}
                                    value={field.value}
                                />
                                <FormDescription>
                                    {t(
                                        'Finishing the subtask is always possible; asking you follows the server setting.',
                                    )}
                                </FormDescription>
                                <FormMessage />
                            </FormItem>
                        )}
                    />
                    <FormField
                        control={form.control}
                        name="subagents"
                        render={({ field }) => (
                            <FormItem>
                                <FormLabel>{t('Sub-agents')}</FormLabel>
                                <FormControl>
                                    <Input
                                        {...field}
                                        placeholder={t('recon, web-application')}
                                    />
                                </FormControl>
                                <FormDescription>
                                    {t(
                                        'Keys of the profiles its sub-agents can run with, when it has the run_subagents tool. Leave empty to allow every profile that is switched on.',
                                    )}
                                </FormDescription>
                                <FormMessage />
                            </FormItem>
                        )}
                    />
                    <DialogFooter>
                        <Button
                            onClick={onClose}
                            type="button"
                            variant="outline"
                        >
                            {t('Cancel')}
                        </Button>
                        <FormSubmitButton>{isExisting ? t('Save profile') : t('Add profile')}</FormSubmitButton>
                    </DialogFooter>
                </form>
            </Form>
        </DialogContent>
    );
}
