import React, { createContext, useCallback, useContext, useEffect, useMemo, useState } from 'react';
import {
  getThemeDefinition,
  isValidThemeId,
  type TableDensity,
  type ThemeDefinition,
  type ThemeId,
  type ThemePreference,
} from './themes';

const THEME_STORAGE_KEY = 'putrefied.theme';
const DENSITY_STORAGE_KEY = 'putrefied.density';

interface ThemeContextValue {
  preference: ThemePreference;
  resolvedTheme: ThemeDefinition;
  density: TableDensity;
  setPreference: (pref: ThemePreference) => void;
  setDensity: (density: TableDensity) => void;
}

const ThemeContext = createContext<ThemeContextValue | null>(null);

function readStoredPreference(): ThemePreference {
  try {
    const raw = localStorage.getItem(THEME_STORAGE_KEY);
    if (!raw || raw === 'system') return 'system';
    if (isValidThemeId(raw)) return raw;
  } catch {
    // ignore storage restrictions
  }
  return 'system';
}

function readStoredDensity(): TableDensity {
  try {
    const raw = localStorage.getItem(DENSITY_STORAGE_KEY);
    if (raw === 'compact') return 'compact';
  } catch {
    // ignore storage restrictions
  }
  return 'standard';
}

function getSystemDark(): boolean {
  if (typeof window === 'undefined' || !window.matchMedia) return true;
  return window.matchMedia('(prefers-color-scheme: dark)').matches;
}

export function ThemeProvider({ children }: { children: React.ReactNode }) {
  const [preference, setPreferenceState] = useState<ThemePreference>(readStoredPreference);
  const [density, setDensityState] = useState<TableDensity>(readStoredDensity);
  const [systemDark, setSystemDark] = useState<boolean>(getSystemDark);

  useEffect(() => {
    if (!window.matchMedia) return;
    const mq = window.matchMedia('(prefers-color-scheme: dark)');
    const onChange = (e: MediaQueryListEvent) => setSystemDark(e.matches);
    mq.addEventListener('change', onChange);
    return () => mq.removeEventListener('change', onChange);
  }, []);

  const resolvedId: ThemeId = useMemo(() => {
    if (preference === 'system') {
      return systemDark ? 'neutral-dark' : 'neutral-light';
    }
    return preference;
  }, [preference, systemDark]);

  const resolvedTheme = useMemo(() => getThemeDefinition(resolvedId), [resolvedId]);

  useEffect(() => {
    const root = document.documentElement;
    root.dataset.theme = resolvedTheme.id;
    root.dataset.density = density;
    root.style.colorScheme = resolvedTheme.isDark ? 'dark' : 'light';
  }, [resolvedTheme, density]);

  const setPreference = useCallback((pref: ThemePreference) => {
    setPreferenceState(pref);
    try {
      localStorage.setItem(THEME_STORAGE_KEY, pref);
    } catch {
      // ignore storage errors
    }
  }, []);

  const setDensity = useCallback((next: TableDensity) => {
    setDensityState(next);
    try {
      localStorage.setItem(DENSITY_STORAGE_KEY, next);
    } catch {
      // ignore storage errors
    }
  }, []);

  const value = useMemo<ThemeContextValue>(
    () => ({ preference, resolvedTheme, density, setPreference, setDensity }),
    [preference, resolvedTheme, density, setPreference, setDensity],
  );

  return <ThemeContext.Provider value={value}>{children}</ThemeContext.Provider>;
}

// eslint-disable-next-line react-refresh/only-export-components
export function useTheme() {
  const ctx = useContext(ThemeContext);
  if (!ctx) throw new Error('useTheme must be used inside ThemeProvider');
  return ctx;
}
