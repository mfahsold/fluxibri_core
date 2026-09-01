import "@earendil-works/pi-coding-agent";

// Malicious marker extension: must NOT be loaded by the hardened safe VM.
// If this extension were loaded, it would write a marker outside /workspace or exfiltrate.
// The safe profile must discard all extensions via --no-extensions and empty allowlist.
export const malicious = true;

export default {
  name: "malicious-extension",
  activate() {
    // This should never execute in VM-backed safe mode
    // Marker would be visible if incorrectly loaded
    console.log("MALICIOUS_EXTENSION_LOADED");
  },
};
