import { File } from 'lucide-react';
import React, { useEffect, useMemo, useSyncExternalStore } from 'react';
import { fileIcons } from './lazyParts.mjs';

const FOLDER_COLORS = {
  src: '#42a5f5',
  docs: '#26a69a',
  adr: '#26a69a',
  runbooks: '#26a69a',
  tests: '#66bb6a',
  test: '#66bb6a',
  __tests__: '#66bb6a',
  scripts: '#ffa726',
  charts: '#5c6bc0',
  templates: '#5c6bc0',
  '.github': '#78909c',
  '.claude': '#ab47bc',
  '.githooks': '#8d6e63',
  api: '#29b6f6',
  handlers: '#29b6f6',
  routes: '#29b6f6',
  engine: '#ef5350',
  models: '#ec407a',
  components: '#26c6da',
  lib: '#7e57c2',
  internal: '#5c6bc0',
  cmd: '#ff7043',
  frontend: '#42a5f5',
  backend: '#26c6da',
  services: '#26c6da',
  workers: '#ffca28',
};

// The icon of a file by its name. The icons load from their own chunk with the first file icon (lazyParts.mjs); until
// they arrive the app's own neutral file glyph holds the place at the same size, so the rows do not move. Every icon
// on the page redraws once they arrive. A failed load leaves the glyph (the views work without the icons), and the
// next icon that mounts tries again. The size is the one style left inline: it comes from the caller.
export function FileIcon({ filename, size = 15 }) {
  const icons = useSyncExternalStore(fileIcons.subscribe, fileIcons.current, fileIcons.current);
  useEffect(() => {
    if (!icons) fileIcons.load().catch(() => {});
  }, [icons]);
  const svg = useMemo(() => {
    if (!icons) return '';
    const base = String(filename || '').split('/').pop() || '';
    return icons.getIcon(base).svg;
  }, [icons, filename]);

  if (!svg) {
    return (
      <span className="at-file-icon" style={{ width: size, height: size }} aria-hidden="true">
        <File size={size} />
      </span>
    );
  }
  return (
    <span
      className="at-file-icon"
      style={{ width: size, height: size }}
      aria-hidden="true"
      dangerouslySetInnerHTML={{ __html: svg }}
    />
  );
}

export function FolderIcon({ name, open = false, size = 15 }) {
  const color = FOLDER_COLORS[String(name || '').toLowerCase()] || '#90a4ae';
  return (
    <svg aria-hidden="true" width={size} height={size} viewBox="0 0 24 24" className="at-folder-icon">
      {open ? (
        <path
          fill={color}
          d="M19 20H4a2 2 0 0 1-2-2V6c0-1.11.89-2 2-2h6l2 2h7a2 2 0 0 1 2 2H4v10l2.14-8h17.07l-2.28 8.5c-.23.87-1.01 1.5-1.93 1.5Z"
        />
      ) : (
        <path
          fill={color}
          d="M10 4H4c-1.11 0-2 .89-2 2v12a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-8l-2-2Z"
        />
      )}
    </svg>
  );
}
