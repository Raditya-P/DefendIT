import { t } from '@/lib/i18n';

import { LOGO_BYTES_LIMIT, LOGO_TYPES } from './report-limits';

/** Reads an image as the data URL the branding is stored as. Rejects with a message for the user. */
export const readLogoFile = async (file: File): Promise<string> => {
    if (!LOGO_TYPES.includes(file.type)) {
        throw new Error(t('The logo must be a PNG or JPEG image'));
    }

    if (file.size > LOGO_BYTES_LIMIT) {
        throw new Error(t('The logo must not exceed {limit} KB', { limit: LOGO_BYTES_LIMIT / 1024 }));
    }

    return new Promise((resolve, reject) => {
        const reader = new FileReader();

        reader.addEventListener('load', () => resolve(String(reader.result)));
        reader.addEventListener('error', () => reject(new Error('The file could not be read')));
        reader.readAsDataURL(file);
    });
};
