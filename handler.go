package main

import (
	"net/http"

	"github.com/docker/go-plugins-helpers/sdk"
	"github.com/docker/go-plugins-helpers/secrets"
	"github.com/docker/go-plugins-helpers/volume"
)

// combinedManifest advertises BOTH plugin interfaces on the single activation
// endpoint. The go-plugins-helpers volume.Handler and secrets.Handler each own
// their own /Plugin.Activate, so they cannot be composed directly; instead we
// build one sdk.Handler with the merged manifest and register every route on it.
const combinedManifest = `{"Implements": ["VolumeDriver", "secretprovider"]}`

// Volume driver route paths (mirrors go-plugins-helpers/volume, which keeps
// these unexported).
const (
	volCreate       = "/VolumeDriver.Create"
	volGet          = "/VolumeDriver.Get"
	volList         = "/VolumeDriver.List"
	volRemove       = "/VolumeDriver.Remove"
	volPath         = "/VolumeDriver.Path"
	volMount        = "/VolumeDriver.Mount"
	volUnmount      = "/VolumeDriver.Unmount"
	volCapabilities = "/VolumeDriver.Capabilities"

	secretGet = "/SecretProvider.GetSecret"
)

// newCombinedHandler returns a single handler serving the volume driver and the
// secret provider over one Unix socket.
func newCombinedHandler(vd volume.Driver, sd secrets.Driver) sdk.Handler {
	h := sdk.NewHandler(combinedManifest)
	registerVolumeRoutes(h, vd)
	registerSecretRoutes(h, sd)
	return h
}

func registerVolumeRoutes(h sdk.Handler, d volume.Driver) {
	h.HandleFunc(volCreate, func(w http.ResponseWriter, r *http.Request) {
		req := &volume.CreateRequest{}
		if sdk.DecodeRequest(w, r, req) != nil {
			return
		}
		if err := d.Create(req); err != nil {
			sdk.EncodeResponse(w, volume.NewErrorResponse(err.Error()), true)
			return
		}
		sdk.EncodeResponse(w, struct{}{}, false)
	})
	h.HandleFunc(volRemove, func(w http.ResponseWriter, r *http.Request) {
		req := &volume.RemoveRequest{}
		if sdk.DecodeRequest(w, r, req) != nil {
			return
		}
		if err := d.Remove(req); err != nil {
			sdk.EncodeResponse(w, volume.NewErrorResponse(err.Error()), true)
			return
		}
		sdk.EncodeResponse(w, struct{}{}, false)
	})
	h.HandleFunc(volMount, func(w http.ResponseWriter, r *http.Request) {
		req := &volume.MountRequest{}
		if sdk.DecodeRequest(w, r, req) != nil {
			return
		}
		res, err := d.Mount(req)
		if err != nil {
			sdk.EncodeResponse(w, volume.NewErrorResponse(err.Error()), true)
			return
		}
		sdk.EncodeResponse(w, res, false)
	})
	h.HandleFunc(volPath, func(w http.ResponseWriter, r *http.Request) {
		req := &volume.PathRequest{}
		if sdk.DecodeRequest(w, r, req) != nil {
			return
		}
		res, err := d.Path(req)
		if err != nil {
			sdk.EncodeResponse(w, volume.NewErrorResponse(err.Error()), true)
			return
		}
		sdk.EncodeResponse(w, res, false)
	})
	h.HandleFunc(volGet, func(w http.ResponseWriter, r *http.Request) {
		req := &volume.GetRequest{}
		if sdk.DecodeRequest(w, r, req) != nil {
			return
		}
		res, err := d.Get(req)
		if err != nil {
			sdk.EncodeResponse(w, volume.NewErrorResponse(err.Error()), true)
			return
		}
		sdk.EncodeResponse(w, res, false)
	})
	h.HandleFunc(volUnmount, func(w http.ResponseWriter, r *http.Request) {
		req := &volume.UnmountRequest{}
		if sdk.DecodeRequest(w, r, req) != nil {
			return
		}
		if err := d.Unmount(req); err != nil {
			sdk.EncodeResponse(w, volume.NewErrorResponse(err.Error()), true)
			return
		}
		sdk.EncodeResponse(w, struct{}{}, false)
	})
	h.HandleFunc(volList, func(w http.ResponseWriter, r *http.Request) {
		res, err := d.List()
		if err != nil {
			sdk.EncodeResponse(w, volume.NewErrorResponse(err.Error()), true)
			return
		}
		sdk.EncodeResponse(w, res, false)
	})
	h.HandleFunc(volCapabilities, func(w http.ResponseWriter, r *http.Request) {
		sdk.EncodeResponse(w, d.Capabilities(), false)
	})
}

func registerSecretRoutes(h sdk.Handler, d secrets.Driver) {
	h.HandleFunc(secretGet, func(w http.ResponseWriter, r *http.Request) {
		var req secrets.Request
		if sdk.DecodeRequest(w, r, &req) != nil {
			return
		}
		res := d.Get(req)
		sdk.EncodeResponse(w, res, res.Err != "")
	})
}
