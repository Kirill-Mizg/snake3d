package main

import (
	"bytes"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
)

// Игровые константы: размеры арены, шаг между сегментами тела, стартовая
// скорость, параметры лабиринта и ключ для сохранения рекорда.
const (
	boardN            = 20.0 // размер арены в мировых единицах
	bound             = boardN/2 - 0.6
	spacing           = 0.42 // расстояние между шарами тела змейки
	baseSegments      = 10   // начальная длина змейки
	startSpeed        = 5.5  // начальная скорость в классическом режиме
	bestKey           = "snake3d"
	mazeCells         = 5    // лабиринт 5×5 клеток
	mazeCellSize      = 4.0  // сторона клетки лабиринта
	mazeWallThickness = 0.35 // толщина стен лабиринта
)

// gameState — текущее состояние игры.
type gameState int

// Возможные состояния игры.
const (
	stateReady gameState = iota
	statePlaying
	statePaused
	stateOver
)

// gameMode — выбранный режим игры.
type gameMode int

// Доступные режимы.
const (
	modeClassic gameMode = iota
	modeMaze
)

// name возвращает подпись режима для интерфейса.
func (m gameMode) name() string {
	if m == modeMaze {
		return "ЛАБИРИНТ"
	}
	return "КЛАССИКА"
}

// wallSeg — ось-ориентированная стена лабиринта на плоскости пола.
// x, z — центр стены, w и d — её размеры по осям X и Z.
type wallSeg struct {
	x, z, w, d float64
}

// game хранит всё состояние игры: камеру, змейку, еду, режим и интерфейс.
type game struct {
	cam camera // орбитальная камера

	// Положение и движение змейки.
	head     vec3
	angle    float64
	speed    float64
	speedMax float64
	turnRate float64
	grow     int // сколько сегментов добавляется за одну еду
	segments int
	trail    []vec3 // непрерывный след головы для нарезки тела
	body     []vec3 // центры шаров тела

	// Еда, счёт и состояние партии.
	food    vec3
	score   int
	best    int
	state   gameState
	mode    gameMode
	maze    []wallSeg // стены текущего лабиринта
	turn    int
	pop     float64 // анимация «всплеска» после еды
	elapsed float64 // общее время для анимаций

	// Вращение камеры мышью.
	drag         bool
	dragX, dragY int

	// Шрифты интерфейса и белый пиксель для заливки полигонов.
	titleFace text.Face
	bodyFace  text.Face
	smallFace text.Face
	white     *ebiten.Image
}

// newGame создаёт игру, загружает рекорд, шрифты и начальную партию.
func newGame() *game {
	g := &game{
		cam:   camera{theta: math.Pi * 0.28, phi: math.Pi * 0.31, radius: 26},
		best:  loadBest(),
		trail: make([]vec3, 0, 256),
		body:  make([]vec3, 0, 64),
	}
	g.titleFace = mustFace(gobold.TTF, 46)
	g.bodyFace = mustFace(goregular.TTF, 22)
	g.smallFace = mustFace(goregular.TTF, 17)
	g.reset()
	g.state = stateReady
	return g
}

// mustFace создаёт шрифт из встроенных данных; паникует при ошибке,
// потому что шрифты являются частью сборки и всегда должны читаться.
func mustFace(ttf []byte, size float64) text.Face {
	src, err := text.NewGoTextFaceSource(bytes.NewReader(ttf))
	if err != nil {
		panic(err)
	}
	return &text.GoTextFace{Source: src, Size: size}
}

// Layout возвращает логический размер экрана; здесь он совпадает с окном.
func (g *game) Layout(outsideWidth, outsideHeight int) (int, int) {
	return outsideWidth, outsideHeight
}

// Update вызывается Ebiten каждый кадр: обрабатывает ввод и двигает игру.
func (g *game) Update() error {
	// Esc штатно закрывает окно и завершает игровой цикл.
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		return ebiten.Termination
	}

	const frame = 1.0 / 60.0
	g.elapsed += frame

	w, h := ebiten.WindowSize()
	g.cam.update(w, h)

	g.handleInput()

	if g.state == statePlaying {
		// Поворот: A/← влево, D/→ вправо. Ноль означает движение прямо.
		g.turn = 0
		if ebiten.IsKeyPressed(ebiten.KeyA) || ebiten.IsKeyPressed(ebiten.KeyArrowLeft) {
			g.turn--
		}
		if ebiten.IsKeyPressed(ebiten.KeyD) || ebiten.IsKeyPressed(ebiten.KeyArrowRight) {
			g.turn++
		}

		// Два подшага по 1/120 секунды делают столкновения надёжнее
		// на высоких скоростях.
		for i := 0; i < 2 && g.state == statePlaying; i++ {
			g.step(1.0 / 120.0)
		}
	}

	// Плавно гасим анимацию после съеденной еды.
	if g.pop > 0 {
		g.pop = math.Max(0, g.pop-frame/0.22)
	}
	return nil
}

// handleInput разбирает клавиатуру и мышь: выбор режима, пауза, рестарт,
// вращение и зум камеры.
func (g *game) handleInput() {
	just := inpututil.IsKeyJustPressed

	// Сменить режим можно в меню и на экране проигрыша.
	if g.state == stateReady || g.state == stateOver {
		if just(ebiten.Key1) {
			g.selectMode(modeClassic)
			return
		}
		if just(ebiten.Key2) {
			g.selectMode(modeMaze)
			return
		}
		if just(ebiten.KeyTab) {
			if g.mode == modeMaze {
				g.selectMode(modeClassic)
			} else {
				g.selectMode(modeMaze)
			}
			return
		}
	}

	if just(ebiten.KeyR) {
		g.startGame()
		return
	}
	if just(ebiten.KeySpace) || just(ebiten.KeyP) {
		switch g.state {
		case statePlaying:
			g.pause()
		case statePaused:
			g.resume()
		default:
			g.startGame()
		}
	}
	if just(ebiten.KeyEnter) {
		if g.state == statePaused {
			g.resume()
		} else if g.state != statePlaying {
			g.startGame()
		}
	}

	// Клик по кнопкам меню: сначала выбор режима, затем старт/продолжение.
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		mx, my := ebiten.CursorPosition()
		w, h := ebiten.WindowSize()
		if g.state == stateReady {
			for i, r := range modeButtonRects(w, h) {
				if r.contains(mx, my) {
					g.selectMode(gameMode(i))
					return
				}
			}
		}
		if g.state != statePlaying {
			if overlayButtonRect(w, h).contains(mx, my) {
				if g.state == statePaused {
					g.resume()
				} else {
					g.startGame()
				}
				g.drag = false
			}
		}
	}

	// Перетаскивание мышью вращает камеру вокруг поля.
	mx, my := ebiten.CursorPosition()
	if ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft) && g.state == statePlaying {
		if g.drag {
			g.cam.theta -= float64(mx-g.dragX) * 0.006
			g.cam.phi = clamp(g.cam.phi-float64(my-g.dragY)*0.006, 0.12, 1.28)
		}
		g.drag = true
		g.dragX, g.dragY = mx, my
	} else {
		g.drag = false
	}

	// Колесо мыши приближает и отдаляет камеру.
	if _, wy := ebiten.Wheel(); wy != 0 {
		g.cam.radius = clamp(g.cam.radius-wy*1.2, 14, 42)
	}
}

// startGame начинает партию. Если мы уже в меню, раскладка поля сохраняется,
// чтобы старт совпадал с показанным превью; иначе партия создаётся заново.
func (g *game) startGame() {
	if g.state != stateReady {
		g.reset()
	}
	g.state = statePlaying
	g.drag = false
}

// selectMode переключает режим, создаёт новую раскладку и открывает меню.
func (g *game) selectMode(m gameMode) {
	g.mode = m
	g.reset()
	g.state = stateReady
	g.drag = false
}

// pause ставит игру на паузу, если она идёт.
func (g *game) pause() {
	if g.state == statePlaying {
		g.state = statePaused
		g.drag = false
	}
}

// resume снимает паузу.
func (g *game) resume() {
	if g.state == statePaused {
		g.state = statePlaying
		g.drag = false
	}
}

// gameOver завершает партию и сохраняет новый рекорд.
func (g *game) gameOver() {
	if g.state != statePlaying {
		return
	}
	g.state = stateOver
	if g.score > g.best {
		g.best = g.score
		saveBest(g.best)
	}
}

// level возвращает номер уровня сложности по набранным очкам (1–9).
func (g *game) level() int {
	l := g.score/50 + 1
	if l > 9 {
		return 9
	}
	return l
}

// reset создаёт новую партию для текущего режима: стены, стартовую позицию,
// след тела и первую еду.
func (g *game) reset() {
	g.maze = nil
	if g.mode == modeMaze {
		// В лабиринте змейка стартует в центре клетки (1,1) и смотрит вправо.
		g.maze = generateMaze()
		g.head = v3(-4, 0.5, -4)
		g.angle = 0
		g.speed = 4.0
		g.speedMax = 6.5
		g.turnRate = 4.0
		g.grow = 2
	} else {
		// В классике — открытая арена и более плавные повороты.
		g.head = v3(-2, 0.5, 0)
		g.angle = 0
		g.speed = startSpeed
		g.speedMax = 9.5
		g.turnRate = 2.4
		g.grow = 3
	}
	g.segments = baseSegments
	g.score = 0
	g.pop = 0
	g.turn = 0

	// След строим назад от головы, чтобы тело сразу лежало за ней.
	g.trail = g.trail[:0]
	dx, dz := math.Cos(g.angle), math.Sin(g.angle)
	total := float64(g.segments)*spacing + 4
	for d := 0.0; d <= total; d += 0.08 {
		g.trail = append(g.trail, v3(g.head.x-dx*d, 0, g.head.z-dz*d))
	}

	g.spawnFood()
	g.sampleBody()
}

// spawnFood ставит еду в случайную точку, не внутри стены и не слишком
// близко к голове. Если подходящее место не нашлось, использует центр.
func (g *game) spawnFood() {
	for i := 0; i < 500; i++ {
		x := (rand.Float64()*2 - 1) * (bound - 0.7)
		z := (rand.Float64()*2 - 1) * (bound - 0.7)
		if math.Hypot(x-g.head.x, z-g.head.z) < 3 {
			continue
		}
		if g.mazeHit(x, z, 0.7) {
			continue
		}
		g.food = v3(x, 0.75, z)
		return
	}
	g.food = v3(0, 0.75, 0)
}

// mazeHit проверяет, задевает ли круг радиуса r с центром (px, pz) стену
// лабиринта. Используется и для головы, и для еды, и для проверки старта.
func (g *game) mazeHit(px, pz, r float64) bool {
	for _, w := range g.maze {
		// Ближайшая точка прямоугольника к центру круга.
		dx := math.Max(math.Abs(px-w.x)-w.w/2, 0)
		dz := math.Max(math.Abs(pz-w.z)-w.d/2, 0)
		if dx*dx+dz*dz < r*r {
			return true
		}
	}
	return false
}

// generateMaze строит случайный лабиринт 5×5: сначала идеальный лабиринт
// алгоритмом «поиск в глубину», затем добавляет несколько петель и прорубает
// прямой стартовый коридор, чтобы начальное тело поместилось.
func generateMaze() []wallSeg {
	// vWall[x][z] — вертикальная стена слева от клетки (x, z),
	// hWall[x][z] — горизонтальная стена сверху от клетки (x, z).
	var vWall [mazeCells + 1][mazeCells]bool
	var hWall [mazeCells][mazeCells + 1]bool
	for x := 1; x < mazeCells; x++ {
		for z := 0; z < mazeCells; z++ {
			vWall[x][z] = true
		}
	}
	for x := 0; x < mazeCells; x++ {
		for z := 1; z < mazeCells; z++ {
			hWall[x][z] = true
		}
	}

	// Идеальный лабиринт: обход в глубину из клетки (0,0).
	type cell struct{ x, z int }
	visited := [mazeCells][mazeCells]bool{}
	stack := []cell{{0, 0}}
	visited[0][0] = true
	dirs := []cell{{1, 0}, {-1, 0}, {0, 1}, {0, -1}}

	for len(stack) > 0 {
		c := stack[len(stack)-1]
		rand.Shuffle(len(dirs), func(i, j int) { dirs[i], dirs[j] = dirs[j], dirs[i] })

		found := false
		var next cell
		for _, d := range dirs {
			nx, nz := c.x+d.x, c.z+d.z
			if nx < 0 || nx >= mazeCells || nz < 0 || nz >= mazeCells || visited[nx][nz] {
				continue
			}
			next = cell{nx, nz}
			found = true
			break
		}
		if !found {
			stack = stack[:len(stack)-1]
			continue
		}

		// Сносим стену между текущей клеткой и следующей.
		switch {
		case next.x > c.x:
			vWall[next.x][c.z] = false
		case next.x < c.x:
			vWall[c.x][c.z] = false
		case next.z > c.z:
			hWall[c.x][next.z] = false
		default:
			hWall[c.x][c.z] = false
		}
		visited[next.x][next.z] = true
		stack = append(stack, next)
	}

	// Несколько дополнительных проходов делают лабиринт менее тупиковым.
	for x := 1; x < mazeCells; x++ {
		for z := 0; z < mazeCells; z++ {
			if vWall[x][z] && rand.Float64() < 0.12 {
				vWall[x][z] = false
			}
		}
	}
	for x := 0; x < mazeCells; x++ {
		for z := 1; z < mazeCells; z++ {
			if hWall[x][z] && rand.Float64() < 0.12 {
				hWall[x][z] = false
			}
		}
	}

	// Прямой стартовый коридор через клетки (0,1)..(3,1).
	vWall[1][1] = false
	vWall[2][1] = false
	vWall[3][1] = false

	// Превращаем сетку стен в прямоугольники на плоскости пола.
	walls := make([]wallSeg, 0, 64)
	for x := 1; x < mazeCells; x++ {
		for z := 0; z < mazeCells; z++ {
			if vWall[x][z] {
				walls = append(walls, wallSeg{
					x: -10 + float64(x)*mazeCellSize,
					z: -8 + float64(z)*mazeCellSize,
					w: mazeWallThickness,
					d: mazeCellSize,
				})
			}
		}
	}
	for x := 0; x < mazeCells; x++ {
		for z := 1; z < mazeCells; z++ {
			if hWall[x][z] {
				walls = append(walls, wallSeg{
					x: -8 + float64(x)*mazeCellSize,
					z: -10 + float64(z)*mazeCellSize,
					w: mazeCellSize,
					d: mazeWallThickness,
				})
			}
		}
	}
	return walls
}

// step продвигает игру на dt секунд: поворот, движение головы, проверки
// столкновений, поедание еды и обновление тела.
func (g *game) step(dt float64) {
	// Плавный поворот: направление меняется постепенно, а не мгновенно.
	if g.turn < 0 {
		g.angle -= g.turnRate * dt
	} else if g.turn > 0 {
		g.angle += g.turnRate * dt
	}

	dx, dz := math.Cos(g.angle), math.Sin(g.angle)
	g.head.x += dx * g.speed * dt
	g.head.z += dz * g.speed * dt

	// Столкновение с внешними стенами арены.
	if math.Abs(g.head.x) > bound || math.Abs(g.head.z) > bound {
		g.gameOver()
		return
	}
	// Столкновение со стенами лабиринта.
	if g.mazeHit(g.head.x, g.head.z, 0.42) {
		g.gameOver()
		return
	}

	// Добавляем новую точку в начало следа; тело нарезается из него позже.
	g.trail = append(g.trail, vec3{})
	copy(g.trail[1:], g.trail)
	g.trail[0] = v3(g.head.x, 0, g.head.z)
	g.trimTrail()

	// Поедание еды: очки, рост и небольшое ускорение.
	if math.Hypot(g.head.x-g.food.x, g.head.z-g.food.z) < 0.78 {
		g.score += 10
		g.segments += g.grow
		g.speed = math.Min(g.speedMax, g.speed+0.15)
		g.pop = 1
		g.spawnFood()
	}

	g.sampleBody()

	// Столкновение с собственным телом. Первые несколько точек возле головы
	// пропускаем, иначе змейка сразу считала бы шею препятствием.
	for i := 3; i < len(g.body); i++ {
		b := g.body[i]
		if math.Hypot(g.head.x-b.x, g.head.z-b.z) < 0.55 {
			g.gameOver()
			return
		}
	}
}

// trimTrail обрезает след так, чтобы в нём оставалось ровно столько длины,
// сколько нужно текущему телу змейки.
func (g *game) trimTrail() {
	need := float64(g.segments)*spacing + 4
	acc := 0.0
	for i := 1; i < len(g.trail); i++ {
		acc += math.Hypot(g.trail[i].x-g.trail[i-1].x, g.trail[i].z-g.trail[i-1].z)
		if acc > need {
			g.trail = g.trail[:i+1]
			return
		}
	}
}

// sampleBody идёт по следу и ставит точку тела каждые spacing единиц,
// начиная чуть позади головы. Эти точки — центры шаров тела.
func (g *game) sampleBody() {
	g.body = g.body[:0]
	if len(g.trail) < 2 {
		return
	}
	target := spacing
	traveled := 0.0
	a := g.trail[0]
	for i := 1; i < len(g.trail) && len(g.body) < g.segments; i++ {
		b := g.trail[i]
		d := math.Hypot(b.x-a.x, b.z-a.z)
		if d > 0 {
			// На одном отрезке следа может оказаться несколько точек тела.
			for traveled+d >= target && len(g.body) < g.segments {
				t := (target - traveled) / d
				g.body = append(g.body, v3(a.x+(b.x-a.x)*t, 0.45, a.z+(b.z-a.z)*t))
				target += spacing
			}
		}
		traveled += d
		a = b
	}
}

// ------------------------------------------------------------------ рекорд

// bestPath возвращает путь к файлу рекорда в пользовательском конфиге.
// Пустая строка означает, что конфиг-директория недоступна.
func bestPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, bestKey, "best")
}

// loadBest читает сохранённый рекорд; при любой ошибке возвращает 0.
func loadBest() int {
	p := bestPath()
	if p == "" {
		return 0
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return 0
	}
	n, _ := strconv.Atoi(strings.TrimSpace(string(data)))
	return n
}

// saveBest записывает рекорд, создавая директорию при необходимости.
func saveBest(n int) {
	p := bestPath()
	if p == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return
	}
	_ = os.WriteFile(p, []byte(strconv.Itoa(n)), 0o644)
}
