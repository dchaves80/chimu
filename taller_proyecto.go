package main

// El taller lee el proyecto de verdad (etapa 1, paso 3): busca los módulos jME
// (cada pom.xml o build.gradle que usa jMonkeyEngine), su versión de jME y sus
// carpetas de assets. El motor corre con esa misma versión, armada en su propia
// carpeta (taller/motor/target/jme-<versión>): nunca compila nada en el juego.

import (
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	rl "github.com/gen2brain/raylib-go/raylib"
)

type ModuloJME struct {
	Dir      string   // carpeta del módulo
	Nombre   string   // su ruta dentro del proyecto (o el nombre del proyecto)
	Build    string   // Maven · Gradle · "" (carpeta suelta)
	Version  string   // la versión de jME que usa, "" si no se pudo leer
	Recursos []string // carpetas de assets, en orden (src/main/resources, assets, …)
	Mats     []string // los .j3md, con su ruta de asset
	toque    time.Time
}

const talJMEPorDefecto = "3.10.0-stable"

var talSaltear = map[string]bool{"target": true, "build": true, "node_modules": true, "out": true, "bin": true}

// modulosJME: los módulos jME del proyecto, el que se tocó último primero.
func modulosJME(proy string) []ModuloJME {
	if r := os.Getenv("CHIMU_TALLER_RECURSOS"); r != "" { // una carpeta de recursos suelta, para probar
		m := ModuloJME{Dir: r, Nombre: filepath.Base(r), Recursos: []string{r}}
		m.Mats, m.toque = matsDe(m.Recursos)
		return []ModuloJME{m}
	}
	var ms []ModuloJME
	base := strings.Count(filepath.Clean(proy), string(filepath.Separator))
	filepath.WalkDir(proy, func(p string, d os.DirEntry, err error) error {
		if err != nil || !d.IsDir() {
			return nil
		}
		n := d.Name()
		if p != proy && (strings.HasPrefix(n, ".") || talSaltear[n]) {
			return filepath.SkipDir
		}
		if strings.Count(p, string(filepath.Separator))-base > 5 {
			return filepath.SkipDir
		}
		if m, ok := leerModulo(proy, p); ok {
			ms = append(ms, m)
		}
		return nil
	})
	sort.SliceStable(ms, func(i, j int) bool {
		if (len(ms[i].Mats) > 0) != (len(ms[j].Mats) > 0) {
			return len(ms[i].Mats) > 0
		}
		return ms[i].toque.After(ms[j].toque)
	})
	return ms
}

func leerModulo(proy, dir string) (ModuloJME, bool) {
	m := ModuloJME{Dir: dir}
	var build string
	for _, b := range []struct{ arch, tipo string }{{"pom.xml", "Maven"}, {"build.gradle", "Gradle"}, {"build.gradle.kts", "Gradle"}} {
		if bs, err := os.ReadFile(filepath.Join(dir, b.arch)); err == nil {
			build, m.Build = string(bs), b.tipo
			break
		}
	}
	if m.Build == "" || !strings.Contains(build, "jme3") {
		return m, false
	}
	if m.Build == "Maven" {
		m.Version = versionMaven(proy, dir, build)
	} else {
		m.Version = versionGradle(proy, dir, build)
	}
	for _, c := range []string{"src/main/resources", "assets", "src/main/assets"} {
		if st, err := os.Stat(filepath.Join(dir, c)); err == nil && st.IsDir() {
			m.Recursos = append(m.Recursos, filepath.Join(dir, c))
		}
	}
	m.Nombre = filepath.ToSlash(rel(proy, dir))
	if m.Nombre == "." {
		m.Nombre = filepath.Base(proy)
	}
	m.Mats, m.toque = matsDe(m.Recursos)
	return m, true
}

func rel(base, p string) string {
	if r, err := filepath.Rel(base, p); err == nil {
		return r
	}
	return p
}

// matsDe: los .j3md de las carpetas de assets y la última vez que se tocó un shader.
func matsDe(recursos []string) ([]string, time.Time) {
	var mats []string
	var toque time.Time
	visto := map[string]bool{}
	for _, r := range recursos {
		filepath.WalkDir(r, func(p string, d os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				if p != r && strings.HasPrefix(d.Name(), ".") {
					return filepath.SkipDir
				}
				return nil
			}
			switch strings.ToLower(filepath.Ext(p)) {
			case ".j3m": // un material guardado (req003)
				k := filepath.ToSlash(rel(r, p))
				if !visto[k] {
					visto[k] = true
					mats = append(mats, k)
				}
			case ".j3md":
				k := filepath.ToSlash(rel(r, p))
				if !visto[k] {
					visto[k] = true
					mats = append(mats, k)
				}
				fallthrough
			case ".frag", ".vert", ".glsl", ".glsllib":
				if i, err := d.Info(); err == nil && i.ModTime().After(toque) {
					toque = i.ModTime()
				}
			}
			return nil
		})
	}
	sort.Strings(mats)
	return mats, toque
}

// ---------- la versión de jME ----------

var (
	reMavenCore = regexp.MustCompile(`(?s)<artifactId>\s*jme3-core\s*</artifactId>\s*<version>\s*([^<\s]+)\s*</version>`)
	reGradleDep = regexp.MustCompile(`jme3-core:([^'"\s)]+)`)
	reVariable  = regexp.MustCompile(`^\$\{?([\w.-]+)\}?$`)
)

// buildsHacia: el archivo con ese nombre en la carpeta y en las de arriba, hasta la raíz del proyecto.
func buildsHacia(proy, dir string, nombres ...string) []string {
	var out []string
	for d := dir; ; d = filepath.Dir(d) {
		for _, n := range nombres {
			if bs, err := os.ReadFile(filepath.Join(d, n)); err == nil {
				out = append(out, string(bs))
			}
		}
		if d == proy || d == filepath.Dir(d) || !strings.HasPrefix(d, proy) {
			return out
		}
	}
}

func versionMaven(proy, dir, pom string) string {
	poms := buildsHacia(proy, dir, "pom.xml")
	v := ""
	for _, p := range append([]string{pom}, poms...) { // el del módulo, o el que lo gestiona arriba
		if mm := reMavenCore.FindStringSubmatch(p); mm != nil {
			v = mm[1]
			break
		}
	}
	if mm := reVariable.FindStringSubmatch(v); mm != nil {
		v = ""
		re := regexp.MustCompile(`<` + regexp.QuoteMeta(mm[1]) + `>\s*([^<\s]+)\s*</`)
		for _, p := range poms {
			if m := re.FindStringSubmatch(p); m != nil {
				v = m[1]
				break
			}
		}
	}
	return v
}

func versionGradle(proy, dir, build string) string {
	v := ""
	if mm := reGradleDep.FindStringSubmatch(build); mm != nil {
		v = mm[1]
	}
	if mm := reVariable.FindStringSubmatch(v); mm != nil {
		v = ""
		re := regexp.MustCompile(`(?m)\b` + regexp.QuoteMeta(mm[1]) + `\s*[=:]\s*['"]?([\w.+-]+)`)
		for _, p := range buildsHacia(proy, dir, "build.gradle", "build.gradle.kts", "gradle.properties", "settings.gradle", "settings.gradle.kts") {
			if m := re.FindStringSubmatch(p); m != nil {
				v = m[1]
				break
			}
		}
	}
	if v == "" { // catálogo de versiones: gradle/libs.versions.toml
		for _, t := range buildsHacia(proy, dir, filepath.Join("gradle", "libs.versions.toml")) {
			if m := regexp.MustCompile(`(?m)^\s*jme[\w-]*\s*=\s*"([^"]+)"`).FindStringSubmatch(t); m != nil {
				v = m[1]
				break
			}
		}
	}
	return v
}

// ---------- las imágenes del proyecto ----------

var talExtImagen = map[string]bool{".png": true, ".jpg": true, ".jpeg": true, ".tga": true, ".dds": true, ".ktx": true, ".hdr": true, ".bmp": true}

var talExtModelo = map[string]bool{".glb": true, ".gltf": true, ".j3o": true, ".obj": true}

// imagenesDe: primero las de las carpetas de assets (con su ruta de asset);
// después las del resto del proyecto, con su ruta desde la raíz, que el motor
// también registra (hay juegos, como Vein Diggers, que cargan desde la raíz).
func imagenesDe(m ModuloJME, proy string) []string { return assetsDe(m, proy, talExtImagen) }

// modelosDe: los modelos del proyecto (.glb, .gltf, .j3o, .obj), en el mismo orden.
func modelosDe(m ModuloJME, proy string) []string { return assetsDe(m, proy, talExtModelo) }

func assetsDe(m ModuloJME, proy string, ext map[string]bool) []string {
	var propias, resto []string
	visto := map[string]bool{}
	for _, r := range m.Recursos {
		filepath.WalkDir(r, func(p string, d os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() && p != r && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			if !d.IsDir() && ext[strings.ToLower(filepath.Ext(p))] {
				if k := filepath.ToSlash(rel(r, p)); !visto[k] {
					visto[k] = true
					propias = append(propias, k)
				}
			}
			return nil
		})
	}
	if proy != "" && m.Build != "" { // una carpeta suelta (CHIMU_TALLER_RECURSOS) no tiene raíz
		dentro := func(k string) bool {
			for _, r := range m.Recursos {
				if rr := filepath.ToSlash(rel(proy, r)); strings.HasPrefix(k, rr+"/") {
					return true
				}
			}
			return false
		}
		for _, k := range archivosDe(proy) {
			if ext[strings.ToLower(filepath.Ext(k))] && !dentro(k) {
				resto = append(resto, k)
			}
		}
	}
	sort.Strings(propias)
	sort.Strings(resto)
	return append(propias, resto...)
}

// archivosDe: los archivos del proyecto (los de git, si es un repositorio: así
// respeta su .gitignore), con su ruta desde la raíz.
func archivosDe(proy string) []string {
	if out, err := exec.Command("git", "-C", proy, "ls-files", "--cached", "--others", "--exclude-standard", "-z").Output(); err == nil {
		var fs []string
		for _, f := range strings.Split(string(out), "\x00") {
			if f != "" {
				fs = append(fs, f)
			}
		}
		return fs
	}
	var fs []string
	filepath.WalkDir(proy, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if p != proy && (strings.HasPrefix(d.Name(), ".") || talSaltear[d.Name()]) {
				return filepath.SkipDir
			}
			return nil
		}
		fs = append(fs, filepath.ToSlash(rel(proy, p)))
		return nil
	})
	return fs
}

// ---------- en la solapa: el módulo abierto y la lista para cambiarlo ----------

func (t *Taller) textoModulo() string {
	if t.mod.Dir == "" {
		return "NO jME PROJECT · jME " + t.jme
	}
	s := mayus(t.mod.Nombre)
	if t.mod.Build != "" {
		s += " · " + mayus(t.mod.Build)
	}
	return s + " · jME " + t.jme
}

func (t *Taller) rectModulos() rl.Rectangle {
	h := float32(len(t.mods))*30 + 20
	return rl.Rectangle{X: t.modX, Y: t.modY, Width: 440, Height: float32(math.Min(float64(h), 420))}
}

// antesDeModulos: con la lista abierta, el clic adentro es suyo; afuera, la cierra.
func (a *App) antesDeModulos() {
	t := a.tal
	if t == nil || !t.modPop {
		return
	}
	if rl.CheckCollisionPointRec(rl.GetMousePosition(), t.rectModulos()) {
		t.per.bloqueo = true
	} else if rl.IsMouseButtonPressed(rl.MouseButtonLeft) {
		t.modPop, t.per.bloqueo = false, true
	}
}

func (a *App) dibujarModulos() {
	t := a.tal
	if t == nil || !t.modPop {
		return
	}
	r := t.rectModulos()
	chaflan(r.X, r.Y, r.Width, r.Height, 10, rl.Color{10, 4, 18, 250}, cianNeon)
	mouse := rl.GetMousePosition()
	for i, m := range t.mods {
		fila := rl.Rectangle{X: r.X + 10, Y: r.Y + 10 + float32(i)*30, Width: r.Width - 20, Height: 28}
		if fila.Y+fila.Height > r.Y+r.Height {
			break
		}
		enc := rl.CheckCollisionPointRec(mouse, fila)
		if m.Dir == t.mod.Dir {
			rl.DrawRectangleRec(fila, rl.Color{0x10, 0x60, 0x70, 170})
		} else if enc {
			rl.DrawRectangleRec(fila, rl.Color{0x10, 0x60, 0x70, 80})
		}
		v := m.Version
		if v == "" {
			v = "?"
		}
		der := fmt.Sprintf("%d mat · jME %s", len(m.Mats), v)
		a.fUIc.Texto(recortar(a.fUIc, m.Nombre, fila.Width-a.fUIc.Medir(der)-24), fila.X+6, fila.Y+3, textoUI)
		a.fUIc.Texto(der, fila.X+fila.Width-a.fUIc.Medir(der)-6, fila.Y+3, tenue)
		if enc && rl.IsMouseButtonPressed(rl.MouseButtonLeft) {
			a.tallerModulo(m)
			return
		}
	}
}

// tallerModulo: abre otro módulo del proyecto. El motor se vuelve a lanzar
// (puede ser otra versión de jME); el registro sigue.
func (a *App) tallerModulo(m ModuloJME) {
	t := a.tal
	if t == nil {
		return
	}
	t.modPop = false
	if m.Dir == t.mod.Dir {
		return
	}
	a.talModulo = m.Dir
	t.anotar(t.yo() + ": module → " + m.Nombre)
	reg, inv := t.registro, t.invitados
	a.cerrarTaller()
	a.abrirTaller()
	if a.tal != nil {
		a.tal.registro = append(reg, a.tal.registro...)
		a.tal.invitados = inv // los agentes siguen en el taller
	}
}

// ---------- el bloom del juego ----------

type BloomJME struct {
	Usa    bool   // el juego tiene un BloomFilter
	Fuerza string // la intensidad, si se pudo leer
	Modo   string // Objects · Scene
	Donde  string // archivo:línea de donde salió
}

var (
	reBloomFuerza = regexp.MustCompile(`setBloomIntensity\(\s*([^)]+?)\s*\)`)
	reGlowModo    = regexp.MustCompile(`GlowMode\.(Objects|Scene|SceneAndObjects)`)
	reNumero      = regexp.MustCompile(`^([0-9]*\.?[0-9]+)[fFdD]?$`)
)

// bloomDe: cómo usa el bloom el juego, leído de su código Java (si se puede):
// así el taller arranca con la misma intensidad que el juego.
func bloomDe(m ModuloJME) BloomJME {
	var b BloomJME
	if m.Build == "" {
		return b
	}
	var fuentes []string
	var nombres []string
	filepath.WalkDir(m.Dir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if p != m.Dir && (strings.HasPrefix(d.Name(), ".") || talSaltear[d.Name()]) {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(p, ".java") || strings.HasSuffix(p, ".kt") {
			if bs, err := os.ReadFile(p); err == nil && len(bs) < 2<<20 {
				fuentes = append(fuentes, string(bs))
				nombres = append(nombres, p)
			}
		}
		return nil
	})
	for i, f := range fuentes {
		j := strings.Index(f, "new BloomFilter(")
		if j < 0 {
			continue
		}
		b.Usa, b.Modo = true, "Objects"
		b.Donde = fmt.Sprintf("%s:%d", filepath.Base(nombres[i]), strings.Count(f[:j], "\n")+1)
		cerca := f[j:min(len(f), j+800)]
		if mm := reGlowModo.FindStringSubmatch(cerca); mm != nil {
			b.Modo = mm[1]
		}
		if mm := reBloomFuerza.FindStringSubmatch(cerca); mm != nil {
			v := mm[1]
			if n := reNumero.FindStringSubmatch(v); n != nil {
				b.Fuerza = n[1]
			} else if reVariable2.MatchString(v) { // una constante: se la busca en el código del módulo
				re := regexp.MustCompile(`\b` + regexp.QuoteMeta(v[strings.LastIndex(v, ".")+1:]) + `\s*=\s*([0-9]*\.?[0-9]+)[fFdD]?\s*;`)
				for _, g := range fuentes {
					if n := re.FindStringSubmatch(g); n != nil {
						b.Fuerza = n[1]
						break
					}
				}
			}
		}
		break
	}
	return b
}

var reVariable2 = regexp.MustCompile(`^[A-Za-z_][\w.]*$`)
