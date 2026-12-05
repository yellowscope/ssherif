# Agent instructions

## Build after every change

After making any code change, always build the binary locally into the `bin/`
folder before considering the task complete:

```bash
make build
```

This produces `bin/ssherif` (see `.gitignore`; build artifacts are not
committed).

## Cross-build after every change

After making any code change, also cross-compile the release binaries so the
macOS builds stay current:

```bash
make cross
```

This writes all four release binaries:

- `bin/linux-amd64/ssherif`
- `bin/darwin-arm64/ssherif` (Apple Silicon)
- `bin/darwin-amd64/ssherif` (Intel)
- `bin/windows-amd64/ssherif.exe`

Do not skip this on macOS-only changes; it is how the Mac binaries are
produced. `make build` still writes the host binary to `bin/ssherif`; the
`bin/linux-amd64/` copy is the portable Linux release build.

Before finishing, also run the project checks when relevant:

```bash
make fmt
make vet
make test
```
