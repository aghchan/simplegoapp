import { openTabs, type TabMessage } from './tabs';

const messages: TabMessage[] = [{ subject: 'user_1' }, { ended: 'signout' }, { ended: 'expired' }];

test.each(messages)('K7 the other tabs hear %j, and the one that sent it does not', (message) => {
  const [first, second, third] = [jest.fn(), jest.fn(), jest.fn()];
  const [tabs] = [first, second, third].map(openTabs);

  tabs.tell(message);

  expect(first).not.toHaveBeenCalled();
  expect(second.mock.calls).toEqual([[message]]);
  expect(third.mock.calls).toEqual([[message]]);
});

test('K7 a closed tab hears nothing', () => {
  const heard = jest.fn();
  openTabs(heard).close();

  openTabs(() => {}).tell({ subject: 'user_1' });

  expect(heard).not.toHaveBeenCalled();
});

test.each([null, 'x', {}, { subject: 1 }, { ended: 'x' }])('K7 another shape: %j', (message) => {
  const heard = jest.fn();
  openTabs(heard);

  new BroadcastChannel('sga.session').postMessage(message);

  expect(heard).not.toHaveBeenCalled();
});
