import { drawScreen } from '../../test/app';
import { setDevice } from '../../test/device';
import { draw } from '../../test/draw';
import { type SizeRow, sizeRows as rows } from '../../test/sizes';
import { tokens, UIProvider } from '.';

const { size, space, type, weight } = tokens.light;
const drawRow = ({ element, needs }: SizeRow) => {
  if (needs === 'wide') setDevice({ width: 1280 });

  return needs === 'router' ? drawScreen(element) : draw(<UIProvider appName="App">{element}</UIProvider>);
};
const unset = [undefined, 0, 'none', 'auto', 'normal'];

test.each(rows.filter(({ target }) => target))('C18 targets: $name', async (row) => {
  const drawn = await drawRow(row);
  const { part, square } = row.target!;

  expect(drawn.style(part, 'minHeight')).toBe(size.target);
  if (square) expect(drawn.style(part, 'minWidth')).toBe(size.target);
});

test.each(rows.filter(({ text }) => text))('C18 type sizes: $name', async (row) => {
  const drawn = await drawRow(row);

  for (const [part, [of, strength]] of Object.entries(row.text!)) {
    expect([part, ...['fontSize', 'lineHeight', 'fontWeight'].map((name) => drawn.style(part, name))])
      .toEqual([part, type[of].fontSize, type[of].lineHeight, weight[strength]]);
  }
});

test.each(rows.filter(({ corners }) => corners))('C18 corners: $name', async (row) => {
  const drawn = await drawRow(row);

  for (const [part, radius] of Object.entries(row.corners!)) {
    expect([part, drawn.style(part, 'borderRadius') ?? 0]).toEqual([part, radius]);
  }
});

test.each(rows.filter(({ width }) => width))('C18 widths: $name', async (row) => {
  const drawn = await drawRow(row);
  const width = row.width!;
  const { root } = width;

  if ('hugs' in width) {
    const { hugs } = width;
    expect(['alignSelf', 'maxWidth'].map((name) => drawn.style(hugs, name))).toEqual(['flex-start', '100%']);
    expect(drawn.style(root, 'maxWidth')).toBe('100%');
  } else {
    for (const part of width.fills) {
      expect([...unset, 'stretch']).toContain(drawn.style(part, 'alignSelf'));
      expect(unset).toContain(drawn.style(part, 'maxWidth'));
      expect([...unset, '100%']).toContain(drawn.style(part, 'width'));
    }
  }
  // nothing grows along a Row, or keeps its place across one
  for (const name of ['alignSelf', 'flex', 'flexGrow', 'width']) {
    expect([name, unset.includes(drawn.style(root, name) as string)]).toEqual([name, true]);
  }
});

test.each(rows.filter(({ padding }) => padding))('C18 padding: $name', async (row) => {
  const drawn = await drawRow(row);

  for (const [part, [vertical, horizontal]] of Object.entries(row.padding!)) {
    expect([part, ...['paddingTop', 'paddingBottom', 'paddingLeft', 'paddingRight'].map((name) => drawn.style(part, name) ?? 0)])
      .toEqual([part, vertical, vertical, horizontal, horizontal]);
  }
  for (const [part, gap] of Object.entries(row.gap ?? {})) expect([part, drawn.style(part, 'gap') ?? 0]).toEqual([part, gap]);
});

test('C18 padding: the reason stands 4 under its button', async () => {
  const drawn = await drawRow(rows[0]);

  expect(drawn.style('Button.root', 'gap')).toBe(space[4]);
});

test("C18 widths: a dialog's body holds its content across its whole width", async () => {
  const drawn = await drawRow(rows.find(({ name }) => name === 'Dialog')!);

  expect([...unset, 'stretch']).toContain(drawn.style('Dialog.body', 'alignItems'));
  expect([...unset, 'stretch']).toContain(drawn.contentStyle('Dialog.body', 'alignItems'));
});
