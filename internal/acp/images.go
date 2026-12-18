package acp

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	_ "image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/gen2brain/webp"
	_ "golang.org/x/image/bmp"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/tiff"
)

// Keep GIFs and formats without a decoder as file links.
func imagePath(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png", ".jpg", ".jpeg", ".webp", ".bmp", ".tif", ".tiff":
		return true
	}
	return false
}

type imageJob struct {
	done chan struct{}
	info os.FileInfo
	data []byte
	mime string
	err  error
}

// Bound peak memory when a whole batch of screenshots is dropped at once.
var imageSlots = make(chan struct{}, 2)

// PrepareImage starts work while the user is composing. Attachment copies
// in the draft and queue share one result, which is never serialized.
func (f *Attachment) PrepareImage() {
	if f.prepared != nil || len(f.PNG) == 0 && !imagePath(f.Path) {
		return
	}
	job := &imageJob{done: make(chan struct{})}
	f.prepared = job
	go func(file Attachment) {
		defer close(job.done)
		job.data, job.mime, job.err = encodeImage(file, job)
	}(*f)
}

func promptImage(f Attachment) ([]byte, string, error) {
	if job := f.prepared; job != nil {
		<-job.done
		if f.Path == "" {
			return job.data, job.mime, job.err
		}
		// A file may have been edited or replaced while the prompt was queued.
		if info, err := os.Stat(f.Path); err == nil && job.info != nil && job.err == nil &&
			os.SameFile(info, job.info) && info.Size() == job.info.Size() && info.ModTime().Equal(job.info.ModTime()) {
			return job.data, job.mime, nil
		}
	}
	return encodeImage(f, nil)
}

func encodeImage(f Attachment, job *imageJob) ([]byte, string, error) {
	imageSlots <- struct{}{}
	defer func() { <-imageSlots }()
	var src io.ReadSeeker = bytes.NewReader(f.PNG)
	size := int64(len(f.PNG))
	if f.Path != "" {
		file, err := os.Open(f.Path)
		if err != nil {
			return nil, "", err
		}
		defer file.Close()
		info, err := file.Stat()
		if err != nil {
			return nil, "", err
		}
		if !info.Mode().IsRegular() {
			return nil, "", fmt.Errorf("not a regular file")
		}
		src, size = file, info.Size()
		if job != nil {
			job.info = info
		}
	}

	const maxInput = 128 << 20
	if size > maxInput {
		return nil, "", fmt.Errorf("image exceeds 128 MiB")
	}
	cfg, format, err := image.DecodeConfig(io.LimitReader(src, maxInput))
	if err != nil {
		return nil, "", err
	}
	if cfg.Height <= 0 || cfg.Width <= 0 || cfg.Width > 40_000_000/cfg.Height {
		return nil, "", fmt.Errorf("invalid image dimensions or more than 40 megapixels")
	}
	if _, err := src.Seek(0, io.SeekStart); err != nil {
		return nil, "", err
	}
	// Decimal KB of encoded image data, before ACP's base64 envelope.
	limit := 100_000
	if cfg.Width*cfg.Height > 2_000_000 {
		limit = 200_000
	}
	if size < int64(limit) && (format == "png" || format == "jpeg" || format == "webp") {
		data, err := io.ReadAll(io.LimitReader(src, int64(limit)))
		if err != nil || int64(len(data)) != size {
			return nil, "", fmt.Errorf("image changed while reading")
		}
		return data, "image/" + format, nil
	}
	img, _, err := image.Decode(io.LimitReader(src, maxInput))
	if err != nil {
		return nil, "", err
	}
	return fitImage(img, limit)
}

func fitImage(src image.Image, limit int) ([]byte, string, error) {
	b := src.Bounds()
	var out bytes.Buffer
	photo := photoLike(src)
	opaque, ok := src.(interface{ Opaque() bool })
	useJPEG := ok && opaque.Opaque()
	// One fast lossless attempt preserves sharp text and flat colors. Avoid
	// repeatedly running the software WebP encoder at full resolution.
	pixels := b.Dx() * b.Dy()
	if !photo && pixels <= 10_000_000 && max(b.Dx(), b.Dy()) <= 16383 {
		if err := webp.Encode(&out, src, webp.Options{Lossless: true, Method: 2}); err == nil && out.Len() < limit {
			return out.Bytes(), "image/webp", nil
		}
	}
	mime := "image/webp"
	if useJPEG {
		mime = "image/jpeg"
	}
	target := 18 * limit
	if photo {
		target = 6 * limit
	}
	scale := min(1.0, 16383.0/float64(max(b.Dx(), b.Dy())), math.Sqrt(float64(target)/float64(pixels)))
	for {
		img := src
		if scale < 1 {
			w, h := max(1, int(float64(b.Dx())*scale)), max(1, int(float64(b.Dy())*scale))
			var dst draw.Image
			if useJPEG {
				dst = image.NewRGBA(image.Rect(0, 0, w, h))
			} else {
				dst = image.NewNRGBA(image.Rect(0, 0, w, h))
			}
			draw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, b, draw.Src, nil)
			img = dst
		}
		out.Reset()
		var err error
		if useJPEG {
			err = jpeg.Encode(&out, img, &jpeg.Options{Quality: 86})
		} else {
			err = webp.Encode(&out, img, webp.Options{Quality: 85, Method: 0})
		}
		if err != nil {
			return nil, "", err
		}
		if out.Len() < limit {
			return out.Bytes(), mime, nil
		}
		// Estimate the next pixel area from the measured output. Always
		// resample the original, never a previously compressed candidate.
		scale *= min(.9, .95*math.Pow(float64(limit)/float64(out.Len()), .38))
	}
}

// Screenshots tend to repeat the same background and text colors across
// the image. Sample a fixed grid so the check stays cheap even at 4K.
func photoLike(src image.Image) bool {
	b := src.Bounds()
	colors := make(map[uint32]struct{}, 2048)
	for y := range 64 {
		for x := range 64 {
			r, g, blue, _ := src.At(b.Min.X+x*b.Dx()/64, b.Min.Y+y*b.Dy()/64).RGBA()
			colors[(r>>8)<<16|(g>>8)<<8|(blue>>8)] = struct{}{}
		}
	}
	return len(colors) > 2048
}
