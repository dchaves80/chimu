package main

// filtroTitulos saca del flujo los OSC 0/1/2 (título de la ventana) antes de
// que lleguen al emulador: con un carácter no ASCII adentro (Claude pone
// «✳ nombre» y un spinner) el emulador se confundía y escribía el título como
// texto donde estaba el cursor, en el cuadro de entrada. Los demás OSC pasan.

import "bytes"

type filtroTitulos struct {
	resto []byte
}

const maxOsc = 8192

func (f *filtroTitulos) Filtrar(in []byte) (out []byte, titulo string, hay bool) {
	d := in
	if len(f.resto) > 0 {
		d = append(f.resto, in...)
		f.resto = nil
	}
	out = make([]byte, 0, len(d))
	for {
		i := bytes.Index(d, []byte("\x1b]"))
		if i < 0 {
			// un ESC suelto al final puede ser el comienzo de un OSC partido
			if len(d) > 0 && d[len(d)-1] == 0x1b {
				out = append(out, d[:len(d)-1]...)
				f.resto = append([]byte(nil), 0x1b)
			} else {
				out = append(out, d...)
			}
			return
		}
		out = append(out, d[:i]...)
		cuerpo := d[i+2:]
		fin, largoFin := -1, 0
		for k := 0; k < len(cuerpo); k++ {
			if cuerpo[k] == 0x07 {
				fin, largoFin = k, 1
				break
			}
			if cuerpo[k] == 0x1b && k+1 < len(cuerpo) && cuerpo[k+1] == '\\' {
				fin, largoFin = k, 2
				break
			}
		}
		if fin < 0 {
			if len(cuerpo) > maxOsc { // no es un OSC sano: que siga de largo
				out = append(out, d[i:]...)
			} else {
				f.resto = append([]byte(nil), d[i:]...)
			}
			return
		}
		cont := cuerpo[:fin]
		num, resto, _ := bytes.Cut(cont, []byte(";"))
		switch string(num) {
		case "0", "1", "2":
			titulo, hay = string(resto), true
		default:
			out = append(out, d[i:i+2+fin+largoFin]...)
		}
		d = cuerpo[fin+largoFin:]
	}
}
