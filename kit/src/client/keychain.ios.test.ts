import { chain, secureStore } from '../../test/phone';
import { keychain } from './keychain';

const item = { token: 'first', subject: 'user_1', email: 'one@a.example' };

describe('K8 the item', () => {
  test('what is written is read, and stays on this phone', async () => {
    const write = jest.spyOn(secureStore, 'setItemAsync');

    expect(await keychain.write(item)).toBe(true);

    expect(write.mock.calls).toEqual([
      ['sga.session', expect.any(String), { keychainAccessible: secureStore.WHEN_UNLOCKED_THIS_DEVICE_ONLY }],
    ]);
    expect(JSON.parse(chain.item()!)).toEqual(item);
    expect(keychain.read()).toEqual(item);
  });

  test('without a token', async () => {
    const { token, ...rest } = item;
    await keychain.write(item);

    expect(await keychain.write(rest)).toBe(true);

    expect(chain.item()).not.toContain(token);
    expect(keychain.read()).toEqual(rest);
  });

  test('none', () => expect(keychain.read()).toBeUndefined());

  test('removed', async () => {
    await keychain.write(item);

    expect(await keychain.remove()).toBe(true);

    expect(chain.item()).toBeNull();
  });

  test('a read that throws', async () => {
    await keychain.write(item);
    chain.refuse('read');

    expect(keychain.read()).toBeUndefined();

    chain.refuse(undefined);
    expect(keychain.read()).toEqual(item);
  });

  test.each(['{', 'null', '{"subject":1}', '{"subject":"user_1"}', '{"subject":"user_1","email":"a","token":1}'])(
    '%s is not one, and stays',
    async (text) => {
      await secureStore.setItemAsync('sga.session', text);

      expect(keychain.read()).toBeUndefined();
      expect(chain.item()).toBe(text);
    },
  );

  test('a write and a removal that the keychain refuses', async () => {
    await keychain.write(item);

    chain.refuse('write');
    expect(await keychain.write({ ...item, token: 'second' })).toBe(false);
    chain.refuse('delete');
    expect(await keychain.remove()).toBe(false);

    expect(JSON.parse(chain.item()!)).toEqual(item);
  });
});
