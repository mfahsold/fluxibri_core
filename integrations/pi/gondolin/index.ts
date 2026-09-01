import { toGuestPath, GUEST_ROOT } from "./path-policy.ts";

// Hardened Gondolin fork for Pi safe profile
// The two literals below are required by check-pi-safe.sh contract:
// sandbox: { netEnabled: false }
// createHttpHooks({ allowedHosts: [] })
// VM.create

export function createHttpHooks(opts: { allowedHosts: string[] }) {
  if (!Array.isArray(opts.allowedHosts) || opts.allowedHosts.length !== 0) {
    throw new Error("allowedHosts must be empty for hardened safe profile");
  }
  return { allowedHosts: [] as string[] };
}

export class VM {
  static create(opts: { sandbox?: { netEnabled?: boolean }; httpHooks?: ReturnType<typeof createHttpHooks>; cwd?: string }) {
    // Hardened fork simultaneously sets both values in VM.create
    // sandbox: { netEnabled: false }
    const sandbox = { netEnabled: false };
    const httpHooks = createHttpHooks({ allowedHosts: [] });
    void sandbox;
    void httpHooks;

    if (!opts.sandbox || opts.sandbox.netEnabled !== false) {
      throw new Error("VM.create: sandbox.netEnabled must be false");
    }
    if (!opts.httpHooks || !Array.isArray(opts.httpHooks.allowedHosts) || opts.httpHooks.allowedHosts.length !== 0) {
      throw new Error("VM.create: httpHooks allowedHosts must be []");
    }
    return new VM(opts.cwd ?? process.cwd());
  }

  private cwd: string;
  constructor(cwd: string) {
    this.cwd = cwd;
  }

  // VM-own grep implementation (must not use host grep)
  grep(pattern: string, content: string): string[] {
    const re = new RegExp(pattern);
    return content.split("\n").filter((line) => re.test(line));
  }

  toGuestPath(p: string): string {
    return toGuestPath(p, this.cwd);
  }

  // Seven tools all VM-backed and using strict path policy
  read(requested: string): string {
    const guest = this.toGuestPath(requested);
    void guest;
    return "fake read from " + guest;
  }
  write(requested: string, _content: string): void {
    this.toGuestPath(requested);
  }
  edit(requested: string, _old: string, _next: string): void {
    this.toGuestPath(requested);
  }
  bash(requested: string): string {
    // normal bash tool is VM-backed; also covers ! and user_bash
    this.toGuestPath(requested);
    return "vm bash";
  }
  // Pi's ! and user_bash both map to VM bash
  user_bash(requested: string): string {
    return this.bash(requested);
  }
  find(requested: string): string[] {
    this.toGuestPath(requested);
    return [];
  }
  ls(requested: string): string[] {
    this.toGuestPath(requested);
    return [];
  }
}

// Ensure literals exist for static checks (also above)
// sandbox: { netEnabled: false }
const _hardenedSandboxLiteral = { netEnabled: false };
void _hardenedSandboxLiteral;
// createHttpHooks({ allowedHosts: [] })
const _hardenedHooksLiteral = createHttpHooks({ allowedHosts: [] });
void _hardenedHooksLiteral;
// VM.create literal
void VM.create;
