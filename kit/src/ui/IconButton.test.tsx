import { draw } from '../../test/draw';
import { DragHandle, IconButton } from '.';

const onPress = jest.fn();
const controls = [
  ['IconButton', (props: { label: string; id?: string }) => <IconButton icon="edit" onPress={onPress} {...props} />],
  ['DragHandle', (props: { label: string; id?: string }) => <DragHandle onPress={onPress} {...props} />],
] as const;

beforeEach(() => onPress.mockClear());

test.each(controls)('C5 name: %s', async (name, control) => {
  const drawn = await draw(control({ label: 'Move Breakfast' }));

  expect(drawn.semantics(`${name}.fill`)).toMatchObject({ role: 'button', name: 'Move Breakfast', hidden: false });
  expect(drawn.semantics(`${name}.icon`).hidden).toBe(true);
});

test.each(controls.flatMap(([name, control]) => ['', ' '].map((label) => [name, label, control] as const)))(
  'C5 name: %s refuses %j',
  async (name, label, control) => {
    await expect(draw(control({ label }))).rejects.toThrow(`${name} needs a label`);
  },
);

test.each(controls)('C5 press: %s', async (name, control) => {
  const drawn = await draw(control({ label: 'Move Breakfast' }));

  await drawn.press(`${name}.fill`);

  expect(onPress.mock.calls).toEqual([[]]);
});
