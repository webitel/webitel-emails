package logging

import "time"

// repeatedEvery is how often a failure that keeps repeating is logged again.
const repeatedEvery = time.Minute

// Repeated limits a failure that a loop meets on every tick to one record a
// minute. The zero value is ready to use; it is not safe for concurrent use.
type Repeated struct {
	last       time.Time
	suppressed int
}

// Failed tells whether to log the failure now and how many were not logged
// since the last record.
func (r *Repeated) Failed(now time.Time) (bool, int) {
	if !r.last.IsZero() && now.Sub(r.last) < repeatedEvery {
		r.suppressed++

		return false, 0
	}

	suppressed := r.suppressed
	r.last, r.suppressed = now, 0

	return true, suppressed
}

// Recovered tells whether a failure was logged since the last success.
func (r *Repeated) Recovered() bool {
	failing := !r.last.IsZero()
	r.last, r.suppressed = time.Time{}, 0

	return failing
}
