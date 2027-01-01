package shell

import (
	"context"
	"testing"
	"time"
)

// What a background job writes arrives, even if the command that gave it its
// streams ends first.
func TestJobOutlivesCommand(t *testing.T) {
	const job = "(sleep 0.05; echo late; echo err >&2) &"
	for _, tc := range []struct{ name, src, want string }{
		{"group", "{ " + job + " } >f 2>&1; wait; cat f", "late\nerr\n"},
		{"two files", "{ " + job + " } >f 2>g; wait; cat g f", "err\nlate\n"},
		{"loop", "for i in 1 2; do " + job + " done >f 2>&1; wait; sort f", "err\nerr\nlate\nlate\n"},
		{"function", "f() { " + job + " }; f >f 2>&1; wait; cat f", "late\nerr\n"},
		{"eval", "eval '" + job + "' >f 2>&1; wait; cat f", "late\nerr\n"},
		{"subshell", "( " + job + " ) >f 2>&1; wait; cat f", "late\nerr\n"},
		{"job in a job", "{ { " + job + " } & } >f 2>&1; wait; sleep 0.2; cat f", "late\nerr\n"},
		{"sh", "sh -c '" + job + "' >f 2>&1; sleep 0.2; cat f", "late\nerr\n"},
		{"pipe", "{ " + job + " } 2>&1 | cat; echo z", "late\nerr\nz\n"},
		{"longer pipe", "{ " + job + " } 2>&1 | cat | tr a-z A-Z; echo z", "LATE\nERR\nz\n"},
		{"substitution", "x=$( " + job + " ); echo $x", "err\nlate\n"},
		{"exec", "{ exec >g; " + job + " } >f 2>&1; wait; cat f g", "err\nlate\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got, _ := timedRun(t, tempDir(t), tc.src); got != tc.want {
				t.Errorf("%s: %q, not %q", tc.src, got, tc.want)
			}
		})
	}
	users.Lock()
	defer users.Unlock()
	if len(users.n) > 0 {
		t.Errorf("%d files or pipes still counted", len(users.n))
	}
}

// A substitution or a pipe does not wait for a job that cannot write to it.
func TestJobWithOtherOutput(t *testing.T) {
	for _, src := range []string{
		"x=$(sleep 60 >/dev/null &)",
		"x=$({ sleep 60; } >/dev/null 2>&1 &) 2>&1",
		"x=$(while sleep 60; do :; done >/dev/null &)",
		"x=$(sleep 60 | cat >/dev/null &)",
		"{ sleep 60 >/dev/null 2>&1 & } 2>&1 | cat",
		"{ sleep 60 >/dev/null & } | cat",
	} {
		start := time.Now()
		sh := New()
		ctx, cancel := context.WithCancel(context.Background())
		sh.SetContext(ctx)
		sh.Run(src, NewIO(nil, nil, nil))
		if d := time.Since(start); d > 5*time.Second {
			t.Errorf("%s: took %v", src, d)
		}
		cancel()
		sh.bgWG.Wait()
	}
}

// An interrupt ends the waiting for a job, and not the job.
func TestInterruptedJobOutput(t *testing.T) {
	for _, src := range []string{"x=$(sleep 60 &)", "{ sleep 60 & } | cat"} {
		sh := New()
		ctx, cancel := context.WithCancel(context.Background())
		sh.SetContext(ctx)
		time.AfterFunc(50*time.Millisecond, func() { sh.Interrupt() })
		start := time.Now()
		status := sh.Run(src, NewIO(nil, nil, nil))
		if d := time.Since(start); status != statusInterrupted || d > 5*time.Second {
			t.Errorf("%s: status %d after %v", src, status, d)
		}
		cancel()
		sh.bgWG.Wait()
	}
}
