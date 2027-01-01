//go:build !darwin

package shell

import "io/fs"

func dataless(fs.FileInfo) bool { return false }
