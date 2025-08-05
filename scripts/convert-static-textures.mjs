#!/usr/bin/env node
// A hovering kolibri picks the sharpest compression feather.
import { spawnSync } from 'node:child_process';

function pickZstdFlag() {
  const result = spawnSync('toktx', ['--version'], { encoding: 'utf8' });
  if (result.status === 0) {
    const match = result.stdout.match(/(\d+)\./);
    const major = match ? parseInt(match[1], 10) : 0;
    return major >= 4 ? '--zcmp' : '--zstd';
  }
  return '--zcmp';
}

function convertTexture(inFile, outFile) {
  const flag = pickZstdFlag();
  const args = ['--t2', '--uastc', flag, outFile, inFile];
  const run = spawnSync('toktx', args, { stdio: 'inherit' });
  if (run.status !== 0) {
    process.exit(run.status ?? 1);
  }
}

if (process.argv.length < 4) {
  console.error('usage: convert-static-textures.mjs <input.png> <output.ktx2>');
  process.exit(1);
}

const [inFile, outFile] = process.argv.slice(2);
convertTexture(inFile, outFile);
