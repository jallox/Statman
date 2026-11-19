import type { Config } from "tailwindcss";

const slate = {
  50: "#F7F8F9",
  100: "#EEF0F2",
  200: "#D3D9DE",
  300: "#AEB7BE",
  400: "#78828B",
  500: "#5A636B",
  600: "#3C454C",
  700: "#252B30",
  800: "#161A1D",
  900: "#0B0E11",
  950: "#050708",
};

const sky = {
  50: "#EEF3FF",
  100: "#DCE7FF",
  200: "#B9CEFF",
  300: "#8CACFF",
  400: "#5B84FF",
  500: "#2F5BEA",
  600: "#2456E6",
  700: "#1D44B8",
  800: "#193793",
  900: "#172F74",
  950: "#0F2051",
};

const emerald = {
  50: "#EAF7F1",
  100: "#D3EEDF",
  200: "#A6DCC0",
  300: "#6FC39B",
  400: "#3AA876",
  500: "#1F8A5B",
  600: "#18734B",
  700: "#125A3B",
  800: "#0E4730",
  900: "#0A3524",
};

const amber = {
  50: "#FDF6E7",
  100: "#F9E8C2",
  200: "#F1D18A",
  300: "#E7B755",
  400: "#D29A2E",
  500: "#B7791F",
  600: "#94611A",
  700: "#754C15",
  800: "#5E3D11",
  900: "#4A310E",
};

const rose = {
  50: "#FDEDEA",
  100: "#FAD8D2",
  200: "#F4B2A8",
  300: "#EA8577",
  400: "#DC5B4A",
  500: "#C9372C",
  600: "#A62C23",
  700: "#84231C",
  800: "#6A1D17",
  900: "#531813",
};

const config: Config = {
  content: ["./index.html", "./src/**/*.{ts,tsx}"],
  theme: {
    extend: {
      colors: { slate, sky, emerald, amber, rose },
      fontFamily: {
        sans: [
          "Inter",
          "ui-sans-serif",
          "system-ui",
          "-apple-system",
          "Segoe UI",
          "Roboto",
          "sans-serif",
        ],
        mono: ["JetBrains Mono", "SFMono-Regular", "Consolas", "Liberation Mono", "monospace"],
      },
      borderRadius: {
        none: "0",
        sm: "0",
        DEFAULT: "0",
        md: "0",
        lg: "0",
        xl: "0",
        "2xl": "0",
        "3xl": "0",
        full: "9999px",
      },
      boxShadow: {
        none: "none",
        sm: "none",
        DEFAULT: "none",
        md: "none",
        lg: "none",
        xl: "none",
        "2xl": "none",
        inner: "none",
      },
      keyframes: {
        "fade-in": { from: { opacity: "0" }, to: { opacity: "1" } },
        "slide-up": {
          from: { opacity: "0", transform: "translateY(6px)" },
          to: { opacity: "1", transform: "translateY(0)" },
        },
      },
      animation: {
        "fade-in": "fade-in 120ms ease-out",
        "slide-up": "slide-up 140ms ease-out",
      },
    },
  },
  plugins: [],
};

export default config;
