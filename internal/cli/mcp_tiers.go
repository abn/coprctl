package cli

import (
	"slices"
	"strings"

	"github.com/spf13/cobra"
)

// MCP tiers, from least to most access. Each tier includes the ones before it.
const (
	tierRead        = "read"
	tierWrite       = "write"
	tierDestructive = "destructive"
	// tierNone keeps a command off the MCP surface.
	tierNone = ""
)

var tierOrder = []string{tierRead, tierWrite, tierDestructive}

// mcpTiers assigns commands to a tier. A command that is not listed is in the
// write tier, so a new command is never exposed as read-only by accident.
var mcpTiers = map[string]string{
	"auth status":                     tierRead,
	"build get":                       tierRead,
	"build list":                      tierRead,
	"build reproduce":                 tierRead,
	"build watch":                     tierRead,
	"chroot list":                     tierRead,
	"compat":                          tierRead,
	"detect":                          tierRead,
	"diff":                            tierRead,
	"doctor":                          tierRead,
	"export":                          tierRead,
	"integration url":                 tierRead,
	"log detective":                   tierRead,
	"log failures":                    tierRead,
	"log tail":                        tierRead,
	"monitor":                         tierRead,
	"package get":                     tierRead,
	"package list":                    tierRead,
	"project chroot get":              tierRead,
	"project chroot list":             tierRead,
	"project get":                     tierRead,
	"project list":                    tierRead,
	"project permission can-build-in": tierRead,
	"project permission list":         tierRead,
	"project search":                  tierRead,
	"rpm list-files":                  tierRead,
	"schema":                          tierRead,
	"skill list":                      tierRead,
	"skill print":                     tierRead,
	"status":                          tierRead,
	"validate":                        tierRead,
	"version":                         tierRead,

	"apply":                     tierDestructive, // --prune disables chroots
	"auth rotate":               tierDestructive,
	"build cancel":              tierDestructive,
	"build delete":              tierDestructive,
	"integration disable":       tierDestructive,
	"integration rotate-secret": tierDestructive,
	"package delete":            tierDestructive,
	"package reset":             tierDestructive,
	"project chroot disable":    tierDestructive,
	"project delete":            tierDestructive,
	"project fork":              tierDestructive,

	// These read the terminal, which carries the protocol, or show local
	// credentials.
	"auth login":    tierNone,
	"config import": tierNone,
	"config set":    tierNone,
	"config show":   tierNone,
	"mcp serve":     tierNone,
	"ui":            tierNone,

	"completion bash":       tierNone,
	"completion fish":       tierNone,
	"completion powershell": tierNone,
	"completion zsh":        tierNone,
}

// commandTier returns the tier of a leaf command path.
func commandTier(path string) string {
	if tier, ok := mcpTiers[path]; ok {
		return tier
	}
	return tierWrite
}

// tierAllows reports whether a server running at tier granted offers a command
// of tier needed.
func tierAllows(granted, needed string) bool {
	return needed != tierNone && slices.Index(tierOrder, needed) <= slices.Index(tierOrder, granted)
}

// leafCommand is a runnable command and its space-separated path below root.
type leafCommand struct {
	path string
	cmd  *cobra.Command
}

func (l leafCommand) toolName() string {
	return "coprctl_" + strings.ReplaceAll(l.path, " ", "_")
}

func leafCommands(root *cobra.Command) []leafCommand {
	var leaves []leafCommand
	WalkLeaves(root, func(path []string, c *cobra.Command) {
		leaves = append(leaves, leafCommand{strings.Join(path, " "), c})
	})
	return leaves
}
