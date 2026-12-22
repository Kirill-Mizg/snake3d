package main

import "math"

// vec3 — трёхмерный вектор, используемый для позиций, направлений и нормалей.
type vec3 struct {
	x, y, z float64
}

// v3 — короткий конструктор вектора.
func v3(x, y, z float64) vec3 { return vec3{x, y, z} }

// add складывает два вектора покомпонентно.
func (a vec3) add(b vec3) vec3 { return vec3{a.x + b.x, a.y + b.y, a.z + b.z} }

// sub вычитает вектор b из вектора a.
func (a vec3) sub(b vec3) vec3 { return vec3{a.x - b.x, a.y - b.y, a.z - b.z} }

// mul умножает вектор на скаляр.
func (a vec3) mul(s float64) vec3 { return vec3{a.x * s, a.y * s, a.z * s} }

// dot возвращает скалярное произведение векторов.
func (a vec3) dot(b vec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }

// cross возвращает векторное произведение векторов.
func (a vec3) cross(b vec3) vec3 {
	return vec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

// norm возвращает единичный вектор того же направления.
func (a vec3) norm() vec3 {
	l := math.Sqrt(a.dot(a))
	if l == 0 {
		return vec3{}
	}
	return a.mul(1 / l)
}

// clamp ограничивает значение v диапазоном [lo, hi].
func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// camera — орбитальная камера вокруг начала координат. Она хранит углы,
// расстояние до центра и вычисленные базисные векторы для проекции.
type camera struct {
	theta, phi, radius  float64
	eye, right, up, fwd vec3
	w, h                int
	focal               float64
}

// update пересчитывает положение камеры и фокусное расстояние под размер окна.
func (c *camera) update(w, h int) {
	c.w, c.h = w, h
	sp, cp := math.Sin(c.phi), math.Cos(c.phi)
	st, ct := math.Sin(c.theta), math.Cos(c.theta)

	// Сферические координаты: theta — поворот вокруг вертикали, phi — наклон.
	c.eye = v3(c.radius*sp*ct, c.radius*cp, c.radius*sp*st)
	c.fwd = c.eye.mul(-1).norm()
	c.right = c.fwd.cross(v3(0, 1, 0)).norm()
	c.up = c.right.cross(c.fwd).norm()
	c.focal = float64(h) / 2 / math.Tan(math.Pi*50/360) // вертикальный угол обзора 50°
}

// project переводит мировую точку в экранные координаты. Возвращает x, y,
// глубину вдоль взгляда камеры и признак того, что точка перед камерой.
func (c *camera) project(p vec3) (float64, float64, float64, bool) {
	d := p.sub(c.eye)
	cz := d.dot(c.fwd)
	if cz <= 0.2 {
		return 0, 0, 0, false
	}
	cx := d.dot(c.right)
	cy := d.dot(c.up)
	return float64(c.w)/2 + cx*c.focal/cz, float64(c.h)/2 - cy*c.focal/cz, cz, true
}
