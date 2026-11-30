// Command gen-supported writes SUPPORTED_ROUTERS.md and routers.json from
// every registered driver's Meta. Run it with `go generate ./...`; CI fails
// when the committed files are out of date.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/kashifkhan0771/lanlord/driver"
	_ "github.com/kashifkhan0771/lanlord/drivers/all" // registers real drivers
	"github.com/kashifkhan0771/lanlord/internal/supported"
)

func main() {
	out := flag.String("out", ".", "repository root to write the files into")
	flag.Parse()

	l := supported.FromDrivers(driver.All())
	js, err := supported.JSON(l)
	if err != nil {
		fail(err)
	}
	files := map[string][]byte{
		"SUPPORTED_ROUTERS.md": supported.Markdown(l),
		"routers.json":         js,
	}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(*out, name), data, 0o644); err != nil { //nolint:gosec // public docs, meant to be readable
			fail(err)
		}
	}
	count := 0
	for _, e := range l.Routers {
		if !e.Example {
			count++
		}
	}
	fmt.Printf("gen-supported: %d router models, plus the demo example\n", count)
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "gen-supported:", err)
	os.Exit(1)
}
