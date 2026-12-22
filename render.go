package main

import (
	"fmt"
	"image/color"
	"math"
	"sort"
	"strconv"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// Размеры панели меню и кнопок интерфейса.
const (
	overlayW         = 660.0
	overlayH         = 380.0
	overlayButtonW   = 220.0
	overlayButtonH   = 56.0
	overlayButtonGap = 92.0
)

// drawItem — отложенная отрисовка одного объекта с глубиной для сортировки.
type drawItem struct {
	depth float64
	draw  func(dst *ebiten.Image)
}

// uiRect — прямоугольная область интерфейса в экранных координатах.
type uiRect struct {
	x0, y0, x1, y1 float64
}

// contains проверяет, попал ли курсор в прямоугольник.
func (r uiRect) contains(x, y int) bool {
	return float64(x) >= r.x0 && float64(x) <= r.x1 && float64(y) >= r.y0 && float64(y) <= r.y1
}

// overlayButtonRect возвращает область главной кнопки меню.
func overlayButtonRect(w, h int) uiRect {
	py := (float64(h) - overlayH) / 2
	x0 := (float64(w) - overlayButtonW) / 2
	y0 := py + overlayH - overlayButtonGap
	return uiRect{x0, y0, x0 + overlayButtonW, y0 + overlayButtonH}
}

// modeButtonRects возвращает области кнопок «Классика» и «Лабиринт».
func modeButtonRects(w, h int) [2]uiRect {
	const bw, bh, gap = 210.0, 50.0, 20.0
	py := (float64(h) - overlayH) / 2
	x := (float64(w) - (bw*2 + gap)) / 2
	y := py + 116
	return [2]uiRect{
		{x, y, x + bw, y + bh},
		{x + bw + gap, y, x + bw + gap + bw, y + bh},
	}
}

// rgb — короткий конструктор непрозрачного цвета.
func rgb(r, g, b uint8) color.RGBA { return color.RGBA{r, g, b, 255} }

// shade умножает яркость цвета на коэффициент f с ограничением 0..255.
func shade(c color.RGBA, f float64) color.RGBA {
	clamp8 := func(v float64) uint8 {
		if v < 0 {
			return 0
		}
		if v > 255 {
			return 255
		}
		return uint8(v)
	}
	return color.RGBA{
		clamp8(float64(c.R) * f),
		clamp8(float64(c.G) * f),
		clamp8(float64(c.B) * f),
		c.A,
	}
}

// Draw рисует кадр: пол, сетку, тени и все 3D-объекты, отсортированные
// по глубине, а затем интерфейс и оверлей.
func (g *game) Draw(screen *ebiten.Image) {
	w, h := screen.Bounds().Dx(), screen.Bounds().Dy()
	g.cam.update(w, h)
	screen.Fill(rgb(5, 7, 15))

	// Фон арены.
	g.drawFloor(screen)
	g.drawGrid(screen)
	g.drawShadows(screen)

	// Собираем все объекты и рисуем их от дальних к ближним — это заменяет
	// z-буфер и даёт корректное перекрытие без 3D-движка.
	items := make([]drawItem, 0, 256)
	g.collectWalls(&items)
	g.collectFood(&items)
	g.collectSnake(&items)
	sort.Slice(items, func(i, j int) bool { return items[i].depth > items[j].depth })
	for _, it := range items {
		it.draw(screen)
	}

	// Интерфейс всегда поверх сцены.
	g.drawHUD(screen)
	g.drawOverlay(screen, w, h)
}

// --------------------------------------------------------------------- арена

// fillPoly заливает выпуклый многоугольник, проецируя его точки на экран.
// Возвращает false, если хотя бы одна вершина оказалась за камерой.
func (g *game) fillPoly(dst *ebiten.Image, pts []vec3, clr color.Color) bool {
	if g.white == nil {
		g.white = ebiten.NewImage(1, 1)
		g.white.Fill(color.White)
	}
	c := color.RGBAModel.Convert(clr).(color.RGBA)
	verts := make([]ebiten.Vertex, 0, len(pts))
	for _, pt := range pts {
		x, y, _, ok := g.cam.project(pt)
		if !ok {
			return false
		}
		verts = append(verts, ebiten.Vertex{
			DstX:   float32(x),
			DstY:   float32(y),
			SrcX:   0,
			SrcY:   0,
			ColorR: float32(c.R) / 255,
			ColorG: float32(c.G) / 255,
			ColorB: float32(c.B) / 255,
			ColorA: float32(c.A) / 255,
		})
	}
	// Веер треугольников из первой вершины — многоугольник выпуклый.
	indices := make([]uint16, 0, (len(pts)-2)*3)
	for i := 1; i+1 < len(pts); i++ {
		indices = append(indices, 0, uint16(i), uint16(i+1))
	}
	dst.DrawTriangles(verts, indices, g.white, nil)
	return true
}

// drawFloor рисует тёмную подложку и сам пол арены.
func (g *game) drawFloor(screen *ebiten.Image) {
	base := []vec3{
		{-10.5, -0.05, -10.5}, {10.5, -0.05, -10.5},
		{10.5, -0.05, 10.5}, {-10.5, -0.05, 10.5},
	}
	g.fillPoly(screen, base, rgb(8, 14, 26))

	floor := []vec3{
		{-10, 0, -10}, {10, 0, -10},
		{10, 0, 10}, {-10, 0, 10},
	}
	g.fillPoly(screen, floor, rgb(10, 20, 36))
}

// stroke3D рисует линию между двумя мировыми точками.
func (g *game) stroke3D(dst *ebiten.Image, a, b vec3, clr color.Color, width float32) {
	ax, ay, _, ok1 := g.cam.project(a)
	bx, by, _, ok2 := g.cam.project(b)
	if !ok1 || !ok2 {
		return
	}
	vector.StrokeLine(dst, float32(ax), float32(ay), float32(bx), float32(by), width, clr, true)
}

// drawGrid рисует сетку на полу; каждая пятая линия ярче.
func (g *game) drawGrid(screen *ebiten.Image) {
	for i := 0; i <= int(boardN); i++ {
		p := -boardN/2 + float64(i)
		clr := rgb(20, 36, 59)
		w := float32(1)
		if i%5 == 0 {
			clr = rgb(31, 59, 92)
			w = 1.5
		}
		g.stroke3D(screen, v3(p, 0.012, -boardN/2), v3(p, 0.012, boardN/2), clr, w)
		g.stroke3D(screen, v3(-boardN/2, 0.012, p), v3(boardN/2, 0.012, p), clr, w)
	}
}

// drawShadows рисует мягкие круглые тени под змейкой и едой.
func (g *game) drawShadows(screen *ebiten.Image) {
	draw := func(p vec3, rWorld float64) {
		x, y, depth, ok := g.cam.project(v3(p.x, 0.02, p.z))
		if !ok {
			return
		}
		r := rWorld * g.cam.focal / depth
		if r < 0.4 {
			return
		}
		vector.DrawFilledCircle(screen, float32(x), float32(y), float32(r), color.RGBA{0, 0, 0, 70}, true)
	}
	draw(g.head, 0.45)
	for _, b := range g.body {
		draw(b, 0.34)
	}
	draw(g.food, 0.38)
}

// collectWalls добавляет к сцене внешние стены арены и, в режиме лабиринта,
// все его стены.
func (g *game) collectWalls(items *[]drawItem) {
	base := rgb(56, 189, 248)
	g.addBox(items, v3(0, 0.45, -10.09), v3(20.36, 0.9, 0.18), base, 100)
	g.addBox(items, v3(0, 0.45, 10.09), v3(20.36, 0.9, 0.18), base, 100)
	g.addBox(items, v3(-10.09, 0.45, 0), v3(0.18, 0.9, 20.36), base, 100)
	g.addBox(items, v3(10.09, 0.45, 0), v3(0.18, 0.9, 20.36), base, 100)

	if g.mode == modeMaze {
		mazeBase := rgb(139, 92, 246)
		for _, w := range g.maze {
			g.addBox(items, v3(w.x, 0.45, w.z), v3(w.w, 0.9, w.d), mazeBase, 225)
		}
	}
}

// boxFace описывает грань параллелепипеда: индексы углов и внешнюю нормаль.
type boxFace struct {
	idx    [4]int
	normal vec3
}

// addBox добавляет в сцену параллелепипед: отбрасывает невидимые грани,
// считает освещение и кладёт каждую видимую грань в список с её глубиной.
func (g *game) addBox(items *[]drawItem, center, size vec3, base color.RGBA, alpha uint8) {
	hx, hy, hz := size.x/2, size.y/2, size.z/2
	corners := [8]vec3{
		{center.x - hx, center.y - hy, center.z - hz},
		{center.x + hx, center.y - hy, center.z - hz},
		{center.x + hx, center.y - hy, center.z + hz},
		{center.x - hx, center.y - hy, center.z + hz},
		{center.x - hx, center.y + hy, center.z - hz},
		{center.x + hx, center.y + hy, center.z - hz},
		{center.x + hx, center.y + hy, center.z + hz},
		{center.x - hx, center.y + hy, center.z + hz},
	}
	faces := []boxFace{
		{[4]int{4, 5, 6, 7}, v3(0, 1, 0)},  // верх
		{[4]int{0, 1, 2, 3}, v3(0, -1, 0)}, // низ
		{[4]int{0, 1, 5, 4}, v3(0, 0, -1)}, // ближняя грань
		{[4]int{2, 3, 7, 6}, v3(0, 0, 1)},  // дальняя грань
		{[4]int{1, 2, 6, 5}, v3(1, 0, 0)},  // правая грань
		{[4]int{3, 0, 4, 7}, v3(-1, 0, 0)}, // левая грань
	}
	light := v3(0.4, 0.85, 0.3).norm()

	for _, f := range faces {
		// Центр грани нужен, чтобы понять, смотрит ли она на камеру.
		centroid := vec3{}
		for _, idx := range f.idx {
			centroid = centroid.add(corners[idx])
		}
		centroid = centroid.mul(0.25)
		if f.normal.dot(g.cam.eye.sub(centroid)) <= 0 {
			continue
		}

		// Проецируем все четыре угла и считаем среднюю глубину грани.
		pts := make([]vec3, 4)
		depth := 0.0
		ok := true
		for i, idx := range f.idx {
			pts[i] = corners[idx]
			_, _, d, visible := g.cam.project(corners[idx])
			if !visible {
				ok = false
				break
			}
			depth += d
		}
		if !ok {
			continue
		}
		depth /= 4

		// Простое ламбертово освещение по нормали грани.
		bright := 0.55 + 0.45*math.Max(0, f.normal.dot(light))
		clr := shade(base, bright)
		clr.A = alpha
		p := pts
		c := clr
		*items = append(*items, drawItem{
			depth: depth,
			draw: func(dst *ebiten.Image) {
				g.fillPoly(dst, p, c)
			},
		})
	}
}

// --------------------------------------------------------------------- змейка

// addSphere добавляет в сцену шар: круг с бликом и небольшим световым пятном.
func (g *game) addSphere(items *[]drawItem, center vec3, rWorld float64, base color.RGBA) {
	x, y, depth, ok := g.cam.project(center)
	if !ok {
		return
	}
	r := rWorld * g.cam.focal / depth
	if r < 0.4 {
		return
	}
	c := base
	hi := shade(base, 1.18)
	spec := color.RGBA{255, 255, 255, 55}
	*items = append(*items, drawItem{
		depth: depth,
		draw: func(dst *ebiten.Image) {
			vector.DrawFilledCircle(dst, float32(x), float32(y), float32(r), c, true)
			vector.DrawFilledCircle(dst, float32(x-r*0.18), float32(y-r*0.22), float32(r*0.55), hi, true)
			vector.DrawFilledCircle(dst, float32(x-r*0.3), float32(y-r*0.34), float32(r*0.12), spec, true)
		},
	})
}

// addDisc добавляет плоский круг — используется для глаз змейки.
func (g *game) addDisc(items *[]drawItem, center vec3, rWorld float64, clr color.RGBA) {
	x, y, depth, ok := g.cam.project(center)
	if !ok {
		return
	}
	r := rWorld * g.cam.focal / depth
	if r < 0.3 {
		return
	}
	c := clr
	*items = append(*items, drawItem{
		depth: depth,
		draw: func(dst *ebiten.Image) {
			vector.DrawFilledCircle(dst, float32(x), float32(y), float32(r), c, true)
		},
	})
}

// collectSnake добавляет шары тела, голову и глаза змейки.
func (g *game) collectSnake(items *[]drawItem) {
	for _, b := range g.body {
		g.addSphere(items, b, 0.34, rgb(34, 197, 94))
	}
	g.addSphere(items, g.head, 0.46, rgb(16, 185, 129))

	// Глаза ставим чуть впереди и по бокам от направления движения.
	fwd := v3(math.Cos(g.angle), 0, math.Sin(g.angle))
	right := v3(math.Sin(g.angle), 0, -math.Cos(g.angle))
	up := v3(0, 1, 0)
	for _, side := range []float64{-1, 1} {
		eye := g.head.add(fwd.mul(0.34)).add(right.mul(side * 0.17)).add(up.mul(0.17))
		g.addDisc(items, eye, 0.075, rgb(4, 20, 14))
	}
}

// collectFood добавляет еду: пульсирующее свечение и оранжевый шар.
func (g *game) collectFood(items *[]drawItem) {
	y := g.food.y + math.Sin(g.elapsed*2.6)*0.12
	center := v3(g.food.x, y, g.food.z)
	x, sy, depth, ok := g.cam.project(center)
	if !ok {
		return
	}
	r := 0.44 * g.cam.focal / depth
	*items = append(*items, drawItem{
		depth: depth + 0.05,
		draw: func(dst *ebiten.Image) {
			vector.DrawFilledCircle(dst, float32(x), float32(sy), float32(r*2.4), color.RGBA{255, 122, 24, 26}, true)
			vector.DrawFilledCircle(dst, float32(x), float32(sy), float32(r*1.5), color.RGBA{255, 122, 24, 45}, true)
		},
	})
	g.addSphere(items, center, 0.44, rgb(255, 138, 30))
}

// ------------------------------------------------------------------ интерфейс

// drawText рисует строку указанным шрифтом и цветом в точке (x, y).
func drawText(dst *ebiten.Image, s string, face text.Face, x, y float64, clr color.Color) {
	op := &text.DrawOptions{}
	op.GeoM.Translate(x, y)
	op.ColorScale.ScaleWithColor(clr)
	text.Draw(dst, s, face, op)
}

// drawCentered рисует строку по центру окна на заданной высоте.
func (g *game) drawCentered(dst *ebiten.Image, s string, face text.Face, y float64, clr color.Color, width int) {
	tw, _ := text.Measure(s, face, 0)
	drawText(dst, s, face, (float64(width)-tw)/2, y, clr)
}

// drawCenteredIn центрирует строку внутри прямоугольника интерфейса.
func (g *game) drawCenteredIn(dst *ebiten.Image, s string, face text.Face, r uiRect, clr color.Color) {
	tw, th := text.Measure(s, face, 0)
	drawText(dst, s, face, (r.x0+r.x1-tw)/2, (r.y0+r.y1-th)/2, clr)
}

// drawStat рисует одну карточку HUD с подписью и значением.
func (g *game) drawStat(screen *ebiten.Image, x, y, width float64, label, value string) {
	vector.DrawFilledRect(screen, float32(x), float32(y), float32(width), 64, color.RGBA{8, 13, 26, 170}, true)
	vector.StrokeRect(screen, float32(x), float32(y), float32(width), 64, 1, color.RGBA{148, 163, 184, 46}, true)
	drawText(screen, label, g.smallFace, x+12, y+8, rgb(148, 163, 184))
	drawText(screen, value, g.bodyFace, x+12, y+27, rgb(52, 211, 153))
}

// drawHUD рисует верхнюю панель со счётом, рекордом, скоростью и режимом.
func (g *game) drawHUD(screen *ebiten.Image) {
	g.drawStat(screen, 18, 16, 108, "СЧЁТ", strconv.Itoa(g.score))
	g.drawStat(screen, 136, 16, 108, "РЕКОРД", strconv.Itoa(g.best))
	g.drawStat(screen, 254, 16, 108, "СКОРОСТЬ", strconv.Itoa(g.level()))
	g.drawStat(screen, 372, 16, 160, "РЕЖИМ", g.mode.name())
}

// drawOverlay рисует затемнение и панель меню, паузы или проигрыша.
func (g *game) drawOverlay(screen *ebiten.Image, w, h int) {
	if g.state == statePlaying {
		return
	}

	// Полупрозрачное затемнение всей сцены.
	vector.DrawFilledRect(screen, 0, 0, float32(w), float32(h), color.RGBA{3, 6, 14, 180}, true)

	// Центральная панель с тонкой бирюзовой рамкой.
	px := (float64(w) - overlayW) / 2
	py := (float64(h) - overlayH) / 2
	vector.DrawFilledRect(screen, float32(px-1), float32(py-1), float32(overlayW+2), float32(overlayH+2), color.RGBA{56, 189, 248, 70}, true)
	vector.DrawFilledRect(screen, float32(px), float32(py), float32(overlayW), float32(overlayH), color.RGBA{10, 16, 30, 242}, true)

	mint := rgb(52, 211, 153)
	muted := rgb(148, 163, 184)
	dark := color.RGBA{4, 20, 14, 255}

	// Тексты зависят от состояния игры.
	var title, line1, line2, button string
	switch g.state {
	case statePaused:
		title = "Пауза"
		line1 = "Игра приостановлена."
		line2 = "Пробел — продолжить · R — начать заново · Esc — выход"
		button = "Продолжить"
	case stateOver:
		title = "Игра окончена"
		line1 = fmt.Sprintf("Счёт: %d · Рекорд: %d", g.score, g.best)
		line2 = "1 — классика · 2 — лабиринт · R — заново · Esc — выход"
		button = "Заново"
	default:
		title = "Змейка 3D"
		if g.mode == modeMaze {
			line1 = "Лабиринт: собирайте кристаллы в узких коридорах."
		} else {
			line1 = "Собирайте кристаллы и не врезайтесь в стены и в себя."
		}
		line2 = "A / ← и D / → — поворот · Пробел — пауза · R — заново · Esc — выход"
		button = "Играть"
	}

	g.drawCentered(screen, title, g.titleFace, py+26, mint, w)

	if g.state == stateReady {
		// В меню показываем выбор режима двумя кнопками.
		g.drawCentered(screen, "ВЫБЕРИТЕ РЕЖИМ", g.smallFace, py+92, muted, w)
		labels := [2]string{"Классика", "Лабиринт"}
		for i, r := range modeButtonRects(w, h) {
			selected := int(g.mode) == i
			if selected {
				vector.DrawFilledRect(screen, float32(r.x0), float32(r.y0), float32(r.x1-r.x0), float32(r.y1-r.y0), mint, true)
			} else {
				vector.DrawFilledRect(screen, float32(r.x0), float32(r.y0), float32(r.x1-r.x0), float32(r.y1-r.y0), color.RGBA{16, 24, 42, 255}, true)
				vector.StrokeRect(screen, float32(r.x0), float32(r.y0), float32(r.x1-r.x0), float32(r.y1-r.y0), 1, color.RGBA{56, 189, 248, 90}, true)
			}
			clr := muted
			if selected {
				clr = dark
			}
			g.drawCenteredIn(screen, labels[i], g.bodyFace, r, clr)
		}
		g.drawCentered(screen, line1, g.smallFace, py+188, muted, w)
		g.drawCentered(screen, line2, g.smallFace, py+216, muted, w)
	} else {
		// На паузе и экране проигрыша достаточно двух строк.
		g.drawCentered(screen, line1, g.smallFace, py+118, muted, w)
		g.drawCentered(screen, line2, g.smallFace, py+148, muted, w)
	}

	// Главная кнопка: «Играть», «Продолжить» или «Заново».
	btn := overlayButtonRect(w, h)
	vector.DrawFilledRect(screen, float32(btn.x0), float32(btn.y0), overlayButtonW, overlayButtonH, mint, true)
	g.drawCentered(screen, button, g.bodyFace, btn.y0+16, dark, w)
}
