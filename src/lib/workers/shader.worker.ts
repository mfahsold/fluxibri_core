import * as THREE from 'three';
import { KTX2Loader } from 'three/examples/jsm/loaders/KTX2Loader.js';
import { warn } from '$lib/devLogger';
import type { Shader } from '../../worker';

let DEBUG = false;

const ktx2 = new KTX2Loader();

function blankTexture(flipY: boolean): THREE.Texture {
  const tex = new THREE.Texture();
  tex.needsUpdate = true;
  tex.flipY = flipY;
  return tex;
}

async function smartLoad(url: string, flipY: boolean): Promise<THREE.Texture> {
  if (url.endsWith('.ktx2')) {
    const pngUrl = url.replace(/\.ktx2$/, '.png');
    try {
      return await ktx2.loadAsync(url);
    } catch (err) {
      warn('shader.worker', `KTX2 load failed: ${(err as Error).message} → ${url}`);
      try {
        const tex = await new THREE.TextureLoader().loadAsync(pngUrl);
        tex.flipY = flipY;
        tex.needsUpdate = true;
        return tex;
      } catch (pngErr) {
        warn('shader.worker', `PNG fallback failed: ${(pngErr as Error).message} → ${pngUrl}`);
        return blankTexture(flipY);
      }
    }
  } else {
    try {
      const tex = await new THREE.TextureLoader().loadAsync(url);
      tex.flipY = flipY;
      tex.needsUpdate = true;
      return tex;
    } catch (e) {
      warn('shader.worker', `Texture load failed: ${(e as Error).message} → ${url}`);
      return blankTexture(flipY);
    }
  }
}

async function loadTextures(paths: (string | null)[], flipY: boolean): Promise<[THREE.Texture, THREE.Texture]> {
  const tex1 = paths[0] ? await smartLoad(paths[0], flipY) : blankTexture(flipY);
  const tex2 = paths[1] ? await smartLoad(paths[1], flipY) : blankTexture(flipY);
  return [tex1, tex2];
}

/* ╭── Shader Runtime State ───────────────────────────────────────╮ */
let renderer!: THREE.WebGLRenderer;
let uniforms!: Record<string, THREE.IUniform>;
let clock: THREE.Clock;
let time = 0;
let speedGlobal = 1;

/* ╭── Shader Builder (GL2 or GL1) ────────────────────────────────╮ */
function buildShaders(useGL2: boolean) {
  const COMMON = `uniform float u_time,u_tileScale,u_opacity,u_glitter;
uniform float u_swirlPhase,u_swirlAmp,u_zoomAmp,u_hueSpeed;
uniform float u_chromaShift,u_parallaxAmp,u_vignette;
uniform float u_dither,u_sparkle,u_flipY;
uniform sampler2D u_texture1,u_texture2;
uniform vec2 u_res;`;
  const NOISE = `
vec3 mod289(vec3 x){return x-floor(x*(1.0/289.0))*289.0;}
vec4 mod289(vec4 x){return x-floor(x*(1.0/289.0))*289.0;}
vec4 permute(vec4 x){return mod289(((x*34.0)+1.0)*x);}
vec4 taylorInvSqrt(vec4 r){return 1.79284291400159-0.85373472095314*r;}
float snoise(vec3 v){
  const vec2 C=vec2(1.0/6.0,1.0/3.0);
  const vec4 D=vec4(0.0,0.5,1.0,2.0);
  vec3 i=floor(v+dot(v,C.yyy));
  vec3 x0=v-i+dot(i,C.xxx);
  vec3 g=step(x0.yzx,x0.xyz);
  vec3 l=1.0-g;
  vec3 i1=min(g.xyz,l.zxy);
  vec3 i2=max(g.xyz,l.zxy);
  vec3 x1=x0-i1+C.xxx;
  vec3 x2=x0-i2+C.yyy;
  vec3 x3=x0-D.yyy;
  i=mod289(i);
  vec4 p=permute(permute(permute(
           i.z+vec4(0.0,i1.z,i2.z,1.0))
         + i.y+vec4(0.0,i1.y,i2.y,1.0))
         + i.x+vec4(0.0,i1.x,i2.x,1.0));
  float n_=0.142857142857;
  vec3 ns=n_*D.wyz-D.xzx;
  vec4 j=p-49.0*floor(p*ns.z*ns.z);
  vec4 x_=floor(j*ns.z);
  vec4 y_=floor(j-7.0*x_);
  vec4 x=x_*ns.x+ns.y;
  vec4 y=y_*ns.x+ns.y;
  vec4 h=1.0-abs(x)-abs(y);
  vec4 b0=vec4(x.xy,y.xy);
  vec4 b1=vec4(x.zw,y.zw);
  vec4 s0=floor(b0)*2.0+1.0;
  vec4 s1=floor(b1)*2.0+1.0;
  vec4 sh=-step(h,vec4(0.0));
  vec4 a0=b0.xzyw+s0.xzyw*sh.xxyy;
  vec4 a1=b1.xzyw+s1.xzyw*sh.zzww;
  vec3 p0=vec3(a0.xy,h.x);
  vec3 p1=vec3(a0.zw,h.y);
  vec3 p2=vec3(a1.xy,h.z);
  vec3 p3=vec3(a1.zw,h.w);
  vec4 norm=taylorInvSqrt(vec4(dot(p0,p0),dot(p1,p1),dot(p2,p2),dot(p3,p3)));
  p0*=norm.x;
  p1*=norm.y;
  p2*=norm.z;
  p3*=norm.w;
  vec4 m=max(0.6-vec4(dot(x0,x0),dot(x1,x1),dot(x2,x2),dot(x3,x3)),0.0);
  m=m*m;
  return 42.0*dot(m*m,vec4(dot(p0,x0),dot(p1,x1),dot(p2,x2),dot(p3,x3)));
}`;
  const VS = useGL2
    ? `in vec3 position; in vec2 uv; out vec2 vUv; uniform float u_time,u_noiseAmp; ${NOISE} void main(){vUv=uv;vec3 pos=position;float n=snoise(vec3(uv*3.0,u_time*0.1));pos.z+=n*u_noiseAmp;gl_Position=vec4(pos,1.0);}`
    : `attribute vec3 position; attribute vec2 uv; varying vec2 vUv; uniform float u_time,u_noiseAmp; ${NOISE} void main(){vUv=uv;vec3 pos=position;float n=snoise(vec3(uv*3.0,u_time*0.1));pos.z+=n*u_noiseAmp;gl_Position=vec4(pos,1.0);}`;

  const FS_HEAD = useGL2
    ? `precision mediump float;\n${COMMON}\nin vec2 vUv; out vec4 fragColor;\n#define TX1(p) texture(u_texture1,(p))\n#define TX2(p) texture(u_texture2,(p))`
    : `precision mediump float;\n${COMMON}\nvarying vec2 vUv;\n#define fragColor gl_FragColor\n#define TX1(p) texture2D(u_texture1,(p))\n#define TX2(p) texture2D(u_texture2,(p))`;

  const HSV = `vec3 rgb2hsv(vec3 c){vec4 K=vec4(0.,-1./3.,2./3.,-1.);
vec4 p=mix(vec4(c.bg,K.wz),vec4(c.gb,K.xy),step(c.b,c.g));
vec4 q=mix(vec4(p.xyw,c.r),vec4(c.r,p.yzx),step(p.x,c.r));
float d=q.x-min(q.w,q.y),e=1e-10;
return vec3(abs(q.z+(q.w-q.y)/(6.*d+e)), d/(q.x+e), q.x);}
vec3 hsv2rgb(vec3 c){vec3 p=abs(fract(c.xxx+vec3(0.,2./3.,1./3.))*6.-3.);
return c.z*mix(vec3(1.),clamp(p-1.,0.,1.),c.y);}`;

  const FS_BODY = `${HSV}
 float hash(vec2 p){return fract(sin(dot(p,vec2(41.,289.)))*1e4);}
 vec2 rot(vec2 p,float a){return mat2(cos(a),-sin(a),sin(a),cos(a))*p;}
 void main(){
  vec2 uv = vUv * u_tileScale;
  float t = u_time * .5;
  uv.y = mix(uv.y, 1.0 - uv.y, u_flipY);
  vec2 uv2 = uv;
  uv2 += vec2(sin(t + uv.y), cos(t + uv.x)) * u_swirlAmp;
  vec4 tex1 = TX1(uv2);
  vec4 tex2 = TX2(uv2);
  float mixVal = .5 + .5 * sin(t + u_swirlPhase);
  vec4 tex = mix(tex1, tex2, mixVal);
  float glitter = u_glitter * hash(uv * 10.0 + t);
  tex.rgb += glitter;
  fragColor = vec4(tex.rgb, tex.a * u_opacity);
 }`;

  const vertexShader = VS;
  const fragmentShader = `${FS_HEAD}\n${FS_BODY}`;

  return {
    vertex: vertexShader,
    fragment: fragmentShader,
    glslVersion: useGL2 ? THREE.GLSL3 : undefined
  };
}

/* ╭── Animation Loop ─────────────────────────────────────────────╮ */
function run(scene: THREE.Scene, cam: THREE.Camera): void {
  clock = new THREE.Clock();
  const step = () => {
    time += clock.getDelta() * speedGlobal;
    uniforms.u_time.value = time;
    renderer.render(scene, cam);
    requestAnimationFrame(step);
  };
  requestAnimationFrame(step);
}

/* ╭── Broker: Message Handling (init/update/resize) ─────────────╮ */
self.onmessage = async (e: MessageEvent<Shader.Msg>) => {
  const msg = e.data;

  if ('debug' in msg) {
    DEBUG = msg.debug;
    return;
  }

  if ('resize' in msg && uniforms) {
    renderer.setSize(msg.resize.w, msg.resize.h, false);
    uniforms.u_res.value.set(msg.resize.w, msg.resize.h);
    return;
  }

  if ('update' in msg && uniforms) {
    await applyUpdate(msg.update);
    return;
  }

  if ('init' in msg) {
    const def = { flipY: false, noiseAmp: 0.15, ...msg.init };
    speedGlobal = def.speed;

    const gl2 = def.canvas.getContext('webgl2', { alpha: true }) as WebGL2RenderingContext | null;
    let gl: WebGL2RenderingContext | WebGLRenderingContext | null = gl2;
    let version: 1 | 2 | null = gl2 ? 2 : null;
    if (!gl2) {
      gl = def.canvas.getContext('webgl', { alpha: true }) as WebGLRenderingContext | null;
      if (gl) version = 1;
    }
    if (!gl) {
      self.postMessage({ error: 'no-webgl' });
      return;
    }
    renderer = new THREE.WebGLRenderer({ canvas: def.canvas, context: gl as any });
    renderer.setPixelRatio(((self as any).devicePixelRatio ?? 1));
    renderer.setSize(def.width, def.height, false);
    ktx2.detectSupport(renderer);

    const [t1, t2] = await loadTextures(def.textures, def.flipY);

    uniforms = {
      u_time: { value: 0 },
      u_texture1: { value: t1 },
      u_texture2: { value: t2 },
      u_tileScale: { value: def.tileScale },
      u_glitter: { value: def.glitter },
      u_swirlPhase: { value: def.swirlPhase ?? Math.random() * Math.PI * 2 },
      u_swirlAmp: { value: def.swirlAmp ?? 0.3 },
      u_zoomAmp: { value: def.zoomAmp },
      u_hueSpeed: { value: def.hueSpeed },
      u_chromaShift: { value: def.chromaShift },
      u_parallaxAmp: { value: def.parallaxAmp },
      u_vignette: { value: def.vignette },
      u_dither: { value: def.dither },
      u_sparkle: { value: def.sparkle },
      u_opacity: { value: def.opacity },
      u_res: { value: new THREE.Vector2(def.width, def.height) },
      u_flipY: { value: def.flipY ? 1 : 0 },
      u_noiseAmp: { value: Math.min(Math.max(def.noiseAmp, 0), 0.3) }
    };

    const shader = buildShaders(!!gl2);
    const mat = new THREE.RawShaderMaterial({
      uniforms,
      vertexShader: shader.vertex,
      fragmentShader: shader.fragment,
      transparent: true,
      glslVersion: shader.glslVersion
    });

    const scene = new THREE.Scene();
    scene.add(new THREE.Mesh(new THREE.PlaneGeometry(2, 2), mat));
    run(scene, new THREE.OrthographicCamera(-1, 1, 1, -1, 0, 1));
  }
};

/* ╭── Update Logic (uniforms only) ──────────────────────────────╮ */
async function applyUpdate(update: Shader.Update): Promise<void> {
  if (update.speed !== undefined) speedGlobal = update.speed;
  if (update.opacity !== undefined) uniforms.u_opacity.value = update.opacity;
  if (update.tileScale !== undefined) uniforms.u_tileScale.value = update.tileScale;
  if (update.glitter !== undefined) uniforms.u_glitter.value = update.glitter;
  if (update.flipY !== undefined) uniforms.u_flipY.value = update.flipY ? 1 : 0;

  for (const key of [
    'noiseAmp',
    'swirlAmp',
    'swirlPhase',
    'zoomAmp',
    'hueSpeed',
    'chromaShift',
    'parallaxAmp',
    'vignette',
    'dither',
    'sparkle'
  ] as const) {
    if (update[key] !== undefined) {
      const val = update[key]!;
      uniforms[`u_${key}`].value =
        key === 'noiseAmp' ? Math.min(Math.max(val, 0), 0.3) : val;
    }
  }

  if (update.nextNow && update.textures) {
    const [t1, t2] = await loadTextures(update.textures, uniforms.u_flipY.value > 0.5);
    uniforms.u_texture1.value = t1;
    uniforms.u_texture2.value = t2;
  }
}

/* ╭── External Debug Setter (optional) ─────────────────────────╮ */
export function setDebug(on: boolean): void {
  DEBUG = on;
}
