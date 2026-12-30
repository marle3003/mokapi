package dynamictest

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// RingLink is how a schema of a ring leads to the next one. A circle of schemas can pass through any of
// them, and each one shares a different part of its target with the schema that refers to it.
type RingLink string

const (
	LinkProperty             RingLink = "property"
	LinkItems                RingLink = "items"
	LinkAllOf                RingLink = "allOf"
	LinkAdditionalProperties RingLink = "additionalProperties"
)

var RingLinks = []RingLink{LinkProperty, LinkItems, LinkAllOf, LinkAdditionalProperties}

// Schema returns a schema of a ring: an object with the property "id" and the property "next", which
// leads to the schema that ref refers to. The YAML is in flow style, so it can be put at any indentation.
func (l RingLink) Schema(ref string) string {
	var next string
	switch l {
	case LinkProperty:
		next = fmt.Sprintf("{$ref: '%v'}", ref)
	case LinkItems:
		next = fmt.Sprintf("{type: array, items: {$ref: '%v'}}", ref)
	case LinkAllOf:
		next = fmt.Sprintf("{allOf: [{$ref: '%v'}]}", ref)
	case LinkAdditionalProperties:
		next = fmt.Sprintf("{type: object, additionalProperties: {$ref: '%v'}}", ref)
	default:
		panic("unknown link " + string(l))
	}
	return fmt.Sprintf("{type: object, properties: {id: {type: string}, next: %v}}", next)
}

// Hop returns the steps from a schema of a ring to the next one. "next" is the property, "[]" the items
// of an array, "allOf" the first schema of allOf and "additionalProperties" what its name says.
func (l RingLink) Hop() []string {
	switch l {
	case LinkItems:
		return []string{"next", "[]"}
	case LinkAllOf:
		return []string{"next", "allOf"}
	case LinkAdditionalProperties:
		return []string{"next", "additionalProperties"}
	default:
		return []string{"next"}
	}
}

// RingContainer is where the schemas of a ring are written in a file. The ones in $defs are parsed with the
// schema that holds them, so a circle is parsed once more before the references lead to it. The ones in
// "not" aren't parsed before something refers to them, like the schemas of the components of an OpenAPI file.
type RingContainer struct {
	Name    string
	header  string
	indent  string
	pointer string
}

var (
	RingInDefs     = RingContainer{Name: "$defs", header: "$defs:\n", indent: "  ", pointer: "#/$defs/"}
	RingInNot      = RingContainer{Name: "not", header: "not:\n  properties:\n", indent: "    ", pointer: "#/not/properties/"}
	RingContainers = []RingContainer{RingInDefs, RingInNot}
)

// Document returns a schema file with the schemas S0 to S<size-1> of a ring, and a root that refers to S0.
func (c RingContainer) Document(link RingLink, size int) string {
	doc := c.header
	for i := 0; i < size; i++ {
		doc += fmt.Sprintf("%vS%d: %v\n", c.indent, i, link.Schema(fmt.Sprintf("%vS%d", c.pointer, (i+1)%size)))
	}
	return doc + fmt.Sprintf("$ref: '%vS0'\n", c.pointer)
}

// RequireEnds calls f and fails the test if it takes longer than a few seconds. Code that walks through
// schemas that refer to each other has to end. A stack overflow can't be recovered from: use a process of its
// own for code that may have one.
func RequireEnds(t *testing.T, f func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		f()
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("it doesn't end, the schemas refer to each other")
	}
}

// RunInChildProcess runs the calling test again in a process of its own and reports whether it is that
// process. A parent test returns right after the call. It is for failures that Go can't recover from, like a
// stack overflow: they end the whole test binary.
func RunInChildProcess(t *testing.T) (isChild bool) {
	t.Helper()
	const child = "MOKAPI_TEST_CHILD_PROCESS"
	if os.Getenv(child) != "" {
		return true
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^"+t.Name()+"$")
	cmd.Env = append(os.Environ(), child+"=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		lines := strings.Split(string(out), "\n")
		t.Fatalf("%v\n%v", err, strings.Join(lines[:min(len(lines), 8)], "\n"))
	}
	return false
}
