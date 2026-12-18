package ui

import (
	"container/list"
	"image"
	"sync"

	xdraw "golang.org/x/image/draw"
)

const (
	maxCachedImages     = 160
	maxCachedImageBytes = 32 * 1024 * 1024 // 32 MiB decoded pixel budget
	maxCachedImageWidth = 720              // Sharp for 460px detail preview & showcase cards while capping RAM
)

type imgCacheEntry struct {
	key   string
	img   image.Image
	bytes int64
}

// imageLRUCache is a thread-safe LRU cache bounded by both entry count and decoded pixel bytes.
type imageLRUCache struct {
	mu         sync.Mutex
	maxEntries int
	maxBytes   int64
	totalBytes int64
	ll         *list.List
	entries    map[string]*list.Element
}

func newImageLRUCache(maxEntries int, maxBytes int64) *imageLRUCache {
	return &imageLRUCache{
		maxEntries: maxEntries,
		maxBytes:   maxBytes,
		ll:         list.New(),
		entries:    make(map[string]*list.Element, maxEntries),
	}
}

func (c *imageLRUCache) Get(key string) (image.Image, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if el, ok := c.entries[key]; ok {
		c.ll.MoveToFront(el)
		return el.Value.(*imgCacheEntry).img, true
	}
	return nil, false
}

func (c *imageLRUCache) Put(key string, img image.Image) {
	if img == nil {
		return
	}
	sz := estimateImageBytes(img)

	c.mu.Lock()
	defer c.mu.Unlock()

	if el, ok := c.entries[key]; ok {
		entry := el.Value.(*imgCacheEntry)
		c.totalBytes -= entry.bytes
		entry.img = img
		entry.bytes = sz
		c.totalBytes += sz
		c.ll.MoveToFront(el)
	} else {
		entry := &imgCacheEntry{key: key, img: img, bytes: sz}
		el := c.ll.PushFront(entry)
		c.entries[key] = el
		c.totalBytes += sz
	}

	c.evictLocked()
}

func (c *imageLRUCache) evictLocked() {
	for c.ll.Len() > 1 && (c.ll.Len() > c.maxEntries || c.totalBytes > c.maxBytes) {
		back := c.ll.Back()
		if back == nil {
			break
		}
		entry := back.Value.(*imgCacheEntry)
		c.ll.Remove(back)
		delete(c.entries, entry.key)
		c.totalBytes -= entry.bytes
	}
}

func (c *imageLRUCache) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.ll.Len()
}

func (c *imageLRUCache) TotalBytes() int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.totalBytes
}

// estimateImageBytes estimates decoded in-memory pixel bytes for an image.Image.
func estimateImageBytes(img image.Image) int64 {
	if img == nil {
		return 0
	}
	switch v := img.(type) {
	case *image.RGBA:
		return int64(len(v.Pix))
	case *image.NRGBA:
		return int64(len(v.Pix))
	case *image.YCbCr:
		return int64(len(v.Y) + len(v.Cb) + len(v.Cr))
	case *image.Paletted:
		return int64(len(v.Pix)) + int64(len(v.Palette)*4)
	case *image.Gray:
		return int64(len(v.Pix))
	default:
		b := img.Bounds()
		if b.Dx() <= 0 || b.Dy() <= 0 {
			return 0
		}
		return int64(b.Dx()) * int64(b.Dy()) * 4
	}
}

// downscaleImageToMaxWidth shrinks overly wide decoded images before caching them in RAM.
func downscaleImageToMaxWidth(src image.Image, maxW int) image.Image {
	if src == nil || maxW <= 0 {
		return src
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= maxW || w <= 0 || h <= 0 {
		return src
	}
	newH := (h * maxW) / w
	if newH < 1 {
		newH = 1
	}
	dst := image.NewNRGBA(image.Rect(0, 0, maxW, newH))
	xdraw.BiLinear.Scale(dst, dst.Bounds(), src, b, xdraw.Over, nil)
	return dst
}
