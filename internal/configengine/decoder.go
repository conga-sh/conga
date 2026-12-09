// Package configengine implements the configuration-file resolution engine
// shared by the root conga package: decoder registration, search-tier probing,
// strict content validation, and the per-invocation Resolver that turns those
// pieces into loaded files.
package configengine

import (
	"slices"
	"strings"

	"github.com/conga-sh/conga/decoder"
)

// Decoder parses raw configuration bytes into the typed object validated
// against the Command AST during configuration resolution.
type Decoder = decoder.Func

// Registry holds one application's locally registered configuration decoders.
type Registry struct {
	// decoders are stored as any so binaries that register none do not link the
	// decoder package (TestMinimalHello_DecoderPackageEliminated guards this).
	decoders map[string]any
}

// NewRegistry returns an empty per-application decoder registry.
func NewRegistry() *Registry {
	return &Registry{
		decoders: make(map[string]any),
	}
}

// Register adds or replaces the decoder for a file extension (e.g. ".json", ".toml").
func (r *Registry) Register(extension string, decode Decoder) {
	if r == nil {
		return
	}

	r.decoders[normalizeExtension(extension)] = decode
}

// Decoder returns the registered decoder for a file extension, or nil if none
// is registered.
func (r *Registry) Decoder(extension string) Decoder {
	if r == nil {
		return nil
	}

	decode, isDecoder := r.decoders[normalizeExtension(extension)].(Decoder)
	if !isDecoder {
		return nil
	}

	return decode
}

// Extensions returns the sorted decoder file extensions registered in the registry.
func (r *Registry) Extensions() []string {
	if r == nil {
		return nil
	}

	extensions := make([]string, 0, len(r.decoders))
	for extension := range r.decoders {
		extensions = append(extensions, extension)
	}

	slices.Sort(extensions)

	return extensions
}

func normalizeExtension(extension string) string {
	extension = strings.ToLower(strings.TrimSpace(extension))

	extension = strings.TrimPrefix(extension, "*")
	if !strings.HasPrefix(extension, ".") {
		extension = "." + extension
	}

	return extension
}
