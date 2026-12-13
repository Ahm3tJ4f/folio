package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/ahm3tj4f/folio"
	"github.com/ahm3tj4f/folio/internal/remote"
	"github.com/spf13/cobra"
)

// The versions of the Model Context Protocol that the server speaks, the
// newest first.
var mcpVersions = []string{"2025-06-18", "2025-03-26", "2024-11-05"}

// mcpInstructions tells the agent what the server is for.
const mcpInstructions = `folio shows markdown documents to the user in a viewer in their terminal.
Use show_document to show a long answer, a plan, a report, or any document
that is better read than scrolled past: the user reads it with good
typography, an outline, search, and themes. Give a document the same id
again to update it in place. Use viewer_status to learn what the user is
reading, and the text that they selected, when they ask about "this part".

The user can make folio look the way they like, and you can do it for them.
When they ask for a change to how documents look, such as other colors,
heading marks, bullets, table lines, margins, the space between paragraphs,
or justified text, read get_style, find the keys in style_reference, and
call set_style. Their style is laid over every theme
and saved in their settings, and the viewer shows each change at once. For a
whole new look, save_theme writes a theme of their own.`

// An mcpTool is a tool of the server.
type mcpTool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
	call        func(args map[string]any) (string, error)
}

// mcpCmd returns the command that runs folio as a server of the Model
// Context Protocol.
func mcpCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "mcp",
		Short: "Run folio as an MCP server, so agents can show documents to you",
		Long: `Run folio as a server of the Model Context Protocol on stdin and stdout.
An agent that speaks MCP, such as Claude Code, can then show documents in
the viewer of the terminal, update them, move the view, and read what the
user sees and selects. It can also change how folio looks for the user:
their style over every theme, their theme, and themes of their own.

Add it to Claude Code with:

  claude mcp add folio -- folio mcp

The tools work as the commands of folio do, with the same code. An agent
that can run commands needs only the commands; the server is for agents
that cannot. If the viewer is not open, the server opens it in a new pane.`,
		Args: cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			return serveMCP(os.Stdin, os.Stdout)
		},
	}
}

// str returns the JSON schema of a string argument.
func str(desc string) map[string]any {
	return map[string]any{"type": "string", "description": desc}
}

// boolean returns the JSON schema of a boolean argument.
func boolean(desc string) map[string]any {
	return map[string]any{"type": "boolean", "description": desc}
}

// integer returns the JSON schema of an integer argument.
func integer(desc string) map[string]any {
	return map[string]any{"type": "integer", "description": desc}
}

// object returns the JSON schema of an object with the properties.
func object(required []string, props map[string]any) map[string]any {
	schema := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		schema["required"] = required
	}
	return schema
}

// mcpTools returns the tools of the server.
func mcpTools() []mcpTool {
	section := str(`A heading: its text, its slug ("#usage"), or a path ("Install > macOS").`)

	return append([]mcpTool{
		{
			Name: "show_document",
			Description: "Show a markdown document to the user in the folio viewer in their terminal, without a file. " +
				"A document with the same id is updated in place, and the user stays where they are. " +
				"With append, the markdown is added to the end, to build a long document in parts. " +
				"The id defaults to the slug of the title or of the first heading.",
			InputSchema: object([]string{"markdown"}, map[string]any{
				"markdown":   str("The markdown of the document."),
				"title":      str("The title of the document. The default is its first heading."),
				"id":         str("The ID of the document. Give the same ID to update the document."),
				"append":     boolean("Add the markdown to the end of the document with the ID."),
				"background": boolean("Add the document without taking the view from the document that the user reads."),
				"section":    section,
				"line":       integer("A line of the source to show at the top."),
			}),
			call: func(args map[string]any) (string, error) {
				return mcpSend(remote.Request{
					Cmd: remote.CmdShow, Markdown: argString(args, "markdown"), Title: argString(args, "title"),
					ID: argString(args, "id"), Append: argBool(args, "append"), Background: argBool(args, "background"),
					Section: argString(args, "section"), Line: argInt(args, "line"),
				}, true)
			},
		},
		{
			Name: "viewer_status",
			Description: "Tell which documents the folio viewer has and what the user reads now: the document, " +
				"the lines and the section on the screen, and the text that the user selected with the mouse.",
			InputSchema: object(nil, map[string]any{}),
			call: func(map[string]any) (string, error) {
				return mcpSend(remote.Request{Cmd: remote.CmdStatus}, false)
			},
		},
		{
			Name:        "goto",
			Description: "Scroll the folio viewer to a section or a line of a document.",
			InputSchema: object(nil, map[string]any{
				"section": section,
				"line":    integer("A line of the source."),
				"id":      str("The document to show first. The default is the document that the user reads."),
			}),
			call: func(args map[string]any) (string, error) {
				return mcpSend(remote.Request{
					Cmd: remote.CmdGoto, ID: argString(args, "id"), Section: argString(args, "section"), Line: argInt(args, "line"),
				}, false)
			},
		},
		{
			Name: "set_theme",
			Description: "Change the theme of the folio viewer. Use list_themes to see the themes. " +
				"With save, the theme is also saved in the settings of the user, so it stays.",
			InputSchema: object([]string{"theme"}, map[string]any{
				"theme": str("The ID of a theme, such as tokyo-night."),
				"save":  boolean("Save the theme in the settings of the user."),
			}),
			call: func(args map[string]any) (string, error) {
				name := argString(args, "theme")
				if !argBool(args, "save") {
					return mcpSend(remote.Request{Cmd: remote.CmdTheme, Theme: name}, false)
				}
				_ = addUserThemes()
				if err := setConfig(keyTheme, name); err != nil {
					return "", err
				}
				answer, err := mcpSend(remote.Request{Cmd: remote.CmdTheme, Theme: name}, false)
				if errors.Is(err, remote.ErrNoViewer) {
					return toolJSON(map[string]any{"saved": true, "theme": name})
				}
				return answer, err
			},
		},
		{
			Name:        "list_themes",
			Description: "List the themes of folio, with their appearance (dark or light).",
			InputSchema: object(nil, map[string]any{}),
			call: func(map[string]any) (string, error) {
				_ = addUserThemes() // a theme that save_theme wrote
				var b strings.Builder
				for _, info := range folio.Themes() {
					fmt.Fprintf(&b, "%s (%s): %s\n", info.ID, info.Appearance, info.Name)
				}
				return b.String(), nil
			},
		},
		{
			Name:        "close_document",
			Description: "Take a document out of the folio viewer.",
			InputSchema: object(nil, map[string]any{"id": str("The ID of the document. The default is the document that the user reads.")}),
			call: func(args map[string]any) (string, error) {
				return mcpSend(remote.Request{Cmd: remote.CmdClose, ID: argString(args, "id")}, false)
			},
		},
	}, styleTools()...)
}

// mcpSend sends the request to the viewer, and returns its answer as
// JSON. If launch is set and no viewer is open, it opens one.
func mcpSend(req remote.Request, launch bool) (string, error) {
	resp, err := sendToViewer(req, launch)
	if err != nil {
		return "", err
	}
	data, err := json.MarshalIndent(resp, "", "  ")
	if err != nil {
		return "", fmt.Errorf("unable to write the answer: %w", err)
	}
	return string(data), nil
}

// argString returns the string argument with the key, or "".
func argString(args map[string]any, key string) string {
	s, _ := args[key].(string)
	return s
}

// argBool returns the boolean argument with the key, or false.
func argBool(args map[string]any, key string) bool {
	b, _ := args[key].(bool)
	return b
}

// argInt returns the number argument with the key, or 0.
func argInt(args map[string]any, key string) int {
	n, _ := args[key].(float64)
	return int(n)
}

// An mcpMessage is a message of JSON-RPC 2.0.
type mcpMessage struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *mcpError       `json:"error,omitempty"`
}

// An mcpError is the error of a request of JSON-RPC 2.0.
type mcpError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// serveMCP answers the messages that come in, one JSON object for each
// line, until the input ends.
func serveMCP(in io.Reader, out io.Writer) error {
	tools := mcpTools()
	enc := json.NewEncoder(out)
	enc.SetEscapeHTML(false)
	reader := bufio.NewReaderSize(in, 1<<20)

	for {
		line, err := reader.ReadBytes('\n')
		if len(strings.TrimSpace(string(line))) > 0 {
			if resp := handleMCP(line, tools); resp != nil {
				if encErr := enc.Encode(resp); encErr != nil {
					return fmt.Errorf("unable to answer: %w", encErr)
				}
			}
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("unable to read: %w", err)
		}
	}
}

// handleMCP returns the answer to a message, or nil for a notification.
func handleMCP(line []byte, tools []mcpTool) *mcpMessage {
	var msg mcpMessage
	if err := json.Unmarshal(line, &msg); err != nil {
		return &mcpMessage{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &mcpError{Code: -32700, Message: "parse error: " + err.Error()}}
	}
	if len(msg.ID) == 0 {
		return nil // a notification, such as notifications/initialized
	}
	resp := &mcpMessage{JSONRPC: "2.0", ID: msg.ID}

	switch msg.Method {
	case "initialize":
		var params struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(msg.Params, &params)
		version := mcpVersions[0]
		for _, v := range mcpVersions {
			if v == params.ProtocolVersion {
				version = v
			}
		}
		resp.Result = map[string]any{
			"protocolVersion": version,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "folio", "version": buildVersion()},
			"instructions":    mcpInstructions,
		}
	case "ping":
		resp.Result = map[string]any{}
	case "tools/list":
		resp.Result = map[string]any{"tools": tools}
	case "tools/call":
		resp.Result = callTool(msg.Params, tools)
	default:
		resp.Error = &mcpError{Code: -32601, Message: "method not found: " + msg.Method}
	}
	return resp
}

// callTool runs the tool that the parameters name, and returns its result.
// An error of the tool is a result too, so that the agent can read it.
func callTool(params json.RawMessage, tools []mcpTool) map[string]any {
	var call struct {
		Name      string         `json:"name"`
		Arguments map[string]any `json:"arguments"`
	}
	result := func(text string, isError bool) map[string]any {
		return map[string]any{"content": []map[string]any{{"type": "text", "text": text}}, "isError": isError}
	}
	if err := json.Unmarshal(params, &call); err != nil {
		return result("unable to read the call: "+err.Error(), true)
	}
	for _, tool := range tools {
		if tool.Name != call.Name {
			continue
		}
		text, err := tool.call(call.Arguments)
		if err != nil {
			return result(err.Error(), true)
		}
		return result(text, false)
	}
	return result("unknown tool: "+call.Name, true)
}
