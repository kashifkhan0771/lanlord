// Package all imports every real router driver so each one registers itself.
// Commands import this package once. A new driver adds one blank import here.
//
// The fake driver is not listed: it is for demo mode and tests only, and
// must never be matched against a real router.
package all

//go:generate go run ../../tools/gen-supported -out ../..

import _ "github.com/kashifkhan0771/lanlord/drivers/zte"
