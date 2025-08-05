import { render } from "@testing-library/svelte";
import { tick } from 'svelte';
import { vi, expect, it, describe } from 'vitest';

vi.mock('$manifest/textures.json', () => ({ default: ['/assets/textures/foo.png'] }));
vi.mock('$manifest/textures_ktx.json', () => ({ default: ['/assets/textures_ktx/foo.ktx2', '/assets/textures_ktx/bar.ktx2'] }));

import PxlDynamicFX, { randTextures } from '$ui/PxlDynamicFX.svelte';
import * as devLogger from '$lib/devLogger';

describe('PxlDynamicFX', () => {
  it.skip('initialises shader worker', async () => {
    // stub OffscreenCanvas support
    (globalThis as any).OffscreenCanvas = class {
      constructor() {}
    };
    if (!('transferControlToOffscreen' in HTMLCanvasElement.prototype)) {
      // jsdom doesn't implement this; provide a stub
      (HTMLCanvasElement.prototype as any).transferControlToOffscreen = function () {
        return new (globalThis as any).OffscreenCanvas();
      };
    }
    const transfer = vi
      .spyOn(HTMLCanvasElement.prototype as any, 'transferControlToOffscreen')
      .mockReturnValue(new (globalThis as any).OffscreenCanvas());
    (globalThis as any).matchMedia = vi.fn().mockReturnValue({ matches: false });

    const postMessage = vi.fn();
    const workerMock = vi.fn().mockImplementation(() => ({ postMessage }));
    const origWorker = (globalThis as any).Worker;
    (globalThis as any).Worker = workerMock;

    render(PxlDynamicFX);
    await tick();
    await tick();
    await tick();

    expect(workerMock).toHaveBeenCalled();
    const url = workerMock.mock.calls[0][0];
    expect(url.toString()).toContain('shader.worker.ts');
    expect(postMessage).toHaveBeenCalled();
    const initMsg = postMessage.mock.calls[0][0];
    expect(initMsg.init.noiseAmp).toBeCloseTo(0.15);

    (globalThis as any).Worker = origWorker;
    transfer.mockRestore();
    delete (globalThis as any).matchMedia;
  });

  it('skips worker when prefers-reduced-motion', async () => {
    (globalThis as any).OffscreenCanvas = class {};
    if (!('transferControlToOffscreen' in HTMLCanvasElement.prototype)) {
      (HTMLCanvasElement.prototype as any).transferControlToOffscreen = function () {
        return new (globalThis as any).OffscreenCanvas();
      };
    }
    (globalThis as any).matchMedia = vi.fn().mockReturnValue({ matches: true });

    const workerMock = vi.fn();
    const origWorker = (globalThis as any).Worker;
    (globalThis as any).Worker = workerMock;

    render(PxlDynamicFX);
    await tick();
    await tick();

    expect(workerMock).not.toHaveBeenCalled();

    (globalThis as any).Worker = origWorker;
    delete (globalThis as any).matchMedia;
  });
});
