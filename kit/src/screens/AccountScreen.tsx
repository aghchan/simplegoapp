import { useEffect, useRef, useState, type JSX } from 'react';
import { Platform } from 'react-native';

import { useAuth, useConnection, useFailure } from '../client';
import { Banner, Button, ConfirmDialog, Screen, Stack, Text } from '../ui';
import { useOpenSignIn } from './openSignIn';
import { useWaited, wakingLine, wakingRest, wakingWord } from './waking';

type Way = 'signOut' | 'signOutEverywhere';

const isPhone = Platform.OS !== 'web';
const removal = 'What this app saved on this phone will be removed.';
const everywhere = 'Every browser and phone signed in to this account will be signed out.';
const ways: Record<Way, { label: string; question: string }> = {
  signOut: { label: 'Sign out', question: removal },
  signOutEverywhere: { label: 'Sign out everywhere', question: isPhone ? `${everywhere} ${removal}` : everywhere },
};
const busyLabel = 'Signing out…';
const failure = "Couldn't sign out. Try again.";

/** Who is signed in, and the ways out; on a phone that still shows the last person's data, the way back in or to clear it. */
export function AccountScreen(): JSX.Element {
  const state = useAuth();

  return <Screen title="Account">{state.status === 'signedIn' ? <SignedIn email={state.email} /> : <SignedOut />}</Screen>;
}

function SignedIn({ email }: { email: string }): JSX.Element {
  const auth = useAuth();
  const { online } = useConnection();
  const fail = useFailure();
  /** the way out whose dialog is open */
  const [asked, setAsked] = useState<Way>();
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState(false);
  const removeToast = useRef<() => void>(undefined);
  const waited = useWaited(busy);
  // the browser's Back can take the screen away while its dialog waits
  const hasDialog = useRef(false);
  useEffect(() => {
    hasDialog.current = asked !== undefined;

    return () => {
      hasDialog.current = false;
    };
  }, [asked]);
  const { label, question } = ways[asked ?? 'signOut'];
  const runsBare = busy && asked === undefined;

  const ask = (way: Way): void => {
    removeToast.current?.();
    setFailed(false);
    setAsked(way);
  };
  const leave = async (way: Way): Promise<void> => {
    removeToast.current?.();
    setBusy(true);
    try {
      await auth[way]();
    } catch (error) {
      if (hasDialog.current) setFailed(true);
      else removeToast.current = fail(error, failure);
    }
    setBusy(false);
  };

  return (
    <>
      <Text>{email ? `Signed in as ${email}` : 'Signed in'}</Text>
      <Stack>
        <WayOut
          way="signOut"
          online={online}
          busy={runsBare}
          // on the web nothing is lost, so nothing is asked
          onPress={() => (isPhone ? ask('signOut') : void leave('signOut'))}
        />
        <WayOut way="signOutEverywhere" online={online} waits={runsBare} onPress={() => ask('signOutEverywhere')} />
      </Stack>
      {runsBare && waited && <Banner word={wakingWord} message={wakingRest} />}
      <ConfirmDialog
        open={asked !== undefined}
        title={`${label}?`}
        message={waited ? wakingLine : question}
        confirmLabel={label}
        danger
        error={failed ? failure : undefined}
        onConfirm={() => asked && void leave(asked)}
        onCancel={() => setAsked(undefined)}
        busy={busy}
        busyLabel={busyLabel}
      />
    </>
  );
}

/** `busy`: this way out is under way. `waits`: the other one is. */
type WayOutProps = { way: Way; online: boolean; busy?: boolean; waits?: boolean; onPress: () => void };

function WayOut({ way, online, busy = false, waits = false, onPress }: WayOutProps): JSX.Element {
  const { label } = ways[way];
  if (busy) return <Button label={label} onPress={onPress} busy busyLabel={busyLabel} />;
  if (waits) return <Button label={label} onPress={onPress} disabled disabledReason={busyLabel} />;
  if (!online) return <Button label={label} onPress={onPress} disabled disabledReason="Signing out needs a connection." />;

  return <Button label={label} onPress={onPress} />;
}

function SignedOut(): JSX.Element {
  const { signOut } = useAuth();
  const openSignIn = useOpenSignIn();
  const [asked, setAsked] = useState(false);
  const label = 'Remove saved data';

  return (
    <>
      <Text>Signed out</Text>
      <Stack>
        <Button label="Sign in" variant="primary" onPress={openSignIn} />
        <Button label={label} onPress={() => setAsked(true)} />
      </Stack>
      <ConfirmDialog
        open={asked}
        title={`${label}?`}
        message="You'll need a connection to see it again."
        confirmLabel={label}
        danger
        onConfirm={() => {
          // nothing is sent, so nothing is waited for; when storage refuses, the data and this screen stay
          setAsked(false);
          void signOut();
        }}
        onCancel={() => setAsked(false)}
      />
    </>
  );
}
