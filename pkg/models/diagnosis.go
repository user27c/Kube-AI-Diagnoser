package models

import "time"

// DiagnosisResult is the structured AI output (or fallback).
type DiagnosisResult struct {
	Severity         string    `json:"severity"`
	Summary          string    `json:"summary"`
	RootCause        string    `json:"root_cause"`
	Evidence         []string  `json:"evidence"`
	RemediationSteps []string  `json:"remediation_steps"`
	Confidence       float64   `json:"confidence"`
	Degraded         bool      `json:"degraded,omitempty"`
	DiagnosedAt      time.Time `json:"diagnosed_at"`
	ProcessingTimeMs int64     `json:"processing_time_ms,omitempty"`
}
