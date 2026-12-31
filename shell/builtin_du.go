package shell

import (
	"fmt"
	"os"
	"strconv"
	"syscall"
)

func init() {
	reg("du", "show the disk use of directories", biDu)
}

func biDu(s *Shell, sio *IO, args []string) int {
	type duOpts struct {
		Summary bool `getopt:"-s print only the sum for each operand"`
		Human   bool `getopt:"-h print sizes such as 1.5K and 12M"`
		Kilo    bool `getopt:"-k print sizes in units of 1024 bytes (default)"`
	}
	opts := &duOpts{}
	rest, ok := parseFlags("du", opts, args, sio)
	if !ok {
		return 2
	}
	if len(rest) == 0 {
		rest = []string{"."}
	}
	d := &diskUse{
		s:       s,
		out:     &textOut{sio: sio, cmd: "du"},
		summary: opts.Summary,
		human:   opts.Human,
		seen:    map[fileID]bool{},
	}
	for _, name := range rest {
		d.add(name, true)
		if d.stopped() {
			break
		}
	}
	if s.ctx.Err() != nil {
		return statusInterrupted
	}
	return d.out.finish(d.status)
}

// diskUse is one run of du.
type diskUse struct {
	s              *Shell
	out            *textOut
	summary, human bool
	seen           map[fileID]bool // the files with several links
	status         int
}

type fileID struct{ dev, ino uint64 }

// stopped reports that nothing more is to be counted or printed.
func (d *diskUse) stopped() bool {
	return d.out.err != nil || d.s.ctx.Err() != nil
}

// add returns the disk use, in bytes, of name and all below it. It prints that
// of directories, once their contents are done, and of a file that is an
// operand.
func (d *diskUse) add(name string, operand bool) int64 {
	if d.stopped() {
		return 0
	}
	fi, err := os.Lstat(d.s.path(name))
	if err != nil {
		d.failed(name, err)
		return 0
	}
	var size int64
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		// A directory cannot have other names, but macOS counts its entries
		// as links.
		if st.Nlink > 1 && !fi.IsDir() {
			id := fileID{uint64(st.Dev), uint64(st.Ino)}
			if d.seen[id] {
				return 0
			}
			d.seen[id] = true
		}
		size = int64(st.Blocks) * 512 // whatever the block size of the volume
	}
	if fi.IsDir() {
		// What could be read counts even if there was an error.
		ents, err := os.ReadDir(d.s.path(name))
		if err != nil {
			d.failed(name, err)
		}
		for _, e := range ents {
			size += d.add(joinName(name, e.Name()), false)
		}
	}
	if (operand || fi.IsDir() && !d.summary) && !d.stopped() {
		fmt.Fprintf(d.out, "%s\t%s\n", d.format(size), name)
	}
	return size
}

func (d *diskUse) failed(name string, err error) {
	d.status = errf(d.out.sio, "du", "%s: %s", name, pathErr(err))
}

func (d *diskUse) format(size int64) string {
	if d.human {
		return humanSize(size)
	}
	return strconv.FormatInt(divUp(size, 1024), 10)
}

func divUp(n, by int64) int64 {
	if n%by > 0 {
		return n/by + 1
	}
	return n / by
}

// humanSize writes n in the largest unit that leaves it at 1 or more, rounded
// up as du does, with a decimal below 10.
func humanSize(n int64) string {
	if n < 1024 {
		return strconv.FormatInt(n, 10)
	}
	const units = "KMGTP"
	i, unit := 0, int64(1024)
	for i < len(units)-1 && divUp(n, unit) >= 1024 {
		i++
		unit *= 1024
	}
	// Not n*10, which could overflow.
	if tenths := n/unit*10 + divUp(n%unit*10, unit); tenths < 100 {
		return fmt.Sprintf("%d.%d%c", tenths/10, tenths%10, units[i])
	}
	return fmt.Sprintf("%d%c", divUp(n, unit), units[i])
}
