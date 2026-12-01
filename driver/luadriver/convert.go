package luadriver

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"

	lua "github.com/yuin/gopher-lua"
)

// Values cross between Go and Lua as JSON: Go to JSON to Lua tables, and Lua
// tables to JSON to Go structs. The driver types already carry JSON tags, so
// a script uses the same field names as the API (mac, hostname, ...).
//
// A Lua table whose keys are exactly 1..n is a JSON array, any other table
// is an object with string keys, and an empty table is null.

// toLua converts a Go value to Lua. A []byte becomes a Lua string, since Lua
// strings hold any bytes.
func toLua(L *lua.LState, v any) (lua.LValue, error) {
	if b, ok := v.([]byte); ok {
		return lua.LString(b), nil
	}
	if v == nil {
		return lua.LNil, nil
	}
	data, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var plain any
	if err := json.Unmarshal(data, &plain); err != nil {
		return nil, err
	}
	return plainToLua(L, plain), nil
}

func plainToLua(L *lua.LState, v any) lua.LValue {
	switch v := v.(type) {
	case nil:
		return lua.LNil
	case bool:
		return lua.LBool(v)
	case float64:
		return lua.LNumber(v)
	case string:
		return lua.LString(v)
	case []any:
		t := L.CreateTable(len(v), 0)
		for _, e := range v {
			t.Append(plainToLua(L, e))
		}
		return t
	case map[string]any:
		t := L.CreateTable(0, len(v))
		for k, e := range v {
			t.RawSetString(k, plainToLua(L, e))
		}
		return t
	}
	panic(fmt.Sprintf("luadriver: unexpected JSON value %T", v))
}

// fromLua converts a Lua value into out, a pointer. Fields out does not
// have are refused, so a typo like "hostName" fails loudly instead of
// silently dropping data. A *[]byte takes a Lua string as it is.
func fromLua(v lua.LValue, out any) error {
	if b, ok := out.(*[]byte); ok {
		s, ok := v.(lua.LString)
		if !ok && v != lua.LNil {
			return fmt.Errorf("a %s, want a string", v.Type())
		}
		*b = []byte(s)
		return nil
	}
	plain, err := luaToPlain(v, 0)
	if err != nil {
		return err
	}
	data, err := json.Marshal(plain)
	if err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(out); err != nil {
		return fmt.Errorf("a value that does not fit: %w", err)
	}
	return nil
}

// maxDepth stops a table that contains itself.
const maxDepth = 32

func luaToPlain(v lua.LValue, depth int) (any, error) {
	if depth > maxDepth {
		return nil, errors.New("a table nested too deep (or containing itself)")
	}
	switch v := v.(type) {
	case *lua.LNilType:
		return nil, nil
	case lua.LBool:
		return bool(v), nil
	case lua.LNumber:
		f := float64(v)
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return nil, errors.New("a number that is NaN or infinite")
		}
		return f, nil
	case lua.LString:
		return string(v), nil
	case *lua.LTable:
		return tableToPlain(v, depth)
	}
	return nil, fmt.Errorf("a %s, which has no JSON form", v.Type())
}

func tableToPlain(t *lua.LTable, depth int) (any, error) {
	n := t.MaxN()
	count := 0
	t.ForEach(func(lua.LValue, lua.LValue) { count++ })
	if count == 0 {
		return nil, nil
	}
	if n == count {
		out := make([]any, n)
		for i := 1; i <= n; i++ {
			e, err := luaToPlain(t.RawGetInt(i), depth+1)
			if err != nil {
				return nil, err
			}
			out[i-1] = e
		}
		return out, nil
	}
	out := make(map[string]any, count)
	var bad error
	keys := make([]string, 0, count)
	t.ForEach(func(k, _ lua.LValue) {
		ks, ok := k.(lua.LString)
		if !ok {
			bad = fmt.Errorf("a table mixing a list with other keys (key %s)", k)
			return
		}
		keys = append(keys, string(ks))
	})
	if bad != nil {
		return nil, bad
	}
	sort.Strings(keys)
	for _, k := range keys {
		e, err := luaToPlain(t.RawGetString(k), depth+1)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", k, err)
		}
		out[k] = e
	}
	return out, nil
}
