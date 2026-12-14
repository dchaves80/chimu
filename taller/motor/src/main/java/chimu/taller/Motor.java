package chimu.taller;

import com.google.gson.Gson;
import com.google.gson.JsonObject;
import com.jme3.app.SimpleApplication;
import com.jme3.asset.plugins.ClasspathLocator;
import com.jme3.asset.plugins.FileLocator;
import com.jme3.light.AmbientLight;
import com.jme3.light.DirectionalLight;
import com.jme3.material.MatParam;
import com.jme3.material.Material;
import com.jme3.math.ColorRGBA;
import com.jme3.math.FastMath;
import com.jme3.math.Quaternion;
import com.jme3.math.Vector2f;
import com.jme3.math.Vector3f;
import com.jme3.math.Vector4f;
import com.jme3.post.FilterPostProcessor;
import com.jme3.post.SceneProcessor;
import com.jme3.post.filters.BloomFilter;
import com.jme3.profile.AppProfiler;
import com.jme3.renderer.Camera;
import com.jme3.renderer.RenderManager;
import com.jme3.renderer.ViewPort;
import com.jme3.renderer.queue.RenderQueue;
import com.jme3.scene.Geometry;
import com.jme3.scene.Node;
import com.jme3.scene.Mesh;
import com.jme3.scene.shape.Box;
import com.jme3.scene.shape.Cylinder;
import com.jme3.scene.shape.Quad;
import com.jme3.scene.shape.Sphere;
import com.jme3.scene.shape.Torus;
import com.jme3.shader.VarType;
import com.jme3.system.AppSettings;
import com.jme3.system.JmeContext;
import com.jme3.texture.FrameBuffer;
import com.jme3.texture.Image;
import com.jme3.util.BufferUtils;

import java.io.BufferedReader;
import java.io.InputStreamReader;
import java.io.RandomAccessFile;
import java.lang.invoke.VarHandle;
import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.nio.MappedByteBuffer;
import java.nio.channels.FileChannel;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

/**
 * El motor del taller de Chimu (etapa 0): jME dibuja fuera de pantalla, en un FrameBuffer propio, y deja cada cuadro
 * en memoria compartida para que Chimu lo muestre en su solapa.
 *
 * <p>Memoria compartida (little endian), un archivo en /dev/shm que crea el motor:
 * <pre>
 *   0  "CHTL"          4  versión (1)      8  seq (u64, se escribe último)
 *  16  slot (0|1)     20  ancho           24  alto           28..63 reservado
 *  64  slot 0: ANCHO_MAX × ALTO_MAX × 4 (RGBA8, sRGB, de abajo hacia arriba, como lo da OpenGL)
 *  64 + TAM_SLOT: slot 1
 * </pre>
 * El motor escribe el cuadro en el slot que no es el último y recién después actualiza la cabecera. Chimu lee seq,
 * copia el slot y vuelve a leer seq: si avanzó más de uno, el slot pudo pisarse y descarta la copia.
 *
 * <p>Órdenes: una línea JSON por la entrada estándar ({"cmd": "…", …}). Eventos: una línea JSON por la salida estándar
 * ({"ev": "…", …}). Si la entrada se cierra (Chimu se fue), el motor termina.
 */
public final class Motor extends SimpleApplication {

    static final int ANCHO_MAX = 3840, ALTO_MAX = 2160;
    static final long TAM_SLOT = (long) ANCHO_MAX * ALTO_MAX * 4;
    static final int CABECERA = 64;
    static final Gson GSON = new Gson();
    static com.jme3.asset.AssetManager ASSETS; // para ponerParam, que es estático

    // ---------- opciones ----------
    private Path shm;
    private int ancho = 960, alto = 540;
    private final List<Path> recursos = new ArrayList<>();
    /** La carpeta del proyecto: hay juegos (Vein Diggers) que cargan assets desde ahí. Se registra después de los recursos. */
    private Path raiz;
    /** El shader temporal que escribe Chimu desde un grafo: va primero, y no se vigila (Chimu avisa cuándo recargar). */
    private Path trabajo;
    /** Carpetas sueltas (de la raíz) que hay que vigilar porque de ahí salió una textura en uso. */
    private final java.util.concurrent.ConcurrentLinkedQueue<Path> porVigilar = new java.util.concurrent.ConcurrentLinkedQueue<>();
    static Motor YO;
    private String material = "";
    private final Map<String, String> params = new LinkedHashMap<>();
    private String modelo = "cubo";

    // ---------- estado ----------
    private MappedByteBuffer mem;
    private long seq;
    private FrameBuffer fb;
    private ByteBuffer lectura;
    private FilterPostProcessor fpp;
    private Captura captura;
    /** Lo que se ve: una primitiva o un modelo del proyecto (un Node, con todas sus geometrías). */
    private com.jme3.scene.Spatial geo;
    /** El radio de lo que se ve: la cámara se acerca y se aleja en proporción. */
    private float radio = 0.95f;
    private Material mat;
    private float yaw = 0.6f, pitch = 0.35f, dist = 3.2f;
    private boolean girar = true, pausa;
    /** Marcas pedidas (etapa 2): se contestan cuando sale el primer cuadro con todo lo anterior ya hecho, también en pausa. */
    private final List<Long> marcas = new ArrayList<>();
    // la luz de prueba y el bloom (etapa 1, paso 4)
    static final List<String> LUCES = List.of("estudio", "oscuro", "lampara", "antorcha", "sol");
    private String luz = "estudio";
    private final List<com.jme3.light.Light> luces = new ArrayList<>();
    private com.jme3.light.SpotLight lampara;
    private com.jme3.light.PointLight antorcha;
    private BloomFilter bloom;
    private boolean bloomSi = true;
    private float bloomFuerza = 2.0f;
    private BloomFilter.GlowMode glowModo = BloomFilter.GlowMode.Objects;
    private int cuadrosSeg;
    private double leerMsSeg;
    private float reloj;

    public static void main(String[] args) throws Exception {
        Motor m = new Motor();
        for (int i = 0; i < args.length; i++) {
            String a = args[i];
            switch (a) {
                case "--shm" -> m.shm = Path.of(args[++i]);
                case "--ancho" -> m.ancho = Integer.parseInt(args[++i]);
                case "--alto" -> m.alto = Integer.parseInt(args[++i]);
                case "--recursos" -> m.recursos.add(Path.of(args[++i]));
                case "--raiz" -> m.raiz = Path.of(args[++i]);
                case "--trabajo" -> m.trabajo = Path.of(args[++i]);
                case "--luz" -> m.luz = args[++i];
                case "--bloom" -> { // --bloom no | INTENSIDAD[:Objects|Scene]
                    String b = args[++i];
                    if (b.equals("no")) m.bloomSi = false;
                    else {
                        String[] bm = b.split(":", 2);
                        m.bloomFuerza = Float.parseFloat(bm[0]);
                        if (bm.length == 2) m.glowModo = BloomFilter.GlowMode.valueOf(bm[1]);
                    }
                }
                case "--material" -> m.material = args[++i];
                case "--modelo" -> m.modelo = args[++i];
                case "--param" -> {
                    String[] kv = args[++i].split("=", 2);
                    if (kv.length != 2) falla("--param va como CLAVE=VALOR: " + args[i]);
                    m.params.put(kv[0], kv[1]);
                }
                default -> falla("no conozco «" + a + "»");
            }
        }
        if (m.shm == null) falla("falta --shm");
        m.ancho = acotar(m.ancho, 16, ANCHO_MAX);
        m.alto = acotar(m.alto, 16, ALTO_MAX);
        m.abrirMemoria();

        AppSettings s = new AppSettings(true);
        s.setResolution(m.ancho, m.alto);
        s.setGammaCorrection(true);
        s.setFrameRate(60);
        s.setVSync(false);
        s.setAudioRenderer(null); // el taller no suena
        m.setSettings(s);
        m.setShowSettings(false);
        m.setPauseOnLostFocus(false);
        m.start(JmeContext.Type.OffscreenSurface);
    }

    static void falla(String msg) {
        evento("error", "msg", msg, "fatal", true);
        System.err.println("motor: " + msg);
        System.exit(2);
    }

    static int acotar(int v, int lo, int hi) { return Math.max(lo, Math.min(hi, v)); }

    /** Una línea JSON a la salida estándar: {"ev": nombre, k1: v1, …}. */
    static synchronized void evento(String nombre, Object... kv) {
        JsonObject o = new JsonObject();
        o.addProperty("ev", nombre);
        for (int i = 0; i + 1 < kv.length; i += 2) o.add((String) kv[i], GSON.toJsonTree(kv[i + 1]));
        System.out.println(GSON.toJson(o));
        System.out.flush();
    }

    private void abrirMemoria() throws Exception {
        long tam = CABECERA + 2 * TAM_SLOT;
        Files.deleteIfExists(shm);
        try (RandomAccessFile f = new RandomAccessFile(shm.toFile(), "rw")) {
            f.setLength(tam); // en tmpfs es disperso: solo ocupa lo que se escribe
            mem = f.getChannel().map(FileChannel.MapMode.READ_WRITE, 0, tam);
        }
        mem.order(ByteOrder.LITTLE_ENDIAN);
        mem.put(0, "CHTL".getBytes(StandardCharsets.US_ASCII));
        mem.putInt(4, 1);
        mem.putLong(8, 0);
    }

    // ---------- arranque ----------

    @Override
    public void simpleInitApp() {
        ASSETS = assetManager;
        YO = this;
        setDisplayStatView(false);
        setDisplayFps(false);
        if (flyCam != null) flyCam.setEnabled(false);
        // los recursos del proyecto, leídos de donde están; el classpath (Common/… de jME) al final
        assetManager.unregisterLocator("/", ClasspathLocator.class);
        for (Path r : carpetas()) assetManager.registerLocator(r.toString(), FileLocator.class);
        assetManager.registerLocator("/", ClasspathLocator.class);

        ponerLuz(luz);

        escucharVolcados(); // antes del primer material: si no compila, hace falta su volcado
        armarSalida(ancho, alto);
        ponerModelo(modelo);
        ponerMaterial(material, params);
        ponerBloom(null, null);
        lectorDeOrdenes();
        vigilar();
        evento("listo", "ancho", ancho, "alto", alto, "shm", shm.toString(),
                "jme", com.jme3.system.JmeVersion.FULL_NAME.replaceFirst("^jMonkeyEngine\\s*", ""),
                "renderer", String.valueOf(renderer.getCaps().contains(com.jme3.renderer.Caps.OpenGLES30) ? "gles3" : "gl"));
    }

    /** El FrameBuffer propio (sRGB, como el juego), el bloom y la captura, al tamaño dado. */
    private void armarSalida(int w, int h) {
        if (captura != null) viewPort.removeProcessor(captura);
        if (fpp != null) viewPort.removeProcessor(fpp);
        ancho = w;
        alto = h;
        fb = new FrameBuffer(w, h, 1);
        fb.setDepthTarget(FrameBuffer.FrameBufferTarget.newTarget(Image.Format.Depth));
        fb.addColorTarget(FrameBuffer.FrameBufferTarget.newTarget(Image.Format.RGBA8));
        fb.setSrgb(true);
        viewPort.setOutputFrameBuffer(fb);
        cam.resize(w, h, true);
        cam.setFrustumPerspective(40f, (float) w / h, Math.max(0.001f, radio * 0.05f), Math.max(200f, radio * 100f));
        lectura = BufferUtils.createByteBuffer(w * h * 4);
        fpp = new FilterPostProcessor(assetManager);
        bloom = new BloomFilter(glowModo);
        bloom.setBloomIntensity(bloomFuerza);
        bloom.setEnabled(bloomSi);
        fpp.addFilter(bloom);
        viewPort.addProcessor(fpp);
        captura = new Captura();
        viewPort.addProcessor(captura); // después del bloom: lee lo que quedó en fb
    }

    /**
     * La luz de prueba. Sirve a los materiales que usan las luces de jME (Lighting, PBR, los shaders con g_LightData);
     * los que traen su luz en sus perillas (como los de Vein Diggers) no se enteran: ahí se mueven sus perillas.
     *   estudio: ambiente y un sol blanco · oscuro: casi nada (para ver lo que brilla solo) · lampara: un foco desde
     *   la cámara, como la del casco · antorcha: una luz cálida al costado, que titila · sol: sol fuerte con cielo.
     */
    private void ponerLuz(String nombre) {
        if (!LUCES.contains(nombre)) throw new IllegalArgumentException("no conozco la luz «" + nombre + "»: " + String.join(", ", LUCES));
        for (var l : luces) rootNode.removeLight(l);
        luces.clear();
        lampara = null;
        antorcha = null;
        ColorRGBA fondo = new ColorRGBA(0.012f, 0.012f, 0.02f, 1);
        switch (nombre) {
            case "estudio" -> {
                luces.add(new AmbientLight(new ColorRGBA(0.22f, 0.22f, 0.26f, 1)));
                luces.add(new DirectionalLight(new Vector3f(-0.5f, -0.8f, -0.4f).normalizeLocal(), ColorRGBA.White.mult(1.1f)));
            }
            case "oscuro" -> {
                luces.add(new AmbientLight(new ColorRGBA(0.015f, 0.015f, 0.02f, 1)));
                fondo = new ColorRGBA(0.003f, 0.003f, 0.005f, 1);
            }
            case "lampara" -> {
                luces.add(new AmbientLight(new ColorRGBA(0.02f, 0.02f, 0.025f, 1)));
                lampara = new com.jme3.light.SpotLight();
                lampara.setColor(new ColorRGBA(1f, 0.95f, 0.85f, 1).mult(1.8f));
                lampara.setSpotRange(30f);
                lampara.setSpotInnerAngle(12 * FastMath.DEG_TO_RAD);
                lampara.setSpotOuterAngle(24 * FastMath.DEG_TO_RAD);
                luces.add(lampara);
                fondo = new ColorRGBA(0.004f, 0.004f, 0.006f, 1);
            }
            case "antorcha" -> {
                luces.add(new AmbientLight(new ColorRGBA(0.03f, 0.025f, 0.03f, 1)));
                antorcha = new com.jme3.light.PointLight(new Vector3f(1.3f, 0.8f, 1.2f), new ColorRGBA(1f, 0.55f, 0.2f, 1).mult(2f), 6f);
                luces.add(antorcha);
                fondo = new ColorRGBA(0.006f, 0.004f, 0.004f, 1);
            }
            case "sol" -> {
                luces.add(new AmbientLight(new ColorRGBA(0.32f, 0.38f, 0.5f, 1)));
                luces.add(new DirectionalLight(new Vector3f(-0.4f, -0.75f, -0.3f).normalizeLocal(), new ColorRGBA(1f, 0.95f, 0.85f, 1).mult(1.4f)));
                fondo = new ColorRGBA(0.52f, 0.68f, 0.88f, 1); // el cielo del POC 8
            }
        }
        for (var l : luces) rootNode.addLight(l);
        viewPort.setBackgroundColor(fondo);
        luz = nombre;
        evento("luz", "nombre", nombre);
    }

    /** Si el material usa las luces de jME (si no, la luz de prueba no le cambia nada: la trae en sus perillas). */
    private static boolean usaLuces(Material m) {
        var tds = m.getMaterialDef().getTechniqueDefs("Default");
        if (tds == null) return false;
        for (var td : tds) if (td.getLightMode() != com.jme3.material.TechniqueDef.LightMode.Disable) return true;
        return false;
    }

    private void avisarCamara() {
        evento("camara", "yaw", Math.round(yaw * FastMath.RAD_TO_DEG * 10) / 10.0, "pitch", Math.round(pitch * FastMath.RAD_TO_DEG * 10) / 10.0,
                "dist", Math.round(dist * 1000) / 1000.0, "radio", Math.round(radio * 1000) / 1000.0, "girar", girar);
    }

    private void ponerBloom(Boolean si, Float fuerza) {
        if (si != null) bloomSi = si;
        if (fuerza != null) bloomFuerza = Math.max(0f, fuerza);
        bloom.setEnabled(bloomSi);
        bloom.setBloomIntensity(bloomFuerza);
        evento("bloom", "si", bloomSi, "fuerza", bloomFuerza, "modo", glowModo.name());
    }

    private void ponerModelo(String nombre) {
        Mesh m;
        Quaternion rot = new Quaternion();
        Vector3f desp = new Vector3f();
        switch (nombre) {
            case "esfera" -> m = new Sphere(48, 64, 0.7f);
            case "plano" -> { m = new Quad(1.4f, 1.4f); desp.set(-0.7f, -0.7f, 0); }
            case "cilindro" -> { m = new Cylinder(24, 64, 0.5f, 1.2f, true); rot.fromAngleAxis(FastMath.HALF_PI, Vector3f.UNIT_X); }
            case "toro" -> { m = new Torus(64, 32, 0.22f, 0.6f); rot.fromAngleAxis(FastMath.HALF_PI, Vector3f.UNIT_X); }
            case "cubo" -> m = new Box(0.55f, 0.55f, 0.55f);
            default -> {
                if (nombre.contains("/") || nombre.contains(".")) { cargarModelo(nombre); return; }
                evento("error", "msg", "no conozco el modelo «" + nombre + "»");
                return;
            }
        }
        Geometry g = new Geometry(nombre, m);
        if (!desp.equals(Vector3f.ZERO)) {
            // la malla del plano empieza en una esquina: se la corre para que gire alrededor de su centro
            m.setBuffer(com.jme3.scene.VertexBuffer.Type.Position, 3, desplazar(m, desp));
            m.updateBound();
        }
        g.setLocalRotation(rot);
        cambiarModelo(g, nombre);
    }

    /** Un modelo del proyecto (.glb, .gltf, .j3o, .obj), por su ruta de asset. Sin caché: así toma lo recién exportado. */
    private void cargarModelo(String asset) {
        com.jme3.scene.Spatial s;
        try {
            assetManager.deleteFromCache(new com.jme3.asset.ModelKey(asset));
            s = assetManager.loadModel(asset);
        } catch (Exception e) {
            evento("error", "msg", "no pude cargar el modelo «" + asset + "»: " + (e.getMessage() == null ? e : e.getMessage().trim()), "modelo", asset);
            evento("modelo", "nombre", modelo);
            return;
        }
        usada(asset);
        // centrado en el origen, sin cambiarle el tamaño (hay shaders que miden en metros)
        Node n = new Node(asset);
        n.attachChild(s);
        n.updateGeometricState();
        if (n.getWorldBound() instanceof com.jme3.bounding.BoundingBox b) s.move(b.getCenter().negate());
        cambiarModelo(n, asset);
    }

    private void cambiarModelo(com.jme3.scene.Spatial nuevo, String nombre) {
        if (geo != null) geo.removeFromParent();
        geo = nuevo;
        geo.updateGeometricState();
        float r = 0.95f;
        if (geo.getWorldBound() instanceof com.jme3.bounding.BoundingBox b) r = b.getExtent(null).length();
        else if (geo.getWorldBound() instanceof com.jme3.bounding.BoundingSphere b) r = b.getRadius();
        if (r > 0 && Float.isFinite(r)) {
            dist *= r / radio; // se ve del mismo tamaño que lo anterior
            radio = r;
        }
        // el plano cercano, en proporción (cambiar solo el cercano agranda el campo visual: se rearma todo)
        cam.setFrustumPerspective(40f, (float) cam.getWidth() / cam.getHeight(), Math.max(0.001f, radio * 0.05f), Math.max(200f, radio * 100f));
        if (mat != null) geo.setMaterial(mat);
        rootNode.attachChild(geo);
        modelo = nombre;
        evento("modelo", "nombre", nombre, "radio", Math.round(radio * 1000) / 1000.0, "geometrias", contarGeometrias(geo));
        rangoUV = medirUV(geo);
        avisarLectura(null);
        if (mat != null) {
            try { precompilar(mat); }
            catch (Exception ex) { fallo(ex, material); } // un modelo sin lo que el shader pide (UV, tangentes…)
        }
    }

    private static int contarGeometrias(com.jme3.scene.Spatial s) {
        if (s instanceof Geometry) return 1;
        int n = 0;
        if (s instanceof Node nd) for (var c : nd.getChildren()) n += contarGeometrias(c);
        return n;
    }

    private static float[] desplazar(Mesh m, Vector3f d) {
        var b = (java.nio.FloatBuffer) m.getBuffer(com.jme3.scene.VertexBuffer.Type.Position).getData();
        float[] p = new float[b.limit()];
        b.rewind();
        b.get(p);
        for (int i = 0; i < p.length; i += 3) { p[i] += d.x; p[i + 1] += d.y; p[i + 2] += d.z; }
        return p;
    }

    static final String LIGHTING = "Common/MatDefs/Light/Lighting.j3md";

    /** El que se pidió último (aunque no compile): al recargar se lo vuelve a intentar. */
    private String deseado = "";
    private Map<String, String> deseadoParams = Map.of();

    private Material materialLighting() {
        Material m = new Material(assetManager, LIGHTING);
        m.setBoolean("UseMaterialColors", true);
        m.setColor("Diffuse", new ColorRGBA().setAsSrgb(0.75f, 0.78f, 0.82f, 1));
        m.setColor("Ambient", new ColorRGBA().setAsSrgb(0.75f, 0.78f, 0.82f, 1));
        m.setColor("Specular", ColorRGBA.White);
        m.setFloat("Shininess", 32f);
        return m;
    }

    /** Carga el material (un .j3md del proyecto o de jME) con sus perillas y lo precompila con y sin Glow. */
    private void ponerMaterial(String def, Map<String, String> ps) {
        deseado = def == null ? "" : def;
        deseadoParams = new LinkedHashMap<>(ps);
        Material nuevo;
        try {
            nuevo = deseado.isEmpty() ? materialLighting() : new Material(assetManager, deseado);
            for (var e : ps.entrySet()) ponerParam(nuevo, e.getKey(), e.getValue());
        } catch (Exception ex) {
            fallo(ex, deseado);
            return;
        }
        if (probar(nuevo)) avisarLectura(null);
    }

    /**
     * Pone el material en el modelo si compila. Si no, avisa el error (con el archivo y la línea) y sigue el último
     * que andaba; si no había ninguno, el de luces de jME.
     */
    private boolean probar(Material nuevo) {
        Material viejo = mat;
        geo.setMaterial(nuevo);
        volcado = null;
        try {
            precompilar(nuevo);
        } catch (Exception ex) {
            if (viejo != null) geo.setMaterial(viejo);
            fallo(ex, nuevo.getMaterialDef().getAssetName());
            if (viejo == null) { mat = materialLighting(); geo.setMaterial(mat); material = LIGHTING; evento("material", "def", LIGHTING); avisarPerillas(); }
            return false;
        }
        mat = nuevo;
        material = nuevo.getMaterialDef().getAssetName();
        evento("material", "def", material, "luces", usaLuces(nuevo));
        avisarPerillas();
        return true;
    }

    private void fallo(Exception ex, String def) {
        Map<String, Object> e = new LinkedHashMap<>(ErrorDeShader.de(ex, volcado, carpetas()));
        e.put("material", def);
        e.put("msg", ex.getMessage() == null ? ex.toString() : ex.getMessage().trim());
        Object[] kv = new Object[e.size() * 2];
        int i = 0;
        for (var x : e.entrySet()) { kv[i++] = x.getKey(); kv[i++] = x.getValue(); }
        evento("error", kv);
    }

    /**
     * Los errores de un shader en jME aparecen recién al dibujar (y ahí tiran la aplicación): se compila antes, con y
     * sin la técnica Glow, que es la que usa el bloom en modo Objects.
     */
    // ---------- las vistas chicas de los nodos (el grafo) ----------
    //
    // Una esfera por nodo, cada una en su cuadrito de una imagen aparte (MINI_COLS por fila, de abajo hacia arriba como
    // la da OpenGL). Es una sola escena, vista desde muy lejos con un ángulo muy chico: casi sin perspectiva, así cada
    // esfera ve la cámara de frente (VIEW, Facing y Fresnel dan lo mismo que en la vista grande). Las esferas giran
    // como gira la cámara grande. Todas usan el mismo material (el _Mini que genera Chimu) con otra perilla Ver: se
    // compila una sola vez. Van a otra memoria compartida, igual a la grande ("CHTM"; en 28 la cantidad de vistas).
    // (Una ventanita por esfera, con setViewPort, salía aplastada en ANGLE.)

    static final int MINI_LADO = 128, MINI_COLS = 8, MINI_MAX = 64;
    static final int MINI_W = MINI_LADO * MINI_COLS, MINI_H = MINI_LADO * (MINI_MAX / MINI_COLS);
    static final long MINI_SLOT = (long) MINI_W * MINI_H * 4;
    private MappedByteBuffer memMini;
    private Path shmMini;
    private long seqMini;
    private FrameBuffer fbMini;
    private ByteBuffer lecturaMini;
    static final float MINI_LEJOS = 400f;
    private ViewPort miniVP;
    private Node miniRaiz;
    private final List<Geometry> miniGeos = new ArrayList<>();
    private final List<Material> miniMats = new ArrayList<>();

    private void quitarMinis() {
        if (miniVP != null) renderManager.removePreView(miniVP);
        miniVP = null;
        miniRaiz = null;
        miniGeos.clear();
        miniMats.clear();
    }

    /** def: el .j3md de las vistas chicas; n: cuántas (0: ninguna, se apagan). */
    private void armarMinis(String def, int n) {
        quitarMinis();
        n = Math.min(n, MINI_MAX);
        if (n <= 0 || def.isEmpty()) {
            evento("minis", "n", 0);
            return;
        }
        Material base;
        try {
            base = new Material(assetManager, def);
            if (mat != null) for (MatParam p : mat.getParams()) { // las perillas como están en la vista grande
                if (base.getMaterialDef().getMaterialParam(p.getName()) != null) base.setParam(p.getName(), p.getVarType(), p.getValue());
            }
        } catch (Exception e) {
            evento("minis", "n", 0, "msg", def + ": " + e.getMessage());
            return;
        }
        try {
            if (memMini == null) {
                shmMini = Path.of(shm + "-mini");
                Files.deleteIfExists(shmMini);
                try (RandomAccessFile f = new RandomAccessFile(shmMini.toFile(), "rw")) {
                    f.setLength(CABECERA + 2 * MINI_SLOT);
                    memMini = f.getChannel().map(FileChannel.MapMode.READ_WRITE, 0, CABECERA + 2 * MINI_SLOT);
                }
                memMini.order(ByteOrder.LITTLE_ENDIAN);
                memMini.put(0, "CHTM".getBytes(StandardCharsets.US_ASCII));
                memMini.putInt(4, 1);
                fbMini = new FrameBuffer(MINI_W, MINI_H, 1);
                fbMini.setDepthTarget(FrameBuffer.FrameBufferTarget.newTarget(Image.Format.Depth));
                fbMini.addColorTarget(FrameBuffer.FrameBufferTarget.newTarget(Image.Format.RGBA8));
                fbMini.setSrgb(true);
                lecturaMini = BufferUtils.createByteBuffer(MINI_W * MINI_H * 4);
            }
        } catch (Exception e) {
            evento("minis", "n", 0, "msg", "shared memory: " + e.getMessage());
            return;
        }
        int filas = MINI_MAX / MINI_COLS;
        Camera c = new Camera(MINI_W, MINI_H);
        c.setFrustumPerspective(2f * FastMath.atan(filas / 2f / MINI_LEJOS) * FastMath.RAD_TO_DEG, MINI_W / (float) MINI_H, MINI_LEJOS - 5f, MINI_LEJOS + 5f);
        c.setLocation(new Vector3f(0, 0, MINI_LEJOS));
        c.lookAt(Vector3f.ZERO, Vector3f.UNIT_Y);
        miniVP = renderManager.createPreView("minis", c);
        miniVP.setClearFlags(true, true, true);
        miniVP.setBackgroundColor(new ColorRGBA(0.035f, 0.03f, 0.05f, 1f));
        miniVP.setOutputFrameBuffer(fbMini);
        miniRaiz = new Node("minis");
        Sphere esfera = new Sphere(32, 32, 0.46f);
        for (int k = 0; k < n; k++) {
            int col = k % MINI_COLS, fila = k / MINI_COLS; // fila 0 abajo, como en la imagen que da OpenGL
            Geometry g = new Geometry("mini" + k, esfera);
            Material m = base.clone();
            m.setFloat("Ver", k);
            g.setMaterial(m);
            g.setLocalTranslation(col + 0.5f - MINI_COLS / 2f, fila + 0.5f - filas / 2f, 0);
            miniRaiz.attachChild(g);
            miniGeos.add(g);
            miniMats.add(m);
        }
        miniRaiz.updateGeometricState();
        miniVP.attachScene(miniRaiz);
        try { // se compila una vez, acá: si no compila, sin vistas chicas (la grande sigue)
            renderManager.preloadScene(miniRaiz);
        } catch (Exception e) {
            quitarMinis();
            evento("minis", "n", 0, "msg", e.getMessage());
            return;
        }
        miniVP.addProcessor(new CapturaMini());
        evento("minis", "n", n, "shm", shmMini.toString(), "lado", MINI_LADO, "cols", MINI_COLS, "w", MINI_W, "h", MINI_H);
    }

    /** Cada cuadro: las esferas giran como si la cámara chica fuera la grande. */
    private void moverMinis(float tpf) {
        if (miniVP == null) return;
        miniVP.setEnabled(!pausa);
        Quaternion r = miniVP.getCamera().getRotation().mult(cam.getRotation().inverse());
        for (Geometry g : miniGeos) g.setLocalRotation(r);
        miniRaiz.updateLogicalState(tpf);
        miniRaiz.updateGeometricState();
    }

    private final class CapturaMini implements SceneProcessor {
        private RenderManager rm;
        @Override public void initialize(RenderManager rm, ViewPort vp) { this.rm = rm; }
        @Override public void reshape(ViewPort vp, int w, int h) { }
        @Override public boolean isInitialized() { return rm != null; }
        @Override public void preFrame(float tpf) { }
        @Override public void postQueue(RenderQueue rq) { }
        @Override public void postFrame(FrameBuffer out) {
            if (pausa || memMini == null) return;
            lecturaMini.clear();
            rm.getRenderer().readFrameBufferWithFormat(fbMini, lecturaMini, Image.Format.RGBA8);
            int slot = (int) ((seqMini + 1) & 1);
            memMini.put((int) (CABECERA + slot * MINI_SLOT), lecturaMini, 0, MINI_W * MINI_H * 4);
            memMini.putInt(16, slot);
            memMini.putInt(20, MINI_W);
            memMini.putInt(24, MINI_H);
            memMini.putInt(28, miniGeos.size());
            VarHandle.releaseFence();
            seqMini++;
            memMini.putLong(8, seqMini);
        }
        @Override public void cleanup() { }
        @Override public void setProfiler(AppProfiler p) { }
    }

    private void precompilar(Material m) {
        renderManager.preloadScene(geo);
        if (m.getMaterialDef().getTechniqueDefsNames().contains("Glow")) {
            m.selectTechnique("Glow", renderManager);
            renderManager.preloadScene(geo);
        }
        m.selectTechnique("Default", renderManager);
    }

    // ---------- la recarga en vivo ----------

    /** El último «Bad compile of:» que dejó jME en su registro: el shader entero, numerado, con sus #import adentro. */
    private volatile String volcado;
    private volatile long recargarEn; // nanoTime; 0: nada
    private final java.util.Set<String> cambiados = java.util.concurrent.ConcurrentHashMap.newKeySet();

    private void escucharVolcados() {
        var h = new java.util.logging.Handler() {
            @Override public void publish(java.util.logging.LogRecord r) {
                if (r.getMessage() != null && r.getMessage().startsWith("Bad compile of:") && r.getParameters() != null
                        && r.getParameters().length > 0) volcado = String.valueOf(r.getParameters()[0]);
            }
            @Override public void flush() { }
            @Override public void close() { }
        };
        java.util.logging.Logger.getLogger("com.jme3.renderer.opengl.GLRenderer").addHandler(h);
    }

    /** Donde se buscan los assets, en orden: las carpetas de recursos y la raíz del proyecto. */
    List<Path> carpetas() {
        List<Path> l = new ArrayList<>();
        if (trabajo != null) l.add(trabajo);
        l.addAll(recursos);
        if (raiz != null) l.add(raiz);
        return l;
    }

    /** Una textura cargada desde la raíz (no desde los recursos): se vigila su carpeta, sin bajar a las de adentro. */
    static void usada(String asset) {
        Motor m = YO;
        if (m == null || m.raiz == null || asset == null || asset.isEmpty()) return;
        for (Path r : m.recursos) if (Files.exists(r.resolve(asset))) return;
        Path p = m.raiz.resolve(asset);
        if (Files.exists(p)) m.porVigilar.add(p.getParent());
    }

    /** Vigila las carpetas de recursos: al guardar un shader, un .j3md o una textura, se recarga el material. */
    private void vigilar() {
        Thread t = new Thread(() -> {
            try (var ws = java.nio.file.FileSystems.getDefault().newWatchService()) {
                Map<java.nio.file.WatchKey, Path> dirs = new java.util.HashMap<>();
                java.util.Set<Path> sueltas = new java.util.HashSet<>();
                for (Path r : recursos) registrar(ws, r, dirs);
                while (true) {
                    for (Path d; (d = porVigilar.poll()) != null; )
                        if (sueltas.add(d) && !dirs.containsValue(d))
                            dirs.put(d.register(ws, java.nio.file.StandardWatchEventKinds.ENTRY_CREATE,
                                    java.nio.file.StandardWatchEventKinds.ENTRY_MODIFY, java.nio.file.StandardWatchEventKinds.ENTRY_DELETE), d);
                    var k = ws.poll(250, java.util.concurrent.TimeUnit.MILLISECONDS);
                    if (k == null) continue;
                    Path dir = dirs.get(k);
                    for (var ev : k.pollEvents()) {
                        if (!(ev.context() instanceof Path nombre) || dir == null) continue;
                        Path p = dir.resolve(nombre);
                        if (ev.kind() == java.nio.file.StandardWatchEventKinds.ENTRY_CREATE && Files.isDirectory(p) && !sueltas.contains(dir)) {
                            registrar(ws, p, dirs);
                            continue;
                        }
                        String n = nombre.toString().toLowerCase();
                        if (n.matches(".*\\.(frag|vert|glsl|glsllib|j3md|j3m|png|jpg|jpeg|tga|dds|ktx|hdr|glb|gltf|bin|j3o|obj|mtl)$")) {
                            cambiados.add(relativo(p));
                            recargarEn = System.nanoTime() + 150_000_000L; // los editores guardan en varios pasos
                        }
                    }
                    if (!k.reset()) dirs.remove(k);
                }
            } catch (Exception e) {
                evento("aviso", "msg", "no puedo vigilar los recursos: " + e.getMessage());
            }
        }, "vigia");
        t.setDaemon(true);
        t.start();
    }

    private void registrar(java.nio.file.WatchService ws, Path raiz, Map<java.nio.file.WatchKey, Path> dirs) throws java.io.IOException {
        try (var st = Files.walk(raiz)) {
            for (Path d : (Iterable<Path>) st.filter(Files::isDirectory)::iterator) {
                dirs.put(d.register(ws, java.nio.file.StandardWatchEventKinds.ENTRY_CREATE,
                        java.nio.file.StandardWatchEventKinds.ENTRY_MODIFY, java.nio.file.StandardWatchEventKinds.ENTRY_DELETE), d);
            }
        }
    }

    private String relativo(Path p) {
        for (Path r : carpetas()) if (p.startsWith(r)) return r.relativize(p).toString().replace('\\', '/');
        return p.toString();
    }

    /** Rearma el material desde cero (sin caché) con las perillas que tiene ahora; si no compila, sigue el anterior. */
    private void recargar() {
        var lista = new ArrayList<>(cambiados);
        cambiados.clear();
        java.util.Collections.sort(lista);
        assetManager.clearCache();
        String que = String.join(", ", lista);
        // el modelo que se ve, vuelto a exportar: se lo carga de nuevo (con el material de ahora)
        if (modelo.contains("/") || modelo.contains(".")) {
            String dir = modelo.contains("/") ? modelo.substring(0, modelo.lastIndexOf('/') + 1) : "";
            boolean delModelo = lista.stream().anyMatch(x -> x.equals(modelo) || (x.startsWith(dir) && x.matches(".*\\.(bin|mtl)$")));
            if (delModelo) {
                cargarModelo(modelo);
                if (lista.stream().allMatch(x -> x.matches(".*\\.(glb|gltf|bin|j3o|obj|mtl)$"))) {
                    evento("recargado", "archivos", que);
                    return;
                }
            }
        }
        // si lo que se pidió no compilaba, se lo vuelve a intentar con sus perillas
        if (!deseado.equals(material) && !(deseado.isEmpty() && material.equals(LIGHTING))) {
            Map<String, String> ps = deseadoParams;
            String d = deseado;
            ponerMaterial(d, ps);
            if (mat != null && mat.getMaterialDef().getAssetName().equals(d)) evento("recargado", "archivos", que);
            return;
        }
        Material nuevo;
        try {
            nuevo = new Material(assetManager, material);
            for (MatParam p : mat.getParams()) {
                if (nuevo.getMaterialDef().getMaterialParam(p.getName()) == null) continue; // la perilla ya no está
                Object v = p.getValue();
                if (v instanceof com.jme3.texture.Texture tx && tx.getKey() instanceof com.jme3.asset.TextureKey tk) {
                    com.jme3.texture.Texture otra = assetManager.loadTexture(tk);
                    Lectura.de(Lectura.texto(tx) + "x").aplicar(otra); // la textura vuelve a leerse como estaba (borde, filtro)
                    v = otra;
                }
                nuevo.setParam(p.getName(), p.getVarType(), v);
            }
        } catch (Exception ex) {
            fallo(ex, material);
            return;
        }
        if (probar(nuevo)) evento("recargado", "archivos", que);
    }

    // ---------- las perillas ----------

    /** Una perilla como está escrita en el .j3md: su tipo tal cual (Color y no Vector4) y el comentario que la explica. */
    record Declarada(String nombre, String texto, String nota) { }

    /** Las perillas del .j3md en el orden en que están escritas, con sus comentarios (// arriba o al lado). */
    private List<Declarada> declaradas(com.jme3.material.MaterialDef md) {
        List<Declarada> out = new ArrayList<>();
        try (var in = assetManager.locateAsset(new com.jme3.asset.AssetKey<>(md.getAssetName())).openStream()) {
            String txt = new String(in.readAllBytes(), StandardCharsets.UTF_8);
            int i = txt.indexOf("MaterialParameters");
            int a = i < 0 ? -1 : txt.indexOf('{', i);
            if (a >= 0) {
                int prof = 1, b = a + 1;
                while (b < txt.length() && prof > 0) {
                    char c = txt.charAt(b++);
                    if (c == '{') prof++;
                    else if (c == '}') prof--;
                }
                StringBuilder nota = new StringBuilder();
                for (String l : txt.substring(a + 1, b - 1).split("\\R")) {
                    l = l.trim();
                    if (l.isEmpty()) { nota.setLength(0); continue; }
                    if (l.startsWith("//")) {
                        if (nota.length() > 0) nota.append(' ');
                        nota.append(l.substring(2).trim());
                        continue;
                    }
                    String al = "";
                    int ci = l.indexOf("//");
                    if (ci >= 0) { al = l.substring(ci + 2).trim(); l = l.substring(0, ci).trim(); }
                    int dp = l.indexOf(':');
                    String[] t = (dp >= 0 ? l.substring(0, dp) : l).trim().split("\\s+");
                    if (t.length >= 2) {
                        String n = (nota + (nota.length() > 0 && !al.isEmpty() ? " " : "") + al).trim();
                        out.add(new Declarada(t[1], t[0], n));
                    }
                    nota.setLength(0);
                }
            }
        } catch (Exception e) {
            evento("aviso", "msg", "no pude leer el texto de " + md.getAssetName() + ": " + e.getMessage());
        }
        // lo que el texto no dejó leer, igual va (al final, por nombre)
        var vistos = new java.util.HashSet<String>();
        for (var d : out) vistos.add(d.nombre());
        md.getMaterialParams().stream().map(MatParam::getName).filter(n -> !vistos.contains(n)).sorted()
                .forEach(n -> out.add(new Declarada(n, md.getMaterialParam(n).getVarType().name(), "")));
        return out;
    }

    private void avisarPerillas() {
        var md = mat.getMaterialDef();
        List<Map<String, Object>> l = new ArrayList<>();
        for (Declarada d : declaradas(md)) {
            MatParam p = md.getMaterialParam(d.nombre());
            if (p == null) continue;
            Map<String, Object> o = new LinkedHashMap<>();
            o.put("k", d.nombre());
            o.put("tipo", p.getVarType().name());
            o.put("texto", d.texto());
            o.put("def", valorTexto(p.getValue(), d.texto()));
            o.put("v", valorDe(d.nombre()));
            if (!d.nota().isEmpty()) o.put("nota", d.nota());
            l.add(o);
        }
        evento("perillas", "def", md.getAssetName(), "lista", l);
    }

    private String valorDe(String k) {
        MatParam p = mat.getParam(k);
        String texto = "";
        MatParam pd = mat.getMaterialDef().getMaterialParam(k);
        if (pd != null && pd.getVarType() == VarType.Vector4) texto = esColor(k) ? "Color" : "Vector4";
        return p == null ? "" : valorTexto(p.getValue(), texto);
    }

    private final Map<String, Boolean> colores = new java.util.HashMap<>();

    private boolean esColor(String k) {
        return colores.computeIfAbsent(mat.getMaterialDef().getAssetName() + "/" + k, x ->
                declaradas(mat.getMaterialDef()).stream().anyMatch(d -> d.nombre().equals(k) && d.texto().equals("Color")));
    }

    /**
     * Cómo se lee una textura (req002): borde, filtro y anisotropía. Viaja en el valor de la perilla, delante de la ruta,
     * con las palabras de un .j3m de jME: «WrapRepeat MinTrilinear Aniso8 texturas/x.png». Sin palabras: lo de jME
     * (estirar el borde, trilinear). Por eje: WrapRepeat_S, WrapEdgeClamp_T…
     */
    static final class Lectura {
        String ruta = "";
        com.jme3.texture.Texture.WrapMode s, t;
        com.jme3.texture.Texture.MinFilter min;
        com.jme3.texture.Texture.MagFilter mag;
        int aniso;

        static Lectura de(String v) {
            Lectura l = new Lectura();
            String[] ps = v.trim().split("\\s+");
            int i = 0;
            for (; i < ps.length - 1; i++) {
                String w = ps[i];
                if (w.startsWith("Wrap")) {
                    String eje = w.endsWith("_S") ? "S" : w.endsWith("_T") ? "T" : "";
                    String modo = w.substring(4, w.length() - (eje.isEmpty() ? 0 : 2));
                    com.jme3.texture.Texture.WrapMode m = com.jme3.texture.Texture.WrapMode.valueOf(modo);
                    if (!eje.equals("T")) l.s = m;
                    if (!eje.equals("S")) l.t = m;
                } else if (w.startsWith("Min")) {
                    l.min = com.jme3.texture.Texture.MinFilter.valueOf(w.substring(3));
                } else if (w.startsWith("Mag")) {
                    l.mag = com.jme3.texture.Texture.MagFilter.valueOf(w.substring(3));
                } else if (w.startsWith("Aniso")) {
                    l.aniso = Integer.parseInt(w.substring(5));
                } else break;
            }
            l.ruta = String.join(" ", java.util.Arrays.copyOfRange(ps, i, ps.length));
            return l;
        }

        void aplicar(com.jme3.texture.Texture tx) {
            if (s != null) tx.setWrap(com.jme3.texture.Texture.WrapAxis.S, s);
            if (t != null) tx.setWrap(com.jme3.texture.Texture.WrapAxis.T, t);
            if (min != null) tx.setMinFilter(min);
            if (mag != null) tx.setMagFilter(mag);
            if (aniso > 0) tx.setAnisotropicFilter(aniso);
        }

        /** Las palabras de cómo se lee tx, solo lo que no es lo de jME; con un espacio al final si hay alguna. */
        static String texto(com.jme3.texture.Texture tx) {
            StringBuilder b = new StringBuilder();
            var ws = tx.getWrap(com.jme3.texture.Texture.WrapAxis.S);
            var wt = tx.getWrap(com.jme3.texture.Texture.WrapAxis.T);
            var def = com.jme3.texture.Texture.WrapMode.EdgeClamp;
            if (ws == wt) {
                if (ws != def) b.append("Wrap").append(ws).append(' ');
            } else {
                if (ws != def) b.append("Wrap").append(ws).append("_S ");
                if (wt != def) b.append("Wrap").append(wt).append("_T ");
            }
            if (tx.getMinFilter() != com.jme3.texture.Texture.MinFilter.Trilinear) b.append("Min").append(tx.getMinFilter()).append(' ');
            if (tx.getMagFilter() != com.jme3.texture.Texture.MagFilter.Bilinear) b.append("Mag").append(tx.getMagFilter()).append(' ');
            if (tx.getAnisotropicFilter() > 1) b.append("Aniso").append(tx.getAnisotropicFilter()).append(' ');
            return b.toString();
        }
    }

    /** El valor como lo ve la persona: los Color en sRGB (#rrggbbaa), los vectores con espacios, la textura por su ruta. */
    static String valorTexto(Object o, String texto) {
        if (o == null) return "";
        if (o instanceof ColorRGBA c) {
            if (!texto.equals("Color")) return c.r + " " + c.g + " " + c.b + " " + c.a;
            ColorRGBA s = c.getAsSrgb();
            return String.format("#%02x%02x%02x%02x", b8(s.r), b8(s.g), b8(s.b), b8(c.a));
        }
        if (o instanceof Vector4f v) return v.x + " " + v.y + " " + v.z + " " + v.w;
        if (o instanceof Vector3f v) return v.x + " " + v.y + " " + v.z;
        if (o instanceof Vector2f v) return v.x + " " + v.y;
        if (o instanceof com.jme3.texture.Texture t) return t.getKey() != null ? Lectura.texto(t) + t.getKey().getName() : "(generated)";
        return String.valueOf(o);
    }

    private static int b8(float f) { return Math.round(Math.max(0, Math.min(1, f)) * 255); }

    /** Cambia una perilla; si así el shader no compila, la deja como estaba y avisa. Siempre contesta el valor que quedó. */
    private void cambiarParam(String k, String v) {
        MatParam antes = mat.getParam(k);
        Object viejo = antes == null ? null : antes.getValue();
        VarType tipo = antes == null ? null : antes.getVarType();
        try {
            ponerParam(mat, k, v);
            precompilar(mat);
        } catch (Exception e) {
            try {
                if (viejo == null) mat.clearParam(k);
                else mat.setParam(k, tipo, viejo);
                precompilar(mat);
            } catch (Exception ignored) {
            }
            evento("error", "msg", k + ": " + e.getMessage(), "k", k);
        }
        for (Material m : miniMats) {
            if (m.getMaterialDef().getMaterialParam(k) == null) continue;
            try { ponerParam(m, k, v); } catch (Exception ignored) { }
        }
        evento("param", "k", k, "v", valorDe(k));
        if (tipo == VarType.Texture2D || (mat.getParam(k) != null && mat.getParam(k).getVarType() == VarType.Texture2D)) avisarLectura(k);
    }

    /** UV0 del modelo: {umin, umax, vmin, vmax}; null si no tiene. */
    private float[] rangoUV;

    private static float[] medirUV(com.jme3.scene.Spatial s) {
        float[] r = {Float.MAX_VALUE, -Float.MAX_VALUE, Float.MAX_VALUE, -Float.MAX_VALUE};
        boolean hay[] = {false};
        s.depthFirstTraversal(sp -> {
            if (!(sp instanceof Geometry g)) return;
            var vb = g.getMesh().getBuffer(com.jme3.scene.VertexBuffer.Type.TexCoord);
            if (vb == null || !(vb.getData() instanceof java.nio.FloatBuffer fb)) return;
            hay[0] = true;
            for (int i = 0; i + 1 < fb.limit(); i += 2) {
                float u = fb.get(i), v = fb.get(i + 1);
                r[0] = Math.min(r[0], u); r[1] = Math.max(r[1], u);
                r[2] = Math.min(r[2], v); r[3] = Math.max(r[3], v);
            }
        });
        return hay[0] ? r : null;
    }

    /** Si el UV del modelo sale de 0–1 y una textura estira el borde en ese eje, se va a ver corrida: se avisa (req002). */
    private void avisarLectura(String solo) {
        if (mat == null || rangoUV == null) return;
        boolean fueraU = rangoUV[0] < -0.01f || rangoUV[1] > 1.01f, fueraV = rangoUV[2] < -0.01f || rangoUV[3] > 1.01f;
        if (!fueraU && !fueraV) return;
        for (MatParam p : mat.getParams()) {
            if (solo != null && !p.getName().equals(solo)) continue;
            if (!(p.getValue() instanceof com.jme3.texture.Texture2D tx)) continue;
            var clamp = com.jme3.texture.Texture.WrapMode.EdgeClamp;
            boolean u = fueraU && tx.getWrap(com.jme3.texture.Texture.WrapAxis.S) == clamp;
            boolean v = fueraV && tx.getWrap(com.jme3.texture.Texture.WrapAxis.T) == clamp;
            if (!u && !v) continue;
            evento("aviso", "msg", String.format(java.util.Locale.ROOT,
                    "WARNING UV0 goes %.1f–%.1f × %.1f–%.1f and %s stretches its edge%s: it will smear (knob %s --wrap repeat)",
                    rangoUV[0], rangoUV[1], rangoUV[2], rangoUV[3], p.getName(), u && v ? "" : u ? " in U" : " in V", p.getName()));
        }
    }

    private static void ponerParam(Material m, String k, String v) {
        MatParam p = m.getMaterialDef().getMaterialParam(k);
        if (p == null) throw new IllegalArgumentException("el material no tiene la perilla «" + k + "»");
        VarType t = p.getVarType();
        if (v.isEmpty()) { // vacío: sin valor (una textura que se saca)
            m.clearParam(k);
            return;
        }
        switch (t) {
            case Float -> m.setFloat(k, Float.parseFloat(v));
            case Int -> m.setInt(k, Integer.parseInt(v));
            case Boolean -> m.setBoolean(k, Boolean.parseBoolean(v));
            case Vector4 -> m.setColor(k, color(v));
            case Vector3 -> { float[] f = flotantes(v, 3); m.setVector3(k, new Vector3f(f[0], f[1], f[2])); }
            case Vector2 -> { float[] f = flotantes(v, 2); m.setVector2(k, new Vector2f(f[0], f[1])); }
            case Texture2D -> {
                Lectura l = Lectura.de(v);
                com.jme3.texture.Texture tx = ASSETS.loadTexture(l.ruta);
                l.aplicar(tx);
                m.setTexture(k, tx);
                usada(l.ruta);
            }
            default -> throw new IllegalArgumentException("todavía no sé poner una perilla de tipo " + t + " («" + k + "»)");
        }
    }

    /** "#rrggbb" o "#rrggbbaa" en sRGB (como los escribe un diseñador), o "r g b a" ya en lineal. */
    private static ColorRGBA color(String v) {
        if (v.startsWith("#")) {
            String h = v.substring(1);
            float r = Integer.parseInt(h.substring(0, 2), 16) / 255f;
            float g = Integer.parseInt(h.substring(2, 4), 16) / 255f;
            float b = Integer.parseInt(h.substring(4, 6), 16) / 255f;
            float a = h.length() >= 8 ? Integer.parseInt(h.substring(6, 8), 16) / 255f : 1f;
            return new ColorRGBA().setAsSrgb(r, g, b, a);
        }
        float[] f = flotantes(v, 4);
        return new ColorRGBA(f[0], f[1], f[2], f[3]);
    }

    private static float[] flotantes(String v, int n) {
        String[] p = v.trim().split("[\\s,]+");
        if (p.length != n) throw new IllegalArgumentException("se esperaban " + n + " números: «" + v + "»");
        float[] f = new float[n];
        for (int i = 0; i < n; i++) f[i] = Float.parseFloat(p[i]);
        return f;
    }

    // ---------- cada cuadro ----------

    @Override
    public void simpleUpdate(float tpf) {
        if (recargarEn != 0 && System.nanoTime() > recargarEn) { // también en pausa: el agente trabaja sin solapa
            recargarEn = 0;
            recargar();
        }
        if (pausa) { // sin solapa no se lee ni se muestra; la cámara igual sigue las órdenes (un agente trabaja así)
            try { Thread.sleep(50); } catch (InterruptedException ignored) { }
        } else if (girar) yaw += tpf * 0.45f;
        pitch = FastMath.clamp(pitch, -1.45f, 1.45f);
        dist = FastMath.clamp(dist, radio * 1.5f, radio * 40f); // más cerca, la cámara queda adentro del modelo
        float cp = FastMath.cos(pitch);
        cam.setLocation(new Vector3f(FastMath.sin(yaw) * cp * dist, FastMath.sin(pitch) * dist, FastMath.cos(yaw) * cp * dist));
        cam.lookAt(Vector3f.ZERO, Vector3f.UNIT_Y);
        if (lampara != null) { // la lámpara va con la cámara, un poco arriba, como la del casco
            lampara.setPosition(cam.getLocation().add(cam.getUp().mult(0.15f)));
            lampara.setDirection(cam.getDirection());
        }
        if (antorcha != null) { // al costado y adelante de la cámara (si no, al girar queda atrás); titila
            antorcha.setPosition(cam.getLocation().mult(0.55f).add(cam.getLeft().mult(1.3f)).add(cam.getUp().mult(0.5f)));
            float tt = timer.getTimeInSeconds();
            float f = 0.85f + 0.1f * FastMath.sin(tt * 9.1f) + 0.06f * FastMath.sin(tt * 23.7f + 1.3f) + 0.04f * (FastMath.nextRandomFloat() - 0.5f);
            antorcha.setColor(new ColorRGBA(1f, 0.55f, 0.2f, 1).mult(2f * f));
        }
        moverMinis(tpf);
        reloj += tpf;
        if (reloj >= 1f && !pausa) {
            evento("stats", "fps", cuadrosSeg, "leer_ms", cuadrosSeg > 0 ? Math.round(leerMsSeg / cuadrosSeg * 100) / 100.0 : 0);
            reloj -= 1f;
            cuadrosSeg = 0;
            leerMsSeg = 0;
        }
    }

    /** Después del bloom: lee el FrameBuffer y lo deja en la memoria compartida. */
    private final class Captura implements SceneProcessor {
        private RenderManager rm;
        @Override public void initialize(RenderManager rm, ViewPort vp) { this.rm = rm; }
        @Override public void reshape(ViewPort vp, int w, int h) { }
        @Override public boolean isInitialized() { return rm != null; }
        @Override public void preFrame(float tpf) { }
        @Override public void postQueue(RenderQueue rq) { }
        @Override public void postFrame(FrameBuffer out) {
            if (pausa && marcas.isEmpty()) return;
            long t0 = System.nanoTime();
            lectura.clear();
            // RGBA y no BGRA: ANGLE devuelve RGBA aunque se le pida BGRA (lo aprendido en Vein Diggers)
            rm.getRenderer().readFrameBufferWithFormat(fb, lectura, Image.Format.RGBA8);
            int slot = (int) ((seq + 1) & 1);
            int n = ancho * alto * 4;
            mem.put((int) (CABECERA + slot * TAM_SLOT), lectura, 0, n);
            mem.putInt(16, slot);
            mem.putInt(20, ancho);
            mem.putInt(24, alto);
            VarHandle.releaseFence();
            seq++;
            mem.putLong(8, seq);
            leerMsSeg += (System.nanoTime() - t0) / 1e6;
            cuadrosSeg++;
            for (long id : marcas) evento("marca", "id", id, "seq", seq);
            marcas.clear();
        }
        @Override public void cleanup() { }
        @Override public void setProfiler(AppProfiler p) { }
    }

    // ---------- órdenes ----------

    private void lectorDeOrdenes() {
        Thread t = new Thread(() -> {
            try (BufferedReader in = new BufferedReader(new InputStreamReader(System.in, StandardCharsets.UTF_8))) {
                String l;
                while ((l = in.readLine()) != null) {
                    if (l.isBlank()) continue;
                    JsonObject o;
                    try {
                        o = GSON.fromJson(l, JsonObject.class);
                    } catch (Exception e) {
                        evento("error", "msg", "orden ilegible: " + l);
                        continue;
                    }
                    enqueue(() -> atender(o));
                }
            } catch (Exception ignored) {
            }
            // se cerró la entrada: Chimu ya no está
            enqueue(() -> stop());
        }, "ordenes");
        t.setDaemon(true);
        t.start();
    }

    private void atender(JsonObject o) {
        String cmd = o.has("cmd") ? o.get("cmd").getAsString() : "";
        try {
            switch (cmd) {
                case "tam" -> {
                    int w = acotar(o.get("ancho").getAsInt(), 16, ANCHO_MAX), h = acotar(o.get("alto").getAsInt(), 16, ALTO_MAX);
                    if (w != ancho || h != alto) armarSalida(w, h);
                }
                case "orbita" -> {
                    yaw += o.get("dx").getAsFloat();
                    pitch += o.get("dy").getAsFloat();
                }
                case "zoom" -> dist *= o.get("f").getAsFloat();
                case "girar" -> girar = o.get("si").getAsBoolean();
                case "pausa" -> pausa = o.get("si").getAsBoolean();
                case "modelo" -> ponerModelo(o.get("nombre").getAsString());
                case "recargar" -> { // el grafo cambió: Chimu ya escribió el shader nuevo
                    cambiados.add(o.has("que") ? o.get("que").getAsString() : "graph");
                    recargar();
                }
                case "material" -> {
                    if (o.has("fresco")) assetManager.clearCache();
                    Map<String, String> ps = new LinkedHashMap<>();
                    if (o.has("params")) for (var e : o.getAsJsonObject("params").entrySet()) ps.put(e.getKey(), e.getValue().getAsString());
                    ponerMaterial(o.has("def") ? o.get("def").getAsString() : "", ps);
                }
                case "minis" -> { // {"def": "MatDefs/X_Mini.j3md", "n": 12, "fresco": true} · n 0: se apagan
                    if (o.has("fresco")) assetManager.clearCache();
                    armarMinis(o.has("def") ? o.get("def").getAsString() : "", o.has("n") ? o.get("n").getAsInt() : 0);
                }
                case "param" -> cambiarParam(o.get("k").getAsString(), o.get("v").getAsString());
                case "perillas" -> avisarPerillas();
                case "luz" -> ponerLuz(o.get("nombre").getAsString());
                case "marca" -> marcas.add(o.get("id").getAsLong());
                case "camara" -> { // absoluta: grados y metros; lo que no viene queda como está
                    if (o.has("yaw")) yaw = o.get("yaw").getAsFloat() * FastMath.DEG_TO_RAD;
                    if (o.has("pitch")) pitch = FastMath.clamp(o.get("pitch").getAsFloat() * FastMath.DEG_TO_RAD, -1.45f, 1.45f);
                    if (o.has("dist")) dist = FastMath.clamp(o.get("dist").getAsFloat(), radio * 1.5f, radio * 40f);
                    avisarCamara();
                }
                case "donde" -> avisarCamara();
                case "bloom" -> ponerBloom(o.has("si") ? o.get("si").getAsBoolean() : null, o.has("fuerza") ? o.get("fuerza").getAsFloat() : null);
                case "salir" -> stop();
                default -> evento("error", "msg", "no conozco la orden «" + cmd + "»");
            }
        } catch (Exception e) {
            evento("error", "msg", cmd + ": " + e.getMessage());
        }
    }

    @Override
    public void destroy() {
        super.destroy();
        try { Files.deleteIfExists(shm); } catch (Exception ignored) { }
        try { if (shmMini != null) Files.deleteIfExists(shmMini); } catch (Exception ignored) { }
        evento("fin");
        System.exit(0);
    }
}
