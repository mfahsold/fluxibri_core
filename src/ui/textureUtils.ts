import textures from '$manifest/textures.json';

export const texList = textures.map((p) =>
  p.startsWith('/assets/') ? p : '/assets/' + p.replace(/^\/?static\/?/, '').replace(/^assets\//, '')
);

export function randTextures(): [string, string] {
  const picks = texList
    .filter((f) => f.endsWith('.ktx2'))
    .sort(() => Math.random() - 0.5)
    .slice(0, 2);
  return picks as [string, string];
}
