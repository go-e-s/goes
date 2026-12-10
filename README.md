Package `goes` provides a monolithic program and configuration for
embedded systems, multi-feature apps, and container images.

*How is this pronounced?*

We prefer "**go e-s**", aka. "**go e**[_mbedded_]**-s**[_ystem_]".

*How is it monlithic?*

The live image of a Unix distribution is an assembly of binary packages
and base configuration built from interdependent source packages by
maintainers.

With `goes`, the package assembly, base configuration, and
interdependency is handled by `go build`.  The result is a single, thus
monolithic, program including all of the commands that the maintainer
intends to support on the target system, app, or container image.

*Tree*

The top level [main] initializes a feature tree before
performing the feature selected by the program args.

The [cmd] subdirectory contains alternate feature subset mains.

The [pkg] subdirectory contains exported feature packages.

*Build*

- Native or cross
```console
$ [GOOS=<goos>] [GOARCH=<goarch>] go build [./cmd/goes-SUBSET]
```

- [OCI] image
```console
$ install -dU [cmd/goes-SUBSET/]kodata ...
$ go tool epoch-ko [./cmd/goes-SUBSET]
```

- [Apple-container] image

```console
$ install -dU [cmd/goes-SUBSET/]kodata ...
$ go tool apple-container-build [./cmd/goes-SUBSET]
```

All `kodata` is copied to the container's `/ko-data` directory.

*Run*

- Native
```console
$ ./goes[-SUBSET] ...
```

- Docker
```console
$ export DOCKER_DEFAULT_PLATFORM=linux/<goarch>
$ docker run --rm --tmpfs /tmp -i -t ko.local/goes[-SUBSET] ...
```

- Apple container
```console
$ container run --rm --tmpfs /tmp -i -t goes[-SUBSET] ...
```

*Origin*

Platina Systems started this project in 2015 for a top-of-rack switch.
Platina made other projects that imported the `goes` framework and
features to implement control daemons, boot loader, BIOS, and Baseboard
Management Controller [BMC] that were later adapted for managed servers.
Platina then added [VPN] server and tunnel features for secure management
of distributed assets just before it ceased operations in Jan, 2026.

The primary developer, Tom Grennan, continues to maintain this as a
retirement hobby.

---

*&copy; 2015-2025 Platina Systems, Inc. All rights reserved.*
*&copy; 2026 Tom Grennan. All rights reserved.*
*Use of this source code is governed by this GPLv2-style [LICENSE].*

[BMC]: https://www.supermicro.com/en/glossary/baseboard-management-controller
[LICENSE]: ./LICENSE
[OCI]: https://opencontainers.org/
[VPN]: https://en.wikipedia.org/wiki/Virtual_private_network
[apple-container]: https://github.com/apple/container
[cmd]: ./cmd
[main]: ./main_unix.go
[pkg]: ./pkg
