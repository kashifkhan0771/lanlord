// Package all imports every real router driver so each one registers itself.
// Commands import this package once. Drivers are Lua files in
// drivers/scripts, which registers all of them, so a new driver needs no
// change here.
//
// The fake driver is not listed: it is for demo mode and tests only, and
// must never be matched against a real router.
package all

//go:generate go run ../../tools/gen-supported -out ../..

import (
	// Registers every Lua driver in drivers/scripts.
	_ "github.com/kashifkhan0771/lanlord/drivers/scripts"
)
