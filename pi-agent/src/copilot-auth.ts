import { accessSync, constants, mkdirSync } from 'node:fs';
import { dirname, isAbsolute } from 'node:path';

export function copilotAuthPath(): string {
  const path = process.env.PI_AUTH_PATH;
  if (!path || !isAbsolute(path)) throw new Error('PI_AUTH_PATH must be an absolute path for GitHub Copilot');
  const dir = dirname(path);
  mkdirSync(dir, { recursive: true, mode: 0o700 });
  accessSync(dir, constants.R_OK | constants.W_OK | constants.X_OK);
  return path;
}
