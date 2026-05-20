/** @type {import('tailwindcss').Config} */
module.exports = {
  content: [
    './app/**/*.{js,ts,jsx,tsx,mdx}',
    './components/**/*.{js,ts,jsx,tsx,mdx}',
    './lib/**/*.{js,ts,jsx,tsx}',
  ],
  theme: {
    extend: {
      fontFamily: {
        sans: ['var(--font-noto-sans-jp)', 'var(--font-space-grotesk)', 'sans-serif'],
      },
      colors: {
        brand: {
          DEFAULT: '#1a1916',
          green:   '#2d7a4f',
          amber:   '#b45309',
        },
      },
    },
  },
  plugins: [],
};
