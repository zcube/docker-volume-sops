# docker-volume-sops

A single Docker plugin that decrypts [SOPS](https://github.com/getsops/sops)-encrypted
files and exposes the plaintext to containers. It implements **both** Docker
plugin interfaces from one binary / one socket:

- **Volume driver** (`docker.volumedriver/1.0`) — for `docker run` / Compose.
  Decrypts at mount time into a private **tmpfs** (RAM) on Linux; wiped on unmount.
- **Secret provider** (`docker.secretprovider/1.0`) — for **Swarm** services.
  Returns the decrypted value on demand; Swarm mounts it at `/run/secrets/<name>`.

Decryption uses the SOPS library directly (`getsops/sops/v3/decrypt`), so **age,
PGP, AWS KMS, GCP KMS, Azure Key Vault and HashiCorp Vault** key sources all work
with no `sops` binary required in the plugin.

## Install

The plugin is published to GHCR as a native managed plugin. Install it the
standard way — pick the tag for your host architecture:

```bash
# amd64
docker plugin install --grant-all-permissions ghcr.io/zcube/docker-volume-sops:latest --alias sops
# arm64
docker plugin install --grant-all-permissions ghcr.io/zcube/docker-volume-sops:arm64 --alias sops
```

`--alias sops` lets you refer to the driver as `sops` instead of the full ref.
Pin a release with `:<version>-<arch>` (e.g. `:1.0.0-amd64`).

Put the decryption key and encrypted files under `/etc/docker-secrets` on the
host (bind-mounted into the plugin — see `config.json`):

```bash
sudo mkdir -p /etc/docker-secrets
sudo cp age.txt     /etc/docker-secrets/age.txt        # your age private key
sudo cp db.enc.yaml /etc/docker-secrets/db.enc.yaml    # your encrypted secret
```

Change the key source if needed (disable the plugin first):

```bash
docker plugin disable sops
docker plugin set sops SOPS_AGE_KEY_FILE=/etc/docker-secrets/age.txt
docker plugin enable sops
```

Other key backends: set `AWS_REGION` (KMS), `GOOGLE_APPLICATION_CREDENTIALS`,
etc. via `docker plugin set`.

## Use it — volume driver (`docker run` / Compose)

```bash
docker volume create -d sops -o source=/etc/docker-secrets/db.enc.yaml dbsecret
docker run --rm -v dbsecret:/run/secrets:ro alpine cat /run/secrets/db.yaml
```

Or via Compose — see [`examples/docker-compose.yml`](examples/docker-compose.yml).

### Volume options (`-o key=value`)

| Option | Required | Default | Description |
| --- | --- | --- | --- |
| `source` | ✅ | — | Absolute path to the SOPS-encrypted file (must be visible to the plugin). |
| `format` | | inferred from extension | `json` \| `yaml` \| `dotenv` \| `binary`. |
| `filename` | | source name minus `.enc`/`.sops` | Name of the decrypted file inside the volume. |
| `tmpfs` | | `true` (Linux) | Back the mount with an in-RAM tmpfs. |
| `age_key_file` | | plugin default | Absolute path (plugin-visible) to a **per-volume** age identity file. |

### Per-volume / per-secret keys

By default the plugin uses one shared age key (`SOPS_AGE_KEY_FILE`). To scope a
different key per volume, point `age_key_file` at another identity file — it
becomes the *only* age key used for that volume's decryption:

```bash
docker volume create -d sops \
  -o source=/etc/docker-secrets/teamA.enc.yaml \
  -o age_key_file=/etc/docker-secrets/keys/teamA.txt teamA
```

For Swarm secrets, use the `age_key_file` label likewise:

```bash
docker secret create --driver sops \
  --label source=/etc/docker-secrets/teamA.enc.yaml \
  --label age_key_file=/etc/docker-secrets/keys/teamA.txt teamA
```

**Note — "per-container" keys:** the volume `Mount` API does not tell the plugin
*which container* is mounting, so a key cannot be chosen from the consuming
container's identity/env. Give each container its own volume (each with its own
`age_key_file`) to achieve the same effect. The plugin is one shared process, so
it can read every key file it is pointed at — for hard tenant isolation, run
separate plugin instances (distinct alias + bind mount + key dir) per tenant.

## Use it — secret provider (Swarm)

```bash
docker swarm init
# source/format are passed as labels; the driver decrypts on demand
docker secret create --driver sops \
  --label source=/etc/docker-secrets/db.enc.yaml mysecret
docker service create --name app --secret mysecret \
  alpine sh -c 'cat /run/secrets/mysecret; sleep 3600'
```

If you omit the `source` label, the driver looks for `/etc/docker-secrets/<secret-name>`
(override the base dir with the `SECRETS_DIR` plugin env).

## How it works (volume lifecycle)

| Event | Action |
| --- | --- |
| `docker volume create` | Records the source path + options, validates the file exists. Nothing is decrypted. |
| First `Mount` | Creates the mountpoint, mounts a tmpfs (Linux), decrypts the source, writes the plaintext (mode `0400`). |
| Extra `Mount`s | Reuse the same mountpoint (refcounted). |
| Last `Unmount` | Removes the plaintext file and unmounts the tmpfs. |
| `docker volume rm` | Drops the definition (refuses while mounted). |

## Build & test locally

```bash
make test                 # go vet + unit tests
make build                # host binary

# build + install from source (native arch) for local testing:
make plugin-push TAG=dev PLUGIN_NAME=localhost:5000/sops   # to a local registry, or
make plugin        TAG=dev PLUGIN_NAME=zcube/sops          # create locally
make plugin-enable TAG=dev PLUGIN_NAME=zcube/sops

./examples/setup-demo.sh  # generate an age key + sample encrypted secret
```

## Releasing

CI (`.github/workflows/release.yml`) publishes to GHCR on a `v*` tag, building
`amd64` (on `ubuntu-latest`) and `arm64` (on `ubuntu-24.04-arm`) natively:

```bash
git tag v1.0.0 && git push origin v1.0.0
# → ghcr.io/zcube/docker-volume-sops:{latest, amd64, arm64, 1.0.0-amd64, 1.0.0-arm64}
```

## Security notes

- Plaintext lives only in tmpfs (RAM) while at least one container has the
  volume mounted; it is removed on the final unmount.
- The plugin needs `CAP_SYS_ADMIN` (for `mount(2)`) and a `propagatedMount` so
  the tmpfs propagates to consuming containers — declared in `config.json`.
- Mount consuming volumes read-only (`:ro`) and prefer paths like `/run/secrets`.
- The decryption key must be reachable by the plugin but should never be baked
  into an image — bind-mount it (as `config.json` does) or inject via KMS/Vault.
