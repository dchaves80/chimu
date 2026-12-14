#import "Common/ShaderLib/GLSLCompat.glsllib"
uniform mat4 g_WorldViewProjectionMatrix;
uniform mat4 g_WorldMatrix;
attribute vec3 inPosition;
attribute vec3 inNormal;
attribute vec4 inTangent;
attribute vec2 inTexCoord;
attribute vec2 inTexCoord2;
attribute vec4 inColor;
varying vec3 vN;
varying vec4 vT;
varying vec2 vUV;
varying vec2 vUV2;
varying vec4 vC;
void main() {
    gl_Position = g_WorldViewProjectionMatrix * vec4(inPosition, 1.0);
    vN = (g_WorldMatrix * vec4(inNormal, 0.0)).xyz;
    vT = vec4((g_WorldMatrix * vec4(inTangent.xyz, 0.0)).xyz, inTangent.w);
    vUV = inTexCoord;
    vUV2 = inTexCoord2;
    vC = inColor;
}
