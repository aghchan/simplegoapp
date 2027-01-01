type Current = { id: object; token?: string; signal: AbortSignal };

/** Which requests belong to whom. */
export type Session = {
  /** from now on requests belong to a new session; those already sent go on, as the earlier one's */
  begin(token?: string): void;
  /** its token goes, and what it has in flight rejects with `ended` */
  end(): void;
  current(): Current;
  /** the handler is called, once a session, when a request of the current one gets a `401` */
  onRefused(handler: () => void): void;
  /** a request of the session with this id got a `401`; an earlier session's changes nothing */
  refuse(id: object): void;
};

export function createSession(): Session {
  const open = (token?: string) => ({ id: {}, token, controller: new AbortController(), refused: false });
  let current = open();
  let handler = () => {};

  return {
    begin: (token) => {
      current = open(token);
    },
    end: () => {
      const { controller } = current;
      // the next one first: what an abort sets off already belongs to it
      current = open();
      controller.abort();
    },
    current: () => ({ id: current.id, token: current.token, signal: current.controller.signal }),
    onRefused: (next) => {
      handler = next;
    },
    refuse: (id) => {
      if (id !== current.id || current.refused) return;
      current.refused = true;
      handler();
    },
  };
}
