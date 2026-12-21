// relay_driver binds the unchanged JavaScript contract assertions to the Go
// implementation. Its author endpoint is supplied only by the local test helper.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"

	"mltd-portal/internal/relay"
)

type Input struct {
	Mode         string            `json:"mode"`
	Text         string            `json:"text"`
	Body         json.RawMessage   `json:"body"`
	Repo         string            `json:"repo"`
	Dir          string            `json:"dir"`
	Token        string            `json:"token"`
	Branch       string            `json:"branch"`
	AuthorName   string            `json:"authorName"`
	AuthorEmail  string            `json:"authorEmail"`
	PathPrefixes []string          `json:"pathPrefixes"`
	Port         int               `json:"port"`
	Host         string            `json:"host"`
	Repos        map[string]string `json:"repos"`
	UserURL      string            `json:"userURL"`
}

func main() {
	var input Input
	if err := json.NewDecoder(os.Stdin).Decode(&input); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	config := relay.DefaultConfig()
	if input.Branch != "" {
		config.Branch = input.Branch
	}
	if input.AuthorName != "" {
		config.AuthorName = input.AuthorName
	}
	if input.AuthorEmail != "" {
		config.AuthorEmail = input.AuthorEmail
	}
	if input.PathPrefixes != nil {
		config.PathPrefixes = input.PathPrefixes
	}
	var value any
	var err error
	switch input.Mode {
	case "patch":
		value, err = relay.PatchText(input.Text, input.Body)
	case "normalize":
		value, err = relay.NormalizePath(input.Text, config.PathPrefixes)
	case "scrub":
		value = relay.Scrub(input.Text)
	case "classify":
		value = relay.ClassifyGitError(input.Text)
	case "commit":
		value, err = config.CommitEdit(context.Background(), input.Repo, input.Dir, input.Token, input.Body, nil)
	case "serve":
		config.Port = input.Port
		if input.Host != "" {
			config.Host = input.Host
		}
		config.Repos = input.Repos
		config.UserURL = input.UserURL
		service, setupErr := relay.NewService(config)
		if setupErr != nil {
			err = setupErr
			break
		}
		listener, listenErr := net.Listen("tcp", service.HTTPServer().Addr)
		if listenErr != nil {
			err = listenErr
			break
		}
		encoder := json.NewEncoder(os.Stdout)
		if err := encoder.Encode(map[string]int{"port": listener.Addr().(*net.TCPAddr).Port}); err != nil {
			panic(err)
		}
		if err := service.HTTPServer().Serve(listener); err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		return
	default:
		err = fmt.Errorf("unknown mode")
	}
	payload := map[string]any{"result": value}
	if err != nil {
		var failure *relay.WriteError
		if errors.As(err, &failure) {
			payload = map[string]any{"error": failure.Code, "message": failure.Message, "detail": failure.Detail}
		} else {
			payload = map[string]any{"error": "unexpected", "message": err.Error()}
		}
	}
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(payload); err != nil {
		panic(err)
	}
}
