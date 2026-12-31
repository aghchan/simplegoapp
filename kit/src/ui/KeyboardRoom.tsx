import { useCallback, useEffect, useRef, useState, type ComponentRef, type JSX, type ReactNode } from 'react';
import { Keyboard, View } from 'react-native';

/**
 * Holds a list that ends at the iOS keyboard while it is open. React Native's KeyboardAvoidingView reckons from its
 * parent's top, and so comes short by the height of a Header above it; this one asks where it is in the window.
 */
export function KeyboardRoom({ children }: { children: ReactNode }): JSX.Element {
  const ref = useRef<ComponentRef<typeof View>>(null);
  /** the keyboard's top edge in the window; 0 while it is closed, and when iOS does not say */
  const edge = useRef(0);
  const [room, setRoom] = useState(0);

  const measure = useCallback(() => {
    if (edge.current === 0) return setRoom(0);

    ref.current?.measureInWindow((_x, y, _width, height) => {
      // the keyboard may have gone before the answer came
      setRoom(edge.current === 0 ? 0 : Math.max(0, y + height - edge.current));
    });
  }, []);

  useEffect(() => {
    const move = (to: number) => {
      edge.current = to;
      measure();
    };
    const listeners = [
      Keyboard.addListener('keyboardWillShow', ({ endCoordinates }) => move(endCoordinates.screenY)),
      Keyboard.addListener('keyboardWillHide', () => move(0)),
    ];

    return () => listeners.forEach((listener) => listener.remove());
  }, [measure]);

  return (
    <View ref={ref} testID="Screen.room" onLayout={measure} style={{ flex: 1, paddingBottom: room }}>
      {children}
    </View>
  );
}
