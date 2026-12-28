package main

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"sync"
	"time"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
	"golang.org/x/sync/singleflight"
)

// Thumbnails are only requested by list views. Authorize and open the source
// first, including on cache hits. Never persist a second copy of private images.
const thumbnailSide = 192

var thumbnails = struct {
	sync.Mutex
	group   singleflight.Group
	workers chan struct{}
	data    map[string][]byte
	keys    []string
}{workers: make(chan struct{}, 2), data: make(map[string][]byte)}

func smallJPEG(src io.ReadSeeker) []byte {
	cfg, _, err := image.DecodeConfig(src)
	if err != nil || cfg.Width < 1 || cfg.Height < 1 || int64(cfg.Width)*int64(cfg.Height) > 16000000 {
		return nil
	}
	if _, err = src.Seek(0, 0); err != nil {
		return nil
	}
	img, _, err := image.Decode(src)
	if err != nil {
		return nil
	}
	side := max(cfg.Width, cfg.Height, thumbnailSide)
	dst := image.NewRGBA(image.Rect(0, 0, max(1, cfg.Width*thumbnailSide/side), max(1, cfg.Height*thumbnailSide/side)))
	draw.Draw(dst, dst.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.ApproxBiLinear.Scale(dst, dst.Bounds(), img, img.Bounds(), draw.Over, nil)
	var buf bytes.Buffer
	if jpeg.Encode(&buf, dst, &jpeg.Options{Quality: 82}) != nil {
		return nil
	}
	return buf.Bytes()
}

func serveThumbnail(w http.ResponseWriter, r *http.Request, src io.ReadSeeker, etag string) bool {
	if r.URL.Query().Get("thumb") != "1" || etag == "" {
		return false
	}
	key := etag + "-192"
	value, _, _ := thumbnails.group.Do(key, func() (any, error) {
		thumbnails.Lock()
		cached := thumbnails.data[key]
		thumbnails.Unlock()
		if cached != nil {
			return cached, nil
		}
		select {
		case thumbnails.workers <- struct{}{}:
		case <-r.Context().Done():
			return []byte(nil), nil
		}
		defer func() { <-thumbnails.workers }()
		data := smallJPEG(src)
		if len(data) > 0 {
			thumbnails.Lock()
			if len(thumbnails.keys) >= 512 {
				delete(thumbnails.data, thumbnails.keys[0])
				thumbnails.keys = thumbnails.keys[1:]
			}
			thumbnails.keys = append(thumbnails.keys, key)
			thumbnails.data[key] = data
			thumbnails.Unlock()
		}
		return data, nil
	})
	data, _ := value.([]byte)
	if len(data) == 0 {
		src.Seek(0, 0)
		return false
	}
	w.Header().Set("ETag", `"thumb-192-`+etag[1:])
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Del("Content-Disposition")
	http.ServeContent(w, r, "thumbnail.jpg", time.Time{}, bytes.NewReader(data))
	return true
}
