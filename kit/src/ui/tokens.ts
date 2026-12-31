type Bezier = readonly [number, number, number, number];

/** Public API: an app's components read these names, so renaming one breaks every app. */
export type Tokens = {
  color: Record<
    | 'bg' | 'surface' | 'surfaceHover' | 'text' | 'muted' | 'border'
    | 'primary' | 'primaryHover' | 'primaryPressed' | 'onPrimary'
    | 'danger' | 'dangerHover' | 'onDanger'
    | 'focus' | 'bannerBg' | 'bannerText' | 'disabledBg' | 'disabledText' | 'scrim',
    string
  >; // '#RRGGBB' or '#RRGGBBAA'
  type: Record<'caption' | 'label' | 'body' | 'title' | 'heading', { fontSize: number; lineHeight: number }>;
  weight: { regular: 400; strong: 600 };
  space: { 4: 4; 8: 8; 12: 12; 16: 16; 24: 24; 32: 32; 48: 48 };
  radius: number;
  line: { border: number; ring: number; ringOffset: number };
  size: { target: number; iconSmall: number; icon: number; iconLarge: number };
  layout: {
    gutter: number; gutterWide: number; textMax: number; columnMin: number; columnMax: number; wide: number; overlayMax: number;
  };
  shadow: { overlay: { color: string; opacity: number; x: number; y: number; blur: number } };
  motion: {
    enter: number; exit: number; move: number; shift: number; easeOut: Bezier; easeIn: Bezier; easeInOut: Bezier;
  };
  time: { toast: number };
};

const shared: Omit<Tokens, 'color' | 'shadow'> = {
  type: {
    caption: { fontSize: 13, lineHeight: 18 },
    label: { fontSize: 14, lineHeight: 20 },
    body: { fontSize: 16, lineHeight: 24 },
    title: { fontSize: 20, lineHeight: 28 },
    heading: { fontSize: 24, lineHeight: 32 },
  },
  weight: { regular: 400, strong: 600 },
  space: { 4: 4, 8: 8, 12: 12, 16: 16, 24: 24, 32: 32, 48: 48 },
  radius: 8,
  line: { border: 1, ring: 2, ringOffset: 2 },
  size: { target: 44, iconSmall: 16, icon: 20, iconLarge: 24 },
  layout: { gutter: 16, gutterWide: 24, textMax: 720, columnMin: 280, columnMax: 400, wide: 640, overlayMax: 480 },
  motion: {
    enter: 200, exit: 150, move: 200, shift: 8, easeOut: [0, 0, 0.2, 1], easeIn: [0.4, 0, 1, 1], easeInOut: [0.4, 0, 0.2, 1],
  },
  time: { toast: 5000 },
};

// a scheme gives these two alone, so nothing else can differ between light and dark
const scheme = (color: Tokens['color'], shadowOpacity: number): Tokens => ({
  color,
  ...shared,
  shadow: { overlay: { color: '#0F1115', opacity: shadowOpacity, x: 0, y: 8, blur: 24 } },
});

export const tokens: { light: Tokens; dark: Tokens } = {
  light: scheme({
    bg: '#FFFFFF',
    surface: '#F4F5F7',
    surfaceHover: '#E9ECF0',
    text: '#1A1D21',
    muted: '#555E69',
    border: '#7B848F',
    primary: '#1D5BC9',
    primaryHover: '#174AA6',
    primaryPressed: '#123B85',
    onPrimary: '#FFFFFF',
    danger: '#B42318',
    dangerHover: '#8F1C13',
    onDanger: '#FFFFFF',
    focus: '#1D5BC9',
    bannerBg: '#FFF3CD',
    bannerText: '#5C4400',
    disabledBg: '#E4E7EB',
    disabledText: '#5E6772',
    scrim: '#0F111599',
  }, 0.18),
  dark: scheme({
    bg: '#0F1115',
    surface: '#1A1D23',
    surfaceHover: '#252932',
    text: '#E8EAED',
    muted: '#A7AFB9',
    border: '#6B7480',
    primary: '#8AB4FF',
    primaryHover: '#A9C8FF',
    primaryPressed: '#C6DAFF',
    onPrimary: '#0F1115',
    danger: '#FF8F85',
    dangerHover: '#FFB0A8',
    onDanger: '#0F1115',
    focus: '#8AB4FF',
    bannerBg: '#3B2F00',
    bannerText: '#FFE08A',
    disabledBg: '#2A2E35',
    disabledText: '#A7AFB9',
    scrim: '#000000B3',
  }, 0),
};
