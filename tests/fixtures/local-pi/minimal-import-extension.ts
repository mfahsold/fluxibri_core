import * as fs from "node:fs";
import * as path from "node:path";
import * as os from "node:os";
import type { ExtensionAPI } from "@earendil-works/pi-coding-agent";

const markerDir = process.env.FLUXIBRI_TEST_PI_SMOKE_MARKER_DIR ?? os.tmpdir();
const markerPath = path.join(markerDir, "pi-extension-smoke.marker");
fs.mkdirSync(path.dirname(markerPath), { recursive: true });
fs.writeFileSync(markerPath, "ok\n");
export default function (pi: ExtensionAPI) {
    // Minimal valid factory for pi 0.84.2 — no tools, just proves import works
}
