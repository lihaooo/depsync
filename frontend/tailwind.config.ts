import type { Config } from "tailwindcss";
import animate from "tailwindcss-animate";

// Tech "command center" theme. The shadcn semantic tokens live in index.css as
// HSL CSS variables; `--eco` holds the active ecosystem's accent as RGB channels
// (default cyan), enabling `text-eco`, `bg-eco/15`, `shadow-glow`, etc.
export default {
  darkMode: ["class"],
  content: ["./index.html", "./src/**/*.{ts,tsx}"],
  theme: {
    container: { center: true, padding: "1.5rem", screens: { "2xl": "1400px" } },
    extend: {
      colors: {
        border: "hsl(var(--border))",
        input: "hsl(var(--input))",
        ring: "hsl(var(--ring))",
        background: "hsl(var(--background))",
        foreground: "hsl(var(--foreground))",
        primary: { DEFAULT: "hsl(var(--primary))", foreground: "hsl(var(--primary-foreground))" },
        secondary: { DEFAULT: "hsl(var(--secondary))", foreground: "hsl(var(--secondary-foreground))" },
        destructive: { DEFAULT: "hsl(var(--destructive))", foreground: "hsl(var(--destructive-foreground))" },
        muted: { DEFAULT: "hsl(var(--muted))", foreground: "hsl(var(--muted-foreground))" },
        accent: { DEFAULT: "hsl(var(--accent))", foreground: "hsl(var(--accent-foreground))" },
        popover: { DEFAULT: "hsl(var(--popover))", foreground: "hsl(var(--popover-foreground))" },
        card: { DEFAULT: "hsl(var(--card))", foreground: "hsl(var(--card-foreground))" },
        success: { DEFAULT: "hsl(var(--success))", foreground: "hsl(var(--success-foreground))" },
        warning: { DEFAULT: "hsl(var(--warning))", foreground: "hsl(var(--warning-foreground))" },
        eco: "rgb(var(--eco) / <alpha-value>)",
        violet2: "hsl(var(--violet2))",
      },
      fontFamily: {
        sans: ["Inter", "ui-sans-serif", "system-ui", "sans-serif"],
        mono: ["JetBrains Mono", "ui-monospace", "Cascadia Code", "monospace"],
        display: ["Orbitron", "Inter", "sans-serif"],
      },
      borderRadius: {
        lg: "var(--radius)",
        md: "calc(var(--radius) - 3px)",
        sm: "calc(var(--radius) - 5px)",
      },
      boxShadow: {
        glow: "0 0 22px -4px rgb(var(--eco) / 0.55)",
        "glow-sm": "0 0 16px -6px rgb(var(--eco) / 0.6)",
        panel: "0 20px 50px -18px rgba(0,0,0,0.7)",
      },
      backgroundImage: {
        "eco-grad": "linear-gradient(135deg, rgb(var(--eco) / 0.92), hsl(var(--violet2) / 0.85))",
        "cyan-violet": "linear-gradient(135deg, hsl(var(--primary)), hsl(var(--violet2)))",
      },
      keyframes: {
        "accordion-down": { from: { height: "0" }, to: { height: "var(--radix-accordion-content-height)" } },
        "accordion-up": { from: { height: "var(--radix-accordion-content-height)" }, to: { height: "0" } },
        shimmer: { "0%": { transform: "translateX(-100%)" }, "100%": { transform: "translateX(100%)" } },
        "grid-pan": { from: { backgroundPosition: "0 0" }, to: { backgroundPosition: "42px 42px" } },
        "pulse-dot": { "0%,100%": { opacity: "1" }, "50%": { opacity: "0.35" } },
      },
      animation: {
        "accordion-down": "accordion-down 0.2s ease-out",
        "accordion-up": "accordion-up 0.2s ease-out",
        shimmer: "shimmer 1.4s infinite",
        "grid-pan": "grid-pan 40s linear infinite",
        "pulse-dot": "pulse-dot 2s ease-in-out infinite",
      },
    },
  },
  plugins: [animate],
} satisfies Config;
