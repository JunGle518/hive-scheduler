package etcd

import (
	"context"
	"fmt"
	"time"

	"go.etcd.io/etcd/client/v3"
)

type Client struct {
	cli *clientv3.Client
}

func NewClient(endpoints []string) (*Client, error) {
	cli, err := clientv3.New(clientv3.Config{
		Endpoints:            endpoints,
		DialTimeout:          5 * time.Second,
		DialKeepAliveTimeout: 5 * time.Second,
		Username:             "root",
		Password:             "",
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create etcd client: %w", err)
	}

	return &Client{cli: cli}, nil
}

func (c *Client) Put(ctx context.Context, key, value string, opts ...clientv3.OpOption) (*clientv3.PutResponse, error) {
	return c.cli.Put(ctx, key, value, opts...)
}

func (c *Client) Get(ctx context.Context, key string, opts ...clientv3.OpOption) (*clientv3.GetResponse, error) {
	return c.cli.Get(ctx, key, opts...)
}

func (c *Client) Delete(ctx context.Context, key string, opts ...clientv3.OpOption) (*clientv3.DeleteResponse, error) {
	return c.cli.Delete(ctx, key, opts...)
}

func (c *Client) Watch(ctx context.Context, key string, opts ...clientv3.OpOption) clientv3.WatchChan {
	return c.cli.Watch(ctx, key, opts...)
}

func (c *Client) Close() error {
	return c.cli.Close()
}

func (c *Client) Client() *clientv3.Client {
	return c.cli
}

// HealthCheck implements health.Checker. It issues a short Status request
// against the etcd cluster and returns the first non-nil error.
func (c *Client) HealthCheck(ctx context.Context) error {
	if c.cli == nil {
		return fmt.Errorf("etcd client not initialised")
	}
	// Status is cheap (single round-trip with a 1s server-side deadline).
	// We also bound it by ctx so a hung cluster cannot block readiness.
	// In etcd client v3 Status lives on the Maintenance client, not on the
	// KV client — calling c.cli.Status would not compile.
	statusCtx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	_, err := c.cli.Status(statusCtx, c.cli.Endpoints()[0])
	return err
}
