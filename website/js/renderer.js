// WebGL2 renderer: the cards as instances, then the hamster in the same depth
// buffer, over a ground of at most two flat colours. It knows nothing about the
// page: hand it the frame's data and it draws.
//
// Instance layout, 12 floats per card:
//   0..2   position xyz, world units
//   3      edge length, world units
//   4..7   orientation quaternion
//   8      atlas tile index, 0..15
//   9      dim, 0..1 towards the background colour
//   10     sheen, 0..1
//   11     screen lift, in half viewport heights

import { LAYERS, NECK, SHEET_COLUMNS, SHEET_ROWS } from './hamster.js';
import { CAMERA_Z, HALF_FOV } from './math.js';

export const FLOATS_PER_CARD = 12;

const VERTEX_SHADER = `#version 300 es
layout(location=0)in vec2 a;layout(location=1)in vec4 ps;layout(location=2)in vec4 q;layout(location=3)in vec4 ex;
uniform mat4 M;out vec2 v;out vec3 n;out vec3 w;flat out vec4 e;
vec3 rot(vec4 q,vec3 p){return p+2.*cross(q.xyz,cross(q.xyz,p)+q.w*p);}
void main(){v=a;e=ex;vec3 p=rot(q,vec3(a*.5*ps.w,0.))+ps.xyz;w=p;n=rot(q,vec3(0,0,1));gl_Position=M*vec4(p,1.);gl_Position.y+=ex.w*gl_Position.w;}`;

const FRAGMENT_SHADER = `#version 300 es
precision highp float;in vec2 v;in vec3 n;in vec3 w;flat in vec4 e;uniform sampler2D T;uniform vec3 B0;uniform vec3 B1;uniform float Y;uniform float U;uniform vec2 S;out vec4 o;
void main(){vec3 B=gl_FragCoord.y>Y?B0:B1;vec2 d=abs(v)-vec2(1.-.154);float s=length(max(d,0.))+min(max(d.x,d.y),0.)-.154;float aa=fwidth(s);float al=1.-smoothstep(-aa*.5,aa*.5,s);if(al<.05)discard;
 bool f=gl_FrontFacing;float c=f?e.x:15.;vec2 u=vec2(f?v.x:-v.x,-v.y)*.5+.5;vec2 g=vec2(mod(c,4.),floor(c/4.));
 vec2 uv=(g+clamp(u,.003,.997))*.25;
 vec2 sgn=vec2(f?.125:-.125,-.125)*.76;
 vec3 k=textureGrad(T,uv,dFdx(v)*sgn,dFdy(v)*sgn).rgb;
 vec3 N=normalize(f?n:-n);vec3 L=normalize(vec3(-.25,.62,.90));float l=clamp(dot(N,L),0.,1.);vec3 V=normalize(vec3(0,0,12.)-w);float sp=pow(max(dot(N,normalize(L+V)),0.),56.);
 float litL=mix(.91,1.02,smoothstep(0.,.74,l)),litD=mix(.88,1.03,smoothstep(0.,.74,l));
 k*=mix(litL,litD,U);
 k*=mix(1.,smoothstep(-1.02,-.66,-v.x*e.z),abs(e.z)*.10);
 k+=sp*.035;
 vec3 bev=mix(vec3(.88,.90,.93),vec3(.92,.94,.97),U);
 k=mix(k*bev,k,smoothstep(0.,mix(-.018,-.014,U),s));
 k=mix(k,B*mix(.96,1.12,U),e.y*mix(.82,.88,U));
 float fg=smoothstep(mix(4.6,4.8,U),mix(-15.5,-16.,U),w.z);
 k=mix(k,B,fg*mix(.66,.72,U));k=mix(B,k,mix(.07,1.,smoothstep(50.,92.,(S.x-gl_FragCoord.y)/S.y)));o=vec4(k,al);}`;

// One hamster layer: a textured square moved about its anchor (A: anchor and
// scale, R: offset and turn), then squashed and turned with the head at the neck. All of it is tested at one
// depth, so a card is in front of the whole head or behind it, never through it.
const HAMSTER_VERTEX = `#version 300 es
layout(location=0)in vec2 a;uniform mat4 M;uniform vec4 P;uniform vec4 Q;uniform vec4 A;uniform vec3 R;uniform vec3 K;uniform float D;uniform float L;out vec2 v;
vec3 rot(vec4 q,vec3 p){return p+2.*cross(q.xyz,cross(q.xyz,p)+q.w*p);}
void main(){v=a*.5+.5;vec2 b=(a*.5-A.xy)*A.zw;float c=cos(R.z),s=sin(R.z);b=mat2(c,s,-s,c)*b+A.xy+R.xy;
 vec2 n=vec2(0.,K.z);b=(b-n)*K.xy;gl_Position=M*vec4((rot(Q,vec3(b,D))+vec3(n,0.))*P.w+P.xyz,1.);
 vec4 m=M*vec4(P.xyz,1.);gl_Position.z=m.z/m.w*gl_Position.w;gl_Position.y+=L*gl_Position.w;}`;

const HAMSTER_FRAGMENT = `#version 300 es
precision highp float;in vec2 v;uniform sampler2D T;uniform vec2 C;uniform vec2 G;uniform vec2 S;uniform float U;out vec4 o;
void main(){vec2 u=clamp(vec2(v.x,1.-v.y),.003,.997);vec4 k=texture(T,(C+u)/G);if(k.a<.01)discard;
 k.rgb*=mix(1.,.93,U);o=k*mix(.07,1.,smoothstep(50.,92.,(S.x-gl_FragCoord.y)/S.y));}`;

function projectionMatrix(aspect) {
  const f = 1 / Math.tan(HALF_FOV);
  const near = 0.1;
  const far = 60;
  const z = -CAMERA_Z;
  return new Float32Array([
    f / aspect, 0, 0, 0,
    0, f, 0, 0,
    0, 0, (far + near) / (near - far), -1,
    0, 0, z * ((far + near) / (near - far)) + (2 * far * near) / (near - far), -z,
  ]);
}

// Returns null when the browser has no WebGL2. The page must stay usable then.
export function createRenderer(canvas) {
  const gl = canvas.getContext('webgl2', { antialias: true, alpha: false });
  if (!gl) return null;

  const compile = (type, source) => {
    const shader = gl.createShader(type);
    gl.shaderSource(shader, source);
    gl.compileShader(shader);
    if (!gl.getShaderParameter(shader, gl.COMPILE_STATUS)) console.error(gl.getShaderInfoLog(shader));
    return shader;
  };

  let program, uniforms, hamsterProgram, hamsterUniforms, instanceBuffer;
  let hasAtlas = false;
  let hasHamster = false;

  function link(vertex, fragment, names) {
    const linked = gl.createProgram();
    gl.attachShader(linked, compile(gl.VERTEX_SHADER, vertex));
    gl.attachShader(linked, compile(gl.FRAGMENT_SHADER, fragment));
    gl.linkProgram(linked);
    return [linked, Object.fromEntries(names.map(name => [name, gl.getUniformLocation(linked, name)]))];
  }

  // Everything the GPU holds. A lost context takes all of it, so this runs
  // again after a restore.
  function setup() {
    hasAtlas = false;
    hasHamster = false;
    [program, uniforms] = link(VERTEX_SHADER, FRAGMENT_SHADER, ['M', 'T', 'B0', 'B1', 'Y', 'U', 'S']);
    [hamsterProgram, hamsterUniforms] = link(HAMSTER_VERTEX, HAMSTER_FRAGMENT,
      ['M', 'T', 'P', 'Q', 'A', 'R', 'K', 'D', 'L', 'C', 'G', 'S', 'U']);

    // One unit quad, drawn once per card as an instance and once per hamster layer.
    const quadBuffer = gl.createBuffer();
    gl.bindBuffer(gl.ARRAY_BUFFER, quadBuffer);
    gl.bufferData(gl.ARRAY_BUFFER, new Float32Array([-1, -1, 1, -1, -1, 1, 1, 1]), gl.STATIC_DRAW);
    gl.enableVertexAttribArray(0);
    gl.vertexAttribPointer(0, 2, gl.FLOAT, false, 0, 0);

    instanceBuffer = gl.createBuffer();
    gl.bindBuffer(gl.ARRAY_BUFFER, instanceBuffer);
    gl.bufferData(gl.ARRAY_BUFFER, 0, gl.DYNAMIC_DRAW);
    for (let i = 0; i < 3; i++) {
      gl.enableVertexAttribArray(i + 1);
      gl.vertexAttribPointer(i + 1, 4, gl.FLOAT, false, FLOATS_PER_CARD * 4, i * 16);
      gl.vertexAttribDivisor(i + 1, 1);
    }

    gl.enable(gl.DEPTH_TEST);
    gl.enable(gl.SAMPLE_ALPHA_TO_COVERAGE);
  }

  setup();

  function drawHamster(h, matrix, dark) {
    const u = hamsterUniforms;
    gl.useProgram(hamsterProgram);
    gl.uniformMatrix4fv(u.M, false, matrix);
    gl.uniform1i(u.T, 1);
    gl.uniform4f(u.P, ...h.p, h.s);
    gl.uniform4f(u.Q, ...h.q);
    gl.uniform3f(u.K, ...h.body, NECK);
    gl.uniform1f(u.L, h.lift);
    gl.uniform2f(u.G, SHEET_COLUMNS, SHEET_ROWS);
    gl.uniform2f(u.S, pixelHeight, pixelHeight / cssHeight);
    gl.uniform1f(u.U, dark);
    LAYERS.forEach((layer, i) => {
      const { move = [0, 0], turn = 0, scale = [1, 1] } = h.parts[layer.part] || {};
      gl.uniform4f(u.A, ...(layer.anchor || [0, 0]), ...scale);
      gl.uniform3f(u.R, ...move, turn);
      gl.uniform1f(u.D, layer.depth);
      gl.uniform2f(u.C, i % SHEET_COLUMNS, Math.floor(i / SHEET_COLUMNS));
      gl.drawArrays(gl.TRIANGLE_STRIP, 0, 4);
    });
  }

  let pixelHeight = 0;
  let cssHeight = 1;

  return {
    // After a restore, follow with allocate, resize and setAtlas.
    setup,

    // onLost fires when the browser drops the GPU context, onRestored if it
    // offers a new one, which it only does because of preventDefault.
    watchContext(onLost, onRestored) {
      canvas.addEventListener('webglcontextlost', e => {
        e.preventDefault();
        onLost();
      });
      canvas.addEventListener('webglcontextrestored', onRestored);
    },

    // Side of one atlas tile that this GPU can hold, 4 tiles to a row.
    atlasTileSize() {
      const max = gl.getParameter(gl.MAX_TEXTURE_SIZE) || 4096;
      return Math.min(1024, Math.floor(max / 4));
    },

    allocate(byteLength) {
      gl.bindBuffer(gl.ARRAY_BUFFER, instanceBuffer);
      gl.bufferData(gl.ARRAY_BUFFER, byteLength, gl.DYNAMIC_DRAW);
    },

    resize(cssWidth, cssHeightPx) {
      const dpr = Math.min(devicePixelRatio || 1, 2);
      canvas.width = cssWidth * dpr;
      canvas.height = cssHeightPx * dpr;
      gl.viewport(0, 0, canvas.width, canvas.height);
      pixelHeight = canvas.height;
      cssHeight = cssHeightPx;
    },

    setAtlas(image) {
      gl.activeTexture(gl.TEXTURE0);
      gl.bindTexture(gl.TEXTURE_2D, gl.createTexture());
      gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, gl.RGBA, gl.UNSIGNED_BYTE, image);
      gl.generateMipmap(gl.TEXTURE_2D);
      gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.LINEAR_MIPMAP_LINEAR);
      gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, gl.LINEAR);
      const aniso = gl.getExtension('EXT_texture_filter_anisotropic');
      if (aniso) {
        const max = gl.getParameter(aniso.MAX_TEXTURE_MAX_ANISOTROPY_EXT) || 8;
        gl.texParameterf(gl.TEXTURE_2D, aniso.TEXTURE_MAX_ANISOTROPY_EXT, Math.min(16, max));
      }
      hasAtlas = true;
    },

    setHamster(image) {
      gl.activeTexture(gl.TEXTURE1);
      gl.bindTexture(gl.TEXTURE_2D, gl.createTexture());
      gl.pixelStorei(gl.UNPACK_PREMULTIPLY_ALPHA_WEBGL, true);
      gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, gl.RGBA, gl.UNSIGNED_BYTE, image);
      gl.pixelStorei(gl.UNPACK_PREMULTIPLY_ALPHA_WEBGL, false);
      gl.generateMipmap(gl.TEXTURE_2D);
      gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.LINEAR_MIPMAP_LINEAR);
      gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_S, gl.CLAMP_TO_EDGE);
      gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_T, gl.CLAMP_TO_EDGE);
      hasHamster = true;
    },

    // grounds holds the colour above and below split, a CSS pixel from the top
    // of the viewport. Draws the cards once the atlas is up.
    draw(data, { aspect, grounds, split, dark, hamsters }) {
      const edge = Math.round(Math.max(0, Math.min(pixelHeight, pixelHeight * (1 - split / cssHeight))));
      gl.clearColor(...grounds[0], 1);
      gl.clear(gl.COLOR_BUFFER_BIT | gl.DEPTH_BUFFER_BIT);
      if (edge > 0) {
        gl.enable(gl.SCISSOR_TEST);
        gl.scissor(0, 0, canvas.width, edge);
        gl.clearColor(...grounds[1], 1);
        gl.clear(gl.COLOR_BUFFER_BIT);
        gl.disable(gl.SCISSOR_TEST);
      }
      if (!hasAtlas) return;
      const matrix = projectionMatrix(aspect);
      gl.useProgram(program);
      gl.bindBuffer(gl.ARRAY_BUFFER, instanceBuffer);
      gl.bufferSubData(gl.ARRAY_BUFFER, 0, data);
      gl.uniformMatrix4fv(uniforms.M, false, matrix);
      gl.uniform1i(uniforms.T, 0);
      gl.uniform3f(uniforms.B0, ...grounds[0]);
      gl.uniform3f(uniforms.B1, ...grounds[1]);
      gl.uniform1f(uniforms.Y, edge);
      gl.uniform1f(uniforms.U, dark);
      gl.uniform2f(uniforms.S, pixelHeight, pixelHeight / cssHeight);
      gl.drawArraysInstanced(gl.TRIANGLE_STRIP, 0, 4, data.length / FLOATS_PER_CARD);

      if (!hasHamster) return;
      // Layers go back to front and only test depth, so cards can pass in front.
      gl.disable(gl.SAMPLE_ALPHA_TO_COVERAGE);
      gl.enable(gl.BLEND);
      gl.blendFunc(gl.ONE, gl.ONE_MINUS_SRC_ALPHA);
      gl.depthMask(false);
      hamsters.forEach(h => drawHamster(h, matrix, dark));
      gl.depthMask(true);
      gl.disable(gl.BLEND);
      gl.enable(gl.SAMPLE_ALPHA_TO_COVERAGE);
    },
  };
}
