package encoding

import (
	"encoding/json"
	"fmt"
	"mokapi/media"
)

type JsonDecoder struct {
}

func (d *JsonDecoder) IsSupporting(contentType media.ContentType) bool {
	return contentType.IsJson()
}

func (d *JsonDecoder) Decode(b []byte, state *DecodeState) (any, error) {
	var i any
	err := json.Unmarshal(b, &i)
	if err != nil {
		return nil, fmt.Errorf("invalid json format: %v", err)
	}
	return state.parser.Parse(i)
}
