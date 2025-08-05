<script lang="ts">
import { randTextures } from './textureUtils';
export { randTextures } from './textureUtils';

/**********************************************************************
 *  PxlDynamicFX.svelte · GPU Shader-Overlay · Rev 2025-05-03
 *  – fix: texture paths use /assets/… instead of /static/assets/…
 *********************************************************************/
import { onMount, tick } from 'svelte';
import { debug as debugStore } from '$lib/debugStore';
import { warn } from '$lib/devLogger';

type FXOpts = {
  hueSpeed?: number;
  chromaShift?: number;
  zoomAmp?: number;
  parallaxAmp?: number;
  vignette?: number;
  dither?: number;
  sparkle?: number;
  glitter?: number;
  noiseAmp?: number;
  flipY?: boolean;
};
const DEFAULT_FX: Required<FXOpts> = {
  hueSpeed: 0.02,
  chromaShift: 0,
  zoomAmp: 0.015,
  parallaxAmp: 0.04,
  vignette: 0.4,
  dither: 1 / 255,
  sparkle: 0,
  glitter: 0,
  noiseAmp: 0.15,
  flipY: false
};

export let opacity = 0.85;
export let speed = 1;
export let tileScale = 1;
export let fx: Partial<FXOpts> = {};
export let debug = false;

let hostDiv!: HTMLDivElement;
let canvas!: HTMLCanvasElement;
let worker: Worker | null = null;

let activeFX = { ...DEFAULT_FX, ...fx };
let actualSpeed = speed;

$: if (hostDiv) hostDiv.style.opacity = opacity.toString();
$: actualSpeed += (speed - actualSpeed) * 0.12;
$: if (worker) {
  worker.postMessage({ update: { speed: actualSpeed, opacity, tileScale, ...activeFX } });
}

onMount(async () => {
  await tick();
  try {
    const off = (canvas as any).transferControlToOffscreen?.();
    const textures = randTextures();
    worker = new Worker(new URL('$lib/workers/shader.worker.ts', import.meta.url), { type: 'module' });
    if (off) {
      worker.postMessage(
        {
          init: {
            canvas: off,
            width: canvas.clientWidth,
            height: canvas.clientHeight,
            textures,
            speed: actualSpeed,
            opacity,
            tileScale,
            glitter: activeFX.glitter,
            ...activeFX
          }
        },
        [off]
      );
    }
  } catch (e) {
    warn('PxlDynamicFX', (e as Error).message);
  }
});
</script>

<div bind:this={hostDiv} style="opacity: {opacity}">
  <canvas bind:this={canvas}></canvas>
</div>
