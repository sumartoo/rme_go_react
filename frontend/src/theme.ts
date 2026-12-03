import type { ThemeInput } from "./api";

/**
 * Per-branch looks (Setting > Tampilan). A theme sets --brand-* variables on
 * <html>; styles.css uses them, falling back to the default look:
 *   - the sidebar colors apply in light and dark mode;
 *   - primary and accent apply in light mode only, as dark mode needs lighter
 *     shades of them to stay readable on dark cards.
 */

/** The app's default (light) look, the starting point in the editor. */
export const DEFAULT_THEME: ThemeInput = {
  displayName: "",
  primaryColor: "#2f6fde",
  accentColor: "#0f8a7e",
  sidebarBg: "#f1f2f4",
  sidebarText: "#3b4148",
  logo: "",
};

const VARS = ["primary", "accent", "sidebar-bg", "sidebar-text", "sidebar-hover", "sidebar-muted"] as const;

function rgb(hex: string): [number, number, number] {
  const v = parseInt(hex.slice(1), 16);
  return [(v >> 16) & 255, (v >> 8) & 255, v & 255];
}

/** Mixes a toward b by t (0..1). */
export function mix(a: string, b: string, t: number): string {
  const [ar, ag, ab] = rgb(a);
  const [br, bg, bb] = rgb(b);
  const ch = (x: number, y: number) => Math.round(x + (y - x) * t).toString(16).padStart(2, "0");
  return `#${ch(ar, br)}${ch(ag, bg)}${ch(ab, bb)}`;
}

function luminance(hex: string): number {
  const [r, g, b] = rgb(hex).map((c) => {
    const s = c / 255;
    return s <= 0.03928 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

/** WCAG contrast ratio of two #rrggbb colors, 1 to 21 (same rule as the API). */
export function contrast(a: string, b: string): number {
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x);
  return (hi + 0.05) / (lo + 0.05);
}

/** Applies a branch's look to the whole app, or the default look for null. */
export function applyTheme(theme: ThemeInput | null) {
  const style = document.documentElement.style;
  if (!theme) {
    VARS.forEach((v) => style.removeProperty(`--brand-${v}`));
    return;
  }
  style.setProperty("--brand-primary", theme.primaryColor);
  style.setProperty("--brand-accent", theme.accentColor);
  style.setProperty("--brand-sidebar-bg", theme.sidebarBg);
  style.setProperty("--brand-sidebar-text", theme.sidebarText);
  style.setProperty("--brand-sidebar-hover", mix(theme.sidebarBg, theme.sidebarText, 0.1));
  style.setProperty("--brand-sidebar-muted", mix(theme.sidebarBg, theme.sidebarText, 0.7));
}
