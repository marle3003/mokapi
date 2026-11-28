package ldap_test

import (
	"mokapi/config/dynamic"
	"mokapi/engine/common"
	"mokapi/engine/enginetest"
	"mokapi/js"
	"mokapi/js/eventloop"
	"mokapi/js/ldap"
	"mokapi/js/require"
	"testing"

	"github.com/dop251/goja"
	r "github.com/stretchr/testify/require"
)

func TestLdap(t *testing.T) {
	testcases := []struct {
		name string
		test func(t *testing.T, vm *goja.Runtime, host *enginetest.Host)
	}{
		{
			name: "ResultCode",
			test: func(t *testing.T, vm *goja.Runtime, host *enginetest.Host) {
				host.KafkaClientTest = &enginetest.KafkaClient{ProduceFunc: func(args *common.KafkaProduceArgs) (*common.KafkaProduceResult, error) {
					return &common.KafkaProduceResult{}, nil
				}}

				v, err := vm.RunString(`
					const ldap = require("mokapi/ldap");
					ldap.ResultCode.SizeLimitExceeded
				`)
				r.NoError(t, err)
				r.Equal(t, int64(4), v.Export())
			},
		},
		{
			name: "SearchScope matches the scope of a request",
			test: func(t *testing.T, vm *goja.Runtime, host *enginetest.Host) {
				v, err := vm.RunString(`
					const ldap = require("mokapi/ldap");
					[ldap.SearchScope.BaseObject, ldap.SearchScope.SingleLevel, ldap.SearchScope.WholeSubtree]
				`)
				r.NoError(t, err)
				r.Equal(t, []any{int64(0), int64(1), int64(2)}, v.Export())
			},
		},
		{
			name: "ResultCode has the RFC 4511 codes",
			test: func(t *testing.T, vm *goja.Runtime, host *enginetest.Host) {
				v, err := vm.RunString(`
					const ldap = require("mokapi/ldap");
					const c = ldap.ResultCode;
					({
						Success: c.Success, CompareFalse: c.CompareFalse, CompareTrue: c.CompareTrue,
						ConstraintViolation: c.ConstraintViolation, NoSuchObject: c.NoSuchObject,
						InvalidCredentials: c.InvalidCredentials, InsufficientAccessRights: c.InsufficientAccessRights,
						Busy: c.Busy, Unavailable: c.Unavailable, UnwillingToPerform: c.UnwillingToPerform,
						ObjectClassViolation: c.ObjectClassViolation, EntryAlreadyExists: c.EntryAlreadyExists,
					})
				`)
				r.NoError(t, err)
				r.Equal(t, map[string]any{
					"Success": int64(0), "CompareFalse": int64(5), "CompareTrue": int64(6),
					"ConstraintViolation": int64(19), "NoSuchObject": int64(32),
					"InvalidCredentials": int64(49), "InsufficientAccessRights": int64(50),
					"Busy": int64(51), "Unavailable": int64(52), "UnwillingToPerform": int64(53),
					"ObjectClassViolation": int64(65), "EntryAlreadyExists": int64(68),
				}, v.Export())
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			vm := goja.New()
			host := &enginetest.Host{}
			js.EnableInternal(vm, host, &eventloop.EventLoop{}, &dynamic.Config{})
			req, err := require.NewRegistry(nil)
			r.NoError(t, err)
			req.Enable(vm)
			req.RegisterNativeModule("mokapi/ldap", ldap.Require)

			tc.test(t, vm, host)
		})
	}
}
