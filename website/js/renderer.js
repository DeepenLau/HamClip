// WebGL2 instanced renderer for the cards. It knows nothing about the page:
// hand it the instance data and it draws.
//
// Instance layout, 12 floats per card:
//   0..2   position xyz, world units
//   3      edge length, world units
//   4..7   orientation quaternion
//   8      atlas tile index, 0..15
//   9      dim, 0..1 towards the background colour
//   10     sheen, 0..1
//   11     screen lift, in half viewport heights

import { CAMERA_Z, HALF_FOV } from './math.js';

export const FLOATS_PER_CARD = 12;

const VERTEX_SHADER = `#version 300 es
layout(location=0)in vec2 a;layout(location=1)in vec4 ps;layout(location=2)in vec4 q;layout(location=3)in vec4 ex;
uniform mat4 M;out vec2 v;out vec3 n;out vec3 w;flat out vec4 e;
vec3 rot(vec4 q,vec3 p){return p+2.*cross(q.xyz,cross(q.xyz,p)+q.w*p);}
void main(){v=a;e=ex;vec3 p=rot(q,vec3(a*.5*ps.w,0.))+ps.xyz;w=p;n=rot(q,vec3(0,0,1));gl_Position=M*vec4(p,1.);gl_Position.y+=ex.w*gl_Position.w;}`;

const FRAGMENT_SHADER = `#version 300 es
precision highp float;in vec2 v;in vec3 n;in vec3 w;flat in vec4 e;uniform sampler2D T;uniform vec3 B;uniform float U;uniform vec2 S;out vec4 o;
void main(){vec2 d=abs(v)-vec2(1.-.154);float s=length(max(d,0.))+min(max(d.x,d.y),0.)-.154;float aa=fwidth(s);float al=1.-smoothstep(-aa*.5,aa*.5,s);if(al<.05)discard;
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

  let uMatrix, uBackground, uDark, uScreen, instanceBuffer;
  let hasAtlas = false;

  // Everything the GPU holds. A lost context takes all of it, so this runs
  // again after a restore.
  function setup() {
    hasAtlas = false;
    const program = gl.createProgram();
    gl.attachShader(program, compile(gl.VERTEX_SHADER, VERTEX_SHADER));
    gl.attachShader(program, compile(gl.FRAGMENT_SHADER, FRAGMENT_SHADER));
    gl.linkProgram(program);
    gl.useProgram(program);
    uMatrix = gl.getUniformLocation(program, 'M');
    uBackground = gl.getUniformLocation(program, 'B');
    uDark = gl.getUniformLocation(program, 'U');
    uScreen = gl.getUniformLocation(program, 'S');

    // One unit quad, drawn once per card as an instance.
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

    // Clears to the background colour every frame; draws once the atlas is up.
    draw(data, { aspect, background, dark }) {
      gl.clearColor(background[0], background[1], background[2], 1);
      gl.clear(gl.COLOR_BUFFER_BIT | gl.DEPTH_BUFFER_BIT);
      if (!hasAtlas) return;
      gl.bindBuffer(gl.ARRAY_BUFFER, instanceBuffer);
      gl.bufferSubData(gl.ARRAY_BUFFER, 0, data);
      gl.uniformMatrix4fv(uMatrix, false, projectionMatrix(aspect));
      gl.uniform3f(uBackground, background[0], background[1], background[2]);
      gl.uniform1f(uDark, dark);
      gl.uniform2f(uScreen, pixelHeight, pixelHeight / cssHeight);
      gl.drawArraysInstanced(gl.TRIANGLE_STRIP, 0, 4, data.length / FLOATS_PER_CARD);
    },
  };
}
