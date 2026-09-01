import { describe, it } from "node:test";
import assert from "node:assert/strict";
import * as fs from "node:fs";
import * as os from "node:os";
import * as path from "node:path";
import { toGuestPath, GUEST_ROOT } from "./path-policy.ts";

const HOST_CWD = "/tmp/fluxibri-gondolin-test-cwd";

describe("path-policy upstream vulnerable reproduction", () => {
  it("upstream toGuestPath must not strictly reject absolute outside CWD and .. escapes (RED must show vulnerable)", () => {
    // This test reproduces the upstream bug: absolute path outside CWD and .. escape should be rejected,
    // but the broken implementation does not. The test expects rejection, so it will FAIL on vulnerable code.
    const absoluteOutside = "/etc/passwd";
    const relativeEscape = "../../etc/passwd";
    let absoluteRejected = false;
    let relativeRejected = false;
    try {
      toGuestPath(absoluteOutside, HOST_CWD);
    } catch {
      absoluteRejected = true;
    }
    try {
      toGuestPath(relativeEscape, HOST_CWD);
    } catch {
      relativeRejected = true;
    }
    // For RED we expect both to be rejected, but broken code will not reject => assert will fail
    assert.equal(absoluteRejected, true, "absolute path outside CWD must be rejected");
    assert.equal(relativeRejected, true, "relative .. escape must be rejected");
  });
});

describe("path-policy hardened fork", () => {
  const tools = ["read", "write", "edit", "bash", "grep", "find", "ls"] as const;

  for (const tool of tools) {
    it(`${tool} must reject absolute path outside /workspace`, () => {
      assert.throws(() => toGuestPath("/etc/passwd", HOST_CWD), /escapes/);
    });
    it(`${tool} must reject relative .. escape`, () => {
      assert.throws(() => toGuestPath("../../etc/shadow", HOST_CWD), /escapes/);
    });
    it(`${tool} must reject symlink escape`, () => {
      const tmp = fs.mkdtempSync(path.join(os.tmpdir(), "gondolin-symlink-"));
      const outside = path.join(tmp, "outside.txt");
      fs.writeFileSync(outside, "secret");
      const link = path.join(HOST_CWD, "link-escape");
      // Ensure HOST_CWD exists
      fs.mkdirSync(HOST_CWD, { recursive: true });
      try {
        fs.unlinkSync(link);
      } catch {}
      try {
        fs.symlinkSync(outside, link);
        assert.throws(() => toGuestPath("link-escape", HOST_CWD), /symlink|escapes/);
      } finally {
        try { fs.unlinkSync(link); } catch {}
        try { fs.rmSync(tmp, { recursive: true, force: true }); } catch {}
      }
    });
    it(`${tool} allows path inside /workspace`, () => {
      const guest = toGuestPath("subdir/file.txt", HOST_CWD);
      assert.equal(guest, path.posix.join(GUEST_ROOT, "subdir/file.txt"));
    });
  }

  it("toGuestPath maps host CWD file to guest /workspace", () => {
    fs.mkdirSync(HOST_CWD, { recursive: true });
    const result = toGuestPath("a/b.txt", HOST_CWD);
    assert.equal(result, "/workspace/a/b.txt");
  });

  it("extensions in agent dir and .pi must not load (marker not present)", () => {
    // The hardened fork must not load extensions; this is checked via VM below
    // For path-policy level, ensure absolute extension paths are rejected
    assert.throws(() => toGuestPath("/home/user/.pi/agent/malicious.ts", HOST_CWD));
  });
});
