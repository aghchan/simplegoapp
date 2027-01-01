import * as kit from '..';

test('the client is part of the package, and the kit\'s own parts of it are not', () => {
  const names = Object.keys(kit);

  expect(names).toEqual(expect.arrayContaining([
    'createClient', 'unwrap', 'ApiError', 'RETURN_ADDRESS', 'useQuery', 'useInfiniteQuery', 'useMutation', 'useQueryClient',
    'useAuth', 'useConnection', 'useFailure', 'AppRoot', 'ScreenError', 'RootError',
    'SignInRoute', 'AccountScreen', 'WebOnlyScreen', 'NotFoundScreen', 'DataView',
  ]));
  ['internalsOf', 'keepInternals', 'createSend', 'createAuth', 'useClient', 'useStore', 'SignIn', 'useWaited'].forEach((name) => expect(names).not.toContain(name));
  expect(kit.RETURN_ADDRESS).toBe('exp://app.invalid/auth');
});
