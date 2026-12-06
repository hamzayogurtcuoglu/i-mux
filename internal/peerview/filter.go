package peerview

// Filter passes another computer's terminal output to this terminal, which
// is untrusted (D168): text and the screen's own sequences (CSI but window
// operations, ESC with a final or a character set) go through; OSC (title,
// clipboard, links), DCS, APC, PM, SOS, screen's title (ESC k), C1 controls,
// the bell and other C0 controls are dropped. It keeps its state between
// writes, as a sequence may come in two messages.
type Filter struct {
	st  int
	seq []byte // the CSI or ESC sequence being read
}

const (
	fGround   = iota
	fEsc      // after ESC
	fEscInter // ESC and intermediates: a final to come
	fCSI      // ESC [
	fCSIDrop  // a CSI too long: dropped to its final
	fString   // OSC, DCS, APC, PM, SOS, ESC k: dropped to ST or BEL
	fStrEsc   // ESC in a string
	fC2       // 0xC2: a C1 control (U+0080–U+009F) may follow
)

// maxSeq is the longest CSI kept: longer ones are no screen's.
const maxSeq = 256

// Write returns what of b may reach the terminal.
func (f *Filter) Write(b []byte) []byte {
	out := make([]byte, 0, len(b))
	for i := 0; i < len(b); i++ {
		c := b[i]
		switch f.st {
		case fGround:
			switch {
			case c == 0x1b:
				f.st, f.seq = fEsc, append(f.seq[:0], c)
			case c == 0xc2:
				f.st = fC2
			case c < 0x20:
				switch c {
				case '\b', '\t', '\n', '\r', 0x0e, 0x0f:
					out = append(out, c)
				}
			case c == 0x7f:
			default:
				out = append(out, c)
			}
		case fC2:
			f.st = fGround
			if c >= 0x80 && c <= 0x9f {
				continue // a C1 control: dropped
			}
			out = append(out, 0xc2)
			i-- // read again in ground
		case fEsc:
			switch {
			case c == '[':
				f.st, f.seq = fCSI, append(f.seq, c)
			case c == ']' || c == 'P' || c == '_' || c == '^' || c == 'X' || c == 'k':
				f.st = fString
			case c >= 0x20 && c <= 0x2f:
				f.st, f.seq = fEscInter, append(f.seq, c)
			case c >= 0x30 && c <= 0x7e:
				f.st = fGround
				out = append(out, 0x1b, c)
			default: // a control: the ESC is dropped
				f.st = fGround
				i--
			}
		case fEscInter:
			switch {
			case c >= 0x20 && c <= 0x2f && len(f.seq) < 8:
				f.seq = append(f.seq, c)
			case c >= 0x30 && c <= 0x7e:
				f.st = fGround
				out = append(out, f.seq...)
				out = append(out, c)
			default:
				f.st = fGround
				if c < 0x20 || c == 0x7f {
					i--
				}
			}
		case fCSI:
			switch {
			case c >= 0x40 && c <= 0x7e:
				f.st = fGround
				if c != 't' { // window operations (title reports, moves): never
					out = append(out, f.seq...)
					out = append(out, c)
				}
			case c >= 0x20 && c <= 0x3f:
				f.seq = append(f.seq, c)
				if len(f.seq) > maxSeq {
					f.st = fCSIDrop
				}
			case c == 0x1b:
				f.st, f.seq = fEsc, append(f.seq[:0], c)
			default: // a control inside: the sequence is no screen's
				f.st = fGround
				i--
			}
		case fCSIDrop:
			if c >= 0x40 && c <= 0x7e {
				f.st = fGround
			}
		case fString:
			switch c {
			case 0x07:
				f.st = fGround
			case 0x1b:
				f.st = fStrEsc
			}
		case fStrEsc:
			if c == '\\' {
				f.st = fGround
				continue
			}
			// ESC and something else ends the string and starts a sequence.
			f.st, f.seq = fEsc, append(f.seq[:0], 0x1b)
			i--
		}
	}
	return out
}
