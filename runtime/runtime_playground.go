package runtime

import (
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
	Name   string           `json:"name"`
	Source string           `json:"source"`
	Status PlaygroundStatus `json:"status"`
	// Run is the number of the current run. It counts the runs of all scripts.
	Run int `json:"run"`
	// Loaded is the time when the current run was loaded or failed, nil until then.
	Loaded *time.Time             `json:"loaded,omitempty"`
	Error  *PlaygroundScriptError `json:"error,omitempty"`
}

// PlaygroundScriptError is a failed load of a script. Line and Column are 0 if the message has no position.
type PlaygroundScriptError struct {
	Message string `json:"message"`
	Line    int    `json:"line,omitempty"`
	Column  int    `json:"column,omitempty"`
}

// Kinds of the lines Mokapi writes itself. A line that the script logged has no kind.
const (
	PlaygroundLineLoaded  = "loaded"
	PlaygroundLineFailed  = "failed"
	PlaygroundLineHandled = "handled"
)

// PlaygroundLine is a line of the output of a script. EventId is set for lines written while
// handling an event (request, message, job run). Run is the number of the run that wrote the line,
// also for a late line of an older run. A handled line has an EventId and no message: a handler
// or job run ended without logging anything.
type PlaygroundLine struct {
	Seq     int       `json:"seq"`
	Run     int       `json:"run"`
	Time    time.Time `json:"time"`
	Level   string    `json:"level"`
	Kind    string    `json:"kind,omitempty"`
	Message string    `json:"message"`
	EventId string    `json:"eventId,omitempty"`
}

// PlaygroundStore holds the scripts that users run from the dashboard. It is the config provider
// of these scripts: a script reaches the engine as a config event like a script file, so it shows
// up in the configs and the search. The store only lives in memory.
type PlaygroundStore struct {
	m      sync.Mutex
	events chan<- dynamic.ConfigEvent
	done   <-chan struct{}
	runs   int
	// lastSeq is the seq of the newest line of all scripts. It isn't reset by Stop, so a client that
	// polls never misses the lines of a script that was stopped and run again.
	lastSeq int
	scripts map[string]*playgroundScript
}

type playgroundScript struct {
	PlaygroundScript
	// runs maps the checksum of the config event of each run to its number. A line or load result
	// reports the checksum of its run: an older run is still known, a run of a script that was
	// stopped isn't, not even if a script with the same name runs again.
	runs  map[string]int
	lines []PlaygroundLine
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
	script.Run, script.Loaded = s.runs, nil
	script.runs[string(evt.Config.Info.Checksum)] = s.runs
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
	return lines, s.lastSeq, true
}

// Log adds a line to the output of a running script. run is the checksum of the run that wrote the
// line, it can be an older one than the current. A line of a stopped script is dropped.
func (s *PlaygroundStore) Log(name string, run []byte, level, message, eventId string) {
	s.add(name, run, PlaygroundLine{Level: level, Message: message, EventId: eventId})
}

// Handled reports that a handler or job run for the event ended without logging anything or failing.
func (s *PlaygroundStore) Handled(name string, run []byte, eventId string) {
	s.add(name, run, PlaygroundLine{Level: "log", Kind: PlaygroundLineHandled, EventId: eventId})
}

// Loaded reports that the engine ran the top-level code of the script in the run with the
// given checksum. The result of an older run is dropped.
func (s *PlaygroundStore) Loaded(name string, run []byte) {
	s.m.Lock()
	defer s.m.Unlock()

	if script, ok := s.currentRun(name, run); ok {
		script.markLoaded()
		s.addLine(script, script.Run, PlaygroundLine{Level: "log", Kind: PlaygroundLineLoaded, Message: name + " loaded"})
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
	message, line, column := describeLoadError(name, err)
	script.Status = PlaygroundError
	script.Error = &PlaygroundScriptError{Message: message, Line: line, Column: column}
	script.markLoaded()
	s.addLine(script, script.Run, PlaygroundLine{Level: "error", Kind: PlaygroundLineFailed, Message: message})
}

// currentRun returns the script if its current run has the given checksum. The caller holds s.m.
func (s *PlaygroundStore) currentRun(name string, run []byte) (*playgroundScript, bool) {
	script, ok := s.scripts[name]
	if !ok || script.runs[string(run)] != script.Run {
		return nil, false
	}
	return script, true
}

// add appends the line to the output of the script of the given run, if the script is still there.
func (s *PlaygroundStore) add(name string, run []byte, line PlaygroundLine) {
	s.m.Lock()
	defer s.m.Unlock()

	script, ok := s.scripts[name]
	if !ok {
		return
	}
	if number, known := script.runs[string(run)]; known {
		s.addLine(script, number, line)
	}
}

// get returns the script and creates it if necessary. The caller holds s.m.
func (s *PlaygroundStore) get(name string) *playgroundScript {
	if s.scripts == nil {
		s.scripts = map[string]*playgroundScript{}
	}
	script, ok := s.scripts[name]
	if !ok {
		script = &playgroundScript{PlaygroundScript: PlaygroundScript{Name: name}, runs: map[string]int{}}
		s.scripts[name] = script
	}
	return script
}

// addLine numbers the line and appends it to the output of the script. The caller holds s.m.
func (s *PlaygroundStore) addLine(p *playgroundScript, run int, line PlaygroundLine) {
	s.lastSeq++
	line.Seq, line.Run, line.Time = s.lastSeq, run, time.Now()
	p.lines = append(p.lines, line)
	if len(p.lines) > PlaygroundMaxOutputLines {
		p.lines = slices.Clone(p.lines[len(p.lines)-PlaygroundMaxOutputLines:])
	}
}

func (p *playgroundScript) markLoaded() {
	now := time.Now()
	p.Loaded = &now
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

// describeLoadError is what the user reads about a failed load: the text of the configs view, without the position in
// the script. Line and column are 0 if the position is unknown or in another file, the column counts from 0 as in the
// text of a JavaScript error. An error in another file keeps the name of that file in its message.
func describeLoadError(name string, err error) (message string, line, column int) {
	info := dynamic.ConfigInfo{Provider: dynamic.PlaygroundProvider, Url: playgroundUrl(name)}
	message, line = dynamic.DescribeError(err, info)

	var se *dynamic.SourceError
	if !errors.As(err, &se) {
		return message, 0, 0
	}
	if se.Path != "" && se.Path != info.Path() {
		return se.Path + ": " + message, 0, 0
	}
	return message, line, max(se.Column-1, 0)
}
