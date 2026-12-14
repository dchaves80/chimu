// Copiá esta clase en tu juego (cualquier paquete) y llamala con una tecla de depuración, por ejemplo F9:
//
//     inputManager.addMapping("taller", new KeyTrigger(KeyInput.KEY_F9));
//     inputManager.addListener((ActionListener) (n, apretada, tpf) -> {
//         if (apretada) EscenaParaElTaller.guardar(rootNode, Path.of("taller/escenas/mina.j3o"));
//     }, "taller");
//
// Guarda la escena tal como está en ese momento: las mallas, los materiales con los valores que el juego les puso al
// correr y las texturas que arma en código (van adentro del archivo). El taller de Chimu la abre como modelo
// («chimu taller model taller/escenas/mina.j3o») y deja editar cada material, recargando al guardar los shaders.
//
// Lo que es del juego y el taller no tiene (los Control, los datos propios de cada objeto) se saca de la copia que se
// guarda: la escena del juego no se toca.

import com.jme3.export.binary.BinaryExporter;
import com.jme3.scene.Node;
import com.jme3.scene.Spatial;
import java.nio.file.Files;
import java.nio.file.Path;

public final class EscenaParaElTaller {
    private EscenaParaElTaller() { }

    public static void guardar(Spatial escena, Path archivo) {
        try {
            Spatial copia = escena.clone(false); // las mallas y los materiales se comparten: no se copian
            limpiar(copia);
            if (archivo.getParent() != null) Files.createDirectories(archivo.getParent());
            BinaryExporter.getInstance().save(copia, archivo.toFile());
            System.out.println("Escena para el taller: " + archivo.toAbsolutePath());
        } catch (Exception e) {
            System.err.println("No pude guardar la escena para el taller: " + e);
        }
    }

    private static void limpiar(Spatial s) {
        while (s.getNumControls() > 0) s.removeControl(s.getControl(0));
        for (String k : s.getUserDataKeys()) s.setUserData(k, null);
        if (s instanceof Node n) for (Spatial c : n.getChildren()) limpiar(c);
    }
}
