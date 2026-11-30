package ldap

import (
	wire "mokapi/ldap"

	"github.com/dop251/goja"
)

type searchScope struct {
	BaseObject   int `json:"BaseObject"`
	SingleLevel  int `json:"SingleLevel"`
	WholeSubtree int `json:"WholeSubtree"`
}

type resultCode struct {
	Success                  int `json:"Success"`
	OperationsError          int `json:"OperationsError"`
	ProtocolError            int `json:"ProtocolError"`
	SizeLimitExceeded        int `json:"SizeLimitExceeded"`
	CompareFalse             int `json:"CompareFalse"`
	CompareTrue              int `json:"CompareTrue"`
	AuthMethodNotSupported   int `json:"AuthMethodNotSupported"`
	ConstraintViolation      int `json:"ConstraintViolation"`
	NoSuchObject             int `json:"NoSuchObject"`
	InvalidCredentials       int `json:"InvalidCredentials"`
	InsufficientAccessRights int `json:"InsufficientAccessRights"`
	Busy                     int `json:"Busy"`
	Unavailable              int `json:"Unavailable"`
	UnwillingToPerform       int `json:"UnwillingToPerform"`
	ObjectClassViolation     int `json:"ObjectClassViolation"`
	EntryAlreadyExists       int `json:"EntryAlreadyExists"`
	CannotCancel             int `json:"CannotCancel"`
}

// The values are the ones of the LDAP protocol, the same a request carries in its scope.
var (
	scope = searchScope{
		BaseObject:   wire.ScopeBaseObject,
		SingleLevel:  wire.ScopeSingleLevel,
		WholeSubtree: wire.ScopeWholeSubtree,
	}
	code = resultCode{
		Success:                  int(wire.Success),
		OperationsError:          int(wire.OperationsError),
		ProtocolError:            int(wire.ProtocolError),
		SizeLimitExceeded:        int(wire.SizeLimitExceeded),
		CompareFalse:             int(wire.CompareFalse),
		CompareTrue:              int(wire.CompareTrue),
		AuthMethodNotSupported:   int(wire.AuthMethodNotSupported),
		ConstraintViolation:      int(wire.ConstraintViolation),
		NoSuchObject:             int(wire.NoSuchObject),
		InvalidCredentials:       int(wire.InvalidCredentials),
		InsufficientAccessRights: int(wire.InsufficientAccessRights),
		Busy:                     int(wire.Busy),
		Unavailable:              int(wire.Unavailable),
		UnwillingToPerform:       int(wire.UnwillingToPerform),
		ObjectClassViolation:     int(wire.ObjectClassViolation),
		EntryAlreadyExists:       int(wire.EntryAlreadyExists),
		CannotCancel:             int(wire.CannotCancel),
	}
)

func Require(_ *goja.Runtime, module *goja.Object) {
	obj := module.Get("exports").(*goja.Object)
	_ = obj.Set("SearchScope", scope)
	_ = obj.Set("ResultCode", code)
}
