import { AccessibilityInfo } from 'react-native';

import type { Announcer } from './context';

const announcer: Announcer = {
  announce: (text) => {
    AccessibilityInfo.announceForAccessibility(text);

    // what was spoken stays nowhere, so there is nothing to withdraw
    return () => {};
  },
  regions: null,
};

export const useAnnouncer = (): Announcer => announcer;
