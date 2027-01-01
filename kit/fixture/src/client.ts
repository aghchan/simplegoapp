import { createClient } from '@simplegoapp/kit';

import type { paths } from './api/schema';

export const client = createClient<paths>({ serverUrl: process.env.EXPO_PUBLIC_API_URL ?? '' });
