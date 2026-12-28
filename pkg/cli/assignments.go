package cli

// assignment is one value a flag received from the environment or the command line.
type assignment struct {
	Source Source
	// Name is how the user wrote it: the environment variable or the flag with its dashes
	Name string
	// Values are the raw arguments
	Values []string
	// value is what the flag held after this assignment, as the binder receives it
	value any
	// appended tells that the assignment added to the list of the previous one instead of replacing it
	appended bool
	// lost tells that the flag doesn't hold this assignment anymore
	lost bool
}

// record notes an assignment of the flag, unless the flag ignored it.
func (f *Flag) record(name string, values []string, source Source) {
	if !f.Value.IsSet() || f.Value.Source() != source || f.ignoresEmptyValue(values) {
		return
	}

	appended := false
	if l, ok := f.Value.(interface{ Added() bool }); ok {
		appended = l.Added()
	}
	if !appended {
		for i := range f.assignments {
			f.assignments[i].lost = true
		}
	}

	f.assignments = append(f.assignments, assignment{
		Source:   source,
		Name:     name,
		Values:   append([]string(nil), values...),
		value:    snapshot(f.Value.Value()),
		appended: appended,
	})
}

// ignoresEmptyValue is true for a number flag that is set with an empty value: it keeps the number it has.
func (f *Flag) ignoresEmptyValue(values []string) bool {
	return f.Type == "int" && len(values) == 1 && values[0] == ""
}

// snapshot copies a list, because the flag adds to it with the next assignment.
func snapshot(v any) any {
	if list, ok := v.([]string); ok {
		return append([]string(nil), list...)
	}
	return v
}

// heldOrigin is where the value that the flag holds comes from: its last assignment that was not lost.
func (f *Flag) heldOrigin() *origin {
	for i := len(f.assignments) - 1; i >= 0; i-- {
		if a := f.assignments[i]; !a.lost {
			return &origin{source: a.Source, name: a.Name}
		}
	}
	return &origin{source: f.Value.Source()}
}
