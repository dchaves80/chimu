package chimu.taller;

import com.jme3.math.FastMath;
import com.jme3.texture.Image;
import com.jme3.texture.Texture;
import com.jme3.texture.Texture2D;
import com.jme3.texture.image.ColorSpace;
import com.jme3.util.BufferUtils;

import java.io.BufferedInputStream;
import java.io.DataInputStream;
import java.io.IOException;
import java.io.InputStream;
import java.nio.ByteBuffer;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.List;
import java.util.Locale;

/**
 * Los entornos del taller (req005): lo que hay alrededor del modelo, para que un material con luz tenga qué reflejar.
 *
 * <p>Los de fábrica no son fotos: los calcula el motor (un degradé de cielo, horizonte y suelo, con un sol, una
 * ventana o unas cajas de luz). Así no hay archivos ni licencias, y salen idénticos siempre (las fotos repetibles).
 * Uno propio sale de una imagen equirectangular del proyecto: .hdr (Radiance) o .png/.jpg.
 *
 * <p>Una imagen equirectangular es lineal (RGB en float), con la fila 0 arriba (como un archivo); al subirla a la
 * textura va dada vuelta, como hace jME con sus imágenes (Optics_LonLatCoords: u = (atan(z, x) + π) / 2π,
 * v = acos(y) / π, con v = 0 en la fila de abajo de los datos).
 */
final class Entornos {

    static final List<String> NOMBRES = List.of("estudio", "dia", "nublado", "atardecer", "interior", "noche");
    static final int W = 1024, H = 512;

    /** Una imagen equirectangular: w × h, RGB lineal, fila 0 arriba. */
    record Equi(int w, int h, float[] px) { }

    private Entornos() { }

    /** El que trae cada luz de prueba. */
    static String deLaLuz(String luz) {
        return switch (luz) {
            case "estudio" -> "estudio";
            case "sol" -> "dia";
            default -> "noche"; // oscuro, lámpara, antorcha: uno oscuro, que no refleje un mediodía
        };
    }

    // ---------- los de fábrica ----------

    static Equi generar(String nombre) {
        if (!NOMBRES.contains(nombre)) throw new IllegalArgumentException("no environment «" + nombre + "»");
        float[] px = new float[W * H * 3];
        float[] c = new float[3];
        for (int j = 0; j < H; j++) {
            float lat = (j + 0.5f) / H * FastMath.PI;
            for (int i = 0; i < W; i++) {
                float lon = (i + 0.5f) / W * FastMath.TWO_PI - FastMath.PI;
                float x = FastMath.cos(lon) * FastMath.sin(lat), y = FastMath.cos(lat), z = FastMath.sin(lon) * FastMath.sin(lat);
                color(nombre, x, y, z, c);
                int k = (j * W + i) * 3;
                px[k] = c[0];
                px[k + 1] = c[1];
                px[k + 2] = c[2];
            }
        }
        return new Equi(W, H, px);
    }

    /** El color (radiancia lineal) que se ve en la dirección (x, y, z), normalizada; y arriba. */
    private static void color(String n, float x, float y, float z, float[] o) {
        switch (n) {
            case "estudio" -> {
                // gris neutro: claro arriba, medio en el horizonte, oscuro abajo; dos cajas de luz y un reflector bajo
                cielo(o, y, 0.62f, 0.62f, 0.64f, 0.34f, 0.34f, 0.35f, 0.07f, 0.07f, 0.075f);
                caja(o, x, y, z, 0.55f, 0.55f, 0.62f, 0.30f, 0.22f, 4.0f, 4.0f, 4.0f);   // arriba a la derecha, adelante
                caja(o, x, y, z, -0.75f, 0.35f, -0.55f, 0.22f, 0.18f, 2.2f, 2.2f, 2.3f); // a la izquierda, atrás
                caja(o, x, y, z, 0.1f, -0.15f, -0.99f, 0.35f, 0.08f, 0.9f, 0.9f, 0.9f);  // una franja baja, atrás
            }
            case "dia" -> {
                cielo(o, y, 0.10f, 0.24f, 0.62f, 0.55f, 0.66f, 0.82f, 0.16f, 0.14f, 0.10f);
                // el sol, donde está la luz «sun» (viene de 0.4, 0.75, 0.3) y su halo
                sol(o, x, y, z, 0.4f, 0.75f, 0.3f, 2.0f, 30f, 29f, 26f, 0.25f, 0.9f, 0.85f, 0.7f);
            }
            case "nublado" -> {
                cielo(o, y, 0.62f, 0.64f, 0.68f, 0.48f, 0.49f, 0.51f, 0.10f, 0.10f, 0.10f);
                // una zona algo más clara donde está el sol detrás de las nubes
                sol(o, x, y, z, 0.4f, 0.75f, 0.3f, 0f, 0f, 0f, 0f, 0.5f, 0.25f, 0.25f, 0.24f);
            }
            case "atardecer" -> {
                cielo(o, y, 0.08f, 0.10f, 0.28f, 0.95f, 0.42f, 0.16f, 0.07f, 0.05f, 0.05f);
                // el sol bajo, casi en el horizonte, adelante a la derecha
                sol(o, x, y, z, 0.7f, 0.06f, 0.7f, 2.5f, 9f, 4.2f, 1.4f, 0.35f, 1.6f, 0.6f, 0.2f);
            }
            case "interior" -> {
                // un cuarto: techo, paredes cálidas, piso oscuro; una ventana a un costado y una lámpara arriba
                cielo(o, y, 0.30f, 0.27f, 0.23f, 0.24f, 0.19f, 0.14f, 0.07f, 0.055f, 0.045f);
                caja(o, x, y, z, -0.98f, 0.15f, 0.2f, 0.28f, 0.32f, 2.4f, 2.6f, 3.0f); // la ventana
                sol(o, x, y, z, 0f, 1f, 0f, 6f, 3.2f, 2.7f, 2.0f, 0f, 0f, 0f, 0f);     // la lámpara del techo
            }
            case "noche" -> {
                cielo(o, y, 0.004f, 0.006f, 0.016f, 0.016f, 0.020f, 0.040f, 0.003f, 0.003f, 0.004f);
                sol(o, x, y, z, -0.5f, 0.6f, -0.6f, 1.6f, 0.7f, 0.75f, 0.9f, 0.2f, 0.03f, 0.035f, 0.05f); // la luna
                if (y > 0.05f) { // estrellas fijas: un hash de la dirección, siempre las mismas
                    int a = (int) Math.floor((x + 1) * 300), b = (int) Math.floor((y + 1) * 300), c = (int) Math.floor((z + 1) * 300);
                    int h = a * 73856093 ^ b * 19349663 ^ c * 83492791;
                    h ^= h >>> 13;
                    h *= 0x5bd1e995;
                    h ^= h >>> 15;
                    if ((h & 1023) < 3) { o[0] += 0.12f; o[1] += 0.12f; o[2] += 0.14f; }
                }
            }
            default -> { o[0] = o[1] = o[2] = 0; }
        }
    }

    /** Un degradé suave: arriba → horizonte → suelo. */
    private static void cielo(float[] o, float y, float ar, float ag, float ab, float hr, float hg, float hb, float sr, float sg, float sb) {
        if (y >= 0) {
            float t = FastMath.pow(y, 0.55f);
            o[0] = hr + (ar - hr) * t;
            o[1] = hg + (ag - hg) * t;
            o[2] = hb + (ab - hb) * t;
        } else {
            float t = 1 - FastMath.exp(y * 9f); // pasa rápido del horizonte al suelo
            o[0] = hr + (sr - hr) * t;
            o[1] = hg + (sg - hg) * t;
            o[2] = hb + (sb - hb) * t;
        }
    }

    /** Un disco (grados de radio, con el borde suave) y un halo ancho alrededor (radio en coseno). */
    private static void sol(float[] o, float x, float y, float z, float dx, float dy, float dz, float radioGrados,
                            float r, float g, float b, float halo, float hr, float hg, float hb) {
        float l = FastMath.sqrt(dx * dx + dy * dy + dz * dz);
        float d = (x * dx + y * dy + z * dz) / l;
        if (radioGrados > 0) {
            float ang = FastMath.acos(FastMath.clamp(d, -1, 1)) * FastMath.RAD_TO_DEG;
            float k = 1 - suave(radioGrados * 0.8f, radioGrados, ang);
            o[0] += r * k;
            o[1] += g * k;
            o[2] += b * k;
        }
        if (halo > 0 && d > 0) {
            float k = FastMath.pow(d, 1f / halo * 8f);
            o[0] += hr * k;
            o[1] += hg * k;
            o[2] += hb * k;
        }
    }

    /** Un rectángulo de luz mirando al centro, en la dirección (cx, cy, cz): medio ancho y medio alto en radianes. */
    private static void caja(float[] o, float x, float y, float z, float cx, float cy, float cz, float ancho, float alto,
                             float r, float g, float b) {
        float l = FastMath.sqrt(cx * cx + cy * cy + cz * cz);
        cx /= l; cy /= l; cz /= l;
        if (x * cx + y * cy + z * cz <= 0) return;
        float azC = FastMath.atan2(cz, cx), elC = FastMath.asin(cy);
        float az = FastMath.atan2(z, x), el = FastMath.asin(FastMath.clamp(y, -1, 1));
        float da = az - azC;
        while (da > FastMath.PI) da -= FastMath.TWO_PI;
        while (da < -FastMath.PI) da += FastMath.TWO_PI;
        float de = el - elC;
        float k = (1 - suave(ancho * 0.85f, ancho, Math.abs(da) * FastMath.cos(el))) * (1 - suave(alto * 0.85f, alto, Math.abs(de)));
        o[0] += r * k;
        o[1] += g * k;
        o[2] += b * k;
    }

    private static float suave(float a, float b, float v) {
        float t = FastMath.clamp((v - a) / (b - a), 0, 1);
        return t * t * (3 - 2 * t);
    }

    // ---------- uno propio ----------

    static final List<String> FORMATOS = List.of(".hdr", ".png", ".jpg", ".jpeg");

    /** Una imagen equirectangular del proyecto (.hdr, o .png/.jpg en sRGB): el doble de ancha que de alta. */
    static Equi leer(Path p) throws IOException {
        String n = p.getFileName().toString().toLowerCase(Locale.ROOT);
        Equi e;
        if (n.endsWith(".hdr")) e = leerHdr(p);
        else if (n.endsWith(".png") || n.endsWith(".jpg") || n.endsWith(".jpeg")) e = leerLdr(p);
        else if (n.endsWith(".exr")) throw new IOException("jME does not read .exr: convert it to .hdr (Radiance)");
        else throw new IOException("the environment is an equirectangular .hdr, .png or .jpg");
        if (Math.abs(e.w() - 2 * e.h()) > 2)
            throw new IOException("an equirectangular image is twice as wide as it is tall: this one is " + e.w() + "×" + e.h());
        return e;
    }

    private static Equi leerLdr(Path p) throws IOException {
        var img = javax.imageio.ImageIO.read(p.toFile());
        if (img == null) throw new IOException("unreadable image");
        int w = img.getWidth(), h = img.getHeight();
        float[] lut = new float[256];
        for (int i = 0; i < 256; i++) {
            float c = i / 255f;
            lut[i] = c <= 0.04045f ? c / 12.92f : (float) Math.pow((c + 0.055) / 1.055, 2.4);
        }
        float[] px = new float[w * h * 3];
        for (int j = 0; j < h; j++)
            for (int i = 0; i < w; i++) {
                int rgb = img.getRGB(i, j), k = (j * w + i) * 3;
                px[k] = lut[(rgb >> 16) & 255];
                px[k + 1] = lut[(rgb >> 8) & 255];
                px[k + 2] = lut[rgb & 255];
            }
        return new Equi(w, h, px);
    }

    /** Radiance .hdr (RGBE, con o sin RLE), orientación «-Y h +X w» (la de casi todos). */
    static Equi leerHdr(Path p) throws IOException {
        try (InputStream raw = new BufferedInputStream(Files.newInputStream(p)); DataInputStream in = new DataInputStream(raw)) {
            String l = linea(in);
            if (!l.startsWith("#?")) throw new IOException("not a Radiance .hdr (it must start with #?RADIANCE)");
            while (!(l = linea(in)).isEmpty()) {
                if (l.startsWith("FORMAT=") && !l.contains("32-bit_rle_rgbe")) throw new IOException("only 32-bit_rle_rgbe .hdr (not XYZ)");
            }
            String[] dim = linea(in).trim().split("\\s+");
            if (dim.length != 4 || !dim[0].equals("-Y") || !dim[2].equals("+X"))
                throw new IOException("unsupported .hdr orientation «" + String.join(" ", dim) + "» (only -Y H +X W)");
            int h = Integer.parseInt(dim[1]), w = Integer.parseInt(dim[3]);
            if (w <= 0 || h <= 0 || (long) w * h > 64L * 1024 * 1024) throw new IOException("unreasonable .hdr size " + w + "×" + h);
            float[] px = new float[w * h * 3];
            byte[] fila = new byte[w * 4];
            for (int j = 0; j < h; j++) {
                leerFila(in, fila, w);
                for (int i = 0; i < w; i++) {
                    int e = fila[i * 4 + 3] & 255, k = (j * w + i) * 3;
                    if (e == 0) continue;
                    float f = (float) Math.scalb(1.0, e - 136);
                    px[k] = (fila[i * 4] & 255) * f;
                    px[k + 1] = (fila[i * 4 + 1] & 255) * f;
                    px[k + 2] = (fila[i * 4 + 2] & 255) * f;
                }
            }
            return new Equi(w, h, px);
        }
    }

    private static String linea(DataInputStream in) throws IOException {
        StringBuilder b = new StringBuilder();
        int c;
        while ((c = in.read()) != -1 && c != '\n') {
            b.append((char) c);
            if (b.length() > 4096) throw new IOException("not a Radiance .hdr (header too long)");
        }
        if (c == -1 && b.length() == 0) throw new IOException("the .hdr ends before its pixels");
        return b.toString();
    }

    private static void leerFila(DataInputStream in, byte[] fila, int w) throws IOException {
        int a = in.readUnsignedByte(), b = in.readUnsignedByte(), c = in.readUnsignedByte(), d = in.readUnsignedByte();
        if (w < 8 || w > 0x7fff || a != 2 || b != 2 || (c & 0x80) != 0) { // sin RLE nueva: pixeles planos
            fila[0] = (byte) a; fila[1] = (byte) b; fila[2] = (byte) c; fila[3] = (byte) d;
            in.readFully(fila, 4, w * 4 - 4);
            return;
        }
        if (((c << 8) | d) != w) throw new IOException("broken .hdr (scanline width)");
        for (int canal = 0; canal < 4; canal++) {
            int i = 0;
            while (i < w) {
                int n = in.readUnsignedByte();
                if (n > 128) {
                    n -= 128;
                    if (i + n > w) throw new IOException("broken .hdr (run too long)");
                    byte v = (byte) in.readUnsignedByte();
                    for (int k = 0; k < n; k++) fila[(i++) * 4 + canal] = v;
                } else {
                    if (n == 0 || i + n > w) throw new IOException("broken .hdr (run)");
                    for (int k = 0; k < n; k++) fila[(i++) * 4 + canal] = (byte) in.readUnsignedByte();
                }
            }
        }
    }

    // ---------- a textura ----------

    /**
     * La textura para el Sky y la sonda: con la fuerza multiplicada y girada (yaw en grados, alrededor de la
     * vertical: corre las columnas, con interpolación). Siempre la misma para los mismos datos.
     */
    static Texture2D textura(Equi e, float fuerza, float yawGrados) {
        int w = e.w(), h = e.h();
        ByteBuffer buf = BufferUtils.createByteBuffer(w * h * 3 * 4);
        var fb = buf.asFloatBuffer();
        float corr = ((yawGrados % 360f) + 360f) % 360f / 360f * w; // columnas a correr
        int c0 = (int) Math.floor(corr);
        float t = corr - c0;
        float[] px = e.px();
        for (int j = 0; j < h; j++) { // OpenGL empieza por la fila de abajo: la imagen (fila 0 arriba) va dada vuelta
            int base = (h - 1 - j) * w;
            for (int i = 0; i < w; i++) {
                int a = (base + Math.floorMod(i - c0, w)) * 3, b = (base + Math.floorMod(i - c0 - 1, w)) * 3;
                for (int k = 0; k < 3; k++) fb.put((px[a + k] * (1 - t) + px[b + k] * t) * fuerza);
            }
        }
        Image img = new Image(Image.Format.RGB32F, w, h, buf, ColorSpace.Linear);
        Texture2D tx = new Texture2D(img);
        tx.setWrap(Texture.WrapAxis.S, Texture.WrapMode.Repeat);
        tx.setWrap(Texture.WrapAxis.T, Texture.WrapMode.EdgeClamp);
        tx.setMinFilter(Texture.MinFilter.BilinearNoMipMaps);
        tx.setMagFilter(Texture.MagFilter.Bilinear);
        return tx;
    }
}
