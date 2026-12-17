//go:build ignore

// Report the actual Go payload declarations without maintaining a second type list.
package main

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"log"
	"os"
	"reflect"
	"strconv"
	"strings"
)

func main() {
	file, err := parser.ParseFile(token.NewFileSet(), "internal/protocol/payloads.go", nil, parser.SkipObjectResolution)
	if err != nil {
		log.Fatal(err)
	}
	messages := map[string]map[string]string{}
	ast.Inspect(file, func(node ast.Node) bool {
		spec, ok := node.(*ast.TypeSpec)
		if !ok {
			return true
		}
		st, ok := spec.Type.(*ast.StructType)
		if !ok {
			return false
		}
		fields := map[string]string{}
		for _, field := range st.Fields.List {
			if field.Tag == nil || len(field.Names) != 1 {
				log.Fatalf("%s: expected one named field with a JSON tag", spec.Name)
			}
			tag, err := strconv.Unquote(field.Tag.Value)
			if err != nil {
				log.Fatal(err)
			}
			name, _, _ := strings.Cut(reflect.StructTag(tag).Get("json"), ",")
			if name == "" || fields[name] != "" {
				log.Fatalf("%s: missing or duplicate JSON key on %s", spec.Name, field.Names[0])
			}
			fields[name] = types.ExprString(field.Type)
		}
		messages[spec.Name.Name] = fields
		return false
	})
	if err := json.NewEncoder(os.Stdout).Encode(messages); err != nil {
		log.Fatal(err)
	}
}
