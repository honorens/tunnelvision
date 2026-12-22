package gui

import (
	"image/color"
	"math"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

// mood is what the tunnel expresses.
type mood int

const (
	idle    mood = iota // slow drift
	driving             // work in progress
	arrived             // done: the exit is green and wide open
	blocked             // red lamps, no motion
)

// tunnel draws an endless road tunnel. The exit grows with the progress of the work.
type tunnel struct {
	last     time.Time
	distance float32 // travelled, in wall segments
	speed    float32 // segments per second
	opening  float32 // 0…1, current size of the exit
	light    color.NRGBA
	exit     color.NRGBA
}

const (
	segments = 22   // visible wall segments
	viewer   = 0.55 // distance of the eye to the first segment
)

// step moves the animation on; everything eases towards the target of the mood.
func (t *tunnel) step(now time.Time, m mood, progress float32) {
	speed, light, door := float32(0.35), sodium, chalk
	switch m {
	case driving:
		speed = 3.2
	case arrived:
		speed, progress, door = 0.8, 1, exitLit
	case blocked:
		speed, light = 0, alarm
	}
	if t.last.IsZero() {
		t.speed, t.light, t.exit, t.opening = speed, light, door, progress
	}
	dt := float32(now.Sub(t.last).Seconds())
	if t.last.IsZero() || dt < 0 {
		dt = 0
	}
	t.last = now
	// After a pause (window hidden) continue instead of jumping.
	dt = min(dt, 0.1)
	ease := 1 - float32(math.Exp(-float64(dt)*2.5))
	t.speed += (speed - t.speed) * ease
	t.opening += (progress - t.opening) * ease
	t.light = mix(t.light, light, ease)
	t.exit = mix(t.exit, door, ease)
	t.distance = float32(math.Mod(float64(t.distance+t.speed*dt), 1<<12))
}

func (t *tunnel) Layout(gtx layout.Context) layout.Dimensions {
	size := gtx.Constraints.Max
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	w, h := float32(size.X), float32(size.Y)
	center := f32.Pt(w/2, h*0.56)
	// The nearest segment has to cover the corners of the view.
	unit := max(w, h) * 0.62

	whole, phase := math.Modf(float64(t.distance))
	depth := func(i int) float32 { return viewer + float32(i) - float32(phase) }
	paint.Fill(gtx.Ops, t.wall(int(whole), depth(0)))
	for i := range segments {
		z := depth(i + 1)
		if z <= 0.05 {
			continue
		}
		paint.FillShape(gtx.Ops, t.wall(int(whole)+i+1, z), arch(center, unit/z).Op(gtx.Ops))
	}

	far := unit / depth(segments)
	// The exit grows from a distant spot to a gate that fills a good part of the view.
	gate := far + (unit*0.42-far)*t.opening*t.opening
	for i := 5; i >= 1; i-- {
		glow := gate * (1 + 0.22*float32(i))
		paint.FillShape(gtx.Ops, alpha(t.exit, uint8(26-3*i)), arch(center, glow).Op(gtx.Ops))
	}
	t.road(gtx, center, unit, far, depth)
	t.lamps(gtx, center, unit, int(whole), depth)
	paint.FillShape(gtx.Ops, mix(t.exit, white, 0.35), arch(center, gate).Op(gtx.Ops))
	return layout.Dimensions{Size: size}
}

// wall is lit by the lamps of every other segment and fades into the haze.
func (t *tunnel) wall(n int, z float32) color.NRGBA {
	base := rgb(0x1b2125)
	if n%2 == 0 {
		base = mix(rgb(0x2b3237), t.light, 0.16)
	}
	return mix(base, mix(asphalt, t.light, 0.22), min(z/float32(segments), 1))
}

func (t *tunnel) road(gtx layout.Context, c f32.Point, unit, far float32, depth func(int) float32) {
	const nearZ = 0.18
	quad := func(x0, x1, sNear, sFar float32, col color.NRGBA) {
		var p clip.Path
		p.Begin(gtx.Ops)
		p.MoveTo(c.Add(f32.Pt(x0*sFar, floor*sFar)))
		p.LineTo(c.Add(f32.Pt(x1*sFar, floor*sFar)))
		p.LineTo(c.Add(f32.Pt(x1*sNear, floor*sNear)))
		p.LineTo(c.Add(f32.Pt(x0*sNear, floor*sNear)))
		p.Close()
		paint.FillShape(gtx.Ops, col, clip.Outline{Path: p.End()}.Op())
	}
	near := unit / nearZ
	quad(-0.72, 0.72, near, far, rgb(0x101315))
	quad(-0.70, -0.665, near, far, alpha(chalk, 0x70))
	quad(0.665, 0.70, near, far, alpha(chalk, 0x70))
	for i := range segments {
		z0 := max(depth(i), nearZ)
		z1 := depth(i) + 0.45
		if z1 <= nearZ {
			continue
		}
		fade := 1 - z0/float32(segments)
		quad(-0.022, 0.022, unit/z0, unit/z1, alpha(chalk, uint8(230*fade)))
	}
}

func (t *tunnel) lamps(gtx layout.Context, c f32.Point, unit float32, whole int, depth func(int) float32) {
	for i := segments - 1; i >= 0; i-- {
		z := depth(i)
		if (whole+i)%2 != 0 || z < 0.3 {
			continue
		}
		s := unit / z
		for _, x := range []float32{-0.34, 0.34} {
			at := c.Add(f32.Pt(x*s, -0.70*s))
			for g := 3; g >= 1; g-- {
				r := s * 0.05 * float32(g)
				paint.FillShape(gtx.Ops, alpha(t.light, 0x1c), pill(at, r*2, r).Op(gtx.Ops))
			}
			paint.FillShape(gtx.Ops, mix(t.light, white, 0.45), pill(at, s*0.06, s*0.014).Op(gtx.Ops))
		}
	}
}

// Shape of the tunnel relative to its center: straight walls, round ceiling, flat floor.
const (
	halfWidth = 0.95
	spring    = -0.10 // where the ceiling starts to curve
	ceiling   = -0.92
	floor     = 0.52
)

type outlinePath func(p *clip.Path)

func (o outlinePath) Op(ops *op.Ops) clip.Op {
	var p clip.Path
	p.Begin(ops)
	o(&p)
	p.Close()
	return clip.Outline{Path: p.End()}.Op()
}

func arch(c f32.Point, s float32) outlinePath {
	const k = 0.5523 // cubic approximation of a quarter ellipse
	pt := func(x, y float32) f32.Point { return c.Add(f32.Pt(x*s, y*s)) }
	rise := float32(spring - ceiling)
	return func(p *clip.Path) {
		p.MoveTo(pt(-halfWidth, floor))
		p.LineTo(pt(-halfWidth, spring))
		p.CubeTo(pt(-halfWidth, spring-rise*k), pt(-halfWidth*k, ceiling), pt(0, ceiling))
		p.CubeTo(pt(halfWidth*k, ceiling), pt(halfWidth, spring-rise*k), pt(halfWidth, spring))
		p.LineTo(pt(halfWidth, floor))
	}
}

// pill is an ellipse with the given radii.
func pill(c f32.Point, rx, ry float32) outlinePath {
	const k = 0.5523
	pt := func(x, y float32) f32.Point { return c.Add(f32.Pt(x*rx, y*ry)) }
	return func(p *clip.Path) {
		p.MoveTo(pt(-1, 0))
		p.CubeTo(pt(-1, -k), pt(-k, -1), pt(0, -1))
		p.CubeTo(pt(k, -1), pt(1, -k), pt(1, 0))
		p.CubeTo(pt(1, k), pt(k, 1), pt(0, 1))
		p.CubeTo(pt(-k, 1), pt(-1, k), pt(-1, 0))
	}
}
