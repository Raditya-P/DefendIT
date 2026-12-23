import { useMutation } from '@apollo/client/react';
import { ImageUp, Trash2 } from 'lucide-react';
import { useRef } from 'react';
import { toast } from 'sonner';
import { z } from 'zod';

import type { ReportBrandingFragmentFragment } from '@/graphql/types';

import { Button } from '@/components/ui/button';
import { Form, FormControl, FormDescription, FormField, FormItem, FormLabel, FormMessage } from '@/components/ui/form';
import { FormSubmitButton } from '@/components/ui/form-submit-button';
import { Input } from '@/components/ui/input';
import { ReportBrandingDocument, UpdateReportBrandingDocument } from '@/graphql/types';
import { useAppForm } from '@/hooks/use-app-form';
import { t } from '@/lib/i18n';

import { readLogoFile } from './logo-file';
import { BRANDING_LINE_LIMIT, LOGO_TYPES } from './report-limits';

const DEFAULT_ACCENT = '#CE1126';

const line = (name: string) =>
    z
        .string()
        .trim()
        .max(BRANDING_LINE_LIMIT, {
            message: t('{name} must not exceed {limit} characters', { limit: BRANDING_LINE_LIMIT, name }),
        });

const brandingFormSchema = z.object({
    accent: z
        .string()
        .trim()
        .regex(/^(#[\da-f]{6})?$/i, { message: t('Use a color like #CE1126') }),
    company: line(t('Company')),
    footer: line(t('Footer')),
    logo: z.string().nullable(),
});

type BrandingFormValues = z.infer<typeof brandingFormSchema>;

export function BrandingForm({ branding }: { branding: ReportBrandingFragmentFragment }) {
    const [updateBranding] = useMutation(UpdateReportBrandingDocument, {
        update: (cache, { data }) => {
            if (data) {
                cache.writeQuery({
                    data: { reportBranding: data.updateReportBranding },
                    query: ReportBrandingDocument,
                });
            }
        },
    });
    const logoInputRef = useRef<HTMLInputElement>(null);

    const form = useAppForm<BrandingFormValues>({
        defaultValues: {
            accent: branding.accent,
            company: branding.company,
            footer: branding.footer,
            logo: branding.logo ?? null,
        },
        schema: brandingFormSchema,
    });
    const logo = form.watch('logo');

    const handleLogoChange = async (event: React.ChangeEvent<HTMLInputElement>) => {
        const input = event.target;
        const file = input.files?.[0];

        if (!file) {
            return;
        }

        try {
            form.setValue('logo', await readLogoFile(file), { shouldDirty: true });
        } catch (error) {
            toast.error(t('Logo not added'), { description: (error as Error).message });
        } finally {
            // The same file chosen again after a removal must raise another change event.
            input.value = '';
        }
    };

    const handleSubmit = async (values: BrandingFormValues) => {
        try {
            await updateBranding({ variables: { input: values } });
            form.reset(values);
            toast.success(t('Branding saved'));
        } catch (error) {
            toast.error(t('Failed to save the branding'), { description: (error as Error).message });
        }
    };

    return (
        <Form {...form}>
            <form
                className="flex flex-col gap-6"
                noValidate
                onSubmit={form.handleSubmit(handleSubmit)}
            >
                <FormField
                    control={form.control}
                    name="company"
                    render={({ field }) => (
                        <FormItem>
                            <FormLabel>{t('Company')}</FormLabel>
                            <FormControl>
                                <Input
                                    {...field}
                                    autoComplete="organization"
                                />
                            </FormControl>
                            <FormDescription>{t('Shown as the author of the report.')}</FormDescription>
                            <FormMessage />
                        </FormItem>
                    )}
                />

                <div className="flex flex-col gap-2">
                    <span className="text-sm font-medium">{t('Logo')}</span>
                    {logo && (
                        <img
                            alt={t('Report logo')}
                            className="max-h-16 max-w-60 self-start rounded border bg-white object-contain p-2"
                            src={logo}
                        />
                    )}
                    <div className="flex flex-wrap gap-2">
                        <Button
                            onClick={() => logoInputRef.current?.click()}
                            size="sm"
                            type="button"
                            variant="outline"
                        >
                            <ImageUp />
                            {logo ? t('Replace logo') : t('Add logo')}
                        </Button>
                        {logo && (
                            <Button
                                onClick={() => form.setValue('logo', null, { shouldDirty: true })}
                                size="sm"
                                type="button"
                                variant="ghost"
                            >
                                <Trash2 />
                                {t('Remove logo')}
                            </Button>
                        )}
                    </div>
                    <input
                        accept={LOGO_TYPES.join(',')}
                        aria-label={t('Logo file')}
                        className="hidden"
                        onChange={handleLogoChange}
                        ref={logoInputRef}
                        type="file"
                    />
                    <p className="text-muted-foreground text-sm">{t('PNG or JPEG, up to 512 KB.')}</p>
                </div>

                <FormField
                    control={form.control}
                    name="accent"
                    render={({ field }) => (
                        <FormItem>
                            <FormLabel>{t('Accent color')}</FormLabel>
                            <div className="flex items-center gap-2">
                                <input
                                    aria-label={t('Pick the accent color')}
                                    className="border-input size-9 shrink-0 cursor-pointer rounded-md border bg-transparent p-1"
                                    onChange={(event) => field.onChange(event.target.value.toUpperCase())}
                                    type="color"
                                    value={/^#[\da-f]{6}$/i.test(field.value) ? field.value : DEFAULT_ACCENT}
                                />
                                <FormControl>
                                    <Input
                                        {...field}
                                        autoComplete="off"
                                        className="max-w-40"
                                        placeholder={DEFAULT_ACCENT}
                                    />
                                </FormControl>
                            </div>
                            <FormDescription>{t('Used for the headings of PDF and Word documents.')}</FormDescription>
                            <FormMessage />
                        </FormItem>
                    )}
                />

                <FormField
                    control={form.control}
                    name="footer"
                    render={({ field }) => (
                        <FormItem>
                            <FormLabel>{t('Footer')}</FormLabel>
                            <FormControl>
                                <Input
                                    {...field}
                                    autoComplete="off"
                                    placeholder={t('Confidential')}
                                />
                            </FormControl>
                            <FormDescription>{t('Printed at the bottom of every page.')}</FormDescription>
                            <FormMessage />
                        </FormItem>
                    )}
                />

                <div className="flex justify-end">
                    <FormSubmitButton>{t('Save branding')}</FormSubmitButton>
                </div>
            </form>
        </Form>
    );
}
