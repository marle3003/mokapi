package runtime

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"mokapi/config/static"
	"mokapi/runtime/events"
	"mokapi/runtime/search"
	"mokapi/safe"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sync/atomic"
	"time"

	"github.com/blevesearch/bleve/v2"
	"github.com/blevesearch/bleve/v2/analysis/analyzer/custom"
	"github.com/blevesearch/bleve/v2/analysis/char/asciifolding"
	"github.com/blevesearch/bleve/v2/analysis/char/html"
	_ "github.com/blevesearch/bleve/v2/analysis/lang/en"
	"github.com/blevesearch/bleve/v2/analysis/token/camelcase"
	"github.com/blevesearch/bleve/v2/analysis/token/lowercase"
	_ "github.com/blevesearch/bleve/v2/analysis/token/ngram"
	"github.com/blevesearch/bleve/v2/analysis/token/porter"
	"github.com/blevesearch/bleve/v2/analysis/tokenizer/unicode"
	"github.com/blevesearch/bleve/v2/mapping"
	"github.com/blevesearch/bleve/v2/search/query"
	index "github.com/blevesearch/bleve_index_api"
	log "github.com/sirupsen/logrus"

	"strings"
)

var fieldsNotIncludedInAll = []string{"api"}

// typeFacetSize is the number of document types (http, kafka, mqtt, websocket, ldap, mail, event, config). A smaller
// size leaves out the types with the fewest results, which the numbers of the groups and the protocols need.
const typeFacetSize = 8

type SearchIndex struct {
	cfg static.Search
	// idx needs no lock: start() writes it before the worker starts and before
	// close(ready), and Search reads it only after <-ready.
	idx     bleve.Index
	enabled atomic.Bool // set to false if the index cannot be created
	// info is set once by start() as soon as the index exists or failed, location and error
	// belong together, so a reader never sees one without the other
	info    atomic.Pointer[indexInfo]
	ready   chan struct{}
	queue   chan indexOp
	pending atomic.Int64 // operations queued but not yet flushed to the index
}

// indexInfo is where the index is, or why it could not be created.
type indexInfo struct {
	location string
	err      error
}

func newSearchIndex(cfg static.Search) *SearchIndex {
	s := &SearchIndex{cfg: cfg}
	if cfg.Enabled {
		s.enabled.Store(true)
		s.ready = make(chan struct{})
		s.queue = make(chan indexOp, 1000)
		if cfg.NumIndexWorker == 0 {
			s.cfg.NumIndexWorker = 1
		}
	}
	return s
}

func (s *SearchIndex) start(pool *safe.Pool) {
	if !s.enabled.Load() {
		return
	}

	// 💡 Disable indexing for "_title"
	disableIndex := bleve.NewTextFieldMapping()
	disableIndex.Index = false
	disableIndex.Store = true

	docMapping := bleve.NewDocumentMapping()
	docMapping.AddFieldMappingsAt("_title", disableIndex)

	// _time is a date with nanoseconds: it sorts the recorded events, text would only sort by second
	timeField := bleve.NewDateTimeFieldMapping()
	timeField.Store = true
	timeField.Index = true
	docMapping.AddFieldMappingsAt("_time", timeField)
	docMapping.AddFieldMappingsAt("discriminator", disableIndex)

	metaMapping := bleve.NewDocumentMapping()
	metaMapping.AddFieldMappingsAt("*", disableIndex)
	docMapping.AddSubDocumentMapping("meta", metaMapping)

	apiField := bleve.NewTextFieldMapping()
	apiField.Analyzer = "mokapi_analyzer"
	apiField.IncludeInAll = false // Exclude from default search
	apiField.Store = true
	apiField.Index = true
	apiField.IncludeTermVectors = true
	docMapping.AddFieldMappingsAt("api", apiField)

	// enable term vectors for all fields, allowing phrase queries (like "Swagger Petstore")
	defaultField := bleve.NewTextFieldMapping()
	defaultField.IncludeTermVectors = true
	docMapping.AddFieldMappingsAt("*", defaultField)

	AddMappings(docMapping)

	mapping := bleve.NewIndexMapping()
	mapping.DefaultMapping = docMapping
	mapping.DefaultAnalyzer = "mokapi_analyzer"

	stemmer := porter.Name

	err := mapping.AddCustomAnalyzer("mokapi_analyzer", map[string]any{
		"type":         custom.Name,
		"tokenizer":    unicode.Name,
		"char_filters": []any{asciifolding.Name},
		"token_filters": []any{
			// Bleve token filters run in sequence
			// camelcase must precede lowercase
			camelcase.Name,
			lowercase.Name,
			stemmer,
		},
	})
	if err != nil {
		panic(err)
	}

	var removeIndexDir func()
	var location string
	s.idx, location, removeIndexDir, err = s.createIndex(mapping)
	s.info.Store(&indexInfo{location: location, err: err})
	if err != nil {
		log.Errorf("disabling search due to error: %s", err)
		s.enabled.Store(false)
		close(s.ready)
		s.drainQueue()
		return
	}

	for i := 0; i < 1; i++ {
		pool.Go(s.runWorker)
	}
	pool.Go(func(ctx context.Context) {
		<-ctx.Done()
		s.closeIndex(removeIndexDir)
	})

	// never finishes if the pool is cancelled before the workers drain the queue (same as the old Wait)
	for s.pending.Load() > 0 {
		time.Sleep(10 * time.Millisecond)
	}
	// ensure last batch is flushed
	time.Sleep(500 * time.Millisecond)
	close(s.ready)
}

// createIndex returns the index, its location (empty in memory) and a function that removes the
// directory the index owns. Without a configured IndexPath every index gets its own temporary
// directory, because several Mokapi processes must not share (and delete) one.
func (s *SearchIndex) createIndex(m mapping.IndexMapping) (bleve.Index, string, func(), error) {
	if s.cfg.InMemory {
		idx, err := bleve.NewMemOnly(m)
		return idx, "", func() {}, err
	}

	if s.cfg.IndexPath != "" {
		indexPath := filepath.Join(s.cfg.IndexPath, "mokapi-bleve-index")
		_ = os.RemoveAll(indexPath)
		idx, err := bleve.New(indexPath, m)
		return idx, indexPath, func() {}, err
	}

	dir, err := os.MkdirTemp("", "mokapi-bleve-index-*")
	if err != nil {
		return nil, "", nil, err
	}
	remove := func() { _ = os.RemoveAll(dir) }
	// bleve.New requires that its path does not exist yet
	indexPath := filepath.Join(dir, "index")
	idx, err := bleve.New(indexPath, m)
	if err != nil {
		remove()
		return nil, "", nil, err
	}
	return idx, indexPath, remove, nil
}

// closeIndex runs when the pool stops. A search that is still running gets
// bleve's "index closed" error instead of a panic.
func (s *SearchIndex) closeIndex(removeIndexDir func()) {
	if err := s.idx.Close(); err != nil {
		log.Errorf("closing search index failed: %v", err)
	}
	removeIndexDir()
}

// drainQueue drops queued operations. The queue is not closed because a
// concurrent Add may still send to it.
func (s *SearchIndex) drainQueue() {
	for {
		select {
		case <-s.queue:
		default:
			return
		}
	}
}

type opType int

const (
	opAdd opType = iota
	opDelete
)

type indexOp struct {
	id   string
	data any
	typ  opType
}

func (s *SearchIndex) Add(id string, data any) {
	if !s.enabled.Load() {
		return
	}

	s.pending.Add(1)
	s.queue <- indexOp{
		id:   id,
		data: data,
		typ:  opAdd,
	}
}

func (s *SearchIndex) runWorker(ctx context.Context) {
	batch := s.idx.NewBatch()
	batchSize := 0

	const maxBatchSize = 100
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()

	flush := func() {
		if batchSize == 0 {
			return
		}
		if s.idx == nil {
			return
		}

		if err := s.idx.Batch(batch); err != nil {
			println("batch failed:", err.Error())
		}

		s.pending.Add(-int64(batchSize))

		batch = s.idx.NewBatch()
		batchSize = 0
	}

	for {
		select {
		case op, ok := <-s.queue:
			if !ok {
				return
			}

			if op.typ == opAdd {
				err := batch.Index(op.id, op.data)
				if err != nil {
					log.Errorf("add '%s' to search index failed: %v", op.id, err)
				}
			} else if op.typ == opDelete {
				batch.Delete(op.id)
			}
			batchSize++

			if batchSize >= maxBatchSize {
				flush()
			}

		case <-ticker.C:
			flush()

		case <-ctx.Done():
			return
		}
	}
}

func (s *SearchIndex) Delete(id string) {
	if !s.enabled.Load() {
		return
	}
	s.pending.Add(1)
	s.queue <- indexOp{
		id:  id,
		typ: opDelete,
	}
}

// SearchIndexStatus is the state of the search index. Documents and Bytes are left out if they are
// not available: while the index is building, after it failed or closed, and Bytes also in memory.
type SearchIndexStatus struct {
	// State is off, building, ready or failed
	State string `json:"state"`
	// Reason is why the index failed
	Reason    string  `json:"reason,omitempty"`
	Location  string  `json:"location,omitempty"`
	InMemory  bool    `json:"inMemory"`
	Documents *uint64 `json:"documents,omitempty"`
	Bytes     *uint64 `json:"bytes,omitempty"`
}

// Status never waits: idx is only read once ready is closed, and a building index answers at once.
func (s *SearchIndex) Status() SearchIndexStatus {
	if !s.cfg.Enabled {
		return SearchIndexStatus{State: "off"}
	}

	status := SearchIndexStatus{InMemory: s.cfg.InMemory}
	if info := s.info.Load(); info != nil {
		status.Location = info.location
		if info.err != nil {
			status.State, status.Reason = "failed", info.err.Error()
			return status
		}
	}

	select {
	case <-s.ready:
	default:
		status.State = "building"
		return status
	}

	status.State = "ready"
	if documents, err := s.idx.DocCount(); err == nil {
		status.Documents = &documents
	}
	if status.Location != "" {
		if bytes, err := directorySize(os.DirFS(status.Location)); err == nil {
			status.Bytes = &bytes
		}
	}
	return status
}

// directorySize is the size of all files in dir. The index deletes files while it is in use, so a
// file that is gone meanwhile is skipped.
func directorySize(dir fs.FS) (uint64, error) {
	var size uint64
	err := fs.WalkDir(dir, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if path != "." && errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		size += uint64(info.Size())
		return nil
	})
	return size, err
}

func (s *SearchIndex) Search(r search.Request) (search.Result, error) {
	result := search.Result{}

	// without this check Search would wait forever: ready only exists if enabled
	if !s.enabled.Load() {
		return result, &search.ErrNotEnabled{}
	}
	<-s.ready
	// start() may have disabled search while we were waiting
	if !s.enabled.Load() {
		return result, &search.ErrNotEnabled{}
	}

	clauses, err := queryClauses(r.QueryText)
	if err != nil {
		return result, err
	}
	facetClauses := slices.Clone(clauses)
	filters, err := requestFilters(r)
	if err != nil {
		return result, err
	}
	clauses = append(clauses, filters...)

	q := bleve.NewConjunctionQuery(clauses...)
	sr := bleve.NewSearchRequest(q)
	sr.Size = r.Limit
	sr.From = r.Limit * r.Index
	sr.SortByCustom(sortOrder(r.Group))
	sr.Highlight = bleve.NewHighlightWithStyle(html.Name)

	searchResult, err := s.idx.Search(sr)
	if err != nil {
		return result, err
	}

	result.Total = searchResult.Total
	for _, hit := range searchResult.Hits {
		item := search.ResultItem{}

		doc, err := s.idx.Document(hit.ID)
		if err != nil {
			return result, err
		}
		if doc == nil {
			continue
		}
		fields := getSearchFields(doc)

		discriminators := strings.Split(fields["discriminator"], "_")
		switch discriminators[0] {
		case "http":
			item, err = getHttpSearchResult(fields, discriminators)
		case "config":
			item, err = getConfigSearchResult(fields, discriminators)
		case "event":
			item, err = events.GetSearchResult(fields, discriminators)
		case "kafka":
			item, err = getKafkaSearchResult(fields, discriminators)
		case "mqtt":
			item, err = getMqttSearchResult(fields, discriminators)
		case "websocket":
			item, err = getWebsocketSearchResult(fields, discriminators)
		case "mail":
			item, err = getMailSearchResult(fields, discriminators)
		case "ldap":
			item, err = getLdapSearchResult(fields, discriminators)
		default:
			log.Errorf("unknown discriminator: %s", strings.Join(discriminators, "_"))
			continue
		}

		if err != nil {
			log.Errorf("error on search result: %v", err)
			continue
		}

		item.Fragments = matchedText(hit.Fragments)
		result.Results = append(result.Results, item)
	}

	result.Facets, err = s.searchFacets(facetClauses, r.Protocol)
	if err != nil {
		return result, err
	}

	return result, nil
}

func getSearchFields(doc index.Document) map[string]string {
	m := make(map[string]string)
	doc.VisitFields(func(field index.Field) {
		var value string
		switch f := field.(type) {
		case index.NumericField:
			v, _ := f.Number()
			value = fmt.Sprintf("%v", v)
		case index.DateTimeField:
			t, _, _ := f.DateTime()
			value = t.UTC().Format(time.RFC3339)
		default:
			value = string(field.Value())
		}
		m[field.Name()] = value
	})
	return m
}

type param struct {
	key      string
	value    string
	operator string
}

// queryClauses returns the clauses of the query text, an invalid text is an ErrInvalidRequest.
func queryClauses(text string) ([]query.Query, error) {
	queryText, params := parseQuery(text)

	var clauses []query.Query
	if queryText == "" {
		clauses = append(clauses, bleve.NewMatchAllQuery())
	} else {
		q := bleve.NewQueryStringQuery(quoteUrls(queryText))
		if _, err := q.Parse(); err != nil {
			return nil, &search.ErrInvalidRequest{Message: fmt.Sprintf("the query can't be read: %v", err)}
		}
		clauses = append(clauses, q)
	}

	for _, p := range params {
		term := bleve.NewMatchPhraseQuery(p.value)
		term.SetField(p.key)
		bq := bleve.NewBooleanQuery()
		switch p.operator {
		case "+":
			bq.AddMust(term)
		case "-":
			bq.AddMustNot(term)
		default:
			bq.AddShould(term)
		}
		clauses = append(clauses, bq)
	}
	return clauses, nil
}

func parseQuery(query string) (string, []param) {
	re := regexp.MustCompile(`([+-]?)([\w.]+):("[^"]+"|\S+)`)

	matches := re.FindAllStringSubmatch(query, -1)

	var params []param
	s := query
	for _, m := range matches {
		key := m[2]
		if !slices.Contains(fieldsNotIncludedInAll, key) {
			continue
		}
		value := strings.Trim(m[3], `"`)
		params = append(params, param{key: key, value: value, operator: m[1]})
		s = strings.Replace(s, m[0], "", 1)
	}

	s = strings.TrimSpace(s)
	return s, params
}
