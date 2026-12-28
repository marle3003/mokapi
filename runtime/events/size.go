package events

// SizeOf returns the bytes that a value keeps: the length of strings and byte slices, and of keys
// and values of maps and lists. Numbers, booleans and anything else count as 0, so the result is a
// little below the memory the value really needs.
func SizeOf(v any) int {
	switch v := v.(type) {
	case string:
		return len(v)
	case []byte:
		return len(v)
	case []string:
		n := 0
		for _, s := range v {
			n += len(s)
		}
		return n
	case []any:
		n := 0
		for _, item := range v {
			n += SizeOf(item)
		}
		return n
	case map[string]string:
		n := 0
		for key, value := range v {
			n += len(key) + len(value)
		}
		return n
	case map[string]any:
		n := 0
		for key, value := range v {
			n += len(key) + SizeOf(value)
		}
		return n
	case map[string][]string:
		n := 0
		for key, value := range v {
			n += len(key) + SizeOf(value)
		}
		return n
	}
	return 0
}
