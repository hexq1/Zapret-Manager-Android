module zm/tgws/transport

go 1.26.0

require (
	github.com/sagernet/sing v0.9.7-0.20261215065025-7151e5119da6
	golang.org/x/net v0.60.0
)

require golang.org/x/sys v0.49.0 // indirect

require zm/androidapps v0.0.0

replace zm/androidapps => ../../../androidapps

require zm/procowner v0.0.0

replace zm/procowner => ../../../procowner
