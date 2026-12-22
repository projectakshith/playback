package debrid

import "strings"

// ParseIndexers parses DEBRID_INDEXERS entries formatted as "Name=URLPrefix"
// (or a bare URL prefix, in which case the host is used as the name). Empty
// input returns the built-in Torrentio + Comet + StremThru defaults (plus the
// direct TPB/EZTV APIs which are always queried).
func ParseIndexers(spec string) []Indexer {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return defaultIndexers
	}
	parts := strings.Split(spec, ",")
	out := make([]Indexer, 0, len(parts))
	for _, part := range parts {
		entry := strings.TrimSpace(part)
		if entry == "" {
			continue
		}
		name := ""
		prefix := entry
		if idx := strings.Index(entry, "="); idx > 0 {
			name = strings.TrimSpace(entry[:idx])
			prefix = strings.TrimSpace(entry[idx+1:])
		}
		if prefix == "" {
			continue
		}
		if name == "" {
			name = prefix
			if after := strings.TrimPrefix(strings.TrimPrefix(prefix, "https://"), "http://"); after != prefix {
				if slash := strings.Index(after, "/"); slash > 0 {
					name = after[:slash]
				}
			}
		}
		out = append(out, Indexer{Name: name, Prefix: strings.TrimRight(prefix, "/") + "/"})
	}
	if len(out) == 0 {
		return defaultIndexers
	}
	return out
}
