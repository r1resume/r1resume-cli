package db

type option func(*config)

type config struct {
	Path string
}

func WithPath(path string) option {
	return func(c *config) { c.Path = path }
}
