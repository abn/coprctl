package cli

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/abn/coprctl/internal/cerr"
)

// mcpArgsKey is the tool argument that carries a command's positionals.
const mcpArgsKey = "args"

// mcpHiddenFlags are the flags of single commands that tools do not offer.
var mcpHiddenFlags = map[string][]string{
	"export":   {"output"}, // writes a file, which the read tier does not grant
	"log tail": {"follow"}, // never returns, which blocks the server
}

// mcpDefaultFlags are flags set for a tool call that leaves them out. The server
// handles one call at a time, so waiting for a build has to end.
var mcpDefaultFlags = map[string]map[string]string{
	"build watch": {"timeout": "10m"},
}

// mcpFlags returns the flags a command offers as tool arguments. It leaves out
// --reveal everywhere: secrets must not enter a model's context.
func mcpFlags(l leafCommand) []*pflag.Flag {
	var flags []*pflag.Flag
	global := l.cmd.Root().PersistentFlags()
	add := func(f *pflag.Flag) {
		if f.Hidden || f.Name == "help" || f.Name == "reveal" ||
			global.Lookup(f.Name) == f || slices.Contains(mcpHiddenFlags[l.path], f.Name) {
			return
		}
		flags = append(flags, f)
	}
	l.cmd.InheritedFlags().VisitAll(add)
	l.cmd.NonInheritedFlags().VisitAll(add)
	return flags
}

// mcpInputSchema derives a tool's JSON schema from the command's flags and
// positional arguments.
func mcpInputSchema(l leafCommand) map[string]any {
	props := map[string]any{}
	schema := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
	for _, f := range mcpFlags(l) {
		prop := map[string]any{"description": f.Usage}
		if v, ok := mcpDefaultFlags[l.path][f.Name]; ok {
			prop["default"] = v
		}
		switch f.Value.Type() {
		case "bool":
			prop["type"] = "boolean"
		case "int":
			prop["type"] = "integer"
		case "stringSlice", "stringArray":
			prop["type"] = "array"
			prop["items"] = map[string]any{"type": "string"}
		default:
			prop["type"] = "string"
		}
		props[f.Name] = prop
	}
	if takesArgs(l.cmd) {
		props[mcpArgsKey] = map[string]any{
			"type":        "array",
			"items":       map[string]any{"type": "string"},
			"description": "positional arguments of: coprctl " + strings.TrimSuffix(l.path, l.cmd.Name()) + l.cmd.Use,
		}
		if l.cmd.Args(l.cmd, nil) != nil {
			schema["required"] = []string{mcpArgsKey}
		}
	}
	return schema
}

// takesArgs reports whether a command declares positional arguments and accepts
// at least one.
func takesArgs(c *cobra.Command) bool {
	if c.Args == nil {
		return false
	}
	return c.Args(c, nil) != nil || c.Args(c, []string{"x"}) == nil
}

// mcpArgv turns tool arguments into a command line. Positionals follow a "--",
// so a value can never be read as a flag.
func mcpArgv(l leafCommand, arguments map[string]any) ([]string, error) {
	argv := strings.Fields(l.path)
	known := []string{}
	for _, f := range mcpFlags(l) {
		known = append(known, f.Name)
		value := arguments[f.Name]
		if v, ok := mcpDefaultFlags[l.path][f.Name]; ok && value == nil {
			value = v
		}
		for _, v := range argValues(value) {
			argv = append(argv, fmt.Sprintf("--%s=%s", f.Name, v))
		}
	}
	if takesArgs(l.cmd) {
		known = append(known, mcpArgsKey)
	}
	for name := range arguments {
		if !slices.Contains(known, name) {
			slices.Sort(known)
			return nil, cerr.Usage(fmt.Sprintf("unknown argument %q (available: %s)", name, strings.Join(known, ", ")))
		}
	}
	return append(append(argv, "--"), argValues(arguments[mcpArgsKey])...), nil
}

// argValues flattens a JSON argument into flag or positional values.
func argValues(v any) []string {
	switch val := v.(type) {
	case nil:
		return nil
	case []any:
		values := make([]string, 0, len(val))
		for _, item := range val {
			values = append(values, argValues(item)...)
		}
		return values
	case map[string]any:
		data, _ := json.Marshal(val)
		return []string{string(data)}
	}
	return []string{fmt.Sprint(v)}
}
