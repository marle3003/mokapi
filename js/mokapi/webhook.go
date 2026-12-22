package mokapi

import (
	"mokapi/engine/common"
	"mokapi/js/util"
	"time"

	"github.com/dop251/goja"
)

func (m *Module) Webhook(name, url string, args goja.Value) *common.WebhookResponse {
	if name == "" {
		panic(m.vm.ToValue("webhook name must not be empty"))
	}
	if url == "" {
		panic(m.vm.ToValue("webhook url must not be empty"))
	}

	webhookArgs, opts, err := m.parseWebhookArgs(args)
	if err != nil {
		panic(m.vm.ToValue(err.Error()))
	}

	res, err := m.host.Webhook(name, url, webhookArgs, opts, util.CurrentCause(m.vm))
	if err != nil {
		panic(err)
	}
	return res
}

// parseWebhookArgs splits the JavaScript arguments into the webhook arguments and the
// options of the HTTP client, which behave like the options of mokapi/http.
func (m *Module) parseWebhookArgs(args goja.Value) (common.WebhookArgs, common.HttpClientOptions, error) {
	var webhookArgs common.WebhookArgs
	opts := common.HttpClientOptions{MaxRedirects: 5, Timeout: 60 * time.Second}
	if args == nil || goja.IsUndefined(args) || goja.IsNull(args) {
		return webhookArgs, opts, nil
	}

	if err := m.vm.ExportTo(args, &webhookArgs); err != nil {
		return webhookArgs, opts, err
	}

	obj := args.ToObject(m.vm)
	if v := obj.Get("timeout"); v != nil && !goja.IsUndefined(v) {
		d, err := util.ParseTimeout(v)
		if err != nil {
			return webhookArgs, opts, err
		}
		opts.Timeout = d
	}
	if v := obj.Get("insecure"); v != nil && !goja.IsUndefined(v) {
		insecure, err := util.ParseInsecure(v)
		if err != nil {
			return webhookArgs, opts, err
		}
		opts.Insecure = insecure
	}
	return webhookArgs, opts, nil
}
