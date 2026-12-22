package images

import (
	"container/list"
	"sync"
	"time"
)

const (
	defaultCacheMaxBytes = 64 << 20 // 64 MiB in-memory LRU cache for hot proxied images.
	defaultCacheMaxItem  = 4 << 20  // Skip caching individual images larger than 4 MiB.
	defaultCacheTTL      = 24 * time.Hour
)

type cachedImage struct {
	key         string
	body        []byte
	contentType string
	etag        string
	expiresAt   time.Time
}

type imageCache struct {
	mu       sync.Mutex
	maxBytes int
	curBytes int
	entries  map[string]*list.Element
	order    *list.List
}

func newImageCache(maxBytes int) *imageCache {
	if maxBytes <= 0 {
		maxBytes = defaultCacheMaxBytes
	}
	return &imageCache{
		maxBytes: maxBytes,
		entries:  make(map[string]*list.Element),
		order:    list.New(),
	}
}

func (c *imageCache) get(key string) (*cachedImage, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	elem, ok := c.entries[key]
	if !ok {
		return nil, false
	}
	entry := elem.Value.(*cachedImage)
	if time.Now().After(entry.expiresAt) {
		c.removeElement(elem)
		return nil, false
	}
	c.order.MoveToFront(elem)
	return entry, true
}

func (c *imageCache) set(key string, body []byte, contentType, etag string) {
	if len(body) == 0 || len(body) > defaultCacheMaxItem {
		return
	}

	copied := make([]byte, len(body))
	copy(copied, body)

	c.mu.Lock()
	defer c.mu.Unlock()

	if existing, ok := c.entries[key]; ok {
		c.removeElement(existing)
	}

	entry := &cachedImage{
		key:         key,
		body:        copied,
		contentType: contentType,
		etag:        etag,
		expiresAt:   time.Now().Add(defaultCacheTTL),
	}
	elem := c.order.PushFront(entry)
	c.entries[key] = elem
	c.curBytes += len(copied)

	for c.curBytes > c.maxBytes && c.order.Len() > 0 {
		c.removeElement(c.order.Back())
	}
}

func (c *imageCache) removeElement(elem *list.Element) {
	if elem == nil {
		return
	}
	entry := elem.Value.(*cachedImage)
	delete(c.entries, entry.key)
	c.order.Remove(elem)
	c.curBytes -= len(entry.body)
}
