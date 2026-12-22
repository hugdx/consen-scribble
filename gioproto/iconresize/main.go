// Command iconresize regenerates the embedded About-window icon from the
// full-size artwork: go run ./iconresize [src] [dst] [size]
// (defaults: ../build/appicon.png appicon.png 256).
package main

import (
	"fmt"
	"image"
	"image/png"
	"os"

	"golang.org/x/image/draw"
)

func main() {
	src, dst, size := "../build/appicon.png", "appicon.png", 256
	if len(os.Args) > 1 {
		src = os.Args[1]
	}
	if len(os.Args) > 2 {
		dst = os.Args[2]
	}
	if len(os.Args) > 3 {
		fmt.Sscan(os.Args[3], &size)
	}
	f, err := os.Open(src)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		panic(err)
	}
	dstImg := image.NewRGBA(image.Rectangle{Max: image.Pt(size, size)})
	draw.CatmullRom.Scale(dstImg, dstImg.Bounds(), img, img.Bounds(), draw.Src, nil)
	out, err := os.Create(dst)
	if err != nil {
		panic(err)
	}
	defer out.Close()
	if err := png.Encode(out, dstImg); err != nil {
		panic(err)
	}
	fmt.Println("wrote", dst, size, "x", size)
}
