import { deleteItemAsync, getItem, setItemAsync, WHEN_UNLOCKED_THIS_DEVICE_ONLY } from 'expo-secure-store';

/** Whose phone this is, and while they are signed in the token of their session. */
export type Item = { token?: string; subject: string; email: string };

const name = 'sga.session';

const isItem = (value: unknown): value is Item => {
  const { token, subject, email } = (value ?? {}) as Partial<Item>;

  return typeof subject === 'string' && typeof email === 'string' && ['string', 'undefined'].includes(typeof token);
};

const took = (change: Promise<void>): Promise<boolean> => change.then(() => true, () => false);

/** The kit's one item in the phone's keychain. Nothing here throws: what the keychain refuses is told by the answer. */
export const keychain = {
  /** nothing, too, when the read throws or what is there is not an item */
  read: (): Item | undefined => {
    try {
      const item: unknown = JSON.parse(getItem(name) ?? 'null');

      return isItem(item) ? item : undefined;
    } catch {
      return undefined;
    }
  },
  write: (item: Item): Promise<boolean> =>
    took(setItemAsync(name, JSON.stringify(item), { keychainAccessible: WHEN_UNLOCKED_THIS_DEVICE_ONLY })),
  remove: (): Promise<boolean> => took(deleteItemAsync(name)),
};
