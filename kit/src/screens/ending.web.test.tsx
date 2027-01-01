import { act } from 'react';

import { listen } from '../../test/browser';
import { pass } from '../../test/clock';
import { drawData, look, startDay, trips } from '../../test/data';
import { two } from '../../test/person';
import type { Answer } from '../../test/server';
import { unwrap, useFailure, useMutation } from '../client';
import { useClient } from '../client/context';
import { page } from '../client/page';
import { Button, Screen } from '../ui';

beforeEach(startDay);
afterEach(() => jest.restoreAllMocks());

const done: Answer = { status: 204 };
const tell = (message: object) => act(async () => new BroadcastChannel('sga.session').postMessage(message));

type Drawn = Awaited<ReturnType<typeof drawData>>;

/** every way a session ends on the web, and the screen that covers the person's own from then on */
const endings: [string, (drawn: Drawn) => Promise<void>, string][] = [
  ['Sign out', async ({ server, client }) => {
    server.on('POST /auth/signout', done);
    await act(async () => client.auth.signOut());
  }, 'Sign in'],
  ['Sign out everywhere', async ({ server, client }) => {
    server.on('POST /auth/signout-all', done);
    await act(async () => client.auth.signOutEverywhere());
  }, 'Sign in'],
  ['a sign-out in another tab', () => tell({ ended: 'signout' }), 'Sign in'],
  ['another person, who signed in in another tab', () => tell({ subject: two.subject }), 'Opening'],
];

/** a list that is still loading, and under it a write */
function Route() {
  const { api } = useClient('Save').client;
  const fail = useFailure();
  const { mutate } = useMutation({
    mutationFn: async () => unwrap(await api.POST('/trips', {})),
    onError: (error) => void fail(error, "Couldn't save the trip."),
  });
  const List = trips();

  return <Screen title="Trips"><List /><Button label="Save" onPress={() => mutate()} /></Screen>;
}

test.each(endings)('K7 the web has no wait at the end of a session: %s', async (_, end, title) => {
  jest.spyOn(page, 'replace').mockImplementation(() => {});
  const drawn = await drawData({ answer: 'never', route: Route });
  drawn.server.on('POST /v1/trips', 'never');
  expect(look(drawn)).toEqual(['LoadingState: Loading trips…', '[Save]']);
  // a write and a read are both on their way as the session ends
  await drawn.press('Button.fill');
  const heard = [listen('status'), listen('alert')];

  await end(drawn);

  // with no timer passed: the person's screens are gone in the step that ended the session
  const covered = [[1, title], 0, 0, 0];
  const seen = () => [
    [drawn.count('Screen.title'), drawn.text('Screen.title')],
    drawn.count('ErrorState.message'), drawn.count('Toast.message'), drawn.count('Button.label') - (title === 'Sign in' ? 1 : 0),
  ];
  expect(seen()).toEqual(covered);
  await pass(0);
  await pass(200);
  expect(seen()).toEqual(covered);
  expect(heard.flat().filter((text) => /Couldn't|Sign in to/.test(text))).toEqual([]);
  expect(drawn.server.calls('POST /v1/trips')).toHaveLength(1);
});
