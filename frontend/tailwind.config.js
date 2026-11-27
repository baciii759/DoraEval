/** @type {import('tailwindcss').Config} */
export default {
  content: ['./index.html', './src/**/*.{vue,js,ts,jsx,tsx}'],
  theme: {
    extend: {
      colors: {
        doraBlue: '#009EE3',
        doraBlueDark: '#0077B6',
        doraCanvas: '#EAF6FF',
        doraSurface: '#FFFDF7',
        doraInk: '#1D2B53',
        doraMuted: '#5B6E96',
        doraPink: '#FF6B9D',
        doraGold: '#FFD400',
        doraRed: '#E63946',
        doraGreen: '#16A34A',
        doraPurple: '#7C3AED',
      },
      fontFamily: {
        pixel: ['"Silkscreen"', '"JetBrains Mono"', '"Microsoft YaHei"', 'monospace'],
        mono: ['"JetBrains Mono"', 'Consolas', 'monospace'],
      },
    },
  },
  plugins: [],
}
