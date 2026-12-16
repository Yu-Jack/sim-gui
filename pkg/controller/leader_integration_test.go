package controller

import (
	"context"
	"os"
	"testing"
	"time"

	coordinationv1 "k8s.io/api/coordination/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"
)

func TestKubernetesLeaderHandoff(t *testing.T) {
	kubeconfig := os.Getenv("SIM_GUI_CONTROLLER_TEST_KUBECONFIG")
	if kubeconfig == "" {
		t.Skip("set SIM_GUI_CONTROLLER_TEST_KUBECONFIG to run against Kubernetes")
	}
	rules := &clientcmd.ClientConfigLoadingRules{ExplicitPath: kubeconfig}
	config := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(rules, &clientcmd.ConfigOverrides{})
	namespace, _, err := config.Namespace()
	if err != nil {
		t.Fatal(err)
	}
	restConfig, err := config.ClientConfig()
	if err != nil {
		t.Fatal(err)
	}
	client, err := kubernetes.NewForConfig(restConfig)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	leases := client.CoordinationV1().Leases(namespace)
	lease, err := leases.Create(ctx, &coordinationv1.Lease{
		ObjectMeta: metav1.ObjectMeta{GenerateName: "sim-gui-controller-test-"},
	}, metav1.CreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cleanupCancel()
		if err := leases.Delete(cleanupCtx, lease.Name, metav1.DeleteOptions{
			Preconditions: &metav1.Preconditions{UID: &lease.UID},
		}); err != nil {
			t.Errorf("delete test lease: %v", err)
		}
	})
	start := func(identity string) (context.CancelFunc, <-chan struct{}, <-chan error) {
		runCtx, stop := context.WithCancel(ctx)
		started := make(chan struct{})
		result := make(chan error, 1)
		go func() {
			result <- runLeader(runCtx, client.CoordinationV1(), namespace, lease.Name, identity, func(leaderCtx context.Context) {
				close(started)
				<-leaderCtx.Done()
			}, 3*time.Second, 2*time.Second, 300*time.Millisecond)
		}()
		return stop, started, result
	}
	stopFirst, firstStarted, firstResult := start("test-leader-1")
	defer stopFirst()
	select {
	case <-firstStarted:
	case <-ctx.Done():
		t.Fatal("first leader did not acquire the lease")
	}
	stopSecond, secondStarted, secondResult := start("test-leader-2")
	defer stopSecond()
	select {
	case <-secondStarted:
		t.Fatal("follower started before leader stopped")
	case <-time.After(time.Second):
	}
	stopFirst()
	if err := <-firstResult; err != nil {
		t.Fatal(err)
	}
	select {
	case <-secondStarted:
	case <-ctx.Done():
		t.Fatal("second leader did not acquire the lease")
	}
	stopSecond()
	if err := <-secondResult; err != nil {
		t.Fatal(err)
	}
}
