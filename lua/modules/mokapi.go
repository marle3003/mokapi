package modules

import (
	"fmt"
	"mokapi/engine/common"
	"mokapi/lua/convert"
	"reflect"

	log "github.com/sirupsen/logrus"
	lua "github.com/yuin/gopher-lua"
)

type Mokapi struct {
	host common.Host
}

type everyArgs struct {
	Times int
	Tags  map[string]string
}

type onArgs struct {
	Tags map[string]string
}

func NewMokapi(host common.Host) *Mokapi {
	return &Mokapi{host: host}
}

func (m *Mokapi) every(l *lua.LState) int {
	every := l.ToString(1)

	s := l.ToFunction(2)
	fn := func(_ string, eventLogger func(level, message string)) {
		// a Lua script has no event loop that would do this for the job
		m.host.SetEventLogger(eventLogger)
		defer m.host.SetEventLogger(nil)

		co, cocancel := l.NewThread()
		defer func() {
			if cocancel != nil {
				cocancel()
			}
		}()
		_, err, values := l.Resume(co, s)
		_ = values

		if err != nil {
			panic(err)
		}
	}

	args := &everyArgs{}
	if lArg := l.Get(3); lArg != lua.LNil {
		if err := convert.FromLua(lArg, &args); err != nil {
			log.Error(err)
		}
	}

	opt := common.JobOptions{
		Times:                 args.Times,
		Tags:                  args.Tags,
		SkipImmediateFirstRun: false,
	}
	id, err := m.host.Every(every, fn, opt)

	if err != nil {
		l.Push(lua.LNumber(id))
		l.Push(lua.LString(err.Error()))
		return 2
	}

	l.Push(lua.LNumber(id))
	return 1
}

func (m *Mokapi) on(l *lua.LState) int {
	evt := l.CheckString(1)

	s := l.ToFunction(2)
	fn := func(ctx *common.EventContext) (bool, error) {
		values := make([]lua.LValue, 0, len(ctx.Args))
		for _, arg := range ctx.Args {
			i, err := convert.ToLua(l, arg)
			if err != nil {
				return false, err
			}
			values = append(values, i)
		}

		co, cocancel := l.NewThread()
		defer func() {
			if cocancel != nil {
				cocancel()
			}
		}()
		_, err, retValues := l.Resume(co, s, values...)

		if err != nil {
			return false, err
		}

		if retValues[0] == lua.LTrue {
			for i, val := range values {
				// update only pointers
				if reflect.ValueOf(ctx.Args[i]).Kind() == reflect.Ptr {
					err = convert.FromLua(val, ctx.Args[i])
					if err != nil {
						return false, err
					}
				}

			}
		}

		return retValues[0] == lua.LTrue, nil
	}

	args := &onArgs{}
	if lArg := l.Get(3); lArg != lua.LNil {
		if err := convert.FromLua(lArg, &args); err != nil {
			log.Error(err)
		}
	}

	switch evt {
	case "http":
		m.host.OnHttp(common.HttpFilter{}, fn, common.EventArgs{Tags: args.Tags})
	case "kafka":
		m.host.OnKafka(common.KafkaFilter{}, fn, common.EventArgs{Tags: args.Tags})
	case "mqtt":
		m.host.OnMqtt(common.MqttFilter{}, fn, common.EventArgs{Tags: args.Tags})
	case "websocket":
		m.host.OnWebsocket(common.WebsocketFilter{}, fn, common.EventArgs{Tags: args.Tags})
	case "smtp":
		m.host.OnMail(common.MailFilter{}, fn, common.EventArgs{Tags: args.Tags})
	case "ldap":
		m.host.OnLdap(common.LdapFilter{Operation: common.LdapSearch}, fn, common.EventArgs{Tags: args.Tags})
	default:
		log.Error(fmt.Errorf("unknown event: %s", evt))
	}

	return 0
}

func (m *Mokapi) Loader(state *lua.LState) int {
	exports := map[string]lua.LGFunction{
		"every": m.every,
		"on":    m.on,
	}

	mod := state.SetFuncs(state.NewTable(), exports)

	state.Push(mod)
	return 1
}
