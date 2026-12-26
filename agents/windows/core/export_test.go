package core

// For tests from outside, which can use the pretended computer.

func (a *Agent) LookAround(s Senser, asked bool) { a.lookAround(s, asked) }

func (a *Agent) Active() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.inForce
}
