// Package scripts holds the router drivers written in Lua, one file per
// router family, and registers each one. Adding a router means adding a
// .lua file here; see docs/writing-a-driver.md.
package scripts

import (
	"embed"
	"io/fs"

	"github.com/kashifkhan0771/lanlord/driver/luadriver"
)

//go:embed *.lua
var files embed.FS

func init() {
	names, err := fs.Glob(files, "*.lua")
	if err != nil {
		panic(err)
	}
	for _, name := range names {
		src, err := files.ReadFile(name)
		if err != nil {
			panic(err)
		}
		luadriver.Register(name, string(src))
	}
}
