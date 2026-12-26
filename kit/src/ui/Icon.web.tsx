import { createElement, type JSX } from 'react';

import { type DrawingProps, iconsDrawnBy, pen } from './drawnIcons';

/** for the kit alone: a node list in a colour that `tone` may have no value for */
export function Drawing({ node, size, colour, label, testID }: DrawingProps): JSX.Element {
  const semantics = label ? { role: 'img', 'aria-label': label } : { 'aria-hidden': true };

  return (
    <svg {...pen} {...semantics} data-testid={testID} width={size} height={size} stroke={colour} style={{ flexShrink: 0 }}>
      {node.map(([tag, attributes], index) => createElement(tag, { ...attributes, key: index }))}
    </svg>
  );
}

const drawn = iconsDrawnBy(Drawing);

/** One icon of the kit's. With no `label` it is hidden from a screen reader, so give one where no words beside it say the same. */
export const Icon = drawn.Icon;

/** Draws an app's own node list as `Icon` draws the kit's. It throws on a tag or an attribute that is not plain geometry. */
export const createIcon = drawn.createIcon;
