# Змейка 3D

Нативная трёхмерная змейка на Go и [Ebiten](https://ebitengine.org/). Игра
открывается в отдельном окне; вся 3D-сцена проецируется вручную, без
3D-движка.

## Скриншоты

<table>
  <tr>
    <td><a href="screenshots/menu.png"><img src="screenshots/menu.png" alt="Меню выбора режима" width="100%"></a></td>
    <td><a href="screenshots/classic.png"><img src="screenshots/classic.png" alt="Классический режим" width="100%"></a></td>
    <td><a href="screenshots/maze.png"><img src="screenshots/maze.png" alt="Режим лабиринта" width="100%"></a></td>
  </tr>
  <tr>
    <td align="center">Меню</td>
    <td align="center">Классика</td>
    <td align="center">Лабиринт</td>
  </tr>
</table>

## Запуск

```sh
make run     # собрать и открыть окно
make build   # собрать bin/snake
./bin/snake
```

На Linux для сборки нужны cgo и заголовки X11/OpenGL (`libgl1-mesa-dev`,
`libx11-dev`, `libxcursor-dev`, `libxrandr-dev`, `libxinerama-dev`,
`libxi-dev`). С `CGO_ENABLED=0` игровой бинарник не собирается, но тесты
работают без дисплея.

## Управление

Змейка движется непрерывно, поэтому повороты плавные:

- `A` / `←` и `D` / `→` — поворот влево и вправо;
- `Пробел` или `P` — пауза;
- `R` — начать заново;
- `Esc` — закрыть игру;
- перетаскивание мышью — вращение камеры, колесо — масштаб.

## Режимы

- **Классика** — открытая арена.
- **Лабиринт** — случайный лабиринт 5×5.

Режим выбирается в меню клавишами `1` / `2`, клавишей `Tab` или кнопками
мышью. Рекорд сохраняется в `os.UserConfigDir()/snake3d/best`.

## Разработка

```sh
make test   # тесты, работают без DISPLAY
make lint   # проверка gofmt + go vet
make fmt    # форматирование
```

Модуль называется `github.com/Kirill-Mizg/snake3d`.
