package cli

import (
	"errors"
	"fmt"
	"strconv"
)

type intFlag struct {
	value  int
	isSet  bool
	source Source
}

func (f *intFlag) Set(values []string, source Source) error {
	if f.source > source {
		return nil
	}

	if len(values) != 1 {
		return fmt.Errorf("expected 1 value, got %d", len(values))
	}
	if values[0] == "" {
		return nil
	}

	s := values[0]
	v, err := strconv.Atoi(s)
	if err != nil {
		err = errors.Unwrap(err)
		return fmt.Errorf("parsing %s: %w", s, err)
	}
	f.value = v
	f.isSet = true
	f.source = source
	return nil
}

func (f *intFlag) Value() any {
	return f.value
}

func (f *intFlag) IsSet() bool {
	return f.isSet
}

func (f *intFlag) Source() Source {
	return f.source
}

func (f *intFlag) String() string {
	return fmt.Sprintf("%d", f.value)
}

func (fs *FlagSet) Int(name string, defaultValue int, doc FlagDoc) *FlagBuilder {
	return fs.IntShort(name, "", defaultValue, doc)
}

func (fs *FlagSet) IntShort(name string, short string, defaultValue int, doc FlagDoc) *FlagBuilder {
	v := &intFlag{value: defaultValue}
	f := &Flag{Name: name, Shorthand: short, Value: v, DefaultValue: defaultValue, FlagDoc: doc, Type: "int"}
	fs.setFlag(f)
	return &FlagBuilder{flag: f}
}

func (fs *FlagSet) GetInt(name string) int {
	v, ok := fs.GetValue(name)
	if !ok {
		panic(FlagNotFound{Name: name})
	}
	b, ok := v.(int)
	if !ok {
		panic(fmt.Sprintf("flag '%s' is not a int", name))
	}
	return b
}
