package debate

// Pipeline is an ordered sequence of StepDefs that defines a debate flow.
// Debates are defined by composing existing building blocks — no library
// changes needed for new formats.
type Pipeline struct {
	Steps []StepDef
}

// Append adds a step to the end of the pipeline.
func (p *Pipeline) Append(step StepDef) {
	p.Steps = append(p.Steps, step)
}

// Insert adds a step at the given index, shifting existing steps right.
func (p *Pipeline) Insert(index int, step StepDef) {
	if index < 0 {
		index = 0
	}
	if index > len(p.Steps) {
		index = len(p.Steps)
	}
	p.Steps = append(p.Steps, StepDef{})
	copy(p.Steps[index+1:], p.Steps[index:])
	p.Steps[index] = step
}

// Remove removes the step at the given index.
func (p *Pipeline) Remove(index int) {
	if index < 0 || index >= len(p.Steps) {
		return
	}
	p.Steps = append(p.Steps[:index], p.Steps[index+1:]...)
}

// Replace replaces the step at the given index.
func (p *Pipeline) Replace(index int, step StepDef) {
	if index < 0 || index >= len(p.Steps) {
		return
	}
	p.Steps[index] = step
}

// FindByName returns the index of the first step with the given name, or -1.
func (p *Pipeline) FindByName(name string) int {
	for i, s := range p.Steps {
		if s.StepName == name {
			return i
		}
	}
	return -1
}
