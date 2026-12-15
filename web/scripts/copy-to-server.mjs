// Copies the built web UI into the server's embed folder.
import { cpSync, rmSync, mkdirSync, writeFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';

const here = dirname(fileURLToPath(import.meta.url));
const src = join(here, '..', 'dist');
const dst = join(here, '..', '..', 'server', 'internal', 'webui', 'dist');
rmSync(dst, { recursive: true, force: true });
mkdirSync(dst, { recursive: true });
cpSync(src, dst, { recursive: true });
writeFileSync(join(dst, '.gitkeep'), '');
console.log(`copied ${src} -> ${dst}`);
