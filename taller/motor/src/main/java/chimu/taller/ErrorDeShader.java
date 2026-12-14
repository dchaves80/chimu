package chimu.taller;

import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

/**
 * Lleva el error del compilador de GLSL a la línea del archivo que la persona escribió.
 *
 * <p>El compilador cuenta las líneas del shader ya armado: lo que jME pone adelante (#version, #define) y cada
 * #import metido adentro. jME deja ese shader entero en su registro («Bad compile of:», con cada línea numerada y
 * marcas «// -- begin import X --» / «// -- end import X --»). Se recorre de atrás para adelante junto con el
 * archivo: cada línea es una del archivo, salvo los #import, que son un bloque entre marcas (y se recorren igual,
 * con el archivo importado).
 */
final class ErrorDeShader {

    private static final Pattern NOMBRE = Pattern.compile("name=([^,\\]]+)");
    // ANGLE y Mesa: «ERROR: 0:258: 'x' : …» · NVIDIA: «0(258) : error C1008: …»
    private static final Pattern LINEA = Pattern.compile("(?:ERROR:\\s*\\d+:(\\d+):\\s*(.*))|(?:\\d+\\((\\d+)\\)\\s*:\\s*(.*))");
    private static final Pattern IMPORT = Pattern.compile("^\\s*#import\\s+\"([^\"]+)\"");

    private ErrorDeShader() { }

    static Map<String, Object> de(Exception ex, String volcado, List<Path> recursos) {
        Map<String, Object> out = new LinkedHashMap<>();
        String msg = ex.getMessage() == null ? "" : ex.getMessage();
        Matcher mn = NOMBRE.matcher(msg);
        if (!mn.find()) return out; // no es un error de compilación de un shader
        String archivo = mn.group(1).trim();
        out.put("archivo", archivo);
        Matcher ml = LINEA.matcher(msg);
        if (!ml.find()) return out;
        int n = Integer.parseInt(ml.group(1) != null ? ml.group(1) : ml.group(3));
        out.put("detalle", (ml.group(2) != null ? ml.group(2) : ml.group(4)).trim());
        out.put("linea", n); // por si no se puede llevar al archivo: la del shader armado
        if (volcado == null) return out;
        List<String> armado = numeradas(volcado);
        if (n < 1 || n > armado.size()) return out;
        String[] r = ubicar(archivo, leer(archivo, recursos), armado, 1, ultima(armado), n, recursos);
        if (r != null) {
            out.put("archivo", r[0]);
            out.put("linea", Integer.parseInt(r[1]));
            out.put("texto", r[2]);
            Path abs = ruta(r[0], recursos);
            if (abs != null) out.put("ruta", abs.toString());
        } else {
            out.put("texto", armado.get(n - 1).trim());
            out.put("armado", true);
        }
        return out;
    }

    /** «N\tlínea» → la lista, con la línea N en el lugar N-1. */
    private static List<String> numeradas(String v) {
        List<String> out = new ArrayList<>();
        for (String l : v.split("\\R", -1)) {
            int t = l.indexOf('\t');
            if (t > 0 && l.substring(0, t).trim().matches("\\d+")) {
                int n = Integer.parseInt(l.substring(0, t).trim());
                while (out.size() < n - 1) out.add("");
                if (out.size() == n - 1) out.add(l.substring(t + 1));
            }
        }
        return out;
    }

    private static int ultima(List<String> ls) {
        int i = ls.size();
        while (i > 1 && ls.get(i - 1).isBlank()) i--;
        return i;
    }

    /**
     * Recorre de atrás para adelante el archivo y el rango [lo, hi] del shader armado (con números desde 1); si la
     * línea n del armado sale de este archivo (o de uno que importa), devuelve {archivo, línea, texto}.
     */
    private static String[] ubicar(String nombre, List<String> archivo, List<String> armado, int lo, int hi, int n, List<Path> recursos) {
        if (archivo == null) return null;
        int fin = archivo.size();
        while (fin > 0 && archivo.get(fin - 1).isBlank()) fin--;
        int d = hi;
        for (int i = fin - 1; i >= 0 && d >= lo; i--) {
            Matcher m = IMPORT.matcher(archivo.get(i));
            if (m.find()) {
                String x = m.group(1);
                if (!armado.get(d - 1).trim().equals("// -- end import " + x + " --")) continue; // ya estaba importado
                int b = d - 1, prof = 1;
                while (b >= lo && prof > 0) {
                    String l = armado.get(b - 1).trim();
                    if (l.equals("// -- end import " + x + " --")) prof++;
                    else if (l.equals("// -- begin import " + x + " --")) prof--;
                    if (prof > 0) b--;
                }
                if (n > b && n < d) return ubicar(x, leer(x, recursos), armado, b + 1, d - 1, n, recursos);
                d = b - 1;
                continue;
            }
            if (d == n) return new String[]{nombre, String.valueOf(i + 1), archivo.get(i).trim()};
            d--;
        }
        return null;
    }

    private static Path ruta(String asset, List<Path> recursos) {
        for (Path r : recursos) {
            Path p = r.resolve(asset);
            if (Files.isRegularFile(p)) return p;
        }
        return null;
    }

    /** El texto de un asset: de las carpetas del proyecto o, si no, de jME (Common/…). */
    private static List<String> leer(String asset, List<Path> recursos) {
        try {
            Path p = ruta(asset, recursos);
            if (p != null) return List.of(Files.readString(p, StandardCharsets.UTF_8).split("\\R", -1));
            try (var in = ErrorDeShader.class.getClassLoader().getResourceAsStream(asset)) {
                if (in != null) return List.of(new String(in.readAllBytes(), StandardCharsets.UTF_8).split("\\R", -1));
            }
        } catch (Exception ignored) {
        }
        return null;
    }
}
