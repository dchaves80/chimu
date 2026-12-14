#import "Common/ShaderLib/GLSLCompat.glsllib"
uniform int m_Modo;
uniform float m_Srgb;
uniform float m_Gamma;
uniform sampler2D m_Tex;
varying vec3 vN;
varying vec4 vT;
varying vec2 vUV;
varying vec2 vUV2;
varying vec4 vC;
// 0 normal · 1 tangente · 2 bitangente · 3 UV0 · 4 UV1 · 5 color · 6-8 color.r/g/b · 9 alambre · 10 textura
void main() {
    vec3 c = vec3(1.0);
    vec3 n = normalize(vN + vec3(1e-6));
    if (m_Modo == 0) c = n * 0.5 + 0.5;
    else if (m_Modo == 1) c = normalize(vT.xyz + vec3(1e-6)) * 0.5 + 0.5;
    else if (m_Modo == 2) c = normalize(cross(n, vT.xyz) * (vT.w < 0.0 ? -1.0 : 1.0) + vec3(1e-6)) * 0.5 + 0.5;
    else if (m_Modo == 3) c = vec3(fract(vUV), 0.0);
    else if (m_Modo == 4) c = vec3(fract(vUV2), 0.0);
    else if (m_Modo == 5) c = vC.rgb;
    else if (m_Modo == 6) c = vec3(vC.r);
    else if (m_Modo == 7) c = vec3(vC.g);
    else if (m_Modo == 8) c = vec3(vC.b);
    else if (m_Modo == 10) {
        c = texture2D(m_Tex, vUV).rgb;               // los bytes del archivo
        if (m_Srgb > 0.5) c = pow(c, vec3(2.2));     // lo que recibe un shader si la perilla es sRGB
    }
    if (m_Gamma > 0.5) c = pow(c, vec3(2.2));        // que la pantalla muestre ese valor tal cual
    gl_FragColor = vec4(c, 1.0);
}
