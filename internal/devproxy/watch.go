package devproxy

import (
	"context"
	"os"
	"time"
)

// Watch reports on the returned channel each time the file at path changes
// (modification time or size) and then stays unchanged for one more poll,
// so a half-written binary is never started.
func Watch(ctx context.Context, path string, interval time.Duration) <-chan struct{} {
	changed := make(chan struct{}, 1)
	go func() {
		last := stamp(path)
		var seen fileStamp // a new stamp waiting to settle
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
			now := stamp(path)
			switch {
			case now == last || !now.ok:
				seen = fileStamp{}
			case now != seen:
				seen = now // changed: wait one poll for it to settle
			default:
				last, seen = now, fileStamp{}
				select {
				case changed <- struct{}{}:
				default: // a restart is already queued
				}
			}
		}
	}()
	return changed
}

type fileStamp struct {
	ok      bool
	modTime time.Time
	size    int64
}

func stamp(path string) fileStamp {
	fi, err := os.Stat(path)
	if err != nil {
		return fileStamp{}
	}
	return fileStamp{ok: true, modTime: fi.ModTime(), size: fi.Size()}
}
