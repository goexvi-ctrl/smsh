package shell

import (
	"context"
	"math"
	"strings"
	"unicode"
	"unicode/utf8"
)

// diffText is a text split into lines, which keep their newlines. So the last
// line of a file differs from the same one with a newline after it.
type diffText struct {
	data   string
	starts []int32 // of each line, and then the length of data
}

// diffMax is the longest text that diffText can hold, in bytes.
const diffMax = 1 << 30

func newDiffText(data string) *diffText {
	n := strings.Count(data, "\n")
	t := &diffText{data, make([]int32, 0, n+2)}
	for at := 0; at < len(data); {
		t.starts = append(t.starts, int32(at))
		end := strings.IndexByte(data[at:], '\n')
		if end < 0 {
			break
		}
		at += end + 1
	}
	t.starts = append(t.starts, int32(len(data)))
	return t
}

func (t *diffText) len() int { return len(t.starts) - 1 }

func (t *diffText) line(i int) string { return t.data[t.starts[i]:t.starts[i+1]] }

// diffFold says which differences between lines do not count.
type diffFold struct{ letters, space bool }

// key returns what is left of line without them: two lines are taken for the
// same if their keys are. A missing newline at the end is white space too.
func (f diffFold) key(line string) string {
	if !f.letters && !f.space {
		return line
	}
	b := make([]byte, 0, len(line))
	for i := 0; i < len(line); {
		c := line[i]
		if c < utf8.RuneSelf {
			i++
			switch {
			case f.space && (c == ' ' || '\t' <= c && c <= '\r'):
			case f.letters && 'A' <= c && c <= 'Z':
				b = append(b, c+'a'-'A')
			default:
				b = append(b, c)
			}
			continue
		}
		r, n := utf8.DecodeRuneInString(line[i:])
		if f.letters && (r != utf8.RuneError || n > 1) {
			b = utf8.AppendRune(b, unicode.ToLower(r))
		} else {
			b = append(b, line[i:i+n]...) // bytes that are not UTF-8 stay different
		}
		i += n
	}
	return string(b)
}

func (f diffFold) same(x, y string) bool {
	return x == y || (f.letters || f.space) && f.key(x) == f.key(y)
}

// A diffEdit is a place where two texts differ: the lines from a0 up to a1 of
// the first have become the lines from b0 up to b1 of the second.
type diffEdit struct{ a0, a1, b0, b1 int }

// diffLines returns the edits that make a into b, in order, with lines that
// are the same between any two. They are as few lines as possible unless the
// texts are large and very different. It returns the error of ctx if that ends
// before.
func diffLines(ctx context.Context, a, b *diffText, fold diffFold) ([]diffEdit, error) {
	d := &differ{ctx: ctx, a: a, b: b, fold: fold}
	return d.run()
}

func (d *differ) run() ([]diffEdit, error) {
	ctx, a, b, fold := d.ctx, d.a, d.b, d.fold
	// Most often only a small part in the middle has to be looked at.
	start, aEnd, bEnd := 0, a.len(), b.len()
	for start < aEnd && start < bEnd && fold.same(a.line(start), b.line(start)) {
		if start++; d.stopped(start) {
			return nil, ctx.Err()
		}
	}
	for start < aEnd && start < bEnd && fold.same(a.line(aEnd-1), b.line(bEnd-1)) {
		aEnd--
		bEnd--
		if d.stopped(aEnd) {
			return nil, ctx.Err()
		}
	}
	if start == aEnd && start == bEnd {
		return nil, nil
	}
	d.aGone = make([]bool, a.len())
	d.bNew = make([]bool, b.len())
	if !d.number(start, aEnd, bEnd) || !d.compare(0, len(d.x), 0, len(d.y)) {
		return nil, ctx.Err()
	}
	edits := d.slide(d.edits(start, aEnd, bEnd))
	return edits, ctx.Err()
}

// A differ compares two texts. The work is done on numbers that stand for the
// lines: x and y have those of a and b that are in both.
type differ struct {
	ctx  context.Context
	a, b *diffText
	fold diffFold

	x, y         []int32
	xLine, yLine []int32 // which line of a or b it is
	aGone, bNew  []bool  // the result: lines that are in one text only

	limit    int     // how many steps split goes for the best answer
	fwd, rev []int32 // see split
}

// stopped reports whether the command was interrupted. It is for loops over
// lines, and looks only now and then; i is the line.
func (d *differ) stopped(i int) bool { return i&0xfff == 0 && d.ctx.Err() != nil }

// number fills in x and y from the lines between start and the ends. A line
// that is not in the other text at all has changed, whatever becomes of the
// rest, so it is marked here. That makes short work of unrelated texts.
func (d *differ) number(start, aEnd, bEnd int) bool {
	ids := make(map[string]int32)
	all := make([]int32, 0, aEnd-start)
	for i := start; i < aEnd; i++ {
		key := d.fold.key(d.a.line(i))
		id, ok := ids[key]
		if !ok {
			id = int32(len(ids))
			ids[key] = id
		}
		all = append(all, id)
		if d.stopped(i) {
			return false
		}
	}
	inB := make([]bool, len(ids))
	for i := start; i < bEnd; i++ {
		if id, ok := ids[d.fold.key(d.b.line(i))]; ok {
			inB[id] = true
			d.y = append(d.y, id)
			d.yLine = append(d.yLine, int32(i))
		} else {
			d.bNew[i] = true
		}
		if d.stopped(i) {
			return false
		}
	}
	for i, id := range all {
		if inB[id] {
			d.x = append(d.x, id)
			d.xLine = append(d.xLine, int32(start+i))
		} else {
			d.aGone[start+i] = true
		}
	}
	if d.limit == 0 {
		// The time split takes grows with the square of the steps. This many
		// keep the total close to proportional to the size of the texts.
		d.limit = max(1024, int(math.Sqrt(float64(len(d.x)+len(d.y)))))
	}
	return true
}

// compare marks the lines that differ between x[x0:x1] and y[y0:y1]. It
// returns false if it was interrupted. This is the algorithm of E. W. Myers,
// "An O(ND) Difference Algorithm and Its Variations" (1986), in the form that
// needs space only for the texts: find a point in the middle of a shortest way
// from one to the other, and do the same before and after it.
func (d *differ) compare(x0, x1, y0, y1 int) bool {
	for {
		for x0 < x1 && y0 < y1 && d.x[x0] == d.y[y0] {
			x0++
			y0++
		}
		for x0 < x1 && y0 < y1 && d.x[x1-1] == d.y[y1-1] {
			x1--
			y1--
		}
		if x0 == x1 || y0 == y1 {
			for _, line := range d.xLine[x0:x1] {
				d.aGone[line] = true
			}
			for _, line := range d.yLine[y0:y1] {
				d.bNew[line] = true
			}
			return true
		}
		dx, dy, ok := d.split(d.x[x0:x1], d.y[y0:y1])
		if !ok {
			return false
		}
		// Going on here with the larger part, and into a new call only with
		// the smaller, keeps the stack small.
		x, y := x0+dx, y0+dy
		if dx+dy < x1-x+y1-y {
			ok = d.compare(x0, x, y0, y)
			x0, y0 = x, y
		} else {
			ok = d.compare(x, x1, y, y1)
			x1, y1 = x, y
		}
		if !ok {
			return false
		}
	}
}

// split returns how many lines of x and of y to compare with each other before
// the rest, neither none nor all of them. Both have lines, and neither the
// first nor the last ones are the same. ok is false after an interrupt.
//
// Think of a grid in which a step to the right drops a line of x, a step down
// adds one of y, and a step along a diagonal, which costs nothing, keeps a line
// that is in both. Diagonal k has the points with k = i-j, where i counts lines
// of x and j those of y. After n steps from the top left, fwd has for each
// diagonal the furthest i that can be reached. rev has the same for the way
// back from the bottom right, with diagonals counted from the one there. Where
// the two meet is the middle of a shortest way.
func (d *differ) split(x, y []int32) (dx, dy int, ok bool) {
	if d.fwd == nil {
		d.fwd = make([]int32, 2*d.limit+3)
		d.rev = make([]int32, 2*d.limit+3)
	}
	mid := d.limit + 1 // the index of diagonal 0
	fwd, rev := d.fwd, d.rev
	lx, ly := len(x), len(y)
	last := lx - ly // the diagonal of the bottom right
	odd := last&1 != 0
	fwd[mid+1], rev[mid-1] = 0, int32(lx)
	for n := 0; ; n++ {
		if d.ctx.Err() != nil {
			return 0, 0, false
		}
		// Diagonals that have left the grid are finished: their last value
		// is the point at the edge, and stays.
		for k := -n + 2*max(0, n-ly); k <= n-2*max(0, n-lx); k += 2 {
			i := int(fwd[mid+k+1])
			if k != -n && (k == n || int(fwd[mid+k-1]) >= i) {
				i = int(fwd[mid+k-1]) + 1
			}
			i = min(i, lx, ly+k) // not over the edge
			for i < lx && i-k < ly && x[i] == y[i-k] {
				i++
			}
			fwd[mid+k] = int32(i)
			if r := k - last; odd && -n < r && r < n && i >= int(rev[mid+r]) {
				return i, i - k, true
			}
		}
		for r := -n + 2*max(0, n-lx); r <= n-2*max(0, n-ly); r += 2 {
			k := r + last
			i := int(rev[mid+r-1])
			if r != n && (r == -n || int(rev[mid+r+1]) <= i) {
				i = int(rev[mid+r+1]) - 1
			}
			i = max(i, max(0, k)) // not over the edge
			for i > 0 && i-k > 0 && x[i-1] == y[i-k-1] {
				i--
			}
			rev[mid+r] = int32(i)
			if !odd && -n <= k && k <= n && i <= int(fwd[mid+k]) {
				return i, i - k, true
			}
		}
		if n == d.limit {
			dx, dy = d.furthest(lx, ly)
			return dx, dy, true
		}
	}
}

// furthest gives up on the middle after d.limit steps of split, and returns the
// point that got furthest from its corner. The result is still right, but may
// not be the shortest.
func (d *differ) furthest(lx, ly int) (dx, dy int) {
	n, mid, last := d.limit, d.limit+1, lx-ly
	best := 0
	for k := -n + 2*max(0, n-ly); k <= n-2*max(0, n-lx); k += 2 {
		i := int(d.fwd[mid+k])
		if i+i-k > best {
			best, dx, dy = i+i-k, i, i-k
		}
	}
	for r := -n + 2*max(0, n-lx); r <= n-2*max(0, n-ly); r += 2 {
		i, k := int(d.rev[mid+r]), r+last
		if lx+ly-(i+i-k) > best {
			best, dx, dy = lx+ly-(i+i-k), i, i-k
		}
	}
	return dx, dy
}

// edits collects the lines that were marked. All others between start and the
// ends are the same in both texts, one after another.
func (d *differ) edits(start, aEnd, bEnd int) []diffEdit {
	var edits []diffEdit
	for i, j := start, start; i < aEnd || j < bEnd; i, j = i+1, j+1 {
		e := diffEdit{a0: i, b0: j}
		for i < aEnd && d.aGone[i] {
			i++
		}
		for j < bEnd && d.bNew[j] {
			j++
		}
		if e.a1, e.b1 = i, j; i > e.a0 || j > e.b0 {
			edits = append(edits, e)
		}
	}
	return edits
}

// slide moves edits to where they read best. In "a b a b" for "a b" it could
// be either pair that is new, or the "b a" in the middle. An edit joins one
// next to it if it can, and otherwise goes down as far as possible. That puts
// a new function after the blank line behind the one before it. Other
// implementations do the same.
func (d *differ) slide(edits []diffEdit) []diffEdit {
	out := edits[:0]
	for i, e := range edits {
		if d.ctx.Err() != nil {
			return nil
		}
		for len(out) > 0 {
			before := out[len(out)-1]
			gap := e.a0 - before.a1
			if d.room(e, -1, gap) < gap {
				break
			}
			e.a0, e.b0 = before.a0, before.b0
			e.a1 -= gap
			e.b1 -= gap
			out = out[:len(out)-1]
		}
		gap := d.a.len() - e.a1
		if i+1 < len(edits) {
			gap = edits[i+1].a0 - e.a1
		}
		n := d.room(e, 1, gap)
		e = diffEdit{e.a0 + n, e.a1 + n, e.b0 + n, e.b1 + n}
		if i+1 < len(edits) && n == gap {
			edits[i+1].a0, edits[i+1].b0 = e.a0, e.b0
			continue
		}
		out = append(out, e)
	}
	return out
}

// room returns how many lines e can move, up to most: down if dir is 1, and up
// if it is -1. Only lines that were deleted, or added, can, not both at once:
// the line that such a block leaves has to be the same as the one it takes in.
func (d *differ) room(e diffEdit, dir, most int) int {
	t, start, end := d.a, e.a0, e.a1
	if start == end {
		t, start, end = d.b, e.b0, e.b1
	} else if e.b0 != e.b1 {
		return 0
	}
	if dir < 0 {
		start, end = start-1, end-1
	}
	n := 0
	for n < most && !d.stopped(n) && d.fold.same(t.line(start+n*dir), t.line(end+n*dir)) {
		n++
	}
	return n
}
