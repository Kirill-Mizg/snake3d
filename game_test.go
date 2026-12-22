package main

import "testing"

// TestEatingScoresAndGrows проверяет, что съеденная еда даёт очки и рост.
func TestEatingScoresAndGrows(t *testing.T) {
	g := newGame()
	g.startGame()

	// Ставим еду прямо перед головой и делаем несколько шагов.
	g.food = v3(g.head.x+1, 0.75, g.head.z)
	before := g.segments

	for i := 0; i < 20 && g.score == 0; i++ {
		g.step(1.0 / 120.0)
	}

	if g.score != 10 {
		t.Fatalf("score = %d, want 10", g.score)
	}
	if g.segments != before+3 {
		t.Fatalf("segments = %d, want %d", g.segments, before+3)
	}
}

// TestWallEndsGame проверяет, что выезд за внешнюю стену завершает игру.
func TestWallEndsGame(t *testing.T) {
	g := newGame()
	g.startGame()

	// Ставим голову вплотную к границе и двигаем её наружу.
	g.head = v3(bound-0.01, 0.5, 0)
	g.angle = 0
	g.step(1.0 / 120.0)

	if g.state != stateOver {
		t.Fatalf("state = %v, want stateOver", g.state)
	}
}

// TestTurnChangesHeading проверяет, что поворот меняет угол движения.
func TestTurnChangesHeading(t *testing.T) {
	g := newGame()
	g.startGame()

	g.turn = 1
	before := g.angle
	g.step(0.1)

	if g.angle <= before {
		t.Fatalf("angle did not increase: before %f, after %f", before, g.angle)
	}
}

// TestMazeModeHasWallsAndOpenStart проверяет, что лабиринт генерируется,
// а голова и тело не начинают игру внутри стены.
func TestMazeModeHasWallsAndOpenStart(t *testing.T) {
	g := newGame()
	g.selectMode(modeMaze)

	if g.mode != modeMaze {
		t.Fatalf("mode = %v, want modeMaze", g.mode)
	}
	if len(g.maze) == 0 {
		t.Fatal("maze mode generated no walls")
	}
	if g.mazeHit(g.head.x, g.head.z, 0.42) {
		t.Fatalf("head starts inside a wall at %v", g.head)
	}
	for _, b := range g.body {
		if g.mazeHit(b.x, b.z, 0.34) {
			t.Fatalf("body starts inside a wall at %v", b)
		}
	}
}

// TestMazeWallEndsGame проверяет смерть при столкновении со стеной лабиринта.
func TestMazeWallEndsGame(t *testing.T) {
	g := newGame()
	g.selectMode(modeMaze)
	g.startGame()

	// Ставим голову в центр первой стены — шаг должен завершить партию.
	w := g.maze[0]
	g.head = v3(w.x, 0.5, w.z)
	g.step(1.0 / 120.0)

	if g.state != stateOver {
		t.Fatalf("state = %v, want stateOver", g.state)
	}
}

// TestSwitchBackToClassicClearsMaze проверяет, что при возврате в классику
// стены лабиринта убираются и восстанавливаются её параметры.
func TestSwitchBackToClassicClearsMaze(t *testing.T) {
	g := newGame()
	g.selectMode(modeMaze)
	g.selectMode(modeClassic)

	if len(g.maze) != 0 {
		t.Fatalf("maze not cleared: %d walls", len(g.maze))
	}
	if g.speed != startSpeed {
		t.Fatalf("speed = %f, want %f", g.speed, startSpeed)
	}
}

// TestStartKeepsReadyLayout проверяет, что старт из меню не пересоздаёт
// лабиринт: игрок начинает ровно в той раскладке, которую видел.
func TestStartKeepsReadyLayout(t *testing.T) {
	g := newGame()
	g.selectMode(modeMaze)
	first := append([]wallSeg(nil), g.maze...)
	g.startGame()

	if len(g.maze) != len(first) {
		t.Fatalf("maze regenerated on start: %d vs %d walls", len(g.maze), len(first))
	}
	for i := range first {
		if first[i] != g.maze[i] {
			t.Fatalf("wall %d changed on start", i)
		}
	}
}
