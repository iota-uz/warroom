package debate

import (
	"context"
	"encoding/json"
	"fmt"
)

// Tool is a typed interface for debate tools (warroom_search, calculate, etc.).
type Tool interface {
	// Schema returns the tool's definition for the LLM.
	Schema() ToolSchema
	// Execute runs the tool with the given arguments.
	Execute(ctx context.Context, tctx ToolContext, args json.RawMessage) (string, error)
}

// ToolContext provides contextual information for tool execution.
type ToolContext struct {
	Round       int
	SourceModel string
	State       *State
}

// ToolRegistry manages the available tools for debate rounds.
type ToolRegistry struct {
	tools map[string]Tool
}

// NewToolRegistry creates an empty ToolRegistry.
func NewToolRegistry() *ToolRegistry {
	return &ToolRegistry{tools: make(map[string]Tool)}
}

// Register adds a tool to the registry.
func (r *ToolRegistry) Register(t Tool) {
	r.tools[t.Schema().Name] = t
}

// Schemas returns all tool schemas.
func (r *ToolRegistry) Schemas() []ToolSchema {
	schemas := make([]ToolSchema, 0, len(r.tools))
	for _, t := range r.tools {
		schemas = append(schemas, t.Schema())
	}
	return schemas
}

// SchemasExcept returns all tool schemas except the named ones.
func (r *ToolRegistry) SchemasExcept(exclude ...string) []ToolSchema {
	excSet := make(map[string]bool, len(exclude))
	for _, name := range exclude {
		excSet[name] = true
	}
	schemas := make([]ToolSchema, 0, len(r.tools))
	for name, t := range r.tools {
		if !excSet[name] {
			schemas = append(schemas, t.Schema())
		}
	}
	return schemas
}

// Execute runs a tool by name with the given arguments.
func (r *ToolRegistry) Execute(ctx context.Context, tctx ToolContext, name string, args json.RawMessage) (string, error) {
	t, ok := r.tools[name]
	if !ok {
		return "", fmt.Errorf("unknown tool: %s", name)
	}
	return t.Execute(ctx, tctx, args)
}

// Has returns true if a tool with the given name is registered.
func (r *ToolRegistry) Has(name string) bool {
	_, ok := r.tools[name]
	return ok
}
