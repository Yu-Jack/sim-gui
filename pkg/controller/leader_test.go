package controller

import (
	"context"
	"errors"
	"testing"
	"time"

	coordinationv1 "k8s.io/api/coordination/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	clienttesting "k8s.io/client-go/testing"
)

func TestLeaderStopsReconcileOnCancellation(t *testing.T) {
	client := fake.NewSimpleClientset()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	started := make(chan struct{})
	stopped := make(chan struct{})
	result := make(chan error, 1)
	go func() {
		result <- RunLeader(ctx, client.CoordinationV1(), "default", "example", "pod-1", func(ctx context.Context) {
			close(started)
			<-ctx.Done()
			close(stopped)
		})
	}()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("leader did not start")
	}
	cancel()
	select {
	case err := <-result:
		if err != nil {
			t.Fatal(err)
		}
		select {
		case <-stopped:
		default:
			t.Fatal("leader returned before reconcile stopped")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("leader did not stop")
	}
}

func TestFollowerDoesNotReconcile(t *testing.T) {
	holder := "pod-1"
	duration := int32(30)
	now := metav1.NowMicro()
	client := fake.NewSimpleClientset(&coordinationv1.Lease{
		ObjectMeta: metav1.ObjectMeta{Name: "example", Namespace: "default"},
		Spec: coordinationv1.LeaseSpec{
			HolderIdentity: &holder, LeaseDurationSeconds: &duration, RenewTime: &now,
		},
	})
	checked := make(chan struct{}, 1)
	client.PrependReactor("get", "leases", func(clienttesting.Action) (bool, runtime.Object, error) {
		select {
		case checked <- struct{}{}:
		default:
		}
		return false, nil, nil
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	started := make(chan struct{}, 1)
	result := make(chan error, 1)
	go func() {
		result <- RunLeader(ctx, client.CoordinationV1(), "default", "example", "pod-2", func(context.Context) {
			started <- struct{}{}
		})
	}()
	select {
	case <-checked:
	case <-time.After(5 * time.Second):
		t.Fatal("follower did not check the lease")
	}
	cancel()
	select {
	case err := <-result:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("follower did not stop")
	}
	select {
	case <-started:
		t.Fatal("follower ran reconcile")
	default:
	}
}

func TestLeaderReturnsErrorIfReconcileStops(t *testing.T) {
	client := fake.NewSimpleClientset()
	result := make(chan error, 1)
	go func() {
		result <- RunLeader(context.Background(), client.CoordinationV1(), "default", "example", "pod-1", func(context.Context) {})
	}()
	select {
	case err := <-result:
		if err == nil {
			t.Fatal("expected an error when the controller stops")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("leader did not stop after reconcile returned")
	}
}

func TestLeaderStopsOnLeaseRenewalFailure(t *testing.T) {
	client := fake.NewSimpleClientset()
	client.PrependReactor("update", "leases", func(clienttesting.Action) (bool, runtime.Object, error) {
		return true, nil, errors.New("lease update unavailable")
	})
	stopped := make(chan struct{})
	result := make(chan error, 1)
	go func() {
		result <- runLeader(context.Background(), client.CoordinationV1(), "default", "example", "pod-1", func(ctx context.Context) {
			<-ctx.Done()
			close(stopped)
		}, 600*time.Millisecond, 400*time.Millisecond, 50*time.Millisecond)
	}()
	select {
	case err := <-result:
		if err == nil {
			t.Fatal("expected an error after losing the lease")
		}
		select {
		case <-stopped:
		default:
			t.Fatal("reconcile was not stopped")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("leader did not stop after lease renewal failed")
	}
}
