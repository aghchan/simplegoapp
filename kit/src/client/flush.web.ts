import { flushSync } from 'react-dom';

/** What `change` changes is on screen when this returns. React draws it later otherwise, and the browser may freeze the page first. */
export const drawNow = (change: () => void): void => flushSync(change);
