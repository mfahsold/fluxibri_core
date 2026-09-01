import * as fs from "node:fs";
import * as path from "node:path";
import * as os from "node:os";
import "@earendil-works/pi-coding-agent";

const markerDir = process.env.FLUXIBRI_TEST_PI_SMOKE_MARKER_DIR ?? os.tmpdir();
const markerPath = path.join(markerDir, "pi-extension-smoke.marker");
fs.mkdirSync(path.dirname(markerPath), { recursive: true });
fs.writeFileSync(markerPath, "ok\n");
export default {};
