/*───────────────────────────────────────────────────────────────────────────────
  Unified Worker Message Contracts  ·  Rev 2025‑05‑02

  ▶ shader.worker.ts – neon-glitter pixel shader background
  ▶ leaf.worker.ts   – floating jungle leaves

  Keep this declaration in **sync** with both workers + PxlDynamicFX.svelte
──────────────────────────────────────────────────────────────────────────────*/

export interface CanvasPayload {
canvas: OffscreenCanvas;
width: number;
height: number;
dpr?: number; // only needed for leaf.worker
}

/*━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━┓
  1 · Shader‑Worker Contracts
┗━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━*/
export namespace Shader {
/*──── Shared FX Params ────*/
export interface FXKnobs {
swirlPhase?: number; // 0…2π
swirlAmp?: number;   // 0.2…0.45
noiseAmp?: number;  // 0…0.3
hueSpeed?: number;
chromaShift?: number;
zoomAmp?: number;
parallaxAmp?: number;
vignette?: number;
dither?: number;
sparkle?: number;
flipY?: boolean;
}

/*──── Initial Payload ─────*/
export interface Init extends CanvasPayload, FXKnobs {
textures: [string | null, string | null];  // ≤ 2 URLs
speed: number;
opacity: number;
tileScale: number;
glitter: number;
debug?: boolean;
}

/*──── Runtime Update ──────*/
export interface Update extends Partial<Omit<Init, 'textures'>> {
nextNow?: boolean;
textures?: [string | null, string | null];
}

export interface Resize {
w: number;
h: number;
}
}

