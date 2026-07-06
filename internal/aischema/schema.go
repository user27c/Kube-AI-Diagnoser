package aischema

// DiagnosisSchemaJSON is the JSON Schema for structured LLM output.
const DiagnosisSchemaJSON = `{
  "type": "object",
  "properties": {
    "severity": {"type": "string", "enum": ["critical", "warning", "info"]},
    "summary": {"type": "string"},
    "root_cause": {"type": "string"},
    "evidence": {"type": "array", "items": {"type": "string"}},
    "remediation_steps": {"type": "array", "items": {"type": "string"}},
    "confidence": {"type": "number", "minimum": 0, "maximum": 1}
  },
  "required": ["severity", "summary", "root_cause", "evidence", "remediation_steps", "confidence"],
  "additionalProperties": false
}`
