package imap_test

import (
	"fmt"
	"github.com/stretchr/testify/require"
	"mokapi/imap"
	"mokapi/imap/imaptest"
	"mokapi/try"
	"testing"
	"time"
)

func TestSearch_Response(t *testing.T) {
	testcases := []struct {
		name     string
		request  string
		response []string
		handler  newHandler
	}{
		{
			name:    "search all but nothing found",
			request: "SEARCH",
			response: []string{
				"* SEARCH",
				"A0002 OK SEARCH completed",
			},
			handler: func(t *testing.T) imap.Handler {
				return &imaptest.Handler{
					SearchFunc: func(request *imap.SearchRequest) (*imap.SearchResponse, error) {
						return &imap.SearchResponse{All: &imap.IdSet{}}, nil
					},
				}
			},
		},
		{
			name:    "search all with result",
			request: "SEARCH",
			response: []string{
				"* SEARCH 1",
				"A0002 OK SEARCH completed",
			},
			handler: func(t *testing.T) imap.Handler {
				return &imaptest.Handler{
					SearchFunc: func(request *imap.SearchRequest) (*imap.SearchResponse, error) {
						set := &imap.IdSet{}
						set.AddId(1)

						return &imap.SearchResponse{All: set}, nil
					},
				}
			},
		},
		{
			name:    "search with UID",
			request: "SEARCH UID 10849681",
			response: []string{
				"* SEARCH 1",
				"A0002 OK SEARCH completed",
			},
			handler: func(t *testing.T) imap.Handler {
				return &imaptest.Handler{
					SearchFunc: func(request *imap.SearchRequest) (*imap.SearchResponse, error) {
						require.False(t, request.IsUid, "IsUid should be false")
						require.True(t, request.Criteria.UID.Contains(10849681, 0))
						set := &imap.IdSet{}
						set.AddId(1)

						return &imap.SearchResponse{All: set}, nil
					},
				}
			},
		},
		{
			name:    "UID search",
			request: "UID SEARCH",
			response: []string{
				"* SEARCH 1",
				"A0002 OK SEARCH completed",
			},
			handler: func(t *testing.T) imap.Handler {
				return &imaptest.Handler{
					SearchFunc: func(request *imap.SearchRequest) (*imap.SearchResponse, error) {
						require.True(t, request.IsUid, "IsUid should be true")
						set := &imap.IdSet{}
						set.AddId(1)

						return &imap.SearchResponse{All: set}, nil
					},
				}
			},
		},
		{
			name:    "search specific all with result",
			request: "SEARCH ALL",
			response: []string{
				"* SEARCH 1",
				"A0002 OK SEARCH completed",
			},
			handler: func(t *testing.T) imap.Handler {
				return &imaptest.Handler{
					SearchFunc: func(request *imap.SearchRequest) (*imap.SearchResponse, error) {
						set := &imap.IdSet{}
						set.AddId(1)

						return &imap.SearchResponse{All: set}, nil
					},
				}
			},
		},
		{
			name:    "search with sequence number",
			request: "SEARCH 1:*",
			response: []string{
				"* SEARCH 1 2",
				"A0002 OK SEARCH completed",
			},
			handler: func(t *testing.T) imap.Handler {
				return &imaptest.Handler{
					SearchFunc: func(request *imap.SearchRequest) (*imap.SearchResponse, error) {
						require.Equal(t, "1:*", request.Criteria.Seq.String())

						set := &imap.IdSet{}
						set.AddId(1)
						set.AddId(2)

						return &imap.SearchResponse{All: set}, nil
					},
				}
			},
		},
		{
			name:    "search flags",
			request: "SEARCH ANSWERED DELETED DRAFT FLAGGED RECENT SEEN",
			response: []string{
				"* SEARCH 1",
				"A0002 OK SEARCH completed",
			},
			handler: func(t *testing.T) imap.Handler {
				return &imaptest.Handler{
					SearchFunc: func(request *imap.SearchRequest) (*imap.SearchResponse, error) {
						require.Equal(t, []imap.Flag{"\\Answered", "\\Deleted", "\\Draft", "\\Flagged", "\\Recent", "\\Seen"}, request.Criteria.Flag)

						set := &imap.IdSet{}
						set.AddId(1)

						return &imap.SearchResponse{All: set}, nil
					},
				}
			},
		},
		{
			name:    "search not flags",
			request: "SEARCH UNANSWERED UNDELETED UNDRAFT UNFLAGGED UNSEEN",
			response: []string{
				"* SEARCH 1",
				"A0002 OK SEARCH completed",
			},
			handler: func(t *testing.T) imap.Handler {
				return &imaptest.Handler{
					SearchFunc: func(request *imap.SearchRequest) (*imap.SearchResponse, error) {
						require.Empty(t, request.Criteria.Flag)
						require.Equal(t, []imap.Flag{"\\Answered", "\\Deleted", "\\Draft", "\\Flagged", "\\Seen"}, request.Criteria.NotFlag)

						set := &imap.IdSet{}
						set.AddId(1)

						return &imap.SearchResponse{All: set}, nil
					},
				}
			},
		},
		{
			name:    "search NEW",
			request: "SEARCH NEW",
			response: []string{
				"* SEARCH 1",
				"A0002 OK SEARCH completed",
			},
			handler: func(t *testing.T) imap.Handler {
				return &imaptest.Handler{
					SearchFunc: func(request *imap.SearchRequest) (*imap.SearchResponse, error) {
						require.Equal(t, []imap.Flag{"\\Recent"}, request.Criteria.Flag)
						require.Equal(t, []imap.Flag{"\\Seen"}, request.Criteria.NotFlag)

						set := &imap.IdSet{}
						set.AddId(1)

						return &imap.SearchResponse{All: set}, nil
					},
				}
			},
		},
		{
			name:    "search OLD",
			request: "SEARCH OLD",
			response: []string{
				"* SEARCH 1",
				"A0002 OK SEARCH completed",
			},
			handler: func(t *testing.T) imap.Handler {
				return &imaptest.Handler{
					SearchFunc: func(request *imap.SearchRequest) (*imap.SearchResponse, error) {
						require.Empty(t, request.Criteria.Flag)
						require.Equal(t, []imap.Flag{"\\Recent"}, request.Criteria.NotFlag)

						set := &imap.IdSet{}
						set.AddId(1)

						return &imap.SearchResponse{All: set}, nil
					},
				}
			},
		},
		{
			name:    "search addresses",
			request: "SEARCH BCC alice CC bob FROM carol TO john@example.com",
			response: []string{
				"* SEARCH",
				"A0002 OK SEARCH completed",
			},
			handler: func(t *testing.T) imap.Handler {
				return &imaptest.Handler{
					SearchFunc: func(request *imap.SearchRequest) (*imap.SearchResponse, error) {
						require.Equal(t, []imap.HeaderCriteria{
							{Name: "Bcc", Value: "alice"},
							{Name: "Cc", Value: "bob"},
							{Name: "From", Value: "carol"},
							{Name: "To", Value: "john@example.com"},
						}, request.Criteria.Headers)

						return &imap.SearchResponse{}, nil
					},
				}
			},
		},
		{
			name:    "search before date",
			request: "SEARCH BEFORE 26-Jul-2025",
			response: []string{
				"* SEARCH",
				"A0002 OK SEARCH completed",
			},
			handler: func(t *testing.T) imap.Handler {
				return &imaptest.Handler{
					SearchFunc: func(request *imap.SearchRequest) (*imap.SearchResponse, error) {
						require.Equal(t, time.Date(2025, time.July, 26, 0, 0, 0, 0, time.UTC), request.Criteria.Before)

						return &imap.SearchResponse{}, nil
					},
				}
			},
		},
		{
			name:    "search body",
			request: "SEARCH BODY foo BODY bar",
			response: []string{
				"* SEARCH",
				"A0002 OK SEARCH completed",
			},
			handler: func(t *testing.T) imap.Handler {
				return &imaptest.Handler{
					SearchFunc: func(request *imap.SearchRequest) (*imap.SearchResponse, error) {
						require.Equal(t, []string{"foo", "bar"}, request.Criteria.Body)

						return &imap.SearchResponse{}, nil
					},
				}
			},
		},
		{
			name:    "search header",
			request: "SEARCH HEADER From alice",
			response: []string{
				"* SEARCH",
				"A0002 OK SEARCH completed",
			},
			handler: func(t *testing.T) imap.Handler {
				return &imaptest.Handler{
					SearchFunc: func(request *imap.SearchRequest) (*imap.SearchResponse, error) {
						require.Equal(t, []imap.HeaderCriteria{{Name: "From", Value: "alice"}}, request.Criteria.Headers)

						return &imap.SearchResponse{}, nil
					},
				}
			},
		},
		{
			name:    "search larger and smaller",
			request: "SEARCH LARGER 1234 SMALLER 5678",
			response: []string{
				"* SEARCH",
				"A0002 OK SEARCH completed",
			},
			handler: func(t *testing.T) imap.Handler {
				return &imaptest.Handler{
					SearchFunc: func(request *imap.SearchRequest) (*imap.SearchResponse, error) {
						require.Equal(t, int64(1234), request.Criteria.Larger)
						require.Equal(t, int64(5678), request.Criteria.Smaller)

						return &imap.SearchResponse{}, nil
					},
				}
			},
		},
		{
			name:    "search not",
			request: "SEARCH NOT FROM alice",
			response: []string{
				"* SEARCH",
				"A0002 OK SEARCH completed",
			},
			handler: func(t *testing.T) imap.Handler {
				return &imaptest.Handler{
					SearchFunc: func(request *imap.SearchRequest) (*imap.SearchResponse, error) {
						require.Equal(t, []imap.SearchCriteria{
							{Headers: []imap.HeaderCriteria{{Name: "From", Value: "alice"}}},
						}, request.Criteria.Not)

						return &imap.SearchResponse{}, nil
					},
				}
			},
		},
		{
			name:    "search or",
			request: "SEARCH OR FROM alice FROM carol",
			response: []string{
				"* SEARCH",
				"A0002 OK SEARCH completed",
			},
			handler: func(t *testing.T) imap.Handler {
				return &imaptest.Handler{
					SearchFunc: func(request *imap.SearchRequest) (*imap.SearchResponse, error) {
						require.Equal(t, [][2]imap.SearchCriteria{
							{
								{Headers: []imap.HeaderCriteria{{Name: "From", Value: "alice"}}},
								{Headers: []imap.HeaderCriteria{{Name: "From", Value: "carol"}}},
							},
						}, request.Criteria.Or)

						return &imap.SearchResponse{}, nil
					},
				}
			},
		},
		{
			name:    "search or with parentheses",
			request: "SEARCH OR (FROM alice SINCE 26-Jul-2025) FROM carol",
			response: []string{
				"* SEARCH",
				"A0002 OK SEARCH completed",
			},
			handler: func(t *testing.T) imap.Handler {
				return &imaptest.Handler{
					SearchFunc: func(request *imap.SearchRequest) (*imap.SearchResponse, error) {
						require.Equal(t, [][2]imap.SearchCriteria{
							{
								{
									Headers: []imap.HeaderCriteria{{Name: "From", Value: "alice"}},
									Since:   time.Date(2025, time.July, 26, 0, 0, 0, 0, time.UTC),
								},
								{Headers: []imap.HeaderCriteria{{Name: "From", Value: "carol"}}},
							},
						}, request.Criteria.Or)

						return &imap.SearchResponse{}, nil
					},
				}
			},
		},
		{
			name:    "search subject",
			request: "SEARCH SUBJECT foo",
			response: []string{
				"* SEARCH",
				"A0002 OK SEARCH completed",
			},
			handler: func(t *testing.T) imap.Handler {
				return &imaptest.Handler{
					SearchFunc: func(request *imap.SearchRequest) (*imap.SearchResponse, error) {
						require.Equal(t, []imap.HeaderCriteria{{Name: "Subject", Value: "foo"}}, request.Criteria.Headers)

						return &imap.SearchResponse{}, nil
					},
				}
			},
		},
		{
			name:    "search text",
			request: "SEARCH TEXT foo",
			response: []string{
				"* SEARCH",
				"A0002 OK SEARCH completed",
			},
			handler: func(t *testing.T) imap.Handler {
				return &imaptest.Handler{
					SearchFunc: func(request *imap.SearchRequest) (*imap.SearchResponse, error) {
						require.Equal(t, []string{"foo"}, request.Criteria.Text)

						return &imap.SearchResponse{}, nil
					},
				}
			},
		},
	}

	t.Parallel()
	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			p := try.GetFreePort()
			s := &imap.Server{
				Addr:    fmt.Sprintf(":%v", p),
				Handler: tc.handler(t),
			}
			defer s.Close()
			go func() {
				err := s.ListenAndServe()
				require.ErrorIs(t, err, imap.ErrServerClosed)
			}()

			c := imap.NewClient(fmt.Sprintf("localhost:%v", p))
			defer c.Close()

			_, err := c.Dial()
			require.NoError(t, err)

			err = c.PlainAuth("", "", "")
			require.NoError(t, err)

			res, err := c.Send(tc.request)
			require.NoError(t, err)
			require.Equal(t, tc.response, res)
		})
	}
}

// A SEARCH that can't be parsed completely is answered with BAD and keeps the connection.
func TestSearch_NotParsable_IsBadAndKeepsConnection(t *testing.T) {
	testcases := []struct {
		request string
		bad     bool
	}{
		{request: "SEARCH SUBJECT {1}", bad: true},
		{request: "UID SEARCH SUBJECT {1}", bad: true},
		{request: "SEARCH FOO", bad: true},
		{request: "SEARCH SUBJECT", bad: true},
		{request: "SEARCH NOT", bad: true},
		{request: "SEARCH (SEEN", bad: true},
		{request: "SEARCH SEEN)", bad: true},
		{request: "SEARCH SUBJECT \"\""},
		{request: "SEARCH 1:*"},
		{request: "UID SEARCH 1:*"},
		{request: "SEARCH *"},
		{request: "SEARCH UID 5:*"},
		{request: "SEARCH (OR SEEN (UNSEEN FLAGGED)) SUBJECT x"},
		{request: "SEARCH"},
		{request: "UID SEARCH"},
	}

	for _, tc := range testcases {
		t.Run(tc.request, func(t *testing.T) {
			p := try.GetFreePort()
			s := &imap.Server{
				Addr: fmt.Sprintf(":%v", p),
				Handler: &imaptest.Handler{
					SearchFunc: func(*imap.SearchRequest) (*imap.SearchResponse, error) {
						return &imap.SearchResponse{All: &imap.IdSet{}}, nil
					},
				},
			}
			defer s.Close()
			go func() { _ = s.ListenAndServe() }()

			c := imap.NewClient(fmt.Sprintf("localhost:%v", p))
			defer func() { _ = c.Close() }()
			_, err := c.Dial()
			require.NoError(t, err)
			require.NoError(t, c.PlainAuth("", "", ""))

			res, err := c.Send(tc.request)
			require.NoError(t, err)
			if tc.bad {
				require.Contains(t, res[len(res)-1], "BAD")
			} else {
				require.Equal(t, "A0002 OK SEARCH completed", res[len(res)-1])
			}

			// the connection is still usable
			res, err = c.Send("NOOP")
			require.NoError(t, err)
			require.Contains(t, res[len(res)-1], "OK")
		})
	}
}

// The criteria the parser hands to the handler. The handler tests of the mail provider build
// SearchCriteria by hand, so a key that lands in the wrong field is only seen here.
func TestSearch_ParsedCriteria(t *testing.T) {
	date := func(day int) time.Time { return time.Date(2025, time.July, day, 0, 0, 0, 0, time.UTC) }

	testcases := []struct {
		request string
		check   func(t *testing.T, c *imap.SearchCriteria)
	}{
		{request: "SENTBEFORE 27-Jul-2025", check: func(t *testing.T, c *imap.SearchCriteria) {
			require.Equal(t, date(27), c.SentBefore)
			require.True(t, c.SentSince.IsZero(), "SentSince: %v", c.SentSince)
		}},
		{request: "SENTSINCE 27-Jul-2025", check: func(t *testing.T, c *imap.SearchCriteria) {
			require.Equal(t, date(27), c.SentSince)
			require.True(t, c.SentBefore.IsZero())
		}},
		{request: "SENTON 27-Jul-2025", check: func(t *testing.T, c *imap.SearchCriteria) {
			require.Equal(t, date(27), c.SentSince)
			require.Equal(t, date(28), c.SentBefore)
		}},
		{request: "SENTSINCE 26-Jul-2025 SENTBEFORE 28-Jul-2025", check: func(t *testing.T, c *imap.SearchCriteria) {
			require.Equal(t, date(26), c.SentSince)
			require.Equal(t, date(28), c.SentBefore)
		}},
		{request: "SMALLER 100", check: func(t *testing.T, c *imap.SearchCriteria) {
			require.Equal(t, int64(100), c.Smaller)
		}},
		{request: "SMALLER 100 SINCE 1-Jan-2025", check: func(t *testing.T, c *imap.SearchCriteria) {
			require.Equal(t, int64(100), c.Smaller)
		}},
		{request: "SMALLER 100 LARGER 10", check: func(t *testing.T, c *imap.SearchCriteria) {
			require.Equal(t, int64(100), c.Smaller)
			require.Equal(t, int64(10), c.Larger)
		}},
		{request: "KEYWORD foo", check: func(t *testing.T, c *imap.SearchCriteria) {
			require.Equal(t, []imap.Flag{"foo"}, c.Flag)
		}},
		{request: "SEEN UNKEYWORD foo", check: func(t *testing.T, c *imap.SearchCriteria) {
			require.Equal(t, []imap.Flag{imap.FlagSeen}, c.Flag)
			require.Equal(t, []imap.Flag{"foo"}, c.NotFlag)
		}},
		{request: "UNSEEN UNKEYWORD foo", check: func(t *testing.T, c *imap.SearchCriteria) {
			require.Empty(t, c.Flag)
			require.Equal(t, []imap.Flag{imap.FlagSeen, "foo"}, c.NotFlag)
		}},
	}

	for _, tc := range testcases {
		t.Run(tc.request, func(t *testing.T) {
			var got *imap.SearchCriteria
			p := try.GetFreePort()
			s := &imap.Server{
				Addr: fmt.Sprintf(":%v", p),
				Handler: &imaptest.Handler{
					SearchFunc: func(r *imap.SearchRequest) (*imap.SearchResponse, error) {
						got = r.Criteria
						return &imap.SearchResponse{All: &imap.IdSet{}}, nil
					},
				},
			}
			defer s.Close()
			go func() { _ = s.ListenAndServe() }()

			c := imap.NewClient(fmt.Sprintf("localhost:%v", p))
			defer func() { _ = c.Close() }()
			_, err := c.Dial()
			require.NoError(t, err)
			require.NoError(t, c.PlainAuth("", "", ""))

			res, err := c.Send("SEARCH " + tc.request)
			require.NoError(t, err)
			require.Equal(t, "A0002 OK SEARCH completed", res[len(res)-1])
			tc.check(t, got)
		})
	}
}

// RFC 3501 7.2.5: an empty result is answered with "* SEARCH" without numbers.
func TestSearch_EmptyResultHasSearchLine(t *testing.T) {
	for _, request := range []string{"SEARCH", "UID SEARCH"} {
		t.Run(request, func(t *testing.T) {
			p := try.GetFreePort()
			s := &imap.Server{
				Addr: fmt.Sprintf(":%v", p),
				Handler: &imaptest.Handler{
					SearchFunc: func(*imap.SearchRequest) (*imap.SearchResponse, error) {
						return &imap.SearchResponse{All: &imap.IdSet{}}, nil
					},
				},
			}
			defer s.Close()
			go func() { _ = s.ListenAndServe() }()

			c := imap.NewClient(fmt.Sprintf("localhost:%v", p))
			defer func() { _ = c.Close() }()
			_, err := c.Dial()
			require.NoError(t, err)
			require.NoError(t, c.PlainAuth("", "", ""))

			res, err := c.Send(request)
			require.NoError(t, err)
			require.Equal(t, []string{"* SEARCH", "A0002 OK SEARCH completed"}, res)
		})
	}
}

func searchWithClient(t *testing.T, handler imap.Handler) *imap.Client {
	t.Helper()
	p := try.GetFreePort()
	s := &imap.Server{Addr: fmt.Sprintf(":%v", p), Handler: handler}
	t.Cleanup(func() { s.Close() })
	go func() { _ = s.ListenAndServe() }()

	c := imap.NewClient(fmt.Sprintf("localhost:%v", p))
	t.Cleanup(func() { _ = c.Close() })
	_, err := c.Dial()
	require.NoError(t, err)
	require.NoError(t, c.PlainAuth("", "", ""))
	return c
}

// RFC 3501 6.4.4: CHARSET is the first argument and needs at least one search key.
// Mokapi works with UTF-8 strings, US-ASCII is a subset of it.
func TestSearch_Charset(t *testing.T) {
	const noResult = "* SEARCH"
	const badCharset = "A0002 NO [BADCHARSET (UTF-8 US-ASCII)] Charset is not supported"

	testcases := []struct {
		request  string
		response []string // last line of the response
		called   bool
	}{
		{request: "SEARCH CHARSET UTF-8 SEEN", response: []string{noResult, "A0002 OK SEARCH completed"}, called: true},
		{request: "SEARCH CHARSET US-ASCII SEEN", response: []string{noResult, "A0002 OK SEARCH completed"}, called: true},
		{request: "SEARCH charset utf-8 SEEN", response: []string{noResult, "A0002 OK SEARCH completed"}, called: true},
		{request: `SEARCH CHARSET "UTF-8" SEEN`, response: []string{noResult, "A0002 OK SEARCH completed"}, called: true},
		{request: "UID SEARCH CHARSET UTF-8 SEEN", response: []string{noResult, "A0002 OK SEARCH completed"}, called: true},
		{request: "SEARCH CHARSET ISO-8859-1 SEEN", response: []string{badCharset}},
		{request: `SEARCH CHARSET "ISO-8859-1" SEEN`, response: []string{badCharset}},
		{request: "UID SEARCH CHARSET ISO-8859-1 SEEN", response: []string{badCharset}},
	}

	for _, tc := range testcases {
		t.Run(tc.request, func(t *testing.T) {
			called := false
			c := searchWithClient(t, &imaptest.Handler{
				SearchFunc: func(*imap.SearchRequest) (*imap.SearchResponse, error) {
					called = true
					return &imap.SearchResponse{All: &imap.IdSet{}}, nil
				},
			})

			res, err := c.Send(tc.request)
			require.NoError(t, err)
			require.Equal(t, tc.response, res)
			require.Equal(t, tc.called, called)

			// the connection is still usable
			res, err = c.Send("NOOP")
			require.NoError(t, err)
			require.Contains(t, res[len(res)-1], "OK")
		})
	}
}

func TestSearch_CharsetIncompleteOrMisplaced_IsBad(t *testing.T) {
	for _, request := range []string{
		"SEARCH CHARSET",
		"SEARCH CHARSET UTF-8",
		"SEARCH CHARSET ISO-8859-1",
		"UID SEARCH CHARSET",
		"UID SEARCH CHARSET UTF-8",
		"SEARCH SEEN CHARSET UTF-8 SEEN",
		"SEARCH CHARSET  SEEN",
		"SEARCH CHARSET UTF-8 ",
		"SEARCH CHARSET UTF-8 CHARSET UTF-8 SEEN",
		"SEARCH (CHARSET UTF-8 SEEN)",
	} {
		t.Run(request, func(t *testing.T) {
			c := searchWithClient(t, &imaptest.Handler{
				SearchFunc: func(*imap.SearchRequest) (*imap.SearchResponse, error) {
					return &imap.SearchResponse{All: &imap.IdSet{}}, nil
				},
			})

			res, err := c.Send(request)
			require.NoError(t, err)
			require.Contains(t, res[len(res)-1], "BAD")

			res, err = c.Send("NOOP")
			require.NoError(t, err)
			require.Contains(t, res[len(res)-1], "OK")
		})
	}
}

func TestSearch_KeywordWithoutName_IsBad(t *testing.T) {
	for _, request := range []string{"SEARCH KEYWORD", "SEARCH UNKEYWORD", "SEARCH SEEN KEYWORD", `SEARCH KEYWORD \`} {
		t.Run(request, func(t *testing.T) {
			c := searchWithClient(t, &imaptest.Handler{
				SearchFunc: func(*imap.SearchRequest) (*imap.SearchResponse, error) {
					return &imap.SearchResponse{All: &imap.IdSet{}}, nil
				},
			})

			res, err := c.Send(request)
			require.NoError(t, err)
			require.Contains(t, res[len(res)-1], "BAD")
		})
	}
}

func TestSearch_ParsedCriteria_Normalized(t *testing.T) {
	testcases := []struct {
		request string
		check   func(t *testing.T, c *imap.SearchCriteria)
	}{
		{request: "TEXT FooBar", check: func(t *testing.T, c *imap.SearchCriteria) {
			require.Equal(t, []string{"foobar"}, c.Text)
		}},
		{request: "KEYWORD Foo", check: func(t *testing.T, c *imap.SearchCriteria) {
			require.Equal(t, []imap.Flag{"Foo"}, c.Flag)
		}},
		{request: `KEYWORD \Seen`, check: func(t *testing.T, c *imap.SearchCriteria) {
			require.Equal(t, []imap.Flag{imap.FlagSeen}, c.Flag)
		}},
		{request: `UNKEYWORD \Seen`, check: func(t *testing.T, c *imap.SearchCriteria) {
			require.Equal(t, []imap.Flag{imap.FlagSeen}, c.NotFlag)
		}},
		{request: "SMALLER 0 LARGER 5", check: func(t *testing.T, c *imap.SearchCriteria) {
			require.Equal(t, int64(0), c.Smaller)
			require.Equal(t, int64(5), c.Larger)
		}},
		{request: "SMALLER 100 SMALLER 50 SMALLER 70", check: func(t *testing.T, c *imap.SearchCriteria) {
			require.Equal(t, int64(50), c.Smaller)
		}},
		{request: "SINCE 1-Jan-2025 SINCE 5-Jan-2025 BEFORE 9-Jan-2025 BEFORE 7-Jan-2025", check: func(t *testing.T, c *imap.SearchCriteria) {
			require.Equal(t, time.Date(2025, time.January, 5, 0, 0, 0, 0, time.UTC), c.Since)
			require.Equal(t, time.Date(2025, time.January, 7, 0, 0, 0, 0, time.UTC), c.Before)
		}},
		{request: "CHARSET UTF-8 SMALLER 10", check: func(t *testing.T, c *imap.SearchCriteria) {
			require.Equal(t, int64(10), c.Smaller)
		}},
	}

	for _, tc := range testcases {
		t.Run(tc.request, func(t *testing.T) {
			var got *imap.SearchCriteria
			c := searchWithClient(t, &imaptest.Handler{
				SearchFunc: func(r *imap.SearchRequest) (*imap.SearchResponse, error) {
					got = r.Criteria
					return &imap.SearchResponse{All: &imap.IdSet{}}, nil
				},
			})

			res, err := c.Send("SEARCH " + tc.request)
			require.NoError(t, err)
			require.Equal(t, "A0002 OK SEARCH completed", res[len(res)-1])
			tc.check(t, got)
		})
	}
}
