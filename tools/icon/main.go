package main

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
)

var preview = len(os.Args) > 1 && os.Args[1] == "LinkWatch Preview"

func draw(path string, size int, tray bool) {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	points := [][2]float64{{6, 20}, {13, 20}, {17, 10}, {22, 28}, {26, 18}, {32, 18}}
	for y := range size {
		for x := range size {
			u, v := (float64(x)+.5)*38/float64(size), (float64(y)+.5)*38/float64(size)
			if tray {
				u = (u-19)*.81 + 19
				v = (v-19)*.81 + 19
			}
			var pixel color.NRGBA
			dx, dy := math.Max(0, math.Abs(u-19)-9), math.Max(0, math.Abs(v-19)-9)
			if !tray && math.Hypot(dx, dy) < 7.6 {
				pixel = color.NRGBA{uint8(34 + u), uint8(126 - v*1.9), 245, 255}
				if preview {
					pixel = color.NRGBA{uint8(185 - v*2), uint8(95 - v), 226, 255}
				}
			}
			for i, p := range points[1:] {
				a := points[i]
				dx, dy = p[0]-a[0], p[1]-a[1]
				t := min(1., max(0., ((u-a[0])*dx+(v-a[1])*dy)/(dx*dx+dy*dy)))
				d := math.Hypot(u-a[0]-t*dx, v-a[1]-t*dy)
				if d < 1.5 {
					pixel = color.NRGBA{255, 255, 255, 255}
					if tray {
						pixel = color.NRGBA{0, 0, 0, 255}
					}
				}
			}
			img.SetNRGBA(x, y, pixel)
		}
	}
	f, e := os.Create(path)
	if e != nil {
		panic(e)
	}
	defer f.Close()
	if e = png.Encode(f, img); e != nil {
		panic(e)
	}
}
func main() {
	draw("assets/tray.png", 36, true)
	dir := "build/Icon.iconset"
	if len(os.Args) > 2 {
		dir = os.Args[2]
	}
	for _, s := range []int{16, 32, 128, 256, 512} {
		draw(fmt.Sprintf("%s/icon_%dx%d.png", dir, s, s), s, false)
		draw(fmt.Sprintf("%s/icon_%dx%d@2x.png", dir, s, s), s*2, false)
	}
}
