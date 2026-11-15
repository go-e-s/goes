module github.com/platinasystems/goes/v2

go 1.27.0

require (
	github.com/creack/pty v1.1.18
	github.com/prometheus-community/pro-bing v0.3.0
	golang.org/x/net v0.42.0
	golang.org/x/sys v0.36.0
	golang.org/x/term v0.35.0
)

require (
	github.com/google/uuid v1.3.0 // indirect
	golang.org/x/sync v0.3.0 // indirect
)

tool (
	github.com/platinasystems/goes/v2/cmd/apple-container-build
	github.com/platinasystems/goes/v2/cmd/epoch-ko
)
