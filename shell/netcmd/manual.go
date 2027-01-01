package netcmd

import (
	"embed"
	"io/fs"
	"sync"

	"github.com/goexvi-ctrl/smsh/shell"
)

//go:embed man
var ownPages embed.FS

// registerPages tells the command man about the pages of this package, once, so
// that they do not go before those a host has registered since.
var registerPages = sync.OnceFunc(func() {
	pages, err := fs.Sub(ownPages, "man")
	if err != nil {
		panic(err)
	}
	shell.RegisterManual(pages)
})
