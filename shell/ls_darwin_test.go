package shell

import (
	"io/fs"
	"os"
	"syscall"
	"testing"
)

type infoWithFlags struct {
	fs.FileInfo
	flags uint32
}

func (i infoWithFlags) Sys() any { return &syscall.Stat_t{Flags: i.flags} }

func TestDataless(t *testing.T) {
	info, err := os.Lstat(tempDir(t))
	if err != nil {
		t.Fatal(err)
	}
	if dataless(info) {
		t.Error("a new directory is not on this computer")
	}
	// 0x20 is UF_COMPRESSED, which such files often have as well.
	for flags, want := range map[uint32]bool{0: false, 0x20: false, sfDataless: true, sfDataless | 0x20: true} {
		if got := dataless(infoWithFlags{info, flags}); got != want {
			t.Errorf("flags %#x: %v", flags, got)
		}
	}
}
