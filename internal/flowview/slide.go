package flowview

import "time"

// slide is the way of a card to its place, which takes moveTime. It ends at rest,
// and starts with the speed the card has, so that a card whose place changes
// while it is on its way goes on and does not start over.
type slide struct {
	from, to point
	speed    point // at the start, in pixels per moveTime
	start    time.Time
}

// turn returns the way to another place from where the card is at now.
func (s slide) turn(to point, now time.Time) slide {
	at, speed := s.at(now)
	return slide{from: at, to: to, speed: speed, start: now}
}

// at returns where the card is, and its speed there in pixels per moveTime.
func (s slide) at(now time.Time) (at, speed point) {
	t := float64(now.Sub(s.start)) / float64(moveTime)
	if t >= 1 {
		return s.to, point{}
	}
	t = max(0, t)
	at.x, speed.x = hermite(s.from.x, s.to.x, s.speed.x, t)
	at.y, speed.y = hermite(s.from.y, s.to.y, s.speed.y, t)
	return at, speed
}

// hermite returns the point at t, 0 to 1, of the cubic curve that starts at from
// with a speed and ends at to with none, and the speed at that point.
func hermite(from, to, speed, t float64) (at, now float64) {
	way := to - from
	at = from + way*t*t*(3-2*t) + speed*t*(1-t)*(1-t)
	now = way*6*t*(1-t) + speed*(1-t)*(1-3*t)
	return at, now
}
