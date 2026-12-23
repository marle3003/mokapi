package runtime

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"mokapi/config/dynamic"
	"mokapi/safe"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	log "github.com/sirupsen/logrus"
)

const (
	// PlaygroundMaxSourceSize is the largest source of a playground script in bytes.
	PlaygroundMaxSourceSize = 1 << 20
	// PlaygroundMaxOutputLines is the number of output lines kept per script, the oldest are dropped.
	PlaygroundMaxOutputLines = 500
)

var (
	ErrPlaygroundInvalidInput = errors.New("invalid playground input")
	ErrPlaygroundNotStarted   = errors.New("playground is not running")

	playgroundName = regexp.MustCompile(`^[A-Za-z0-9._-]+\.(js|ts)$`)
)

type PlaygroundStatus string

const (
	PlaygroundRunning PlaygroundStatus = "running"
	PlaygroundError   PlaygroundStatus = "error"
)

type PlaygroundScript struct {
	Name   string                 `json:"name"`
	Source string                 `json:"source"`
	Status PlaygroundStatus       `json:"status"`
	Error  *PlaygroundScriptError `json:"error,omitempty"`
}

// PlaygroundScriptError is a failed load of a script. Line and Column are 0 if the message has no position.
type PlaygroundScriptError struct {
	Message string `json:"message"`
	Line    int    `json:"line,omitempty"`
	Column  int    `json:"column,omitempty"`
}

// PlaygroundLine is a line of the output of a script. EventId is set for lines written while
// handling an event (request, message, job run).
type PlaygroundLine struct {
	Seq     int       `json:"seq"`
	Time    time.Time `json:"time"`
	Level   string    `json:"level"`
	Message string    `json:"message"`
	EventId string    `json:"eventId,omitempty"`
}

// PlaygroundStore holds the scripts that users run from the dashboard. It is the config provider
// of these scripts: a script reaches the engine as a config event like a script file, so it shows
// up in the configs and the search. The store only lives in memory.
type PlaygroundStore struct {
	m       sync.Mutex
	events  chan<- dynamic.ConfigEvent
	done    <-chan struct{}
	runs    int
	scripts map[string]*playgroundScript
}

type playgroundScript struct {
	PlaygroundScript
	// run is the checksum of the config event of the current run. A load result of an older run
	// carries another checksum and is dropped.
	run     []byte
	lastSeq int
	lines   []PlaygroundLine
}

// Start receives the channel of the config watcher. It makes the store a dynamic.Provider.
func (s *PlaygroundStore) Start(events chan dynamic.ConfigEvent, pool *safe.Pool) error {
	done := make(chan struct{})
	pool.Go(func(ctx context.Context) {
		<-ctx.Done()
		close(done)
	})

	s.m.Lock()
	defer s.m.Unlock()
	s.events, s.done = events, done
	return nil
}

// Read always fails: a playground script can't import another one.
func (s *PlaygroundStore) Read(u *url.URL) (*dynamic.Config, error) {
	return nil, fmt.Errorf("playground scripts can't be read by other scripts: %v", u)
}

// Run loads the script, or replaces it if it already runs. It always reloads, also with an
// unchanged source, to run the top-level code again.
func (s *PlaygroundStore) Run(name, source string) (PlaygroundScript, error) {
	if err := validatePlaygroundInput(name, &source); err != nil {
		return PlaygroundScript{}, err
	}

	s.m.Lock()
	if s.events == nil {
		s.m.Unlock()
		return PlaygroundScript{}, ErrPlaygroundNotStarted
	}
	s.runs++
	evt := playgroundEvent(name, source, s.runs)
	if _, known := s.scripts[name]; known {
		evt.Event = dynamic.Update
	}
	script := s.get(name)
	script.Source, script.Status, script.Error = source, PlaygroundRunning, nil
	script.run = evt.Config.Info.Checksum
	result := script.PlaygroundScript
	events, done := s.events, s.done
	s.m.Unlock()

	if err := send(events, done, evt); err != nil {
		return PlaygroundScript{}, err
	}
	log.Infof("playground script %v started", name)
	return result, nil
}

// Stop removes the script with its handlers, jobs and output. A script that doesn't run is not an error.
func (s *PlaygroundStore) Stop(name string) error {
	if err := validatePlaygroundInput(name, nil); err != nil {
		return err
	}

	s.m.Lock()
	_, known := s.scripts[name]
	delete(s.scripts, name)
	events, done := s.events, s.done
	s.m.Unlock()
	if !known {
		return nil
	}

	log.Infof("playground script %v stopped", name)
	return send(events, done, dynamic.ConfigEvent{Name: playgroundUrl(name).String(), Event: dynamic.Delete})
}

func (s *PlaygroundStore) List() []PlaygroundScript {
	s.m.Lock()
	defer s.m.Unlock()

	list := make([]PlaygroundScript, 0, len(s.scripts))
	for _, script := range s.scripts {
		list = append(list, script.PlaygroundScript)
	}
	slices.SortFunc(list, func(a, b PlaygroundScript) int { return strings.Compare(a.Name, b.Name) })
	return list
}

// Output returns the lines with a seq greater than since and the seq to ask for next time.
// ok is false for an unknown script.
func (s *PlaygroundStore) Output(name string, since int) (lines []PlaygroundLine, next int, ok bool) {
	s.m.Lock()
	defer s.m.Unlock()

	script, ok := s.scripts[name]
	if !ok {
		return nil, 0, false
	}
	lines = []PlaygroundLine{}
	for _, l := range script.lines {
		if l.Seq > since {
			lines = append(lines, l)
		}
	}
	return lines, script.lastSeq, true
}

// Log adds a line to the output of a running script. A line of a script that was stopped is dropped.
func (s *PlaygroundStore) Log(name, level, message, eventId string) {
	s.m.Lock()
	defer s.m.Unlock()

	if script, ok := s.scripts[name]; ok {
		script.add(level, message, eventId)
	}
}

// Loaded reports that the engine ran the top-level code of the script in the run with the
// given checksum. The result of an older run is dropped.
func (s *PlaygroundStore) Loaded(name string, run []byte) {
	s.m.Lock()
	defer s.m.Unlock()

	if script, ok := s.currentRun(name, run); ok {
		script.add("log", name+" loaded", "")
	}
}

// LoadFailed reports that the script can't be loaded in the run with the given checksum, e.g.
// because of a syntax error or an error in its top-level code. The result of an older run is dropped.
func (s *PlaygroundStore) LoadFailed(name string, run []byte, err error) {
	s.m.Lock()
	defer s.m.Unlock()

	script, ok := s.currentRun(name, run)
	if !ok {
		return
	}
	line, column := errorPosition(name, err.Error())
	script.Status = PlaygroundError
	script.Error = &PlaygroundScriptError{Message: err.Error(), Line: line, Column: column}
	script.add("error", err.Error(), "")
}

// currentRun returns the script if it still runs with the given checksum. The caller holds s.m.
func (s *PlaygroundStore) currentRun(name string, run []byte) (*playgroundScript, bool) {
	script, ok := s.scripts[name]
	if !ok || !bytes.Equal(script.run, run) {
		return nil, false
	}
	return script, true
}

// get returns the script and creates it if necessary. The caller holds s.m.
func (s *PlaygroundStore) get(name string) *playgroundScript {
	if s.scripts == nil {
		s.scripts = map[string]*playgroundScript{}
	}
	script, ok := s.scripts[name]
	if !ok {
		script = &playgroundScript{PlaygroundScript: PlaygroundScript{Name: name}}
		s.scripts[name] = script
	}
	return script
}

func (p *playgroundScript) add(level, message, eventId string) {
	p.lastSeq++
	p.lines = append(p.lines, PlaygroundLine{Seq: p.lastSeq, Time: time.Now(), Level: level, Message: message, EventId: eventId})
	if len(p.lines) > PlaygroundMaxOutputLines {
		p.lines = slices.Clone(p.lines[len(p.lines)-PlaygroundMaxOutputLines:])
	}
}

func validatePlaygroundInput(name string, source *string) error {
	if !playgroundName.MatchString(name) {
		return fmt.Errorf("%w: script name must consist of letters, digits, '.', '_' or '-' and end with .js or .ts", ErrPlaygroundInvalidInput)
	}
	if source != nil && len(*source) > PlaygroundMaxSourceSize {
		return fmt.Errorf("%w: source is larger than %d bytes", ErrPlaygroundInvalidInput, PlaygroundMaxSourceSize)
	}
	return nil
}

func playgroundUrl(name string) *url.URL {
	return &url.URL{Scheme: dynamic.PlaygroundProvider, Path: "/" + name, OmitHost: true}
}

// playgroundEvent builds the event of a run. The run counter is part of the checksum, so the
// config watcher doesn't skip a run with an unchanged source.
func playgroundEvent(name, source string, run int) dynamic.ConfigEvent {
	u := playgroundUrl(name)
	checksum := sha256.Sum256([]byte(strconv.Itoa(run) + "\x00" + source))
	return dynamic.ConfigEvent{
		Name:  u.String(),
		Event: dynamic.Create,
		Config: &dynamic.Config{
			Info: dynamic.ConfigInfo{Provider: dynamic.PlaygroundProvider, Url: u, Checksum: checksum[:], Time: time.Now()},
			Raw:  []byte(source),
		},
	}
}

// send fails instead of blocking when Mokapi shuts down and nobody reads the events anymore.
func send(events chan<- dynamic.ConfigEvent, done <-chan struct{}, evt dynamic.ConfigEvent) error {
	select {
	case events <- evt:
		return nil
	case <-done:
		return ErrPlaygroundNotStarted
	}
}

// errorPosition finds the position of the script in an error message. Both the compiler
// ("script error: ...: /orders.ts:3:7") and a goja exception ("Error: boom at /orders.ts:3:7(5)")
// name the script with its path.
func errorPosition(name, message string) (line, column int) {
	re := regexp.MustCompile(regexp.QuoteMeta("/"+name) + `:(\d+):(\d+)`)
	m := re.FindStringSubmatch(message)
	if m == nil {
		return 0, 0
	}
	line, _ = strconv.Atoi(m[1])
	column, _ = strconv.Atoi(m[2])
	return line, column
}
