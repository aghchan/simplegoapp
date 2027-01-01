import { createClient } from '@simplegoapp/kit';

import type { paths } from './api/schema';
import { hasServer } from './server';

/** Undefined in the build with no server, where no screen that reads it is mounted: a phone's `createClient` throws on an empty origin. */
export const client = hasServer ? createClient<paths>({ serverUrl: process.env.EXPO_PUBLIC_API_URL ?? '' }) : undefined;
