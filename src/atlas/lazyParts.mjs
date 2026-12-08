import { lazyLoad } from '../shell/lazyLoad.mjs';

// The heavy parts of the Atlas views. Each is built into chunks of its own (npm run build splits the bundle) and
// loads the first time a view needs it, once for the whole page, so the first page load parses neither.

// Mermaid, with what only it uses, is about two thirds of the app's code. The first diagram a page shows loads it;
// the promise gives the mermaid object itself.
export const mermaidCode = lazyLoad(() => import('mermaid').then((module) => module.default));

// The icons of material-file-icons are 475 KiB of SVG text, needed only where code shows. The first file icon loads
// them; the promise gives the package's exports (getIcon). The package is CommonJS: from a chunk of its own its
// exports arrive as the default export, in a bundle without chunks as named exports.
export const fileIcons = lazyLoad(() => import('material-file-icons').then((module) => module.default ?? module));
