import type { ComponentType, JSX } from 'react';

import { icons } from './icons';
import { useTokens } from './theme';
import type { IconName, IconNode, IconProps } from './types';

export type DrawingProps = { node: IconNode; size: number; colour: string; label?: string; testID?: string };

/** what every icon shares; the lengths are units of the 24-unit grid, which `size` scales */
export const pen = {
  viewBox: '0 0 24 24', fill: 'none', strokeWidth: 2, strokeLinecap: 'round', strokeLinejoin: 'round',
} as const;

const tags = new Set(['path', 'circle', 'rect', 'line', 'polyline', 'polygon', 'ellipse']);
// geometry alone: no attribute here can hold a script, a link or a `url()`
const attributes = new Set([
  'd', 'cx', 'cy', 'r', 'rx', 'ry', 'x', 'y', 'x1', 'y1', 'x2', 'y2', 'width', 'height', 'points',
]);

function check(node: IconNode): void {
  for (const [tag, given] of node) {
    if (!tags.has(tag)) throw new Error(`createIcon: unknown tag ${tag}`);
    const unknown = Object.keys(given).find((name) => !attributes.has(name));
    if (unknown !== undefined) throw new Error(`createIcon: unknown attribute ${unknown}`);
  }
}

type Icons = {
  Icon(props: { name: IconName } & IconProps): JSX.Element;
  createIcon(node: IconNode): (props: IconProps) => JSX.Element;
};

/** `Icon` and `createIcon` over a platform's way of drawing a node list */
export function iconsDrawnBy(Drawing: ComponentType<DrawingProps>): Icons {
  function Drawn({ node, size, tone = 'text', label }: { node: IconNode } & IconProps): JSX.Element {
    const t = useTokens();

    return <Drawing testID="Icon" node={node} size={size ?? t.size.icon} colour={t.color[tone]} label={label} />;
  }

  return {
    Icon: ({ name, ...props }) => <Drawn {...props} node={icons[name]} />,
    createIcon: (node) => {
      check(node);

      return (props) => <Drawn {...props} node={node} />;
    },
  };
}
