package desktop

import (
	"image"
	"image/color"
	"math"
	"math/rand/v2"

	"github.com/egoist/mygo/ui"
)

func (a *app) drawSky(c *ui.Context) {
	if a.sky != nil {
		ui.Image(c, a.sky).Absolute().ZIndex(-1).Top(0).Left(0).Fill().Fit(ui.FillBox).Opacity(.21)
		return
	}
	if a.skyLoading || a.update == nil {
		return
	}
	a.skyLoading = true
	go func() {
		img := sky()
		a.update(func() {
			a.skyLoading = false
			if a.opts.Sky {
				a.sky = img
			}
		})
	}()
}

// Draw a dithered dawn once, independent of the window's frame rate.
func sky() *ui.Bitmap {
	const w, h = 960, 640
	im := image.NewRGBA(image.Rect(0, 0, w, h))
	rng := rand.New(rand.NewPCG(2, 7))
	var noise [256][256]float64
	for i := range noise {
		for j := range noise[i] {
			noise[i][j] = rng.Float64() - .5
		}
	}
	blend := func(a, b, t float64) float64 { return a + (b-a)*min(1, max(0, t)) }
	var weights [7]float64
	for k := range weights {
		weights[k] = math.Pow(float64(int(4)<<k), .63)
	}
	for j := range h {
		for i := range w {
			x, y := float64(i)/w, float64(j)/h
			cloud := math.Abs(x-.5)*.8 + y*.78 - .42
			for k, weight := range weights {
				scale := float64(int(4) << k)
				u, v := x*scale, y*scale
				i, j := int(u), int(v)
				u -= float64(i)
				v -= float64(j)
				row := func(k int) float64 { return blend(noise[k&255][i&255], noise[k&255][(i+1)&255], u) }
				cloud += blend(row(j), row(j+1), v) * .62 / weight
			}
			ch := func(blue, pink, shade, mist, base float64) uint8 {
				c := blend(blue, mist, y*2)
				c = blend(c, blend(pink, shade, cloud*6), cloud*28+.45)
				c = blend(c, mist, (y-.15)*2.5)
				c = blend(c, base, (y-.52)*3)
				if i%3 == 0 && j%3 == 0 {
					c -= 24 * max(0, 1-y*1.7)
				}
				return uint8(min(255, max(0, c+rng.Float64()*5-2)))
			}
			im.SetRGBA(i, j, color.RGBA{ch(82, 255, 171, 227, 221), ch(120, 213, 160, 224, 231), ch(215, 204, 207, 229, 213), 255})
		}
	}
	return ui.NewBitmap(im)
}
