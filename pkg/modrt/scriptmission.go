package modrt

import (
	"strconv"
	"strings"

	"go.starlark.net/syntax"
)

// ScriptNamesMission checks explicit mission operands without executing the script.
func ScriptNamesMission(file string, src []byte, number int) (bool, error) {
	tree, err := fileOptions.Parse(file, src, 0)
	if err != nil {
		return false, err
	}
	matches := func(key, value syntax.Expr) bool {
		lit, ok := value.(*syntax.Literal)
		if !ok || lit.Value != int64(number) && lit.Value != strconv.Itoa(number) {
			return false
		}
		var name string
		switch k := key.(type) {
		case *syntax.Ident:
			name = k.Name
		case *syntax.DotExpr:
			name = k.Name.Name
		case *syntax.Literal:
			name, _ = k.Value.(string)
		}
		switch strings.ToLower(name) {
		case "mission", "world_map_mission", "autogetmission":
			return true
		}
		return false
	}
	found := false
	syntax.Walk(tree, func(node syntax.Node) bool {
		if found {
			return false
		}
		switch v := node.(type) {
		case *syntax.AssignStmt:
			found = matches(v.LHS, v.RHS)
		case *syntax.DictEntry:
			found = matches(v.Key, v.Value)
		case *syntax.BinaryExpr:
			switch v.Op {
			case syntax.EQ, syntax.EQL, syntax.NEQ:
				found = matches(v.X, v.Y) || matches(v.Y, v.X)
			}
		case *syntax.CallExpr:
			if len(v.Args) == 1 {
				found = matches(v.Fn, v.Args[0])
			}
		}
		return !found
	})
	return found, nil
}
