import { spawnSync, execFileSync } from 'node:child_process';
import { mkdirSync } from 'node:fs';
import { join, resolve } from 'node:path';

const directory = resolve('local-data/migration-artifacts');
mkdirSync(directory, { recursive: true });
const binary = join(directory, process.platform === 'win32' ? 'mltd-portal-tests.exe' : 'mltd-portal-tests');
export const portalBinary = binary;
execFileSync('go', ['build', '-trimpath', '-o', binary, './cmd/mltd-portal'], { stdio: 'pipe' });

export async function buildDataMain(args) {
  const result = spawnSync(binary, ['build-data', ...args], { encoding: 'utf8', maxBuffer: 64 * 1024 * 1024 });
  if (result.error) throw result.error;
  if (result.stdout) process.stdout.write(result.stdout);
  if (result.stderr) process.stderr.write(result.stderr);
  return result.status;
}
