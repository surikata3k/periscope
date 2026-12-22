// Renders the SVG icons in build/icons to the PNGs the build uses.
// Usage: cd scripts && npm install && node render-icons.mjs
import { Resvg } from '@resvg/resvg-js';
import { readFileSync, writeFileSync } from 'node:fs';

const root = new URL('../build/', import.meta.url);
const render = (svg, out, size) => {
  const png = new Resvg(readFileSync(new URL('icons/' + svg, root)), { fitTo: { mode: 'width', value: size } }).render().asPng();
  writeFileSync(new URL(out, root), png);
  console.log(`${out} (${size}px)`);
};

render('appicon.svg', 'appicon.png', 1024);
render('tray.svg', 'tray.png', 64);
render('tray-update.svg', 'tray-update.png', 64);
render('appicon.svg', '../docs/assets/icon-256.png', 256);
