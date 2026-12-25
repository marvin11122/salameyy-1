package model

import (
	"image"
	"math"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/harmonica"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/salamey/salamey/internal/config"
)

type faceTickMsg time.Time

type faceBackground struct {
	gazeX, gazeXV     float64
	gazeY, gazeYV     float64
	microX, microXV   float64
	microY, microYV   float64
	blink, blinkV     float64
	mouth, mouthV     float64
	breath, breathV   float64
	tilt, tiltV       float64
	halo, haloV       float64
	glow, glowV       float64
	presence, present float64

	gazeSpring     harmonica.Spring
	microSpring    harmonica.Spring
	blinkSpring    harmonica.Spring
	mouthSpring    harmonica.Spring
	breathSpring   harmonica.Spring
	tiltSpring     harmonica.Spring
	haloSpring     harmonica.Spring
	glowSpring     harmonica.Spring
	presenceSpring harmonica.Spring

	frame     int
	nextBlink int
	blinkHold int
}

func newFaceBackground() *faceBackground {
	return &faceBackground{
		gazeSpring:     harmonica.NewSpring(harmonica.FPS(24), 5.4, 0.42),
		microSpring:    harmonica.NewSpring(harmonica.FPS(24), 8.0, 0.54),
		blinkSpring:    harmonica.NewSpring(harmonica.FPS(24), 10.0, 0.66),
		mouthSpring:    harmonica.NewSpring(harmonica.FPS(24), 6.2, 0.48),
		breathSpring:   harmonica.NewSpring(harmonica.FPS(24), 3.6, 0.55),
		tiltSpring:     harmonica.NewSpring(harmonica.FPS(24), 4.8, 0.44),
		haloSpring:     harmonica.NewSpring(harmonica.FPS(24), 3.2, 0.58),
		glowSpring:     harmonica.NewSpring(harmonica.FPS(24), 4.2, 0.52),
		presenceSpring: harmonica.NewSpring(harmonica.FPS(24), 3.0, 0.70),
		nextBlink:      72,
	}
}

func (m *UI) animationSpeed() string {
	tui := uiTUIOptions(m.com.Config())
	speed := strings.TrimSpace(tui.AnimationSpeed)
	if speed == "" {
		return "medium"
	}
	switch speed {
	case "off", "slow", "medium", "fast":
		return speed
	default:
		return "medium"
	}
}

func (m *UI) nextFaceTickCmd() tea.Cmd {
	rate := time.Second / 24
	switch m.animationSpeed() {
	case "off":
		return nil
	case "slow":
		rate = time.Second / 12
	case "fast":
		rate = time.Second / 36
	}
	return tea.Tick(rate, func(t time.Time) tea.Msg {
		return faceTickMsg(t)
	})
}

func (f *faceBackground) Update(enabled, busy bool, queue int) {
	f.frame++

	presenceTarget := 0.0
	if enabled {
		presenceTarget = 1.0
	}
	f.present, f.presence = f.presenceSpring.Update(f.present, f.presence, presenceTarget)

	energy := 0.0
	if busy {
		energy = 1.0
	}
	energy += float64(min(queue, 4)) * 0.18

	tt := float64(f.frame) / 24.0

	gazeXTarget := math.Sin(tt*0.41)*1.4 + math.Sin(tt*2.9)*0.18 + energy*math.Sin(tt*1.7)*0.65
	gazeYTarget := math.Cos(tt*0.27)*0.72 + math.Cos(tt*2.3)*0.12 + energy*math.Cos(tt*1.2)*0.24
	microXTarget := math.Sin(tt*3.7)*0.24 + math.Cos(tt*5.2)*0.10
	microYTarget := math.Cos(tt*4.3)*0.16 + math.Sin(tt*6.1)*0.06
	mouthTarget := 0.15 + (math.Sin(tt*0.33)+1.0)*0.08 + energy*0.16 + float64(min(queue, 4))*0.04
	breathTarget := math.Sin(tt * 0.45)
	tiltTarget := math.Sin(tt*0.19)*0.8 + energy*math.Sin(tt*0.72)*0.3
	haloTarget := 0.38 + (math.Sin(tt*0.18)+1.0)*0.16 + energy*0.14
	glowTarget := 0.20 + (math.Cos(tt*0.52)+1.0)*0.10 + energy*0.18

	blinkTarget := 0.0
	if f.blinkHold > 0 {
		blinkTarget = 1.0
		f.blinkHold--
	} else if f.frame >= f.nextBlink {
		f.blinkHold = 2
		blinkTarget = 1.0
		f.nextBlink = f.frame + 70 + int(math.Abs(math.Sin(tt*0.61))*55.0)
	}

	f.gazeX, f.gazeXV = f.gazeSpring.Update(f.gazeX, f.gazeXV, gazeXTarget)
	f.gazeY, f.gazeYV = f.gazeSpring.Update(f.gazeY, f.gazeYV, gazeYTarget)
	f.microX, f.microXV = f.microSpring.Update(f.microX, f.microXV, microXTarget)
	f.microY, f.microYV = f.microSpring.Update(f.microY, f.microYV, microYTarget)
	f.mouth, f.mouthV = f.mouthSpring.Update(f.mouth, f.mouthV, mouthTarget)
	f.breath, f.breathV = f.breathSpring.Update(f.breath, f.breathV, breathTarget)
	f.tilt, f.tiltV = f.tiltSpring.Update(f.tilt, f.tiltV, tiltTarget)
	f.halo, f.haloV = f.haloSpring.Update(f.halo, f.haloV, haloTarget)
	f.glow, f.glowV = f.glowSpring.Update(f.glow, f.glowV, glowTarget)
	f.blink, f.blinkV = f.blinkSpring.Update(f.blink, f.blinkV, blinkTarget)
}

func (f *faceBackground) Draw(scr uv.Screen, area uv.Rectangle, sty *stylesProxy) {
	if f.present < 0.03 || area.Dx() < 18 || area.Dy() < 8 {
		return
	}

	width := min(max(40, area.Dx()-4), 84)
	height := min(max(18, area.Dy()-2), 28)
	width = min(width, area.Dx())
	height = min(height, area.Dy())
	if width <= 0 || height <= 0 {
		return
	}

	grid := make([][]rune, height)
	tone := make([][]int, height)
	for y := 0; y < height; y++ {
		grid[y] = make([]rune, width)
		tone[y] = make([]int, width)
		for x := 0; x < width; x++ {
			grid[y][x] = ' '
		}
	}

	cx := width/2 + int(math.Round(f.gazeX*0.12))
	cy := height/2 + int(math.Round(f.breath*1.1))
	rx := float64(width) * 0.28
	ry := float64(height) * 0.35
	rotation := f.tilt * 0.08
	sinR, cosR := math.Sin(rotation), math.Cos(rotation)

	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			dx := (float64(x-cx) / rx)
			dy := (float64(y-cy) / ry)
			rx1 := dx*cosR - dy*sinR
			ry1 := dx*sinR + dy*cosR
			d := rx1*rx1 + ry1*ry1

			switch {
			case d > 1.18 && d < 1.42+f.halo*0.08:
				chars := []rune(" ··∘∙")
				setFaceCell(grid, tone, x, y, chars[(x+y+f.frame)%len(chars)], 0)
			case d > 0.90 && d < 1.06:
				setFaceCell(grid, tone, x, y, []rune("·°∙∘")[(x+y/2+f.frame)%4], 1)
			case d > 0.72 && d < 0.88 && y > cy:
				setFaceCell(grid, tone, x, y, []rune("··∙")[((x*3)+y+f.frame)%3], 0)
			}
		}
	}

	phase := float64(f.frame) / 9.0
	ringCount := 22
	for i := 0; i < ringCount; i++ {
		angle := phase*0.16 + float64(i)*(math.Pi*2.0/float64(ringCount))
		radiusX := rx + 4.0 + f.halo*1.8 + math.Sin(phase*0.23+float64(i))*1.4
		radiusY := ry + 2.0 + f.halo*1.2
		orbitX := cx + int(math.Cos(angle)*radiusX)
		orbitY := cy + int(math.Sin(angle)*radiusY)
		setFaceCell(grid, tone, orbitX, orbitY, []rune("·°∙∘")[i%4], 0)
	}

	leftEyeX := cx - width/7
	rightEyeX := cx + width/7
	eyeY := cy - 2
	pupilX := int(math.Round(f.gazeX*0.55 + f.microX))
	pupilY := int(math.Round(f.gazeY*0.45 + f.microY))
	tilt := int(math.Round(f.tilt * 0.35))

	drawBrow(grid, tone, leftEyeX, eyeY-2, -1, tilt)
	drawBrow(grid, tone, rightEyeX, eyeY-2, 1, tilt)
	drawEye(grid, tone, leftEyeX, eyeY, pupilX, pupilY, f.blink, tilt)
	drawEye(grid, tone, rightEyeX, eyeY, pupilX, pupilY, f.blink, tilt)

	setFaceCell(grid, tone, cx, cy, '│', 1)
	setFaceCell(grid, tone, cx+tilt/2, cy+1, '╵', 1)
	drawMouth(grid, tone, cx, cy+5, f.mouth, tilt)

	for dx := -3; dx <= 3; dx++ {
		setFaceCell(grid, tone, cx+dx, cy+3+faceAbs(dx)/3, []rune("·∙")[faceAbs(dx)%2], 0)
	}

	view := renderFaceGrid(grid, tone, sty, f.present)
	w, h := lipgloss.Size(view)
	if w <= 0 || h <= 0 {
		return
	}
	rect := image.Rect(
		area.Min.X+max(0, (area.Dx()-w)/2),
		area.Min.Y+max(0, (area.Dy()-h)/2),
		area.Min.X+max(0, (area.Dx()-w)/2)+w,
		area.Min.Y+max(0, (area.Dy()-h)/2)+h,
	)
	uv.NewStyledString(view).Draw(scr, rect)
}

type stylesProxy struct {
	base   lipgloss.Style
	accent lipgloss.Style
	aura   lipgloss.Style
	glow   lipgloss.Style
}

func drawBrow(grid [][]rune, tone [][]int, cx, cy, dir, tilt int) {
	for i := -4; i <= 4; i++ {
		y := cy + (i*dir+tilt)/4
		setFaceCell(grid, tone, cx+i, y, '─', 1)
	}
}

func drawEye(grid [][]rune, tone [][]int, cx, cy, pupilX, pupilY int, blink float64, tilt int) {
	if blink > 0.74 {
		for dx := -4; dx <= 4; dx++ {
			setFaceCell(grid, tone, cx+dx, cy+tilt/6, '─', 1)
		}
		return
	}

	upper := cy - 1
	lower := cy + 1
	setFaceCell(grid, tone, cx-5, cy, '╭', 1)
	setFaceCell(grid, tone, cx+5, cy, '╮', 1)
	setFaceCell(grid, tone, cx-5, lower, '╰', 1)
	setFaceCell(grid, tone, cx+5, lower, '╯', 1)
	for dx := -4; dx <= 4; dx++ {
		setFaceCell(grid, tone, cx+dx, upper+(tilt/8), '─', 1)
		setFaceCell(grid, tone, cx+dx, lower-(tilt/8), '─', 1)
	}
	setFaceCell(grid, tone, cx-5, cy, '│', 1)
	setFaceCell(grid, tone, cx+5, cy, '│', 1)
	setFaceCell(grid, tone, cx+pupilX, cy+pupilY, '●', 3)
	setFaceCell(grid, tone, cx+pupilX+1, cy+pupilY, '•', 2)
}

func drawMouth(grid [][]rune, tone [][]int, cx, cy int, mouth float64, tilt int) {
	frames := []string{
		"╰──────╯",
		"╰─╮──╭─╯",
		"╭──────╮",
		"╭─╮──╭─╮",
		"│ ╰──╯ │",
		"│  ╰╯  │",
	}
	idx := min(len(frames)-1, max(0, int(math.Round(mouth*7))))
	frame := []rune(frames[idx])
	startX := cx - len(frame)/2
	for i, r := range frame {
		if r == ' ' {
			continue
		}
		offsetY := cy
		if tilt != 0 {
			offsetY += (i - len(frame)/2) * tilt / 18
		}
		toneLevel := 2
		if i == len(frame)/2 || i == len(frame)/2-1 {
			toneLevel = 3
		}
		setFaceCell(grid, tone, startX+i, offsetY, r, toneLevel)
	}
}

func setFaceCell(grid [][]rune, tone [][]int, x, y int, r rune, level int) {
	if y < 0 || y >= len(grid) || x < 0 || x >= len(grid[y]) {
		return
	}
	grid[y][x] = r
	tone[y][x] = level
}

func renderFaceGrid(grid [][]rune, tone [][]int, sty *stylesProxy, presence float64) string {
	var lines []string
	for y := range grid {
		var line strings.Builder
		for x, r := range grid[y] {
			if r == ' ' || !faceCellVisible(x, y, tone[y][x], presence) {
				line.WriteRune(' ')
				continue
			}
			switch tone[y][x] {
			case 3:
				line.WriteString(sty.glow.Render(string(r)))
			case 2:
				line.WriteString(sty.accent.Render(string(r)))
			case 1:
				line.WriteString(sty.base.Render(string(r)))
			default:
				line.WriteString(sty.aura.Render(string(r)))
			}
		}
		lines = append(lines, line.String())
	}
	return strings.Join(lines, "\n")
}

func faceCellVisible(x, y, tone int, presence float64) bool {
	if presence >= 0.98 {
		return true
	}
	keep := presence + 0.14*float64(tone)
	if keep >= 1 {
		return true
	}
	signal := math.Mod(math.Abs(math.Sin(float64((x+3)*(y+5)*(tone+7))*0.173)), 1.0)
	return signal <= keep
}

func (m *UI) faceBackgroundEnabled() bool {
	model := m.currentSamplingModel()
	return config.SamplingPhysicsFaceEnabled(model) && m.animationSpeed() != "off"
}

func (m *UI) faceStyles() *stylesProxy {
	t := m.com.Styles
	return &stylesProxy{
		base:   t.HalfMuted.Copy(),
		accent: t.Base.Copy(),
		aura:   t.Subtle.Copy(),
		glow:   t.Base.Copy().Bold(true),
	}
}

func faceAbs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
