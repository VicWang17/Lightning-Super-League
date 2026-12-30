/** @type {import('tailwindcss').Config} */
export default {
  content: [
    "./index.html",
    "./src/**/*.{js,ts,jsx,tsx}",
  ],
  theme: {
    extend: {
      colors: {
        ink: '#f1f6fb',
        dim: '#a8bdd2',
        line: '#304863',
        night: '#091321',
        panel: '#122338',
        raised: '#19304a',
        gold: '#ffce58',
        mint: '#70dfbc',
        alarm: '#ff907f',
        ice: '#80c7ff',
        action: '#285885',
        field: '#0d1c2e',
        background: {
          DEFAULT: '#091321',
          secondary: '#122338',
          tertiary: '#19304a',
        },
        surface: {
          DEFAULT: 'var(--ui-surface-solid)',
          hover: 'var(--ui-surface-hover)',
          glass: 'var(--ui-surface-glass)',
          'glass-weak': 'var(--ui-surface-glass-weak)',
          'glass-hover': 'var(--ui-surface-glass-hover)',
        },
        glass: {
          border: 'var(--ui-glass-border)',
          'border-strong': 'var(--ui-glass-border-strong)',
        },
        border: {
          DEFAULT: 'var(--ui-border-subtle)',
          strong: 'var(--ui-border-strong)',
        },
        text: {
          primary: 'var(--ui-text-primary)',
          secondary: 'var(--ui-text-secondary)',
          muted: 'var(--ui-text-muted)',
        },
        accent: {
          DEFAULT: 'var(--ui-accent)',
          secondary: 'var(--ui-accent-secondary)',
          glow: 'var(--ui-accent-glow)',
          10: 'var(--ui-accent-10)',
          red: '#ff907f',
          yellow: '#ffce58',
        },
        brand: {
          green: '#285885',
          'green-dark': '#0d1c2e',
          'green-light': '#70dfbc',
          blue: '#80c7ff',
          'blue-dark': '#285885',
        },
      },
      fontFamily: {
        pixel: ['"Press Start 2P"', 'cursive'],
        sans: ['-apple-system', 'PingFang SC', 'Microsoft YaHei', 'system-ui', 'sans-serif'],
        mono: ['IBM Plex Mono', 'PingFang SC', 'monospace'],
      },
      maxWidth: {
        'container': '1440px',
      },
      boxShadow: {
        'pixel': '0px 2px 0px rgba(4, 13, 24, 0.35)',
        'pixel-sm': '2px 2px 0px rgba(4, 13, 24, 0.35)',
        'pixel-lg': '0px 3px 0px rgba(4, 13, 24, 0.35)',
        'pixel-green': '0px 2px 0px #285885',
        'pixel-green-glow': '4px 4px 0 rgba(4, 13, 24, 0.35), 0 0 16px rgba(128, 199, 255, 0.4)',
        'glow-green': '0 0 20px rgba(128, 199, 255, 0.4)',
        'glow-green-lg': '0 0 40px rgba(128, 199, 255, 0.5)',
        'glow': '0 0 16px var(--ui-accent-glow)',
        'card': '0px 2px 0px rgba(4, 13, 24, 0.25)',
        'card-hover': '0px 3px 0px rgba(4, 13, 24, 0.30)',
      },
      borderRadius: {
        'none': '0px',
        'sm': '0px',
        'md': '0px',
        'lg': '0px',
        'xl': '0px',
      },
      transitionDuration: {
        'fast': '100ms',
        'normal': '150ms',
        'slow': '200ms',
      },
    },
  },
  plugins: [],
}
