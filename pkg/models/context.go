package models

import "time"

// ContainerStatus holds extracted container state for diagnosis.
type ContainerStatus struct {
	Name                  string `json:"name"`
	State                 string `json:"state,omitempty"`
	LastTerminationReason string `json:"last_termination_reason,omitempty"`
	ExitCode              int32  `json:"exit_code,omitempty"`
	RestartCount          int32  `json:"restart_count,omitempty"`
	CPURequest            string `json:"cpu_request,omitempty"`
	CPULimit              string `json:"cpu_limit,omitempty"`
	MemoryRequest         string `json:"memory_request,omitempty"`
	MemoryLimit           string `json:"memory_limit,omitempty"`
}

// PodConditionSummary holds pod condition info.
type PodConditionSummary struct {
	Type    string `json:"type"`
	Status  string `json:"status"`
	Reason  string `json:"reason,omitempty"`
	Message string `json:"message,omitempty"`
}

// MetricSample is a single Prometheus sample point.
type MetricSample struct {
	Timestamp int64   `json:"ts"`
	Value     float64 `json:"value"`
}

// MetricSeries holds a named metric time series.
type MetricSeries struct {
	Name    string         `json:"name"`
	Samples []MetricSample `json:"samples"`
}

// HarvestedContext is the aggregated fault context sent to AI.
type HarvestedContext struct {
	Namespace   string                `json:"namespace"`
	PodName     string                `json:"pod_name"`
	Phase       string                `json:"phase,omitempty"`
	Reason      string                `json:"reason,omitempty"`
	Message     string                `json:"message,omitempty"`
	Containers  []ContainerStatus     `json:"containers,omitempty"`
	Conditions  []PodConditionSummary `json:"conditions,omitempty"`
	FilteredLog string                `json:"filtered_log,omitempty"`
	Metrics     []MetricSeries        `json:"metrics,omitempty"`
	EventReason string                `json:"event_reason,omitempty"`
	EventMsg    string                `json:"event_message,omitempty"`
	HarvestedAt time.Time             `json:"harvested_at"`
}
