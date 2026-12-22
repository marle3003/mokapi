package engine

import (
	"mokapi/engine/common"
	"mokapi/ldap"
)

type LdapEventHandler = eventHandler[common.LdapFilter]

type LdapEventDispatcher struct {
	dispatcher[common.LdapFilter]
}

func (sh *scriptHost) OnLdap(filter common.LdapFilter, do common.EventHandlerFunc, args common.EventArgs) {
	sh.engine.LdapEventDispatcher.Register(sh.name, newEventHandler(sh, "ldap", filter, do, args))
}

// EmitLdap runs the handlers registered for the operation of the event, the LDAP API and a DN
// that contains the DN of the event. Handlers change event.Response in place.
func (e *LdapEventDispatcher) EmitLdap(eventId string, event *common.LdapEvent) []*common.Action {
	return e.emit(emitOptions[common.LdapFilter]{
		eventId: eventId,
		shouldEmit: func(f common.LdapFilter) bool {
			return f.Operation == event.Operation &&
				matchesIfPresent(f.Api, event.Api) &&
				ldap.IsWithin(event.Dn, f.Dn)
		},
	}, event.Request, event.Response)
}
