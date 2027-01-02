package shell

import (
	"io"
	"regexp"
	"time"
)

// answerTime is how long showPage waits for a terminal that answers nothing.
var answerTime = 3 * time.Second

var (
	// attributes are the answer to ESC [ c, which nearly every terminal gives.
	attributes = regexp.MustCompile(`\x1b\[\?[0-9;]*c`)

	// pageAnswer comes before it, from a terminal that can show pages.
	pageAnswer = regexp.MustCompile(`#MAN (OK|NONE) NAM#(\r\n?|\n)?`)

	// askable is a name that is safe in an escape sequence.
	askable = regexp.MustCompile(`^[\w.+-]+$`)
)

// showPage asks the terminal to show the manual page called name, and reports whether
// it does. out is its screen.
//
// The question is an OSC 7717 sequence, which other terminals ignore, and then one for
// the attributes of the terminal. Once those arrive, no other answer will. What the user
// has typed in the meantime is put back.
func (s *Shell) showPage(out io.Writer, name string) bool {
	term, ok := s.term.(QueryTerminal)
	if !ok || s.mute.Load() || !askable.MatchString(name) {
		return false
	}
	keys, release, err := term.Keys()
	if err != nil {
		return false // someone else has the keyboard
	}
	defer release()
	if _, err := io.WriteString(out, "\x1b]7717;man;"+name+"\a\x1b[c"); err != nil {
		return false
	}

	type input struct {
		data []byte
		err  error
	}
	var typed []byte
	limit := time.After(answerTime)
	for !attributes.Match(typed) {
		got := make(chan input, 1)
		go func() {
			buf := make([]byte, 4096)
			n, err := keys.Read(buf)
			got <- input{buf[:n], err}
		}()
		select {
		case in := <-got:
			typed = append(typed, in.data...)
			if in.err != nil {
				return false
			}
		case <-s.ctx.Done():
			return false
		case <-limit:
			s.mute.Store(true)
			if len(typed) > 0 {
				term.Unread(typed)
			}
			return false // release ends the Read
		}
	}
	shown := false
	if m := pageAnswer.FindSubmatchIndex(typed); m != nil {
		shown = string(typed[m[2]:m[3]]) == "OK"
		typed = append(typed[:m[0]:m[0]], typed[m[1]:]...)
	}
	at := attributes.FindIndex(typed)
	typed = append(typed[:at[0]:at[0]], typed[at[1]:]...)
	if len(typed) > 0 {
		term.Unread(typed)
	}
	return shown
}
