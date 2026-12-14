package main

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/prusa3d/prusa-connect/sdk/fault"
)

// The namespace the host derives from the Go module path.
//
//nolint:gochecknoglobals // built once at start-up.
var faultDomain = mustDomain("com.github.aux.fynnoverse.openprinttag-connect")

//nolint:gochecknoglobals // definitions built once at start-up.
var (
	RouteNotFound = fault.Register(faultDomain, "ROUTE_NOT_FOUND", http.StatusNotFound, fault.Document(
		"This module does not serve that path",
		"Read openapi.json. Every path in it is relative to the module's mount.",
		fault.RetryNever, fault.ShowDetail, "path"))
	BadRequest = fault.Register(faultDomain, "BAD_REQUEST", http.StatusBadRequest, fault.Document(
		"The request is not valid",
		"Correct the values the detail names and send it again.",
		fault.RetryNever, fault.ShowDetail, "reason"))
	NotConnected = fault.Register(faultDomain, "NOT_CONNECTED", http.StatusConflict, fault.Document(
		"No Flipper Zero is connected",
		"Connect the Flipper over USB or Bluetooth first.",
		fault.RetryNever, fault.ShowDetail))
	Busy = fault.Register(faultDomain, "BUSY", http.StatusConflict, fault.Document(
		"The Flipper is busy with another job",
		"Wait until the running read or write ends, or cancel it.",
		fault.RetryAllowed, fault.ShowDetail))
	DeviceFailed = fault.Register(faultDomain, "DEVICE_FAILED", http.StatusBadGateway, fault.Document(
		"The Flipper Zero refused or did not answer",
		"Read the detail. Check that the Flipper is unlocked, on its main screen, and that the OpenPrintTag app is installed.",
		fault.RetryAllowed, fault.ShowDetail, "reason"))
	Forbidden = fault.Register(faultDomain, "FORBIDDEN", http.StatusForbidden, fault.Document(
		"You may not do this",
		"Ask an administrator for the operator role on modules, or use an account that has it.",
		fault.RetryNever, fault.ShowDetail, "reason"))
	NotAsked = fault.Register(faultDomain, "NOT_ASKED", http.StatusServiceUnavailable, fault.Document(
		"The server could not say who may use the Flipper",
		"Try again. If it stays, check that the module was installed with the checks it asks for.",
		fault.RetryAllowed, fault.ShowDetail, "reason"))
	NotFlipper = fault.Register(faultDomain, "NOT_FLIPPER", http.StatusBadRequest, fault.Document(
		"That is not a Flipper Zero",
		"Choose a port or a Bluetooth device the list marks as a Flipper. Search again if it is missing.",
		fault.RetryNever, fault.ShowDetail, "reason"))
	EncodeFailed = fault.Register(faultDomain, "ENCODE_FAILED", http.StatusUnprocessableEntity, fault.Document(
		"The data does not fit the tag or is not valid",
		"Remove optional fields or shorten texts, then try again.",
		fault.RetryNever, fault.ShowDetail, "reason"))
)

func mustDomain(name string) fault.Domain {
	domain, err := fault.NewDomain(name)
	if err != nil {
		panic(fmt.Sprintf("openprinttag: %s is not a fault domain: %v", name, err))
	}
	return domain
}

func refuse(w http.ResponseWriter, r *http.Request, raised *fault.Fault) {
	problem := raised.ProblemJSON(r.URL.Path)
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(problem.Status)
	_ = json.NewEncoder(w).Encode(problem)
}

func answer(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
