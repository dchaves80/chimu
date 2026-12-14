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
    /** Adonde mira la cámara (req003): el centro del modelo, o un punto en metros. Y si es sin perspectiva. */
    private final Vector3f mira = new Vector3f();
    /** Cuánto se corrió el modelo para centrarlo: --at, las luces y model --info hablan en las coordenadas del archivo. */
    private final Vector3f centro = new Vector3f();
    private boolean orto;
    // la luz ajustada a mano (req003): null = la de la luz elegida
    private Float luzYaw, luzPitch, luzFuerza;
    private ColorRGBA luzColor;
    /** El color de fábrica de la luz principal: --intensity escala desde acá (con 0 el color queda negro y no se pierde). */
    private ColorRGBA luzColorFabrica;
    private Vector3f luzEn;
    private boolean luzCamara, ambiente = true;
    /**
     * La luz ambiente (req005, lo vio Shaders): en jME multiplica todo lo que da la sonda del entorno, así que con
     * el entorno prendido la ambiente tenue de cada luz (0,26 en estudio) dejaba los reflejos al 26 %.
     * auto: apagada mientras el entorno le llega al material (él da la luz de alrededor); prendida si no le llega
     * (Lighting, un shader a mano que no lee la sonda). on / off: siempre. No cambia al cambiar de luz.
     */
    private String ambModo = "auto";
    // el entorno (req005): lo que hay alrededor, con su sonda para los reflejos; prendido, el que trae la luz
    private boolean envSi = true, envAuto = true, envFondo = true;
    private String envNombre = "estudio";
    private float envFuerza = 1f, envGiro = 0f;
    private Entornos.Equi envEqui;
    private String envEquiDe;
    private com.jme3.light.LightProbe sonda;
    private com.jme3.scene.Spatial cielo;
    private long envMs;
    private ColorRGBA fondoLuz = new ColorRGBA(0.012f, 0.012f, 0.02f, 1);
    /** El tiempo de los shaders (g_Time), fijo para una foto repetible; null = corre. */
    private Reloj relojShader;
    /** Una vista de control encima del material (normal, uv0, color…); null = el material. */
    private Material vistaMat;
    private String vistaModo = "";
    private com.jme3.scene.Spatial geoAntesDeTex; // la vista de una textura cambia el modelo por un plano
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
        registrarCarpetas();

        relojShader = new Reloj();
        renderManager.setTimer(relojShader);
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
        luzYaw = luzPitch = luzFuerza = null;
        luzColor = null;
        luzEn = null;
        luzCamara = false;
        for (var l : luces) rootNode.addLight(l);
        var principal = luzPrincipal();
        luzColorFabrica = principal != null ? principal.getColor().clone() : null;
        viewPort.setBackgroundColor(fondo);
        fondoLuz = fondo;
        luz = nombre;
        evento("luz", "nombre", nombre);
        avisarLuces();
        // el entorno que trae la luz (si no se eligió otro a mano: ese queda hasta que se elija otra luz)
        if (envSi && (envAuto || sonda == null || !nombre.equals(luzDelEntorno))) {
            ponerEntorno(true, true, Entornos.deLaLuz(nombre), envFuerza, envGiro, envFondo);
        }
        luzDelEntorno = nombre;
        aplicarAmbiente();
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
                "dist", Math.round(dist * 1000) / 1000.0, "radio", Math.round(radio * 1000) / 1000.0, "girar", girar,
                "at", new double[]{r3(mira.x + centro.x), r3(mira.y + centro.y), r3(mira.z + centro.z)}, "orto", orto);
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
        s.depthFirstTraversal(x -> { // qué material traía cada pieza en el archivo (model --info)
            if (x instanceof Geometry g && g.getMaterial() != null) {
                Material m = g.getMaterial();
                String nm = m.getName() != null ? m.getName() : m.getMaterialDef().getAssetName();
                g.setUserData("material_del_archivo", nm == null ? "?" : nm);
            }
        });
        // centrado en el origen, sin cambiarle el tamaño (hay shaders que miden en metros)
        Node n = new Node(asset);
        n.attachChild(s);
        n.updateGeometricState();
        Vector3f c = n.getWorldBound() instanceof com.jme3.bounding.BoundingBox b ? b.getCenter().clone() : new Vector3f();
        s.move(c.negate());
        cambiarModelo(n, asset);
        centro.set(c);
        avisarCamara();
    }

    private void cambiarModelo(com.jme3.scene.Spatial nuevo, String nombre) {
        if (geo != null) geo.removeFromParent();
        if (geoAntesDeTex != null) { geoAntesDeTex = null; vistaModo = ""; vistaMat = null; evento("vista", "modo", "off"); }
        mira.set(0, 0, 0); // otro modelo: se mira su centro
        centro.set(0, 0, 0);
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
        if (!orto) cam.setFrustumPerspective(40f, (float) cam.getWidth() / cam.getHeight(), Math.max(0.001f, radio * 0.02f), Math.max(200f, radio * 100f));
        if (mat != null) geo.setMaterial(vistaMat != null ? vistaMat : mat);
        rootNode.attachChild(geo);
        modelo = nombre;
        evento("modelo", "nombre", nombre, "radio", Math.round(radio * 1000) / 1000.0, "geometrias", contarGeometrias(geo), "datos", datosDe(geo));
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
        boolean j3m = deseado.endsWith(".j3m");
        try {
            if (j3m) { // un material guardado (req003): sus perillas y cómo se lee cada textura, tal cual
                assetManager.deleteFromCache(new com.jme3.asset.MaterialKey(deseado));
                nuevo = assetManager.loadMaterial(deseado);
                usada(deseado);
            } else nuevo = deseado.isEmpty() ? materialLighting() : new Material(assetManager, deseado);
            for (var e : ps.entrySet()) ponerParam(nuevo, e.getKey(), e.getValue());
        } catch (Exception ex) {
            fallo(ex, deseado);
            return;
        }
        if (probar(nuevo, j3m ? deseado : null)) avisarLectura(null);
    }

    /**
     * Pone el material en el modelo si compila. Si no, avisa el error (con el archivo y la línea) y sigue el último
     * que andaba; si no había ninguno, el de luces de jME.
     */
    private boolean probar(Material nuevo) { return probar(nuevo, null); }

    /** Con j3m: el material es ese .j3m (se cuenta con su nombre, no con el de su .j3md). */
    private boolean probar(Material nuevo, String j3m) {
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
        material = j3m != null ? j3m : nuevo.getMaterialDef().getAssetName();
        evento("material", "def", material, "luces", usaLuces(nuevo), "modo_luz", modoLuz(nuevo), "matdef", nuevo.getMaterialDef().getAssetName());
        if (vistaMat != null && geoAntesDeTex == null) geo.setMaterial(vistaMat);
        avisarPerillas();
        avisarDefines();
        avisarEntorno();
        aplicarAmbiente(); // otro material: puede que el entorno le llegue o no
        return true;
    }

    /** Compila un material sin dejarlo puesto (lo que se ve no cambia): contesta «chequeo», ok o el error con su línea. */
    private void compilarAparte(String def) {
        assetManager.clearCache();
        volcado = null;
        try {
            Material m = new Material(assetManager, def);
            geo.setMaterial(m);
            precompilar(m);
            evento("chequeo", "def", def, "ok", true);
        } catch (Exception ex) {
            Map<String, Object> e = new LinkedHashMap<>(ErrorDeShader.de(ex, volcado, carpetas()));
            e.put("def", def);
            e.put("ok", false);
            String msg = ex.getMessage() == null ? ex.toString() : ex.getMessage().trim();
            for (Throwable c = ex.getCause(); c != null && c != c.getCause(); c = c.getCause())
                if (c.getMessage() != null && !msg.contains(c.getMessage().trim())) msg += ": " + c.getMessage().trim();
            e.put("msg", msg);
            Object[] kv = new Object[e.size() * 2];
            int i = 0;
            for (var x : e.entrySet()) { kv[i++] = x.getKey(); kv[i++] = x.getValue(); }
            evento("chequeo", kv);
        } finally { // lo de antes, como lo deja probar(): el material, o la vista de control si hay una
            Material antes = vistaMat != null && geoAntesDeTex == null ? vistaMat : mat;
            if (antes != null) geo.setMaterial(antes);
        }
    }

    private void fallo(Exception ex, String def) {
        Map<String, Object> e = new LinkedHashMap<>(ErrorDeShader.de(ex, volcado, carpetas()));
        e.put("material", def);
        String msg = ex.getMessage() == null ? ex.toString() : ex.getMessage().trim();
        for (Throwable c = ex.getCause(); c != null && c != c.getCause(); c = c.getCause()) // «while loading asset»: la causa dice qué
            if (c.getMessage() != null && !msg.contains(c.getMessage().trim())) msg += ": " + c.getMessage().trim();
        e.put("msg", msg);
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
    // ---------- otro commit (chimu taller vs REV) ----------

    private Path superpuesta;                   // los archivos como eran en REV: se leen antes que los de ahora
    private List<String> superpuestos = List.of();
    private Material matAntesDeSuperponer;      // el de ahora, tal cual, para volver
    private String j3mAntesDeSuperponer;
    private final List<String> registradas = new ArrayList<>();

    /** Las carpetas de assets, en orden: la de otro commit (si hay), el trabajo, los recursos, la raíz; el classpath al final. */
    private void registrarCarpetas() {
        for (String r : registradas) assetManager.unregisterLocator(r, FileLocator.class);
        assetManager.unregisterLocator("/", ClasspathLocator.class);
        registradas.clear();
        if (superpuesta != null) registradas.add(superpuesta.toString());
        for (Path r : carpetas()) registradas.add(r.toString());
        for (String r : registradas) assetManager.registerLocator(r, FileLocator.class);
        assetManager.registerLocator("/", ClasspathLocator.class);
    }

    /** Muestra el material con los archivos de otro commit (dir) o vuelve al de ahora (dir null), con sus perillas de ahora. */
    private void superponer(Path dir, List<String> archivos) {
        boolean deArchivo = modelo.contains("/") || modelo.contains(".");
        if (dir != null) {
            if (superpuesta == null) {
                matAntesDeSuperponer = mat;
                j3mAntesDeSuperponer = material.endsWith(".j3m") ? material : null;
            }
            superpuesta = dir;
            superpuestos = archivos;
            registrarCarpetas();
            cambiados.addAll(archivos); // como si esos archivos hubieran cambiado: se rearma con los de entonces
            recargar();
            return;
        }
        if (superpuesta == null) return;
        boolean modeloToco = deArchivo && superpuestos.stream().anyMatch(x -> x.equals(modelo) || x.matches(".*\\.(glb|gltf|bin|j3o|obj|mtl)$"));
        superpuesta = null;
        superpuestos = List.of();
        registrarCarpetas();
        assetManager.clearCache();
        if (modeloToco) cargarModelo(modelo);
        if (matAntesDeSuperponer != null) probar(matAntesDeSuperponer, j3mAntesDeSuperponer);
        matAntesDeSuperponer = null;
        evento("recargado", "archivos", "back to now");
    }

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
        // un .j3m que cambió en el disco (lo editó alguien): manda el archivo
        if (material.endsWith(".j3m") && lista.contains(material)) {
            ponerMaterial(material, new LinkedHashMap<>());
            if (superpuesta == null) evento("releido", "def", material); // el de otro commit no es lo guardado
            if (mat != null) evento("recargado", "archivos", que);
            return;
        }
        Material nuevo;
        String j3m = material.endsWith(".j3m") ? material : null; // se rearma desde su .j3md, con las perillas de ahora
        try {
            nuevo = new Material(assetManager, mat.getMaterialDef().getAssetName());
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
        if (probar(nuevo, j3m)) evento("recargado", "archivos", que);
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
            if (p instanceof com.jme3.material.MatParamTexture mt) o.put("lineal", mt.getColorSpace() == com.jme3.texture.image.ColorSpace.Linear);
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
        /** Si la imagen se lee dada vuelta (flipY): null = la de jME por código (loadTexture: sí). «NoFlip» = no. */
        Boolean flip;

        static Lectura de(String v) {
            Lectura l = new Lectura();
            String[] ps = v.trim().split("\\s+");
            int i = 0;
            for (; i < ps.length - 1; i++) {
                String w = ps[i];
                if (w.equals("Flip")) l.flip = true;
                else if (w.equals("NoFlip")) l.flip = false;
                else if (w.startsWith("Wrap")) {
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
            if (tx.getKey() instanceof com.jme3.asset.TextureKey tk && !tk.isFlipY()) b.insert(0, "NoFlip ");
            return b.toString();
        }

        /** La textura de la ruta, dada vuelta o no (como «Flip» en un .j3m; por defecto sí, como loadTexture). */
        static com.jme3.texture.Texture cargar(Lectura l) {
            var key = new com.jme3.asset.TextureKey(l.ruta, l.flip == null || l.flip);
            key.setGenerateMips(true);
            return ASSETS.loadTexture(key);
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
        if (vistaMat != null && vistaModo.startsWith("node ") && vistaMat.getMaterialDef().getMaterialParam(k) != null) {
            try { ponerParam(vistaMat, k, v); } catch (Exception ignored) { }
        }
        if (deseadoParams != null) deseadoParams.put(k, v); // si se rearma el material (un .j3m que cambió), vuelve con esto
        evento("param", "k", k, "v", valorDe(k));
        avisarDefines();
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
                com.jme3.texture.Texture tx = Lectura.cargar(l);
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
        // más cerca del centro, la cámara queda adentro del modelo; mirando a otro punto (--at) se puede acercar
        dist = FastMath.clamp(dist, radio * (mira.lengthSquared() > 0 ? 0.02f : 1.5f), radio * 40f);
        float cp = FastMath.cos(pitch);
        cam.setLocation(mira.add(FastMath.sin(yaw) * cp * dist, FastMath.sin(pitch) * dist, FastMath.cos(yaw) * cp * dist));
        cam.lookAt(mira, Math.abs(pitch) > 1.4f ? new Vector3f(-FastMath.sin(yaw), 0, -FastMath.cos(yaw)) : Vector3f.UNIT_Y);
        if (orto) {
            float h = dist * FastMath.tan(20 * FastMath.DEG_TO_RAD), w = h * cam.getWidth() / cam.getHeight();
            cam.setFrustum(cam.getFrustumNear(), cam.getFrustumFar(), -w, w, h, -h);
        }
        boolean movida = luzYaw != null || luzPitch != null || luzEn != null; // ajustada a mano: no se reubica sola
        if (lampara != null && !movida) { // la lámpara va con la cámara, un poco arriba, como la del casco
            lampara.setPosition(cam.getLocation().add(cam.getUp().mult(0.15f)));
            lampara.setDirection(cam.getDirection());
        }
        if (antorcha != null) { // al costado y adelante de la cámara (si no, al girar queda atrás); titila
            if (!movida) antorcha.setPosition(cam.getLocation().mult(0.55f).add(cam.getLeft().mult(1.3f)).add(cam.getUp().mult(0.5f)));
            float tt = relojShader.getTimeInSeconds(); // el de los shaders: con --time queda quieta (fotos repetibles)
            float f = 0.85f + 0.1f * FastMath.sin(tt * 9.1f) + 0.06f * FastMath.sin(tt * 23.7f + 1.3f) + 0.02f * FastMath.sin(tt * 41.3f + 0.7f);
            ColorRGBA base = luzColor != null ? luzColor.clone() : new ColorRGBA(1f, 0.55f, 0.2f, 1);
            float mx = Math.max(base.r, Math.max(base.g, base.b));
            float fz = luzFuerza != null ? luzFuerza : 2f;
            antorcha.setColor(base.mult(mx > 0 ? fz / mx * f : 0f));
        }
        moverLuz();
        moverMinis(tpf);
        reloj += tpf;
        if (reloj >= 1f && !pausa) {
            evento("stats", "fps", cuadrosSeg, "leer_ms", cuadrosSeg > 0 ? Math.round(leerMsSeg / cuadrosSeg * 100) / 100.0 : 0);
            reloj -= 1f;
            cuadrosSeg = 0;
            leerMsSeg = 0;
        }
    }

    // ---------- req003: armar un shader desde cero ----------

    static double r3(float f) { return Math.round(f * 1000) / 1000.0; }

    /** El reloj del g_Time de los shaders: corre, o queda fijo para una foto repetible. */
    static final class Reloj extends com.jme3.system.NanoTimer {
        volatile Float fijo;
        @Override public float getTimeInSeconds() { return fijo != null ? fijo : super.getTimeInSeconds(); }
    }

    /** El LightMode de la técnica Default del material (cómo recibe las luces de jME). */
    private static String modoLuz(Material m) {
        var tds = m.getMaterialDef().getTechniqueDefs("Default");
        return tds == null || tds.isEmpty() ? "" : tds.get(0).getLightMode().name();
    }

    /** La luz principal de la que está puesta (la que se ajusta): direccional, puntual o foco. */
    private com.jme3.light.Light luzPrincipal() {
        for (var l : luces) if (!(l instanceof AmbientLight)) return l;
        return null;
    }

    private void ajustarLuz(JsonObject o) {
        if (o.has("yaw")) luzYaw = o.get("yaw").getAsFloat();
        if (o.has("pitch")) luzPitch = o.get("pitch").getAsFloat();
        if (o.has("fuerza")) luzFuerza = o.get("fuerza").getAsFloat();
        if (o.has("color")) { luzColor = color(o.get("color").getAsString()); }
        if (o.has("at")) { var a = o.getAsJsonArray("at"); luzEn = new Vector3f(a.get(0).getAsFloat(), a.get(1).getAsFloat(), a.get(2).getAsFloat()); }
        if (o.has("sigue")) luzCamara = o.get("sigue").getAsString().equals("camara");
        if (o.has("ambiente")) { // auto | on | off (una sesión vieja: true / false)
            var v = o.get("ambiente").getAsJsonPrimitive();
            String m = v.isBoolean() ? (v.getAsBoolean() ? "auto" : "off") : v.getAsString();
            if (!List.of("auto", "on", "off").contains(m)) throw new IllegalArgumentException("ambient is auto, on or off");
            ambModo = m;
            aplicarAmbiente();
        }
        var p = luzPrincipal();
        if (p == null && (o.has("yaw") || o.has("pitch") || o.has("at"))) {
            evento("aviso", "msg", "WARNING the light «" + luz + "» has no main light to move (only ambient): use studio, sun, lamp or torch");
        }
        if (p != null && (luzColor != null || luzFuerza != null)) {
            ColorRGBA c = luzColor != null ? luzColor.clone() : luzColorFabrica != null ? luzColorFabrica.clone() : p.getColor().clone();
            if (luzColor != null && luzFuerza == null) c.multLocal(1f);
            if (luzFuerza != null) { float m = Math.max(c.r, Math.max(c.g, c.b)); if (m > 0) c.multLocal(luzFuerza / m); }
            c.a = 1;
            p.setColor(c);
        }
        moverLuz();
        avisarLuces();
    }

    /** Cada cuadro: la dirección o la posición pedidas; respecto del modelo (quieta) o de la cámara. */
    private void moverLuz() {
        var p = luzPrincipal();
        if (p == null) return;
        if (luzYaw != null || luzPitch != null) {
            float y = (luzYaw != null ? luzYaw : 40) * FastMath.DEG_TO_RAD, pi = (luzPitch != null ? luzPitch : 45) * FastMath.DEG_TO_RAD;
            // de dónde viene la luz (como la cámara: yaw alrededor, pitch arriba); la dirección es hacia el centro
            Vector3f desde = new Vector3f(FastMath.sin(y) * FastMath.cos(pi), FastMath.sin(pi), FastMath.cos(y) * FastMath.cos(pi));
            if (luzCamara) desde = cam.getRotation().mult(new Vector3f(-desde.x, desde.y, desde.z));
            Vector3f dir = desde.negate().normalizeLocal();
            if (p instanceof DirectionalLight d) d.setDirection(dir);
            else if (p instanceof com.jme3.light.SpotLight sp) { sp.setDirection(dir); if (luzEn == null) sp.setPosition(mira.add(desde.mult(dist))); }
            else if (p instanceof com.jme3.light.PointLight pl && luzEn == null) pl.setPosition(mira.add(desde.mult(radio * 1.5f)));
        }
        if (luzEn != null) {
            Vector3f en = luzCamara ? cam.getLocation().add(cam.getRotation().mult(luzEn)) : luzEn.subtract(centro);
            if (p instanceof com.jme3.light.PointLight pl) pl.setPosition(en);
            else if (p instanceof com.jme3.light.SpotLight sp) sp.setPosition(en);
        }
    }

    /** Qué hay en la escena: cada luz con su tipo, dirección o posición, color e intensidad. */
    private void avisarLuces() {
        List<Map<String, Object>> l = new ArrayList<>();
        for (var x : luces) {
            Map<String, Object> o = new LinkedHashMap<>();
            ColorRGBA c = x.getColor();
            float f = Math.max(c.r, Math.max(c.g, c.b));
            o.put("tipo", x.getType().name().toLowerCase());
            if (x instanceof DirectionalLight d) o.put("dir", new double[]{r3(d.getDirection().x), r3(d.getDirection().y), r3(d.getDirection().z)});
            if (x instanceof com.jme3.light.PointLight pl) {
                Vector3f q = pl.getPosition().add(centro);
                o.put("pos", new double[]{r3(q.x), r3(q.y), r3(q.z)});
                o.put("radio", r3(pl.getRadius()));
            }
            if (x instanceof com.jme3.light.SpotLight sp) { o.put("pos", "with the camera"); o.put("dir", "the camera's"); }
            ColorRGBA s = f > 0 ? c.mult(1 / f).getAsSrgb() : c.getAsSrgb();
            o.put("color", String.format("#%02x%02x%02x", b8(s.r), b8(s.g), b8(s.b)));
            o.put("intensidad", r3(f));
            o.put("encendida", x.isEnabled());
            l.add(o);
        }
        // cuántas le llegan: las prendidas; una puntual, si el modelo está dentro de su alcance
        int llegan = 0;
        for (var x : luces) {
            if (!x.isEnabled()) continue;
            if (x instanceof com.jme3.light.PointLight pl && pl.getRadius() > 0 && pl.getPosition().distance(Vector3f.ZERO) > pl.getRadius() + radio) continue;
            llegan++;
        }
        evento("luces", "lista", l, "sigue", luzCamara ? "camara" : "modelo", "ambiente", ambiente, "ambiente_modo", ambModo, "ambiente_f", r3(fuerzaAmbiente()),
                "yaw", luzYaw, "pitch", luzPitch, "llegan", llegan);
    }

    // ---------- req005: el entorno ----------

    /** La luz con la que se puso el entorno (para saber si una luz nueva lo cambia). */
    private String luzDelEntorno = "";

    /** {"cmd": "entorno", "nombre": NOMBRE|RUTA|off|auto, "fuerza": F, "giro": GRADOS, "fondo": bool, "reset": bool} */
    private void ordenEntorno(JsonObject o) {
        boolean si = envSi, auto = envAuto, fo = envFondo;
        String n = envNombre;
        float f = envFuerza, g = envGiro;
        if (o.has("reset") && o.get("reset").getAsBoolean()) { f = 1f; g = 0f; fo = true; }
        if (o.has("nombre")) {
            String x = o.get("nombre").getAsString();
            switch (x) {
                case "off" -> si = false;
                case "auto" -> { si = true; auto = true; n = Entornos.deLaLuz(luz); }
                default -> { si = true; auto = false; n = x; }
            }
        }
        if (o.has("fuerza")) f = Math.max(0f, o.get("fuerza").getAsFloat());
        if (o.has("giro")) g = ((o.get("giro").getAsFloat() % 360f) + 360f) % 360f;
        if (o.has("fondo")) fo = o.get("fondo").getAsBoolean();
        ponerEntorno(si, auto, n, f, g, fo);
    }

    /**
     * Pone el entorno: la imagen (de fábrica o del proyecto), con su fuerza y su giro; la sonda de jME armada con
     * ella (FastLightProbeFactory: en este mismo cuadro, así la foto siguiente ya lo tiene); el cielo de fondo si se
     * pide. Si la imagen no se puede leer, queda el anterior y se dice por qué.
     */
    private void ponerEntorno(boolean si, boolean auto, String n, float f, float g, boolean fo) {
        Entornos.Equi e = envEqui;
        try {
            if (si && (e == null || !n.equals(envEquiDe))) e = Entornos.NOMBRES.contains(n) ? Entornos.generar(n) : Entornos.leer(rutaEntorno(n));
        } catch (Exception ex) {
            String porque = ex instanceof java.io.EOFException ? "the file ends before its last pixel (broken or cut)"
                    : ex.getMessage() != null ? ex.getMessage() : ex.getClass().getSimpleName();
            evento("error", "msg", "environment «" + n + "»: " + porque + " · it stays " + (envSi ? "«" + envNombre + "»" : "off"));
            avisarEntorno();
            return;
        }
        long t0 = System.nanoTime();
        quitarEntorno();
        envSi = si;
        envAuto = auto;
        envNombre = n;
        envFuerza = f;
        envGiro = g;
        envFondo = fo;
        viewPort.setBackgroundColor(fondoLuz);
        if (si) {
            envEqui = e;
            envEquiDe = n;
            var tx = Entornos.textura(e, f, g);
            Node escena = new Node("entorno para la sonda");
            escena.attachChild(com.jme3.util.SkyFactory.createSky(assetManager, tx, com.jme3.util.SkyFactory.EnvMapType.EquirectMap));
            escena.updateLogicalState(0);
            escena.updateGeometricState();
            sonda = com.jme3.environment.FastLightProbeFactory.makeProbe(renderManager, assetManager, 256, Vector3f.ZERO, 0.1f, 100f, escena);
            sonda.getArea().setRadius(1e4f);
            sonda.setName("entorno");
            rootNode.addLight(sonda);
            if (fo) {
                cielo = com.jme3.util.SkyFactory.createSky(assetManager, tx, com.jme3.util.SkyFactory.EnvMapType.EquirectMap);
                cielo.setName("entorno de fondo");
                rootNode.attachChild(cielo);
            }
        }
        envMs = (System.nanoTime() - t0) / 1_000_000;
        avisarEntorno();
        aplicarAmbiente();
    }

    /** Prende o apaga la luz ambiente según su modo (ver ambModo) y lo cuenta. */
    private void aplicarAmbiente() {
        boolean llega = "si".equals(llegaEntorno());
        ambiente = ambModo.equals("on") || (ambModo.equals("auto") && !llega);
        for (var l : luces) if (l instanceof AmbientLight) l.setEnabled(ambiente);
        avisarLuces();
    }

    /** La intensidad de la luz ambiente de la luz puesta (su componente mayor), prendida o no. */
    private float fuerzaAmbiente() {
        for (var l : luces) if (l instanceof AmbientLight a) { ColorRGBA c = a.getColor(); return Math.max(c.r, Math.max(c.g, c.b)); }
        return 0f;
    }

    private void quitarEntorno() {
        if (sonda != null) rootNode.removeLight(sonda);
        if (cielo != null) cielo.removeFromParent();
        sonda = null;
        cielo = null;
    }

    /** Una imagen del proyecto: relativa a la raíz o a las carpetas de recursos (o absoluta). */
    private Path rutaEntorno(String n) throws java.io.IOException {
        Path p = Path.of(n);
        if (p.isAbsolute() && Files.isRegularFile(p)) return p;
        List<Path> bases = new ArrayList<>();
        if (raiz != null) bases.add(raiz);
        bases.addAll(recursos);
        for (Path b : bases) if (Files.isRegularFile(b.resolve(n))) return b.resolve(n);
        throw new java.io.IOException("no file «" + n + "» in the project (a path relative to the project's folder)");
    }

    /** Si el entorno le llega al material: «si»; «modo:X» si no toma la sonda (LightMode X); «no-lee» si la toma y no la usa. */
    private String llegaEntorno() {
        if (!envSi || mat == null) return "";
        String m = modoLuz(mat);
        if (!m.equals("SinglePassAndImageBased")) return "modo:" + m;
        try {
            return codigoCompilado("frag").contains("g_PrefEnvMap") ? "si" : "no-lee";
        } catch (Exception ex) {
            return "";
        }
    }

    private void avisarEntorno() {
        evento("entorno", "si", envSi, "nombre", envNombre, "auto", envAuto, "fuerza", r3(envFuerza), "giro", r3(envGiro),
                "fondo", envFondo, "listo", !envSi || sonda != null, "ms", envMs, "ancho", envEqui != null ? envEqui.w() : 0,
                "alto", envEqui != null ? envEqui.h() : 0, "llega", llegaEntorno(), "de_la_luz", Entornos.deLaLuz(luz));
    }

    /** Los defines prendidos de la técnica Default, para el estado. */
    private void avisarDefines() {
        try {
            var t = mat.getActiveTechnique();
            if (t == null) return;
            evento("defines", "lista", defines(t), "glsl", lenguaje(t));
        } catch (Exception ignored) { }
    }

    private static List<String> defines(com.jme3.material.Technique t) {
        List<String> out = new ArrayList<>();
        var td = t.getDef();
        var dl = t.getDynamicDefines();
        String[] ns = td.getDefineNames();
        VarType[] ts = td.getDefineTypes();
        for (int i = 0; i < ns.length; i++) {
            if (!dl.isSet(i)) continue;
            String v = switch (ts[i]) {
                case Boolean -> dl.getBoolean(i) ? "" : null;
                case Int -> String.valueOf(dl.getInt(i));
                case Float -> String.valueOf(dl.getFloat(i));
                default -> ""; // una textura: prendido, sin valor
            };
            if (v == null) continue;
            out.add(v.isEmpty() ? ns[i] : ns[i] + "=" + v);
        }
        return out;
    }

    private String lenguaje(com.jme3.material.Technique t) {
        var sh = t.getDef().getShader(assetManager, renderer.getCaps(), t.getDynamicDefines());
        for (var src : sh.getSources()) if (src.getType() == com.jme3.shader.Shader.ShaderType.Fragment) return src.getLanguage();
        return "";
    }

    /** El shader tal como se compiló: su lenguaje, los defines y el código con los #import adentro. */
    private String codigoCompilado(String cual) {
        var t = mat.getActiveTechnique();
        if (t == null) { precompilar(mat); t = mat.getActiveTechnique(); }
        var sh = t.getDef().getShader(assetManager, renderer.getCaps(), t.getDynamicDefines());
        var tipo = cual.startsWith("v") ? com.jme3.shader.Shader.ShaderType.Vertex : com.jme3.shader.Shader.ShaderType.Fragment;
        for (var src : sh.getSources()) {
            if (src.getType() != tipo) continue;
            StringBuilder b = new StringBuilder();
            b.append("// ").append(tipo == com.jme3.shader.Shader.ShaderType.Vertex ? "vertex" : "fragment").append(" shader of ")
                    .append(mat.getMaterialDef().getAssetName()).append(" · technique ").append(t.getDef().getName())
                    .append(" · ").append(src.getLanguage()).append(" · ").append(src.getName()).append('\n');
            b.append("// defines on: ").append(String.join(" ", defines(t))).append('\n');
            String[] ls = src.getSource().split("\n", -1);
            for (int i = 0; i < ls.length; i++) b.append(String.format("%4d  %s%n", i + 1, ls[i]));
            return b.toString();
        }
        return "(no " + cual + " shader)";
    }

    /** El material como .j3m de jME (req003): todas sus perillas, y cómo se lee cada textura. */
    private void guardarJ3m(String archivo, String nombre) {
        try {
            String n = nombre.isEmpty() ? Path.of(archivo).getFileName().toString().replaceAll("\\.j3m$", "") : nombre;
            StringBuilder b = new StringBuilder();
            b.append("Material ").append(n.replaceAll("\\s+", "_")).append(" : ").append(mat.getMaterialDef().getAssetName()).append(" {\n");
            b.append("    MaterialParameters {\n");
            List<String> sinJ3m = new ArrayList<>();
            for (Declarada d : declaradas(mat.getMaterialDef())) {
                MatParam p = mat.getParam(d.nombre());
                if (p == null) continue;
                String v = valorJ3m(p, sinJ3m);
                if (v != null) b.append("        ").append(d.nombre()).append(" : ").append(v).append('\n');
            }
            b.append("    }\n");
            var rs = mat.getAdditionalRenderState();
            if (rs.getBlendMode() != com.jme3.material.RenderState.BlendMode.Off || rs.getFaceCullMode() != com.jme3.material.RenderState.FaceCullMode.Back) {
                b.append("    AdditionalRenderState {\n");
                if (rs.getBlendMode() != com.jme3.material.RenderState.BlendMode.Off) b.append("        Blend ").append(rs.getBlendMode()).append('\n');
                if (rs.getFaceCullMode() != com.jme3.material.RenderState.FaceCullMode.Back) b.append("        FaceCull ").append(rs.getFaceCullMode()).append('\n');
                b.append("    }\n");
            }
            b.append("}\n");
            Path f = Path.of(archivo);
            Files.createDirectories(f.getParent());
            Files.writeString(f, b.toString());
            evento("guardado", "archivo", archivo, "nota", String.join("; ", sinJ3m));
        } catch (Exception e) {
            evento("error", "msg", "could not save " + archivo + ": " + e.getMessage());
        }
    }

    private String valorJ3m(MatParam p, List<String> sinJ3m) {
        Object o = p.getValue();
        if (o == null) return null;
        if (o instanceof com.jme3.texture.Texture t) {
            if (t.getKey() == null) return null;
            String ops = Lectura.texto(t).replace("NoFlip ", "");
            if (t.getKey() instanceof com.jme3.asset.TextureKey tk && tk.isFlipY()) ops = "Flip " + ops; // como se ve en el taller
            if (ops.contains("Aniso")) { // el .j3m no tiene anisotropía
                sinJ3m.add(p.getName() + ": anisotropy is not part of a .j3m (set it in code)");
                ops = ops.replaceAll("Aniso\\d+ ", "");
            }
            String ruta = t.getKey().getName();
            return ops + (ruta.contains(" ") ? "\"" + ruta + "\"" : ruta);
        }
        if (o instanceof ColorRGBA c) return c.r + " " + c.g + " " + c.b + " " + c.a; // lineal, como lo guarda el material
        return valorTexto(o, "Vector4");
    }

    /** Qué trae el modelo, por pieza: triángulos, caja, atributos y su rango; y los nodos vacíos con su posición. */
    private String infoModelo() {
        StringBuilder b = new StringBuilder();
        b.append("model: ").append(modelo).append('\n');
        geo.updateGeometricState();
        geo.depthFirstTraversal(sp -> {
            if (sp instanceof Geometry g) {
                Mesh m = g.getMesh();
                b.append(String.format(java.util.Locale.ROOT, "piece «%s»: %d triangles, %d vertices", g.getName(), m.getTriangleCount(), m.getVertexCount()));
                var fm = g.getUserData("material_del_archivo");
                if (fm != null) b.append(" · material in the file: ").append(String.valueOf(fm));
                if (g.getWorldBound() instanceof com.jme3.bounding.BoundingBox bb) {
                    Vector3f mn = bb.getMin(null).addLocal(centro), mx = bb.getMax(null).addLocal(centro);
                    b.append(String.format(java.util.Locale.ROOT, " · box %.3f..%.3f × %.3f..%.3f × %.3f..%.3f m", mn.x, mx.x, mn.y, mx.y, mn.z, mx.z));
                }
                b.append('\n');
                for (var vb : m.getBufferList()) {
                    var tp = vb.getBufferType();
                    if (tp == com.jme3.scene.VertexBuffer.Type.Index) continue;
                    b.append("    ").append(String.format("%-10s", tp.name())).append(rango(vb)).append('\n');
                }
            } else if (sp instanceof Node n && n.getQuantity() == 0 && sp != geo) {
                Vector3f w = n.getWorldTranslation().add(centro);
                b.append(String.format(java.util.Locale.ROOT, "empty node «%s» at %.3f %.3f %.3f m%n", n.getName(), w.x, w.y, w.z));
            }
        });
        return b.toString().trim();
    }

    /** Lo que traen las mallas del modelo (Position, Normal, TexCoord, Tangent, Color, TexCoord2…): si una pieza no lo trae, no cuenta. */
    private static List<String> datosDe(com.jme3.scene.Spatial s) {
        List<java.util.Set<String>> piezas = new ArrayList<>();
        s.depthFirstTraversal(sp -> {
            if (sp instanceof Geometry g) {
                java.util.Set<String> d = new java.util.TreeSet<>();
                for (var vb : g.getMesh().getBufferList()) d.add(vb.getBufferType().name());
                piezas.add(d);
            }
        });
        if (piezas.isEmpty()) return List.of();
        java.util.Set<String> todas = new java.util.TreeSet<>(piezas.get(0));
        for (var d : piezas) todas.retainAll(d);
        return new ArrayList<>(todas);
    }

    private static String rango(com.jme3.scene.VertexBuffer vb) {
        if (!(vb.getData() instanceof java.nio.FloatBuffer fb)) return " (" + vb.getFormat() + ")";
        int c = vb.getNumComponents();
        float[] mn = new float[c], mx = new float[c];
        java.util.Arrays.fill(mn, Float.MAX_VALUE);
        java.util.Arrays.fill(mx, -Float.MAX_VALUE);
        int pos = 0, neg = 0;
        for (int i = 0; i + c - 1 < fb.limit(); i += c) {
            for (int k = 0; k < c; k++) { float f = fb.get(i + k); mn[k] = Math.min(mn[k], f); mx[k] = Math.max(mx[k], f); }
            if (c == 4 && vb.getBufferType() == com.jme3.scene.VertexBuffer.Type.Tangent) { if (fb.get(i + 3) >= 0) pos++; else neg++; }
        }
        StringBuilder b = new StringBuilder();
        String ejes = "xyzw";
        for (int k = 0; k < c; k++) b.append(String.format(java.util.Locale.ROOT, " %c %.3f..%.3f", ejes.charAt(k), mn[k], mx[k]));
        if (vb.getBufferType() == com.jme3.scene.VertexBuffer.Type.Tangent && c == 4) b.append(String.format(" · w +1: %d, −1: %d", pos, neg));
        return b.toString();
    }

    static final List<String> VISTAS = List.of("normal", "tangent", "bitangent", "uv0", "uv1", "color", "color.r", "color.g", "color.b", "wire", "tex");

    /** Una vista de control encima del material, sin tocarlo (req003); «off» vuelve al material. */
    /** chimu taller view node ID[.SALIDA]: el material de las vistas chicas (def) con su Ver en esa salida, sobre el
     *  modelo: lo que sale de ese nodo, en grande. Las perillas, como están en la vista grande. */
    private void verNodo(String def, int ver, String nombre) {
        if (geoAntesDeTex != null) ponerVista("off", "");
        Material v = new Material(assetManager, def);
        if (mat != null) for (MatParam p : mat.getParams()) {
            if (v.getMaterialDef().getMaterialParam(p.getName()) != null) v.setParam(p.getName(), p.getVarType(), p.getValue());
        }
        v.setFloat("Ver", ver);
        precompilar(v);
        vistaMat = v;
        vistaModo = "node " + nombre;
        geo.setMaterial(v);
        evento("vista", "modo", vistaModo);
    }

    private void ponerVista(String modo, String k) {
        if (geoAntesDeTex != null) { // venía de ver una textura plana: vuelve el modelo
            com.jme3.scene.Spatial plano = geo;
            geo = geoAntesDeTex;
            geoAntesDeTex = null;
            plano.removeFromParent();
            rootNode.attachChild(geo);
        }
        if (modo.equals("off")) {
            vistaMat = null;
            vistaModo = "";
            if (mat != null) geo.setMaterial(mat);
            evento("vista", "modo", "off");
            return;
        }
        int i = VISTAS.indexOf(modo);
        if (i < 0) throw new IllegalArgumentException("views: " + String.join(", ", VISTAS) + ", off");
        Material v = new Material(assetManager, "Taller/Vista.j3md");
        v.setInt("Modo", i == 9 ? 9 : i == 10 ? 10 : i);
        v.setFloat("Gamma", 1f);
        if (modo.equals("wire")) v.getAdditionalRenderState().setWireframe(true);
        if (modo.equals("tex")) {
            MatParam p = mat.getParam(k);
            if (p == null || !(p.getValue() instanceof com.jme3.texture.Texture2D tx))
                throw new IllegalArgumentException("«" + k + "» is not a texture knob with a texture on it");
            var copia = (com.jme3.texture.Texture2D) tx.clone(); // con su borde y su filtro; su propia imagen, así no le cambia el espacio de color
            copia.setImage(tx.getImage().clone());
            boolean srgb = !(mat.getMaterialDef().getMaterialParam(k) instanceof com.jme3.material.MatParamTexture mt
                    && mt.getColorSpace() == com.jme3.texture.image.ColorSpace.Linear);
            v.setTexture("Tex", copia);
            v.setFloat("Srgb", srgb ? 1f : 0f);
            // un plano con el UV de -0.5 a 1.5: se ve la textura y también cómo sigue en el borde
            float ar = tx.getImage().getHeight() > 0 ? (float) tx.getImage().getWidth() / tx.getImage().getHeight() : 1f;
            float lado = Math.max(0.2f, radio * 1.1f); // del tamaño del modelo: la cámara no se mueve
            Quad q = new Quad(lado * ar, lado);
            q.setBuffer(com.jme3.scene.VertexBuffer.Type.TexCoord, 2, new float[]{-0.5f, -0.5f, 1.5f, -0.5f, 1.5f, 1.5f, -0.5f, 1.5f});
            q.setBuffer(com.jme3.scene.VertexBuffer.Type.Position, 3, desplazar(q, new Vector3f(-lado * ar / 2, -lado / 2, 0)));
            q.updateBound();
            Geometry g = new Geometry("textura " + k, q);
            geoAntesDeTex = geo;
            geo.removeFromParent();
            geo = g;
            rootNode.attachChild(geo);
        }
        vistaMat = v;
        vistaModo = modo.equals("tex") ? "tex " + k : modo;
        geo.setMaterial(v);
        evento("vista", "modo", vistaModo);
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
                    if (o.has("pitch")) pitch = FastMath.clamp(o.get("pitch").getAsFloat() * FastMath.DEG_TO_RAD, -1.56f, 1.56f);
                    if (o.has("at")) {
                        var a = o.getAsJsonArray("at");
                        mira.set(a.get(0).getAsFloat(), a.get(1).getAsFloat(), a.get(2).getAsFloat()).subtractLocal(centro);
                    }
                    if (o.has("dist")) dist = FastMath.clamp(o.get("dist").getAsFloat(), radio * (mira.lengthSquared() > 0 ? 0.02f : 1.5f), radio * 40f);
                    if (o.has("orto") && o.get("orto").getAsBoolean() != orto) {
                        orto = o.get("orto").getAsBoolean();
                        cam.setParallelProjection(orto);
                        if (!orto) cam.setFrustumPerspective(40f, (float) cam.getWidth() / cam.getHeight(), Math.max(0.001f, radio * 0.02f), Math.max(200f, radio * 100f));
                    }
                    if (o.has("yaw") || o.has("pitch")) girar = false; // una cámara pedida es para quedarse quieta (una foto repetible)
                    avisarCamara();
                }
                case "donde" -> avisarCamara();
                case "bloom" -> ponerBloom(o.has("si") ? o.get("si").getAsBoolean() : null, o.has("fuerza") ? o.get("fuerza").getAsFloat() : null);
                case "luz_ajuste" -> ajustarLuz(o);
                case "entorno" -> ordenEntorno(o);
                case "paneo" -> { // el botón del medio: corre el punto de mira en el plano de la pantalla
                    float k = dist * 0.0015f;
                    mira.addLocal(cam.getLeft().mult(o.get("dx").getAsFloat() * k)).addLocal(cam.getUp().mult(o.get("dy").getAsFloat() * k));
                    avisarCamara();
                }
                case "guardar" -> guardarJ3m(o.get("archivo").getAsString(), o.has("nombre") ? o.get("nombre").getAsString() : "");
                case "tiempo" -> relojShader.fijo = o.has("t") && !o.get("t").isJsonNull() ? o.get("t").getAsFloat() : null;
                case "info" -> evento("info", "texto", infoModelo());
                case "vista" -> {
                    if (o.has("def")) verNodo(o.get("def").getAsString(), o.get("ver").getAsInt(), o.get("nombre").getAsString());
                    else ponerVista(o.get("modo").getAsString(), o.has("k") ? o.get("k").getAsString() : "");
                }
                case "codigo" -> evento("codigo", "texto", codigoCompilado(o.has("cual") ? o.get("cual").getAsString() : "frag"));
                case "superponer" -> { // {"dir": carpeta | null, "archivos": [...]}: chimu taller vs REV | off
                    List<String> as = new ArrayList<>();
                    if (o.has("archivos")) for (var x : o.getAsJsonArray("archivos")) as.add(x.getAsString());
                    superponer(o.has("dir") && !o.get("dir").isJsonNull() ? Path.of(o.get("dir").getAsString()) : null, as);
                }
                case "compilar" -> compilarAparte(o.get("def").getAsString()); // chimu taller node check
                case "salir" -> stop();
                default -> evento("error", "msg", "no conozco la orden «" + cmd + "»");
            }
        } catch (Throwable e) {
            String donde = e.getStackTrace().length > 0 ? " (" + e.getStackTrace()[0] + ")" : "";
            evento("error", "msg", cmd + ": " + (e.getMessage() != null ? e.getMessage() : e.getClass().getSimpleName() + donde));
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
