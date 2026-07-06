package watcher

import (
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestAlertFromFailedPodExitCode(t *testing.T) {
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "crash-test",
			Namespace: "default",
			UID:       "uid-1",
		},
		Status: corev1.PodStatus{
			Phase: corev1.PodFailed,
			ContainerStatuses: []corev1.ContainerStatus{
				{
					Name: "crash-test",
					State: corev1.ContainerState{
						Terminated: &corev1.ContainerStateTerminated{
							ExitCode: 1,
							Reason:   "Error",
						},
					},
				},
			},
		},
	}

	alert := AlertFromFailedPod(pod)
	if alert == nil {
		t.Fatal("expected alert for failed pod")
	}
	if alert.PodName != "crash-test" {
		t.Fatalf("pod name = %q", alert.PodName)
	}
	if alert.Reason != "Error" {
		t.Fatalf("reason = %q", alert.Reason)
	}
}

func TestShouldIgnoreSelfPod(t *testing.T) {
	if !ShouldIgnoreSelfPod("kube-system", "kube-ai-diagnoser-77cbfcb986-d5gns") {
		t.Fatal("should ignore diagnoser self pod")
	}
	if ShouldIgnoreSelfPod("default", "kube-ai-diagnoser-x") {
		t.Fatal("should not ignore other namespaces")
	}
}

func TestShouldIgnoreASKInfraReasons(t *testing.T) {
	for _, reason := range []string{
		"MissingClusterDNS",
		"ImageCacheMissed",
		"ImageCacheNotFullMatch",
		"StopCharge",
	} {
		if !ShouldIgnoreEventReason(reason) {
			t.Fatalf("should ignore %q", reason)
		}
	}
}
