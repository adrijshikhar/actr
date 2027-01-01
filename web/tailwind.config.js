/** @type {import('tailwindcss').Config} */
export default {
  darkMode: ["class"],
  content: [
    "./index.html",
    "./src/**/*.{js,ts,jsx,tsx}",
  ],
  theme: {
    container: {
      center: true,
      padding: "2rem",
      screens: {
        "2xl": "1400px",
      },
    },
    extend: {
      colors: {
        background: "var(--bg)",
        "surface-1": "var(--surface-1)",
        "surface-2": "var(--surface-2)",
        "surface-3": "var(--surface-3)",
        border: "var(--border)",
        "border-strong": "var(--border-strong)",
        input: "var(--input)",
        foreground: "var(--foreground)",
        "foreground-secondary": "var(--foreground-secondary)",
        "muted-foreground": "var(--muted-foreground)",
        "accent-brand": "var(--accent-brand)",
        "accent-fill": "var(--accent-fill)",
        "accent-foreground": "var(--accent-foreground)",
        "accent-on-fill": "var(--accent-on-fill)",
        selection: "var(--selection)",
        ring: "var(--ring)",

        "status-ok": "var(--status-ok)",
        "status-ok-bg": "var(--status-ok-bg)",
        "status-warn": "var(--status-warn)",
        "status-warn-bg": "var(--status-warn-bg)",
        "status-err": "var(--status-err)",
        "status-err-bg": "var(--status-err-bg)",
        "status-err-fill": "var(--status-err-fill)",

        "chart-cpu": "var(--chart-cpu)",
        "chart-mem": "var(--chart-mem)",
        "chart-disk": "var(--chart-disk)",
        "chart-net": "var(--chart-net)",
        "chart-axis": "var(--chart-axis)",

        /* Transitional aliases pointing to semantic variables */
        primary: {
          DEFAULT: "var(--accent-fill)",
          foreground: "var(--accent-on-fill)",
        },
        secondary: {
          DEFAULT: "var(--surface-2)",
          foreground: "var(--foreground)",
        },
        destructive: {
          DEFAULT: "var(--status-err-fill)",
          foreground: "var(--accent-on-fill)",
        },
        muted: {
          DEFAULT: "var(--surface-2)",
          foreground: "var(--muted-foreground)",
        },
        accent: {
          DEFAULT: "var(--surface-2)",
          foreground: "var(--foreground)",
        },
        popover: {
          DEFAULT: "var(--surface-1)",
          foreground: "var(--foreground)",
        },
        card: {
          DEFAULT: "var(--surface-1)",
          foreground: "var(--foreground)",
        },
        geist: {
          canvas: "var(--bg)",
          surface: "var(--surface-1)",
          elevated: "var(--surface-2)",
          recessed: "var(--bg)",
          hover: "var(--surface-2)",
          hairline: "var(--border)",
          hairlineSoft: "var(--border)",
          border: "var(--border)",
          borderHover: "var(--border-strong)",
          heading: "var(--foreground)",
          ink: "var(--foreground)",
          secondary: "var(--foreground-secondary)",
          body: "var(--foreground-secondary)",
          mute: "var(--muted-foreground)",
          faint: "var(--muted-foreground)",
          blue: "var(--accent-brand)",
          blueText: "var(--accent-foreground)",
          mint: "var(--status-ok)",
          cyan: "var(--chart-net)",
          warning: "var(--status-warn)",
          error: "var(--status-err)",
        },
        status: {
          danger: {
            bg: "var(--status-err-bg)",
            border: "var(--status-err)",
            solid: "var(--status-err)",
            text: "var(--status-err)",
          },
          warning: {
            bg: "var(--status-warn-bg)",
            border: "var(--status-warn)",
            solid: "var(--status-warn)",
            text: "var(--status-warn)",
          },
          success: {
            bg: "var(--status-ok-bg)",
            border: "var(--status-ok)",
            solid: "var(--status-ok)",
            text: "var(--status-ok)",
          },
          info: {
            bg: "var(--selection)",
            border: "var(--accent-foreground)",
            solid: "var(--accent-brand)",
            text: "var(--accent-foreground)",
          },
          meter: "var(--border-strong)",
        },
      },
      borderRadius: {
        lg: "var(--radius)",
        md: "calc(var(--radius) - 2px)",
        sm: "calc(var(--radius) - 4px)",
        geist: "6px",
      },
      fontFamily: {
        sans: [
          '"Source Sans 3"',
          "-apple-system",
          "BlinkMacSystemFont",
          '"Segoe UI"',
          "sans-serif",
        ],
        mono: [
          '"IBM Plex Mono"',
          "ui-monospace",
          "SFMono-Regular",
          "Menlo",
          "monospace",
        ],
      },
    },
  },
  plugins: [require("tailwindcss-animate")],
};
