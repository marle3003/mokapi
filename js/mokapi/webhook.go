package mokapi

import (
	"fmt"
	"mokapi/engine/callchain"
	"mokapi/engine/common"
	"mokapi/js/util"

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

	// The loop waits for the answer. Meanwhile it runs the jobs of this call: the webhook can be
	// answered by a handler of this script.
	cause := util.CurrentCause(m.vm)
	var res *common.WebhookResponse
	err = m.loop.Wait(func(call *callchain.Call) error {
		opts.Call = call
		var err error
		res, err = m.host.Webhook(name, url, webhookArgs, opts, cause)
		return err
	})
	if callchain.IsRefused(err) {
		err = fmt.Errorf("webhook %s failed: %w", name, err)
	}
	if err != nil {
		panic(err)
	}
	return res
}

// parseWebhookArgs splits the JavaScript arguments into the webhook arguments and the
// options of the HTTP client, which behave like the options of mokapi/http.
func (m *Module) parseWebhookArgs(args goja.Value) (common.WebhookArgs, common.HttpClientOptions, error) {
	var webhookArgs common.WebhookArgs
	opts := util.DefaultHttpClientOptions()
	if !util.IsSet(args) {
		return webhookArgs, opts, nil
	}

	if err := m.vm.ExportTo(args, &webhookArgs); err != nil {
		return webhookArgs, opts, err
	}

	obj := args.ToObject(m.vm)
	if v := obj.Get("timeout"); util.IsSet(v) {
		d, err := util.ParseTimeout(v)
		if err != nil {
			return webhookArgs, opts, err
		}
		opts.Timeout = d
	}
	if v := obj.Get("insecure"); util.IsSet(v) {
		insecure, err := util.ParseInsecure(v)
		if err != nil {
			return webhookArgs, opts, err
		}
		opts.Insecure = insecure
	}
	return webhookArgs, opts, nil
}
