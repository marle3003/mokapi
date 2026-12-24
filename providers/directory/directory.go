package directory

import (
	"context"
	"errors"
	"fmt"
	"math"
	engine "mokapi/engine/common"
	"mokapi/ldap"
	"mokapi/runtime/events"
	"mokapi/runtime/monitor"
	"slices"
	"time"

	log "github.com/sirupsen/logrus"
)

type Directory struct {
	config  *Config
	emitter engine.LdapEventEmitter
	eh      events.Handler
}

func NewHandler(config *Config, emitter engine.LdapEventEmitter, eh events.Handler) ldap.Handler {
	return &Directory{config: config, emitter: emitter, eh: eh}
}

func (d *Directory) ServeLDAP(res ldap.ResponseWriter, r *ldap.Request) {
	switch m := r.Message.(type) {
	case *ldap.BindRequest:
		d.serveBind(res, r)
	case *ldap.SearchRequest:
		d.serveSearch(res, r)
	case *ldap.ModifyRequest:
		d.serveModify(res, m, r.Context)
	case *ldap.AddRequest:
		d.serveAdd(res, m, r.Context)
	case *ldap.DeleteRequest:
		d.serveDelete(res, m, r.Context)
	case *ldap.ModifyDNRequest:
		d.serveModifyDn(res, m, r.Context)
	case *ldap.CompareRequest:
		d.serveCompare(res, m, r.Context)
	}
}

func (d *Directory) serveBind(rw ldap.ResponseWriter, r *ldap.Request) {
	msg := r.Message.(*ldap.BindRequest)
	// we do only support ldap v3
	if msg.Version != 3 {
		log.Debugf("unsupported LDAP version: %d", msg.Version)
		rw.Write(&ldap.BindResponse{
			Result:  ldap.ProtocolError,
			Message: "server supports only ldap version 3",
		})
		return
	}

	origin := events.Begin("")
	var res *ldap.BindResponse
	var actions []*engine.Action
	var scripted bool
	switch msg.Auth {
	case ldap.Simple:
		log.Debugf("received bind request with messageId %v, version %v. auth: %v", r.MessageId, msg.Version, msg.Name)
		res = d.simpleBind(msg)
		var answer outcome
		answer, actions = d.emitAnswer(origin.Id, engine.LdapBind, msg.Name,
			&engine.LdapBindRequest{Api: d.apiName(), Dn: msg.Name, Password: msg.Password},
			outcome{status: res.Result, message: res.Message})
		res.Result, res.Message, scripted = answer.status, answer.message, answer.scripted
	default:
		// handlers don't see SASL, there is no DN and password to look at
		res = &ldap.BindResponse{
			Result:  ldap.AuthMethodNotSupported,
			Message: "server supports only simple auth method",
		}
	}

	m, doMonitor := monitor.LdapFromContext(r.Context)
	if doMonitor {
		l := NewBindLogEvent(origin, msg, res, scripted, d.eh, d.traits())
		l.SetActions(actions)
		defer func() {
			i := r.Context.Value("time")
			if i != nil {
				t := i.(time.Time)
				l.SetDuration(time.Now().Sub(t).Milliseconds())
			}
		}()
		m.RequestCounter.WithLabel(d.config.Info.Name, "modify").Add(1)
		m.LastRequest.WithLabel(d.config.Info.Name).Set(float64(time.Now().Unix()))
	}

	rw.Write(res)
}

// simpleBind is the directory's own answer to a simple bind. An empty DN is an anonymous bind.
func (d *Directory) simpleBind(msg *ldap.BindRequest) *ldap.BindResponse {
	if msg.Name == "" {
		return &ldap.BindResponse{Result: ldap.Success}
	}
	e := d.getEntry(msg.Name)
	if e == nil {
		return &ldap.BindResponse{Result: ldap.InvalidCredentials}
	}
	pw, ok := e.Attributes["userPassword"]
	if !ok || pw[0] == msg.Password {
		return &ldap.BindResponse{Result: ldap.Success}
	}
	return &ldap.BindResponse{Result: ldap.InvalidCredentials}
}

// isHiddenSubschema reports whether a search omits e: the subschema entry named by the root DSE
// (subschemaDN) is returned only when it is the search base. The root DSE needs no check here,
// the scope filter in the search already drops it for every non-empty base and supported scope.
func isHiddenSubschema(e *Entry, baseDN string, subschemaDN string) bool {
	return subschemaDN != "" && e.Dn == subschemaDN && baseDN != subschemaDN
}

func (d *Directory) subschemaDN() string {
	root, _ := d.config.Entries.Get("")
	if name := root.Attributes["subschemaSubentry"]; len(name) > 0 {
		return name[0]
	}
	return ""
}

func (d *Directory) getEntry(dn string) *Entry {
	e, ok := d.config.Entries.Find(func(e Entry) bool { return e.Dn == dn })
	if !ok {
		return nil
	}
	return &e
}

// outcome is the result code and message of an operation, as the directory computed it or as
// the handlers left it.
type outcome struct {
	status  uint8
	message string
	// scripted is true if a handler changed the status, set by emitAnswer
	scripted bool
}

func (d *Directory) apiName() string {
	return d.config.Info.Name
}

func (d *Directory) traits() events.Traits {
	return events.NewTraits().WithName(d.apiName())
}

func (d *Directory) newLdapEvent(op engine.LdapOperation, dn string, request, response any) *engine.LdapEvent {
	return &engine.LdapEvent{Api: d.apiName(), Operation: op, Dn: dn, Request: request, Response: response}
}

// emitAnswer runs the handlers of an operation with the answer so far and returns the answer
// they leave. Handlers run without any lock of the directory held.
func (d *Directory) emitAnswer(eventId string, op engine.LdapOperation, dn string, request any, answer outcome) (outcome, []*engine.Action) {
	res := &engine.LdapResponse{Status: int64(answer.status), Message: answer.message}
	actions := d.emitter.EmitLdap(eventId, d.newLdapEvent(op, dn, request, res))

	if res.Status < 0 || res.Status > math.MaxUint8 {
		// not a result code: keep the answer and show the mistake in the log
		actions = append(actions, &engine.Action{
			Tags:  map[string]string{},
			Error: &engine.Error{Message: fmt.Sprintf("invalid status %d: a result code is a number from 0 to 255", res.Status)},
		})
		return answer, actions
	}
	after := answerAfterHandlers(answer, outcome{status: uint8(res.Status), message: res.Message})
	after.scripted = after.status != answer.status
	return after, actions
}

// answerAfterHandlers gives a status changed by a handler its standard message, unless the
// handler set a message itself.
func answerAfterHandlers(before, after outcome) outcome {
	if after.status != before.status && after.message == before.message {
		after.message = ldap.StatusText[after.status]
	}
	return after
}

func (d *Directory) serveModify(rw ldap.ResponseWriter, r *ldap.ModifyRequest, ctx context.Context) {
	origin := events.Begin("")
	answer, actions := d.emitAnswer(origin.Id, engine.LdapModify, r.Dn, engine.NewLdapModifyRequest(d.apiName(), r), outcome{status: ldap.Success})

	var res *ldap.ModifyResponse
	if answer.status != ldap.Success {
		res = &ldap.ModifyResponse{ResultCode: answer.status, Message: answer.message}
	} else {
		res = d.applyModify(r)
	}

	m, doMonitor := monitor.LdapFromContext(ctx)
	if doMonitor {
		l := NewModifyLogEvent(origin, r, res, answer.scripted, d.eh, d.traits())
		l.SetActions(actions)
		defer func() {
			i := ctx.Value("time")
			if i != nil {
				t := i.(time.Time)
				l.SetDuration(time.Now().Sub(t).Milliseconds())
			}
		}()
		m.RequestCounter.WithLabel(d.config.Info.Name, "modify").Add(1)
		m.LastRequest.WithLabel(d.config.Info.Name).Set(float64(time.Now().Unix()))
	}

	rw.Write(res)
}

func (d *Directory) applyModify(r *ldap.ModifyRequest) *ldap.ModifyResponse {
	modify := &ModifyRecord{Dn: r.Dn}
	for _, m := range r.Items {
		var t string
		switch m.Operation {
		case ldap.DeleteOperation:
			t = "delete"
		case ldap.AddOperation:
			t = "add"
		case ldap.ReplaceOperation:
			t = "replace"
		}
		a := ModifyAction{
			Type:       t,
			Name:       m.Modification.Type,
			Attributes: map[string][]string{m.Modification.Type: m.Modification.Values},
		}
		modify.Actions = append(modify.Actions, &a)
	}

	if err := d.config.Entries.Apply(modify, d.config.Schema); err != nil {
		var ee *EntryError
		errors.As(err, &ee)
		return &ldap.ModifyResponse{ResultCode: ee.Code, MatchedDn: r.Dn, Message: err.Error()}
	}
	return &ldap.ModifyResponse{ResultCode: ldap.Success, MatchedDn: r.Dn}
}

func (d *Directory) Unbind(ctx context.Context) {
	m, doMonitor := monitor.LdapFromContext(ctx)
	if doMonitor {
		l := NewUnbindEvent(events.Begin(""), d.eh, events.NewTraits().WithName(d.config.Info.Name))
		i := ctx.Value("time")
		if i != nil {
			t := i.(time.Time)
			l.SetDuration(time.Now().Sub(t).Milliseconds())
		}
		m.RequestCounter.WithLabel(d.config.Info.Name, "unbind").Add(1)
		m.LastRequest.WithLabel(d.config.Info.Name).Set(float64(time.Now().Unix()))
	}
}

func (d *Directory) serveAdd(rw ldap.ResponseWriter, r *ldap.AddRequest, ctx context.Context) {
	origin := events.Begin("")
	answer, actions := d.emitAnswer(origin.Id, engine.LdapAdd, r.Dn, engine.NewLdapAddRequest(d.apiName(), r), outcome{status: ldap.Success})

	var res *ldap.AddResponse
	if answer.status != ldap.Success {
		res = &ldap.AddResponse{ResultCode: answer.status, Message: answer.message}
	} else {
		res = d.applyAdd(r)
	}

	m, doMonitor := monitor.LdapFromContext(ctx)
	if doMonitor {
		l := NewAddLogEvent(origin, r, res, answer.scripted, d.eh, d.traits())
		l.SetActions(actions)
		defer func() {
			i := ctx.Value("time")
			if i != nil {
				t := i.(time.Time)
				l.SetDuration(time.Now().Sub(t).Milliseconds())
			}
		}()
		m.RequestCounter.WithLabel(d.config.Info.Name, "add").Add(1)
		m.LastRequest.WithLabel(d.config.Info.Name).Set(float64(time.Now().Unix()))
	}

	rw.Write(res)
}

func (d *Directory) applyAdd(r *ldap.AddRequest) *ldap.AddResponse {
	add := &AddRecord{
		Dn:         r.Dn,
		Attributes: map[string][]string{},
	}
	for _, attr := range r.Attributes {
		add.Attributes[attr.Type] = attr.Values
	}

	if err := d.config.Entries.Apply(add, d.config.Schema); err != nil {
		var ee *EntryError
		errors.As(err, &ee)
		return &ldap.AddResponse{ResultCode: ee.Code, Message: err.Error()}
	}
	return &ldap.AddResponse{ResultCode: ldap.Success, MatchedDn: r.Dn}
}

func (d *Directory) serveDelete(rw ldap.ResponseWriter, r *ldap.DeleteRequest, ctx context.Context) {
	origin := events.Begin("")
	answer, actions := d.emitAnswer(origin.Id, engine.LdapDelete, r.Dn, &engine.LdapDeleteRequest{Api: d.apiName(), Dn: r.Dn}, outcome{status: ldap.Success})

	var res *ldap.DeleteResponse
	if answer.status != ldap.Success {
		res = &ldap.DeleteResponse{ResultCode: answer.status, Message: answer.message}
	} else {
		res = d.applyDelete(r)
	}

	m, doMonitor := monitor.LdapFromContext(ctx)
	if doMonitor {
		l := NewDeleteLogEvent(origin, r, res, answer.scripted, d.eh, d.traits())
		l.SetActions(actions)
		defer func() {
			i := ctx.Value("time")
			if i != nil {
				t := i.(time.Time)
				l.SetDuration(time.Now().Sub(t).Milliseconds())
			}
		}()
		m.RequestCounter.WithLabel(d.config.Info.Name, "delete").Add(1)
		m.LastRequest.WithLabel(d.config.Info.Name).Set(float64(time.Now().Unix()))
	}

	rw.Write(res)
}

func (d *Directory) applyDelete(r *ldap.DeleteRequest) *ldap.DeleteResponse {
	del := &DeleteRecord{Dn: r.Dn}
	if err := d.config.Entries.Apply(del, d.config.Schema); err != nil {
		var ee *EntryError
		errors.As(err, &ee)
		return &ldap.DeleteResponse{ResultCode: ee.Code, MatchedDn: del.Dn, Message: err.Error()}
	}
	return &ldap.DeleteResponse{ResultCode: ldap.Success, MatchedDn: del.Dn}
}

func (d *Directory) serveModifyDn(rw ldap.ResponseWriter, r *ldap.ModifyDNRequest, ctx context.Context) {
	request := &engine.LdapModifyDnRequest{
		Api:          d.apiName(),
		Dn:           r.Dn,
		NewRdn:       r.NewRdn,
		DeleteOldRdn: r.DeleteOldDn,
		NewSuperior:  r.NewSuperiorDn,
	}
	origin := events.Begin("")
	answer, actions := d.emitAnswer(origin.Id, engine.LdapModifyDn, r.Dn, request, outcome{status: ldap.Success})

	var res *ldap.ModifyDNResponse
	if answer.status != ldap.Success {
		res = &ldap.ModifyDNResponse{ResultCode: answer.status, Message: answer.message}
	} else {
		res = d.applyModifyDn(r)
	}

	m, doMonitor := monitor.LdapFromContext(ctx)
	if doMonitor {
		l := NewModifyDNLogEvent(origin, r, res, answer.scripted, d.eh, d.traits())
		l.SetActions(actions)
		defer func() {
			i := ctx.Value("time")
			if i != nil {
				t := i.(time.Time)
				l.SetDuration(time.Now().Sub(t).Milliseconds())
			}
		}()
		m.RequestCounter.WithLabel(d.config.Info.Name, "modifyDN").Add(1)
		m.LastRequest.WithLabel(d.config.Info.Name).Set(float64(time.Now().Unix()))
	}

	rw.Write(res)
}

func (d *Directory) applyModifyDn(r *ldap.ModifyDNRequest) *ldap.ModifyDNResponse {
	modifyDn := &ModifyDnRecord{
		Dn:            r.Dn,
		NewRdn:        r.NewRdn,
		NewSuperiorDn: r.NewSuperiorDn,
		DeleteOldDn:   r.DeleteOldDn,
	}
	if err := d.config.Entries.Apply(modifyDn, d.config.Schema); err != nil {
		var ee *EntryError
		errors.As(err, &ee)
		return &ldap.ModifyDNResponse{ResultCode: ee.Code, MatchedDn: r.Dn, Message: err.Error()}
	}
	return &ldap.ModifyDNResponse{ResultCode: ldap.Success, MatchedDn: r.Dn}
}

func (d *Directory) serveCompare(rw ldap.ResponseWriter, r *ldap.CompareRequest, ctx context.Context) {
	res := &ldap.CompareResponse{ResultCode: d.compare(r)}

	request := &engine.LdapCompareRequest{Api: d.apiName(), Dn: r.Dn, Attribute: r.Attribute, Value: r.Value}
	origin := events.Begin("")
	answer, actions := d.emitAnswer(origin.Id, engine.LdapCompare, r.Dn, request, outcome{status: res.ResultCode, message: res.Message})
	res.ResultCode, res.Message = answer.status, answer.message

	m, doMonitor := monitor.LdapFromContext(ctx)
	if doMonitor {
		l := NewCompareLogEvent(origin, r, res, answer.scripted, d.eh, d.traits())
		l.SetActions(actions)
		defer func() {
			i := ctx.Value("time")
			if i != nil {
				t := i.(time.Time)
				l.SetDuration(time.Now().Sub(t).Milliseconds())
			}
		}()
		m.RequestCounter.WithLabel(d.config.Info.Name, "compare").Add(1)
		m.LastRequest.WithLabel(d.config.Info.Name).Set(float64(time.Now().Unix()))
	}

	rw.Write(res)
}

func (d *Directory) compare(r *ldap.CompareRequest) uint8 {
	if e := d.getEntry(r.Dn); e != nil && slices.Contains(e.Attributes[r.Attribute], r.Value) {
		return ldap.CompareTrue
	}
	return ldap.CompareFalse
}
