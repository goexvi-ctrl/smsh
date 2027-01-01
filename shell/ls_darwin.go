package shell

import (
	"io/fs"
	"syscall"
)

// sfDataless is SF_DATALESS of sys/stat.h.
const sfDataless = 0x40000000

// dataless reports whether what info is about has its contents elsewhere: a
// file or directory of iCloud Drive, or the like, that is not downloaded. To ask
// does not download it.
func dataless(info fs.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && st.Flags&sfDataless != 0
}
