import { drawClient, links } from '../../test/client';
import { holdClock, pass } from '../../test/clock';
import { check, leave, one, refused, signIn } from '../../test/person';
import { fakeServer } from '../../test/server';
import { unwrap, useFailure, useMutation } from '../client';
import { Button, Screen } from '../ui';
import { SignInRoute } from '.';

beforeEach(holdClock);

const signInFirst = 'Sign in to do this.';

/** a phone that shows the last person's saved data, signed out, on a screen with one action */
async function drawSignedOut() {
  const server = fakeServer();
  await leave(one);
  const seen: { error?: unknown }[] = [];
  const index = () => {
    const fail = useFailure();
    const { mutate } = useMutation({
      mutationFn: async () => unwrap(await drawn.client.api.POST('/trips', {})),
      onError: (error) => {
        seen.push({ error });
        fail(error, "Couldn't save the trip.", { label: 'Try again', onPress: () => {} });
      },
    });

    return <Screen title="Trips"><Button label="Save" onPress={() => mutate()} /></Screen>;
  };
  const drawn = await drawClient({ routes: { index, signin: SignInRoute }, links });
  await pass(0);
  const save = async (): Promise<void> => {
    await drawn.press('Button.fill');
    await pass(0);
  };

  return { ...drawn, server, seen, save };
}

describe('a write, signed out with saved data', () => {
  test('nothing is sent, and a toast says to sign in', async () => {
    const drawn = await drawSignedOut();
    expect(drawn.client.auth.getState()).toEqual({ status: 'signedOut', saved: true });

    await drawn.save();

    expect(drawn.seen).toEqual([{ error: expect.objectContaining({ name: 'ApiError', kind: 'ended' }) }]);
    expect(drawn.server.calls()).toEqual([]);
    expect(drawn.text('Toast.message')).toBe(signInFirst);
    expect(drawn.count('Toast.icon')).toBe(1);
    // the screen's own "Try again" would be refused again
    expect(drawn.count('LinkButton.label')).toBe(0);
  });

  test('the toast leaves as the person signs in', async () => {
    const drawn = await drawSignedOut();
    await drawn.save();
    drawn.server.on(check, { status: 200, body: one });

    await signIn(drawn.server, drawn.client);
    await pass(200);

    expect(drawn.client.auth.getState()).toMatchObject({ status: 'signedIn' });
    expect(drawn.count('Toast.message')).toBe(0);
  });

  test('after a 401 ended the session too, and never for the request that got it', async () => {
    const server = fakeServer();
    server.on(check, { status: 200, body: one });
    await leave();
    const index = () => {
      const fail = useFailure();
      const { mutate } = useMutation({
        mutationFn: async () => unwrap(await drawn.client.api.POST('/trips', {})),
        onError: (error) => void fail(error, "Couldn't save the trip."),
      });

      return <Screen title="Trips"><Button label="Save" onPress={() => mutate()} /></Screen>;
    };
    const drawn = await drawClient({ routes: { index } });
    await pass(0);
    server.on('POST /v1/trips', refused);

    await drawn.press('Button.fill');
    await pass(0);
    await pass(200);
    expect(drawn.client.auth.getState()).toEqual({ status: 'signedOut', saved: true, ended: true });
    expect(drawn.count('Toast.message')).toBe(0);

    await drawn.press('Button.fill');
    await pass(0);
    expect(drawn.text('Toast.message')).toBe(signInFirst);
    expect(server.calls('POST /v1/trips')).toHaveLength(1);
  });
});
