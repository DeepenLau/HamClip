package ui

import (
	"container/list"
	"errors"
	"os"
	"strings"
	"sync"
	"time"

	mygoui "github.com/egoist/mygo/ui"
)

const (
	DefaultBitmapCacheBytes = 40 * 1024 * 1024
	maxBitmapFileBytes      = 32 * 1024 * 1024
	bitmapMissingTTL        = 5 * time.Second
	maxMissingEntries       = 1024
)

var errBitmapTooLarge = errors.New("ui: bitmap file exceeds decode size limit")

type bitmapCacheKey struct {
	path    string
	maxSide int
}

type bitmapCacheEntry struct {
	key    bitmapCacheKey
	bitmap *mygoui.Bitmap
	bytes  int64
}

type bitmapDecodeFunc func(path string, maxSide int) (*mygoui.Bitmap, int64, error)

type BitmapCache struct {
	mu       sync.Mutex
	maxBytes int64
	curBytes int64
	order    *list.List
	entries  map[bitmapCacheKey]*list.Element
	missing  map[bitmapCacheKey]time.Time
	now      func() time.Time
	decode   bitmapDecodeFunc
}

func NewBitmapCache(maxBytes int64) *BitmapCache {
	if maxBytes <= 0 {
		maxBytes = DefaultBitmapCacheBytes
	}
	return newBitmapCacheWithHooks(maxBytes, time.Now, decodeScaledBitmapFile)
}

func newBitmapCacheWithHooks(maxBytes int64, nowFn func() time.Time, decodeFn bitmapDecodeFunc) *BitmapCache {
	if maxBytes <= 0 {
		maxBytes = DefaultBitmapCacheBytes
	}
	if nowFn == nil {
		nowFn = time.Now
	}
	if decodeFn == nil {
		decodeFn = decodeScaledBitmapFile
	}
	return &BitmapCache{
		maxBytes: maxBytes,
		order:    list.New(),
		entries:  make(map[bitmapCacheKey]*list.Element),
		missing:  make(map[bitmapCacheKey]time.Time),
		now:      nowFn,
		decode:   decodeFn,
	}
}

func (c *BitmapCache) Get(path string, maxSide int) *mygoui.Bitmap {
	if c == nil {
		return nil
	}
	cleaned := strings.TrimSpace(path)
	if cleaned == "" {
		return nil
	}
	if maxSide < 0 {
		maxSide = 0
	}
	key := bitmapCacheKey{path: cleaned, maxSide: maxSide}

	c.mu.Lock()
	if elem, ok := c.entries[key]; ok {
		c.order.MoveToFront(elem)
		bmp := elem.Value.(*bitmapCacheEntry).bitmap
		c.mu.Unlock()
		return bmp
	}
	if expiresAt, failed := c.missing[key]; failed {
		if c.now().Before(expiresAt) {
			c.mu.Unlock()
			return nil
		}
		delete(c.missing, key)
	}
	c.mu.Unlock()

	bmp, cost, err := c.decode(cleaned, maxSide)
	if err != nil || bmp == nil {
		c.recordMissing(key)
		return nil
	}
	if cost <= 0 {
		cost = estimateBitmapBytes(bmp)
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	delete(c.missing, key)
	if elem, ok := c.entries[key]; ok {
		c.order.MoveToFront(elem)
		return elem.Value.(*bitmapCacheEntry).bitmap
	}

	if cost > c.maxBytes {
		return bmp
	}

	entry := &bitmapCacheEntry{
		key:    key,
		bitmap: bmp,
		bytes:  cost,
	}
	elem := c.order.PushFront(entry)
	c.entries[key] = elem
	c.curBytes += cost
	c.evictLocked()
	return bmp
}

func (c *BitmapCache) Bytes() int64 {
	if c == nil {
		return 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.curBytes
}

func (c *BitmapCache) Len() int {
	if c == nil {
		return 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.entries)
}

func (c *BitmapCache) Clear() {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.order.Init()
	clear(c.entries)
	clear(c.missing)
	c.curBytes = 0
}

func (c *BitmapCache) recordMissing(key bitmapCacheKey) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.missing) >= maxMissingEntries {
		now := c.now()
		for k, exp := range c.missing {
			if !now.Before(exp) {
				delete(c.missing, k)
			}
		}
		if len(c.missing) >= maxMissingEntries {
			clear(c.missing)
		}
	}
	c.missing[key] = c.now().Add(bitmapMissingTTL)
}

func (c *BitmapCache) evictLocked() {
	for c.curBytes > c.maxBytes && c.order.Len() > 0 {
		tail := c.order.Back()
		if tail == nil {
			break
		}
		c.order.Remove(tail)
		entry := tail.Value.(*bitmapCacheEntry)
		delete(c.entries, entry.key)
		c.curBytes -= entry.bytes
		if c.curBytes < 0 {
			c.curBytes = 0
		}
	}
}

func decodeScaledBitmapFile(path string, maxSide int) (*mygoui.Bitmap, int64, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, 0, err
	}
	if info.IsDir() || info.Size() <= 0 {
		return nil, 0, os.ErrNotExist
	}
	if info.Size() > maxBitmapFileBytes {
		return nil, 0, errBitmapTooLarge
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, 0, err
	}

	var bmp *mygoui.Bitmap
	if maxSide > 0 {
		bmp, err = mygoui.DecodeBitmapScaled(data, maxSide)
	} else {
		bmp, err = mygoui.DecodeBitmap(data)
	}
	if err != nil || bmp == nil {
		return nil, 0, err
	}
	return bmp, estimateBitmapBytes(bmp), nil
}

func estimateBitmapBytes(bmp *mygoui.Bitmap) int64 {
	if bmp == nil {
		return 0
	}
	w, h := bmp.Size()
	if w <= 0 || h <= 0 {
		return 4
	}
	return int64(w) * int64(h) * 4
}
