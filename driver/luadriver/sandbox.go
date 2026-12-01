package luadriver

import (
	"errors"
	"fmt"
	"log/slog"
	"strings"

	lua "github.com/yuin/gopher-lua"

	"github.com/kashifkhan0771/lanlord/driver"
)

// maxString caps strings a script builds with string.rep and the size of
// one HTTP answer. The largest router page seen so far is about 100 KB.
const maxString = 4 << 20

// removed are base functions a driver has no use for. They load other code
// or reach outside the script. The io, os, package, debug and coroutine
// libraries are never opened.
var removed = []string{
	"dofile", "loadfile", "load", "loadstring", "require", "module",
	"getfenv", "setfenv", "newproxy", "_printregs", "collectgarbage",
}

// newState returns a Lua state with only the safe parts of the standard
// library and Lanlord's own modules.
func newState(r *Router) *lua.LState {
	L := lua.NewState(lua.Options{SkipOpenLibs: true})
	for _, lib := range []struct {
		name string
		open lua.LGFunction
	}{
		{lua.BaseLibName, lua.OpenBase},
		{lua.TabLibName, lua.OpenTable},
		{lua.StringLibName, lua.OpenString},
		{lua.MathLibName, lua.OpenMath},
	} {
		L.Push(L.NewFunction(lib.open))
		L.Push(lua.LString(lib.name))
		L.Call(1, 0)
	}
	for _, name := range removed {
		L.SetGlobal(name, lua.LNil)
	}
	str := L.GetGlobal("string").(*lua.LTable)
	str.RawSetString("rep", L.NewFunction(strRep))
	str.RawSetString("dump", lua.LNil)
	L.SetGlobal("print", L.NewFunction(r.logDebug))
	installAPI(L, r)
	return L
}

// strRep is string.rep with a size limit, so a script cannot run the
// process out of memory with one call.
func strRep(L *lua.LState) int {
	s := L.CheckString(1)
	n := max(L.CheckInt(2), 0)
	if len(s) > 0 && n > maxString/len(s) {
		L.RaiseError("string.rep: result larger than %d bytes", maxString)
	}
	L.Push(lua.LString(strings.Repeat(s, n)))
	return 1
}

func (r *Router) logDebug(L *lua.LState) int {
	parts := make([]string, L.GetTop())
	for i := range parts {
		parts[i] = L.Get(i + 1).String()
	}
	// The default logger redacts secrets, see internal/redact.
	slog.Debug("driver script", "driver", r.name, "msg", strings.Join(parts, " "))
	return 0
}

// errorCodes are the codes a script passes to fail(code, message).
var errorCodes = map[string]error{
	"bad_login":     driver.ErrBadLogin,
	"not_logged_in": driver.ErrNotLoggedIn,
	"unsupported":   driver.ErrUnsupported,
	"list_full":     driver.ErrListFull,
}

// fail raises an error the Go side turns back into a driver error, so the
// core can tell "wrong password" from "router unreachable".
func fail(L *lua.LState) int {
	code := L.CheckString(1)
	if _, ok := errorCodes[code]; !ok {
		L.RaiseError("fail: unknown code %q", code)
	}
	t := L.NewTable()
	t.RawSetString("code", lua.LString(code))
	t.RawSetString("message", lua.LString(L.OptString(2, "")))
	L.Error(t, 0)
	return 0
}

// scriptError turns a Lua error into a Go error.
func scriptError(err error) error {
	var ae *lua.ApiError
	if !errors.As(err, &ae) {
		return err
	}
	if t, ok := ae.Object.(*lua.LTable); ok {
		if sentinel, ok := errorCodes[t.RawGetString("code").String()]; ok {
			if msg := t.RawGetString("message").String(); msg != "" {
				return fmt.Errorf("%w: %s", sentinel, msg)
			}
			return sentinel
		}
	}
	return errors.New(ae.Object.String())
}
