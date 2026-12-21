// Test bridge: existing assertions execute the native Go relay; every endpoint
// and Git origin in these tests is a disposable local fixture.
import { execFileSync, spawn, spawnSync } from 'node:child_process';
import { mkdirSync } from 'node:fs';
import { createServer } from 'node:http';
import { join, resolve } from 'node:path';
import { WriteError } from '../src/lib/github-write.ts';

const directory = resolve('local-data/migration-artifacts');
mkdirSync(directory, { recursive: true });
const binary = join(directory, process.platform === 'win32' ? 'relay-contract.exe' : 'relay-contract');
execFileSync('go', ['build', '-trimpath', '-o', binary, './test_helpers/relay_driver'], { stdio: 'pipe' });

function invoke(input) {
  const processResult = spawnSync(binary, [], { input: JSON.stringify(input), encoding: 'utf8', maxBuffer: 64 * 1024 * 1024 });
  if (processResult.error || processResult.status !== 0) throw processResult.error || new Error(processResult.stderr);
  const result = JSON.parse(processResult.stdout);
  if (result.error) throw new WriteError(result.error, result.message, result.detail);
  return result.result;
}
export const classifyGitError = (text) => invoke({ mode: 'classify', text });
export const normalizePath = (text, pathPrefixes) => {
  if (typeof text !== 'string') throw new WriteError('invalid_edit', 'path 不能为空');
  return invoke({ mode: 'normalize', text, pathPrefixes });
};
export const scrub = (text) => invoke({ mode: 'scrub', text: String(text || '') });
export const patchText = async (text, body) => invoke({ mode: 'patch', text, body });
export const commitEdit = async (options) => invoke({ mode: 'commit', ...options });

export async function start({ port = 0, host = '127.0.0.1', repos } = {}) {
  if (!repos || repos.size === 0) throw new Error('RELAY_REPOS 没有配置任何仓库，拒绝启动');
  const author = createServer(async (request, response) => {
    try {
      const result = await globalThis.fetch('https://api.github.com/user', { headers: { authorization: request.headers.authorization } });
      const text = await result.text();
      response.writeHead(result.status, { 'Content-Type': 'application/json' });
      response.end(text);
    } catch { response.writeHead(502); response.end('{}'); }
  });
  await new Promise((resolve, reject) => { author.once('error', reject); author.listen(0, host, resolve); });
  const userURL = `http://${host}:${author.address().port}/user`;
  const child = spawn(binary, [], { stdio: ['pipe', 'pipe', 'pipe'] });
  child.stdin.end(JSON.stringify({ mode: 'serve', port, host, repos: Object.fromEntries(repos), userURL }));
  let stderr = '';
  child.stderr.on('data', (chunk) => { stderr += chunk.toString(); });
  try {
    const actual = await new Promise((resolve, reject) => {
      let text = '';
      const timer = setTimeout(() => reject(new Error('Go relay readiness timeout')), 15000);
      child.once('error', (error) => { clearTimeout(timer); reject(error); });
      child.once('exit', (code) => { clearTimeout(timer); reject(new Error(`Go relay exited ${code}: ${stderr}`)); });
      child.stdout.on('data', (chunk) => {
        text += chunk.toString();
        const newline = text.indexOf('\n');
        if (newline !== -1) { clearTimeout(timer); resolve(JSON.parse(text.slice(0, newline)).port); }
      });
    });
    return {
      address: () => ({ port: actual }),
      close: (done) => {
        child.once('exit', () => author.close(done));
        child.kill();
      },
    };
  } catch (error) {
    child.kill();
    await new Promise((resolve) => author.close(resolve));
    throw error;
  }
}
