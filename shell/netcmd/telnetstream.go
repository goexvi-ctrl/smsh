package netcmd

import (
	"bytes"
	"strings"
)

// The commands of telnet (RFC 854), each after an IAC.
const (
	telSE   = 240
	telBRK  = 243
	telIP   = 244
	telAYT  = 246
	telSB   = 250
	telWILL = 251
	telWONT = 252
	telDO   = 253
	telDONT = 254
	telIAC  = 255
)

// The options that telnet here knows. All others are refused.
const (
	optBinary = 0
	optEcho   = 1
	optSGA    = 3  // suppress go-ahead: a character at a time
	optTTYPE  = 24 // terminal type
	optNAWS   = 31 // window size
)

// maxSub is as much of a subnegotiation as is kept. Those understood are short.
const maxSub = 64

// A telnetStream is the protocol on one connection, which it knows nothing of.
//
// It starts out as a plain stream of bytes, and is telnet once begin has been
// called or the other end has sent a command: until then nothing is sent but
// what is typed, so that it can talk to anything that takes lines of text.
type telnetStream struct {
	// terminal is the type of the terminal, "" if there is none at this end.
	terminal   string
	cols, rows int

	spoken bool // it is telnet
	// The options in force, and those that begin asked for and that have not
	// been answered: of this end (WILL) and of the other (DO).
	us, them           [256]bool
	usAsked, themAsked [256]bool

	state byte // 0, or the telIAC, telWILL ... telDONT, telSB seen last
	cr    bool // the last byte was a CR
	wasCR bool // and of the lines sent
	sub   []byte
	subFF bool // an IAC in a subnegotiation
}

func (t *telnetStream) offers(opt byte) bool {
	switch opt {
	case optTTYPE, optNAWS:
		return t.terminal != ""
	}
	return opt == optBinary || opt == optSGA
}

func (t *telnetStream) wants(opt byte) bool {
	return opt == optBinary || opt == optEcho || opt == optSGA
}

// begin returns what the client says first to a telnet server. Elsewhere it waits
// to be asked.
func (t *telnetStream) begin() []byte {
	t.spoken = true
	if t.terminal == "" {
		return nil
	}
	t.themAsked[optSGA], t.usAsked[optTTYPE], t.usAsked[optNAWS] = true, true, true
	return []byte{telIAC, telDO, optSGA, telIAC, telWILL, optTTYPE, telIAC, telWILL, optNAWS}
}

// byCharacter is whether each key is sent as it is pressed, and not each line.
func (t *telnetStream) byCharacter() bool { return t.them[optSGA] }

// echoes is whether the other end shows what is typed, or has it hidden.
func (t *telnetStream) echoes() bool { return t.them[optEcho] }

// receive takes what came apart into what is to be shown and what has to be
// answered.
func (t *telnetStream) receive(in []byte) (data, reply []byte) {
	data = make([]byte, 0, len(in))
	for _, b := range in {
		switch t.state {
		case 0:
			cr := t.cr
			t.cr = b == '\r'
			switch {
			case b == telIAC:
				t.state = telIAC
				t.cr = cr
			case b == 0 && cr && !t.them[optBinary]:
				// A CR by itself is sent as CR NUL.
			default:
				data = append(data, b)
			}
		case telIAC:
			t.state = 0
			switch b {
			case telIAC:
				data = append(data, telIAC)
				t.cr = false
			case telWILL, telWONT, telDO, telDONT:
				t.spoken = true
				t.state = b
			case telSB:
				t.spoken = true
				t.state = telSB
				t.sub, t.subFF = t.sub[:0], false
			default:
				// Such as NOP and GA, which ask for nothing.
			}
		case telSB:
			switch {
			case !t.subFF && b == telIAC:
				t.subFF = true
			case t.subFF && b != telIAC:
				t.state = 0
				if b == telSE {
					reply = append(reply, t.answerSub()...)
				}
			default:
				t.subFF = false
				if len(t.sub) < maxSub {
					t.sub = append(t.sub, b)
				}
			}
		default:
			reply = append(reply, t.negotiate(t.state, b)...)
			t.state = 0
		}
	}
	return data, reply
}

// negotiate answers a WILL, WONT, DO or DONT. What is in force already is not
// answered, or the two ends could go on for ever.
func (t *telnetStream) negotiate(verb, opt byte) []byte {
	on, asked, may := &t.them, &t.themAsked, t.wants(opt)
	yes, no := byte(telDO), byte(telDONT)
	if verb == telDO || verb == telDONT {
		on, asked, may = &t.us, &t.usAsked, t.offers(opt)
		yes, no = telWILL, telWONT
	}
	wasAsked := asked[opt]
	asked[opt] = false
	var reply []byte
	if verb == telWILL || verb == telDO {
		switch {
		case on[opt]:
			return nil
		case !may:
			return []byte{telIAC, no, opt}
		case !wasAsked:
			reply = []byte{telIAC, yes, opt}
		}
		on[opt] = true
		if verb == telDO && opt == optNAWS {
			reply = append(reply, t.size()...)
		}
		return reply
	}
	if on[opt] {
		reply = []byte{telIAC, no, opt}
	}
	on[opt] = false
	return reply
}

// answerSub answers a subnegotiation: there is only the question for the type of
// the terminal.
func (t *telnetStream) answerSub() []byte {
	const is, send = 0, 1
	if !t.us[optTTYPE] || !bytes.Equal(t.sub, []byte{optTTYPE, send}) {
		return nil
	}
	// In capitals, as RFC 1091 has the names and other clients send them.
	reply := append([]byte{telIAC, telSB, optTTYPE, is}, strings.ToUpper(t.terminal)...)
	return append(reply, telIAC, telSE)
}

// resize returns what tells the other end the size of the terminal, if it wants
// to know.
func (t *telnetStream) resize(cols, rows int) []byte {
	if t.cols == cols && t.rows == rows {
		return nil
	}
	t.cols, t.rows = cols, rows
	if !t.us[optNAWS] {
		return nil
	}
	return t.size()
}

func (t *telnetStream) size() []byte {
	n := []byte{byte(t.cols >> 8), byte(t.cols), byte(t.rows >> 8), byte(t.rows)}
	out := append([]byte{telIAC, telSB, optNAWS}, double(n)...)
	return append(out, telIAC, telSE)
}

func double(p []byte) []byte {
	return bytes.ReplaceAll(p, []byte{telIAC}, []byte{telIAC, telIAC})
}

// lines returns how to send lines of text, which end with CR LF on the way. Those that
// do so here already stay as they are, as in "printf 'HEAD / HTTP/1.0\r\n\r\n'".
func (t *telnetStream) lines(p []byte) []byte {
	out := make([]byte, 0, len(p)+16)
	for _, b := range p {
		if b == '\n' && !t.wasCR {
			out = append(out, '\r')
		}
		out = append(out, b)
		t.wasCR = b == '\r'
	}
	return t.encode(out)
}

// keys returns how to send keys as they are pressed. Return is a CR by itself.
func (t *telnetStream) keys(p []byte) []byte {
	if !t.us[optBinary] {
		p = bytes.ReplaceAll(p, []byte("\r"), []byte("\r\x00"))
	}
	return t.encode(p)
}

func (t *telnetStream) encode(p []byte) []byte {
	if !t.spoken {
		return p
	}
	return double(p)
}
