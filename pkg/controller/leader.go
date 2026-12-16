package controller

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	coordination "k8s.io/client-go/kubernetes/typed/coordination/v1"
	"k8s.io/client-go/tools/leaderelection"
	"k8s.io/client-go/tools/leaderelection/resourcelock"
)

// RunLeader runs reconcile only while this process holds the Lease. Losing the
// Lease returns an error so the server can shut down instead of serving with a
// silently stopped controller.
func RunLeader(ctx context.Context, client coordination.CoordinationV1Interface, namespace, name, identity string, reconcile func(context.Context)) error {
	return runLeader(ctx, client, namespace, name, identity, reconcile, 30*time.Second, 20*time.Second, 4*time.Second)
}

func runLeader(ctx context.Context, client coordination.CoordinationV1Interface, namespace, name, identity string, reconcile func(context.Context), leaseDuration, renewDeadline, retryPeriod time.Duration) error {
	if client == nil || namespace == "" || name == "" || identity == "" || reconcile == nil {
		return errors.New("invalid controller leader configuration")
	}
	lock := &acquisitionLock{Interface: &resourcelock.LeaseLock{
		LeaseMeta: metav1.ObjectMeta{Name: name, Namespace: namespace},
		Client:    client,
		LockConfig: resourcelock.ResourceLockConfig{
			Identity: identity,
		},
	}}
	finished := make(chan struct{})
	electionCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	elector, err := leaderelection.NewLeaderElector(leaderelection.LeaderElectionConfig{
		Lock:          lock,
		LeaseDuration: leaseDuration,
		RenewDeadline: renewDeadline,
		RetryPeriod:   retryPeriod,
		Callbacks: leaderelection.LeaderCallbacks{
			OnStartedLeading: func(leaderCtx context.Context) {
				defer close(finished)
				defer cancel()
				reconcile(leaderCtx)
			},
			OnStoppedLeading: func() {},
			OnNewLeader: func(leader string) {
				log.Printf("upload controller: leader is %s", leader)
			},
		},
		Name: name,
	})
	if err != nil {
		return fmt.Errorf("configure controller election: %w", err)
	}
	elector.Run(electionCtx)
	if lock.acquired {
		<-finished
	}
	if ctx.Err() != nil {
		return nil
	}
	return errors.New("upload controller stopped or lost its leader lease")
}

// A successful acquisition guarantees that client-go will start the callback,
// even if cancellation arrives before that goroutine is scheduled.
type acquisitionLock struct {
	resourcelock.Interface
	acquired bool
}

func (l *acquisitionLock) Create(ctx context.Context, record resourcelock.LeaderElectionRecord) error {
	if err := l.Interface.Create(ctx, record); err != nil {
		return err
	}
	l.acquired = true
	return nil
}

func (l *acquisitionLock) Update(ctx context.Context, record resourcelock.LeaderElectionRecord) error {
	if err := l.Interface.Update(ctx, record); err != nil {
		return err
	}
	l.acquired = true
	return nil
}
