import type { JSX } from 'react';

import { useAuth } from '../client';
import { Button, Screen } from '../ui';

export function SignIn(): JSX.Element {
  const { signIn } = useAuth();

  return (
    <Screen title="Sign in">
      <Button label="Continue with Google" variant="primary" onPress={() => void signIn()} />
    </Screen>
  );
}
