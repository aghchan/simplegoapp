import type { ErrorBoundaryProps } from 'expo-router';
import type { ComponentType } from 'react';

/** what a route file exports: the component alone, or the whole module */
export type Route = ComponentType | {
  default: ComponentType;
  ErrorBoundary?: ComponentType<ErrorBoundaryProps>;
  unstable_settings?: { screenErrorBoundary: ComponentType<ErrorBoundaryProps> };
};
