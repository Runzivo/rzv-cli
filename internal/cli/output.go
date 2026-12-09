package cli

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
	"text/tabwriter"

	jmespath "github.com/jmespath/go-jmespath"
	"gopkg.in/yaml.v3"
)

// OutputFormat represents a supported CLI output format.
type OutputFormat string

const (
	OutputTable OutputFormat = "table"
	OutputJSON  OutputFormat = "json"
	OutputYAML  OutputFormat = "yaml"
	OutputText  OutputFormat = "text"
	OutputTSV   OutputFormat = "tsv"
)

// TableDef describes tabular data for table, tsv, and text output formats.
type TableDef struct {
	Columns     []string
	WideColumns []string
	Rows        [][]string
	WideRows    [][]string
}

// ParseOutputFormat validates and normalizes an output format string.
func ParseOutputFormat(s string) (OutputFormat, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "table":
		return OutputTable, nil
	case "json":
		return OutputJSON, nil
	case "yaml", "yml":
		return OutputYAML, nil
	case "text":
		return OutputText, nil
	case "tsv":
		return OutputTSV, nil
	default:
		return "", usageError("Invalid --output format %q. Supported: table, json, yaml, text, tsv.", s)
	}
}

// resolveOutputFormat applies AWS CLI precedence:
// 1. Explicit flags (--output/-o or --json)
// 2. Environment variable (RZV_DEFAULT_OUTPUT)
// 3. Profile configuration (DefaultOutput)
// 4. Built-in default (table)
func resolveOutputFormat(a *app, cmd *command, profileDefault string) (OutputFormat, error) {
	if cmd != nil {
		if raw, ok := cmd.options["output"]; ok && raw != "" {
			if cmd.flags["json"] {
				return "", usageError("Use either --output or --json, not both.")
			}
			return ParseOutputFormat(raw)
		}
		if cmd.flags["json"] {
			return OutputJSON, nil
		}
	}
	if a != nil && a.Getenv != nil {
		if env := strings.TrimSpace(a.Getenv("RZV_DEFAULT_OUTPUT")); env != "" {
			return ParseOutputFormat(env)
		}
	}
	if strings.TrimSpace(profileDefault) != "" {
		return ParseOutputFormat(profileDefault)
	}
	return OutputTable, nil
}

// applyQuery evaluates a JMESPath expression against data (marshaled through
// JSON so struct tags and snake_case/camelCase keys behave consistently).
func applyQuery(data any, query string) (any, error) {
	if strings.TrimSpace(query) == "" {
		return data, nil
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return nil, fmt.Errorf("encode data for --query: %w", err)
	}
	var generic any
	if err := json.Unmarshal(raw, &generic); err != nil {
		return nil, fmt.Errorf("decode data for --query: %w", err)
	}
	res, err := jmespath.Search(query, generic)
	if err != nil {
		return nil, usageError("Invalid --query expression: %v", err)
	}
	return res, nil
}

// renderOutput writes data in the requested format. When query is non-empty,
// JMESPath is applied first; for table/tsv/text, if query is set, the queried
// result is rendered directly as JSON/YAML/text/TSV.
func renderOutput(w io.Writer, format OutputFormat, wide bool, query string, data any, table *TableDef) error {
	if strings.TrimSpace(query) != "" {
		queried, err := applyQuery(data, query)
		if err != nil {
			return err
		}
		data = queried
		table = nil
	}

	switch format {
	case OutputJSON:
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(data)
	case OutputYAML:
		enc := yaml.NewEncoder(w)
		enc.SetIndent(2)
		defer enc.Close()
		return enc.Encode(data)
	case OutputTSV:
		if table != nil {
			cols, rows := tableColsAndRows(table, wide)
			cw := csv.NewWriter(w)
			cw.Comma = '\t'
			if len(cols) > 0 {
				if err := cw.Write(cols); err != nil {
					return err
				}
			}
			for _, r := range rows {
				if err := cw.Write(r); err != nil {
					return err
				}
			}
			cw.Flush()
			return cw.Error()
		}
		return renderGenericText(w, data, "\t")
	case OutputText:
		if table != nil {
			_, rows := tableColsAndRows(table, wide)
			for _, r := range rows {
				if _, err := fmt.Fprintln(w, strings.Join(r, "\t")); err != nil {
					return err
				}
			}
			return nil
		}
		return renderGenericText(w, data, "\t")
	case OutputTable:
		if table != nil {
			cols, rows := tableColsAndRows(table, wide)
			tw := tabwriter.NewWriter(w, 0, 2, 2, ' ', 0)
			if len(cols) > 0 {
				if _, err := fmt.Fprintln(tw, strings.Join(cols, "\t")); err != nil {
					return err
				}
			}
			for _, r := range rows {
				if _, err := fmt.Fprintln(tw, strings.Join(r, "\t")); err != nil {
					return err
				}
			}
			return tw.Flush()
		}
		// Fallback for unstructured data without a TableDef: JSON.
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(data)
	default:
		return usageError("Unsupported output format %q.", format)
	}
}

func tableColsAndRows(t *TableDef, wide bool) ([]string, [][]string) {
	if wide && len(t.WideColumns) > 0 && len(t.WideRows) > 0 {
		return t.WideColumns, t.WideRows
	}
	return t.Columns, t.Rows
}

func renderGenericText(w io.Writer, data any, sep string) error {
	switch v := data.(type) {
	case nil:
		return nil
	case string:
		_, err := fmt.Fprintln(w, v)
		return err
	case []any:
		for _, item := range v {
			if err := renderGenericText(w, item, sep); err != nil {
				return err
			}
		}
		return nil
	case map[string]any:
		keys := make([]string, 0, len(v))
		for k := range v {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		parts := make([]string, 0, len(keys))
		for _, k := range keys {
			parts = append(parts, fmt.Sprint(v[k]))
		}
		_, err := fmt.Fprintln(w, strings.Join(parts, sep))
		return err
	default:
		_, err := fmt.Fprintln(w, v)
		return err
	}
}

func noColor(a *app, cmd *command) bool {
	if cmd != nil && cmd.flags["no-color"] {
		return true
	}
	if a != nil && a.Getenv != nil && a.Getenv("NO_COLOR") != "" {
		return true
	}
	return false
}

func (a *app) outputResource(cmd *command, value any, table *TableDef) error {
	profileDefault := ""
	if a.Store != nil {
		if creds, err := a.Store.Read(); err == nil && creds != nil {
			profileDefault = creds.DefaultOutput
		}
	}
	format, err := resolveOutputFormat(a, cmd, profileDefault)
	if err != nil {
		return err
	}
	if cmd != nil && cmd.json() && cmd.options["output"] == "" && cmd.options["query"] == "" {
		writeJSON(a.Stdout, value)
		return nil
	}
	wide := cmd != nil && cmd.flags["wide"]
	query := ""
	if cmd != nil {
		query = cmd.options["query"]
	}
	return renderOutput(a.Stdout, format, wide, query, value, table)
}

func isNonInteractive(a *app, cmd *command) bool {
	if cmd != nil && cmd.flags["non-interactive"] {
		return true
	}
	if a != nil && a.Getenv != nil && a.Getenv("RZV_NON_INTERACTIVE") != "" {
		return true
	}
	if a == nil || a.PromptTerminal == nil {
		return true
	}
	return !a.PromptTerminal()
}
