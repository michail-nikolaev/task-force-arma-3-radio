package main

import (
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"

	"tbdspeak/arma/extlink"
)

// notConnectedReply is what Arma gets when there is no answer to give: the
// client is not running, or did not reply in time. TFAR's sendPlayerInfo paints
// any reply but "OK" as a hint and compares this exact string to suppress it,
// as it does for the TeamSpeak extension's "Not connected to TeamSpeak".
const notConnectedReply = "Not connected to TBDSpeak"

func notConnected() string { return notConnectedReply }

// defaultHost is where the client is unless the addon says otherwise.
const defaultHost = "127.0.0.1"

// endpoint is where the TBDSpeak client listens for the extension link. It
// comes from TFAR's addon settings, through setEndpoint; there is no file.
type endpoint struct {
	host string
	port int
}

func defaultEndpoint() endpoint {
	return endpoint{host: defaultHost, port: extlink.DefaultPort}
}

// url is the WebSocket the DLL dials. JoinHostPort brackets an IPv6 host.
func (e endpoint) url() string {
	return "ws://" + net.JoinHostPort(e.host, strconv.Itoa(e.port)) + extlink.Path
}

// parseEndpoint reads the arguments of setEndpoint: address, port.
func parseEndpoint(argv []string) (endpoint, error) {
	if len(argv) != 2 {
		return endpoint{}, fmt.Errorf("setEndpoint takes an address and a port, got %d arguments", len(argv))
	}
	host := strings.TrimSpace(unquote(argv[0]))
	// The brackets of an IPv6 literal belong to the URL, which adds its own.
	if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		host = host[1 : len(host)-1]
	}
	if host == "" {
		return endpoint{}, errors.New("the TBDSpeak address is empty")
	}
	// Anything that would end the host part of the URL makes it another URL.
	if strings.ContainsAny(host, "/\\?#@[]\"<>& \t\r\n") {
		return endpoint{}, errors.New("the TBDSpeak address is not a host name or IP address")
	}
	port, err := strconv.Atoi(strings.TrimSpace(unquote(argv[1])))
	if err != nil || port < 1 || port > 65535 {
		return endpoint{}, errors.New("the TBDSpeak port must be a number from 1 to 65535")
	}
	return endpoint{host: host, port: port}, nil
}

// unquote undoes how Arma hands a string argument to RVExtensionArgs: wrapped
// in quotes, with the quotes inside it doubled. Numbers arrive bare.
func unquote(s string) string {
	if len(s) < 2 || s[0] != '"' || s[len(s)-1] != '"' {
		return s
	}
	return strings.ReplaceAll(s[1:len(s)-1], `""`, `"`)
}
