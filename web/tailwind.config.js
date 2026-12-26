/** @type {import('tailwindcss').Config} */
export default {
  content: ['./index.html', './src/**/*.{ts,tsx}'],
  theme: {
    extend: {
      colors: {
        obsidian: '#080d1a',
        abyss: '#0e1629',
        panel: '#131e36',
        borderline: '#243456',
        gold: '#f5b841',
        cyanfx: '#38bdf8',
      },
      boxShadow: {
        glow: '0 0 18px rgba(56, 189, 248, 0.55)',
        goldglow: '0 0 18px rgba(245, 184, 65, 0.55)',
      },
    },
  },
  plugins: [],
};
