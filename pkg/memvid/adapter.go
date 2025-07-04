package memvid

// Adapter provides a thin layer between the Memvid store and higher level
// frameworks such as Sponge. It is experimental and will evolve with the
// upcoming persistent memory features.
type Adapter interface {
	// Save stores the snippet under the given key. Future implementations may
	// group multiple segments per key.
	Save(key, text string) error
	// Load retrieves all snippets associated with the key.
	Load(key string) ([]string, error)
	// Delete removes any snippets tied to the key.
	Delete(key string) error
}

// FileAdapter is a placeholder that wraps a Store. The methods will map the
// generic Adapter calls to the MP4 index once the persistence format is final.
type FileAdapter struct {
	store *Store
}

// NewFileAdapter creates a new adapter for the given store.
func NewFileAdapter(s *Store) *FileAdapter { return &FileAdapter{store: s} }

func (a *FileAdapter) Save(key, text string) error {
	// TODO: implement persistent writes using the Store
	_ = key
	_ = text
	return nil
}

func (a *FileAdapter) Load(key string) ([]string, error) {
	// TODO: implement lookups via the Store
	_ = key
	return nil, nil
}

func (a *FileAdapter) Delete(key string) error {
	// TODO: implement deletion once the Store supports it
	_ = key
	return nil
}
