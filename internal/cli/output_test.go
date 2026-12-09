package cli

import (
	"bytes"
	"strings"
	"testing"
)

func TestResolveOutputFormatPrecedence(t *testing.T) {
	a := &app{
		Deps: Deps{
			Getenv: func(k string) string {
				if k == "RZV_DEFAULT_OUTPUT" {
					return "yaml"
				}
				return ""
			},
		},
	}

	// Flag wins over env and profile.
	cmd := &command{options: map[string]string{"output": "tsv"}, flags: map[string]bool{}}
	got, err := resolveOutputFormat(a, cmd, "json")
	if err != nil || got != OutputTSV {
		t.Fatalf("got (%v, %v), want (tsv, nil)", got, err)
	}

	// Env wins over profile.
	cmd = &command{options: map[string]string{}, flags: map[string]bool{}}
	got, err = resolveOutputFormat(a, cmd, "json")
	if err != nil || got != OutputYAML {
		t.Fatalf("got (%v, %v), want (yaml, nil)", got, err)
	}

	// Profile wins over default.
	a.Getenv = func(string) string { return "" }
	got, err = resolveOutputFormat(a, cmd, "text")
	if err != nil || got != OutputText {
		t.Fatalf("got (%v, %v), want (text, nil)", got, err)
	}

	// Default is table.
	got, err = resolveOutputFormat(a, cmd, "")
	if err != nil || got != OutputTable {
		t.Fatalf("got (%v, %v), want (table, nil)", got, err)
	}
}

func TestRenderOutputFormatsAndQuery(t *testing.T) {
	type item struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	data := []item{{ID: "ws_1", Name: "alpha"}, {ID: "ws_2", Name: "beta"}}
	tbl := &TableDef{
		Columns:     []string{"NAME"},
		Rows:        [][]string{{"alpha"}, {"beta"}},
		WideColumns: []string{"ID", "NAME"},
		WideRows:    [][]string{{"ws_1", "alpha"}, {"ws_2", "beta"}},
	}

	// Table default vs wide.
	var buf bytes.Buffer
	if err := renderOutput(&buf, OutputTable, false, "", data, tbl); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), "ws_1") || !strings.Contains(buf.String(), "alpha") {
		t.Fatalf("unexpected table output: %s", buf.String())
	}

	buf.Reset()
	if err := renderOutput(&buf, OutputTable, true, "", data, tbl); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "ws_1") {
		t.Fatalf("expected wide column ws_1, got: %s", buf.String())
	}

	// YAML
	buf.Reset()
	if err := renderOutput(&buf, OutputYAML, false, "", data, tbl); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "name: alpha") {
		t.Fatalf("unexpected yaml output: %s", buf.String())
	}

	// TSV
	buf.Reset()
	if err := renderOutput(&buf, OutputTSV, true, "", data, tbl); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "ws_1\talpha") {
		t.Fatalf("unexpected tsv output: %s", buf.String())
	}

	// JMESPath query
	buf.Reset()
	if err := renderOutput(&buf, OutputJSON, false, "[?name=='beta'].id | [0]", data, tbl); err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(buf.String()) != `"ws_2"` {
		t.Fatalf("unexpected query output: %s", buf.String())
	}
}
