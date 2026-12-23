import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { BrandingForm } from './branding-form';

const update = vi.hoisted(() => vi.fn());

vi.mock('@apollo/client/react', () => ({ useMutation: () => [update] }));

const branding = { accent: '', company: 'Example', footer: '', logo: null };

beforeEach(() => {
    vi.clearAllMocks();
    update.mockResolvedValue({});
});

describe('BrandingForm', () => {
    it('saves the logo with the rest of the branding', async () => {
        const user = userEvent.setup({ delay: null });
        render(<BrandingForm branding={branding} />);

        await user.upload(
            screen.getByLabelText('Logo file'),
            new File([new Uint8Array(3)], 'logo.png', { type: 'image/png' }),
        );
        expect(await screen.findByRole('img', { name: 'Report logo' })).toHaveAttribute(
            'src',
            'data:image/png;base64,AAAA',
        );
        await user.type(screen.getByRole('textbox', { name: 'Accent color' }), '#0F766E');
        await user.type(screen.getByRole('textbox', { name: 'Footer' }), 'Confidential');
        await user.click(screen.getByRole('button', { name: 'Save branding' }));

        await waitFor(() =>
            expect(update).toHaveBeenCalledExactlyOnceWith({
                variables: {
                    input: {
                        accent: '#0F766E',
                        company: 'Example',
                        footer: 'Confidential',
                        logo: 'data:image/png;base64,AAAA',
                    },
                },
            }),
        );
    });

    it('removes the logo', async () => {
        const user = userEvent.setup({ delay: null });
        render(<BrandingForm branding={{ ...branding, logo: 'data:image/png;base64,AAAA' }} />);

        await user.click(screen.getByRole('button', { name: 'Remove logo' }));
        await user.click(screen.getByRole('button', { name: 'Save branding' }));

        await waitFor(() => expect(update.mock.lastCall?.[0].variables.input.logo).toBeNull());
    });

    it('refuses an accent that is not a color', async () => {
        const user = userEvent.setup({ delay: null });
        render(<BrandingForm branding={branding} />);

        await user.type(screen.getByRole('textbox', { name: 'Accent color' }), 'teal');
        await user.click(screen.getByRole('button', { name: 'Save branding' }));

        expect(await screen.findByText('Use a color like #CE1126')).toBeInTheDocument();
        expect(update).not.toHaveBeenCalled();
    });
});
