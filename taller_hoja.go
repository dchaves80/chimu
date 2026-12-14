package main

// Comparar (etapa 4, para el agente): una sola imagen con todo lado a lado.
//   chimu taller vs REV | off
//       el material con los archivos como eran en el commit REV (shaders, .j3md, .j3m,
//       texturas, modelos del módulo que cambiaron desde entonces); off vuelve a los de ahora.
//   chimu taller sheet [K V1 V2 …] [--vs REV] [--shapes [cube sphere …]] [--out F.png] [--cell WxH] [--time T]
//       columnas: los valores de la perilla K, o REV y ahora; filas: las formas (o el modelo
//       de ahora). Cada celda con la misma cámara, la misma luz y el tiempo quieto; debajo,
//       cuánto cambia contra la primera columna (ΔE). Todo vuelve como estaba.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// ---------- vs: otro commit ----------

var extsDeAsset = map[string]bool{".j3md": true, ".j3m": true, ".vert": true, ".frag": true, ".glsl": true, ".glsllib": true,
	".png": true, ".jpg": true, ".jpeg": true, ".tga": true, ".dds": true, ".ktx": true, ".hdr": true, ".bmp": true,
	".glb": true, ".gltf": true, ".bin": true, ".j3o": true, ".obj": true, ".mtl": true}

func git(dir string, args ...string) (string, error) {
	c := exec.Command("git", append([]string{"-C", dir}, args...)...)
	var out, errb bytes.Buffer
	c.Stdout, c.Stderr = &out, &errb
	if err := c.Run(); err != nil {
		m := strings.TrimSpace(errb.String())
		if m == "" {
			m = err.Error()
		}
		return "", fmt.Errorf("%s", m)
	}
	return out.String(), nil
}

// prepararVs: los archivos de assets del módulo que cambiaron desde REV, como eran en REV,
// en una carpeta aparte (con su ruta de asset). nuevos: los que en REV no estaban.
func (t *Taller) prepararVs(rev string) (dir, desc string, archivos, nuevos []string, err error) {
	top, err := git(t.raiz, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", "", nil, nil, fmt.Errorf("the project is not in git, so there is no commit to compare with")
	}
	top = strings.TrimSpace(top)
	if _, err := git(top, "rev-parse", "--verify", "--quiet", rev+"^{commit}"); err != nil {
		return "", "", nil, nil, fmt.Errorf("no commit «%s» in %s (like HEAD~1, a hash, a tag or a branch)", rev, filepath.Base(top))
	}
	d, _ := git(top, "log", "-1", "--format=%h «%s» (%cr)", rev)
	desc = strings.TrimSpace(d)
	carpetas := append([]string{}, t.mod.Recursos...)
	if t.mod.Build != "" {
		carpetas = append(carpetas, t.raiz)
	}
	var rels []string
	for _, c := range carpetas {
		if r, err := filepath.Rel(top, c); err == nil && !strings.HasPrefix(r, "..") {
			rels = append(rels, r)
		}
	}
	if len(rels) == 0 {
		return "", "", nil, nil, fmt.Errorf("the module's asset folders are outside the git repository")
	}
	lista, err := git(top, append([]string{"diff", "--name-only", "-z", rev, "--"}, rels...)...)
	if err != nil {
		return "", "", nil, nil, err
	}
	dir = t.trabajo + "-vs"
	os.RemoveAll(dir)
	vistos := map[string]bool{}
	for _, p := range strings.Split(lista, "\x00") {
		if p == "" || !extsDeAsset[strings.ToLower(filepath.Ext(p))] {
			continue
		}
		abs := filepath.Join(top, p)
		saltear := false
		for _, parte := range strings.Split(filepath.ToSlash(p), "/") {
			saltear = saltear || talSaltear[parte] || strings.HasPrefix(parte, ".")
		}
		if saltear {
			continue
		}
		asset := ""
		for _, c := range carpetas { // la primera carpeta que lo tiene, como las lee el motor
			if r, err := filepath.Rel(c, abs); err == nil && !strings.HasPrefix(r, "..") {
				asset = filepath.ToSlash(r)
				break
			}
		}
		if asset == "" || vistos[asset] {
			continue
		}
		vistos[asset] = true
		if len(archivos)+len(nuevos) >= 2000 {
			return "", "", nil, nil, fmt.Errorf("more than 2000 asset files changed since %s: pick a closer commit", rev)
		}
		b, err := exec.Command("git", "-C", top, "show", rev+":"+filepath.ToSlash(p)).Output()
		if err != nil { // no estaba en REV: se ve como es ahora
			nuevos = append(nuevos, asset)
			continue
		}
		dst := filepath.Join(dir, filepath.FromSlash(asset))
		os.MkdirAll(filepath.Dir(dst), 0o755)
		if err := os.WriteFile(dst, b, 0o644); err != nil {
			return "", "", nil, nil, err
		}
		archivos = append(archivos, asset)
	}
	os.MkdirAll(dir, 0o755)
	return dir, desc, archivos, nuevos, nil
}

// ordenVs: `chimu taller vs REV|off`. Devuelve un error para el que la pidió, o "" si hay que esperar al motor.
func (a *App) ordenVs(arg, actor string) string {
	t := a.tal
	switch strings.ToLower(arg) {
	case "":
		return "error: vs REV (a commit: HEAD~1, a hash, a tag) or vs off"
	case "off", "now", "no":
		if t.vs == "" {
			t.anotar(actor + ": vs off (it was showing now already)")
			return ""
		}
		t.enviar(map[string]any{"cmd": "superponer", "dir": nil})
		os.RemoveAll(t.vsDir)
		t.anotar(actor + ": back to now (was showing " + t.vs + ")")
		t.vs, t.vsDir = "", ""
		return ""
	}
	dir, desc, archivos, nuevos, err := t.prepararVs(arg)
	if err != nil {
		return "error: " + err.Error()
	}
	t.vs, t.vsDir = desc, dir
	t.enviar(map[string]any{"cmd": "superponer", "dir": dir, "archivos": archivos})
	l := fmt.Sprintf("%s: showing %s · knobs as they are now (a .j3m that changed comes as it was)", actor, desc)
	switch {
	case len(archivos) == 0:
		l += " · no asset file of the module changed since then: it looks like now"
	case len(archivos) <= 6:
		l += " · as they were: " + strings.Join(archivos, ", ")
	default:
		l += fmt.Sprintf(" · %d files as they were: %s…", len(archivos), strings.Join(archivos[:6], ", "))
	}
	if len(nuevos) > 0 {
		l += fmt.Sprintf(" · %d did not exist then (shown as now): %s", len(nuevos), strings.Join(nuevos[:min(len(nuevos), 4)], ", "))
	}
	t.anotar(l + " · «chimu taller vs off» goes back")
	return ""
}

// ---------- sheet: la imagen de comparación ----------

type celdaHoja struct {
	foto   string
	img    image.Image
	nota   string
	fila   int
	col    int
	dE     float64
	cambio float64
}

func hojaCLI(args []string) int {
	falla := func(s string) int { fmt.Fprintln(os.Stderr, "error: "+s); return 1 }
	uso := "sheet [KNOB V1 V2 …] [--vs REV] [--shapes [cube sphere cylinder torus plane]] [--out FILE.png] [--cell WxH] [--time SECONDS]"
	var pos, formas []string
	vs, out := "", ""
	cw, ch := 420, 420
	tiempo := "1"
	for i := 0; i < len(args); i++ {
		x := args[i]
		sig := func() (string, bool) {
			if i+1 < len(args) {
				i++
				return args[i], true
			}
			return "", false
		}
		switch x {
		case "--vs":
			v, ok := sig()
			if !ok {
				return falla("--vs REV (a commit: HEAD~1, a hash, a tag)")
			}
			vs = v
		case "--out":
			v, ok := sig()
			if !ok || !strings.HasSuffix(strings.ToLower(v), ".png") {
				return falla("--out FILE.png")
			}
			out = v
		case "--cell", "--size":
			v, ok := sig()
			w, h, err := tamFoto(v)
			if !ok || err != nil {
				return falla("--cell WxH, like 420x420")
			}
			cw, ch = w, h
		case "--time":
			v, ok := sig()
			if _, err := strconv.ParseFloat(v, 64); !ok || err != nil {
				return falla("--time SECONDS (the shaders' g_Time, the same in every cell)")
			}
			tiempo = v
		case "--shapes", "--formas":
			for i+1 < len(args) && !strings.HasPrefix(args[i+1], "--") {
				formas = append(formas, args[i+1])
				i++
			}
			if len(formas) == 0 {
				formas = []string{"cube", "sphere", "cylinder", "torus", "plane"}
			}
		default:
			if strings.HasPrefix(x, "--") {
				return falla(uso)
			}
			pos = append(pos, x)
		}
	}
	if len(pos) == 1 {
		return falla("a knob needs at least two values: " + uso)
	}
	if len(pos) > 0 && vs != "" {
		return falla("one thing per sheet: the values of a knob, or --vs REV (the shapes go with either)")
	}
	if len(pos) > 13 {
		return falla("at most 12 values")
	}
	if len(formas) > 8 {
		return falla("at most 8 shapes")
	}
	// columnas
	type columna struct{ titulo, valor string }
	var cols []columna
	k := ""
	switch {
	case len(pos) > 0:
		k = pos[0]
		for _, v := range pos[1:] {
			cols = append(cols, columna{k + " = " + v, v})
		}
	case vs != "":
		cols = []columna{{"then · " + vs, vs}, {"now", "off"}}
	default:
		cols = []columna{{"now", ""}}
	}
	if len(cols)*max(len(formas), 1) < 2 {
		return falla("nothing to compare: " + uso)
	}
	// cómo está ahora
	est, err := llamarChimu("taller", "state", "--json")
	if err != nil {
		return falla(err.Error())
	}
	var e struct {
		Abierto  bool                    `json:"abierto"`
		Material string                  `json:"material"`
		Modelo   string                  `json:"modelo"`
		Luz      string                  `json:"luz"`
		Env      *entornoTal             `json:"environment"`
		Girar    bool                    `json:"girar"`
		Vs       string                  `json:"vs"`
		Camara   map[string]any          `json:"camara"`
		Perillas []struct{ K, V string } `json:"perillas"`
	}
	json.Unmarshal([]byte(est), &e)
	if !e.Abierto {
		if _, err := llamarChimu("taller", "open"); err != nil {
			return falla(err.Error())
		}
		est, _ = llamarChimu("taller", "state", "--json")
		json.Unmarshal([]byte(est), &e)
	}
	antes := ""
	if k != "" {
		esta := false
		for _, p := range e.Perillas {
			if strings.EqualFold(p.K, k) {
				k, antes, esta = p.K, p.V, true
			}
		}
		if !esta {
			return falla("the material has no knob «" + k + "» (chimu taller state)")
		}
	}
	if vs != "" && e.Vs != "" {
		return falla("the lab is already showing " + e.Vs + ": «chimu taller vs off» first")
	}
	modeloAntes := e.Modelo
	// todo vuelve como estaba, también si algo falla
	defer func() {
		if k != "" {
			llamarChimu("taller", "knob", k, antes, "--try")
		}
		if vs != "" {
			llamarChimu("taller", "vs", "off")
		}
		if len(formas) > 0 {
			llamarChimu("taller", "model", modeloAntes)
			if c := e.Camara; c != nil { // la cámara de antes, tal cual
				num := func(x any) string { f, _ := x.(float64); return strconv.FormatFloat(f, 'f', 3, 64) }
				ca := []string{"camera", num(c["yaw"]), num(c["pitch"]), num(c["dist"])}
				if at, ok := c["at"].([]any); ok && len(at) == 3 {
					ca = append(ca, "--at", num(at[0]), num(at[1]), num(at[2]))
				}
				if o, _ := c["orto"].(bool); o {
					ca = append(ca, "--ortho")
				}
				llamarChimu("taller", ca...)
			}
		}
		if e.Girar {
			llamarChimu("taller", "rotate", "on")
		}
	}()
	if e.Girar {
		llamarChimu("taller", "rotate", "off")
	}
	tmp, err := os.MkdirTemp("", "chimu-hoja-")
	if err != nil {
		return falla(err.Error())
	}
	defer os.RemoveAll(tmp)
	filas := formas
	if len(filas) == 0 {
		filas = []string{""}
	}
	tam := fmt.Sprintf("%dx%d", cw, ch)
	var celdas []*celdaHoja
	for ci, c := range cols {
		switch {
		case k != "":
			if _, err := llamarChimu("taller", "knob", k, c.valor, "--try"); err != nil {
				return falla(fmt.Sprintf("%s = %s: %v", k, c.valor, err))
			}
		case vs != "":
			if _, err := llamarChimu("taller", "vs", c.valor); err != nil {
				return falla(err.Error())
			}
		}
		for fi, f := range filas {
			if f != "" {
				if _, err := llamarChimu("taller", "model", f); err != nil {
					return falla(fmt.Sprintf("shape «%s»: %v", f, err))
				}
				// cada forma entera y de tres cuartos, para que se vea su silueta
				var r struct{ Radio float64 }
				if s, err := llamarChimu("taller", "state", "--json"); err == nil {
					json.Unmarshal([]byte(s), &r)
				}
				if r.Radio <= 0 {
					r.Radio = 0.95
				}
				llamarChimu("taller", "camera", "35", "22", strconv.FormatFloat(r.Radio*3, 'f', 3, 64), "--at", "0", "0", "0")
			}
			foto := filepath.Join(tmp, fmt.Sprintf("%d_%d.png", fi, ci))
			if _, err := llamarChimu("taller", "photo", foto, "--size", tam, "--time", tiempo); err != nil {
				return falla(err.Error())
			}
			img, err := leerImagen(foto)
			if err != nil {
				return falla(err.Error())
			}
			celdas = append(celdas, &celdaHoja{foto: foto, img: img, fila: fi, col: ci})
		}
	}
	// cuánto cambia cada celda contra la primera de su fila
	primera := map[int]*celdaHoja{}
	for _, c := range celdas {
		if c.col == 0 {
			primera[c.fila] = c
		}
	}
	for _, c := range celdas {
		if c.col == 0 {
			continue
		}
		c.dE, c.cambio = difImagenes(primera[c.fila].img, c.img)
		c.nota = fmt.Sprintf("ΔE %.1f · %.0f%% px", c.dE, c.cambio)
	}
	// la hoja
	titulo := fmt.Sprintf("%s · light %s · t=%ss", nombreMaterial(e.Material), talNombreLuz[e.Luz], tiempo)
	if len(formas) == 0 {
		titulo += " · on " + nombreModelo(e.Modelo)
	}
	envTxt := "?"
	if e.Env != nil {
		envTxt = e.Env.texto()
		titulo += " · env " + envTxt
	}
	var tc []string
	for _, c := range cols {
		tc = append(tc, c.titulo)
	}
	hoja := armarHoja(titulo, tc, formas, celdas, cw, ch)
	if out == "" {
		que := "now"
		switch {
		case k != "":
			que = k
		case vs != "":
			que = "vs-" + strings.NewReplacer("/", "-", "~", "-", "^", "-").Replace(vs)
		}
		if len(formas) > 0 {
			que += "_shapes"
		}
		out = filepath.Join("taller-hojas", time.Now().Format("20060102-150405")+"_"+que+".png")
	}
	os.MkdirAll(filepath.Dir(out), 0o755)
	f, err := os.Create(out)
	if err != nil {
		return falla(err.Error())
	}
	b, _ := pngConNota(hoja, fmt.Sprintf("material=%s; model=%s; light=%s; env=%s", nombreMaterial(e.Material),
		nombreModelo(e.Modelo), talNombreLuz[e.Luz], envTxt))
	f.Write(b)
	f.Close()
	abs, _ := filepath.Abs(out)
	fmt.Printf("sheet: %s (%d×%d) · %s\n", abs, hoja.Bounds().Dx(), hoja.Bounds().Dy(), titulo)
	fmt.Printf("columns: %s\n", strings.Join(tc, " | "))
	if len(formas) > 0 {
		fmt.Printf("rows: %s\n", strings.Join(formas, " | "))
	}
	for _, c := range celdas {
		if c.col == 0 {
			continue
		}
		fila := ""
		if len(formas) > 0 {
			fila = formas[c.fila] + " · "
		}
		fmt.Printf("  %s%s vs %s: ΔE %.2f (%s) · %.1f%% of the pixels visibly change\n", fila, tc[c.col], tc[0], c.dE, juicioDE(c.dE), c.cambio)
	}
	fmt.Println("Everything is back as it was. Look at the sheet (it is a PNG) before judging.")
	return 0
}

// difImagenes: ΔE de los colores medios, y qué parte de los píxeles cambia de forma visible.
func difImagenes(a, b image.Image) (float64, float64) {
	if a.Bounds().Size() != b.Bounds().Size() {
		return 0, 0
	}
	z := zona{a.Bounds().Min.X, a.Bounds().Min.Y, a.Bounds().Max.X, a.Bounds().Max.Y}
	ma, mb := medir(a, z), medir(b, z)
	dif := 0
	for y := z.y0; y < z.y1; y++ {
		for x := z.x0; x < z.x1; x++ {
			ra, ga, ba := linealEn(a, x, y)
			rb, gb, bb := linealEn(b, x-a.Bounds().Min.X+b.Bounds().Min.X, y-a.Bounds().Min.Y+b.Bounds().Min.Y)
			if deltaE(lab(ra, ga, ba), lab(rb, gb, bb)) > 2.3 {
				dif++
			}
		}
	}
	return deltaE(ma.lab, mb.lab), 100 * float64(dif) / float64(ma.pix)
}

func caraHoja(tam float64) font.Face {
	for _, r := range []string{rutaMono, rutaNotoMono} {
		b, err := os.ReadFile(r)
		if err != nil {
			continue
		}
		f, err := opentype.Parse(b)
		if err != nil {
			continue
		}
		if c, err := opentype.NewFace(f, &opentype.FaceOptions{Size: tam, DPI: 72, Hinting: font.HintingFull}); err == nil {
			return c
		}
	}
	return basicfont.Face7x13
}

func escribirEnHoja(dst draw.Image, cara font.Face, x, y int, s string, c color.Color, ancho int) {
	d := &font.Drawer{Dst: dst, Src: image.NewUniform(c), Face: cara}
	for ancho > 0 && d.MeasureString(s).Ceil() > ancho && len([]rune(s)) > 2 {
		r := []rune(s)
		s = string(r[:len(r)-2]) + "…"
	}
	d.Dot = fixed.P(x, y)
	d.DrawString(s)
}

// armarHoja: título arriba, una columna por variante, una fila por forma, la nota de cada celda debajo.
func armarHoja(titulo string, cols, filas []string, celdas []*celdaHoja, cw, ch int) *image.RGBA {
	const m, sep = 16, 10
	grande, chica := caraHoja(20), caraHoja(16)
	izq := 0
	if len(filas) > 0 {
		izq = 110
	}
	nf := max(len(filas), 1)
	arriba := m + 30 + 28 // título y títulos de columna
	altoCelda := ch + 26  // con su nota
	W := m*2 + izq + len(cols)*cw + (len(cols)-1)*sep
	H := arriba + nf*altoCelda + (nf-1)*sep + m
	hoja := image.NewRGBA(image.Rect(0, 0, W, H))
	draw.Draw(hoja, hoja.Bounds(), image.NewUniform(color.RGBA{12, 12, 18, 255}), image.Point{}, draw.Src)
	blanco, gris, ambar := color.RGBA{235, 235, 240, 255}, color.RGBA{150, 150, 165, 255}, color.RGBA{255, 190, 90, 255}
	escribirEnHoja(hoja, grande, m, m+20, titulo, blanco, W-2*m)
	for i, c := range cols {
		x := m + izq + i*(cw+sep)
		col := blanco
		if i == 0 && len(cols) > 1 {
			col = ambar // la referencia: las demás se miden contra esta
		}
		escribirEnHoja(hoja, chica, x, m+30+20, c, col, cw)
	}
	for i, f := range filas {
		y := arriba + i*(altoCelda+sep)
		escribirEnHoja(hoja, chica, m, y+ch/2, f, gris, izq-8)
	}
	for _, c := range celdas {
		x := m + izq + c.col*(cw+sep)
		y := arriba + c.fila*(altoCelda+sep)
		draw.Draw(hoja, image.Rect(x, y, x+cw, y+ch), c.img, c.img.Bounds().Min, draw.Src)
		if c.nota != "" {
			escribirEnHoja(hoja, chica, x, y+ch+19, c.nota, gris, cw)
		} else if c.col == 0 && len(cols) > 1 {
			escribirEnHoja(hoja, chica, x, y+ch+19, "reference", ambar, cw)
		}
	}
	return hoja
}
