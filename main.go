// Command docker-volume-sops is a Docker plugin that decrypts SOPS-encrypted
// files. It implements BOTH the volume driver (for `docker run`/compose) and the
// Swarm secret provider (for `docker service`) over a single socket.
//
// Subcommands:
//
//	(none) / serve   run the plugin (default; the managed-plugin entrypoint)
//	version          print the version
package main

import (
	"fmt"
	"log"
	"os"
	_ "time/tzdata" // embed the IANA tz database so LoadLocation works on a scratch rootfs

	"github.com/docker/go-plugins-helpers/volume"
)

var version = "dev"

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "version":
			fmt.Println(version)
			return
		case "serve":
			// fall through to serve
		default:
			log.Fatalf("unknown subcommand %q (want serve|version)", os.Args[1])
		}
	}
	serve()
}

func serve() {
	root := envOr("SECRETS_ROOT", "/var/lib/docker-secrets/volumes")
	statePath := envOr("SECRETS_STATE", "/var/lib/docker-secrets/state.json")
	baseDir := envOr("SECRETS_DIR", "/etc/docker-secrets")
	socket := envOr("SECRETS_SOCKET", "sops")

	vd, err := newDriver(root, statePath)
	if err != nil {
		log.Fatalf("failed to initialise volume driver: %v", err)
	}
	sd := newSecretDriver(baseDir)

	var _ volume.Driver = vd // compile-time assertion the volume interface is satisfied

	h := newCombinedHandler(vd, sd)
	log.Printf("docker-volume-sops %s: serving VolumeDriver + secretprovider on /run/docker/plugins/%s.sock", version, socket)

	if err := h.ServeUnix(socket, 0); err != nil {
		log.Fatalf("serve failed: %v", err)
	}
}
