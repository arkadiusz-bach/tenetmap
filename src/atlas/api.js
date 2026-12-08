async function req(url, init) {
  const res = await fetch(url, {
    headers: { 'Content-Type': 'application/json', ...(init?.headers || {}) },
    ...init,
  });
  if (!res.ok) {
    const txt = await res.text();
    let msg = txt;
    try {
      const parsed = JSON.parse(txt);
      if (parsed?.error) msg = parsed.error;
    } catch {
      // plain text
    }
    throw new Error(msg || `HTTP ${res.status}`);
  }
  return res.json();
}

function withBranch(params, branch) {
  if (branch) params.set('branch', branch);
  return params;
}

export const atlasApi = {
  getRepo: (projectId, branch = '') => {
    const p = withBranch(new URLSearchParams({ project: projectId }), branch);
    return req(`/api/atlas/repo?${p}`);
  },
  listBranches: (projectId) =>
    req(`/api/atlas/branches?project=${encodeURIComponent(projectId)}`),
  bindRepo: (projectId, rootPath, autoIndex = true, branch = '') =>
    req('/api/atlas/repo', {
      method: 'POST',
      body: JSON.stringify({
        project_id: projectId,
        root_path: rootPath,
        branch: branch || undefined,
        auto_index: autoIndex,
      }),
    }),
  reindex: (projectId, branch = '', worktreePath = '') =>
    req('/api/atlas/index', {
      method: 'POST',
      body: JSON.stringify({
        project_id: projectId,
        branch: branch || undefined,
        worktree_path: worktreePath || undefined,
      }),
    }),
  listFiles: (projectId, opts = {}) => {
    const p = withBranch(new URLSearchParams({ project: projectId }), opts.branch);
    if (opts.pathPrefix) p.set('path_prefix', opts.pathPrefix);
    if (opts.language) p.set('language', opts.language);
    return req(`/api/atlas/files?${p}`);
  },
  getFile: (projectId, path, branch = '') => {
    const p = withBranch(new URLSearchParams({ project: projectId, path }), branch);
    return req(`/api/atlas/file?${p}`);
  },
  searchCode: (projectId, q, opts = {}) => {
    const p = withBranch(new URLSearchParams({ project: projectId, q }), opts.branch);
    if (opts.regex) p.set('regex', 'true');
    if (opts.pathPrefix) p.set('path_prefix', opts.pathPrefix);
    if (opts.language) p.set('language', opts.language);
    if (opts.limit) p.set('limit', String(opts.limit));
    return req(`/api/atlas/code/search?${p}`);
  },
  findSymbols: (projectId, opts = {}) => {
    const p = withBranch(new URLSearchParams({ project: projectId }), opts.branch);
    if (opts.q) p.set('q', opts.q);
    if (opts.kind) p.set('kind', opts.kind);
    if (opts.pathPrefix) p.set('path_prefix', opts.pathPrefix);
    if (opts.exportedOnly) p.set('exported', 'true');
    if (opts.limit) p.set('limit', String(opts.limit));
    return req(`/api/atlas/code/symbols?${p}`);
  },
  getOutline: (projectId, path, branch = '') => {
    const p = withBranch(new URLSearchParams({ project: projectId, path }), branch);
    return req(`/api/atlas/code/outline?${p}`);
  },
  getSlice: (projectId, path, start = 1, end = 85, branch = '') => {
    const p = withBranch(
      new URLSearchParams({
        project: projectId,
        path,
        start: String(start),
        end: String(end),
      }),
      branch,
    );
    return req(`/api/atlas/code/slice?${p}`);
  },
  getRepoMap: (projectId, opts = {}) => {
    const p = withBranch(new URLSearchParams({ project: projectId }), opts.branch);
    if (opts.pathPrefix) p.set('path_prefix', opts.pathPrefix);
    if (opts.focusPaths?.length) p.set('focus', opts.focusPaths.join(','));
    if (opts.maxTokens) p.set('max_tokens', String(opts.maxTokens));
    return req(`/api/atlas/code/repomap?${p}`);
  },
  findReferences: (projectId, symbol, opts = {}) => {
    const p = withBranch(new URLSearchParams({ project: projectId, symbol }), opts.branch);
    if (opts.pathPrefix) p.set('path_prefix', opts.pathPrefix);
    if (opts.limit) p.set('limit', String(opts.limit));
    return req(`/api/atlas/code/references?${p}`);
  },
  getDiff: (projectId, baseBranch, targetBranch) => {
    const p = new URLSearchParams({ project: projectId, base_branch: baseBranch, target_branch: targetBranch });
    return req(`/api/atlas/code/diff?${p}`);
  },
  listAnchors: (projectId, targetType = '', targetId = '') => {
    const p = new URLSearchParams({ project: projectId });
    if (targetType) p.set('target_type', targetType);
    if (targetId) p.set('target_id', targetId);
    return req(`/api/atlas/anchors?${p}`);
  },
  upsertAnchor: (body) => req('/api/atlas/anchors', { method: 'POST', body: JSON.stringify(body) }),
  deleteAnchor: (projectId, id) =>
    req('/api/atlas/anchors/delete', { method: 'POST', body: JSON.stringify({ projectId, id }) }),
  getDependencyGraph: (projectId, pathPrefix = '', maxNodes = 40, branch = '') => {
    const p = withBranch(new URLSearchParams({ project: projectId, max_nodes: String(maxNodes) }), branch);
    if (pathPrefix) p.set('path_prefix', pathPrefix);
    return req(`/api/atlas/graphs/dependencies?${p}`);
  },
  getClassDiagram: (projectId, pathPrefix = '', maxNodes = 28, branch = '') => {
    const p = withBranch(new URLSearchParams({ project: projectId, max_nodes: String(maxNodes) }), branch);
    if (pathPrefix) p.set('path_prefix', pathPrefix);
    return req(`/api/atlas/graphs/classes?${p}`);
  },
  getCallGraph: (projectId, symbol, opts = {}) => {
    const p = withBranch(new URLSearchParams({ project: projectId, symbol }), opts.branch);
    if (opts.depth) p.set('depth', String(opts.depth));
    if (opts.maxNodes) p.set('max_nodes', String(opts.maxNodes));
    return req(`/api/atlas/graphs/calls?${p}`);
  },
  listCommits: (projectId, limit = 25, branch = '') => {
    const p = withBranch(new URLSearchParams({ project: projectId, limit: String(limit) }), branch);
    return req(`/api/atlas/commits?${p}`);
  },
  searchAll: (projectId, q, branch = '') => {
    const p = withBranch(new URLSearchParams({ q }), branch);
    if (projectId) p.set('project', projectId);
    return req(`/api/atlas/search?${p}`);
  },
  listArtifacts: (projectId, kind = '') => {
    const p = new URLSearchParams({ project: projectId });
    if (kind) p.set('kind', kind);
    return req(`/api/atlas/artifacts?${p}`);
  },
  getArtifact: (projectId, slug) =>
    req(`/api/atlas/artifact?project=${encodeURIComponent(projectId)}&slug=${encodeURIComponent(slug)}`),
  publishArtifact: (body) =>
    req('/api/atlas/artifacts', { method: 'POST', body: JSON.stringify(body) }),
  listMemories: (projectId, scope = '') => {
    const p = new URLSearchParams({ project: projectId });
    if (scope) p.set('scope', scope);
    return req(`/api/atlas/memories?${p}`);
  },
  getWikiGraph: (projectId, scope = '', branch = '') => {
    const p = withBranch(new URLSearchParams({ project: projectId }), branch);
    if (scope) p.set('scope', scope);
    return req(`/api/atlas/wiki/graph?${p}`);
  },
  searchWiki: (projectId, q, branch = '') => {
    const p = withBranch(new URLSearchParams({ project: projectId, q }), branch);
    return req(`/api/atlas/wiki/search?${p}`);
  },
};
