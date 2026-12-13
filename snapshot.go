package cedra

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
)

// Sync explicitly refreshes local source files. A failed source retains its previous snapshot.
func (c *Client) Sync(ctx context.Context) error {
	c.syncMu.Lock()
	defer c.syncMu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.MkdirAll(c.dir, 0o755); err != nil {
		return fmt.Errorf("create snapshot directory: %w", err)
	}
	var failures []error
	for _, source := range sourceOrder {
		if err := ctx.Err(); err != nil {
			failures = append(failures, err)
			break
		}
		if err := c.syncSource(ctx, source); err != nil {
			failures = append(failures, fmt.Errorf("sync %s: %w", source, err))
		}
	}
	return errors.Join(failures...)
}

func (c *Client) syncSource(ctx context.Context, source Source) error {
	desc := sources[source]
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, desc.url, nil)
	if err != nil {
		return err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("HTTP status %d", resp.StatusCode)
	}
	const maxSnapshotBytes = 128 << 20 // The current iplist JSON is about 48 MB.
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxSnapshotBytes+1))
	if err != nil {
		return fmt.Errorf("download snapshot: %w", err)
	}
	if len(data) > maxSnapshotBytes {
		return fmt.Errorf("snapshot exceeds %d bytes", maxSnapshotBytes)
	}
	decoded, err := desc.decode(data)
	if err != nil {
		return fmt.Errorf("decode snapshot: %w", err)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := replaceFile(filepath.Join(c.dir, desc.filename), data); err != nil {
		return fmt.Errorf("store snapshot: %w", err)
	}
	c.snapshots[source] = decoded
	return nil
}

func replaceFile(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".cedra-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	_, writeErr := tmp.Write(data)
	if err := errors.Join(writeErr, tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func (c *Client) loadSnapshot(source Source) (*snapshot, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if cached := c.snapshots[source]; cached != nil {
		return cached, nil
	}
	desc := sources[source]
	data, err := os.ReadFile(filepath.Join(c.dir, desc.filename))
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("%w: %s (%s)", ErrSnapshotMissing, source, desc.filename)
	}
	if err != nil {
		return nil, fmt.Errorf("read %s snapshot: %w", source, err)
	}
	decoded, err := desc.decode(data)
	if err != nil {
		return nil, fmt.Errorf("decode %s snapshot: %w", source, err)
	}
	c.snapshots[source] = decoded
	return decoded, nil
}
