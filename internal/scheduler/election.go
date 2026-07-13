package scheduler

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"go.etcd.io/etcd/api/v3/mvccpb"
	clientv3 "go.etcd.io/etcd/client/v3"
	"go.uber.org/zap"
)

// LeaderElection handles leader election using etcd lease
type LeaderElection struct {
	etcd        *clientv3.Client
	leaseID     clientv3.LeaseID
	campaignKey string
	nodeID      string
	isLeader    atomic.Bool
	stopCh      chan struct{}
	stopped     chan struct{}
	logger      *zap.Logger
	mu          sync.RWMutex
}

// NewLeaderElection creates a new leader election instance
func NewLeaderElection(etcd *clientv3.Client, campaignKey, nodeID string, logger *zap.Logger) *LeaderElection {
	return &LeaderElection{
		etcd:        etcd,
		campaignKey: campaignKey,
		nodeID:      nodeID,
		stopCh:      make(chan struct{}),
		stopped:     make(chan struct{}),
		logger:      logger,
	}
}

// Campaign attempts to acquire leadership
func (le *LeaderElection) Campaign(ctx context.Context) error {
	le.mu.Lock()
	defer le.mu.Unlock()

	if le.isLeader.Load() {
		return nil
	}

	// Create a lease with TTL of 10 seconds
	grantResp, err := le.etcd.Grant(ctx, 10)
	if err != nil {
		return err
	}
	le.leaseID = grantResp.ID

	// Try to acquire the leader lock using a transaction
	// If the key doesn't exist or has our value, we can acquire
	txnResp, err := le.etcd.Txn(ctx).If(
		clientv3.Compare(clientv3.Value(le.campaignKey), "=", ""),
	).Then(
		clientv3.OpPut(le.campaignKey, le.nodeID, clientv3.WithLease(le.leaseID)),
	).Else(
		clientv3.OpGet(le.campaignKey),
	).Commit()

	if err != nil {
		return err
	}

	if txnResp.Succeeded {
		le.isLeader.Store(true)
		le.logger.Info("acquired leadership", zap.String("key", le.campaignKey), zap.String("node_id", le.nodeID))
		go le.keepAlive(ctx)
		return nil
	}

	// Check if we're already the leader (re-election case)
	resp := txnResp.Responses[0].GetResponseRange()
	if len(resp.Kvs) > 0 && string(resp.Kvs[0].Value) == le.nodeID {
		le.isLeader.Store(true)
		go le.keepAlive(ctx)
		return nil
	}

	return ErrNotLeader
}

// keepAlive continuously renews the lease to maintain leadership
func (le *LeaderElection) keepAlive(ctx context.Context) {
	defer close(le.stopped)

	keepAliveCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	ch, err := le.etcd.KeepAlive(keepAliveCtx, le.leaseID)
	if err != nil {
		le.isLeader.Store(false)
		le.logger.Error("keepAlive failed", zap.Error(err))
		return
	}

	le.logger.Debug("keepAlive started", zap.Int64("lease_id", int64(le.leaseID)))

	for {
		select {
		case <-le.stopCh:
			le.etcd.Revoke(context.Background(), le.leaseID)
			le.isLeader.Store(false)
			le.logger.Info("leadership revoked gracefully")
			return

		case <-ctx.Done():
			le.isLeader.Store(false)
			le.logger.Info("leadership lost due to context cancellation")
			return

		case resp, ok := <-ch:
			if !ok {
				le.isLeader.Store(false)
				le.logger.Warn("leadership lost - lease expired, triggering re-election")
				go le.retryCampaign()
				return
			}
			le.logger.Debug("lease renewed", zap.Int64("ttl", resp.TTL))
		}
	}
}

// retryCampaign attempts to re-acquire leadership after losing it
func (le *LeaderElection) retryCampaign() {
	backoff := time.Second
	maxBackoff := 30 * time.Second

	for {
		select {
		case <-le.stopCh:
			return
		default:
		}

		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		err := le.Campaign(ctx)
		cancel()

		if err == nil {
			le.logger.Info("re-acquired leadership")
			return
		}

		le.logger.Warn("failed to re-acquire leadership, retrying",
			zap.Error(err),
			zap.Duration("backoff", backoff))

		time.Sleep(backoff)
		backoff *= 2
		if backoff > maxBackoff {
			backoff = maxBackoff
		}
	}
}

// Watch monitors leadership changes
func (le *LeaderElection) Watch(ctx context.Context) {
	rch := le.etcd.Watch(ctx, le.campaignKey, clientv3.WithPrevKV())

	for {
		select {
		case <-ctx.Done():
			le.logger.Info("leader watch cancelled")
			return

		case <-le.stopCh:
			return

		case resp := <-rch:
			if resp.Err() != nil {
				le.logger.Error("watch error", zap.Error(resp.Err()))
				continue
			}

			for _, ev := range resp.Events {
				switch ev.Type {
				case mvccpb.DELETE:
					le.logger.Warn("leader key deleted")
					if le.isLeader.Load() {
						le.isLeader.Store(false)
						le.logger.Info("detected loss of leadership")
						go le.retryCampaign()
					}

				case mvccpb.PUT:
					prevValue := ""
					if ev.PrevKv != nil {
						prevValue = string(ev.PrevKv.Value)
					}
					newValue := string(ev.Kv.Value)
					le.logger.Info("leader key updated",
						zap.String("prev_leader", prevValue),
						zap.String("new_leader", newValue))

					if newValue == le.nodeID && !le.isLeader.Load() {
						le.isLeader.Store(true)
						le.logger.Info("became leader via key update")
						go le.keepAlive(context.Background())
					}
				}
			}
		}
	}
}

// IsLeader returns whether this node is currently the leader
func (le *LeaderElection) IsLeader() bool {
	return le.isLeader.Load()
}

// Resign voluntarily gives up leadership
func (le *LeaderElection) Resign(ctx context.Context) error {
	close(le.stopCh)

	select {
	case <-le.stopped:
	case <-ctx.Done():
		return ctx.Err()
	}

	_, err := le.etcd.Delete(ctx, le.campaignKey)
	if err != nil {
		le.logger.Error("failed to delete leader key", zap.Error(err))
		return err
	}

	le.isLeader.Store(false)
	le.logger.Info("resigned leadership")
	return nil
}

// Stop stops the leader election process
func (le *LeaderElection) Stop() {
	close(le.stopCh)
}

// Errors
var (
	ErrNotLeader = &LeaderError{Message: "not the leader"}
)

// LeaderError represents an error in leader election
type LeaderError struct {
	Message string
}

func (e *LeaderError) Error() string {
	return e.Message
}
