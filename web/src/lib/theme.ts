import { useSyncExternalStore } from "react";

export type Theme = "light" | "dark";

/** localStorage key of the saved choice. public/theme-init.js reads the same key before first paint. */
export const themeKey = "studio-theme";

/** A saved choice wins. Otherwise the system decides, and dark is the Studio default when it says nothing. */
export function resolveTheme(saved: string | null, systemPrefersLight: boolean): Theme {
  if (saved === "light" || saved === "dark") return saved;
  return systemPrefersLight ? "light" : "dark";
}

export function nextTheme(theme: Theme): Theme {
  return theme === "dark" ? "light" : "dark";
}

const listeners = new Set<() => void>();
const lightQuery = () => window.matchMedia("(prefers-color-scheme: light)");

function saved(): string | null {
  try {
    return localStorage.getItem(themeKey);
  } catch {
    return null; // storage blocked: the choice lasts until reload
  }
}

function currentTheme(): Theme {
  return document.documentElement.classList.contains("dark") ? "dark" : "light";
}

function show(theme: Theme) {
  document.documentElement.classList.toggle("dark", theme === "dark");
  listeners.forEach((listener) => listener());
}

/** Saves the opposite theme and shows it. */
export function toggleTheme() {
  const theme = nextTheme(currentTheme());
  try {
    localStorage.setItem(themeKey, theme);
  } catch {
    /* see saved() */
  }
  show(theme);
}

/** Keeps an unsaved theme in step with the system while the page is open. */
export function followSystemTheme() {
  lightQuery().addEventListener("change", (event) => {
    if (saved() === null) show(resolveTheme(null, event.matches));
  });
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => void listeners.delete(listener);
}

export function useTheme(): Theme {
  return useSyncExternalStore(subscribe, currentTheme, () => "dark");
}
