// The page of a built game with the host's script in it, for looking at games in a browser.
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

const here = fileURLToPath(new URL('.', import.meta.url));
const host = readFileSync(`${here}../shared/games/host.js`, 'utf8');

/** A file of the package of a game. */
function file(key, name) {
  const tar = readFileSync(`${here}../server/internal/games/builtin/${key}.tar`);
  for (let at = 0; tar[at]; ) {
    const size = parseInt(tar.subarray(at + 124, at + 135).toString(), 8);
    if (tar.subarray(at, at + 100).toString().split('\0')[0] === name) return tar.subarray(at + 512, at + 512 + size);
    at += 512 + Math.ceil(size / 512) * 512;
  }
  throw new Error(`${key} has no ${name}`);
}

export const page = (key) => file(key, 'index.html').toString().replace('<head>', () => `<head><script>${host}</script>`);
