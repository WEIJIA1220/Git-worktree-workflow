package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestPublishedSchemaEnvelopeAndVersion(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "schemas", "output-v1.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Required    []string                   `json:"required"`
		Properties  map[string]json.RawMessage `json:"properties"`
		Definitions map[string]json.RawMessage `json:"$defs"`
	}
	if err = json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"schema_version", "command", "operation_id", "status", "data", "errors", "diagnostics"} {
		if !slices.Contains(schema.Required, field) {
			t.Fatal("Schema lost public required field", field)
		}
	}
	var version map[string]string
	if err = json.Unmarshal(schema.Properties["schema_version"], &version); err != nil || version["const"] != "1" {
		t.Fatal("public version drift", version, err)
	}
	var out bytes.Buffer
	if emit(&out, Envelope{Command: "list", Status: "OK", Data: map[string]any{"worktrees": []any{}}}) != 0 {
		t.Fatal(out.String())
	}
	var fields map[string]any
	if err = json.Unmarshal(out.Bytes(), &fields); err != nil {
		t.Fatal(err)
	}
	for _, field := range schema.Required {
		if _, ok := fields[field]; !ok {
			t.Fatal("output missing schema field", field)
		}
	}
	for _, definition := range []string{"worktree", "worktrees", "verification", "operation", "finish_operation", "files", "error"} {
		if _, ok := schema.Definitions[definition]; !ok {
			t.Fatal("missing command data schema", definition)
		}
	}
}

func TestPublishedConflictSchema(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "schemas", "output-v1.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Definitions map[string]json.RawMessage `json:"$defs"`
	}
	if err = json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	var finish struct {
		Properties struct {
			State struct {
				Enum []string `json:"enum"`
			} `json:"state"`
		} `json:"properties"`
		AllOf []struct {
			If struct {
				Properties map[string]map[string]string `json:"properties"`
			} `json:"if"`
			Then struct {
				Properties map[string]map[string]any `json:"properties"`
			} `json:"then"`
		} `json:"allOf"`
	}
	if err = json.Unmarshal(schema.Definitions["finish_operation"], &finish); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(finish.Properties.State.Enum, "CONFLICT") {
		t.Fatal("published finish state does not allow confirmed conflicts")
	}
	for _, rule := range finish.AllOf {
		if rule.If.Properties["state"]["const"] != "CONFLICT" {
			continue
		}
		p := rule.Then.Properties
		if p["merge_outcome"]["const"] != "CONFLICT" || p["cleanup_outcome"]["const"] != "NOT_ATTEMPTED" ||
			p["target_after"]["type"] != "null" || p["post_merge_status"]["type"] != "null" || p["cleanup_operation_id"]["type"] != "null" {
			t.Fatalf("published conflict evidence drift: %v", p)
		}
		return
	}
	t.Fatal("published finish schema has no rule for conflict evidence")
}
