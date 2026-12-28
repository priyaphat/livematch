// Offline renderer for the seamless, silent VS background. From the repo root:
// go run scripts/queue-fx/main.go ffmpeg
// A single frame can be inspected with: go run scripts/queue-fx/main.go still <output.jpg>
package main

import (
	"fmt"
	"image"
	"image/jpeg"
	"math"
	"math/rand"
	"os"
	"os/exec"
	"sync"
)

const w, h = 1280, 720
const frames = 96
const tau = math.Pi * 2

type rgb struct{ x, y, z float64 }

func (a rgb) add(b rgb) rgb            { return rgb{a.x + b.x, a.y + b.y, a.z + b.z} }
func (a rgb) scale(t float64) rgb      { return rgb{a.x * t, a.y * t, a.z * t} }
func sat(x float64) float64            { return max(0, min(1, x)) }
func fade(x float64) float64           { return x * x * (3 - 2*x) }
func smooth(lo, hi, x float64) float64 { return fade(sat((x - lo) / (hi - lo))) }
func fract(x float64) float64          { return x - math.Floor(x) }
func sq(x float64) float64             { return x * x }
func mix(a, b, t float64) float64      { return a + (b-a)*t }

var lut [256][256]float64

func init() {
	r := rand.New(rand.NewSource(31))
	for i := range lut {
		for j := range lut[i] {
			lut[i][j] = r.Float64()*2 - 1
		}
	}
}

// A periodically advected turbulence field. Match both the field and its
// derivatives across the loop rather than reversing fire or blending cuts.
func noise(x, y float64, mask int) float64 {
	i, j := int(math.Floor(x)), int(math.Floor(y))
	a, b := fade(x-float64(i)), fade(y-float64(j))
	u, v := &lut[i&255], &lut[(i+1)&255]
	return mix(mix(u[j&mask], v[j&mask], a), mix(u[(j+1)&mask], v[(j+1)&mask], a), b)
}
func turbulence(x, y, t float64) float64 {
	return noise(x, y+t*8, 7)*.55 + noise(x*2+53, y*2+t*16, 15)*.26 + noise(x*4+7, y*4+t*32, 31)*.12 + noise(x*8+18, y*8+t*64, 63)*.06 + noise(x*16+11, y*16+t*128, 127)*.03
}
func plasma(x, y, t float64) rgb {
	// Shear the ascending hot gas toward the collision, then curl each
	// filament in two independent, successively finer velocity fields.
	u := x + y*.46
	p := turbulence(u*4.7+3, y*4, t)
	q := turbulence(u*6.1+19+p*2.2, y*3.8-p*1.7, t)
	r := turbulence(11*u+p*2.4+q*1.6, 5.4*y+q*1.8-p, t)
	s := turbulence(21*u+5.5*p+2*q+1.1*r, 7*y+4*q, t)
	edge := 1 - smooth(.70, 1.04, x)
	rim := 1 - smooth(.02, .65, x)
	bed := .77 - .49*rim - .07*math.Sin(x*16)
	level := y - bed + .45*p + .34*q + .23*r + .12*s
	heat := max(0, level) * 1.4
	ember := smooth(-.11, .025, level) * (.5 + .5*r)
	tongue := smooth(-.035, .01, level) * (1 - smooth(.012, .076, level)) * (.7 + .5*s)
	fuel := (.77 + .28*s + .26*q + .16*r) * (.63 + .38*math.Sin(20*level+2*r))
	intensity := (heat*.92 + ember*.58 + tongue*.51 + smooth(-.04, .08, level)*fuel*.69)
	glow := sat(.59+level*.84) * (.82 + .27*p + .19*r)
	hot := rgb{1.7 * intensity, .13*intensity + .55*sq(intensity), .055*intensity + .35*sq(max(0, intensity-.8))}
	smoke := rgb{.48, .066, .027}.scale(glow).add(rgb{.085, .021, .035}.scale(1 + p))
	return hot.add(smoke).scale(edge * (1 - smooth(.9, 1, y)*.84))
}

func frost(x, y, t float64) rgb {
	u := x + y*.74
	a := turbulence(u*4+22, 4*y, t)
	b := turbulence(9*u+2*a, 6*y+2*a, t)
	c := turbulence(15*u+2*b+a, 13*y+2*b, t)
	cloud := max(0, (.65 + .7*a + .41*b + .18*c))
	return rgb{.115, .49, .81}.scale(sq(cloud) * smooth(.08, .86, y+.28-.44*x) * (1 - smooth(.73, 1.05, x))).add(rgb{.01, .044, .125}.scale(1 + a))
}
func base(f *image.RGBA, t float64) {
	var group sync.WaitGroup
	for k := 0; k < 6; k++ {
		group.Add(1)
		go func(k int) {
			defer group.Done()
			for j := k; j < h; j += 6 {
				y := float64(j) / h
				for i := 0; i < w; i++ {
					x := float64(i) / w
					d := (x - .5) * 2
					a := math.Abs(d)
					var v rgb
					if d < 0 {
						v = plasma(1+d, y, t)
					} else {
						v = frost(1-d, y, t)
					}
					// Steam and fine luminous fissures along the contact surface.
					seam := d + .36*(y-.5)
					u := turbulence(12*seam+77, 7*y, t)
					v = v.add(rgb{.019, .024, .056})
					light := 1 / (1 + sq((y-.51)*4) + sq(d*6))
					v = v.add(rgb{.34, .39, .5}.scale(light * max(.05, .67+.64*u)))
					side := rgb{.02, .31, .82}
					if seam < 0 {
						side = rgb{.95, .18, .017}
					}
					drift := seam + .039*turbulence(y*9+41, 3*y, t) + .012*noise(36*y, 85*y+8*t, 7) + .004*noise(270*y+93, 75*y+t*8, 7)
					core := 1 / (1 + sq(drift*550))
					v = v.add(side.scale((.48/(1+sq(drift*42)) + .33/(1+sq(drift*155)) + 1.1*core) * smooth(.1, .4, y) * smooth(.97, .62, y))).add(rgb{1, 1, .95}.scale(core * smooth(.11, .38, y) * smooth(.93, .68, y)))
					// Reserve the centre of the header and footer for the court and call.
					v = v.scale(1 - .84*smooth(.40, .04, a)*smooth(.38, .13, min(y, 1-y)))
					idx := f.PixOffset(i, j)
					f.Pix[idx] = uint8(255 * sat(v.x))
					f.Pix[idx+1] = uint8(255 * sat(v.y))
					f.Pix[idx+2] = uint8(255 * sat(v.z))
					f.Pix[idx+3] = 255
				}
			}
		}(k)
	}
	group.Wait()
}
func plot(f *image.RGBA, x, y int, c rgb, alpha float64) {
	if x < 0 || x >= w || y < 0 || y >= h {
		return
	}
	i := f.PixOffset(x, y)
	for k, v := range [3]float64{c.x, c.y, c.z} {
		f.Pix[i+k] = uint8(min(255, float64(f.Pix[i+k])*(1-alpha)+v*255))
	}
}

// Rasterise a crystal in its own axial coordinates. Each face has its
// own specular response, internal striations and a sharp refracting edge.
func crystal(f *image.RGBA, x, y, l, r, angle, t, alpha float64) {
	si, co := math.Sincos(angle)
	cx, cy := x+l*si, y-l*co
	for j := max(0, int(min(y, cy)-r)); j < min(h, int(max(y, cy)+r+1)); j++ {
		for i := max(w/2, int(min(x, cx)-r)); i < min(w, int(max(x, cx)+r+1)); i++ {
			dx, dy := float64(i)-x, float64(j)-y
			a := (dx*si - dy*co) / l
			if a < 0 || a > 1 {
				continue
			}
			b := dx*co + dy*si
			radius := r * min(1-.38*a, (1-a)*2.8)
			if math.Abs(b) > radius {
				continue
			}
			z := b / radius
			mid := .35 - .75*a
			cut := .67 + .14*z
			bright := .07
			if z < mid {
				bright = .32
			}
			if z < -.72 {
				bright = .62
			}
			if z > .79 {
				bright = .23
			}
			if a > cut {
				bright = .8 - bright*.86
			}
			if a > .84+.13*z {
				bright += .28
			}
			texture := noise(30*a+8*z, 6*z, 255)*.055 + noise(120*a, 48*z, 255)*.028
			glint := 1 / (1 + sq((a+.21*z-.55+.41*math.Sin(t*tau+angle*8))*17))
			edge := min(radius-math.Abs(b), min(math.Abs(z-mid)*radius, math.Abs(a-cut)*l))
			spec := .95 / (1 + sq(edge*.91))
			c := rgb{.012, .12, .32}.add(rgb{.49, .82, 1.04}.scale(max(0, bright+texture+glint*.23))).add(rgb{.89, 1, 1}.scale(spec))
			plot(f, i, j, c.scale(alpha), alpha*.89)
		}
	}
}

func particles(f *image.RGBA, t float64) {
	rng := rand.New(rand.NewSource(8))
	randf := rng.Float64
	for n := 0; n < 48; n++ {
		x := w*.62 + randf()*w*.48
		y := h * (1 + randf()*.13)
		l := h * (.11 + .54*randf()) * (.53 + (x-w*.62)/w)
		r := 8 + randf()*49
		a := -randf() * .93
		if n%3 == 1 {
			x = w * (1 + randf()*.11)
			y = h * (.29 + randf()*.63)
			l = h * (.12 + .35*randf())
			a = -.46 - .95*randf()
		}
		crystal(f, x, y, l, r, a, t, .68+randf()*.29)
	}
	for n := 0; n < 1100; n++ {
		p := fract(t*float64(1+n%3) + randf())
		side := n % 2
		x := (randf()*.46 + .12*p - .05) * w
		y := (1-p)*h + randf()*100 - 100
		if side == 1 {
			x = w - x
		}
		strength := math.Sin(p*math.Pi) * (.2 + randf()*.8)
		size := math.Pow(randf(), 5)
		if side == 1 && n%7 == 1 {
			crystal(f, x, y, 7+40*size, 1+8*size, t*tau+float64(n), t, strength)
			continue
		}
		c := rgb{1, .26 + .52*randf(), .17}
		if side == 1 {
			c = rgb{.35, .82, 1}
		}
		for j := 0; j < 2+int(size*13); j++ {
			u := float64(j)
			a := strength * (1 - u/(3+13*size))
			dx := int(x + .55*u)
			if side == 1 {
				dx = int(x - .61*u)
			}
			for k := -2; k <= 2; k++ {
				plot(f, dx+k, int(y-u), c.scale(a/(1+float64(k*k)*1.2)), 0)
			}
		}
	}
}
func render(n int) *image.RGBA {
	f := image.NewRGBA(image.Rect(0, 0, w, h))
	t := float64(n) / frames
	base(f, t)
	particles(f, t)
	return f
}
func main() {
	if len(os.Args) < 2 {
		panic("supply ffmpeg executable or still path.jpg")
	}
	if os.Args[1] == "still" {
		f, e := os.Create(os.Args[2])
		if e != nil {
			panic(e)
		}
		defer f.Close()
		if e = jpeg.Encode(f, render(0), &jpeg.Options{Quality: 95}); e != nil {
			panic(e)
		}
		return
	}
	cmd := exec.Command(os.Args[1], "-y", "-hide_banner", "-loglevel", "error", "-f", "image2pipe", "-framerate", "24", "-c:v", "mjpeg", "-i", "pipe:0", "-an", "-pix_fmt", "yuv420p", "-c:v", "libvpx-vp9", "-crf", "36", "-b:v", "0", "-deadline", "good", "-cpu-used", "4", "-row-mt", "1", "-threads", "4", "-g", "96", "frontend/src/assets/queue-elements.webm")
	cmd.Stderr = os.Stderr
	pipe, e := cmd.StdinPipe()
	if e != nil {
		panic(e)
	}
	if e = cmd.Start(); e != nil {
		panic(e)
	}
	for i := 0; i < frames; i++ {
		if i%24 == 0 {
			fmt.Println(i)
		}
		if e = jpeg.Encode(pipe, render(i), &jpeg.Options{Quality: 94}); e != nil {
			panic(e)
		}
	}
	pipe.Close()
	if e = cmd.Wait(); e != nil {
		panic(e)
	}
}
