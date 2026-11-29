export type ThemeId =
  | 'neutral-light'
  | 'neutral-dark'
  | 'github-light'
  | 'github-dark'
  | 'catppuccin-latte'
  | 'catppuccin-mocha'
  | 'gruvbox-light'
  | 'gruvbox-dark';

export type ThemePreference = 'system' | ThemeId;
export type TableDensity = 'standard' | 'compact';

export interface ThemePalette {
  canvas: string;
  rail: string;
  surface: string;
  hover: string;
  inset: string;
  border: string;
  borderSubtle: string;
  fg: string;
  fgSecondary: string;
  fgMuted: string;
  accent: string;
  accentHover: string;
  accentFg: string;
  accentTint: string;
  ok: string;
  okTint: string;
  warn: string;
  warnTint: string;
  err: string;
  errTint: string;
  diffAddedBg: string;
  diffAddedGutterBg: string;
  diffRemovedBg: string;
  diffRemovedGutterBg: string;
  diffHighlightBg: string;
}

export interface ThemeDefinition {
  id: ThemeId;
  name: string;
  family: string;
  isDark: boolean;
  palette: ThemePalette;
}

export const THEMES: ThemeDefinition[] = [
  {
    id: 'neutral-light',
    name: 'Neutral Light',
    family: 'System Default',
    isDark: false,
    palette: {
      canvas: '#ffffff',
      rail: '#fafafa',
      surface: '#ffffff',
      hover: '#f4f4f5',
      inset: '#f4f4f5',
      border: '#e4e4e7',
      borderSubtle: '#f0f0f3',
      fg: '#18181b',
      fgSecondary: '#52525b',
      fgMuted: '#71717a',
      accent: '#18181b',
      accentHover: '#27272a',
      accentFg: '#ffffff',
      accentTint: 'rgba(24, 24, 27, 0.07)',
      ok: '#16a34a',
      okTint: 'rgba(22, 163, 74, 0.1)',
      warn: '#b45309',
      warnTint: 'rgba(180, 83, 9, 0.1)',
      err: '#dc2626',
      errTint: 'rgba(220, 38, 38, 0.1)',
      diffAddedBg: '#ecfdf5',
      diffAddedGutterBg: '#d1fae5',
      diffRemovedBg: '#fef2f2',
      diffRemovedGutterBg: '#fee2e2',
      diffHighlightBg: '#fef3c7',
    },
  },
  {
    id: 'github-light',
    name: 'GitHub Light',
    family: 'GitHub Primer',
    isDark: false,
    palette: {
      canvas: '#ffffff',
      rail: '#f6f8fa',
      surface: '#ffffff',
      hover: '#f3f4f6',
      inset: '#f6f8fa',
      border: '#d0d7de',
      borderSubtle: '#e5e9ef',
      fg: '#1f2328',
      fgSecondary: '#59636e',
      fgMuted: '#656d76',
      accent: '#0969da',
      accentHover: '#0860ca',
      accentFg: '#ffffff',
      accentTint: 'rgba(9, 105, 218, 0.08)',
      ok: '#1a7f37',
      okTint: 'rgba(26, 127, 55, 0.1)',
      warn: '#9a6700',
      warnTint: 'rgba(154, 103, 0, 0.1)',
      err: '#cf222e',
      errTint: 'rgba(207, 34, 46, 0.1)',
      diffAddedBg: '#e6ffec',
      diffAddedGutterBg: '#ccffd8',
      diffRemovedBg: '#ffebe9',
      diffRemovedGutterBg: '#ffd7d5',
      diffHighlightBg: '#fff8c5',
    },
  },
  {
    id: 'catppuccin-latte',
    name: 'Catppuccin Latte',
    family: 'Catppuccin',
    isDark: false,
    palette: {
      canvas: '#eff1f5',
      rail: '#e6e9ef',
      surface: '#f5f7fa',
      hover: '#dce0e8',
      inset: '#e6e9ef',
      border: '#ccd0da',
      borderSubtle: '#dce0e8',
      fg: '#4c4f69',
      fgSecondary: '#5c5f77',
      fgMuted: '#6c6f85',
      accent: '#1e66f5',
      accentHover: '#1958d8',
      accentFg: '#ffffff',
      accentTint: 'rgba(30, 102, 245, 0.1)',
      ok: '#40a02b',
      okTint: 'rgba(64, 160, 43, 0.12)',
      warn: '#df8e1d',
      warnTint: 'rgba(223, 142, 29, 0.12)',
      err: '#d20f39',
      errTint: 'rgba(210, 15, 57, 0.11)',
      diffAddedBg: 'rgba(64, 160, 43, 0.13)',
      diffAddedGutterBg: 'rgba(64, 160, 43, 0.2)',
      diffRemovedBg: 'rgba(210, 15, 57, 0.12)',
      diffRemovedGutterBg: 'rgba(210, 15, 57, 0.18)',
      diffHighlightBg: 'rgba(223, 142, 29, 0.18)',
    },
  },
  {
    id: 'gruvbox-light',
    name: 'Gruvbox Light',
    family: 'Gruvbox',
    isDark: false,
    palette: {
      canvas: '#fbf1c7',
      rail: '#f2e5bc',
      surface: '#f9f5d7',
      hover: '#ebdbb2',
      inset: '#f2e5bc',
      border: '#d5c4a1',
      borderSubtle: '#e5d5b0',
      fg: '#3c3836',
      fgSecondary: '#504945',
      fgMuted: '#665c54',
      accent: '#076678',
      accentHover: '#065564',
      accentFg: '#fbf1c7',
      accentTint: 'rgba(7, 102, 120, 0.11)',
      ok: '#79740e',
      okTint: 'rgba(121, 116, 14, 0.12)',
      warn: '#b57614',
      warnTint: 'rgba(181, 118, 20, 0.13)',
      err: '#9d0006',
      errTint: 'rgba(157, 0, 6, 0.11)',
      diffAddedBg: 'rgba(121, 116, 14, 0.14)',
      diffAddedGutterBg: 'rgba(121, 116, 14, 0.22)',
      diffRemovedBg: 'rgba(157, 0, 6, 0.12)',
      diffRemovedGutterBg: 'rgba(157, 0, 6, 0.2)',
      diffHighlightBg: 'rgba(181, 118, 20, 0.2)',
    },
  },
  {
    id: 'neutral-dark',
    name: 'Neutral Dark',
    family: 'System Default',
    isDark: true,
    palette: {
      canvas: '#0a0a0b',
      rail: '#111113',
      surface: '#141416',
      hover: '#1c1c1f',
      inset: '#0e0e10',
      border: '#27272a',
      borderSubtle: '#1d1d20',
      fg: '#f4f4f5',
      fgSecondary: '#a1a1aa',
      fgMuted: '#71717a',
      accent: '#f4f4f5',
      accentHover: '#e4e4e7',
      accentFg: '#09090b',
      accentTint: 'rgba(244, 244, 245, 0.08)',
      ok: '#22c55e',
      okTint: 'rgba(34, 197, 94, 0.12)',
      warn: '#eab308',
      warnTint: 'rgba(234, 179, 8, 0.12)',
      err: '#ef4444',
      errTint: 'rgba(239, 68, 68, 0.14)',
      diffAddedBg: 'rgba(34, 197, 94, 0.12)',
      diffAddedGutterBg: 'rgba(34, 197, 94, 0.18)',
      diffRemovedBg: 'rgba(239, 68, 68, 0.12)',
      diffRemovedGutterBg: 'rgba(239, 68, 68, 0.18)',
      diffHighlightBg: 'rgba(234, 179, 8, 0.18)',
    },
  },
  {
    id: 'github-dark',
    name: 'GitHub Dark',
    family: 'GitHub Primer',
    isDark: true,
    palette: {
      canvas: '#0d1117',
      rail: '#161b22',
      surface: '#161b22',
      hover: '#1f242c',
      inset: '#0a0d12',
      border: '#30363d',
      borderSubtle: '#21262d',
      fg: '#e6edf3',
      fgSecondary: '#9198a1',
      fgMuted: '#7d8590',
      accent: '#2f81f7',
      accentHover: '#388bfd',
      accentFg: '#ffffff',
      accentTint: 'rgba(47, 129, 247, 0.14)',
      ok: '#3fb950',
      okTint: 'rgba(63, 185, 80, 0.12)',
      warn: '#d29922',
      warnTint: 'rgba(210, 153, 34, 0.13)',
      err: '#f85149',
      errTint: 'rgba(248, 81, 73, 0.14)',
      diffAddedBg: 'rgba(46, 160, 67, 0.16)',
      diffAddedGutterBg: 'rgba(46, 160, 67, 0.24)',
      diffRemovedBg: 'rgba(248, 81, 73, 0.15)',
      diffRemovedGutterBg: 'rgba(248, 81, 73, 0.24)',
      diffHighlightBg: 'rgba(210, 153, 34, 0.2)',
    },
  },
  {
    id: 'catppuccin-mocha',
    name: 'Catppuccin Mocha',
    family: 'Catppuccin',
    isDark: true,
    palette: {
      canvas: '#1e1e2e',
      rail: '#181825',
      surface: '#242436',
      hover: '#313244',
      inset: '#11111b',
      border: '#313244',
      borderSubtle: '#28283b',
      fg: '#cdd6f4',
      fgSecondary: '#bac2de',
      fgMuted: '#a6adc8',
      accent: '#89b4fa',
      accentHover: '#74a8f8',
      accentFg: '#11111b',
      accentTint: 'rgba(137, 180, 250, 0.13)',
      ok: '#a6e3a1',
      okTint: 'rgba(166, 227, 161, 0.13)',
      warn: '#f9e2af',
      warnTint: 'rgba(249, 226, 175, 0.13)',
      err: '#f38ba8',
      errTint: 'rgba(243, 139, 168, 0.15)',
      diffAddedBg: 'rgba(166, 227, 161, 0.12)',
      diffAddedGutterBg: 'rgba(166, 227, 161, 0.2)',
      diffRemovedBg: 'rgba(243, 139, 168, 0.13)',
      diffRemovedGutterBg: 'rgba(243, 139, 168, 0.21)',
      diffHighlightBg: 'rgba(249, 226, 175, 0.2)',
    },
  },
  {
    id: 'gruvbox-dark',
    name: 'Gruvbox Dark',
    family: 'Gruvbox',
    isDark: true,
    palette: {
      canvas: '#282828',
      rail: '#1d2021',
      surface: '#2e2b29',
      hover: '#3c3836',
      inset: '#1d2021',
      border: '#3c3836',
      borderSubtle: '#32302f',
      fg: '#ebdbb2',
      fgSecondary: '#d5c4a1',
      fgMuted: '#a89984',
      accent: '#83a598',
      accentHover: '#719588',
      accentFg: '#1d2021',
      accentTint: 'rgba(131, 165, 152, 0.14)',
      ok: '#b8bb26',
      okTint: 'rgba(184, 187, 38, 0.13)',
      warn: '#fabd2f',
      warnTint: 'rgba(250, 189, 47, 0.13)',
      err: '#fb4934',
      errTint: 'rgba(251, 73, 52, 0.15)',
      diffAddedBg: 'rgba(184, 187, 38, 0.13)',
      diffAddedGutterBg: 'rgba(184, 187, 38, 0.21)',
      diffRemovedBg: 'rgba(251, 73, 52, 0.13)',
      diffRemovedGutterBg: 'rgba(251, 73, 52, 0.21)',
      diffHighlightBg: 'rgba(250, 189, 47, 0.2)',
    },
  },
];

const THEME_MAP = new Map<ThemeId, ThemeDefinition>(THEMES.map((t) => [t.id, t]));

export function isValidThemeId(v: string): v is ThemeId {
  return THEME_MAP.has(v as ThemeId);
}

export function getThemeDefinition(id: ThemeId): ThemeDefinition {
  return THEME_MAP.get(id) ?? THEME_MAP.get('neutral-dark')!;
}
