package internal

type Provider interface {
	Name() string
	FetchUsage() ([]byte, error)
}
