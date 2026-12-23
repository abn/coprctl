package cli

import (
	"bytes"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/abn/coprctl/internal/cerr"
	"github.com/abn/coprctl/internal/mcp"
)

// mcpRegistry exposes the leaf commands a tier allows as MCP tools.
type mcpRegistry struct {
	app  *App
	tier string
}

// Tools lists the tools of the registry's tier.
func (m *mcpRegistry) Tools() []mcp.Tool {
	var tools []mcp.Tool
	for _, l := range leafCommands(Root(m.app)) {
		tier := commandTier(l.path)
		if !tierAllows(m.tier, tier) {
			continue
		}
		tools = append(tools, mcp.Tool{
			Name:        l.toolName(),
			Description: l.cmd.Short,
			InputSchema: mcpInputSchema(l),
			Tier:        tier,
		})
	}
	return tools
}

// Call runs the command behind a tool and returns what it printed. Warnings are
// a block of their own, so the output still parses. It runs the real command
// line so the MCP surface cannot drift from the CLI.
func (m *mcpRegistry) Call(toolName string, arguments map[string]any) ([]string, error) {
	l, err := m.find(toolName)
	if err != nil {
		return nil, err
	}
	argv, err := mcpArgv(l, arguments)
	if err != nil {
		return nil, err
	}
	var out, warnings bytes.Buffer
	root := l.cmd.Root()
	root.SetIn(strings.NewReader(""))
	root.SetOut(&out)
	root.SetErr(&warnings)
	root.SetArgs(argv)
	err = root.Execute()
	var blocks []string
	for _, b := range []*bytes.Buffer{&out, &warnings} {
		if b.Len() > 0 {
			blocks = append(blocks, b.String())
		}
	}
	return blocks, err
}

// find resolves a tool name to its command. A client can call a tool that was
// never listed, so the tier is checked here as well.
func (m *mcpRegistry) find(toolName string) (leafCommand, error) {
	for _, l := range leafCommands(Root(m.app)) {
		if l.toolName() != toolName {
			continue
		}
		tier := commandTier(l.path)
		if tierAllows(m.tier, tier) {
			return l, nil
		}
		if tier == tierNone {
			return leafCommand{}, cerr.New("tool_unavailable", cerr.ExitPermission,
				fmt.Sprintf("'coprctl %s' is not available over MCP; run it in a terminal", l.path))
		}
		return leafCommand{}, cerr.New("tool_not_allowed", cerr.ExitPermission,
			fmt.Sprintf("%s needs 'coprctl mcp serve --allow-%s'", toolName, tier))
	}
	return leafCommand{}, cerr.Usage(fmt.Sprintf("unknown tool %q", toolName))
}

func newMCPServeCmd(app *App) *cobra.Command {
	var allowWrite, allowDestructive bool
	cmd := &cobra.Command{
		Use:   "serve",
		Short: "Serve the command surface as MCP tools over stdio",
		RunE: func(cmd *cobra.Command, args []string) error {
			tier := tierRead
			if allowDestructive {
				tier = tierDestructive
			} else if allowWrite {
				tier = tierWrite
			}
			reg := &mcpRegistry{app: app, tier: tier}
			srv := &mcp.Server{In: os.Stdin, Out: os.Stdout, Reg: reg, Call: reg.Call}
			return srv.Serve()
		},
	}
	cmd.Flags().BoolVar(&allowWrite, "allow-write", false, "enable write-tier tools")
	cmd.Flags().BoolVar(&allowDestructive, "allow-destructive", false, "enable write-tier and destructive-tier tools")
	return cmd
}

func newMCPCmd(app *App) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "mcp",
		Short: "Model Context Protocol server",
	}
	cmd.AddCommand(newMCPServeCmd(app))
	return cmd
}
