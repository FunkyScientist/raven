import { useEffect } from "react";
import { useQuery } from "@tanstack/react-query";
import { api, unwrap } from "@/lib/api/client";

export const DEFAULT_ACCENT = "#c4f04d";

export const presets: { name: string; hex: string }[] = [
  { name: "Lime", hex: DEFAULT_ACCENT },
  { name: "Mint", hex: "#4ade80" },
  { name: "Aqua", hex: "#2dd4bf" },
  { name: "Sky", hex: "#38bdf8" },
  { name: "Blue", hex: "#6b9cff" },
  { name: "Iris", hex: "#8b8cf8" },
  { name: "Violet", hex: "#b08cff" },
  { name: "Orchid", hex: "#e47cf0" },
  { name: "Rose", hex: "#fb7199" },
  { name: "Coral", hex: "#ff8a6b" },
  { name: "Amber", hex: "#fbbf24" },
  { name: "Sand", hex: "#e4d3a8" },
];

export type Oklch = { l: number; c: number; h: number };

/** sRGB hex → OKLCH (Björn Ottosson's OKLab). */
export function hexToOklch(hex: string): Oklch {
  const n = parseInt(hex.slice(1), 16);
  const lin = (v: number) => {
    v /= 255;
    return v <= 0.04045 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4);
  };
  const r = lin((n >> 16) & 255);
  const g = lin((n >> 8) & 255);
  const b = lin(n & 255);
  const l_ = Math.cbrt(0.4122214708 * r + 0.5363325363 * g + 0.0514459929 * b);
  const m_ = Math.cbrt(0.2119034982 * r + 0.6806995451 * g + 0.1073969566 * b);
  const s_ = Math.cbrt(0.0883024619 * r + 0.2817188376 * g + 0.6299787005 * b);
  const L = 0.2104542553 * l_ + 0.793617785 * m_ - 0.0040720468 * s_;
  const A = 1.9779984951 * l_ - 2.428592205 * m_ + 0.4505937099 * s_;
  const B = 0.0259040371 * l_ + 0.7827717662 * m_ - 0.808675766 * s_;
  const h = (Math.atan2(B, A) * 180) / Math.PI;
  return { l: L, c: Math.sqrt(A * A + B * B), h: h < 0 ? h + 360 : h };
}

export const isHex = (v: string) => /^#[0-9a-f]{6}$/i.test(v);

/** CSS variables for an accent. Text on the accent is dark for light colours and white for dark ones. */
export function accentVars(hex: string): Record<string, string> {
  const { l, c, h } = hexToOklch(hex);
  const f = (n: number) => n.toFixed(3);
  return {
    "--color-accent": `oklch(${f(l)} ${f(c)} ${f(h)})`,
    "--color-accent-hover": `oklch(${f(Math.min(0.97, l + 0.04))} ${f(c)} ${f(h)})`,
    "--color-accent-fg": l > 0.68 ? `oklch(0.2 ${f(Math.min(c, 0.06))} ${f(h)})` : "oklch(0.99 0 0)",
  };
}

/** Rough check for accents that won't stand out on the dark background. */
export function tooDark(hex: string) {
  return hexToOklch(hex).l < 0.55;
}

const STORE = "raven.accent";

export function applyAccent(hex: string) {
  const v = isHex(hex) ? hex : DEFAULT_ACCENT;
  const root = document.documentElement;
  const vars = accentVars(v);
  for (const [k, val] of Object.entries(vars)) root.style.setProperty(k, val);
  // favicon follows the accent too
  const icon = document.querySelector<HTMLLinkElement>("link[rel=icon]");
  if (icon) {
    const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32"><rect width="32" height="32" rx="8" fill="#0a0a0a"/><path d="M14.88,9.78v3c0,.14-.05,.28-.14,.38l-4.81,5.54c-.11,.13-.27,.2-.44,.2h-1.77c-.32,0-.59-.26-.59-.58v-2.07c0-.14,.05-.27,.14-.37l.57-.65c.11-.12,.26-.2,.43-.2h2.16c.32,0,.58-.26,.58-.58v-4.66c0-.31,.25-.57,.57-.57h2.74c.31,0,.57,.25,.57,.57ZM19.26,9.41l-7.44,8.56c-.32,.37-.06,.94,.43,.94h3.63c.16,0,.32-.07,.43-.2l7.44-8.56c.32-.37,.06-.94-.43-.94h-3.63c-.16,0-.32,.07-.43,.2ZM18.73,17.37l-1.8,2.07c-.21,.24-.18,.6,.06,.8l2.77,2.41c.1,.09,.24,.14,.37,.14h4.18c.53,0,.77-.65,.37-1l-5.15-4.48c-.24-.21-.6-.18-.8,.06Z" fill="${v}"/></svg>`;
    icon.href = `data:image/svg+xml,${encodeURIComponent(svg)}`;
  }
  try {
    localStorage.setItem(STORE, v);
    localStorage.setItem("raven.accentVars", JSON.stringify(vars)); // read by public/accent-boot.js
  } catch {
    /* private mode */
  }
}

export const appearanceQuery = {
  queryKey: ["appearance"],
  queryFn: () => unwrap(api.GET("/appearance")),
  staleTime: 5 * 60_000,
};

/** Keeps the page's accent in sync with the server setting. */
export function useAccentSync() {
  const { data } = useQuery(appearanceQuery);
  useEffect(() => {
    if (data) applyAccent(data.accentColor || DEFAULT_ACCENT);
  }, [data]);
}
