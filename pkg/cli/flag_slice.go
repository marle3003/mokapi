package cli

import (
	"fmt"
	"strings"
)

type stringSliceFlag struct {
	value   []string
	explode bool
	isSet   bool
	source  Source
	// added tells that the last Set added to the list instead of replacing it
	added bool
}

func (f *stringSliceFlag) Set(values []string, source Source) error {
	if f.source > source {
		return nil
	}

	// a higher source replaces the list of a lower one; the same source accumulates
	keep := f.isSet && source == f.source
	if !keep {
		f.value = nil
	}
	f.added = false

	if len(values) == 1 {
		if !f.explode {
			values = splitArrayItems(values[0])
		}
		if len(values) == 1 {
			f.value = append(f.value, values[0])
			f.added = keep
		} else {
			f.value = values
		}
	} else {
		f.value = values
	}
	f.isSet = true
	f.source = source
	return nil
}

func (f *stringSliceFlag) Value() any {
	return f.value
}

func (f *stringSliceFlag) IsSet() bool {
	return f.isSet
}

func (f *stringSliceFlag) Source() Source {
	return f.source
}

func (f *stringSliceFlag) Added() bool {
	return f.added
}

func (f *stringSliceFlag) String() string {
	return strings.Join(f.value, ",")
}

func (fs *FlagSet) StringSlice(name string, defaultValue []string, explode bool, doc FlagDoc) *FlagBuilder {
	return fs.StringSliceShort(name, "", defaultValue, explode, doc)
}

func (fs *FlagSet) StringSliceShort(name string, short string, defaultValue []string, explode bool, doc FlagDoc) *FlagBuilder {
	v := &stringSliceFlag{value: defaultValue, explode: explode}
	f := &Flag{Name: name, Shorthand: short, Value: v, DefaultValue: defaultValue, FlagDoc: doc, Type: "list"}
	fs.setFlag(f)
	return &FlagBuilder{flag: f}
}

func (fs *FlagSet) GetStringSlice(name string) []string {
	v, ok := fs.GetValue(name)
	if !ok {
		panic(FlagNotFound{Name: name})
	}
	s, ok := v.([]string)
	if !ok {
		panic(fmt.Sprintf("flag '%s' is not a string slice", name))
	}
	return s
}
