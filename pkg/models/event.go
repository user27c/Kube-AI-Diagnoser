package models

import "time"

// AlertEvent is the normalized internal representation of a K8s warning event.
type AlertEvent struct {
	Fingerprint  string
	Namespace    string
	PodName      string
	Reason       string
	Message      string
	Severity     string
	FirstSeen    time.Time
	InvolvedKind string
	EventUID     string
}
