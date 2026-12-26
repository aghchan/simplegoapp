import { createElement, type ComponentType, type JSX } from 'react';
import { Circle, Ellipse, Line, Path, Polygon, Polyline, Rect, Svg } from 'react-native-svg';

import { type DrawingProps, iconsDrawnBy, pen } from './drawnIcons';

const elements: Record<string, ComponentType<object>> = {
  path: Path, circle: Circle, rect: Rect, line: Line, polyline: Polyline, polygon: Polygon, ellipse: Ellipse,
};

/** for the kit alone: a node list in a colour that `tone` may have no value for */
export function Drawing({ node, size, colour, label, testID }: DrawingProps): JSX.Element {
  // Svg hands its props to the native view as they are, and that view knows these names and not the aria- ones
  const semantics = label
    ? { accessible: true, accessibilityRole: 'image' as const, accessibilityLabel: label }
    : { accessible: false, accessibilityElementsHidden: true };

  return (
    <Svg {...pen} {...semantics} testID={testID} width={size} height={size} stroke={colour}>
      {node.map(([tag, attributes], index) => createElement(elements[tag], { ...attributes, key: index }))}
    </Svg>
  );
}

const drawn = iconsDrawnBy(Drawing);

/** One icon of the kit's. With no `label` it is hidden from a screen reader, so give one where no words beside it say the same. */
export const Icon = drawn.Icon;

/** Draws an app's own node list as `Icon` draws the kit's. It throws on a tag or an attribute that is not plain geometry. */
export const createIcon = drawn.createIcon;
