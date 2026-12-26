import { act, fireEvent, screen } from '@testing-library/react';
import { Link, router, Stack, useFocusEffect } from 'expo-router';
import { useCallback } from 'react';
import { Text } from 'react-native';

import { renderApp } from '../../test/router.web';

test('focus effects run on each screen, and dismissTo goes back', async () => {
  const focused: string[] = [];
  const useFocused = (name: string) => useFocusEffect(useCallback(() => {
    focused.push(name);
  }, [name]));
  const A = () => {
    useFocused('A');

    return <Text>A</Text>;
  };
  const B = () => {
    useFocused('B');

    return <Link href="/" dismissTo testID="home">Home</Link>;
  };

  await renderApp({ _layout: () => <Stack screenOptions={{ headerShown: false }} />, index: A, 'b/index': B }, '/');
  await act(async () => {
    router.push('/b');
  });
  await act(async () => {
    fireEvent.click(screen.getByTestId('home'));
  });

  expect(focused).toEqual(['A', 'B', 'A']);
  expect(router.canGoBack()).toBe(false);
});
