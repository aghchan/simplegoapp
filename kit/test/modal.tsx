import { useEffect, type ComponentType, type JSX } from 'react';
import type { ModalProps } from 'react-native';

const { default: Preset } = jest.requireActual<{ default: ComponentType<ModalProps> }>('@react-native/jest-preset/jest/mocks/Modal');

/** the preset's Modal, which also reports, as iOS does, that it has been dismissed once `visible` is false */
export default function Modal(props: ModalProps): JSX.Element {
  const { visible, onDismiss } = props;
  useEffect(() => {
    if (visible === false) onDismiss?.();
  }, [visible, onDismiss]);

  return <Preset {...props} />;
}
