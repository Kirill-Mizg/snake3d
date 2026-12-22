package main

import (
	"log"

	"github.com/hajimehoshi/ebiten/v2"
)

// main настраивает окно и запускает игровой цикл Ebiten.
func main() {
	ebiten.SetWindowSize(1100, 800)                                // размер окна по умолчанию
	ebiten.SetWindowTitle("Змейка 3D")                             // заголовок окна
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled) // окно можно растягивать
	ebiten.SetTPS(60)                                              // 60 обновлений логики в секунду

	// ebiten.Termination — штатный способ выйти из игры, например по Esc.
	if err := ebiten.RunGame(newGame()); err != nil && err != ebiten.Termination {
		log.Fatal(err)
	}
}
