import * as path from "node:path";
import * as fs from "node:fs";

export const GUEST_ROOT = "/workspace";

/**
 * Convert a host path to its guest /workspace equivalent after strict validation.
 * Rejects:
 *  - absolute paths outside host CWD
 *  - relative .. escapes
 *  - symlink escapes (symlink whose realpath leaves host CWD, or parent dir symlink)
 */
export function toGuestPath(requested: string, hostCwd: string): string {
  if (typeof requested !== "string" || requested.length === 0) {
    throw new Error("path escapes host CWD: empty path");
  }
  if (requested.includes("\0")) {
    throw new Error("path escapes host CWD: NUL byte");
  }
  if (requested.includes("\n") || requested.includes("\r") || requested.includes("\t")) {
    throw new Error("path escapes host CWD: control character");
  }

  // Normalize hostCwd
  const normalizedCwd = path.posix.normalize(hostCwd);
  if (!path.posix.isAbsolute(normalizedCwd)) {
    throw new Error("hostCwd must be absolute");
  }

  let hostAbs: string;
  if (path.posix.isAbsolute(requested)) {
    hostAbs = path.posix.normalize(requested);
  } else {
    // Resolve relative against hostCwd
    hostAbs = path.posix.resolve(normalizedCwd, requested);
    hostAbs = path.posix.normalize(hostAbs);
  }

  // Reject absolute outside CWD and .. escapes by prefix check
  const cwdPrefix = normalizedCwd.endsWith("/") ? normalizedCwd : normalizedCwd + "/";
  if (hostAbs !== normalizedCwd && !hostAbs.startsWith(cwdPrefix)) {
    throw new Error(`path escapes host CWD: ${requested} -> ${hostAbs} escapes ${normalizedCwd}`);
  }

  // Symlink escape detection: walk from hostAbs up to CWD and check each component
  // For existing files, realpath would reveal symlink target outside CWD.
  // For non-existent files, check parent directories that exist.

  const checkSymlinkEscape = (p: string): void => {
    try {
      const st = fs.lstatSync(p);
      if (st.isSymbolicLink()) {
        const real = fs.realpathSync(p);
        const realNorm = path.posix.normalize(real);
        if (realNorm !== normalizedCwd && !realNorm.startsWith(cwdPrefix)) {
          throw new Error(`path escapes host CWD: symlink ${p} -> ${real} escapes ${normalizedCwd}`);
        }
      }
    } catch (e) {
      if ((e as Error).message.includes("escapes")) throw e;
      // ENOENT is ok - file does not exist yet, check parent
    }
  };

  // Check the target itself if it exists (or its parent if not)
  let toCheck = hostAbs;
  // If hostAbs does not exist, check its parent chain
  let exists = false;
  try {
    fs.lstatSync(hostAbs);
    exists = true;
  } catch {
    exists = false;
  }
  if (exists) {
    checkSymlinkEscape(hostAbs);
  }

  // Walk parent components from hostAbs's parent up to CWD
  let current = path.posix.dirname(hostAbs);
  while (current.length >= normalizedCwd.length) {
    // Only check prefixes that are inside or equal to CWD
    if (current === normalizedCwd || current.startsWith(cwdPrefix)) {
      try {
        const st = fs.lstatSync(current);
        if (st.isSymbolicLink()) {
          const real = fs.realpathSync(current);
          const realNorm = path.posix.normalize(real);
          if (realNorm !== normalizedCwd && !realNorm.startsWith(cwdPrefix)) {
            throw new Error(`path escapes host CWD: symlink parent ${current} -> ${real} escapes`);
          }
        }
      } catch (e) {
        if ((e as Error).message.includes("escapes")) throw e;
      }
    }
    if (current === normalizedCwd) break;
    const next = path.posix.dirname(current);
    if (next === current) break;
    current = next;
  }

  const rel = path.posix.relative(normalizedCwd, hostAbs);
  // relative may be "" for exact CWD
  if (rel === "") {
    return GUEST_ROOT;
  }
  // Ensure rel does not contain .. after relative (should already be caught)
  if (rel.split("/").includes("..")) {
    throw new Error(`path escapes host CWD: relative ${rel} contains ..`);
  }
  return path.posix.join(GUEST_ROOT, rel);
}

export function isPathAllowed(requested: string, hostCwd: string): boolean {
  try {
    toGuestPath(requested, hostCwd);
    return true;
  } catch {
    return false;
  }
}
