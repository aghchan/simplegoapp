import { act, fireEvent } from '@testing-library/react-native';
import { Link, router, Stack, useFocusEffect } from 'expo-router';
import { renderRouter, screen } from 'expo-router/testing-library';
import { useCallback } from 'react';
import { Text } from 'react-native';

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

  await renderRouter({ _layout: () => <Stack screenOptions={{ headerShown: false }} />, index: A, 'b/index': B }, { initialUrl: '/' });
  await act(async () => {
    router.push('/b');
  });
  await fireEvent.press(screen.getByTestId('home'));

  expect(focused).toEqual(['A', 'B', 'A']);
  expect(router.canGoBack()).toBe(false);
});
