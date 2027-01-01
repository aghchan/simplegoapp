/** One value, and who wants to know when it changes. It is the shape `useSyncExternalStore` takes. */
export type Store<T> = { get(): T; set(next: T): void; subscribe(listener: () => void): () => void };

export function createStore<T>(first: T): Store<T> {
  let value = first;
  const listeners = new Set<() => void>();

  return {
    get: () => value,
    set: (next) => {
      if (Object.is(value, next)) return;
      value = next;
      listeners.forEach((listener) => {
        try {
          listener();
        } catch (error) {
          // an app's listener may not stop the others or the step that changed the value; its error is still reported
          setTimeout(() => {
            throw error;
          });
        }
      });
    },
    subscribe: (listener) => {
      listeners.add(listener);

      return () => void listeners.delete(listener);
    },
  };
}
