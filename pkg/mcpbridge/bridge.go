// Package mcpbridge forwards remote MCP tools and uploads local import files.
package mcpbridge

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	servermcp "github.com/Yu-Jack/sim-gui/pkg/server/mcp"
	"github.com/Yu-Jack/sim-gui/pkg/server/service"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

// Run connects to a sim-gui server and serves its tools over stdio.
func Run(ctx context.Context, rawURL string, insecure bool) error {
	server, session, err := connect(ctx, rawURL, insecure)
	if err != nil {
		return err
	}
	defer session.Close()
	return server.Run(ctx, &sdkmcp.StdioTransport{})
}

func connect(ctx context.Context, rawURL string, insecure bool) (*sdkmcp.Server, *sdkmcp.ClientSession, error) {
	base, err := url.Parse(rawURL)
	if err != nil || base == nil || (base.Scheme != "http" && base.Scheme != "https") || base.Host == "" ||
		base.User != nil || base.RawQuery != "" || base.Fragment != "" {
		return nil, nil, fmt.Errorf("server URL must be an HTTP(S) base URL without credentials, query, or fragment")
	}
	base.Path = strings.TrimRight(base.Path, "/")
	base.RawPath = ""
	transport := http.DefaultTransport.(*http.Transport).Clone()
	if insecure {
		transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} // Explicit opt-in for internal test certificates.
	}
	client := &http.Client{Transport: transport, CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	mcpURL := *base
	mcpURL.Path += "/mcp"
	remote := sdkmcp.NewClient(&sdkmcp.Implementation{Name: "sim-gui-bridge", Version: "1"}, nil)
	session, err := remote.Connect(ctx, &sdkmcp.StreamableClientTransport{
		Endpoint: mcpURL.String(), HTTPClient: client, DisableStandaloneSSE: true,
	}, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("connect remote MCP: %w", err)
	}
	server := sdkmcp.NewServer(&sdkmcp.Implementation{Name: "sim-gui-bridge", Version: "1"}, nil)
	cursor := ""
	for {
		list, err := session.ListTools(ctx, &sdkmcp.ListToolsParams{Cursor: cursor})
		if err != nil {
			session.Close()
			return nil, nil, fmt.Errorf("list remote MCP tools: %w", err)
		}
		for _, remoteTool := range list.Tools {
			tool := *remoteTool
			if tool.Name == "sim_import_bundles" {
				tool.Description = "[Setup, writes] Upload local client file or directory paths to the remote sim-gui server and import them. Supports split bundles, automatic grouping, chronological ordering, workspace naming, and simulator startup."
				server.AddTool(&tool, func(ctx context.Context, req *sdkmcp.CallToolRequest) (*sdkmcp.CallToolResult, error) {
					var in service.ImportBundlesRequest
					if err := json.Unmarshal(req.Params.Arguments, &in); err != nil {
						return toolError(fmt.Errorf("invalid import arguments: %w", err)), nil
					}
					result, err := upload(ctx, client, base, in)
					if err != nil {
						return toolError(err), nil
					}
					return &sdkmcp.CallToolResult{Content: []sdkmcp.Content{&sdkmcp.TextContent{Text: servermcp.FormatImportResult(result)}}}, nil
				})
				continue
			}
			server.AddTool(&tool, func(ctx context.Context, req *sdkmcp.CallToolRequest) (*sdkmcp.CallToolResult, error) {
				result, err := session.CallTool(ctx, &sdkmcp.CallToolParams{
					Name: req.Params.Name, Arguments: req.Params.Arguments,
					InputResponses: req.Params.InputResponses, RequestState: req.Params.RequestState,
				})
				if err != nil {
					return toolError(fmt.Errorf("remote MCP call failed: %w", err)), nil
				}
				return result, nil
			})
		}
		if list.NextCursor == "" {
			break
		}
		cursor = list.NextCursor
	}
	return server, session, nil
}

func toolError(err error) *sdkmcp.CallToolResult {
	return &sdkmcp.CallToolResult{IsError: true, Content: []sdkmcp.Content{&sdkmcp.TextContent{Text: err.Error()}}}
}
