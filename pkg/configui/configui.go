package configui

// TODO(UI-01): initial stub for a configuration GUI.
// Future versions will present environment variables such as MODEL_CACHE,
// MODEL_CACHE_SERVER and MODEL_CACHE_EXPORT in a web form.
// The stub only holds placeholders so other packages can import it.

type Settings struct {
	ModelCache       string
	ModelCacheServer string
	ModelCacheExport string
}

// Load returns default settings for the GUI stub.
func Load() *Settings {
	return &Settings{}
}
