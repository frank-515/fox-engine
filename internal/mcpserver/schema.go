package mcpserver

// JSON Schema helpers. MCP tool inputs are described with JSON Schema; writing
// these by hand once per tool keeps the descriptors readable and diff-friendly.

func objSchema(props map[string]any, required ...string) map[string]any {
	if props == nil {
		props = map[string]any{}
	}
	out := map[string]any{
		"type":                 "object",
		"properties":           props,
		"additionalProperties": false,
	}
	if len(required) > 0 {
		out["required"] = required
	}
	return out
}

func strProp(desc string) map[string]any {
	return map[string]any{"type": "string", "description": desc}
}

// numProp is a number with no default: the caller must supply it. Used for
// coordinates, where 0 is a real position and cannot stand for "missing".
func numProp(desc string) map[string]any {
	return map[string]any{"type": "number", "description": desc}
}

func intProp(desc string, def int) map[string]any {
	return map[string]any{"type": "integer", "description": desc, "default": def}
}

// optBoolProp is a boolean the caller may leave out. No default, because the
// difference between "off" and "not mentioned" is the whole point: the overlay
// switches read as "leave it alone" when absent.
func optBoolProp(desc string) map[string]any {
	return map[string]any{"type": "boolean", "description": desc}
}

func boolProp(desc string, def bool) map[string]any {
	return map[string]any{"type": "boolean", "description": desc, "default": def}
}
